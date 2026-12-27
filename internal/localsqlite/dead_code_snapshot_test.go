// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func seedSnapshotV2Fixture(t *testing.T, db *sql.DB, wtID, wtRoot string) {
	t.Helper()
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '2')`)
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, 'sha-v1', '2026-04-01T00:00:00Z')`, wtID, wtRoot, wtRoot)
	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
		(?, 'pkg/a.go', 'hash-v1', 'go', 'go_ast', 10, 100, 1, '2026-04-01T00:00:00Z'),
		(?, 'pkg/a_test.go', 'hash-test-v1', 'go', 'go_ast', 10, 100, 1, '2026-04-01T00:00:00Z'),
		(?, 'pkg/gen.go', 'hash-gen-v1', 'go', 'go_ast', 10, 100, 1, '2026-04-01T00:00:00Z')`, wtID, wtID, wtID)
	mustExec(`INSERT INTO file_exactness(worktree_id, path, coverage_method, content_hash, analyzed_at) VALUES
		(?, 'pkg/a.go', 'compiler_go', 'hash-v1', '2026-04-01T00:00:00Z'),
		(?, 'pkg/a_test.go', 'compiler_go', 'hash-test-v1', '2026-04-01T00:00:00Z'),
		(?, 'pkg/gen.go', 'compiler_go', 'hash-gen-v1', '2026-04-01T00:00:00Z')`, wtID, wtID, wtID)
	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		(?, 'uid:live', 'pkg/a.go', 'Live', 'pkg.Live', 'function', 'go', 'go_ast', 1, 0, 1, 5, 'func Live()', '', 'pkg', 'hash-v1'),
		(?, 'uid:dead', 'pkg/a.go', 'dead', 'pkg.dead', 'function', 'go', 'go_ast', 0, 0, 7, 10, 'func dead()', '', 'pkg', 'hash-v1'),
		(?, 'uid:gen', 'pkg/gen.go', 'genFn', 'pkg.genFn', 'function', 'go', 'go_ast', 0, 0, 1, 5, 'func genFn()', '', 'pkg', 'hash-gen-v1')`, wtID, wtID, wtID)
	mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		(?, 'uid:live', 'uid:gen', 'CALLS', 'pkg/a.go', 3, 'compiler_go')`, wtID)
	mustExec(`INSERT INTO symbol_roots(worktree_id, uid, path, root_category, root_kind, framework, detail) VALUES
		(?, 'uid:live', 'pkg/a.go', 'http_and_rpc_roots', 'go.net_http_handler', 'net_http', 'route')`, wtID)
	mustExec(`INSERT INTO meta(key, value) VALUES (?, '["pkg/gen.go"]')`, generatedFilesMetaKey(wtID))
}

func TestLoadDeadCodeSnapshotConsistentUnderConcurrentWALWrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "wal-consistent.sqlite")
	wtRoot := t.TempDir()
	createSchemaFixtureDB(t, dbPath, 2, testSchemaV2Extra, nil, func(db *sql.DB) {
		seedSnapshotV2Fixture(t, db, "wt1", wtRoot)
	})

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open(v2) error = %v", err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	}()

	writerDB, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open writer db: %v", err)
	}
	defer func() {
		if closeErr := writerDB.Close(); closeErr != nil {
			t.Errorf("writerDB.Close(): %v", closeErr)
		}
	}()

	hookCalled := false
	var hookErr error
	store.deadCodeSnapshotReadHook = func() {
		hookCalled = true
		tx, txErr := writerDB.BeginTx(ctx, nil)
		if txErr != nil {
			hookErr = txErr
			return
		}
		stmts := []string{
			`UPDATE files SET content_hash = 'hash-v2' WHERE worktree_id = 'wt1' AND path = 'pkg/a.go'`,
			`UPDATE file_exactness SET content_hash = 'hash-v2' WHERE worktree_id = 'wt1' AND path = 'pkg/a.go'`,
			`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', 'pkg/new.go', 'hash-new', 'go', 'go_ast', 5, 50, 2, '2026-04-02T00:00:00Z')`,
			`INSERT INTO file_exactness(worktree_id, path, coverage_method, content_hash, analyzed_at) VALUES ('wt1', 'pkg/new.go', 'compiler_go', 'hash-new', '2026-04-02T00:00:00Z')`,
			`INSERT INTO exactness_blockers(worktree_id, path, blocker_kind, line, detail) VALUES ('wt1', 'pkg/a.go', 'reflect_usage', 4, 'concurrent write')`,
		}
		for _, stmt := range stmts {
			if _, execErr := tx.ExecContext(ctx, stmt); execErr != nil {
				if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
					hookErr = errors.Join(execErr, rbErr)
					return
				}
				hookErr = execErr
				return
			}
		}
		hookErr = tx.Commit()
	}

	snap1, err := store.LoadDeadCodeSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadDeadCodeSnapshot(1) error = %v", err)
	}
	if !hookCalled {
		t.Fatal("deadCodeSnapshotReadHook was not called")
	}
	if hookErr != nil {
		t.Fatalf("concurrent WAL write in hook failed: %v", hookErr)
	}

	// Snapshot 1 must see pre-commit state across ALL tables (no torn read).
	fileHashByPath := make(map[string]string, len(snap1.Files))
	var genMarked, testMarked bool
	for _, f := range snap1.Files {
		fileHashByPath[f.Path] = f.ContentHash
		if f.Path == "pkg/gen.go" && f.IsGenerated {
			genMarked = true
		}
		if f.Path == "pkg/a_test.go" && f.IsTest {
			testMarked = true
		}
	}
	covHashByPath := make(map[string]string, len(snap1.Coverage))
	for _, c := range snap1.Coverage {
		covHashByPath[c.Path] = c.ContentHash
	}
	if fileHashByPath["pkg/a.go"] != "hash-v1" || covHashByPath["pkg/a.go"] != "hash-v1" {
		t.Fatalf("torn snapshot detected: file hash=%q coverage hash=%q, want both hash-v1",
			fileHashByPath["pkg/a.go"], covHashByPath["pkg/a.go"])
	}
	if _, leaked := covHashByPath["pkg/new.go"]; leaked {
		t.Fatalf("post-hook WAL insert leaked into file_exactness of snapshot 1: %+v", snap1.Coverage)
	}
	if len(snap1.Blockers) != 0 {
		t.Fatalf("post-hook WAL blocker leaked into snapshot 1: %+v", snap1.Blockers)
	}
	if !genMarked || !testMarked {
		t.Fatalf("snapshot 1 flags genMarked=%v testMarked=%v, want both true", genMarked, testMarked)
	}

	// A subsequent snapshot after the WAL commit must see the new consistent v2 state.
	store.deadCodeSnapshotReadHook = nil
	snap2, err := store.LoadDeadCodeSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadDeadCodeSnapshot(2) error = %v", err)
	}
	var sawNewFile, sawNewCov bool
	for _, f := range snap2.Files {
		if f.Path == "pkg/a.go" && f.ContentHash != "hash-v2" {
			t.Errorf("snapshot 2 pkg/a.go file hash = %q, want hash-v2", f.ContentHash)
		}
		if f.Path == "pkg/new.go" {
			sawNewFile = true
		}
	}
	for _, c := range snap2.Coverage {
		if c.Path == "pkg/a.go" && c.ContentHash != "hash-v2" {
			t.Errorf("snapshot 2 pkg/a.go coverage hash = %q, want hash-v2", c.ContentHash)
		}
		if c.Path == "pkg/new.go" {
			sawNewCov = true
		}
	}
	if !sawNewFile || !sawNewCov || len(snap2.Blockers) != 1 {
		t.Fatalf("snapshot 2 did not observe committed WAL state: newFile=%v newCov=%v blockers=%+v",
			sawNewFile, sawNewCov, snap2.Blockers)
	}
}

func TestLoadDeadCodeSnapshotCorruptMetaFailsClosedAndV1Rejected(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	for _, metaKey := range []string{skippedFilesMetaKey("wt1"), generatedFilesMetaKey("wt1")} {
		for _, badJSON := range []string{`{bad json`, `{"not":"an array"}`} {
			t.Run(metaKey+"_"+badJSON, func(t *testing.T) {
				dbPath := filepath.Join(t.TempDir(), "corrupt-meta.sqlite")
				wtRoot := t.TempDir()
				createSchemaFixtureDB(t, dbPath, 2, testSchemaV2Extra, nil, func(db *sql.DB) {
					seedSnapshotV2Fixture(t, db, "wt1", wtRoot)
					if _, err := db.Exec(`INSERT OR REPLACE INTO meta(key, value) VALUES (?, ?)`, metaKey, badJSON); err != nil {
						t.Fatalf("insert corrupt meta: %v", err)
					}
				})
				store, err := Open(ctx, dbPath)
				if err != nil {
					t.Fatalf("Open: %v", err)
				}
				defer func() {
					if closeErr := store.Close(); closeErr != nil {
						t.Errorf("store.Close(): %v", closeErr)
					}
				}()

				_, err = store.LoadDeadCodeSnapshot(ctx)
				if err == nil {
					t.Fatalf("LoadDeadCodeSnapshot with corrupt %s=%q succeeded, want error", metaKey, badJSON)
				}
				if !strings.Contains(err.Error(), metaKey) {
					t.Errorf("error %q should mention meta key %q", err.Error(), metaKey)
				}
			})
		}
	}

	t.Run("v1 store rejects LoadDeadCodeSnapshot with ErrSchemaMismatch", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v1.sqlite")
		wtRoot := t.TempDir()
		createSchemaFixtureDB(t, dbPath, 1, nil, nil, func(db *sql.DB) {
			seedRichFixture(t, db, "wt1", wtRoot, "sha1")
		})
		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(v1): %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		_, err = store.LoadDeadCodeSnapshot(ctx)
		if !errors.Is(err, ErrSchemaMismatch) {
			t.Fatalf("LoadDeadCodeSnapshot(v1) error = %v, want ErrSchemaMismatch", err)
		}
	})
}

func TestFindDeadCodeScopePrefixSafeFiltering(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "scope-filter.sqlite")
	wtRoot := t.TempDir()
	createSchemaFixtureDB(t, dbPath, 2, testSchemaV2Extra, nil, func(db *sql.DB) {
		mustExec := func(q string, args ...any) {
			if _, err := db.Exec(q, args...); err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
		mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '2')`)
		mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, 'sha', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)
		mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
			('wt1', 'pkg/foo_bar/a.go', 'h1', 'go', 'go_ast', 10, 100, 1, '2026-04-01T00:00:00Z'),
			('wt1', 'pkg/fooXbar/b.go', 'h2', 'go', 'go_ast', 10, 100, 1, '2026-04-01T00:00:00Z'),
			('wt1', 'pkg/foo_bar_extra/c.go', 'h3', 'go', 'go_ast', 10, 100, 1, '2026-04-01T00:00:00Z'),
			('wt1', 'Pkg/foo_bar/d.go', 'h4', 'go', 'go_ast', 10, 100, 1, '2026-04-01T00:00:00Z')`)
		mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
			('wt1', 'uid:a', 'pkg/foo_bar/a.go', 'deadA', 'a.deadA', 'function', 'go', 'go_ast', 0, 0, 1, 5, 'func deadA()', '', 'pkg/foo_bar', 'h1'),
			('wt1', 'uid:a_root', 'pkg/foo_bar/a.go', 'rootA', 'a.rootA', 'function', 'go', 'go_ast', 0, 0, 6, 10, 'func rootA()', '', 'pkg/foo_bar', 'h1'),
			('wt1', 'uid:b', 'pkg/fooXbar/b.go', 'deadB', 'b.deadB', 'function', 'go', 'go_ast', 0, 0, 1, 5, 'func deadB()', '', 'pkg/fooXbar', 'h2'),
			('wt1', 'uid:c', 'pkg/foo_bar_extra/c.go', 'deadC', 'c.deadC', 'function', 'go', 'go_ast', 0, 0, 1, 5, 'func deadC()', '', 'pkg/foo_bar_extra', 'h3'),
			('wt1', 'uid:d', 'Pkg/foo_bar/d.go', 'deadD', 'd.deadD', 'function', 'go', 'go_ast', 0, 0, 1, 5, 'func deadD()', '', 'Pkg/foo_bar', 'h4')`)
		mustExec(`INSERT INTO symbol_roots(worktree_id, uid, path, root_category, root_kind, framework, detail) VALUES
			('wt1', 'uid:a_root', 'pkg/foo_bar/a.go', 'http_and_rpc_roots', 'go.net_http_handler', 'net_http', '')`)
	})

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	}()

	// Directory scope with underscore must not match fooXbar, foo_bar_extra, or Pkg/foo_bar.
	res, err := store.FindDeadCode(ctx, DeadCodeQuery{ScopePrefix: "pkg/foo_bar", Limit: 10})
	if err != nil {
		t.Fatalf("FindDeadCode(pkg/foo_bar) error = %v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 || res.Items[0].UID != "uid:a" || res.SymbolRootsExcluded != 1 {
		t.Fatalf("FindDeadCode(pkg/foo_bar) = %+v, want only uid:a and SymbolRootsExcluded=1", res)
	}

	// Exact file path scope matches that file only.
	resFile, err := store.FindDeadCode(ctx, DeadCodeQuery{ScopePrefix: "pkg/fooXbar/b.go", Limit: 10})
	if err != nil {
		t.Fatalf("FindDeadCode(exact file) error = %v", err)
	}
	if resFile.Total != 1 || len(resFile.Items) != 1 || resFile.Items[0].UID != "uid:b" || resFile.SymbolRootsExcluded != 0 {
		t.Fatalf("FindDeadCode(exact file) = %+v, want only uid:b and SymbolRootsExcluded=0", resFile)
	}
}
