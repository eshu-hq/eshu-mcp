// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

func scipCoveredFilesMetaKey(worktreeID string) string {
	return "scip_covered_files:" + worktreeID
}

// loadSCIPCoverage reads scip_covered_files:<worktree_id> from meta and checks
// whether every indexed file in the worktree is present in that covered set.
// Missing or malformed metadata fails closed with allCovered=false.
func (s *Store) loadSCIPCoverage(
	ctx context.Context,
	worktreeID string,
	fileCount int,
) (covered []string, allCovered bool, err error) {
	var raw string
	qErr := s.reader.QueryRowContext(
		ctx,
		`SELECT value FROM meta WHERE key = ?`,
		scipCoveredFilesMetaKey(worktreeID),
	).Scan(&raw)
	if errors.Is(qErr, sql.ErrNoRows) {
		return nil, false, nil
	}
	if qErr != nil {
		return nil, false, s.wrapDBErr("read scip covered files meta", qErr)
	}

	parsed, ok := parseSCIPCoveredFiles(raw)
	if !ok {
		if s.logger != nil {
			s.logger.Warn("malformed scip_covered_files metadata; failing closed", "worktree_id", worktreeID)
		}
		return nil, false, nil
	}
	if len(parsed) == 0 {
		return nil, false, nil
	}
	if fileCount <= 0 {
		return parsed, false, nil
	}

	coveredSet := make(map[string]struct{}, len(parsed))
	for _, p := range parsed {
		coveredSet[p] = struct{}{}
	}

	indexedPaths, err := s.queryDistinctStrings(
		ctx,
		`SELECT path FROM files WHERE worktree_id = ? ORDER BY path ASC`,
		worktreeID,
	)
	if err != nil {
		return parsed, false, err
	}
	if len(indexedPaths) == 0 {
		return parsed, false, nil
	}
	for _, p := range indexedPaths {
		norm := normalizeRelFilePath(p)
		if _, ok := coveredSet[norm]; !ok {
			return parsed, false, nil
		}
	}
	return parsed, true, nil
}

func parseSCIPCoveredFiles(raw string) ([]string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}

	var items []string
	switch {
	case strings.HasPrefix(trimmed, "["):
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, false
		}
	case strings.HasPrefix(trimmed, "{"),
		strings.HasPrefix(trimmed, "\""),
		trimmed == "null",
		trimmed == "true",
		trimmed == "false":
		return nil, false
	default:
		items = strings.Split(trimmed, "\n")
	}

	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		norm := normalizeRelFilePath(item)
		if norm == "" {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	if len(out) == 0 {
		return nil, true
	}
	sort.Strings(out)
	return out, true
}

func normalizeRelFilePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	clean := strings.TrimPrefix(path.Clean(filepath.ToSlash(trimmed)), "./")
	if clean == "" || clean == "." {
		return ""
	}
	return clean
}
