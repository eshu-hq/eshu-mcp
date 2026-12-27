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

// countExcludedSymbolRoots counts bounded v2 dead-code candidates excluded by
// symbol_roots using a static SQL query (no dynamic string assembly).
func (s *Store) countExcludedSymbolRoots(
	ctx context.Context,
	worktreeID string,
	excludeDecorated []string,
) (int, error) {
	const excludedSQL = `
		SELECT n.signature
		FROM nodes n INDEXED BY idx_nodes_path_lines
		WHERE n.worktree_id = ?
		  AND n.kind IN ('function', 'method')
		  AND n.is_test = 0
		  AND n.name NOT IN ('main', 'init')
		  AND n.name NOT LIKE 'Test%'
		  AND n.name NOT LIKE 'Benchmark%'
		  AND n.name NOT LIKE 'Fuzz%'
		  AND n.name NOT LIKE 'Example%'
		  AND NOT EXISTS (
			SELECT 1 FROM edges e
			WHERE e.worktree_id = n.worktree_id
			  AND e.edge_kind = 'CALLS'
			  AND e.target_uid = n.uid
			  AND e.source_uid != n.uid
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM edges e
			WHERE e.worktree_id = n.worktree_id
			  AND e.edge_kind = 'REFERENCES'
			  AND e.target_uid = n.uid
			  AND e.source_uid != n.uid
		  )
		  AND EXISTS (
			SELECT 1 FROM symbol_roots sr
			WHERE sr.worktree_id = n.worktree_id
			  AND sr.uid = n.uid
		  )
		LIMIT ?`

	rows, err := s.reader.QueryContext(ctx, excludedSQL, worktreeID, maxDeadCodeScan)
	if err != nil {
		return 0, s.wrapDBErr("count symbol_roots dead code exclusions", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close symbol_roots exclusion rows", "error", closeErr)
		}
	}()

	var filters []string
	for _, rawDec := range excludeDecorated {
		if dec := strings.ToLower(strings.TrimSpace(rawDec)); dec != "" {
			filters = append(filters, dec)
		}
	}

	count := 0
	for rows.Next() {
		var sig string
		if scanErr := rows.Scan(&sig); scanErr != nil {
			return 0, s.wrapDBErr("scan symbol_roots exclusion signature", scanErr)
		}
		lowerSig := strings.ToLower(sig)
		skip := false
		for _, dec := range filters {
			if strings.Contains(lowerSig, dec) {
				skip = true
				break
			}
		}
		if !skip {
			count++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, s.wrapDBErr("iterate symbol_roots exclusions", err)
	}
	return count, nil
}
