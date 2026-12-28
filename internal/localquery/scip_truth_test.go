// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
	_ "github.com/ncruces/go-sqlite3/driver"
)

func createLocalQueryTestSQLite(
	t *testing.T,
	edges [][4]string, // [source_uid, target_uid, source_path, resolution_method]
	scipCoveredJSON string,
) (*localsqlite.Store, string) {
	t.Helper()
	wtRoot := t.TempDir()
	srcBytes := []byte("package pkg\n")
	sum := sha256.Sum256(srcBytes)
	srcHash := hex.EncodeToString(sum[:])
	for _, rel := range []string{"pkg/a.go", "pkg/b.go", "pkg/c.go"} {
		abs := filepath.Join(wtRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(abs, srcBytes, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	dbPath := filepath.Join(t.TempDir(), "graph.sqlite")
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("db.Close(): %v", closeErr)
		}
	}()

	schema := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE worktrees (worktree_id TEXT PRIMARY KEY, common_dir TEXT NOT NULL, worktree_root TEXT NOT NULL, head_sha TEXT NOT NULL DEFAULT '', indexed_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE files (worktree_id TEXT NOT NULL, path TEXT NOT NULL, content_hash TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, line_count INTEGER NOT NULL DEFAULT 0, size_bytes INTEGER NOT NULL DEFAULT 0, mtime_ns INTEGER NOT NULL DEFAULT 0, indexed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id) REFERENCES worktrees(worktree_id) ON DELETE CASCADE)`,
		`CREATE TABLE nodes (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, name TEXT NOT NULL, qualified TEXT NOT NULL, kind TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, exported INTEGER NOT NULL DEFAULT 0, is_test INTEGER NOT NULL DEFAULT 0, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL, signature TEXT NOT NULL DEFAULT '', receiver TEXT NOT NULL DEFAULT '', module_path TEXT NOT NULL DEFAULT '', content_hash TEXT NOT NULL, PRIMARY KEY (worktree_id, uid), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE edges (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, target_uid TEXT NOT NULL, edge_kind TEXT NOT NULL, source_path TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, resolution_method TEXT NOT NULL, PRIMARY KEY (worktree_id, source_uid, target_uid, edge_kind, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE raw_refs (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, source_path TEXT NOT NULL, edge_kind TEXT NOT NULL, target_name TEXT NOT NULL, qualifier TEXT NOT NULL DEFAULT '', line INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (worktree_id, source_uid, edge_kind, target_name, qualifier, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE INDEX idx_nodes_path_lines ON nodes(worktree_id, path, start_line, end_line)`,
		`PRAGMA user_version = 1`,
	}
	for _, stmt := range schema {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("exec schema: %v", err)
		}
	}

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1')`)
	if scipCoveredJSON != "" {
		mustExec(`INSERT INTO meta(key, value) VALUES ('scip_covered_files:wt1', ?)`, scipCoveredJSON)
	}
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)

	for _, rel := range []string{"pkg/a.go", "pkg/b.go", "pkg/c.go"} {
		abs := filepath.Join(wtRoot, filepath.FromSlash(rel))
		info, statErr := os.Stat(abs)
		if statErr != nil {
			t.Fatalf("Stat(%s): %v", rel, statErr)
		}
		mustExec(
			`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', ?, ?, 'go', 'go_ast', 1, ?, ?, '2026-04-01T00:00:00Z')`,
			rel, srcHash, info.Size(), info.ModTime().UnixNano(),
		)
	}

	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		('wt1', 'uid:A', 'pkg/a.go', 'FuncA', 'pkg.FuncA', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func FuncA()', '', 'pkg', ?),
		('wt1', 'uid:B', 'pkg/b.go', 'FuncB', 'pkg.FuncB', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func FuncB()', '', 'pkg', ?),
		('wt1', 'uid:C', 'pkg/c.go', 'FuncC', 'pkg.FuncC', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func FuncC()', '', 'pkg', ?)`,
		srcHash, srcHash, srcHash)

	for i, e := range edges {
		mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES ('wt1', ?, ?, 'CALLS', ?, ?, ?)`,
			e[0], e[1], e[2], i+1, e[3])
	}

	store, err := localsqlite.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("localsqlite.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	})
	return store, wtRoot
}

func TestSCIPTraversalTruthPromotionEndToEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("depth-2 mixed path stays derived on both get_callers and get_callees", func(t *testing.T) {
		store, wtRoot := createLocalQueryTestSQLite(t, [][4]string{
			{"uid:A", "uid:B", "pkg/a.go", localsqlite.ResolutionSCIP},
			{"uid:B", "uid:C", "pkg/b.go", localsqlite.ResolutionSameFile},
		}, "")
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		for _, tc := range []struct {
			tool string
			sym  string
		}{
			{ToolGetCallees, "FuncA"},
			{ToolGetCallers, "FuncC"},
		} {
			env, err := svc.Execute(ctx, tc.tool, map[string]any{"symbol": tc.sym, "max_depth": 3})
			if err != nil || env.Error != nil {
				t.Fatalf("%s(%s) = (%+v, %v)", tc.tool, tc.sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Errorf("%s(%s) mixed path level = %q, want derived (reason=%q)", tc.tool, tc.sym, env.Truth.Level, env.Truth.Reason)
			}
			if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts ||
				env.Truth.Profile != wirecontract.ProfileLocalLightweight ||
				env.Truth.Backend != "" {
				t.Errorf("%s(%s) unexpected truth metadata: %+v", tc.tool, tc.sym, env.Truth)
			}
		}
	})

	t.Run("depth-2 pure SCIP path promotes get_callers and get_callees to exact", func(t *testing.T) {
		store, wtRoot := createLocalQueryTestSQLite(t, [][4]string{
			{"uid:A", "uid:B", "pkg/a.go", localsqlite.ResolutionSCIP},
			{"uid:B", "uid:C", "pkg/b.go", localsqlite.ResolutionSCIP},
		}, `["pkg/a.go","pkg/b.go","pkg/c.go"]`)
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		for _, tc := range []struct {
			tool string
			sym  string
		}{
			{ToolGetCallees, "FuncA"},
			{ToolGetCallers, "FuncC"},
		} {
			env, err := svc.Execute(ctx, tc.tool, map[string]any{"symbol": tc.sym, "max_depth": 3})
			if err != nil || env.Error != nil {
				t.Fatalf("%s(%s) = (%+v, %v)", tc.tool, tc.sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelExact {
				t.Errorf("%s(%s) pure SCIP level = %q, want exact (reason=%q)", tc.tool, tc.sym, env.Truth.Level, env.Truth.Reason)
			}
			if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts ||
				env.Truth.Profile != wirecontract.ProfileLocalLightweight ||
				env.Truth.Backend != "" {
				t.Errorf("%s(%s) unexpected truth metadata: %+v", tc.tool, tc.sym, env.Truth)
			}
		}
	})
}

func TestSCIPZeroHitTraversalAndCallChainTruth(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	symA := localsqlite.SymbolRecord{UID: "a.go:fn:A", Path: "a.go", Name: "A", Qualified: "p.A", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
	symB := localsqlite.SymbolRecord{UID: "b.go:fn:B", Path: "b.go", Name: "B", Qualified: "p.B", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
	symC := localsqlite.SymbolRecord{UID: "c.go:fn:C", Path: "c.go", Name: "C", Qualified: "p.C", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}

	t.Run("zero-hit get_callers promotes to exact only when AllFilesSCIPCovered and fresh", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			allCovered bool
			freshState string
			wantLevel  wirecontract.TruthLevel
		}{
			{"fresh and all SCIP covered -> exact", true, "fresh", wirecontract.TruthLevelExact},
			{"fresh and partially covered -> derived", false, "fresh", wirecontract.TruthLevelDerived},
			{"stale and all SCIP covered -> fallback", true, "stale", wirecontract.TruthLevelFallback},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r := &stubReader{
					status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}, AllFilesSCIPCovered: tc.allCovered},
					freshness: localsqlite.FreshnessReport{State: tc.freshState},
					symbols:   []localsqlite.SymbolRecord{symA},
				}
				svc := NewService(r)
				env, err := svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "A"})
				if err != nil || env.Error != nil {
					t.Fatalf("Execute(get_callers) = (%+v, %v)", env, err)
				}
				if env.Truth.Level != tc.wantLevel {
					t.Errorf("level = %q, want %q", env.Truth.Level, tc.wantLevel)
				}
				if tc.wantLevel == wirecontract.TruthLevelExact && env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
					t.Errorf("basis = %q, want semantic_facts", env.Truth.Basis)
				}
			})
		}
	})

	t.Run("find_function_call_chain exact iff fresh, non-empty, and all hops scip", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			chains     []localsqlite.CallChain
			allCovered bool
			freshState string
			wantLevel  wirecontract.TruthLevel
		}{
			{
				name:       "pure SCIP chain -> exact",
				chains:     []localsqlite.CallChain{{Depth: 2, Nodes: []localsqlite.SymbolRecord{symA, symB, symC}, ResolutionMethods: []string{localsqlite.ResolutionSCIP, localsqlite.ResolutionSCIP}}},
				allCovered: false,
				freshState: "fresh",
				wantLevel:  wirecontract.TruthLevelExact,
			},
			{
				name:       "mixed SCIP and same_file chain -> derived",
				chains:     []localsqlite.CallChain{{Depth: 2, Nodes: []localsqlite.SymbolRecord{symA, symB, symC}, ResolutionMethods: []string{localsqlite.ResolutionSCIP, localsqlite.ResolutionSameFile}}},
				allCovered: true,
				freshState: "fresh",
				wantLevel:  wirecontract.TruthLevelDerived,
			},
			{
				name:       "zero chains even with AllFilesSCIPCovered -> derived",
				chains:     nil,
				allCovered: true,
				freshState: "fresh",
				wantLevel:  wirecontract.TruthLevelDerived,
			},
			{
				name:       "stale pure SCIP chain -> fallback",
				chains:     []localsqlite.CallChain{{Depth: 1, Nodes: []localsqlite.SymbolRecord{symA, symB}, ResolutionMethods: []string{localsqlite.ResolutionSCIP}}},
				allCovered: true,
				freshState: "stale",
				wantLevel:  wirecontract.TruthLevelFallback,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r := &stubReader{
					status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}, AllFilesSCIPCovered: tc.allCovered},
					freshness: localsqlite.FreshnessReport{State: tc.freshState},
					symbols:   []localsqlite.SymbolRecord{symA, symB, symC},
					chains:    tc.chains,
				}
				svc := NewService(r)
				env, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "C"})
				if err != nil || env.Error != nil {
					t.Fatalf("Execute(find_function_call_chain) = (%+v, %v)", env, err)
				}
				if env.Truth.Level != tc.wantLevel {
					t.Errorf("level = %q, want %q (reason=%q)", env.Truth.Level, tc.wantLevel, env.Truth.Reason)
				}
				if tc.wantLevel == wirecontract.TruthLevelExact &&
					(env.Truth.Basis != wirecontract.TruthBasisSemanticFacts || env.Truth.Backend != "" || env.Truth.Profile != wirecontract.ProfileLocalLightweight) {
					t.Errorf("unexpected exact truth envelope: %+v", env.Truth)
				}
			})
		}
	})
}

func TestC38PerLanguageParityTruthPromotion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	wantDefault := []string{"c", "cpp", "csharp", "java", "javascript", "kotlin", "php", "python", "ruby", "rust", "swift", "typescript"}
	langs := ParityProvenTreeSitterLanguages()
	if len(langs) != len(wantDefault) {
		t.Fatalf("default ParityProvenTreeSitterLanguages() = %v, want %v", langs, wantDefault)
	}
	for i := range wantDefault {
		if langs[i] != wantDefault[i] {
			t.Fatalf("default ParityProvenTreeSitterLanguages()[%d] = %q, want %q", i, langs[i], wantDefault[i])
		}
		if !IsTreeSitterParityProven(wantDefault[i]) {
			t.Fatalf("IsTreeSitterParityProven(%q) = false, want true", wantDefault[i])
		}
	}
	for _, unproven := range []string{"go", "scala", "dart", "unknown", ""} {
		if IsTreeSitterParityProven(unproven) {
			t.Fatalf("IsTreeSitterParityProven(%q) = true by default, want false", unproven)
		}
	}

	tsSym := localsqlite.SymbolRecord{UID: "app.ts:fn:Greet", Path: "app.ts", Name: "Greet", Qualified: "app.Greet", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter, StartLine: 1, EndLine: 5}
	pySym := localsqlite.SymbolRecord{UID: "job.py:fn:Run", Path: "job.py", Name: "Run", Qualified: "job.Run", Kind: "function", Language: "python", Extractor: localsqlite.ExtractorTreeSitter, StartLine: 1, EndLine: 5}
	goSym := localsqlite.SymbolRecord{UID: "core.go:fn:Serve", Path: "core.go", Name: "Serve", Qualified: "core.Serve", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}

	t.Run("proven tree_sitter language promotes find_symbol hit and zero-hit to exact", func(t *testing.T) {
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:      "sqlite",
				FileCount:  1,
				Languages:  []string{"typescript"},
				Extractors: []string{localsqlite.ExtractorTreeSitter},
			},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols:   []localsqlite.SymbolRecord{tsSym},
		}
		svc := NewService(r, WithParityProvenLanguages("TypeScript"))
		for _, sym := range []string{"Greet", "ZeroHitMissing"} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": sym})
			if err != nil || env.Error != nil {
				t.Fatalf("find_symbol(%s) = (%+v, %v)", sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelExact {
				t.Errorf("find_symbol(%s) level = %q, want exact (reason=%q)", sym, env.Truth.Level, env.Truth.Reason)
			}
			if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
				t.Errorf("find_symbol(%s) basis = %q, want semantic_facts", sym, env.Truth.Basis)
			}
			if strings.Contains(strings.ToLower(env.Truth.Reason), "go/ast") {
				t.Errorf("tree_sitter-only find_symbol(%s) reason mentions go/ast: %q", sym, env.Truth.Reason)
			}
		}
	})

	t.Run("unproven tree_sitter language stays derived on hit and zero-hit", func(t *testing.T) {
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:      "sqlite",
				FileCount:  3,
				Languages:  []string{"go", "python", "typescript"},
				Extractors: []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter},
			},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols:   []localsqlite.SymbolRecord{goSym, tsSym, pySym},
		}
		svc := NewService(r, WithGoASTExactProven(true), WithParityProvenLanguages("typescript"))

		// Proven hit (tsSym) -> exact
		envTS, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Greet"})
		if err != nil || envTS.Error != nil || envTS.Truth.Level != wirecontract.TruthLevelExact {
			t.Fatalf("proven typescript hit = (%+v, %v), want exact", envTS, err)
		}
		// Unproven hit (pySym) -> derived
		envPy, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Run"})
		if err != nil || envPy.Error != nil || envPy.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("unproven python hit = (%+v, %v), want derived", envPy, err)
		}
		// Zero-hit with unproven language in status -> derived
		envZero, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "NoSuchSymbol"})
		if err != nil || envZero.Error != nil || envZero.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("zero-hit with unproven python in status = (%+v, %v), want derived", envZero, err)
		}
	})

	t.Run("mixed go_ast + proven tree_sitter zero-hit promotes to exact", func(t *testing.T) {
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:      "sqlite",
				FileCount:  2,
				Languages:  []string{"go", "typescript"},
				Extractors: []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter},
			},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
		}
		svc := NewService(r, WithGoASTExactProven(true), WithParityProvenLanguages("typescript"))
		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "NoSuchSymbol"})
		if err != nil || env.Error != nil || env.Truth.Level != wirecontract.TruthLevelExact {
			t.Fatalf("zero-hit with all proven languages = (%+v, %v), want exact", env, err)
		}
	})
}

func TestDerivedCappedToolsNeverExactAndValidateWireContractUnderSCIP(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	scipSym := localsqlite.SymbolRecord{
		UID: "pkg/a.go:function:Compute", Path: "pkg/a.go", Name: "Compute",
		Qualified: "pkg.Compute", Kind: "function", Language: "go",
		Extractor: localsqlite.ExtractorSCIP, Exported: true, StartLine: 1, EndLine: 20, ModulePath: "pkg",
	}
	scipCaller := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/b.go:function:Caller", Path: "pkg/b.go", Name: "Caller",
			Qualified: "pkg.Caller", Kind: "function", Language: "go",
			Extractor: localsqlite.ExtractorSCIP, Exported: true, StartLine: 1, EndLine: 15, ModulePath: "pkg",
		},
		Depth:            1,
		ResolutionMethod: localsqlite.ResolutionSCIP,
		CallLine:         8,
		AllHopsSCIP:      true,
	}

	r := &stubReader{
		worktreeRoot: "/repo",
		status: localsqlite.IndexStatus{
			Store:               "sqlite",
			WorktreeRoot:        "/repo",
			FileCount:           2,
			NodeCount:           2,
			EdgeCount:           1,
			Languages:           []string{"go"},
			Extractors:          []string{localsqlite.ExtractorSCIP},
			SCIPCoveredFiles:    []string{"pkg/a.go", "pkg/b.go"},
			AllFilesSCIPCovered: true,
		},
		freshness: localsqlite.FreshnessReport{State: "fresh"},
		symbols:   []localsqlite.SymbolRecord{scipSym},
		callers:   map[string][]localsqlite.TraversalHit{scipSym.UID: {scipCaller}},
		deadCode:  []localsqlite.SymbolRecord{scipSym},
		hubs:      []localsqlite.HubRecord{{Symbol: scipSym, InDegree: 5, OutCount: 1}},
		clusters:  []localsqlite.ModuleCluster{{ModulePath: "pkg", FileCount: 2, SymbolCount: 2, Languages: []string{"go"}, TopSymbols: []string{"Compute"}}},
	}

	gitRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("diff --git a/pkg/a.go b/pkg/a.go\n--- a/pkg/a.go\n+++ a/pkg/a.go\n@@ -5,1 +5,2 @@\n"), nil
	}
	svc := NewService(r, WithGitRunner(gitRunner), WithGoASTExactProven(true))

	// 1. find_dead_code MUST stay derived.
	dcDead, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{})
	if err != nil || dcDead.Error != nil {
		t.Fatalf("find_dead_code = (%+v, %v)", dcDead, err)
	}
	if dcDead.Truth.Level != wirecontract.TruthLevelDerived {
		t.Errorf("find_dead_code level = %q, want derived", dcDead.Truth.Level)
	}

	// 2. detect_changes MUST stay derived AND validate against wirecontract/codegraph.
	dcEnv, err := svc.Execute(ctx, ToolDetectChanges, map[string]any{})
	if err != nil || dcEnv.Error != nil {
		t.Fatalf("detect_changes = (%+v, %v)", dcEnv, err)
	}
	if dcEnv.Truth.Level != wirecontract.TruthLevelDerived {
		t.Errorf("detect_changes level = %q, want derived", dcEnv.Truth.Level)
	}
	if err := codegraph.ValidateDetectChangesTruth(dcEnv.Truth, codegraph.StoreSQLite); err != nil {
		t.Errorf("ValidateDetectChangesTruth failed: %v", err)
	}
	dcBytes, err := json.Marshal(dcEnv.Data)
	if err != nil {
		t.Fatalf("marshal detect_changes data: %v", err)
	}
	var dcWire codegraph.DetectChangesData
	if err := json.Unmarshal(dcBytes, &dcWire); err != nil {
		t.Fatalf("unmarshal detect_changes data: %v", err)
	}
	if err := codegraph.ValidateDetectChangesData(dcWire); err != nil {
		t.Errorf("ValidateDetectChangesData failed on SCIP-backed local store: %v", err)
	}

	// 3. get_repo_map MUST stay derived AND validate against wirecontract/codegraph.
	rmEnv, err := svc.Execute(ctx, ToolGetRepoMap, map[string]any{})
	if err != nil || rmEnv.Error != nil {
		t.Fatalf("get_repo_map = (%+v, %v)", rmEnv, err)
	}
	if rmEnv.Truth.Level != wirecontract.TruthLevelDerived {
		t.Errorf("get_repo_map level = %q, want derived", rmEnv.Truth.Level)
	}
	if err := codegraph.ValidateRepoMapTruth(rmEnv.Truth, codegraph.StoreSQLite); err != nil {
		t.Errorf("ValidateRepoMapTruth failed: %v", err)
	}
	rmBytes, err := json.Marshal(rmEnv.Data)
	if err != nil {
		t.Fatalf("marshal get_repo_map data: %v", err)
	}
	var rmWire codegraph.RepoMapData
	if err := json.Unmarshal(rmBytes, &rmWire); err != nil {
		t.Fatalf("unmarshal get_repo_map data: %v", err)
	}
	if err := codegraph.ValidateRepoMapData(rmWire); err != nil {
		t.Errorf("ValidateRepoMapData failed on SCIP-backed local store: %v", err)
	}
}
