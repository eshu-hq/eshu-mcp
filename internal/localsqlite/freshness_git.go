// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type gitStatusEntry struct {
	xy      string
	path    string
	oldPath string
}

func (e gitStatusEntry) paths() []string {
	if e.oldPath != "" && e.oldPath != e.path {
		return []string{e.oldPath, e.path}
	}
	if e.path == "" {
		return nil
	}
	return []string{e.path}
}

func worktreeCleanMetaKey(worktreeID string) string {
	return "worktree_clean:" + worktreeID
}

func worktreeInProgressMetaKey(worktreeID string) string {
	return "worktree_in_progress:" + worktreeID
}

func (s *Store) isWorktreeIndexInProgress(ctx context.Context, worktreeID string) (bool, error) {
	var val string
	err := s.reader.QueryRowContext(
		ctx,
		`SELECT value FROM meta WHERE key = ?`,
		worktreeInProgressMetaKey(worktreeID),
	).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, s.wrapDBErr("read worktree in-progress flag", err)
	}
	return val == "1", nil
}

func (s *Store) wasIndexedTreeClean(ctx context.Context, worktreeID string) (bool, error) {
	var val string
	err := s.reader.QueryRowContext(
		ctx,
		`SELECT value FROM meta WHERE key = ?`,
		worktreeCleanMetaKey(worktreeID),
	).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, s.wrapDBErr("read worktree clean flag", err)
	}
	return val == "1", nil
}

func parseGitStatusPorcelainZ(raw []byte) []gitStatusEntry {
	if len(raw) == 0 {
		return nil
	}
	tokens := strings.Split(string(raw), "\x00")
	var entries []gitStatusEntry
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if len(tok) < 4 {
			continue
		}
		xy := tok[:2]
		curPath := filepath.ToSlash(tok[3:])
		entry := gitStatusEntry{
			xy:   xy,
			path: curPath,
		}
		if (xy[0] == 'R' || xy[0] == 'C' || xy[1] == 'R' || xy[1] == 'C') && i+1 < len(tokens) {
			i++
			entry.oldPath = filepath.ToSlash(tokens[i])
		}
		entries = append(entries, entry)
	}
	return entries
}

func (s *Store) checkGitFreshness(
	ctx context.Context,
	worktreeID, resolvedRoot, indexedHead, currentHead string,
) (FreshnessReport, bool, error) {
	if indexedHead != currentHead {
		return FreshnessReport{
			State:          "stale",
			IndexedHeadSHA: indexedHead,
			CurrentHeadSHA: currentHead,
			Reason:         "git HEAD moved since last index",
		}, true, nil
	}

	wasClean, err := s.wasIndexedTreeClean(ctx, worktreeID)
	if err != nil {
		return FreshnessReport{}, false, err
	}
	if !wasClean {
		return FreshnessReport{}, false, nil
	}

	cmdCtx, cancel := context.WithTimeout(ctx, gitCommandTimeout)
	defer cancel()

	// #nosec G204 -- invokes fixed git binary with -C resolvedRoot and literal status flags.
	cmd := exec.CommandContext(cmdCtx, "git", "-C", resolvedRoot, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	cmd.Env = cleanGitEnv(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		return FreshnessReport{}, false, fmt.Errorf("git status freshness check: %w", err)
	}

	entries := parseGitStatusPorcelainZ(out)
	seenPaths := make(map[string]struct{}, len(entries))
	changedCount := 0
	deletedCount := 0

	for _, entry := range entries {
		for _, rel := range entry.paths() {
			if rel == "" || hasPrunedDirSegment(rel) {
				continue
			}
			if _, dup := seenPaths[rel]; dup {
				continue
			}
			seenPaths[rel] = struct{}{}

			changed, deleted, checkErr := s.classifyDirtyGitFile(ctx, worktreeID, resolvedRoot, rel, entry)
			if checkErr != nil {
				return FreshnessReport{}, false, checkErr
			}
			if deleted {
				deletedCount++
			} else if changed {
				changedCount++
			}
		}
	}

	report := FreshnessReport{
		State:          "fresh",
		IndexedHeadSHA: indexedHead,
		CurrentHeadSHA: currentHead,
		ChangedFiles:   changedCount,
		DeletedFiles:   deletedCount,
	}
	if changedCount > 0 || deletedCount > 0 {
		report.State = "stale"
		report.Reason = fmt.Sprintf("%d changed and %d deleted file(s) since last index", changedCount, deletedCount)
	}
	return report, true, nil
}

func (s *Store) classifyDirtyGitFile(
	ctx context.Context,
	worktreeID, resolvedRoot, rel string,
	entry gitStatusEntry,
) (changed bool, deleted bool, err error) {
	absPath := filepath.Join(resolvedRoot, filepath.FromSlash(rel))
	info, statErr := os.Stat(absPath)
	isDeleted := errors.Is(statErr, os.ErrNotExist) ||
		(rel == entry.oldPath) ||
		(rel == entry.path && strings.Contains(entry.xy, "D"))
	if isDeleted {
		var existing string
		qErr := s.reader.QueryRowContext(
			ctx,
			`SELECT content_hash FROM files WHERE worktree_id = ? AND path = ?`,
			worktreeID, rel,
		).Scan(&existing)
		if qErr == nil {
			return false, true, nil
		}
		if errors.Is(qErr, sql.ErrNoRows) {
			return false, false, nil
		}
		return false, false, s.wrapDBErr("check deleted git file", qErr)
	}
	if statErr != nil || info.IsDir() || info.Size() > defaultMaxFileBytes {
		return false, false, nil
	}

	var prevHash string
	var prevSize, prevMtime int64
	qErr := s.reader.QueryRowContext(
		ctx,
		`SELECT content_hash, size_bytes, mtime_ns FROM files WHERE worktree_id = ? AND path = ?`,
		worktreeID, rel,
	).Scan(&prevHash, &prevSize, &prevMtime)
	if errors.Is(qErr, sql.ErrNoRows) {
		if !isSupportedSourceFile(rel) {
			return false, false, nil
		}
		return true, false, nil
	}
	if qErr != nil {
		return false, false, s.wrapDBErr("query indexed file freshness", qErr)
	}
	if prevSize == info.Size() && prevMtime == info.ModTime().UnixNano() {
		return false, false, nil
	}
	h, hErr := hashFileSHA256(absPath)
	if hErr != nil {
		return false, false, nil
	}
	return h != prevHash, false, nil
}
