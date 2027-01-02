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
)

func TestParseUnifiedDiffAndUntracked(t *testing.T) {
	t.Parallel()

	rawDiff := strings.Join([]string{
		`diff --git a/pkg/core/core.go b/pkg/core/core.go`,
		`--- a/pkg/core/core.go`,
		`+++ b/pkg/core/core.go`,
		`@@ -10,2 +10,3 @@ func Compute()`,
		`@@ -13,0 +13,2 @@`,
		`@@ -30 +32 @@`,
		`diff --git "a/dir with space/a.go" "b/dir with space/a.go"`,
		`new file mode 100644`,
		`--- /dev/null`,
		`+++ "b/dir with space/a.go"`,
		`@@ -0,0 +1,5 @@`,
		`diff --git a/old.go b/old.go`,
		`deleted file mode 100644`,
		`--- a/old.go`,
		`+++ /dev/null`,
		`@@ -1,4 +0,0 @@`,
		`diff --git a/before.go b/after.go`,
		`rename from before.go`,
		`rename to after.go`,
		`@@ -5,1 +5,1 @@`,
	}, "\n") + "\n"

	files := ParseUnifiedDiff([]byte(rawDiff))
	if len(files) != 4 {
		t.Fatalf("ParseUnifiedDiff len = %d, want 4: %+v", len(files), files)
	}
	byPath := make(map[string]ChangedFile, len(files))
	for _, f := range files {
		byPath[f.Path] = f
	}
	if byPath["pkg/core/core.go"].Status != "modified" || len(byPath["pkg/core/core.go"].Ranges) != 2 {
		t.Fatalf("unexpected merged ranges for core.go: %+v", byPath["pkg/core/core.go"])
	}
	if byPath["dir with space/a.go"].Status != "added" {
		t.Fatalf("unexpected added file: %+v", byPath["dir with space/a.go"])
	}
	if byPath["old.go"].Status != "deleted" || len(byPath["old.go"].Ranges) != 1 || byPath["old.go"].Ranges[0].End != 4 {
		t.Fatalf("unexpected deleted file: %+v", byPath["old.go"])
	}
	if byPath["after.go"].Status != "renamed" {
		t.Fatalf("unexpected renamed file: %+v", byPath["after.go"])
	}

	untracked := ParsePorcelainUntracked([]byte("?? new_untracked.go\n M modified.go\n?? dir/\n"))
	if len(untracked) != 1 || untracked[0].Path != "new_untracked.go" || untracked[0].Status != "untracked" {
		t.Fatalf("unexpected untracked parse: %+v", untracked)
	}
	merged := mergeChangedFiles(files, untracked)
	if len(merged) != 5 {
		t.Fatalf("merged len = %d, want 5", len(merged))
	}
}

func TestDetectChangesBlastRadiusRiskAndWireContract(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	symCore := localsqlite.SymbolRecord{
		UID: "pkg/core/core.go:function:Compute", Path: "pkg/core/core.go", Name: "Compute",
		Qualified: "pkg/core.Compute", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
		Exported: true, StartLine: 10, EndLine: 25, ModulePath: "pkg/core",
	}
	caller1 := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/api/h1.ts:function:H1", Path: "pkg/api/h1.ts", Name: "H1",
			Qualified: "pkg/api.H1", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter,
			Exported: true, StartLine: 1, EndLine: 10, ModulePath: "pkg/api",
		},
		Depth: 1, ResolutionMethod: localsqlite.ResolutionImportBinding, CallLine: 5,
	}
	testCaller := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/core/core_test.go:function:TestCompute", Path: "pkg/core/core_test.go", Name: "TestCompute",
			Qualified: "pkg/core.TestCompute", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
			IsTest: true, StartLine: 1, EndLine: 10, ModulePath: "pkg/core",
		},
		Depth: 1, ResolutionMethod: localsqlite.ResolutionSameFile, CallLine: 4,
	}

	reader := &stubReader{
		worktreeRoot: "/repo",
		status:       localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter}},
		freshness:    localsqlite.FreshnessReport{State: "fresh"},
		symbols:      []localsqlite.SymbolRecord{symCore},
		callers:      map[string][]localsqlite.TraversalHit{symCore.UID: {caller1, testCaller}},
	}
	gitRunner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == "diff" {
			return []byte("diff --git a/pkg/core/core.go b/pkg/core/core.go\n--- a/pkg/core/core.go\n+++ b/pkg/core/core.go\n@@ -12,1 +12,2 @@\n"), nil
		}
		return []byte("?? extra.ts\n"), nil
	}

	svc := NewService(reader, WithGitRunner(gitRunner), WithGoASTExactProven(true))
	env, err := svc.Execute(ctx, ToolDetectChanges, map[string]any{
		"base_ref":               "HEAD",
		"staged":                 true,
		"include_untracked":      true,
		"max_depth":              3,
		"max_callers_per_symbol": 10,
	})
	if err != nil || env.Error != nil {
		t.Fatalf("DetectChanges = (%+v, %v)", env, err)
	}

	// Verify wirecontract/codegraph shape & truth invariants.
	if env.Truth.Profile != wirecontract.ProfileLocalLightweight ||
		env.Truth.Capability != "localgraph.detect_changes" ||
		env.Truth.Backend != "" ||
		env.Truth.Level != wirecontract.TruthLevelDerived ||
		env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
		t.Fatalf("unexpected truth envelope: %+v", env.Truth)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	data, ok := decoded["data"].(map[string]any)
	if !ok {
		t.Fatalf("decoded data not map: %T", decoded["data"])
	}
	for _, reqKey := range []string{
		"store", "file_list_truth", "staged", "risk", "risk_reasons",
		"summary", "changed_files", "changed_symbols", "affected_tests",
		"count", "total", "limit", "offset", "truncated",
	} {
		if _, ok := data[reqKey]; !ok {
			t.Errorf("detect_changes data missing required wirecontract key %q", reqKey)
		}
	}
	if data["store"] != StoreKindSQLite || data["file_list_truth"] != FileListTruthExact || data["risk"] != RiskMedium {
		t.Fatalf("unexpected detect_changes data: store=%v truth=%v risk=%v", data["store"], data["file_list_truth"], data["risk"])
	}

	// Score risk low & high branches.
	lowRisk, lowReasons := scoreChangeRisk(DetectChangesSummary{})
	if lowRisk != RiskLow || len(lowReasons) == 0 {
		t.Fatalf("expected low risk with default reason, got %s %v", lowRisk, lowReasons)
	}
	highRisk, _ := scoreChangeRisk(DetectChangesSummary{TotalCallersCount: 10, CrossModuleCallers: 3, ChangedSymbolsCount: 6, ExportedTouched: 1, AffectedTestsCount: 2})
	if highRisk != RiskHigh {
		t.Fatalf("expected high risk, got %s", highRisk)
	}
}

func TestDetectChangesRejectsRawWhitespaceAndControlBaseRef(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	reader := &stubReader{
		worktreeRoot: "/repo",
		status:       localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}},
		freshness:    localsqlite.FreshnessReport{State: "fresh"},
	}
	gitCalled := false
	svc := NewService(reader, WithGitRunner(func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		gitCalled = true
		return nil, nil
	}))

	invalidRefs := []string{
		"   ",
		"\r\n",
		" main",
		"main\n",
		"\nmain",
		"-HEAD",
		"main\x7f",
	}
	for _, ref := range invalidRefs {
		if err := validateBaseRef(ref); err == nil {
			t.Errorf("validateBaseRef(%q) = nil, want error", ref)
		}
		env, err := svc.Execute(ctx, ToolDetectChanges, map[string]any{"base_ref": ref})
		if err != nil {
			t.Fatalf("Execute(base_ref=%q) returned error %v, want invalid_argument envelope", ref, err)
		}
		if env.Error == nil || env.Error.Code != wirecontract.ErrorCodeInvalidArgument {
			t.Errorf("Execute(base_ref=%q) = %+v, want invalid_argument error envelope", ref, env)
		}
	}
	if gitCalled {
		t.Fatal("git runner must not be invoked for invalid base_ref values")
	}

	for _, validRef := range []string{"", "HEAD", "origin/main", "v1.2.3"} {
		if err := validateBaseRef(validRef); err != nil {
			t.Errorf("validateBaseRef(%q) = %v, want nil", validRef, err)
		}
	}
}

func TestDetectChangesClassifiesSyntheticFileTestCallerAsAffectedTest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	wtRoot := t.TempDir()
	writeFile := func(rel, content string) (string, int64, int64) {
		t.Helper()
		abs := filepath.Join(wtRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatalf("MkdirAll(%s): %v", rel, err)
		}
		raw := []byte(content)
		if err := os.WriteFile(abs, raw, 0o600); err != nil {
			t.Fatalf("WriteFile(%s): %v", rel, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			t.Fatalf("Stat(%s): %v", rel, err)
		}
		sum := sha256.Sum256(raw)
		return hex.EncodeToString(sum[:]), info.Size(), info.ModTime().UnixNano()
	}

	fooHash, fooSize, fooMtime := writeFile("src/foo.ts", "export function target() {}\n")
	testHash, testSize, testMtime := writeFile("src/foo.test.ts", "import { target } from './foo';\n[1].map(target);\n")
	appHash, appSize, appMtime := writeFile("src/app.ts", "import { target } from './foo';\ntarget();\n")

	dbPath := filepath.Join(t.TempDir(), "detect_changes_file_test.sqlite")
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("db.Close(): %v", closeErr)
		}
	})

	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE worktrees (worktree_id TEXT PRIMARY KEY, common_dir TEXT NOT NULL, worktree_root TEXT NOT NULL, head_sha TEXT NOT NULL DEFAULT '', indexed_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE files (worktree_id TEXT NOT NULL, path TEXT NOT NULL, content_hash TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, line_count INTEGER NOT NULL DEFAULT 0, size_bytes INTEGER NOT NULL DEFAULT 0, mtime_ns INTEGER NOT NULL DEFAULT 0, indexed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id) REFERENCES worktrees(worktree_id) ON DELETE CASCADE)`,
		`CREATE TABLE nodes (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, name TEXT NOT NULL, qualified TEXT NOT NULL, kind TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, exported INTEGER NOT NULL DEFAULT 0, is_test INTEGER NOT NULL DEFAULT 0, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL, signature TEXT NOT NULL DEFAULT '', receiver TEXT NOT NULL DEFAULT '', module_path TEXT NOT NULL DEFAULT '', content_hash TEXT NOT NULL, PRIMARY KEY (worktree_id, uid), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE edges (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, target_uid TEXT NOT NULL, edge_kind TEXT NOT NULL, source_path TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, resolution_method TEXT NOT NULL, PRIMARY KEY (worktree_id, source_uid, target_uid, edge_kind, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE raw_refs (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, source_path TEXT NOT NULL, edge_kind TEXT NOT NULL, target_name TEXT NOT NULL, qualifier TEXT NOT NULL DEFAULT '', line INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (worktree_id, source_uid, edge_kind, target_name, qualifier, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE INDEX idx_nodes_path_lines ON nodes(worktree_id, path, start_line, end_line)`,
		`PRAGMA user_version = 1`,
	} {
		if _, execErr := db.ExecContext(ctx, stmt); execErr != nil {
			t.Fatalf("exec schema: %v", execErr)
		}
	}

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, execErr := db.ExecContext(ctx, q, args...); execErr != nil {
			t.Fatalf("exec %q: %v", q, execErr)
		}
	}
	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1')`)
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)
	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
		('wt1', 'src/foo.ts', ?, 'typescript', 'tree_sitter', 1, ?, ?, '2026-04-01T00:00:00Z'),
		('wt1', 'src/foo.test.ts', ?, 'typescript', 'tree_sitter', 2, ?, ?, '2026-04-01T00:00:00Z'),
		('wt1', 'src/app.ts', ?, 'typescript', 'tree_sitter', 2, ?, ?, '2026-04-01T00:00:00Z')`,
		fooHash, fooSize, fooMtime,
		testHash, testSize, testMtime,
		appHash, appSize, appMtime,
	)
	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		('wt1', 'src/foo.ts:function:target', 'src/foo.ts', 'target', 'foo.target', 'function', 'typescript', 'tree_sitter', 1, 0, 1, 1, 'export function target()', '', 'src', ?)`,
		fooHash,
	)
	mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		('wt1', 'file:src/foo.test.ts', 'src/foo.ts:function:target', 'REFERENCES', 'src/foo.test.ts', 2, 'import_binding'),
		('wt1', 'file:src/app.ts', 'src/foo.ts:function:target', 'CALLS', 'src/app.ts', 2, 'import_binding')`)

	store, err := localsqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("localsqlite.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	})

	gitRunner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == "diff" {
			return []byte("diff --git a/src/foo.ts b/src/foo.ts\n--- a/src/foo.ts\n+++ b/src/foo.ts\n@@ -1,1 +1,1 @@\n"), nil
		}
		return nil, nil
	}
	svc := NewService(store, WithWorktreeRoot(wtRoot), WithGitRunner(gitRunner))
	env, err := svc.Execute(ctx, ToolDetectChanges, map[string]any{"base_ref": "HEAD", "max_depth": 1})
	if err != nil || env.Error != nil {
		t.Fatalf("DetectChanges = (%+v, %v)", env, err)
	}

	raw, err := json.Marshal(env.Data)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var data DetectChangesData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if data.Summary.AffectedTestsCount != 1 || len(data.AffectedTests) != 1 || data.AffectedTests[0].UID != "file:src/foo.test.ts" {
		t.Fatalf("affected_tests = %+v (summary=%+v), want single file:src/foo.test.ts", data.AffectedTests, data.Summary)
	}
	if data.Summary.TotalCallersCount != 1 || len(data.ChangedSymbols) != 1 ||
		len(data.ChangedSymbols[0].Callers) != 1 || data.ChangedSymbols[0].Callers[0].Symbol.UID != "file:src/app.ts" {
		t.Fatalf("changed_symbols = %+v (summary=%+v), want single production caller file:src/app.ts", data.ChangedSymbols, data.Summary)
	}
	if len(data.ChangedSymbols[0].AffectedTests) != 1 || data.ChangedSymbols[0].AffectedTests[0].Symbol.UID != "file:src/foo.test.ts" {
		t.Fatalf("changed_symbols[0].AffectedTests = %+v, want file:src/foo.test.ts", data.ChangedSymbols[0].AffectedTests)
	}
}

type cappedCallersReader struct {
	*stubReader
	callerTotals map[string]int
}

func (r *cappedCallersReader) GetCallers(_ context.Context, uid string, _, limit, _ int) ([]localsqlite.TraversalHit, int, error) {
	hits := r.callers[uid]
	total := len(hits)
	if override, ok := r.callerTotals[uid]; ok && override > total {
		total = override
	}
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, total, nil
}

func TestDetectChangesPerSymbolCallerTruncationEmitsTruthOmission(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	symA := localsqlite.SymbolRecord{
		UID: "pkg/core/a.go:function:Alpha", Path: "pkg/core/a.go", Name: "Alpha",
		Qualified: "pkg/core.Alpha", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
		Exported: true, StartLine: 1, EndLine: 10, ModulePath: "pkg/core",
	}
	symB := localsqlite.SymbolRecord{
		UID: "pkg/core/a.go:function:Beta", Path: "pkg/core/a.go", Name: "Beta",
		Qualified: "pkg/core.Beta", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
		Exported: true, StartLine: 12, EndLine: 20, ModulePath: "pkg/core",
	}
	symC := localsqlite.SymbolRecord{
		UID: "pkg/core/a.go:function:Gamma", Path: "pkg/core/a.go", Name: "Gamma",
		Qualified: "pkg/core.Gamma", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
		Exported: false, StartLine: 22, EndLine: 30, ModulePath: "pkg/core",
	}
	callerHit := func(name string) localsqlite.TraversalHit {
		return localsqlite.TraversalHit{
			Symbol: localsqlite.SymbolRecord{
				UID: "pkg/api/h.go:function:" + name, Path: "pkg/api/h.go", Name: name,
				Qualified: "pkg/api." + name, Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
				StartLine: 1, EndLine: 5, ModulePath: "pkg/api",
			},
			Depth: 1, ResolutionMethod: localsqlite.ResolutionImportBinding, CallLine: 3,
		}
	}

	reader := &cappedCallersReader{
		stubReader: &stubReader{
			worktreeRoot: "/repo",
			status:       localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness:    localsqlite.FreshnessReport{State: "fresh"},
			symbols:      []localsqlite.SymbolRecord{symA, symB, symC},
			callers: map[string][]localsqlite.TraversalHit{
				symA.UID: {callerHit("C1"), callerHit("C2")},
				symB.UID: {callerHit("C3")},
				symC.UID: {callerHit("C4")},
			},
		},
		callerTotals: map[string]int{
			symA.UID: 25,
			symB.UID: 18,
			symC.UID: 1, // not truncated
		},
	}
	gitRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("diff --git a/pkg/core/a.go b/pkg/core/a.go\n--- a/pkg/core/a.go\n+++ b/pkg/core/a.go\n@@ -1,30 +1,30 @@\n"), nil
	}

	svc := NewService(reader, WithGitRunner(gitRunner))
	env, err := svc.DetectChanges(ctx, DetectChangesRequest{
		BaseRef:             "HEAD",
		MaxCallersPerSymbol: 2,
	})
	if err != nil || env.Error != nil {
		t.Fatalf("DetectChanges = (%+v, %v)", env, err)
	}
	if err := codegraph.ValidateDetectChangesTruth(env.Truth, StoreKindSQLite); err != nil {
		t.Fatalf("ValidateDetectChangesTruth failed: %v", err)
	}
	if !strings.Contains(env.Truth.Reason, "2 symbol(s) hit max_callers_per_symbol cap") {
		t.Fatalf("truth.reason = %q, want cap note for 2 symbols", env.Truth.Reason)
	}
	var found bool
	for _, om := range env.Truth.Omissions {
		if om.Section == "changed_symbols.callers" && om.Detail == "max_callers_per_symbol" && om.Total == 43 {
			found = true
		}
	}
	if !found {
		t.Fatalf("truth.omissions = %+v, want {Section:changed_symbols.callers Detail:max_callers_per_symbol Total:43}", env.Truth.Omissions)
	}
}
