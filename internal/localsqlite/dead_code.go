// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"fmt"
	"strings"
)

const deadCodeHeuristicSQLV1 = `
	SELECT n.uid, n.path, n.name, n.qualified, n.kind, n.language, n.extractor,
	       n.exported, n.is_test, n.start_line, n.end_line, n.signature, n.receiver, n.module_path, n.content_hash
	FROM nodes n INDEXED BY idx_nodes_path_lines
	WHERE n.worktree_id = ?
	  AND (? = '' OR n.path = ? OR (n.path LIKE ? ESCAPE '\' AND n.path >= ? AND n.path < ?))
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
	ORDER BY n.path ASC, n.start_line ASC, n.uid ASC`

const deadCodeHeuristicSQLV2 = `
	SELECT n.uid, n.path, n.name, n.qualified, n.kind, n.language, n.extractor,
	       n.exported, n.is_test, n.start_line, n.end_line, n.signature, n.receiver, n.module_path, n.content_hash
	FROM nodes n INDEXED BY idx_nodes_path_lines
	WHERE n.worktree_id = ?
	  AND (? = '' OR n.path = ? OR (n.path LIKE ? ESCAPE '\' AND n.path >= ? AND n.path < ?))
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
	  AND NOT EXISTS (
		SELECT 1 FROM symbol_roots sr
		WHERE sr.worktree_id = n.worktree_id
		  AND sr.uid = n.uid
	  )
	ORDER BY n.path ASC, n.start_line ASC, n.uid ASC`

const excludedSymbolRootsSQL = `
	SELECT n.signature
	FROM nodes n INDEXED BY idx_nodes_path_lines
	WHERE n.worktree_id = ?
	  AND (? = '' OR n.path = ? OR (n.path LIKE ? ESCAPE '\' AND n.path >= ? AND n.path < ?))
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

// FindDeadCode returns function/method candidates with zero incoming CALLS or
// REFERENCES edges, excluding standard entrypoints, tests, configured
// decorator matches, optional ScopePrefix bounds, and (on v2 databases)
// symbols recorded in symbol_roots. Offset is bounded to [0, 2499].
func (s *Store) FindDeadCode(ctx context.Context, req DeadCodeQuery) (DeadCodeResult, error) {
	s.queriesTotal.Add(1)
	worktreeID, err := s.requireWorktreeID(ctx)
	if err != nil {
		return DeadCodeResult{}, err
	}

	if req.Offset < 0 {
		req.Offset = 0
	}
	if req.Offset > maxDeadCodeOffset {
		return DeadCodeResult{}, fmt.Errorf("find dead code: offset %d exceeds maximum %d", req.Offset, maxDeadCodeOffset)
	}

	limit := clampPositive(req.Limit, defaultDeadCodeLimit, maxDeadCodeLimit)
	if req.Offset+limit > maxDeadCodeScan {
		limit = maxDeadCodeScan - req.Offset
	}

	scope, scopeLike, scopeLo, scopeHi := scopePrefixBindParams(req.ScopePrefix)
	filters := normalizeDecoratorFilters(req.ExcludeDecoratedWith)

	var rootsExcluded int
	querySQL := deadCodeHeuristicSQLV1
	if s.schemaVersion >= 2 {
		excluded, exErr := s.countExcludedSymbolRoots(ctx, worktreeID, scope, scopeLike, scopeLo, scopeHi, filters)
		if exErr != nil {
			return DeadCodeResult{}, exErr
		}
		rootsExcluded = excluded
		querySQL = deadCodeHeuristicSQLV2
	}

	rows, err := s.reader.QueryContext(ctx, querySQL, worktreeID, scope, scope, scopeLike, scopeLo, scopeHi)
	if err != nil {
		return DeadCodeResult{}, s.wrapDBErr("query dead code candidates", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close dead code rows", "error", closeErr)
		}
	}()

	var items []SymbolRecord
	total := 0
	pageEnd := req.Offset + limit
	for rows.Next() {
		rec, scanErr := scanSymbolRow(rows)
		if scanErr != nil {
			return DeadCodeResult{}, s.wrapDBErr("scan dead code candidate", scanErr)
		}
		if matchesDecoratorFilter(rec.Signature, filters) {
			continue
		}
		if total >= req.Offset && total < pageEnd {
			items = append(items, rec)
		}
		total++
		if total >= maxDeadCodeScan {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return DeadCodeResult{}, s.wrapDBErr("iterate dead code candidates", err)
	}

	return DeadCodeResult{
		Items:               items,
		Total:               total,
		SymbolRootsExcluded: rootsExcluded,
	}, nil
}

func (s *Store) countExcludedSymbolRoots(
	ctx context.Context,
	worktreeID string,
	scope, scopeLike, scopeLo, scopeHi string,
	filters []string,
) (int, error) {
	rows, err := s.reader.QueryContext(
		ctx,
		excludedSymbolRootsSQL,
		worktreeID, scope, scope, scopeLike, scopeLo, scopeHi, maxDeadCodeScan,
	)
	if err != nil {
		return 0, s.wrapDBErr("count symbol_roots dead code exclusions", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close symbol_roots exclusion rows", "error", closeErr)
		}
	}()

	count := 0
	for rows.Next() {
		var sig string
		if scanErr := rows.Scan(&sig); scanErr != nil {
			return 0, s.wrapDBErr("scan symbol_roots exclusion signature", scanErr)
		}
		if !matchesDecoratorFilter(sig, filters) {
			count++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, s.wrapDBErr("iterate symbol_roots exclusions", err)
	}
	return count, nil
}

func scopePrefixBindParams(raw string) (scope, likePat, lo, hi string) {
	scope = normalizeRelFilePath(raw)
	if scope == "" {
		return "", "", "", ""
	}
	return scope, escapeLikePattern(scope) + "/%", scope + "/", scope + "0"
}

func normalizeDecoratorFilters(raw []string) []string {
	var filters []string
	for _, dec := range raw {
		if trimmed := strings.ToLower(strings.TrimSpace(dec)); trimmed != "" {
			filters = append(filters, trimmed)
		}
	}
	return filters
}

func matchesDecoratorFilter(signature string, filters []string) bool {
	if len(filters) == 0 {
		return false
	}
	lowerSig := strings.ToLower(signature)
	for _, dec := range filters {
		if strings.Contains(lowerSig, dec) {
			return true
		}
	}
	return false
}
