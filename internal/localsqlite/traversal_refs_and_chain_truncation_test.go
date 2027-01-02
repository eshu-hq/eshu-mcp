// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
)

func TestGetCallersDepth1ReferencesNeverRecurse(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	methods := []string{
		ResolutionSameFile,
		ResolutionCompilerGo,
		ResolutionSCIP,
	}

	for _, method := range methods {
		t.Run("references_stop_at_depth_1_under_"+method, func(t *testing.T) {
			t.Parallel()
			dbPath := filepath.Join(t.TempDir(), "refs_"+method+".sqlite")
			wtRoot := t.TempDir()
			createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
				mustExec := func(q string, args ...any) {
					t.Helper()
					if _, err := db.Exec(q, args...); err != nil {
						t.Fatalf("exec %q: %v", q, err)
					}
				}
				const wtID = "wt-refs-192"
				mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '1')`, wtID)
				mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, 'head192', '2026-04-01T00:00:00Z')`, wtID, wtRoot, wtRoot)
				mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
					(?, 'pkg/cfg.go', 'h-cfg', 'go', 'go_ast', 60, 600, 1000, '2026-04-01T00:00:00Z')`, wtID)
				mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
					(?, 'uid:TargetCfg', 'pkg/cfg.go', 'TargetCfg', 'pkg.TargetCfg', 'variable', 'go', 'go_ast', 1, 0, 1, 2, 'var TargetCfg', '', 'pkg', 'h-cfg'),
					(?, 'uid:MidUser', 'pkg/cfg.go', 'MidUser', 'pkg.MidUser', 'function', 'go', 'go_ast', 1, 0, 5, 10, 'func MidUser()', '', 'pkg', 'h-cfg'),
					(?, 'uid:OuterCaller', 'pkg/cfg.go', 'OuterCaller', 'pkg.OuterCaller', 'function', 'go', 'go_ast', 1, 0, 12, 16, 'func OuterCaller()', '', 'pkg', 'h-cfg'),
					(?, 'uid:TargetFn', 'pkg/cfg.go', 'TargetFn', 'pkg.TargetFn', 'function', 'go', 'go_ast', 1, 0, 20, 25, 'func TargetFn()', '', 'pkg', 'h-cfg'),
					(?, 'uid:MidCaller', 'pkg/cfg.go', 'MidCaller', 'pkg.MidCaller', 'function', 'go', 'go_ast', 1, 0, 27, 32, 'func MidCaller()', '', 'pkg', 'h-cfg'),
					(?, 'uid:OuterCallCaller', 'pkg/cfg.go', 'OuterCallCaller', 'pkg.OuterCallCaller', 'function', 'go', 'go_ast', 1, 0, 34, 38, 'func OuterCallCaller()', '', 'pkg', 'h-cfg'),
					(?, 'uid:TargetBoth', 'pkg/cfg.go', 'TargetBoth', 'pkg.TargetBoth', 'function', 'go', 'go_ast', 1, 0, 40, 44, 'func TargetBoth()', '', 'pkg', 'h-cfg'),
					(?, 'uid:MidBoth', 'pkg/cfg.go', 'MidBoth', 'pkg.MidBoth', 'function', 'go', 'go_ast', 1, 0, 46, 52, 'func MidBoth()', '', 'pkg', 'h-cfg'),
					(?, 'uid:OuterBoth', 'pkg/cfg.go', 'OuterBoth', 'pkg.OuterBoth', 'function', 'go', 'go_ast', 1, 0, 54, 58, 'func OuterBoth()', '', 'pkg', 'h-cfg')`,
					wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID, wtID)
				mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
					-- OuterCaller -[CALLS]-> MidUser -[REFERENCES]-> TargetCfg
					(?, 'uid:MidUser', 'uid:TargetCfg', 'REFERENCES', 'pkg/cfg.go', 6, ?),
					(?, 'uid:OuterCaller', 'uid:MidUser', 'CALLS', 'pkg/cfg.go', 13, ?),
					-- OuterCallCaller -[CALLS]-> MidCaller -[CALLS]-> TargetFn
					(?, 'uid:MidCaller', 'uid:TargetFn', 'CALLS', 'pkg/cfg.go', 28, ?),
					(?, 'uid:OuterCallCaller', 'uid:MidCaller', 'CALLS', 'pkg/cfg.go', 35, ?),
					-- OuterBoth -[CALLS]-> MidBoth -[REFERENCES + CALLS]-> TargetBoth
					(?, 'uid:MidBoth', 'uid:TargetBoth', 'REFERENCES', 'pkg/cfg.go', 47, ?),
					(?, 'uid:MidBoth', 'uid:TargetBoth', 'CALLS', 'pkg/cfg.go', 49, ?),
					(?, 'uid:OuterBoth', 'uid:MidBoth', 'CALLS', 'pkg/cfg.go', 55, ?)`,
					wtID, method,
					wtID, method,
					wtID, method,
					wtID, method,
					wtID, method,
					wtID, method,
					wtID, method,
				)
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

			// 1. REFERENCES-only MidUser must appear at depth 1 and NOT recurse to OuterCaller.
			refHits, refTotal, err := store.GetCallers(ctx, "uid:TargetCfg", 3, 20, 0)
			if err != nil {
				t.Fatalf("GetCallers(TargetCfg) error = %v", err)
			}
			if refTotal != 1 || len(refHits) != 1 {
				t.Fatalf("GetCallers(TargetCfg) = len %d total %d, want 1/1 (hits=%+v)", len(refHits), refTotal, refHits)
			}
			if refHits[0].Symbol.UID != "uid:MidUser" || refHits[0].Depth != 1 || refHits[0].AllHopsSCIP {
				t.Errorf("GetCallers(TargetCfg) hit[0] = %+v, want MidUser depth=1 AllHopsSCIP=false", refHits[0])
			}

			// 2. Normal CALLS chain still returns depth-1 MidCaller and depth-2 OuterCallCaller.
			callHits, callTotal, err := store.GetCallers(ctx, "uid:TargetFn", 3, 20, 0)
			if err != nil {
				t.Fatalf("GetCallers(TargetFn) error = %v", err)
			}
			if callTotal != 2 || len(callHits) != 2 {
				t.Fatalf("GetCallers(TargetFn) = len %d total %d, want 2/2 (hits=%+v)", len(callHits), callTotal, callHits)
			}
			callByUID := make(map[string]TraversalHit, len(callHits))
			for _, h := range callHits {
				callByUID[h.Symbol.UID] = h
			}
			if callByUID["uid:MidCaller"].Depth != 1 || callByUID["uid:OuterCallCaller"].Depth != 2 {
				t.Errorf("GetCallers(TargetFn) depths = %+v, want MidCaller=1 OuterCallCaller=2", callByUID)
			}

			// 3. MidBoth with BOTH REFERENCES and CALLS still recurses via the CALLS path to OuterBoth.
			bothHits, bothTotal, err := store.GetCallers(ctx, "uid:TargetBoth", 3, 20, 0)
			if err != nil {
				t.Fatalf("GetCallers(TargetBoth) error = %v", err)
			}
			if bothTotal != 2 || len(bothHits) != 2 {
				t.Fatalf("GetCallers(TargetBoth) = len %d total %d, want 2/2 (hits=%+v)", len(bothHits), bothTotal, bothHits)
			}
			gotBothUIDs := []string{bothHits[0].Symbol.UID, bothHits[1].Symbol.UID}
			if !slices.Equal(gotBothUIDs, []string{"uid:MidBoth", "uid:OuterBoth"}) {
				t.Errorf("GetCallers(TargetBoth) UIDs = %v, want [uid:MidBoth uid:OuterBoth]", gotBothUIDs)
			}
			if bothHits[0].Depth != 1 || bothHits[1].Depth != 2 {
				t.Errorf("GetCallers(TargetBoth) depths = [%d, %d], want [1, 2]", bothHits[0].Depth, bothHits[1].Depth)
			}
			wantSCIP := method == ResolutionSCIP
			if bothHits[0].AllHopsSCIP != wantSCIP || bothHits[1].AllHopsSCIP != wantSCIP {
				t.Errorf("GetCallers(TargetBoth) AllHopsSCIP = [%v, %v], want [%v, %v]",
					bothHits[0].AllHopsSCIP, bothHits[1].AllHopsSCIP, wantSCIP, wantSCIP)
			}
		})
	}
}

func TestFindCallChainsCTEWalkTruncation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Build a small layered fan-out graph:
	//   Start -> A1..A4 -> B1..B4 (20 walk rows at depth 1..2)
	//   B4 -> DeepEnd (depth 3, beyond walkCap=10 so total==0 when truncated)
	//   A1 -> EarlyEnd (depth 2, within walkCap=10 so total>0 when truncated)
	dbPath := filepath.Join(t.TempDir(), "chain_truncation.sqlite")
	wtRoot := t.TempDir()
	createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
		mustExec := func(q string, args ...any) {
			t.Helper()
			if _, err := db.Exec(q, args...); err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
		const wtID = "wt-chain-192"
		mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '1')`, wtID)
		mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, 'head192c', '2026-04-01T00:00:00Z')`, wtID, wtRoot, wtRoot)
		mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
			(?, 'pkg/chain.go', 'h-chain', 'go', 'go_ast', 200, 2000, 1000, '2026-04-01T00:00:00Z')`, wtID)

		addNode := func(uid, name string, line int) {
			mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash)
				VALUES (?, ?, 'pkg/chain.go', ?, ?, 'function', 'go', 'go_ast', 1, 0, ?, ?, 'func()', '', 'pkg', 'h-chain')`,
				wtID, uid, name, "pkg."+name, line, line)
		}
		addEdge := func(src, dst string, line int) {
			mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method)
				VALUES (?, ?, ?, 'CALLS', 'pkg/chain.go', ?, 'scip')`,
				wtID, src, dst, line)
		}

		addNode("uid:Start", "Start", 1)
		addNode("uid:EarlyEnd", "EarlyEnd", 2)
		addNode("uid:DeepEnd", "DeepEnd", 3)
		aUIDs := []string{"uid:A1", "uid:A2", "uid:A3", "uid:A4"}
		bUIDs := []string{"uid:B1", "uid:B2", "uid:B3", "uid:B4"}
		line := 10
		for i, a := range aUIDs {
			addNode(a, "A"+string(rune('1'+i)), line)
			line++
			addEdge("uid:Start", a, line)
			line++
		}
		for i, b := range bUIDs {
			addNode(b, "B"+string(rune('1'+i)), line)
			line++
		}
		// Depth-2 path Start -> A1 -> EarlyEnd (found early in BFS).
		addEdge("uid:A1", "uid:EarlyEnd", line)
		line++
		// Fan out A1..A4 -> B1..B4 (16 depth-2 rows).
		for _, a := range aUIDs {
			for _, b := range bUIDs {
				addEdge(a, b, line)
				line++
			}
		}
		// Depth-3 path Start -> A4 -> B4 -> DeepEnd (only reachable after depth-2 fanout).
		addEdge("uid:B4", "uid:DeepEnd", line)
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

	controlRes, err := store.FindCallChains(ctx, "uid:Start", "uid:DeepEnd", 5, 20, 0)
	if err != nil {
		t.Fatalf("FindCallChains(baseline) error = %v", err)
	}
	const wantFullWalkRows = 25
	if controlRes.WalkRows != wantFullWalkRows {
		t.Fatalf("baseline WalkRows = %d, want %d", controlRes.WalkRows, wantFullWalkRows)
	}
	fullWalkRows := controlRes.WalkRows

	t.Run("non_truncated_control_finds_deep_end_with_walk_truncated_false", func(t *testing.T) {
		if controlRes.WalkTruncated {
			t.Errorf("WalkTruncated = true, want false (walkRows=%d)", controlRes.WalkRows)
		}
		if controlRes.Total != 4 || len(controlRes.Chains) != 4 {
			t.Errorf("FindCallChains(control) = len %d total %d, want 4/4", len(controlRes.Chains), controlRes.Total)
		}
		if controlRes.WalkRows <= 0 || controlRes.WalkRows >= maxCTEWalkRows {
			t.Errorf("WalkRows = %d, want in (0, %d)", controlRes.WalkRows, maxCTEWalkRows)
		}
	})

	t.Run("exact_cap_with_no_remaining_rows_is_not_truncated", func(t *testing.T) {
		capped, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(exact-cap) error = %v", err)
		}
		t.Cleanup(func() {
			if closeErr := capped.Close(); closeErr != nil {
				t.Errorf("capped.Close(): %v", closeErr)
			}
		})
		capped.callChainWalkLimit = fullWalkRows

		res, err := capped.FindCallChains(ctx, "uid:Start", "uid:DeepEnd", 5, 20, 0)
		if err != nil {
			t.Fatalf("FindCallChains(exact-cap) error = %v", err)
		}
		if res.WalkTruncated {
			t.Errorf("WalkTruncated = true, want false when walk finishes at exact cap (%d)", fullWalkRows)
		}
		if res.WalkRows != fullWalkRows {
			t.Errorf("WalkRows = %d, want %d", res.WalkRows, fullWalkRows)
		}
		if res.Total != 4 || len(res.Chains) != 4 {
			t.Errorf("FindCallChains(exact-cap) = len %d total %d, want 4/4", len(res.Chains), res.Total)
		}
	})

	t.Run("probe_row_excluded_from_results_when_walk_exceeds_cap_by_one", func(t *testing.T) {
		capped, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(cap-minus-1) error = %v", err)
		}
		t.Cleanup(func() {
			if closeErr := capped.Close(); closeErr != nil {
				t.Errorf("capped.Close(): %v", closeErr)
			}
		})
		capped.callChainWalkLimit = fullWalkRows - 1

		res, err := capped.FindCallChains(ctx, "uid:Start", "uid:DeepEnd", 5, 20, 0)
		if err != nil {
			t.Fatalf("FindCallChains(cap-minus-1) error = %v", err)
		}
		if !res.WalkTruncated {
			t.Errorf("WalkTruncated = false, want true when walk exceeds cap by 1")
		}
		if res.WalkRows != fullWalkRows-1 {
			t.Errorf("WalkRows = %d, want %d", res.WalkRows, fullWalkRows-1)
		}
		if res.Total != 3 || len(res.Chains) != 3 {
			t.Errorf("FindCallChains(cap-minus-1) = len %d total %d, want 3/3 (probe row excluded)", len(res.Chains), res.Total)
		}
	})

	t.Run("truncated_with_total_zero_signals_walk_truncated", func(t *testing.T) {
		capped, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(capped) error = %v", err)
		}
		t.Cleanup(func() {
			if closeErr := capped.Close(); closeErr != nil {
				t.Errorf("capped.Close(): %v", closeErr)
			}
		})
		capped.callChainWalkLimit = 10

		res, err := capped.FindCallChains(ctx, "uid:Start", "uid:DeepEnd", 5, 20, 0)
		if err != nil {
			t.Fatalf("FindCallChains(total==0 truncated) error = %v", err)
		}
		if res.Total != 0 || len(res.Chains) != 0 {
			t.Fatalf("FindCallChains(total==0 truncated) = len %d total %d, want 0/0", len(res.Chains), res.Total)
		}
		if !res.WalkTruncated {
			t.Errorf("WalkTruncated = false, want true when walk cap hit with total==0")
		}
		if res.WalkRows != 10 {
			t.Errorf("WalkRows = %d, want 10", res.WalkRows)
		}
	})

	t.Run("truncated_with_total_positive_signals_walk_truncated", func(t *testing.T) {
		capped, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(capped) error = %v", err)
		}
		t.Cleanup(func() {
			if closeErr := capped.Close(); closeErr != nil {
				t.Errorf("capped.Close(): %v", closeErr)
			}
		})
		capped.callChainWalkLimit = 10

		res, err := capped.FindCallChains(ctx, "uid:Start", "uid:EarlyEnd", 5, 20, 0)
		if err != nil {
			t.Fatalf("FindCallChains(total>0 truncated) error = %v", err)
		}
		if res.Total != 1 || len(res.Chains) != 1 {
			t.Fatalf("FindCallChains(total>0 truncated) = len %d total %d, want 1/1", len(res.Chains), res.Total)
		}
		if !res.WalkTruncated {
			t.Errorf("WalkTruncated = false, want true when walk cap hit with total>0")
		}
		if res.WalkRows != 10 {
			t.Errorf("WalkRows = %d, want 10", res.WalkRows)
		}
	})
}
