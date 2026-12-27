// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func seedSCIPGraphFixture(
	t *testing.T,
	db *sql.DB,
	wtID, wtRoot string,
	edges [][4]string, // [source_uid, target_uid, source_path, resolution_method]
	scipCoveredMeta string,
) {
	t.Helper()
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '1')`, wtID)
	if scipCoveredMeta != "" {
		mustExec(`INSERT INTO meta(key, value) VALUES ('scip_covered_files:' || ?, ?)`, wtID, scipCoveredMeta)
	}
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, 'head123', '2026-04-01T00:00:00Z')`,
		wtID, wtRoot, wtRoot)

	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
		(?, 'pkg/a.go', 'ha', 'go', 'go_ast', 20, 200, 1000, '2026-04-01T00:00:00Z'),
		(?, 'pkg/b.go', 'hb', 'go', 'go_ast', 20, 200, 1000, '2026-04-01T00:00:00Z'),
		(?, 'pkg/c.go', 'hc', 'go', 'go_ast', 20, 200, 1000, '2026-04-01T00:00:00Z')`,
		wtID, wtID, wtID)

	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		(?, 'uid:A', 'pkg/a.go', 'A', 'pkg.A', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func A()', '', 'pkg', 'ha'),
		(?, 'uid:B', 'pkg/b.go', 'B', 'pkg.B', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func B()', '', 'pkg', 'hb'),
		(?, 'uid:B2', 'pkg/b.go', 'B2', 'pkg.B2', 'function', 'go', 'go_ast', 1, 0, 12, 20, 'func B2()', '', 'pkg', 'hb'),
		(?, 'uid:C', 'pkg/c.go', 'C', 'pkg.C', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func C()', '', 'pkg', 'hc')`,
		wtID, wtID, wtID, wtID)

	for i, e := range edges {
		mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES (?, ?, ?, 'CALLS', ?, ?, ?)`,
			wtID, e[0], e[1], e[2], i+1, e[3])
	}
}

func TestWalkCallsCTEPathWideSCIPProvenance(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("depth-2 pure SCIP path marks every hop AllHopsSCIP true", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "pure_scip.sqlite")
		wtRoot := t.TempDir()
		createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
			seedSCIPGraphFixture(t, db, "wt1", wtRoot, [][4]string{
				{"uid:A", "uid:B", "pkg/a.go", ResolutionSCIP},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionSCIP},
			}, `["pkg/a.go","pkg/b.go","pkg/c.go"]`)
		})

		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		callees, total, err := store.GetCallees(ctx, "uid:A", 3, 20, 0)
		if err != nil || total != 2 || len(callees) != 2 {
			t.Fatalf("GetCallees(A) = (%+v, %d, %v)", callees, total, err)
		}
		for _, hit := range callees {
			if !hit.AllHopsSCIP {
				t.Errorf("GetCallees(A) hit %s (depth=%d) AllHopsSCIP = false, want true", hit.Symbol.UID, hit.Depth)
			}
		}

		callers, total, err := store.GetCallers(ctx, "uid:C", 3, 20, 0)
		if err != nil || total != 2 || len(callers) != 2 {
			t.Fatalf("GetCallers(C) = (%+v, %d, %v)", callers, total, err)
		}
		for _, hit := range callers {
			if !hit.AllHopsSCIP {
				t.Errorf("GetCallers(C) hit %s (depth=%d) AllHopsSCIP = false, want true", hit.Symbol.UID, hit.Depth)
			}
		}

		// Verify wire JSON omits AllHopsSCIP.
		raw, err := json.Marshal(callees[0])
		if err != nil {
			t.Fatalf("json.Marshal(hit): %v", err)
		}
		if strings.Contains(string(raw), "AllHopsSCIP") || strings.Contains(string(raw), "all_hops_scip") {
			t.Fatalf("TraversalHit JSON leaked internal field: %s", string(raw))
		}
	})

	t.Run("depth-2 mixed path A --scip--> B --same_file--> C keeps AllHopsSCIP false across hops", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "mixed_scip.sqlite")
		wtRoot := t.TempDir()
		createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
			seedSCIPGraphFixture(t, db, "wt1", wtRoot, [][4]string{
				{"uid:A", "uid:B", "pkg/a.go", ResolutionSCIP},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionSameFile},
			}, "")
		})

		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		// Downstream from A: B is depth-1 SCIP (true), C is depth-2 mixed (false).
		callees, total, err := store.GetCallees(ctx, "uid:A", 3, 20, 0)
		if err != nil || total != 2 || len(callees) != 2 {
			t.Fatalf("GetCallees(A) = (%+v, %d, %v)", callees, total, err)
		}
		byUID := make(map[string]TraversalHit, len(callees))
		for _, h := range callees {
			byUID[h.Symbol.UID] = h
		}
		if !byUID["uid:B"].AllHopsSCIP {
			t.Errorf("GetCallees(A) hit B AllHopsSCIP = false, want true")
		}
		if byUID["uid:C"].AllHopsSCIP {
			t.Errorf("GetCallees(A) hit C AllHopsSCIP = true, want false (mixed path)")
		}

		// Upstream from C: B is depth-1 same_file (false), A is depth-2 where hop 2 is scip
		// but hop 1 was same_file, so A MUST have AllHopsSCIP == false!
		callers, total, err := store.GetCallers(ctx, "uid:C", 3, 20, 0)
		if err != nil || total != 2 || len(callers) != 2 {
			t.Fatalf("GetCallers(C) = (%+v, %d, %v)", callers, total, err)
		}
		for _, h := range callers {
			if h.AllHopsSCIP {
				t.Errorf("GetCallers(C) hit %s (depth=%d, via=%s) AllHopsSCIP = true, want false", h.Symbol.UID, h.Depth, h.ResolutionMethod)
			}
		}
	})

	t.Run("diamond paths: shorter SCIP wins, tied shortest mixed stays false", func(t *testing.T) {
		// Case 1: depth-1 SCIP A->C plus depth-2 heuristic A->B->C => C at depth 1 is SCIP.
		dbPath1 := filepath.Join(t.TempDir(), "diamond_short_scip.sqlite")
		wtRoot := t.TempDir()
		createFixtureDB(t, dbPath1, 1, func(db *sql.DB) {
			seedSCIPGraphFixture(t, db, "wt1", wtRoot, [][4]string{
				{"uid:A", "uid:C", "pkg/a.go", ResolutionSCIP},
				{"uid:A", "uid:B", "pkg/a.go", ResolutionSameFile},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionSameFile},
			}, "")
		})
		store1, err := Open(ctx, dbPath1)
		if err != nil {
			t.Fatalf("Open(1) error = %v", err)
		}
		defer func() {
			if closeErr := store1.Close(); closeErr != nil {
				t.Errorf("store1.Close(): %v", closeErr)
			}
		}()

		callees1, _, err := store1.GetCallees(ctx, "uid:A", 3, 20, 0)
		if err != nil {
			t.Fatalf("GetCallees(1) error = %v", err)
		}
		byUID1 := make(map[string]TraversalHit, len(callees1))
		for _, h := range callees1 {
			byUID1[h.Symbol.UID] = h
		}
		if byUID1["uid:C"].Depth != 1 || !byUID1["uid:C"].AllHopsSCIP {
			t.Errorf("diamond shorter SCIP: C = %+v, want depth=1 AllHopsSCIP=true", byUID1["uid:C"])
		}

		// Case 2: tied depth-2 paths: A --scip--> B --scip--> C AND A --scip--> B2 --same_file--> C.
		// Because a shortest-depth path to C is non-SCIP, C MUST NOT claim AllHopsSCIP=true.
		dbPath2 := filepath.Join(t.TempDir(), "diamond_tied_mixed.sqlite")
		createFixtureDB(t, dbPath2, 1, func(db *sql.DB) {
			seedSCIPGraphFixture(t, db, "wt1", wtRoot, [][4]string{
				{"uid:A", "uid:B", "pkg/a.go", ResolutionSCIP},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionSCIP},
				{"uid:A", "uid:B2", "pkg/a.go", ResolutionSCIP},
				{"uid:B2", "uid:C", "pkg/b.go", ResolutionSameFile},
			}, "")
		})
		store2, err := Open(ctx, dbPath2)
		if err != nil {
			t.Fatalf("Open(2) error = %v", err)
		}
		defer func() {
			if closeErr := store2.Close(); closeErr != nil {
				t.Errorf("store2.Close(): %v", closeErr)
			}
		}()

		callees2, _, err := store2.GetCallees(ctx, "uid:A", 3, 20, 0)
		if err != nil {
			t.Fatalf("GetCallees(2) error = %v", err)
		}
		byUID2 := make(map[string]TraversalHit, len(callees2))
		for _, h := range callees2 {
			byUID2[h.Symbol.UID] = h
		}
		if byUID2["uid:C"].Depth != 2 || byUID2["uid:C"].AllHopsSCIP {
			t.Errorf("diamond tied mixed: C = %+v, want depth=2 AllHopsSCIP=false", byUID2["uid:C"])
		}
	})
}

func TestStatusReadsSCIPCoveredFilesMeta(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []struct {
		name        string
		metaValue   string
		wantCovered []string
		wantAll     bool
	}{
		{
			name:        "all indexed files covered via JSON array",
			metaValue:   `["pkg/c.go","pkg/a.go","pkg/b.go"]`,
			wantCovered: []string{"pkg/a.go", "pkg/b.go", "pkg/c.go"},
			wantAll:     true,
		},
		{
			name:        "all indexed files covered via newline-delimited list",
			metaValue:   "pkg/a.go\npkg/b.go\npkg/c.go\n",
			wantCovered: []string{"pkg/a.go", "pkg/b.go", "pkg/c.go"},
			wantAll:     true,
		},
		{
			name:        "partial coverage leaves AllFilesSCIPCovered false",
			metaValue:   `["pkg/a.go","pkg/b.go"]`,
			wantCovered: []string{"pkg/a.go", "pkg/b.go"},
			wantAll:     false,
		},
		{
			name:        "stale extra entry with missing indexed file stays false",
			metaValue:   `["pkg/a.go","pkg/b.go","pkg/deleted.go"]`,
			wantCovered: []string{"pkg/a.go", "pkg/b.go", "pkg/deleted.go"},
			wantAll:     false,
		},
		{
			name:        "missing meta key leaves coverage empty and false",
			metaValue:   "",
			wantCovered: nil,
			wantAll:     false,
		},
		{
			name:        "malformed JSON fails closed to false",
			metaValue:   `["pkg/a.go",`,
			wantCovered: nil,
			wantAll:     false,
		},
		{
			name:        "empty JSON array and dot/blank normalization",
			metaValue:   `["", ".", "./pkg/a.go", "pkg/a.go", "pkg/b.go", "pkg/c.go"]`,
			wantCovered: []string{"pkg/a.go", "pkg/b.go", "pkg/c.go"},
			wantAll:     true,
		},
		{
			name:        "empty JSON array leaves coverage empty and false",
			metaValue:   `[]`,
			wantCovered: nil,
			wantAll:     false,
		},
		{
			name:        "non-array JSON object fails closed without polluting covered files",
			metaValue:   `{"files":["pkg/a.go"]}`,
			wantCovered: nil,
			wantAll:     false,
		},
		{
			name:        "JSON string or null fails closed without polluting covered files",
			metaValue:   `null`,
			wantCovered: nil,
			wantAll:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "status.sqlite")
			wtRoot := t.TempDir()
			createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
				seedSCIPGraphFixture(t, db, "wt1", wtRoot, nil, tc.metaValue)
			})
			store, err := Open(ctx, dbPath)
			if err != nil {
				t.Fatalf("Open() error = %v", err)
			}
			defer func() {
				if closeErr := store.Close(); closeErr != nil {
					t.Errorf("store.Close(): %v", closeErr)
				}
			}()

			st, err := store.Status(ctx)
			if err != nil {
				t.Fatalf("Status() error = %v", err)
			}
			if st.AllFilesSCIPCovered != tc.wantAll {
				t.Errorf("AllFilesSCIPCovered = %v, want %v", st.AllFilesSCIPCovered, tc.wantAll)
			}
			if !slices.Equal(st.SCIPCoveredFiles, tc.wantCovered) {
				t.Errorf("SCIPCoveredFiles = %v, want %v", st.SCIPCoveredFiles, tc.wantCovered)
			}
		})
	}
}
