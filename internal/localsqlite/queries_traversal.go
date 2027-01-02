// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"path"
	"strings"
)

const (
	defaultTraversalDepth = 3
	defaultChainDepth     = 5
	maxTraversalDepth     = 10
	defaultTraversalLimit = 50
	maxTraversalLimit     = 500
	defaultChainLimit     = 20
	maxChainLimit         = 100
	maxCTEWalkRows        = 4000
)

// GetCallers walks upstream CALLS edges (plus depth-1 REFERENCES anchors and
// synthesized file:* callers) to uid using a bounded recursive CTE with
// explicit depth cap (1..10), cycle protection, and LIMIT/OFFSET paging.
func (s *Store) GetCallers(ctx context.Context, uid string, maxDepth, limit, offset int) ([]TraversalHit, int, error) {
	return s.walkCallsCTE(ctx, uid, true, maxDepth, limit, offset)
}

// GetCallees walks downstream CALLS edges from uid using a bounded recursive
// CTE with explicit depth cap (1..10), cycle protection, and LIMIT/OFFSET paging.
func (s *Store) GetCallees(ctx context.Context, uid string, maxDepth, limit, offset int) ([]TraversalHit, int, error) {
	return s.walkCallsCTE(ctx, uid, false, maxDepth, limit, offset)
}

func (s *Store) walkCallsCTE(
	ctx context.Context,
	uid string,
	upstream bool,
	maxDepth, limit, offset int,
) ([]TraversalHit, int, error) {
	s.queriesTotal.Add(1)
	worktreeID, err := s.requireWorktreeID(ctx)
	if err != nil {
		return nil, 0, err
	}
	if strings.TrimSpace(uid) == "" {
		return nil, 0, nil
	}

	depthCap := clampPositive(maxDepth, defaultTraversalDepth, maxTraversalDepth)
	rowLimit := clampPositive(limit, defaultTraversalLimit, maxTraversalLimit)
	rowOffset := max(0, offset)

	var cte string
	if upstream {
		cte = `
		WITH RECURSIVE walk(uid, depth, visited, via_method, call_line, all_scip, is_ref) AS (
			SELECT e.source_uid, 1, '|' || e.target_uid || '|' || e.source_uid || '|',
			       e.resolution_method, e.line,
			       CASE WHEN e.edge_kind = 'CALLS' AND e.resolution_method = 'scip' THEN 1 ELSE 0 END,
			       CASE WHEN e.edge_kind = 'REFERENCES' THEN 1 ELSE 0 END
			FROM edges e
			WHERE e.worktree_id = ? AND e.edge_kind IN ('CALLS', 'REFERENCES') AND e.target_uid = ?
			  AND e.source_uid != e.target_uid
			UNION ALL
			SELECT e.source_uid, w.depth + 1, w.visited || e.source_uid || '|',
			       e.resolution_method, e.line,
			       CASE WHEN w.all_scip = 1 AND e.resolution_method = 'scip' THEN 1 ELSE 0 END,
			       w.is_ref
			FROM walk w
			CROSS JOIN edges e ON e.worktree_id = ? AND e.edge_kind = 'CALLS' AND e.target_uid = w.uid
			WHERE w.depth < ?
			  AND w.is_ref = 0
			  AND instr(w.visited, '|' || e.source_uid || '|') = 0
			ORDER BY 2 ASC
			LIMIT ?
		)`
	} else {
		cte = `
		WITH RECURSIVE walk(uid, depth, visited, via_method, call_line, all_scip, is_ref) AS (
			SELECT e.target_uid, 1, '|' || e.source_uid || '|' || e.target_uid || '|',
			       e.resolution_method, e.line,
			       CASE WHEN e.resolution_method = 'scip' THEN 1 ELSE 0 END,
			       0
			FROM edges e
			WHERE e.worktree_id = ? AND e.edge_kind = 'CALLS' AND e.source_uid = ?
			  AND e.target_uid != e.source_uid
			UNION ALL
			SELECT e.target_uid, w.depth + 1, w.visited || e.target_uid || '|',
			       e.resolution_method, e.line,
			       CASE WHEN w.all_scip = 1 AND e.resolution_method = 'scip' THEN 1 ELSE 0 END,
			       w.is_ref
			FROM walk w
			CROSS JOIN edges e ON e.worktree_id = ? AND e.edge_kind = 'CALLS' AND e.source_uid = w.uid
			WHERE w.depth < ?
			  AND instr(w.visited, '|' || e.target_uid || '|') = 0
			ORDER BY 2 ASC
			LIMIT ?
		)`
	}

	var total int
	// #nosec G202 -- cte is selected from two hardcoded SQL literals with ? bind placeholders.
	countSQL := cte + `
		SELECT COUNT(*) FROM (
			SELECT 1
			FROM walk w
			LEFT JOIN nodes n ON n.worktree_id = ? AND n.uid = w.uid
			WHERE n.uid IS NOT NULL OR substr(w.uid, 1, 5) = 'file:'
			GROUP BY CASE WHEN substr(w.uid, 1, 5) = 'file:' THEN w.uid || '#' || w.call_line ELSE w.uid END
		)`
	if err := s.reader.QueryRowContext(
		ctx, countSQL, worktreeID, uid, worktreeID, depthCap, maxCTEWalkRows, worktreeID,
	).Scan(&total); err != nil {
		return nil, 0, s.wrapDBErr("count call traversal hits", err)
	}
	if total == 0 || rowOffset >= total {
		return nil, total, nil
	}

	// #nosec G202 -- cte is selected from two hardcoded SQL literals with ? bind placeholders.
	selectSQL := cte + `
		SELECT r.uid, r.min_depth, r.via_method, r.call_line, r.all_scip,
		       n.uid, n.path, n.name, n.qualified, n.kind, n.language, n.extractor,
		       n.exported, n.is_test, n.start_line, n.end_line, n.signature,
		       n.receiver, n.module_path, n.content_hash,
		       f.language, f.extractor, f.content_hash
		FROM (
			SELECT w.uid,
			       b.min_depth,
			       w.via_method,
			       w.call_line,
			       COALESCE(
			           MIN(CASE WHEN w.is_ref = 0 THEN w.all_scip END) OVER (PARTITION BY b.gkey),
			           0
			       ) AS all_scip,
			       ROW_NUMBER() OVER (
			           PARTITION BY b.gkey
			           ORDER BY
			               w.is_ref ASC,
			               CASE w.via_method
			                   WHEN 'scip' THEN 0
			                   WHEN 'compiler_go' THEN 1
			                   WHEN 'same_file' THEN 2
			                   WHEN 'import_binding' THEN 3
			                   WHEN 'scope_unique_name' THEN 4
			                   WHEN 'repo_unique_name' THEN 5
			                   ELSE 9
			               END ASC,
			               w.call_line ASC,
			               w.via_method ASC
			       ) AS rn
			FROM walk w
			JOIN (
				SELECT CASE WHEN substr(uid, 1, 5) = 'file:' THEN uid || '#' || call_line ELSE uid END AS gkey,
				       MIN(depth) AS min_depth
				FROM walk
				GROUP BY gkey
			) b ON b.gkey = (CASE WHEN substr(w.uid, 1, 5) = 'file:' THEN w.uid || '#' || w.call_line ELSE w.uid END)
			   AND b.min_depth = w.depth
		) r
		LEFT JOIN nodes n ON n.worktree_id = ? AND n.uid = r.uid
		LEFT JOIN files f ON f.worktree_id = ? AND substr(r.uid, 1, 5) = 'file:' AND f.path = substr(r.uid, 6)
		WHERE r.rn = 1 AND (n.uid IS NOT NULL OR substr(r.uid, 1, 5) = 'file:')
		ORDER BY r.min_depth ASC, COALESCE(n.path, substr(r.uid, 6)) ASC, COALESCE(n.start_line, r.call_line) ASC, r.uid ASC, r.call_line ASC
		LIMIT ? OFFSET ?`

	rows, err := s.reader.QueryContext(
		ctx, selectSQL, worktreeID, uid, worktreeID, depthCap, maxCTEWalkRows, worktreeID, worktreeID, rowLimit, rowOffset,
	)
	if err != nil {
		return nil, 0, s.wrapDBErr("query call traversal hits", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close traversal rows", "error", closeErr)
		}
	}()

	var hits []TraversalHit
	for rows.Next() {
		hit, scanErr := scanTraversalHitRow(rows)
		if scanErr != nil {
			return nil, 0, s.wrapDBErr("scan call traversal hit", scanErr)
		}
		hits = append(hits, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, s.wrapDBErr("iterate call traversal hits", err)
	}
	return hits, total, nil
}

func scanTraversalHitRow(rows *sql.Rows) (TraversalHit, error) {
	var hit TraversalHit
	var allSCIP int
	var nodeUID, nodePath, nodeName, nodeQualified, nodeKind sql.NullString
	var nodeLang, nodeExtractor, nodeSig, nodeReceiver, nodeModPath, nodeHash sql.NullString
	var nodeExported, nodeIsTest, nodeStartLine, nodeEndLine sql.NullInt64
	var fileLang, fileExtractor, fileHash sql.NullString
	if err := rows.Scan(
		&hit.Symbol.UID, &hit.Depth, &hit.ResolutionMethod, &hit.CallLine, &allSCIP,
		&nodeUID, &nodePath, &nodeName, &nodeQualified, &nodeKind,
		&nodeLang, &nodeExtractor, &nodeExported, &nodeIsTest,
		&nodeStartLine, &nodeEndLine, &nodeSig, &nodeReceiver,
		&nodeModPath, &nodeHash,
		&fileLang, &fileExtractor, &fileHash,
	); err != nil {
		return TraversalHit{}, err
	}
	hit.AllHopsSCIP = allSCIP == 1
	if nodeUID.Valid {
		hit.Symbol.Path = nodePath.String
		hit.Symbol.Name = nodeName.String
		hit.Symbol.Qualified = nodeQualified.String
		hit.Symbol.Kind = nodeKind.String
		hit.Symbol.Language = nodeLang.String
		hit.Symbol.Extractor = nodeExtractor.String
		hit.Symbol.Exported = nodeExported.Int64 != 0
		hit.Symbol.IsTest = nodeIsTest.Int64 != 0
		hit.Symbol.StartLine = int(nodeStartLine.Int64)
		hit.Symbol.EndLine = int(nodeEndLine.Int64)
		hit.Symbol.Signature = nodeSig.String
		hit.Symbol.Receiver = nodeReceiver.String
		hit.Symbol.ModulePath = nodeModPath.String
		hit.Symbol.ContentHash = nodeHash.String
	} else if strings.HasPrefix(hit.Symbol.UID, "file:") {
		p := strings.TrimPrefix(hit.Symbol.UID, "file:")
		hit.Symbol.Path = p
		hit.Symbol.Qualified = p
		hit.Symbol.Name = path.Base(p)
		hit.Symbol.Kind = "file"
		hit.Symbol.IsTest = isSyntheticTestFilePath(p)
		hit.Symbol.StartLine = hit.CallLine
		hit.Symbol.EndLine = hit.CallLine
		hit.Symbol.Language = fileLang.String
		hit.Symbol.Extractor = fileExtractor.String
		hit.Symbol.ContentHash = fileHash.String
		hit.Symbol.ModulePath = path.Dir(p)
	}
	return hit, nil
}

func isSyntheticTestFilePath(filePath string) bool {
	if filePath == "" {
		return false
	}
	normalized := strings.ReplaceAll(filePath, "\\", "/")
	segments := strings.Split(normalized, "/")
	for _, dir := range segments[:len(segments)-1] {
		switch strings.ToLower(dir) {
		case "test", "tests", "__tests__":
			return true
		}
	}
	base := segments[len(segments)-1]
	lowerBase := strings.ToLower(base)
	return strings.HasSuffix(lowerBase, "_test.go") ||
		strings.Contains(lowerBase, ".test.") ||
		strings.Contains(lowerBase, ".spec.") ||
		(strings.HasPrefix(lowerBase, "test_") && strings.HasSuffix(lowerBase, ".py")) ||
		strings.HasSuffix(lowerBase, "_test.py") ||
		strings.HasSuffix(lowerBase, "_spec.rb") ||
		strings.HasSuffix(base, "Test.java") ||
		strings.HasSuffix(base, "Test.kt") ||
		strings.HasSuffix(base, "Tests.cs") ||
		strings.HasSuffix(base, "Tests.swift")
}

func (s *Store) callChainCTEWalkLimit() int {
	if s.callChainWalkLimit > 0 {
		return s.callChainWalkLimit
	}
	return maxCTEWalkRows
}

// FindCallChains finds bounded call paths from startUID to endUID using a
// cycle-guarded recursive CTE ordered deterministically by (depth, visited).
func (s *Store) FindCallChains(
	ctx context.Context,
	startUID, endUID string,
	maxDepth, limit, offset int,
) (CallChainResult, error) {
	s.queriesTotal.Add(1)
	worktreeID, err := s.requireWorktreeID(ctx)
	if err != nil {
		return CallChainResult{}, err
	}
	if strings.TrimSpace(startUID) == "" || strings.TrimSpace(endUID) == "" || startUID == endUID {
		return CallChainResult{}, nil
	}

	depthCap := clampPositive(maxDepth, defaultChainDepth, maxTraversalDepth)
	rowLimit := clampPositive(limit, defaultChainLimit, maxChainLimit)
	rowOffset := max(0, offset)
	walkCap := s.callChainCTEWalkLimit()
	walkProbe := walkCap + 1

	const cte = `
	WITH RECURSIVE
	unique_calls(source_uid, target_uid, resolution_method) AS (
		SELECT e.source_uid,
		       e.target_uid,
		       substr(MIN(
		           CASE e.resolution_method
		               WHEN 'scip' THEN '0:scip'
		               WHEN 'compiler_go' THEN '1:compiler_go'
		               WHEN 'same_file' THEN '2:same_file'
		               WHEN 'import_binding' THEN '3:import_binding'
		               WHEN 'scope_unique_name' THEN '4:scope_unique_name'
		               WHEN 'repo_unique_name' THEN '5:repo_unique_name'
		               ELSE '9:' || e.resolution_method
		           END
		       ), 3)
		FROM edges e
		WHERE e.worktree_id = ? AND e.edge_kind = 'CALLS' AND e.source_uid != e.target_uid
		GROUP BY e.source_uid, e.target_uid
	),
	walk(uid, depth, visited, methods) AS (
		SELECT u.target_uid, 1,
		       '|' || u.source_uid || '|' || u.target_uid || '|',
		       u.resolution_method
		FROM unique_calls u
		WHERE u.source_uid = ?
		UNION ALL
		SELECT u.target_uid, w.depth + 1,
		       w.visited || u.target_uid || '|',
		       w.methods || ',' || u.resolution_method
		FROM walk w
		CROSS JOIN unique_calls u ON u.source_uid = w.uid
		WHERE w.uid != ?
		  AND w.depth < ?
		  AND instr(w.visited, '|' || u.target_uid || '|') = 0
		ORDER BY 2 ASC, 3 ASC
		LIMIT ?
	),
	capped(uid, depth, visited, methods) AS (
		SELECT uid, depth, visited, methods
		FROM walk
		LIMIT ?
	)`

	var total, probeRows int
	if err := s.reader.QueryRowContext(
		ctx,
		cte+` SELECT (SELECT COUNT(*) FROM capped WHERE uid = ?), (SELECT COUNT(*) FROM walk)`,
		worktreeID, startUID, endUID, depthCap, walkProbe, walkCap, endUID,
	).Scan(&total, &probeRows); err != nil {
		return CallChainResult{}, s.wrapDBErr("count call chains", err)
	}
	res := CallChainResult{
		Total:         total,
		WalkRows:      min(probeRows, walkCap),
		WalkTruncated: probeRows > walkCap,
	}
	if total == 0 || rowOffset >= total {
		return res, nil
	}

	rows, err := s.reader.QueryContext(
		ctx,
		cte+` SELECT depth, visited, methods FROM capped WHERE uid = ? ORDER BY depth ASC, visited ASC LIMIT ? OFFSET ?`,
		worktreeID, startUID, endUID, depthCap, walkProbe, walkCap, endUID, rowLimit, rowOffset,
	)
	if err != nil {
		return CallChainResult{}, s.wrapDBErr("query call chains", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warn("close traversal rows", "error", closeErr)
		}
	}()

	type rawChain struct {
		depth   int
		uids    []string
		methods []string
	}
	var rawChains []rawChain
	neededUIDs := make(map[string]struct{})
	for rows.Next() {
		var depth int
		var visited, methods string
		if scanErr := rows.Scan(&depth, &visited, &methods); scanErr != nil {
			return CallChainResult{}, s.wrapDBErr("scan call chain", scanErr)
		}
		trimmed := strings.Trim(visited, "|")
		uids := strings.Split(trimmed, "|")
		for _, u := range uids {
			neededUIDs[u] = struct{}{}
		}
		rawChains = append(rawChains, rawChain{
			depth:   depth,
			uids:    uids,
			methods: strings.Split(methods, ","),
		})
	}
	if err := rows.Err(); err != nil {
		return CallChainResult{}, s.wrapDBErr("iterate call chains", err)
	}

	nodesByUID, err := s.loadSymbolsByUIDs(ctx, worktreeID, sortedMapKeys(neededUIDs))
	if err != nil {
		return CallChainResult{}, err
	}

	chains := make([]CallChain, 0, len(rawChains))
	for _, rc := range rawChains {
		nodes := make([]SymbolRecord, 0, len(rc.uids))
		for _, u := range rc.uids {
			if rec, ok := nodesByUID[u]; ok {
				nodes = append(nodes, rec)
			} else {
				nodes = append(nodes, SymbolRecord{UID: u})
			}
		}
		chains = append(chains, CallChain{
			Depth:             rc.depth,
			Nodes:             nodes,
			ResolutionMethods: rc.methods,
		})
	}
	res.Chains = chains
	return res, nil
}

func (s *Store) loadSymbolsByUIDs(
	ctx context.Context,
	worktreeID string,
	uids []string,
) (map[string]SymbolRecord, error) {
	out := make(map[string]SymbolRecord, len(uids))
	for _, chunk := range chunkStrings(uids, sqlInChunkSize) {
		query, args := buildInQuery(
			`SELECT uid, path, name, qualified, kind, language, extractor,
			        exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash
			 FROM nodes
			 WHERE worktree_id = ? AND uid IN (%s)`,
			worktreeID, chunk,
		)
		recs, err := s.querySymbolRecords(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			out[rec.UID] = rec
		}
	}
	return out, nil
}
