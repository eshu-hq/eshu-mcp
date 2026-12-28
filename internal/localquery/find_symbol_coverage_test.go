// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	_ "github.com/ncruces/go-sqlite3/driver"
)

func createFindSymbolCoverageSQLite(
	t *testing.T,
	includeGoFile bool,
	extraMeta map[string]string,
) (*localsqlite.Store, string) {
	t.Helper()
	wtRoot := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "coverage.sqlite")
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
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)

	if includeGoFile {
		src := []byte("package pkg\nfunc Entry() {}\n")
		sum := sha256.Sum256(src)
		hash := hex.EncodeToString(sum[:])
		abs := filepath.Join(wtRoot, "pkg", "a.go")
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(abs, src, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', 'pkg/a.go', ?, 'go', 'go_ast', 2, ?, ?, '2026-04-01T00:00:00Z')`,
			hash, info.Size(), info.ModTime().UnixNano())
		mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES ('wt1', 'uid:Entry', 'pkg/a.go', 'Entry', 'pkg.Entry', 'function', 'go', 'go_ast', 1, 0, 2, 2, 'func Entry()', '', 'pkg', ?)`,
			hash)
	}

	for k, v := range extraMeta {
		mustExec(`INSERT OR REPLACE INTO meta(key, value) VALUES (?, ?)`, k, v)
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

func TestFindSymbolCoverageGapsDowngradeExactTruth(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("clean indexed Go worktree stays exact for both hit and zero-hit", func(t *testing.T) {
		store, wtRoot := createFindSymbolCoverageSQLite(t, true, nil)
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		for _, sym := range []string{"Entry", "DoesNotExist"} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": sym})
			if err != nil || env.Error != nil {
				t.Fatalf("find_symbol(%s) = (%+v, %v)", sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelExact {
				t.Errorf("clean find_symbol(%s) level = %q, want exact (reason=%q)", sym, env.Truth.Level, env.Truth.Reason)
			}
			if len(env.Truth.Omissions) != 0 {
				t.Errorf("clean find_symbol(%s) omissions = %+v, want empty", sym, env.Truth.Omissions)
			}
		}
	})

	t.Run("empty index downgrades zero-hit to derived and discloses empty index", func(t *testing.T) {
		store, wtRoot := createFindSymbolCoverageSQLite(t, false, nil)
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Anything"})
		if err != nil || env.Error != nil {
			t.Fatalf("find_symbol(empty index) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("empty index find_symbol level = %q, want derived", env.Truth.Level)
		}
		if !strings.Contains(env.Truth.Reason, "no indexed source files in worktree") {
			t.Errorf("empty index reason = %q, want empty-index disclosure", env.Truth.Reason)
		}
	})

	t.Run("zero FileCount stub with extractors set still downgrades zero-hit to derived", func(t *testing.T) {
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:      "sqlite",
				FileCount:  0,
				Languages:  []string{"go"},
				Extractors: []string{localsqlite.ExtractorGoAST},
			},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
		}
		svc := NewService(r, WithGoASTExactProven(true))
		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Missing"})
		if err != nil || env.Error != nil {
			t.Fatalf("find_symbol(FileCount=0) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("FileCount=0 zero-hit level = %q, want derived", env.Truth.Level)
		}
		if !strings.Contains(env.Truth.Reason, "no indexed source files in worktree") {
			t.Errorf("FileCount=0 zero-hit reason = %q, want empty-index disclosure", env.Truth.Reason)
		}
	})

	t.Run("skipped files downgrade both hit and zero-hit and attach skipped_files omission", func(t *testing.T) {
		store, wtRoot := createFindSymbolCoverageSQLite(t, true, map[string]string{
			"skipped_files:wt1": `["pkg/broken.go", "pkg/huge.go"]`,
		})
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		for _, sym := range []string{"Entry", "Missing"} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": sym})
			if err != nil || env.Error != nil {
				t.Fatalf("find_symbol(%s) = (%+v, %v)", sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Errorf("skipped find_symbol(%s) level = %q, want derived", sym, env.Truth.Level)
			}
			if !strings.Contains(env.Truth.Reason, "2 skipped") {
				t.Errorf("skipped find_symbol(%s) reason = %q, want skipped file count", sym, env.Truth.Reason)
			}
			if len(env.Truth.Omissions) != 1 ||
				env.Truth.Omissions[0].Section != "skipped_files" ||
				env.Truth.Omissions[0].Detail != "skipped_source_files" ||
				env.Truth.Omissions[0].Total != 2 {
				t.Errorf("skipped find_symbol(%s) omissions = %+v, want single skipped_files(total=2)", sym, env.Truth.Omissions)
			}
		}
	})

	t.Run("unsupported files and extensions downgrade both hit and zero-hit and attach omission", func(t *testing.T) {
		store, wtRoot := createFindSymbolCoverageSQLite(t, true, map[string]string{
			"unsupported_files:wt1":      `["api/v1.proto", "scripts/deploy.sh", "notes/spec.nix"]`,
			"unsupported_extensions:wt1": `{".proto": 1, ".sh": 1, ".nix": 1}`,
		})
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		for _, sym := range []string{"Entry", "Missing"} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": sym})
			if err != nil || env.Error != nil {
				t.Fatalf("find_symbol(%s) = (%+v, %v)", sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Errorf("unsupported find_symbol(%s) level = %q, want derived", sym, env.Truth.Level)
			}
			if !strings.Contains(env.Truth.Reason, "3 unsupported") || !strings.Contains(env.Truth.Reason, ".proto") {
				t.Errorf("unsupported find_symbol(%s) reason = %q, want count and extensions", sym, env.Truth.Reason)
			}
			if len(env.Truth.Omissions) != 1 ||
				env.Truth.Omissions[0].Section != "unsupported_files" ||
				env.Truth.Omissions[0].Detail != "unsupported_source_files" ||
				env.Truth.Omissions[0].Total != 3 {
				t.Errorf("unsupported find_symbol(%s) omissions = %+v, want unsupported_files(total=3)", sym, env.Truth.Omissions)
			}
		}
	})

	t.Run("both skipped and unsupported files attach both omissions and reasons", func(t *testing.T) {
		store, wtRoot := createFindSymbolCoverageSQLite(t, true, map[string]string{
			"skipped_files:wt1":          `["pkg/broken.go"]`,
			"unsupported_extensions:wt1": `[".nix", ".proto"]`,
		})
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Entry"})
		if err != nil || env.Error != nil {
			t.Fatalf("find_symbol(both) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("both coverage gaps level = %q, want derived", env.Truth.Level)
		}
		if len(env.Truth.Omissions) != 2 {
			t.Fatalf("omissions = %+v, want 2 entries", env.Truth.Omissions)
		}
		if env.Truth.Omissions[0].Section != "skipped_files" || env.Truth.Omissions[0].Total != 1 {
			t.Errorf("omission[0] = %+v, want skipped_files total=1", env.Truth.Omissions[0])
		}
		if env.Truth.Omissions[1].Section != "unsupported_files" ||
			env.Truth.Omissions[1].Detail != "unsupported_source_extensions" ||
			env.Truth.Omissions[1].Total != 2 {
			t.Errorf("omission[1] = %+v, want unsupported_files/unsupported_source_extensions total=2", env.Truth.Omissions[1])
		}
	})

	t.Run("unsupported file count without extensions discloses count without extension list", func(t *testing.T) {
		store, wtRoot := createFindSymbolCoverageSQLite(t, true, map[string]string{
			"unsupported_files:wt1": `2`,
		})
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Entry"})
		if err != nil || env.Error != nil {
			t.Fatalf("find_symbol(unsupported count only) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("level = %q, want derived", env.Truth.Level)
		}
		if !strings.Contains(env.Truth.Reason, "2 unsupported source file(s) not indexed") {
			t.Errorf("reason = %q, want unsupported count disclosure", env.Truth.Reason)
		}
		if len(env.Truth.Omissions) != 1 || env.Truth.Omissions[0].Total != 2 {
			t.Errorf("omissions = %+v, want unsupported_files(total=2)", env.Truth.Omissions)
		}
	})

	t.Run("corrupt coverage metadata fails closed with error envelope", func(t *testing.T) {
		store, wtRoot := createFindSymbolCoverageSQLite(t, true, map[string]string{
			"unsupported_files:wt1": `-5`,
		})
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Entry"})
		if err == nil {
			t.Fatal("expected wrapped Go error for corrupt unsupported_files meta, got nil")
		}
		if env.Error == nil {
			t.Fatalf("expected error envelope, got %+v", env)
		}
		if !strings.Contains(env.Error.Message, "unsupported_files:wt1") {
			t.Errorf("error message %q should mention unsupported_files:wt1", env.Error.Message)
		}
	})
}

func TestSCIPTraversalAndCallChainDowngradeWithUnindexedFiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	symA := localsqlite.SymbolRecord{
		UID: "a.go:function:A", Path: "a.go", Name: "A", Qualified: "pkg.A",
		Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5,
	}
	symB := localsqlite.SymbolRecord{
		UID: "b.go:function:B", Path: "b.go", Name: "B", Qualified: "pkg.B",
		Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5,
	}

	makeReader := func(skipped []string, unsupported int) *stubReader {
		return &stubReader{
			worktreeRoot: "/repo",
			status: localsqlite.IndexStatus{
				Store:                "sqlite",
				FileCount:            2,
				Languages:            []string{"go"},
				Extractors:           []string{localsqlite.ExtractorGoAST},
				SCIPCoveredFiles:     []string{"a.go", "b.go"},
				AllFilesSCIPCovered:  true,
				SkippedFiles:         skipped,
				UnsupportedFileCount: unsupported,
			},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols:   []localsqlite.SymbolRecord{symA, symB},
			callers: map[string][]localsqlite.TraversalHit{
				symB.UID: {{Symbol: symA, Depth: 1, ResolutionMethod: localsqlite.ResolutionSCIP, AllHopsSCIP: true}},
			},
			callees: map[string][]localsqlite.TraversalHit{
				symA.UID: {{Symbol: symB, Depth: 1, ResolutionMethod: localsqlite.ResolutionSCIP, AllHopsSCIP: true}},
			},
			chains: []localsqlite.CallChain{
				{Depth: 1, Nodes: []localsqlite.SymbolRecord{symA, symB}, ResolutionMethods: []string{localsqlite.ResolutionSCIP}},
			},
		}
	}

	// Control: without coverage gaps, all-SCIP hit/zero-hit traversals and chains promote to exact.
	cleanSvc := NewService(makeReader(nil, 0), WithGoASTExactProven(true))
	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
	}{
		{"zero-hit get_callers", ToolGetCallers, map[string]any{"symbol": "A"}},
		{"hit get_callers", ToolGetCallers, map[string]any{"symbol": "B"}},
		{"zero-hit get_callees", ToolGetCallees, map[string]any{"symbol": "B"}},
		{"hit get_callees", ToolGetCallees, map[string]any{"symbol": "A"}},
		{"hit call_chain", ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "B"}},
	} {
		env, err := cleanSvc.Execute(ctx, tc.tool, tc.args)
		if err != nil || env.Error != nil {
			t.Fatalf("clean %s = (%+v, %v)", tc.name, env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelExact {
			t.Fatalf("clean %s truth.level = %q, want exact", tc.name, env.Truth.Level)
		}
	}

	// With skipped or unsupported files, AllFilesSCIPCovered must NOT promote hit or zero-hit
	// traversals or call chains to exact, and must disclose truth.omissions.
	for _, gap := range []struct {
		name        string
		skipped     []string
		unsupported int
		wantSection string
	}{
		{"skipped_files", []string{"huge.go"}, 0, "skipped_files"},
		{"unsupported_files", nil, 3, "unsupported_files"},
	} {
		svc := NewService(makeReader(gap.skipped, gap.unsupported), WithGoASTExactProven(true))
		for _, tc := range []struct {
			name string
			tool string
			args map[string]any
		}{
			{"zero-hit get_callers", ToolGetCallers, map[string]any{"symbol": "A"}},
			{"hit get_callers", ToolGetCallers, map[string]any{"symbol": "B"}},
			{"zero-hit get_callees", ToolGetCallees, map[string]any{"symbol": "B"}},
			{"hit get_callees", ToolGetCallees, map[string]any{"symbol": "A"}},
			{"hit call_chain", ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "B"}},
		} {
			env, err := svc.Execute(ctx, tc.tool, tc.args)
			if err != nil || env.Error != nil {
				t.Fatalf("%s/%s = (%+v, %v)", gap.name, tc.name, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Errorf("%s/%s truth.level = %q, want derived", gap.name, tc.name, env.Truth.Level)
			}
			if len(env.Truth.Omissions) == 0 || env.Truth.Omissions[0].Section != gap.wantSection {
				t.Errorf("%s/%s omissions = %+v, want section %q", gap.name, tc.name, env.Truth.Omissions, gap.wantSection)
			}
		}
	}
}

func TestSkippedFileCountDeduplicatesBlockerPathsAndUnion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status localsqlite.IndexStatus
		want   int
	}{
		{
			name: "multiple blockers for same file count once",
			status: localsqlite.IndexStatus{
				SkippedFileBlockers: []localsqlite.SkippedFileBlocker{
					{Path: "big.go", BlockerKind: "skipped_source_file", Detail: "exceeds max_file_bytes"},
					{Path: "big.go", BlockerKind: "read_error", Detail: "permission denied"},
					{Path: "huge.go", BlockerKind: "skipped_source_file", Detail: "exceeds max_file_bytes"},
				},
			},
			want: 2,
		},
		{
			name: "union of skipped_files and skipped_file_blockers counts distinct paths",
			status: localsqlite.IndexStatus{
				SkippedFiles: []string{"big.go"},
				SkippedFileBlockers: []localsqlite.SkippedFileBlocker{
					{Path: "big.go", BlockerKind: "skipped_source_file"},
					{Path: "other.go", BlockerKind: "skipped_source_file"},
				},
			},
			want: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := skippedFileCount(tc.status); got != tc.want {
				t.Fatalf("skippedFileCount() = %d, want %d", got, tc.want)
			}
			omissions := findSymbolCoverageOmissions(tc.status)
			if len(omissions) != 1 || omissions[0].Section != "skipped_files" || omissions[0].Total != tc.want {
				t.Fatalf("omissions = %+v, want skipped_files total=%d", omissions, tc.want)
			}
		})
	}
}
