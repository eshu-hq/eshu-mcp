// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckFreshnessAcceptsGoASTTreeSitterAndLexical(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	repoDir := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
		return string(out)
	}
	runGit("init", "-q", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")

	files := map[string]struct {
		body      string
		lang      string
		extractor string
	}{
		"main.go":     {"package main\nfunc main() {}\n", "go", ExtractorGoAST},
		"app.ts":      {"export function greet() { return 1 }\n", "typescript", ExtractorTreeSitter},
		"extra.scala": {"object Main { def run() = 1 }\n", "scala", ExtractorTreeSitter},
		"script.py":   {"def run():\n    return 1\n", "python", ExtractorLexical},
	}

	for name, f := range files {
		full := filepath.Join(repoDir, name)
		if err := os.WriteFile(full, []byte(f.body), 0o644); err != nil {
			t.Fatalf("WriteFile(%s): %v", name, err)
		}
	}
	runGit("add", ".")
	runGit("commit", "-q", "-m", "initial")

	headOut := runGit("rev-parse", "HEAD")
	headSHA := headOut[:len(headOut)-1]

	dbPath := filepath.Join(t.TempDir(), "graph.sqlite")
	resolvedRoot, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}

	createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
		wtID := "wt-fresh"
		if _, err := db.Exec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '1')`, wtID); err != nil {
			t.Fatalf("insert meta: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, ?, '2026-04-01T00:00:00Z')`,
			wtID, resolvedRoot, resolvedRoot, headSHA); err != nil {
			t.Fatalf("insert worktree: %v", err)
		}
		for name, f := range files {
			info, err := os.Stat(filepath.Join(resolvedRoot, name))
			if err != nil {
				t.Fatalf("Stat(%s): %v", name, err)
			}
			h := sha256Hex([]byte(f.body))
			if _, err := db.Exec(
				`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES (?, ?, ?, ?, ?, 2, ?, ?, '2026-04-01T00:00:00Z')`,
				wtID, name, h, f.lang, f.extractor, info.Size(), info.ModTime().UnixNano(),
			); err != nil {
				t.Fatalf("insert file %s: %v", name, err)
			}
		}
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

	// 1. Clean tree with go_ast + tree_sitter (including .scala) + lexical MUST be fresh (git fast-path).
	rep, err := store.CheckFreshness(ctx, resolvedRoot)
	if err != nil {
		t.Fatalf("CheckFreshness(clean) error = %v", err)
	}
	if rep.State != "fresh" || rep.ChangedFiles != 0 || rep.DeletedFiles != 0 {
		t.Fatalf("CheckFreshness(clean git fast-path) = %+v, want fresh with 0 changes", rep)
	}

	// 2. Fallback walk path (when worktree_clean=0) MUST ALSO keep clean tree_sitter DB fresh!
	assertWalkFreshnessWithTreeSitter(t, ctx, resolvedRoot, headSHA, files, store)
}

func assertWalkFreshnessWithTreeSitter(
	t *testing.T,
	ctx context.Context,
	resolvedRoot string,
	headSHA string,
	files map[string]struct {
		body      string
		lang      string
		extractor string
	},
	store *Store,
) {
	t.Helper()
	// Write a second DB copy with worktree_clean=0 to exercise the full walk path.
	walkDB := filepath.Join(t.TempDir(), "walk.sqlite")
	createFixtureDB(t, walkDB, 1, func(db *sql.DB) {
		wtID := "wt-walk"
		if _, err := db.Exec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('worktree_clean:' || ?, '0')`, wtID); err != nil {
			t.Fatalf("insert meta: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, ?, '2026-04-01T00:00:00Z')`,
			wtID, resolvedRoot, resolvedRoot, headSHA); err != nil {
			t.Fatalf("insert worktree: %v", err)
		}
		for name, f := range files {
			info, err := os.Stat(filepath.Join(resolvedRoot, name))
			if err != nil {
				t.Fatalf("Stat(%s): %v", name, err)
			}
			h := sha256Hex([]byte(f.body))
			if _, err := db.Exec(
				`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES (?, ?, ?, ?, ?, 2, ?, ?, '2026-04-01T00:00:00Z')`,
				wtID, name, h, f.lang, f.extractor, info.Size(), info.ModTime().UnixNano(),
			); err != nil {
				t.Fatalf("insert file %s: %v", name, err)
			}
		}
	})
	walkStore, err := Open(ctx, walkDB)
	if err != nil {
		t.Fatalf("Open(walkDB) error = %v", err)
	}
	defer func() {
		if closeErr := walkStore.Close(); closeErr != nil {
			t.Errorf("walkStore.Close(): %v", closeErr)
		}
	}()

	walkRep, err := walkStore.CheckFreshness(ctx, resolvedRoot)
	if err != nil {
		t.Fatalf("CheckFreshness(walk) error = %v", err)
	}
	if walkRep.State != "fresh" || walkRep.ChangedFiles != 0 || walkRep.DeletedFiles != 0 {
		t.Fatalf("CheckFreshness(clean full walk with tree_sitter) = %+v, want fresh", walkRep)
	}

	// 3. Modifying the tree_sitter file marks both fast-path and walk-path stale.
	if err := os.WriteFile(filepath.Join(resolvedRoot, "app.ts"), []byte("export function greet() { return 2 }\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(modified): %v", err)
	}
	dirtyRep, err := store.CheckFreshness(ctx, resolvedRoot)
	if err != nil {
		t.Fatalf("CheckFreshness(dirty) error = %v", err)
	}
	if dirtyRep.State != "stale" || dirtyRep.ChangedFiles != 1 {
		t.Fatalf("CheckFreshness(dirty) = %+v, want stale with 1 changed file", dirtyRep)
	}

	dirtyWalkRep, err := walkStore.CheckFreshness(ctx, resolvedRoot)
	if err != nil {
		t.Fatalf("CheckFreshness(dirty walk) error = %v", err)
	}
	if dirtyWalkRep.State != "stale" || dirtyWalkRep.ChangedFiles != 1 {
		t.Fatalf("CheckFreshness(dirty walk) = %+v, want stale with 1 changed file", dirtyWalkRep)
	}
}
