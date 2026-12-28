// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	_ "github.com/ncruces/go-sqlite3/driver"
)

func TestLoadDeadCodeSnapshotPopulatesPackageNameAndOffsetPagination(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	wt := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "local.sqlite")

	// Write real Go files on disk so LoadDeadCodeSnapshot resolves PackageName:
	// - app.go is package main (root-level non-main.go file)
	// - lib/helper.go is package libmain with a zero-arg func main() helper
	// - app_test.go exercises test-only consumers
	if err := os.MkdirAll(filepath.Join(wt, "lib"), 0o750); err != nil {
		t.Fatalf("mkdir lib: %v", err)
	}
	filesOnDisk := map[string]string{
		"app.go":        "package main\nfunc init() {}\nfunc main() {}\nfunc deadA() {}\nfunc deadB() {}\nfunc testOnlyA() {}\nfunc testOnlyB() {}\n",
		"lib/helper.go": "package libmain\nfunc main() {}\n",
		"app_test.go":   "package main\nimport \"testing\"\nfunc TestOnlyA(t *testing.T) { testOnlyA() }\nfunc TestOnlyB(t *testing.T) { testOnlyB() }\n",
	}
	hashes := make(map[string]string, len(filesOnDisk))
	for rel, content := range filesOnDisk {
		raw := []byte(content)
		if err := os.WriteFile(filepath.Join(wt, filepath.FromSlash(rel)), raw, 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
		sum := sha256.Sum256(raw)
		hashes[rel] = hex.EncodeToString(sum[:])
	}

	rawDB, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := rawDB.Close(); closeErr != nil {
			t.Errorf("close rawDB: %v", closeErr)
		}
	})

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, execErr := rawDB.ExecContext(ctx, q, args...); execErr != nil {
			t.Fatalf("exec %q: %v", q, execErr)
		}
	}
	for _, stmt := range []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE worktrees (worktree_id TEXT PRIMARY KEY, common_dir TEXT NOT NULL, worktree_root TEXT NOT NULL, head_sha TEXT NOT NULL DEFAULT '', indexed_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE files (worktree_id TEXT NOT NULL, path TEXT NOT NULL, content_hash TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, line_count INTEGER NOT NULL DEFAULT 0, size_bytes INTEGER NOT NULL DEFAULT 0, mtime_ns INTEGER NOT NULL DEFAULT 0, indexed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id) REFERENCES worktrees(worktree_id) ON DELETE CASCADE)`,
		`CREATE TABLE nodes (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, name TEXT NOT NULL, qualified TEXT NOT NULL, kind TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, exported INTEGER NOT NULL DEFAULT 0, is_test INTEGER NOT NULL DEFAULT 0, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL, signature TEXT NOT NULL DEFAULT '', receiver TEXT NOT NULL DEFAULT '', module_path TEXT NOT NULL DEFAULT '', content_hash TEXT NOT NULL, PRIMARY KEY (worktree_id, uid), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE edges (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, target_uid TEXT NOT NULL, edge_kind TEXT NOT NULL, source_path TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, resolution_method TEXT NOT NULL, PRIMARY KEY (worktree_id, source_uid, target_uid, edge_kind, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE raw_refs (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, source_path TEXT NOT NULL, edge_kind TEXT NOT NULL, target_name TEXT NOT NULL, qualifier TEXT NOT NULL DEFAULT '', line INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (worktree_id, source_uid, edge_kind, target_name, qualifier, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE file_exactness (worktree_id TEXT NOT NULL, path TEXT NOT NULL, coverage_method TEXT NOT NULL, content_hash TEXT NOT NULL, analyzed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE exactness_blockers (worktree_id TEXT NOT NULL, path TEXT NOT NULL, blocker_kind TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, detail TEXT NOT NULL DEFAULT '', PRIMARY KEY (worktree_id, path, blocker_kind, line, detail), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE symbol_roots (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, root_category TEXT NOT NULL, root_kind TEXT NOT NULL, framework TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '', PRIMARY KEY (worktree_id, uid, root_category, root_kind), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`PRAGMA user_version = 2`,
	} {
		mustExec(stmt)
	}

	const wtID = "wt-v031"
	const now = "2026-12-28T16:30:00Z"
	mustExec(
		`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, ?, ?)`,
		wtID, wt, wt, "abcdef123456", now,
	)
	mustExec(`INSERT INTO meta(key, value) VALUES (?, ?)`, "unsupported_files:"+wtID, `{"total":0,"by_extension":{}}`)
	mustExec(`INSERT INTO meta(key, value) VALUES (?, ?)`, "skipped_files:"+wtID, `[]`)
	mustExec(`INSERT INTO meta(key, value) VALUES (?, ?)`, "skipped_file_blockers:"+wtID, `[]`)

	for _, rel := range []string{"app.go", "lib/helper.go", "app_test.go"} {
		mustExec(
			`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES (?, ?, ?, 'go', 'go_ast', 6, 100, 1, ?)`,
			wtID, rel, hashes[rel], now,
		)
	}
	// Certify only app_test.go so the scope is mixed-coverage (no symbol_roots
	// for app.go or lib/helper.go), exercising exactdeadcode v0.3.1 PackageName.
	mustExec(
		`INSERT INTO file_exactness(worktree_id, path, coverage_method, content_hash, analyzed_at) VALUES (?, 'app_test.go', 'compiler_go', ?, ?)`,
		wtID, hashes["app_test.go"], now,
	)

	insertNode := func(uid, p, name, sig, mod, hash string, isTest int) {
		mustExec(
			`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash)
			 VALUES (?, ?, ?, ?, ?, 'function', 'go', 'go_ast', 0, ?, 1, 2, ?, '', ?, ?)`,
			wtID, uid, p, name, name, isTest, sig, mod, hash,
		)
	}
	insertNode("app.go:function:init", "app.go", "init", "func init()", ".", hashes["app.go"], 0)
	insertNode("app.go:function:main", "app.go", "main", "func main()", ".", hashes["app.go"], 0)
	insertNode("app.go:function:deadA", "app.go", "deadA", "func deadA()", ".", hashes["app.go"], 0)
	insertNode("app.go:function:deadB", "app.go", "deadB", "func deadB()", ".", hashes["app.go"], 0)
	insertNode("app.go:function:testOnlyA", "app.go", "testOnlyA", "func testOnlyA()", ".", hashes["app.go"], 0)
	insertNode("app.go:function:testOnlyB", "app.go", "testOnlyB", "func testOnlyB()", ".", hashes["app.go"], 0)
	insertNode("lib/helper.go:function:main", "lib/helper.go", "main", "func main()", "lib", hashes["lib/helper.go"], 0)
	insertNode("app_test.go:function:TestOnlyA", "app_test.go", "TestOnlyA", "func TestOnlyA(t *testing.T)", ".", hashes["app_test.go"], 1)
	insertNode("app_test.go:function:TestOnlyB", "app_test.go", "TestOnlyB", "func TestOnlyB(t *testing.T)", ".", hashes["app_test.go"], 1)

	mustExec(
		`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		 (?, 'app_test.go:function:TestOnlyA', 'app.go:function:testOnlyA', 'CALLS', 'app_test.go', 3, 'compiler_go'),
		 (?, 'app_test.go:function:TestOnlyB', 'app.go:function:testOnlyB', 'CALLS', 'app_test.go', 4, 'compiler_go')`,
		wtID, wtID,
	)

	store, err := localsqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("localsqlite.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("close store: %v", closeErr)
		}
	})

	snap, err := store.LoadDeadCodeSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadDeadCodeSnapshot: %v", err)
	}
	pkgByPath := make(map[string]string, len(snap.Files))
	for _, f := range snap.Files {
		pkgByPath[f.Path] = f.PackageName
	}
	if pkgByPath["app.go"] != "main" {
		t.Fatalf("app.go PackageName = %q, want %q", pkgByPath["app.go"], "main")
	}
	if pkgByPath["lib/helper.go"] != "libmain" {
		t.Fatalf("lib/helper.go PackageName = %q, want %q", pkgByPath["lib/helper.go"], "libmain")
	}

	// Verify exactdeadcode v0.3.1 classifies app.go main() as suppressed root,
	// lib/helper.go main() as dead (non-main package), and applies offset=1
	// uniformly across dead, test_only_consumers, and suppressed.
	svc := localquery.NewService(store, localquery.WithWorktreeRoot(wt))
	full := exactdeadcode.Evaluate(snap, exactdeadcode.Options{Limit: 25, Offset: 0})
	if len(full.Suppressed) < 2 {
		t.Fatalf("expected >= 2 suppressed items (init + main), got %+v", full.Suppressed)
	}
	var sawAppMainSuppressed, sawLibMainDead bool
	for _, s := range full.Suppressed {
		if s.UID == "app.go:function:main" {
			sawAppMainSuppressed = true
		}
	}
	for _, d := range full.Dead {
		if d.UID == "lib/helper.go:function:main" {
			sawLibMainDead = true
		}
	}
	if !sawAppMainSuppressed {
		t.Fatalf("app.go:function:main should be suppressed root, dead=%+v suppressed=%+v", full.Dead, full.Suppressed)
	}
	if !sawLibMainDead {
		t.Fatalf("lib/helper.go:function:main (package libmain) should be dead, dead=%+v suppressed=%+v", full.Dead, full.Suppressed)
	}

	env, err := svc.FindDeadCode(ctx, localquery.FindDeadCodeRequest{Limit: 1, Offset: 1})
	if err != nil || env.Error != nil {
		t.Fatalf("FindDeadCode(limit=1, offset=1) = (%+v, %v)", env, err)
	}
	data, ok := env.Data.(localquery.DeadCodeData)
	if !ok {
		t.Fatalf("FindDeadCode data type = %T, want localquery.DeadCodeData", env.Data)
	}
	if len(data.Items) != 1 || data.Items[0].UID != full.Dead[1].UID {
		t.Fatalf("offset=1 Items = %+v, want [%s]", data.Items, full.Dead[1].UID)
	}
	if len(data.TestOnlyConsumers) != 1 || data.TestOnlyConsumers[0].UID != full.TestOnlyConsumers[1].UID {
		t.Fatalf("offset=1 TestOnlyConsumers = %+v, want [%s]", data.TestOnlyConsumers, full.TestOnlyConsumers[1].UID)
	}
	if len(data.Suppressed) != 1 || data.Suppressed[0].UID != full.Suppressed[1].UID {
		t.Fatalf("offset=1 Suppressed = %+v, want [%s]", data.Suppressed, full.Suppressed[1].UID)
	}

	// Staleness guard: modifying lib/helper.go on disk without re-indexing must
	// fail the ContentHash check and leave PackageName empty rather than leaking
	// post-snapshot edits into the snapshotted FileRecord.
	if err := os.WriteFile(filepath.Join(wt, "lib", "helper.go"), []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatalf("overwrite lib/helper.go: %v", err)
	}
	staleSnap, err := store.LoadDeadCodeSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadDeadCodeSnapshot(stale): %v", err)
	}
	for _, f := range staleSnap.Files {
		if f.Path == "lib/helper.go" && f.PackageName != "" {
			t.Fatalf("stale lib/helper.go PackageName = %q, want empty on ContentHash mismatch", f.PackageName)
		}
	}
}
