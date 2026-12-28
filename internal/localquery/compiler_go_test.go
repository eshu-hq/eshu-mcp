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

func createV2LocalQuerySQLite(
	t *testing.T,
	edges [][4]string, // [source_uid, target_uid, source_path, resolution_method]
	symbolRootUIDs []string,
) (*localsqlite.Store, string) {
	t.Helper()
	wtRoot := t.TempDir()
	srcBytes := []byte("package pkg\n")
	sum := sha256.Sum256(srcBytes)
	srcHash := hex.EncodeToString(sum[:])
	for _, rel := range []string{"pkg/a.go", "pkg/b.go"} {
		abs := filepath.Join(wtRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(abs, srcBytes, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	dbPath := filepath.Join(t.TempDir(), "graph-v2.sqlite")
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
		`CREATE TABLE file_exactness (worktree_id TEXT NOT NULL, path TEXT NOT NULL, coverage_method TEXT NOT NULL, content_hash TEXT NOT NULL, analyzed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE exactness_blockers (worktree_id TEXT NOT NULL, path TEXT NOT NULL, blocker_kind TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, detail TEXT NOT NULL DEFAULT '', PRIMARY KEY (worktree_id, path, blocker_kind, line, detail), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE symbol_roots (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, root_category TEXT NOT NULL, root_kind TEXT NOT NULL, framework TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '', PRIMARY KEY (worktree_id, uid, root_category, root_kind), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE INDEX idx_nodes_path_lines ON nodes(worktree_id, path, start_line, end_line)`,
		`CREATE INDEX idx_symbol_roots_uid ON symbol_roots(worktree_id, uid)`,
		`PRAGMA user_version = 2`,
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
	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '2')`)
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)

	for _, rel := range []string{"pkg/a.go", "pkg/b.go"} {
		abs := filepath.Join(wtRoot, filepath.FromSlash(rel))
		info, statErr := os.Stat(abs)
		if statErr != nil {
			t.Fatalf("Stat(%s): %v", rel, statErr)
		}
		mustExec(
			`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', ?, ?, 'go', 'go_ast', 1, ?, ?, '2026-04-01T00:00:00Z')`,
			rel, srcHash, info.Size(), info.ModTime().UnixNano(),
		)
		mustExec(
			`INSERT INTO file_exactness(worktree_id, path, coverage_method, content_hash, analyzed_at) VALUES ('wt1', ?, 'compiler_go', ?, '2026-04-01T00:00:00Z')`,
			rel, srcHash,
		)
	}

	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		('wt1', 'uid:Entry', 'pkg/a.go', 'Entry', 'pkg.Entry', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func Entry()', '', 'pkg', ?),
		('wt1', 'uid:LocalHelper', 'pkg/a.go', 'LocalHelper', 'pkg.LocalHelper', 'function', 'go', 'go_ast', 0, 0, 12, 20, 'func LocalHelper()', '', 'pkg', ?),
		('wt1', 'uid:Target', 'pkg/b.go', 'Target', 'pkg.Target', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func Target()', '', 'pkg', ?),
		('wt1', 'uid:RootedDead', 'pkg/b.go', 'rootedDead', 'pkg.rootedDead', 'function', 'go', 'go_ast', 0, 0, 12, 20, 'func rootedDead()', '', 'pkg', ?),
		('wt1', 'uid:TrueDead', 'pkg/b.go', 'trueDead', 'pkg.trueDead', 'function', 'go', 'go_ast', 0, 0, 22, 30, 'func trueDead()', '', 'pkg', ?)`,
		srcHash, srcHash, srcHash, srcHash, srcHash)

	for i, e := range edges {
		mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES ('wt1', ?, ?, 'CALLS', ?, ?, ?)`,
			e[0], e[1], e[2], i+1, e[3])
	}

	for _, uid := range symbolRootUIDs {
		mustExec(`INSERT INTO symbol_roots(worktree_id, uid, path, root_category, root_kind, framework, detail) VALUES ('wt1', ?, 'pkg/b.go', 'framework', 'http_handler', 'net/http', 'registered')`, uid)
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

func TestCompilerGoNormalizationAndTruthHonestyProofAP3(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, wtRoot := createV2LocalQuerySQLite(t, [][4]string{
		{"uid:Entry", "uid:LocalHelper", "pkg/a.go", localsqlite.ResolutionCompilerGo},
		{"uid:LocalHelper", "uid:Target", "pkg/a.go", localsqlite.ResolutionCompilerGo},
	}, nil)

	gitRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("diff --git a/pkg/b.go b/pkg/b.go\n--- a/pkg/b.go\n+++ b/pkg/b.go\n@@ -2,1 +2,2 @@\n"), nil
	}
	svc := NewService(store, WithWorktreeRoot(wtRoot), WithGitRunner(gitRunner), WithGoASTExactProven(true))

	const wantReasonFragment = "compiler_go (go/types + SSA/RTA) edges"

	t.Run("detect_changes validates wirecontract and normalizes compiler_go", func(t *testing.T) {
		env, err := svc.Execute(ctx, ToolDetectChanges, map[string]any{})
		if err != nil || env.Error != nil {
			t.Fatalf("detect_changes = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("detect_changes truth.level = %q, want derived", env.Truth.Level)
		}
		if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
			t.Errorf("detect_changes truth.basis = %q, want semantic_facts", env.Truth.Basis)
		}
		if !strings.Contains(env.Truth.Reason, wantReasonFragment) {
			t.Errorf("detect_changes truth.reason = %q, want %q", env.Truth.Reason, wantReasonFragment)
		}
		if err := codegraph.ValidateDetectChangesTruth(env.Truth, codegraph.StoreSQLite); err != nil {
			t.Errorf("ValidateDetectChangesTruth: %v", err)
		}
		rawData, err := json.Marshal(env.Data)
		if err != nil {
			t.Fatalf("marshal detect_changes data: %v", err)
		}
		if strings.Contains(string(rawData), "compiler_go") {
			t.Errorf("detect_changes data leaked raw compiler_go: %s", string(rawData))
		}
		var dcWire codegraph.DetectChangesData
		if err := json.Unmarshal(rawData, &dcWire); err != nil {
			t.Fatalf("unmarshal detect_changes data: %v", err)
		}
		if err := codegraph.ValidateDetectChangesData(dcWire); err != nil {
			t.Errorf("ValidateDetectChangesData failed: %v", err)
		}
	})

	t.Run("get_callers normalizes compiler_go and stays derived", func(t *testing.T) {
		env, err := svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "Target", "max_depth": 3})
		if err != nil || env.Error != nil {
			t.Fatalf("get_callers = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("get_callers truth.level = %q, want derived", env.Truth.Level)
		}
		if !strings.Contains(env.Truth.Reason, wantReasonFragment) {
			t.Errorf("get_callers truth.reason = %q, want %q", env.Truth.Reason, wantReasonFragment)
		}
		rawData, err := json.Marshal(env.Data)
		if err != nil {
			t.Fatalf("marshal get_callers data: %v", err)
		}
		if strings.Contains(string(rawData), "compiler_go") {
			t.Errorf("get_callers data leaked raw compiler_go: %s", string(rawData))
		}
	})

	t.Run("get_callees normalizes same-file and cross-file compiler_go and stays derived", func(t *testing.T) {
		env, err := svc.Execute(ctx, ToolGetCallees, map[string]any{"symbol": "Entry", "max_depth": 3})
		if err != nil || env.Error != nil {
			t.Fatalf("get_callees = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("get_callees truth.level = %q, want derived", env.Truth.Level)
		}
		if !strings.Contains(env.Truth.Reason, wantReasonFragment) {
			t.Errorf("get_callees truth.reason = %q, want %q", env.Truth.Reason, wantReasonFragment)
		}
		rawData, err := json.Marshal(env.Data)
		if err != nil {
			t.Fatalf("marshal get_callees data: %v", err)
		}
		if strings.Contains(string(rawData), "compiler_go") {
			t.Errorf("get_callees data leaked raw compiler_go: %s", string(rawData))
		}
		data, ok := env.Data.(TraversalData)
		if !ok {
			t.Fatalf("get_callees data type = %T, want TraversalData", env.Data)
		}
		byName := make(map[string]localsqlite.TraversalHit, len(data.Items))
		for _, item := range data.Items {
			byName[item.Symbol.Name] = item
		}
		if got := byName["LocalHelper"].ResolutionMethod; got != localsqlite.ResolutionSameFile {
			t.Errorf("same-file compiler_go callee method = %q, want %q", got, localsqlite.ResolutionSameFile)
		}
		if got := byName["Target"].ResolutionMethod; got != localsqlite.ResolutionImportBinding {
			t.Errorf("cross-file compiler_go callee method = %q, want %q", got, localsqlite.ResolutionImportBinding)
		}
	})

	t.Run("find_function_call_chain normalizes compiler_go hops and stays derived", func(t *testing.T) {
		env, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{"start": "Entry", "end": "Target", "max_depth": 3})
		if err != nil || env.Error != nil {
			t.Fatalf("find_function_call_chain = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("find_function_call_chain truth.level = %q, want derived", env.Truth.Level)
		}
		if !strings.Contains(env.Truth.Reason, wantReasonFragment) {
			t.Errorf("find_function_call_chain truth.reason = %q, want %q", env.Truth.Reason, wantReasonFragment)
		}
		rawData, err := json.Marshal(env.Data)
		if err != nil {
			t.Fatalf("marshal find_function_call_chain data: %v", err)
		}
		if strings.Contains(string(rawData), "compiler_go") {
			t.Errorf("find_function_call_chain data leaked raw compiler_go: %s", string(rawData))
		}
		data, ok := env.Data.(CallChainData)
		if !ok || len(data.Chains) != 1 {
			t.Fatalf("unexpected CallChainData: %+v", env.Data)
		}
		wantMethods := []string{localsqlite.ResolutionSameFile, localsqlite.ResolutionImportBinding}
		if len(data.Chains[0].ResolutionMethods) != 2 ||
			data.Chains[0].ResolutionMethods[0] != wantMethods[0] ||
			data.Chains[0].ResolutionMethods[1] != wantMethods[1] {
			t.Errorf("ResolutionMethods = %v, want %v", data.Chains[0].ResolutionMethods, wantMethods)
		}
	})

	t.Run("get_index_status reports schema_version == 2", func(t *testing.T) {
		env, err := svc.Execute(ctx, ToolGetIndexStatus, map[string]any{})
		if err != nil || env.Error != nil {
			t.Fatalf("get_index_status = (%+v, %v)", env, err)
		}
		data, ok := env.Data.(IndexStatusData)
		if !ok {
			t.Fatalf("get_index_status data type = %T, want IndexStatusData", env.Data)
		}
		if data.Status.SchemaVersion != 2 {
			t.Errorf("Status.SchemaVersion = %d, want 2", data.Status.SchemaVersion)
		}
	})
}

func TestCompilerGoMixedWithSCIPStaysDerivedAndPreservesSCIPOnWire(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, wtRoot := createV2LocalQuerySQLite(t, [][4]string{
		{"uid:Entry", "uid:LocalHelper", "pkg/a.go", localsqlite.ResolutionSCIP},
		{"uid:LocalHelper", "uid:Target", "pkg/a.go", localsqlite.ResolutionCompilerGo},
	}, nil)
	svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

	const wantReasonFragment = "compiler_go (go/types + SSA/RTA) edges"

	// Chain has SCIP hop + compiler_go hop: stays derived, preserves "scip" on
	// hop 0, normalizes hop 1 to "import_binding", never leaks "compiler_go".
	chainEnv, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{"start": "Entry", "end": "Target", "max_depth": 3})
	if err != nil || chainEnv.Error != nil {
		t.Fatalf("find_function_call_chain = (%+v, %v)", chainEnv, err)
	}
	if chainEnv.Truth.Level != wirecontract.TruthLevelDerived {
		t.Errorf("mixed chain truth.level = %q, want derived", chainEnv.Truth.Level)
	}
	if !strings.Contains(chainEnv.Truth.Reason, wantReasonFragment) {
		t.Errorf("mixed chain truth.reason = %q, want %q", chainEnv.Truth.Reason, wantReasonFragment)
	}
	chainData, ok := chainEnv.Data.(CallChainData)
	if !ok || len(chainData.Chains) != 1 {
		t.Fatalf("unexpected mixed CallChainData: %+v", chainEnv.Data)
	}
	if got := chainData.Chains[0].ResolutionMethods; len(got) != 2 || got[0] != localsqlite.ResolutionSCIP || got[1] != localsqlite.ResolutionImportBinding {
		t.Errorf("mixed chain ResolutionMethods = %v, want [scip import_binding]", got)
	}

	// get_callees from Entry sees SCIP (LocalHelper) + compiler_go (Target):
	// stays derived, preserves "scip" on LocalHelper, normalizes Target.
	calleeEnv, err := svc.Execute(ctx, ToolGetCallees, map[string]any{"symbol": "Entry", "max_depth": 3})
	if err != nil || calleeEnv.Error != nil {
		t.Fatalf("get_callees = (%+v, %v)", calleeEnv, err)
	}
	if calleeEnv.Truth.Level != wirecontract.TruthLevelDerived {
		t.Errorf("mixed get_callees truth.level = %q, want derived", calleeEnv.Truth.Level)
	}
	if !strings.Contains(calleeEnv.Truth.Reason, wantReasonFragment) {
		t.Errorf("mixed get_callees truth.reason = %q, want %q", calleeEnv.Truth.Reason, wantReasonFragment)
	}
	calleeData, ok := calleeEnv.Data.(TraversalData)
	if !ok {
		t.Fatalf("unexpected mixed TraversalData: %T", calleeEnv.Data)
	}
	byName := make(map[string]localsqlite.TraversalHit, len(calleeData.Items))
	for _, h := range calleeData.Items {
		byName[h.Symbol.Name] = h
	}
	if byName["LocalHelper"].ResolutionMethod != localsqlite.ResolutionSCIP {
		t.Errorf("LocalHelper resolution_method = %q, want scip", byName["LocalHelper"].ResolutionMethod)
	}
	if byName["Target"].ResolutionMethod != localsqlite.ResolutionImportBinding {
		t.Errorf("Target resolution_method = %q, want import_binding", byName["Target"].ResolutionMethod)
	}

	// Direct entity_id traversal (targetSym == nil) still normalizes compiler_go.
	byIDEnv, err := svc.Execute(ctx, ToolGetCallers, map[string]any{"entity_id": "uid:Target", "max_depth": 3})
	if err != nil || byIDEnv.Error != nil {
		t.Fatalf("get_callers(entity_id) = (%+v, %v)", byIDEnv, err)
	}
	rawByID, err := json.Marshal(byIDEnv.Data)
	if err != nil {
		t.Fatalf("marshal entity_id get_callers: %v", err)
	}
	if strings.Contains(string(rawByID), localsqlite.ResolutionCompilerGo) {
		t.Errorf("entity_id get_callers leaked compiler_go: %s", string(rawByID))
	}

	// Unit checks for normalizeLocalCodegraphResolutionMethod + describeCallGraphBasis.
	if got := normalizeLocalCodegraphResolutionMethod(localsqlite.ResolutionCompilerGo, "a.go", "a.go"); got != localsqlite.ResolutionSameFile {
		t.Errorf("normalizeLocalCodegraphResolutionMethod(compiler_go same) = %q, want same_file", got)
	}
	if got := normalizeLocalCodegraphResolutionMethod(localsqlite.ResolutionCompilerGo, "a.go", "b.go"); got != localsqlite.ResolutionImportBinding {
		t.Errorf("normalizeLocalCodegraphResolutionMethod(compiler_go cross) = %q, want import_binding", got)
	}
	for _, ev := range []extractorEvidence{
		{hasCompilerGo: true},
		{hasCompilerGo: true, hasGoAST: true},
		{hasCompilerGo: true, hasTreeSitter: true},
		{hasCompilerGo: true, hasLexical: true},
		{hasCompilerGo: true, hasSCIP: true},
		{hasCompilerGo: true, hasSCIP: true, hasLexical: true},
	} {
		if desc := describeCallGraphBasis(ev); !strings.Contains(desc, wantReasonFragment) {
			t.Errorf("describeCallGraphBasis(%+v) = %q, want %q", ev, desc, wantReasonFragment)
		}
	}
}

func TestFindDeadCodeSymbolRootsExclusionV2AndV1(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("v2 fresh compiler_go Go-only scope certifies exact, suppresses roots, and populates analysis", func(t *testing.T) {
		store, wtRoot := createV2LocalQuerySQLite(t, [][4]string{
			{"uid:Entry", "uid:LocalHelper", "pkg/a.go", localsqlite.ResolutionCompilerGo},
			{"uid:LocalHelper", "uid:Target", "pkg/a.go", localsqlite.ResolutionCompilerGo},
		}, []string{"uid:RootedDead"})
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 20})
		if err != nil || env.Error != nil {
			t.Fatalf("find_dead_code(v2) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelExact {
			t.Errorf("find_dead_code(v2) truth.level = %q, want exact (reason=%q)", env.Truth.Level, env.Truth.Reason)
		}
		if !strings.Contains(env.Truth.Reason, "exactdeadcode reachability") {
			t.Errorf("find_dead_code(v2) truth.reason = %q, want exactdeadcode reachability disclosure", env.Truth.Reason)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok {
			t.Fatalf("find_dead_code(v2) data type = %T, want DeadCodeData", env.Data)
		}
		if data.Analysis == nil || !data.Analysis.ExactnessCertified {
			t.Fatalf("find_dead_code(v2) analysis = %+v, want exactness_certified=true", data.Analysis)
		}
		for _, item := range data.Items {
			if item.UID == "uid:RootedDead" {
				t.Errorf("find_dead_code(v2) failed to exclude symbol_roots candidate %s", item.UID)
			}
		}
		// Entry is a library_public_api root (reaches LocalHelper -> Target), RootedDead is a symbol_roots root; only TrueDead is dead.
		if data.Total != 1 || len(data.Items) != 1 || data.Items[0].UID != "uid:TrueDead" {
			t.Errorf("find_dead_code(v2) = total=%d items=%+v, want only uid:TrueDead", data.Total, data.Items)
		}
		if data.Items[0].Extractor != localsqlite.ExtractorGoAST || data.Items[0].Signature != "func trueDead()" || data.Items[0].ModulePath != "pkg" {
			t.Errorf("find_dead_code(v2) projected SymbolRecord missing full fields: %+v", data.Items[0])
		}
	})

	t.Run("v1 DB without symbol_roots continues working cleanly", func(t *testing.T) {
		store, wtRoot := createLocalQueryTestSQLite(t, [][4]string{
			{"uid:A", "uid:B", "pkg/a.go", localsqlite.ResolutionSameFile},
		}, "")
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 20})
		if err != nil || env.Error != nil {
			t.Fatalf("find_dead_code(v1) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("find_dead_code(v1) truth.level = %q, want derived", env.Truth.Level)
		}
		if strings.Contains(env.Truth.Reason, "symbol_roots") {
			t.Errorf("find_dead_code(v1) truth.reason unexpectedly mentions symbol_roots: %q", env.Truth.Reason)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok {
			t.Fatalf("find_dead_code(v1) data type = %T, want DeadCodeData", env.Data)
		}
		if data.Total != 2 {
			t.Errorf("find_dead_code(v1) total = %d, want 2 (FuncA, FuncC)", data.Total)
		}
	})
}
