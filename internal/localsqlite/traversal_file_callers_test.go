// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func seedFileCallersFixture(t *testing.T, db *sql.DB, wtID, wtRoot string) {
	t.Helper()
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}

	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '1')`, wtID)
	mustExec(
		`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at)
		 VALUES (?, ?, ?, 'head13439', '2026-04-01T00:00:00Z')`,
		wtID, wtRoot, wtRoot,
	)

	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
		(?, 'demo.ts', 'h-demo', 'typescript', 'tree_sitter', 40, 400, 1000, '2026-04-01T00:00:00Z'),
		(?, 'src/ui/page.tsx', 'h-page', 'tsx', 'tree_sitter', 30, 300, 1000, '2026-04-01T00:00:00Z'),
		(?, 'app.ts', 'h-app', 'typescript', 'tree_sitter', 30, 300, 1000, '2026-04-01T00:00:00Z'),
		(?, 'Page.astro', 'h-astro', 'astro', 'tree_sitter', 20, 200, 1000, '2026-04-01T00:00:00Z')`,
		wtID, wtID, wtID, wtID,
	)

	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		(?, 'demo.ts:function:target', 'demo.ts', 'target', 'demo.target', 'function', 'typescript', 'tree_sitter', 1, 0, 10, 20, 'function target()', '', '.', 'h-demo'),
		(?, 'demo.ts:function:refresh', 'demo.ts', 'refresh', 'demo.refresh', 'function', 'typescript', 'tree_sitter', 1, 0, 1, 2, 'function refresh()', '', '.', 'h-demo'),
		(?, 'src/ui/page.tsx:function:nestedTarget', 'src/ui/page.tsx', 'nestedTarget', 'ui.nestedTarget', 'function', 'tsx', 'tree_sitter', 1, 0, 1, 5, 'function nestedTarget()', '', 'src/ui', 'h-page'),
		(?, 'app.ts:function:mapTarget', 'app.ts', 'mapTarget', 'app.mapTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 1, 4, 'function mapTarget()', '', '.', 'h-app'),
		(?, 'app.ts:function:iifeTarget', 'app.ts', 'iifeTarget', 'app.iifeTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 5, 8, 'function iifeTarget()', '', '.', 'h-app'),
		(?, 'app.ts:function:refTarget', 'app.ts', 'refTarget', 'app.refTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 10, 12, 'function refTarget()', '', '.', 'h-app'),
		(?, 'app.ts:function:handler', 'app.ts', 'handler', 'app.handler', 'function', 'typescript', 'tree_sitter', 1, 0, 13, 16, 'function handler()', '', '.', 'h-app'),
		(?, 'app.ts:function:bothFn', 'app.ts', 'bothFn', 'app.bothFn', 'function', 'typescript', 'tree_sitter', 1, 0, 17, 22, 'function bothFn()', '', '.', 'h-app'),
		(?, 'app.ts:function:callerMid', 'app.ts', 'callerMid', 'app.callerMid', 'function', 'typescript', 'tree_sitter', 1, 0, 23, 25, 'function callerMid()', '', '.', 'h-app'),
		(?, 'app.ts:function:outerRef', 'app.ts', 'outerRef', 'app.outerRef', 'function', 'typescript', 'tree_sitter', 1, 0, 26, 28, 'function outerRef()', '', '.', 'h-app'),
		(?, 'app.ts:function:outerRefToCall', 'app.ts', 'outerRefToCall', 'app.outerRefToCall', 'function', 'typescript', 'tree_sitter', 1, 0, 29, 30, 'function outerRefToCall()', '', '.', 'h-app'),
		(?, 'app.ts:function:scipRefTarget', 'app.ts', 'scipRefTarget', 'app.scipRefTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 31, 32, 'function scipRefTarget()', '', '.', 'h-app'),
		(?, 'app.ts:function:scipRefFn', 'app.ts', 'scipRefFn', 'app.scipRefFn', 'function', 'typescript', 'tree_sitter', 1, 0, 33, 34, 'function scipRefFn()', '', '.', 'h-app'),
		(?, 'demo.ts:function:depthTarget', 'demo.ts', 'depthTarget', 'demo.depthTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 21, 23, 'function depthTarget()', '', '.', 'h-demo'),
		(?, 'demo.ts:function:registrant', 'demo.ts', 'registrant', 'demo.registrant', 'function', 'typescript', 'tree_sitter', 1, 0, 24, 26, 'function registrant()', '', '.', 'h-demo'),
		(?, 'demo.ts:function:outerCaller', 'demo.ts', 'outerCaller', 'demo.outerCaller', 'function', 'typescript', 'tree_sitter', 1, 0, 27, 29, 'function outerCaller()', '', '.', 'h-demo'),
		(?, 'demo.ts:function:danglingTarget', 'demo.ts', 'danglingTarget', 'demo.danglingTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 30, 32, 'function danglingTarget()', '', '.', 'h-demo')`,
		wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID,
	)

	mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		-- #13439 4-caller repro: refresh L2 + file:demo.ts CALLS L3/L4/L5
		(?, 'demo.ts:function:refresh', 'demo.ts:function:target', 'CALLS', 'demo.ts', 2, 'same_file'),
		(?, 'file:demo.ts', 'demo.ts:function:target', 'CALLS', 'demo.ts', 3, 'same_file'),
		(?, 'file:demo.ts', 'demo.ts:function:target', 'CALLS', 'demo.ts', 4, 'same_file'),
		(?, 'file:demo.ts', 'demo.ts:function:target', 'CALLS', 'demo.ts', 5, 'same_file'),
		-- Nested file:* caller
		(?, 'file:src/ui/page.tsx', 'src/ui/page.tsx:function:nestedTarget', 'CALLS', 'src/ui/page.tsx', 11, 'same_file'),
		-- mapTarget / iifeTarget file-level CALLS
		(?, 'file:app.ts', 'app.ts:function:mapTarget', 'CALLS', 'app.ts', 10, 'same_file'),
		(?, 'file:app.ts', 'app.ts:function:iifeTarget', 'CALLS', 'app.ts', 20, 'same_file'),
		-- REFERENCES anchor + dedup + non-recursion
		(?, 'app.ts:function:handler', 'app.ts:function:refTarget', 'REFERENCES', 'app.ts', 14, 'same_file'),
		(?, 'file:Page.astro', 'app.ts:function:refTarget', 'REFERENCES', 'Page.astro', 12, 'import_binding'),
		(?, 'file:Page.astro', 'app.ts:function:refTarget', 'CALLS', 'Page.astro', 12, 'import_binding'),
		(?, 'app.ts:function:bothFn', 'app.ts:function:refTarget', 'CALLS', 'app.ts', 20, 'same_file'),
		(?, 'app.ts:function:bothFn', 'app.ts:function:refTarget', 'REFERENCES', 'app.ts', 20, 'same_file'),
		(?, 'app.ts:function:callerMid', 'app.ts:function:refTarget', 'CALLS', 'app.ts', 24, 'same_file'),
		(?, 'app.ts:function:outerRef', 'app.ts:function:handler', 'REFERENCES', 'app.ts', 27, 'same_file'),
		(?, 'app.ts:function:outerRefToCall', 'app.ts:function:callerMid', 'REFERENCES', 'app.ts', 29, 'same_file'),
		-- SCIP REFERENCES must never set AllHopsSCIP
		(?, 'app.ts:function:scipRefFn', 'app.ts:function:scipRefTarget', 'REFERENCES', 'app.ts', 33, 'scip'),
		-- max_depth=3 with file:* caller + registrant fn called at depth 2 via CALLS
		(?, 'file:demo.ts', 'demo.ts:function:depthTarget', 'CALLS', 'demo.ts', 7, 'same_file'),
		(?, 'demo.ts:function:registrant', 'demo.ts:function:depthTarget', 'REFERENCES', 'demo.ts', 25, 'scip'),
		(?, 'demo.ts:function:outerCaller', 'demo.ts:function:registrant', 'CALLS', 'demo.ts', 28, 'scip'),
		-- Dangling non-file uids must remain dropped
		(?, 'module:x', 'demo.ts:function:danglingTarget', 'CALLS', 'demo.ts', 31, 'import_binding'),
		(?, 'demo.ts:function:danglingTarget', 'module:y', 'CALLS', 'demo.ts', 32, 'import_binding')`,
		wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID,
		wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID,
	)
}

func TestGetCallersFileSynthesizedAndReferences(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "file_callers.sqlite")
	wtRoot := t.TempDir()
	createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
		seedFileCallersFixture(t, db, "wt-13439", wtRoot)
	})

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	})

	t.Run("repro_four_callers_distinct_lines_and_synthetic_fields", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "demo.ts:function:target", 1, 20, 0)
		if err != nil {
			t.Fatalf("GetCallers(target) error = %v", err)
		}
		if total != 4 || len(hits) != 4 {
			t.Fatalf("GetCallers(target) = len %d, total %d; want 4, 4 (hits=%+v)", len(hits), total, hits)
		}

		gotLines := []int{hits[0].CallLine, hits[1].CallLine, hits[2].CallLine, hits[3].CallLine}
		wantLines := []int{2, 3, 4, 5}
		if !slices.Equal(gotLines, wantLines) {
			t.Fatalf("call lines = %v, want %v", gotLines, wantLines)
		}
		if hits[0].Symbol.UID != "demo.ts:function:refresh" || hits[0].Symbol.Kind != "function" {
			t.Fatalf("hit[0] = %+v, want demo.ts:function:refresh", hits[0])
		}
		for i, wantLine := range []int{3, 4, 5} {
			h := hits[i+1]
			if h.Symbol.UID != "file:demo.ts" ||
				h.Symbol.Path != "demo.ts" ||
				h.Symbol.Qualified != "demo.ts" ||
				h.Symbol.Name != "demo.ts" ||
				h.Symbol.Kind != "file" ||
				h.Symbol.StartLine != wantLine ||
				h.Symbol.EndLine != wantLine ||
				h.Symbol.Language != "typescript" ||
				h.Symbol.Extractor != ExtractorTreeSitter ||
				h.Symbol.ContentHash != "h-demo" ||
				h.Symbol.ModulePath != "." ||
				h.AllHopsSCIP {
				t.Errorf("hit[%d] synthetic file symbol mismatch: %+v", i+1, h)
			}
		}

		nested, nestedTotal, err := store.GetCallers(ctx, "src/ui/page.tsx:function:nestedTarget", 1, 20, 0)
		if err != nil || nestedTotal != 1 || len(nested) != 1 {
			t.Fatalf("GetCallers(nestedTarget) = (%+v, %d, %v)", nested, nestedTotal, err)
		}
		if nested[0].Symbol.Name != "page.tsx" || nested[0].Symbol.ModulePath != "src/ui" ||
			nested[0].Symbol.Path != "src/ui/page.tsx" || nested[0].Symbol.Language != "tsx" ||
			nested[0].Symbol.ContentHash != "h-page" || nested[0].CallLine != 11 {
			t.Fatalf("nested file:* hit mismatch: %+v", nested[0])
		}
	})

	t.Run("file_scope_map_and_iife_calls_visible", func(t *testing.T) {
		for _, tc := range []struct {
			uid  string
			line int
		}{
			{"app.ts:function:mapTarget", 10},
			{"app.ts:function:iifeTarget", 20},
		} {
			hits, total, err := store.GetCallers(ctx, tc.uid, 1, 20, 0)
			if err != nil || total != 1 || len(hits) != 1 {
				t.Fatalf("GetCallers(%s) = (%+v, %d, %v), want 1", tc.uid, hits, total, err)
			}
			if hits[0].Symbol.UID != "file:app.ts" || hits[0].CallLine != tc.line || hits[0].Symbol.Kind != "file" {
				t.Fatalf("GetCallers(%s) hit = %+v, want file:app.ts line %d", tc.uid, hits[0], tc.line)
			}
		}
	})

	t.Run("references_anchor_dedup_no_recursion_no_callees_no_scip", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "app.ts:function:refTarget", 3, 20, 0)
		if err != nil {
			t.Fatalf("GetCallers(refTarget) error = %v", err)
		}
		if total != 4 || len(hits) != 4 {
			t.Fatalf("GetCallers(refTarget) = len %d, total %d; want 4 (handler, bothFn, callerMid, file:Page.astro); hits=%+v",
				len(hits), total, hits)
		}
		gotUIDs := make([]string, 0, len(hits))
		for _, h := range hits {
			gotUIDs = append(gotUIDs, h.Symbol.UID)
		}
		for _, want := range []string{
			"file:Page.astro",
			"app.ts:function:handler",
			"app.ts:function:bothFn",
			"app.ts:function:callerMid",
		} {
			if !slices.Contains(gotUIDs, want) {
				t.Errorf("missing expected caller %s in %v", want, gotUIDs)
			}
		}
		for _, forbidden := range []string{"app.ts:function:outerRef", "app.ts:function:outerRefToCall"} {
			if slices.Contains(gotUIDs, forbidden) {
				t.Errorf("REFERENCES must not recurse past depth 1; unexpectedly got %s in %v", forbidden, gotUIDs)
			}
		}

		// REFERENCES must not appear in GetCallees or FindCallChains.
		callees, cTotal, err := store.GetCallees(ctx, "app.ts:function:handler", 3, 20, 0)
		if err != nil || cTotal != 0 || len(callees) != 0 {
			t.Fatalf("GetCallees(handler) = (%+v, %d, %v), want empty (REFERENCES excluded)", callees, cTotal, err)
		}
		chains, chTotal, err := store.FindCallChains(ctx, "app.ts:function:handler", "app.ts:function:refTarget", 3, 10, 0)
		if err != nil || chTotal != 0 || len(chains) != 0 {
			t.Fatalf("FindCallChains(handler->refTarget) = (%+v, %d, %v), want empty", chains, chTotal, err)
		}

		// SCIP REFERENCES must never claim AllHopsSCIP.
		scipRefHits, scipTotal, err := store.GetCallers(ctx, "app.ts:function:scipRefTarget", 1, 20, 0)
		if err != nil || scipTotal != 1 || len(scipRefHits) != 1 {
			t.Fatalf("GetCallers(scipRefTarget) = (%+v, %d, %v), want 1", scipRefHits, scipTotal, err)
		}
		if scipRefHits[0].AllHopsSCIP {
			t.Fatalf("SCIP REFERENCES hit promoted AllHopsSCIP=true: %+v", scipRefHits[0])
		}
	})

	t.Run("max_depth_3_file_caller_terminates_and_registrant_depth2_via_calls", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "demo.ts:function:depthTarget", 3, 20, 0)
		if err != nil {
			t.Fatalf("GetCallers(depthTarget) error = %v", err)
		}
		if total != 3 || len(hits) != 3 {
			t.Fatalf("GetCallers(depthTarget) = len %d, total %d; want 3; hits=%+v", len(hits), total, hits)
		}
		byUID := make(map[string]TraversalHit, len(hits))
		for _, h := range hits {
			byUID[h.Symbol.UID] = h
		}
		if byUID["file:demo.ts"].Depth != 1 || byUID["file:demo.ts"].CallLine != 7 {
			t.Errorf("file:demo.ts hit = %+v, want depth=1 line=7", byUID["file:demo.ts"])
		}
		if byUID["demo.ts:function:registrant"].Depth != 1 || byUID["demo.ts:function:registrant"].AllHopsSCIP {
			t.Errorf("registrant hit = %+v, want depth=1 AllHopsSCIP=false", byUID["demo.ts:function:registrant"])
		}
		if byUID["demo.ts:function:outerCaller"].Depth != 2 || byUID["demo.ts:function:outerCaller"].AllHopsSCIP {
			t.Errorf("outerCaller hit = %+v, want depth=2 AllHopsSCIP=false", byUID["demo.ts:function:outerCaller"])
		}
	})

	t.Run("pagination_over_four_caller_repro", func(t *testing.T) {
		p1, t1, err := store.GetCallers(ctx, "demo.ts:function:target", 1, 2, 0)
		if err != nil || t1 != 4 || len(p1) != 2 {
			t.Fatalf("page 1 = (%+v, %d, %v), want len=2 total=4", p1, t1, err)
		}
		p2, t2, err := store.GetCallers(ctx, "demo.ts:function:target", 1, 2, 2)
		if err != nil || t2 != 4 || len(p2) != 2 {
			t.Fatalf("page 2 = (%+v, %d, %v), want len=2 total=4", p2, t2, err)
		}
		p3, t3, err := store.GetCallers(ctx, "demo.ts:function:target", 1, 2, 4)
		if err != nil || t3 != 4 || len(p3) != 0 {
			t.Fatalf("page 3 = (%+v, %d, %v), want len=0 total=4", p3, t3, err)
		}
		gotLines := []int{p1[0].CallLine, p1[1].CallLine, p2[0].CallLine, p2[1].CallLine}
		if !slices.Equal(gotLines, []int{2, 3, 4, 5}) {
			t.Fatalf("paginated lines = %v, want [2 3 4 5]", gotLines)
		}
	})

	t.Run("dangling_non_file_uid_dropped", func(t *testing.T) {
		callers, total, err := store.GetCallers(ctx, "demo.ts:function:danglingTarget", 2, 20, 0)
		if err != nil || total != 0 || len(callers) != 0 {
			t.Fatalf("GetCallers(danglingTarget) = (%+v, %d, %v), want 0", callers, total, err)
		}
		callees, cTotal, err := store.GetCallees(ctx, "demo.ts:function:danglingTarget", 2, 20, 0)
		if err != nil || cTotal != 0 || len(callees) != 0 {
			t.Fatalf("GetCallees(danglingTarget) = (%+v, %d, %v), want 0", callees, cTotal, err)
		}
	})
}

func TestFindDeadCode410CandidatesPaginationAndDecoratorFilter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "dead_410.sqlite")
	wtRoot := t.TempDir()
	const (
		wantTotal     = 410
		decoratedRows = 25
	)
	createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
		mustExec := func(q string, args ...any) {
			t.Helper()
			if _, err := db.Exec(q, args...); err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
		const wtID = "wt-dead-410"
		mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '1')`, wtID)
		mustExec(
			`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at)
			 VALUES (?, ?, ?, 'head13584', '2026-04-01T00:00:00Z')`,
			wtID, wtRoot, wtRoot,
		)
		mustExec(
			`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at)
			 VALUES (?, 'src/lib.rs', 'h-rust', 'rust', 'tree_sitter', 1000, 10000, 1000, '2026-04-01T00:00:00Z')`,
			wtID,
		)
		for i := range wantTotal {
			uid := fmt.Sprintf("src/lib.rs:function:dead_fn_%03d", i)
			name := fmt.Sprintf("dead_fn_%03d", i)
			mustExec(
				`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash)
				 VALUES (?, ?, 'src/lib.rs', ?, ?, 'function', 'rust', 'tree_sitter', 0, 0, ?, ?, ?, '', 'src', 'h-rust')`,
				wtID, uid, name, "crate::"+name, i+1, i+1, fmt.Sprintf("fn %s()", name),
			)
		}
		for i := range decoratedRows {
			uid := fmt.Sprintf("src/lib.rs:function:route_fn_%02d", i)
			name := fmt.Sprintf("route_fn_%02d", i)
			line := wantTotal + i + 1
			mustExec(
				`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash)
				 VALUES (?, ?, 'src/lib.rs', ?, ?, 'function', 'rust', 'tree_sitter', 1, 0, ?, ?, ?, '', 'src', 'h-rust')`,
				wtID, uid, name, "crate::"+name, line, line, fmt.Sprintf("#[route] pub fn %s()", name),
			)
		}
	})

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	})

	seen := make(map[string]struct{}, wantTotal)
	for _, tc := range []struct {
		offset    int
		limit     int
		wantCount int
	}{
		{0, 200, 200},
		{200, 200, 200},
		{400, 200, 10},
	} {
		res, err := store.FindDeadCode(ctx, DeadCodeQuery{
			ExcludeDecoratedWith: []string{"#[route]"},
			Limit:                tc.limit,
			Offset:               tc.offset,
		})
		if err != nil {
			t.Fatalf("FindDeadCode(offset=%d) error = %v", tc.offset, err)
		}
		if res.Total != wantTotal || len(res.Items) != tc.wantCount {
			t.Fatalf("FindDeadCode(offset=%d, limit=%d) = len %d, total %d; want %d, %d",
				tc.offset, tc.limit, len(res.Items), res.Total, tc.wantCount, wantTotal)
		}
		for _, item := range res.Items {
			if _, dup := seen[item.UID]; dup {
				t.Fatalf("duplicate UID across pages: %s", item.UID)
			}
			seen[item.UID] = struct{}{}
		}
	}
	if len(seen) != wantTotal {
		t.Fatalf("collected %d unique dead items, want %d", len(seen), wantTotal)
	}

	// Verify arbitrary limit invariant len(items) == min(limit, total-offset).
	unfiltered, err := store.FindDeadCode(ctx, DeadCodeQuery{Limit: 73, Offset: 400})
	if err != nil {
		t.Fatalf("FindDeadCode(unfiltered) error = %v", err)
	}
	wantUnfilteredTotal := wantTotal + decoratedRows
	if unfiltered.Total != wantUnfilteredTotal || len(unfiltered.Items) != wantUnfilteredTotal-400 {
		t.Fatalf("unfiltered = len %d, total %d; want %d, %d",
			len(unfiltered.Items), unfiltered.Total, wantUnfilteredTotal-400, wantUnfilteredTotal)
	}
}
