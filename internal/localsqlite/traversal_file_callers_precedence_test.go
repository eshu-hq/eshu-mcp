// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func seedPrecedenceFixture(t *testing.T, db *sql.DB, wtID, wtRoot string) {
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
		 VALUES (?, ?, ?, 'head13439r1', '2026-04-01T00:00:00Z')`,
		wtID, wtRoot, wtRoot,
	)

	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
		(?, 'src/app.ts', 'h-app', 'typescript', 'tree_sitter', 40, 400, 1000, '2026-04-01T00:00:00Z'),
		(?, 'src/foo.ts', 'h-foo', 'typescript', 'tree_sitter', 20, 200, 1000, '2026-04-01T00:00:00Z'),
		(?, 'src/foo.test.ts', 'h-footest', 'typescript', 'tree_sitter', 20, 200, 1000, '2026-04-01T00:00:00Z'),
		(?, 'src/upper.ts', 'h-upper', 'typescript', 'tree_sitter', 10, 100, 1000, '2026-04-01T00:00:00Z')`,
		wtID, wtID, wtID, wtID,
	)

	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		(?, 'src/app.ts:function:targetFn', 'src/app.ts', 'targetFn', 'app.targetFn', 'function', 'typescript', 'tree_sitter', 1, 0, 1, 4, 'function targetFn()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:callerF1', 'src/app.ts', 'callerF1', 'app.callerF1', 'function', 'typescript', 'tree_sitter', 1, 0, 5, 12, 'function callerF1()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:tieTarget', 'src/app.ts', 'tieTarget', 'app.tieTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 13, 15, 'function tieTarget()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:tieCaller', 'src/app.ts', 'tieCaller', 'app.tieCaller', 'function', 'typescript', 'tree_sitter', 1, 0, 16, 18, 'function tieCaller()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:revTieTarget', 'src/app.ts', 'revTieTarget', 'app.revTieTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 19, 21, 'function revTieTarget()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:revTieCaller', 'src/app.ts', 'revTieCaller', 'app.revTieCaller', 'function', 'typescript', 'tree_sitter', 1, 0, 22, 24, 'function revTieCaller()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:diamondTarget', 'src/app.ts', 'diamondTarget', 'app.diamondTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 25, 26, 'function diamondTarget()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:diamondMidA', 'src/app.ts', 'diamondMidA', 'app.diamondMidA', 'function', 'typescript', 'tree_sitter', 1, 0, 27, 28, 'function diamondMidA()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:diamondMidB', 'src/app.ts', 'diamondMidB', 'app.diamondMidB', 'function', 'typescript', 'tree_sitter', 1, 0, 29, 30, 'function diamondMidB()', '', 'src', 'h-app'),
		(?, 'src/app.ts:function:diamondTop', 'src/app.ts', 'diamondTop', 'app.diamondTop', 'function', 'typescript', 'tree_sitter', 1, 0, 31, 32, 'function diamondTop()', '', 'src', 'h-app'),
		(?, 'src/foo.ts:function:fooTarget', 'src/foo.ts', 'fooTarget', 'foo.fooTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 1, 4, 'function fooTarget()', '', 'src', 'h-foo'),
		(?, 'src/upper.ts:function:caseTarget', 'src/upper.ts', 'caseTarget', 'upper.caseTarget', 'function', 'typescript', 'tree_sitter', 1, 0, 1, 4, 'function caseTarget()', '', 'src', 'h-upper')`,
		wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID,
	)

	mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		-- Mixed CALLS(scip, L5) + REFERENCES(same_file, L9) from same function callerF1
		-- Insert REFERENCES first to ensure selection is not insertion-order dependent.
		(?, 'src/app.ts:function:callerF1', 'src/app.ts:function:targetFn', 'REFERENCES', 'src/app.ts', 9, 'same_file'),
		(?, 'src/app.ts:function:callerF1', 'src/app.ts:function:targetFn', 'CALLS', 'src/app.ts', 5, 'scip'),
		-- Mixed CALLS(scip, L12) + REFERENCES(same_file, L12) from same file:src/app.ts at same line
		(?, 'file:src/app.ts', 'src/app.ts:function:targetFn', 'REFERENCES', 'src/app.ts', 12, 'same_file'),
		(?, 'file:src/app.ts', 'src/app.ts:function:targetFn', 'CALLS', 'src/app.ts', 12, 'scip'),
		-- Deterministic tie: CALLS(same_file, L17) + REFERENCES(import_binding, L17) on same line
		(?, 'src/app.ts:function:tieCaller', 'src/app.ts:function:tieTarget', 'REFERENCES', 'src/app.ts', 17, 'import_binding'),
		(?, 'src/app.ts:function:tieCaller', 'src/app.ts:function:tieTarget', 'CALLS', 'src/app.ts', 17, 'same_file'),
		-- Reverse method tie: CALLS(import_binding, L23) + REFERENCES(scip, L23) -> CALLS still wins, all_scip=false
		(?, 'src/app.ts:function:revTieCaller', 'src/app.ts:function:revTieTarget', 'REFERENCES', 'src/app.ts', 23, 'scip'),
		(?, 'src/app.ts:function:revTieCaller', 'src/app.ts:function:revTieTarget', 'CALLS', 'src/app.ts', 23, 'import_binding'),
		-- Upstream diamond CALLS: one pure SCIP path + one heuristic CALLS path at same depth 2
		(?, 'src/app.ts:function:diamondMidA', 'src/app.ts:function:diamondTarget', 'CALLS', 'src/app.ts', 27, 'scip'),
		(?, 'src/app.ts:function:diamondTop', 'src/app.ts:function:diamondMidA', 'CALLS', 'src/app.ts', 31, 'scip'),
		(?, 'src/app.ts:function:diamondMidB', 'src/app.ts:function:diamondTarget', 'CALLS', 'src/app.ts', 29, 'same_file'),
		(?, 'src/app.ts:function:diamondTop', 'src/app.ts:function:diamondMidB', 'CALLS', 'src/app.ts', 32, 'scip'),
		-- Synthetic file:* test vs production callers
		(?, 'file:src/foo.test.ts', 'src/foo.ts:function:fooTarget', 'REFERENCES', 'src/foo.test.ts', 8, 'import_binding'),
		(?, 'file:src/foo.ts', 'src/foo.ts:function:fooTarget', 'CALLS', 'src/foo.ts', 12, 'same_file'),
		-- Uppercase FILE: prefix must NOT be treated as synthetic file:*
		(?, 'FILE:upper.ts', 'src/upper.ts:function:caseTarget', 'CALLS', 'src/upper.ts', 2, 'same_file')`,
		wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID,
	)
}

func TestGetCallersPrecedenceSCIPCaseAndSyntheticIsTest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "precedence.sqlite")
	wtRoot := t.TempDir()
	createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
		seedPrecedenceFixture(t, db, "wt-precedence", wtRoot)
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

	t.Run("calls_scip_beats_references_same_file_for_function_and_file_caller", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "src/app.ts:function:targetFn", 1, 20, 0)
		if err != nil || total != 2 || len(hits) != 2 {
			t.Fatalf("GetCallers(targetFn) = (%+v, %d, %v), want 2", hits, total, err)
		}
		byUID := make(map[string]TraversalHit, len(hits))
		for _, h := range hits {
			byUID[h.Symbol.UID] = h
		}

		fnHit, ok := byUID["src/app.ts:function:callerF1"]
		if !ok {
			t.Fatalf("missing callerF1 in %+v", hits)
		}
		if fnHit.ResolutionMethod != ResolutionSCIP || fnHit.CallLine != 5 || !fnHit.AllHopsSCIP {
			t.Fatalf("callerF1 hit = %+v, want method=scip line=5 AllHopsSCIP=true", fnHit)
		}

		fileHit, ok := byUID["file:src/app.ts"]
		if !ok {
			t.Fatalf("missing file:src/app.ts in %+v", hits)
		}
		if fileHit.ResolutionMethod != ResolutionSCIP || fileHit.CallLine != 12 || !fileHit.AllHopsSCIP {
			t.Fatalf("file:src/app.ts hit = %+v, want method=scip line=12 AllHopsSCIP=true", fileHit)
		}
	})

	t.Run("deterministic_calls_over_references_tie_breaking", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "src/app.ts:function:tieTarget", 1, 20, 0)
		if err != nil || total != 1 || len(hits) != 1 {
			t.Fatalf("GetCallers(tieTarget) = (%+v, %d, %v), want 1", hits, total, err)
		}
		if hits[0].ResolutionMethod != ResolutionSameFile || hits[0].CallLine != 17 || hits[0].AllHopsSCIP {
			t.Fatalf("tieCaller hit = %+v, want method=same_file line=17 AllHopsSCIP=false", hits[0])
		}

		revHits, revTotal, err := store.GetCallers(ctx, "src/app.ts:function:revTieTarget", 1, 20, 0)
		if err != nil || revTotal != 1 || len(revHits) != 1 {
			t.Fatalf("GetCallers(revTieTarget) = (%+v, %d, %v), want 1", revHits, revTotal, err)
		}
		if revHits[0].ResolutionMethod != ResolutionImportBinding || revHits[0].CallLine != 23 || revHits[0].AllHopsSCIP {
			t.Fatalf("revTieCaller hit = %+v, want method=import_binding line=23 AllHopsSCIP=false", revHits[0])
		}
	})

	t.Run("diamond_calls_keeps_conservative_all_hops_scip_false", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "src/app.ts:function:diamondTarget", 3, 20, 0)
		if err != nil || total != 3 || len(hits) != 3 {
			t.Fatalf("GetCallers(diamondTarget) = (%+v, %d, %v), want 3", hits, total, err)
		}
		byUID := make(map[string]TraversalHit, len(hits))
		for _, h := range hits {
			byUID[h.Symbol.UID] = h
		}
		top := byUID["src/app.ts:function:diamondTop"]
		if top.Depth != 2 || top.AllHopsSCIP || top.ResolutionMethod != ResolutionSCIP || top.CallLine != 31 {
			t.Fatalf("diamondTop = %+v, want depth=2 AllHopsSCIP=false method=scip line=31", top)
		}
	})

	t.Run("uppercase_FILE_prefix_dropped_case_sensitively", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "src/upper.ts:function:caseTarget", 1, 20, 0)
		if err != nil || total != 0 || len(hits) != 0 {
			t.Fatalf("GetCallers(caseTarget) = (%+v, %d, %v), want 0 (FILE:upper.ts dropped)", hits, total, err)
		}
	})

	t.Run("synthetic_file_caller_sets_is_test_from_path", func(t *testing.T) {
		hits, total, err := store.GetCallers(ctx, "src/foo.ts:function:fooTarget", 1, 20, 0)
		if err != nil || total != 2 || len(hits) != 2 {
			t.Fatalf("GetCallers(fooTarget) = (%+v, %d, %v), want 2", hits, total, err)
		}
		byUID := make(map[string]TraversalHit, len(hits))
		for _, h := range hits {
			byUID[h.Symbol.UID] = h
		}
		if !byUID["file:src/foo.test.ts"].Symbol.IsTest {
			t.Errorf("file:src/foo.test.ts Symbol.IsTest = false, want true")
		}
		if byUID["file:src/foo.ts"].Symbol.IsTest {
			t.Errorf("file:src/foo.ts Symbol.IsTest = true, want false")
		}
	})
}

func TestIsSyntheticTestFilePath(t *testing.T) {
	t.Parallel()

	cases := []struct {
		path string
		want bool
	}{
		{"", false},
		{"src/foo.ts", false},
		{"src/contest.java", false},
		{"src/testing/helper.ts", false},
		{"pkg/core/core_test.go", true},
		{"src/foo.test.ts", true},
		{"src/foo.spec.tsx", true},
		{"pkg/test_auth.py", true},
		{"pkg/auth_test.py", true},
		{"src/AuthTest.java", true},
		{"src/AuthTest.kt", true},
		{"src/AuthTests.cs", true},
		{"src/AuthTests.swift", true},
		{"spec/auth_spec.rb", true},
		{"tests/helpers.ts", true},
		{"src/__tests__/setup.js", true},
		{"src/test/fixture.ts", true},
		{"src\\__tests__\\win.ts", true},
	}
	for _, tc := range cases {
		if got := isSyntheticTestFilePath(tc.path); got != tc.want {
			t.Errorf("isSyntheticTestFilePath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}
