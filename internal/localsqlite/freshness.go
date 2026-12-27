// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultMaxFileBytes = int64(1 << 20) // 1 MiB
	maxWorkersCap       = 8
	racyGitWindow       = 2 * time.Second
)

type discoveredFile struct {
	RelPath     string
	AbsPath     string
	ContentHash string
	SizeBytes   int64
	MtimeNS     int64
}

type indexedFileStat struct {
	ContentHash string
	SizeBytes   int64
	MtimeNS     int64
}

// CheckFreshness compares the indexed worktree state against the current files
// and git HEAD in worktreeRoot. It is strictly read-only and accepts go_ast,
// tree_sitter, and lexical indexed rows equally without false staleness.
func (s *Store) CheckFreshness(ctx context.Context, worktreeRoot string) (FreshnessReport, error) {
	s.queriesTotal.Add(1)
	root := strings.TrimSpace(worktreeRoot)
	if root == "" {
		root = s.WorktreeRoot()
	}

	worktreeID, indexedHead, indexedRoot, ok, err := s.activeWorktreeRecord(ctx)
	if err != nil {
		return FreshnessReport{}, err
	}
	if !ok {
		return FreshnessReport{
			State:  "unavailable",
			Reason: "worktree has not been indexed",
		}, nil
	}
	if root == "" {
		root = indexedRoot
	}
	resolvedRoot, err := resolveCanonicalDir(root)
	if err != nil {
		return FreshnessReport{
			State:          "unavailable",
			IndexedHeadSHA: indexedHead,
			Reason:         fmt.Sprintf("worktree root unavailable: %v", err),
		}, nil
	}

	currentHead := currentGitHeadSHA(ctx, resolvedRoot)
	inProgress, err := s.isWorktreeIndexInProgress(ctx, worktreeID)
	if err != nil {
		return FreshnessReport{}, err
	}
	if inProgress {
		return FreshnessReport{
			State:          "stale",
			IndexedHeadSHA: indexedHead,
			CurrentHeadSHA: currentHead,
			Reason:         "previous multi-batch index did not finalize",
		}, nil
	}
	if indexedHead != "" && currentHead != "" {
		report, handled, gitErr := s.checkGitFreshness(ctx, worktreeID, resolvedRoot, indexedHead, currentHead)
		if gitErr != nil && errors.Is(gitErr, ErrStoreBusy) {
			return FreshnessReport{}, gitErr
		}
		if gitErr == nil && handled {
			return report, nil
		}
	}

	existingStats, err := s.loadIndexedFileStats(ctx, worktreeID)
	if err != nil {
		return FreshnessReport{}, err
	}
	discovered, err := discoverWorkspaceFiles(ctx, resolvedRoot, defaultMaxFileBytes, existingStats)
	if err != nil {
		return FreshnessReport{}, err
	}

	workers := min(max(1, runtime.GOMAXPROCS(0)), maxWorkersCap)
	changed, deleted, err := diffFilesAgainstIndex(ctx, discovered, existingStats, workers, time.Now())
	if err != nil {
		return FreshnessReport{}, err
	}

	report := FreshnessReport{
		State:          "fresh",
		IndexedHeadSHA: indexedHead,
		CurrentHeadSHA: currentHead,
		ChangedFiles:   changed,
		DeletedFiles:   deleted,
	}

	switch {
	case changed > 0 || deleted > 0:
		report.State = "stale"
		report.Reason = fmt.Sprintf("%d changed and %d deleted file(s) since last index", changed, deleted)
	case indexedHead != "" && currentHead != "" && indexedHead != currentHead:
		report.State = "stale"
		report.Reason = "git HEAD moved since last index"
	}
	return report, nil
}

func (s *Store) loadIndexedFileStats(ctx context.Context, worktreeID string) (map[string]indexedFileStat, error) {
	rows, err := s.reader.QueryContext(
		ctx,
		`SELECT path, content_hash, size_bytes, mtime_ns FROM files WHERE worktree_id = ?`,
		worktreeID,
	)
	if err != nil {
		return nil, s.wrapDBErr("load indexed file stats", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close file stats rows", "error", closeErr)
		}
	}()

	out := make(map[string]indexedFileStat)
	for rows.Next() {
		var p string
		var st indexedFileStat
		if scanErr := rows.Scan(&p, &st.ContentHash, &st.SizeBytes, &st.MtimeNS); scanErr != nil {
			return nil, s.wrapDBErr("scan indexed file stat", scanErr)
		}
		out[p] = st
	}
	if err := rows.Err(); err != nil {
		return nil, s.wrapDBErr("iterate indexed file stats", err)
	}
	return out, nil
}

func discoverWorkspaceFiles(
	ctx context.Context,
	worktreeRoot string,
	maxFileBytes int64,
	existing map[string]indexedFileStat,
) ([]discoveredFile, error) {
	matcher := &gitignoreMatcher{}
	matcher.addRules(loadGitignoreFile(worktreeRoot, ""))

	var files []discoveredFile
	walkErr := filepath.WalkDir(worktreeRoot, func(absPath string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("walk cancelled: %w", ctxErr)
		}
		if err != nil || absPath == worktreeRoot {
			return nil
		}

		relOS, relErr := filepath.Rel(worktreeRoot, absPath)
		if relErr != nil {
			return nil
		}
		relPath := filepath.ToSlash(relOS)

		if d.IsDir() {
			if isPrunedDirName(d.Name()) || matcher.isIgnored(relPath, true) {
				return filepath.SkipDir
			}
			matcher.addRules(loadGitignoreFile(worktreeRoot, relPath))
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if matcher.isIgnored(relPath, false) {
			return nil
		}

		_, alreadyIndexed := existing[relPath]
		if !alreadyIndexed && !isSupportedSourceFile(relPath) {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil || info.Size() > maxFileBytes {
			return nil
		}

		files = append(files, discoveredFile{
			RelPath:   relPath,
			AbsPath:   absPath,
			SizeBytes: info.Size(),
			MtimeNS:   info.ModTime().UnixNano(),
		})
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("walk worktree %q: %w", worktreeRoot, walkErr)
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].RelPath < files[j].RelPath
	})
	return files, nil
}

func diffFilesAgainstIndex(
	ctx context.Context,
	discovered []discoveredFile,
	existing map[string]indexedFileStat,
	workers int,
	now time.Time,
) (changedCount int, deletedCount int, err error) {
	seen := make(map[string]struct{}, len(discovered))
	needHashIdx := make([]int, 0, len(discovered))

	for i := range discovered {
		f := &discovered[i]
		seen[f.RelPath] = struct{}{}
		prev, ok := existing[f.RelPath]
		if ok && prev.MtimeNS > 0 && prev.SizeBytes == f.SizeBytes && prev.MtimeNS == f.MtimeNS {
			mtime := time.Unix(0, f.MtimeNS)
			if now.Sub(mtime) >= racyGitWindow {
				continue
			}
		}
		needHashIdx = append(needHashIdx, i)
	}

	if len(needHashIdx) > 0 {
		hashErrs := hashFilesParallel(ctx, discovered, needHashIdx, workers)
		for pos, idx := range needHashIdx {
			if hashErrs[pos] != nil {
				if ctx.Err() != nil {
					return 0, 0, fmt.Errorf("hash cancelled: %w", ctx.Err())
				}
				continue
			}
			f := discovered[idx]
			prev, ok := existing[f.RelPath]
			if !ok || prev.ContentHash != f.ContentHash {
				changedCount++
			}
		}
	}

	for prevPath := range existing {
		if _, ok := seen[prevPath]; !ok {
			deletedCount++
		}
	}
	return changedCount, deletedCount, nil
}

func hashFilesParallel(
	ctx context.Context,
	discovered []discoveredFile,
	indices []int,
	workers int,
) []error {
	errs := make([]error, len(indices))
	if len(indices) == 0 {
		return errs
	}
	if workers > len(indices) {
		workers = len(indices)
	}

	jobs := make(chan int, len(indices))
	for pos := range indices {
		jobs <- pos
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for pos := range jobs {
				if ctx.Err() != nil {
					errs[pos] = ctx.Err()
					return
				}
				idx := indices[pos]
				h, err := hashFileSHA256(discovered[idx].AbsPath)
				if err != nil {
					errs[pos] = err
					continue
				}
				discovered[idx].ContentHash = h
			}
		}()
	}
	wg.Wait()
	return errs
}

func hashFileSHA256(absPath string) (hash string, err error) {
	// #nosec G304 -- absPath comes from canonicalized workspace discovery inside worktreeRoot.
	f, err := os.Open(absPath)
	if err != nil {
		return "", fmt.Errorf("open %q: %w", absPath, err)
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close %q: %w", absPath, closeErr)
		}
	}()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %q: %w", absPath, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
