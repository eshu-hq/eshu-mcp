// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver"
)

var testSchemaV1 = []string{
	`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
	`CREATE TABLE worktrees (
		worktree_id TEXT PRIMARY KEY,
		common_dir TEXT NOT NULL,
		worktree_root TEXT NOT NULL,
		head_sha TEXT NOT NULL DEFAULT '',
		indexed_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE files (
		worktree_id TEXT NOT NULL,
		path TEXT NOT NULL,
		content_hash TEXT NOT NULL,
		language TEXT NOT NULL,
		extractor TEXT NOT NULL,
		line_count INTEGER NOT NULL DEFAULT 0,
		size_bytes INTEGER NOT NULL DEFAULT 0,
		mtime_ns INTEGER NOT NULL DEFAULT 0,
		indexed_at TEXT NOT NULL,
		PRIMARY KEY (worktree_id, path),
		FOREIGN KEY (worktree_id) REFERENCES worktrees(worktree_id) ON DELETE CASCADE
	)`,
	`CREATE TABLE nodes (
		worktree_id TEXT NOT NULL,
		uid TEXT NOT NULL,
		path TEXT NOT NULL,
		name TEXT NOT NULL,
		qualified TEXT NOT NULL,
		kind TEXT NOT NULL,
		language TEXT NOT NULL,
		extractor TEXT NOT NULL,
		exported INTEGER NOT NULL DEFAULT 0,
		is_test INTEGER NOT NULL DEFAULT 0,
		start_line INTEGER NOT NULL,
		end_line INTEGER NOT NULL,
		signature TEXT NOT NULL DEFAULT '',
		receiver TEXT NOT NULL DEFAULT '',
		module_path TEXT NOT NULL DEFAULT '',
		content_hash TEXT NOT NULL,
		PRIMARY KEY (worktree_id, uid),
		FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE
	)`,
	`CREATE TABLE edges (
		worktree_id TEXT NOT NULL,
		source_uid TEXT NOT NULL,
		target_uid TEXT NOT NULL,
		edge_kind TEXT NOT NULL,
		source_path TEXT NOT NULL,
		line INTEGER NOT NULL DEFAULT 0,
		resolution_method TEXT NOT NULL,
		PRIMARY KEY (worktree_id, source_uid, target_uid, edge_kind, line),
		FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE
	)`,
	`CREATE TABLE raw_refs (
		worktree_id TEXT NOT NULL,
		source_uid TEXT NOT NULL,
		source_path TEXT NOT NULL,
		edge_kind TEXT NOT NULL,
		target_name TEXT NOT NULL,
		qualifier TEXT NOT NULL DEFAULT '',
		line INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (worktree_id, source_uid, edge_kind, target_name, qualifier, line),
		FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE
	)`,
	`CREATE INDEX idx_files_hash ON files(worktree_id, content_hash)`,
	`CREATE INDEX idx_nodes_path_lines ON nodes(worktree_id, path, start_line, end_line)`,
	`CREATE INDEX idx_nodes_name ON nodes(worktree_id, name)`,
	`CREATE INDEX idx_nodes_kind_exported ON nodes(worktree_id, kind, exported, is_test)`,
	`CREATE INDEX idx_nodes_module ON nodes(worktree_id, module_path)`,
	`CREATE INDEX idx_edges_target ON edges(worktree_id, edge_kind, target_uid, source_uid)`,
	`CREATE INDEX idx_edges_source ON edges(worktree_id, edge_kind, source_uid, target_uid)`,
	`CREATE INDEX idx_edges_source_path ON edges(worktree_id, source_path)`,
	`CREATE INDEX idx_raw_refs_target ON raw_refs(worktree_id, target_name)`,
	`CREATE INDEX idx_raw_refs_source_path ON raw_refs(worktree_id, source_path)`,
	`CREATE INDEX idx_raw_refs_kind ON raw_refs(worktree_id, edge_kind)`,
}

func createFixtureDB(t *testing.T, dbPath string, userVersion int, seed func(db *sql.DB)) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("db.Close(): %v", closeErr)
		}
	}()

	if userVersion >= 0 {
		for _, stmt := range testSchemaV1 {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("exec schema: %v", err)
			}
		}
		if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", userVersion)); err != nil {
			t.Fatalf("set user_version: %v", err)
		}
	}
	if seed != nil {
		seed(db)
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func seedRichFixture(t *testing.T, db *sql.DB, wtID, wtRoot, headSHA string) {
	t.Helper()
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '1')`, wtID)
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, ?, '2026-04-01T00:00:00Z')`,
		wtID, wtRoot, wtRoot, headSHA)

	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
		(?, 'pkg/core/core.go', 'h1', 'go', 'go_ast', 40, 400, 1000, '2026-04-01T00:00:00Z'),
		(?, 'pkg/api/handler.ts', 'h2', 'typescript', 'tree_sitter', 30, 300, 1000, '2026-04-01T00:00:00Z'),
		(?, 'pkg/core/core_test.go', 'h3', 'go', 'go_ast', 20, 200, 1000, '2026-04-01T00:00:00Z'),
		(?, 'scripts/helper.py', 'h4', 'python', 'lexical', 15, 150, 1000, '2026-04-01T00:00:00Z')`,
		wtID, wtID, wtID, wtID)

	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		(?, 'pkg/core/core.go:function:Compute', 'pkg/core/core.go', 'Compute', 'pkg/core.Compute', 'function', 'go', 'go_ast', 1, 0, 10, 25, 'func Compute(x int) int', '', 'pkg/core', 'h1'),
		(?, 'pkg/core/core.go:function:unusedHelper', 'pkg/core/core.go', 'unusedHelper', 'pkg/core.unusedHelper', 'function', 'go', 'go_ast', 0, 0, 27, 35, 'func unusedHelper()', '', 'pkg/core', 'h1'),
		(?, 'pkg/core/core.go:function:decoratedDead', 'pkg/core/core.go', 'decoratedDead', 'pkg/core.decoratedDead', 'function', 'go', 'go_ast', 0, 0, 36, 39, '@route func decoratedDead()', '', 'pkg/core', 'h1'),
		(?, 'pkg/core/core.go:function:main', 'pkg/core/core.go', 'main', 'pkg/core.main', 'function', 'go', 'go_ast', 0, 0, 1, 5, 'func main()', '', 'pkg/core', 'h1'),
		(?, 'pkg/api/handler.ts:function:Handle', 'pkg/api/handler.ts', 'Handle', 'pkg/api.Handle', 'function', 'typescript', 'tree_sitter', 1, 0, 5, 20, 'export function Handle()', '', 'pkg/api', 'h2'),
		(?, 'pkg/core/core_test.go:function:TestCompute', 'pkg/core/core_test.go', 'TestCompute', 'pkg/core.TestCompute', 'function', 'go', 'go_ast', 1, 1, 5, 15, 'func TestCompute(t *testing.T)', '', 'pkg/core', 'h3'),
		(?, 'scripts/helper.py:function:run_job', 'scripts/helper.py', 'run_job', 'scripts.run_job', 'function', 'python', 'lexical', 1, 0, 1, 10, 'def run_job():', '', 'scripts', 'h4')`,
		wtID, wtID, wtID, wtID, wtID, wtID, wtID)

	// Call graph: run_job -> Handle -> Compute; TestCompute -> Compute; plus a cycle Handle -> run_job to verify cycle protection.
	mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		(?, 'pkg/api/handler.ts:function:Handle', 'pkg/core/core.go:function:Compute', 'CALLS', 'pkg/api/handler.ts', 12, 'import_binding'),
		(?, 'scripts/helper.py:function:run_job', 'pkg/api/handler.ts:function:Handle', 'CALLS', 'scripts/helper.py', 4, 'repo_unique_name'),
		(?, 'pkg/api/handler.ts:function:Handle', 'scripts/helper.py:function:run_job', 'CALLS', 'pkg/api/handler.ts', 15, 'repo_unique_name'),
		(?, 'pkg/core/core_test.go:function:TestCompute', 'pkg/core/core.go:function:Compute', 'CALLS', 'pkg/core/core_test.go', 9, 'same_file'),
		(?, 'file:pkg/api/handler.ts', 'module:pkg/core', 'IMPORTS', 'pkg/api/handler.ts', 1, 'import_binding')`,
		wtID, wtID, wtID, wtID, wtID)
}

func TestOpenFailClosedCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("missing DB returns ErrNotIndexed", func(t *testing.T) {
		_, err := Open(ctx, filepath.Join(t.TempDir(), "does-not-exist.sqlite"))
		if !errors.Is(err, ErrNotIndexed) {
			t.Fatalf("Open(missing) error = %v, want ErrNotIndexed", err)
		}
	})

	t.Run("empty path returns error", func(t *testing.T) {
		_, err := Open(ctx, "   ")
		if err == nil {
			t.Fatal("Open(empty) succeeded, want error")
		}
	})

	t.Run("user_version mismatch returns ErrSchemaMismatch", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v3.sqlite")
		createFixtureDB(t, dbPath, 3, nil)
		_, err := Open(ctx, dbPath)
		if !errors.Is(err, ErrSchemaMismatch) {
			t.Fatalf("Open(v3) error = %v, want ErrSchemaMismatch", err)
		}
	})

	t.Run("user_version 0 returns ErrSchemaMismatch", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v0.sqlite")
		createFixtureDB(t, dbPath, 0, nil)
		_, err := Open(ctx, dbPath)
		if !errors.Is(err, ErrSchemaMismatch) {
			t.Fatalf("Open(v0) error = %v, want ErrSchemaMismatch", err)
		}
	})

	t.Run("valid v1 opens read-only and blocks writes", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v1.sqlite")
		wtRoot := t.TempDir()
		createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
			seedRichFixture(t, db, "wt1", wtRoot, "abc123")
		})
		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(v1) error = %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		if _, err := store.reader.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES ('x', 'y')`); err == nil {
			t.Fatal("write succeeded on read-only store, want error")
		}
	})
}

func TestQueriesAndTraversal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	wtRoot := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "graph.sqlite")
	createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
		seedRichFixture(t, db, "wt1", wtRoot, "deadbeef")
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

	// FindSymbols exact & fuzzy & filters
	syms, total, err := store.FindSymbols(ctx, SymbolQuery{Symbol: "Compute", MatchMode: "exact"})
	if err != nil || total != 1 || len(syms) != 1 || syms[0].Extractor != ExtractorGoAST {
		t.Fatalf("FindSymbols(exact Compute) = (%+v, %d, %v)", syms, total, err)
	}
	fuzzy, fTotal, err := store.FindSymbols(ctx, SymbolQuery{Symbol: "hand", MatchMode: "fuzzy", Language: "typescript", EntityTypes: []string{"function"}})
	if err != nil || fTotal != 1 || len(fuzzy) != 1 || fuzzy[0].Extractor != ExtractorTreeSitter {
		t.Fatalf("FindSymbols(fuzzy hand) = (%+v, %d, %v)", fuzzy, fTotal, err)
	}

	// SymbolsByFileRanges
	inRange, err := store.SymbolsByFileRanges(ctx, "pkg/core/core.go", []LineRange{{Start: 12, End: 14}})
	if err != nil || len(inRange) != 1 || inRange[0].Name != "Compute" {
		t.Fatalf("SymbolsByFileRanges = (%+v, %v)", inRange, err)
	}
	allInFile, err := store.SymbolsByFileRanges(ctx, "pkg/core/core.go", nil)
	if err != nil || len(allInFile) != 4 {
		t.Fatalf("SymbolsByFileRanges(all) len=%d err=%v", len(allInFile), err)
	}

	// GetCallers (transitive + cycle-safe)
	callers, cTotal, err := store.GetCallers(ctx, "pkg/core/core.go:function:Compute", 4, 20, 0)
	if err != nil || cTotal != 3 || len(callers) != 3 {
		t.Fatalf("GetCallers(Compute) = (len=%d total=%d err=%v)", len(callers), cTotal, err)
	}
	// GetCallees (transitive + cycle-safe)
	callees, ceTotal, err := store.GetCallees(ctx, "scripts/helper.py:function:run_job", 4, 20, 0)
	if err != nil || ceTotal != 2 || len(callees) != 2 {
		t.Fatalf("GetCallees(run_job) = (len=%d total=%d err=%v)", len(callees), ceTotal, err)
	}

	// FindCallChains
	chRes, err := store.FindCallChains(ctx, "scripts/helper.py:function:run_job", "pkg/core/core.go:function:Compute", 5, 10, 0)
	if err != nil || chRes.Total != 1 || len(chRes.Chains) != 1 || chRes.Chains[0].Depth != 2 || chRes.WalkTruncated {
		t.Fatalf("FindCallChains = (%+v, %v)", chRes, err)
	}

	// FindDeadCode (excludes main, TestCompute, Compute, Handle, run_job; excludes @route when requested)
	deadRes, err := store.FindDeadCode(ctx, DeadCodeQuery{ExcludeDecoratedWith: []string{"@route"}, Limit: 10})
	if err != nil || deadRes.Total != 1 || len(deadRes.Items) != 1 || deadRes.Items[0].Name != "unusedHelper" || deadRes.SymbolRootsExcluded != 0 {
		t.Fatalf("FindDeadCode = (%+v, %v)", deadRes, err)
	}

	// TopHubs & ModuleClusters
	hubs, err := store.TopHubs(ctx, 5)
	if err != nil || len(hubs) == 0 || hubs[0].Symbol.Name != "Compute" || hubs[0].InDegree != 2 {
		t.Fatalf("TopHubs = (%+v, %v)", hubs, err)
	}
	clusters, err := store.ModuleClusters(ctx, 10)
	if err != nil || len(clusters) != 3 {
		t.Fatalf("ModuleClusters = (%+v, %v)", clusters, err)
	}

	// Status
	st, err := store.Status(ctx)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if st.Store != "sqlite" || st.SchemaVersion != 1 || st.FileCount != 4 || st.NodeCount != 7 || st.EdgeCount != 5 {
		t.Fatalf("unexpected Status: %+v", st)
	}
	wantExtractors := strings.Join([]string{ExtractorGoAST, ExtractorLexical, ExtractorTreeSitter}, ",")
	if strings.Join(st.Extractors, ",") != wantExtractors {
		t.Fatalf("Status.Extractors = %v, want %s", st.Extractors, wantExtractors)
	}
}

func TestResolveWorktreeIdentityAndHomeDir(t *testing.T) {
	homeBase := t.TempDir()
	t.Setenv("ESHU_HOME", homeBase)

	repoDir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoDir, 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}
	runGit(repoDir, "init", "-q", "-b", "main")
	runGit(repoDir, "config", "user.email", "test@example.com")
	runGit(repoDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGit(repoDir, "add", "a.go")
	runGit(repoDir, "commit", "-q", "-m", "init")

	linkedDir := filepath.Join(t.TempDir(), "linked")
	runGit(repoDir, "worktree", "add", "-q", "-b", "wt-branch", linkedDir)

	idMain, err := ResolveWorktreeIdentity(repoDir)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity(main) error = %v", err)
	}
	idLinked, err := ResolveWorktreeIdentity(linkedDir)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity(linked) error = %v", err)
	}
	if idMain.CommonDirID != idLinked.CommonDirID {
		t.Fatalf("CommonDirID mismatch: main=%s linked=%s", idMain.CommonDirID, idLinked.CommonDirID)
	}
	if idMain.WorktreeID == idLinked.WorktreeID {
		t.Fatalf("WorktreeID should differ between linked worktrees: both=%s", idMain.WorktreeID)
	}
	wantSuffix := filepath.Join("local", "codegraph", idMain.CommonDirID, idMain.WorktreeID, "graph.sqlite")
	if !strings.HasSuffix(idMain.DBPath, wantSuffix) {
		t.Fatalf("DBPath = %q, want suffix %q", idMain.DBPath, wantSuffix)
	}
	if len(idMain.CommonDirID) != 40 || len(idMain.WorktreeID) != 40 {
		t.Fatalf("expected 40-hex-char SHA-256 prefix IDs, got common=%d wt=%d", len(idMain.CommonDirID), len(idMain.WorktreeID))
	}
}
