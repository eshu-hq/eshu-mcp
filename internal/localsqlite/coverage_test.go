// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	sqlite3 "github.com/ncruces/go-sqlite3"
)

func defaultNow() time.Time { return time.Now() }

func TestCoverageStoreHelpersAndWalkDeletions(t *testing.T) {
	t.Parallel()

	// Store error wrapping & identity option coverage.
	s := &Store{}
	if got := s.wrapDBErr("q", sqlite3.BUSY); !errors.Is(got, ErrStoreBusy) {
		t.Fatalf("wrapDBErr(BUSY) = %v, want ErrStoreBusy", got)
	}
	if s.Metrics().BusyRetries != 1 {
		t.Fatalf("BusyRetries = %d, want 1", s.Metrics().BusyRetries)
	}
	if got := wrapOpenErr("open", sqlite3.LOCKED); !errors.Is(got, ErrStoreBusy) {
		t.Fatalf("wrapOpenErr(LOCKED) = %v, want ErrStoreBusy", got)
	}
	if got := wrapOpenErr("open", errors.New("other")); got == nil || errors.Is(got, ErrStoreBusy) {
		t.Fatalf("wrapOpenErr(other) = %v", got)
	}
	if s.Close() != nil {
		t.Fatal("Close on nil reader should return nil")
	}

	// Utility helper coverage.
	if !isSupportedSourceFile("foo.go") || !isSupportedSourceFile("bar.ts") || isSupportedSourceFile("readme.md") {
		t.Fatal("isSupportedSourceFile mismatch")
	}
	if !hasPrunedDirSegment("node_modules/pkg/a.js") || hasPrunedDirSegment("src/a.js") {
		t.Fatal("hasPrunedDirSegment mismatch")
	}
	if relativeModulePath("a.go") != "." || relativeModulePath("pkg/a.go") != "pkg" {
		t.Fatal("relativeModulePath mismatch")
	}
	if chunks := chunkStrings([]string{"a", "b", "c"}, 2); len(chunks) != 2 || len(chunks[0]) != 2 {
		t.Fatalf("chunkStrings = %v", chunks)
	}
	if chunkStrings(nil, 2) != nil {
		t.Fatal("chunkStrings(nil) should be nil")
	}
	if joinOSPath([]string{"C:", "Users"}) == "" || joinOSPath([]string{"C:"}) == "" || joinOSPath(nil) == "" {
		t.Fatal("joinOSPath failed")
	}
	if _, ok := flipFirstASCIIAlpha("12345"); ok {
		t.Fatal("flipFirstASCIIAlpha(digits) should be false")
	}
	if alt, ok := flipFirstASCIIAlpha("Abc"); !ok || alt != "abc" {
		t.Fatalf("flipFirstASCIIAlpha(Abc) = (%q, %v)", alt, ok)
	}
	if got, err := nearestExistingDir(filepath.Join(t.TempDir(), "nonexistent", "child")); err != nil || got == "" {
		t.Fatalf("nearestExistingDir = (%q, %v)", got, err)
	}
}

func TestFreshnessWalkDeletionsAndClosedStoreErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Real git repo exercising: .gitignore loading, pruned dir skipping, deleted file detection on BOTH git fast-path and walk path, plus untracked supported file on git fast-path.
	repoDir := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, string(out))
		}
		return string(out)
	}
	runGit("init", "-q", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, ".gitignore"), []byte("# comment\nignored.go\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(.gitignore): %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repoDir, "node_modules"), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "node_modules", "skip.js"), []byte("x\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(skip.js): %v", err)
	}
	bodyA := []byte("package a\nfunc A() {}\n")
	if err := os.WriteFile(filepath.Join(repoDir, "a.go"), bodyA, 0o644); err != nil {
		t.Fatalf("WriteFile(a.go): %v", err)
	}
	runGit("add", ".gitignore", "a.go")
	runGit("commit", "-q", "-m", "init")
	headOut := runGit("rev-parse", "HEAD")
	headSHA := headOut[:len(headOut)-1]
	resolvedRoot, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}

	dbPath := filepath.Join(t.TempDir(), "del.sqlite")
	wtID := "wt-del"
	createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
		info, statErr := os.Stat(filepath.Join(resolvedRoot, "a.go"))
		if statErr != nil {
			t.Fatalf("Stat(a.go): %v", statErr)
		}
		if _, execErr := db.Exec(`INSERT INTO meta(key, value) VALUES ('worktree_clean:' || ?, '1')`, wtID); execErr != nil {
			t.Fatalf("insert meta: %v", execErr)
		}
		if _, execErr := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, ?, '2026-04-01T00:00:00Z')`, wtID, resolvedRoot, resolvedRoot, headSHA); execErr != nil {
			t.Fatalf("insert worktrees: %v", execErr)
		}
		if _, execErr := db.Exec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES (?, 'a.go', ?, 'go', 'go_ast', 2, ?, ?, '2026-04-01T00:00:00Z')`, wtID, sha256Hex(bodyA), info.Size(), info.ModTime().UnixNano()); execErr != nil {
			t.Fatalf("insert files: %v", execErr)
		}
	})

	id := WorktreeIdentity{WorktreeID: wtID, CommonDir: resolvedRoot, WorktreeRoot: resolvedRoot, DBPath: dbPath}
	store, err := Open(ctx, dbPath, WithWorktreeIdentity(id))
	if err != nil {
		t.Fatalf("Open(WithWorktreeIdentity): %v", err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	}()

	// Delete a.go and add untracked new.go & ignored.go & notes.txt
	if err := os.Remove(filepath.Join(resolvedRoot, "a.go")); err != nil {
		t.Fatalf("Remove(a.go): %v", err)
	}
	if err := os.WriteFile(filepath.Join(resolvedRoot, "new.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(new.go): %v", err)
	}
	if err := os.WriteFile(filepath.Join(resolvedRoot, "ignored.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(ignored.go): %v", err)
	}
	if err := os.WriteFile(filepath.Join(resolvedRoot, "notes.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(notes.txt): %v", err)
	}

	rep, err := store.CheckFreshness(ctx, resolvedRoot)
	if err != nil || rep.State != "stale" || rep.DeletedFiles != 1 || rep.ChangedFiles != 1 {
		t.Fatalf("CheckFreshness(deleted+new git fast-path) = (%+v, %v), want stale 1 changed 1 deleted", rep, err)
	}

	// Same scenario on walk path (worktree_clean=0).
	walkDB := filepath.Join(t.TempDir(), "delwalk.sqlite")
	createFixtureDB(t, walkDB, 1, func(db *sql.DB) {
		if _, execErr := db.Exec(`INSERT INTO meta(key, value) VALUES ('worktree_clean:' || ?, '0')`, wtID); execErr != nil {
			t.Fatalf("insert meta: %v", execErr)
		}
		if _, execErr := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, ?, '2026-04-01T00:00:00Z')`, wtID, resolvedRoot, resolvedRoot, headSHA); execErr != nil {
			t.Fatalf("insert worktrees: %v", execErr)
		}
		if _, execErr := db.Exec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES (?, 'a.go', ?, 'go', 'go_ast', 2, 10, 10, '2026-04-01T00:00:00Z')`, wtID, sha256Hex(bodyA)); execErr != nil {
			t.Fatalf("insert files: %v", execErr)
		}
	})
	walkStore, err := Open(ctx, walkDB)
	if err != nil {
		t.Fatalf("Open(walkDB): %v", err)
	}
	defer func() {
		if closeErr := walkStore.Close(); closeErr != nil {
			t.Errorf("walkStore.Close(): %v", closeErr)
		}
	}()

	walkRep, err := walkStore.CheckFreshness(ctx, resolvedRoot)
	if err != nil || walkRep.State != "stale" || walkRep.DeletedFiles != 1 || walkRep.ChangedFiles != 1 {
		t.Fatalf("CheckFreshness(deleted+new walk) = (%+v, %v), want stale 1 changed 1 deleted", walkRep, err)
	}

	// Nonexistent worktree root returns unavailable freshness without error.
	missingRep, err := walkStore.CheckFreshness(ctx, filepath.Join(t.TempDir(), "no-such-dir"))
	if err != nil || missingRep.State != "unavailable" {
		t.Fatalf("CheckFreshness(missing root) = (%+v, %v), want unavailable", missingRep, err)
	}
	assertPaginationPastEnd(t, ctx, store, resolvedRoot)
}

func assertPaginationPastEnd(t *testing.T, ctx context.Context, store *Store, resolvedRoot string) {
	t.Helper()
	// parseGitStatusPorcelainZ with rename (R ) and copy (C ) entries + paths().
	parsed := parseGitStatusPorcelainZ([]byte("R  new.go\x00old.go\x00M  mod.go\x00ab\x00"))
	if len(parsed) != 2 || len(parsed[0].paths()) != 2 || len(parsed[1].paths()) != 1 {
		t.Fatalf("parseGitStatusPorcelainZ = %+v", parsed)
	}
	if emptyPaths := (gitStatusEntry{}).paths(); emptyPaths != nil {
		t.Fatalf("empty gitStatusEntry.paths() = %v, want nil", emptyPaths)
	}

	// Pagination past end returns nil rows with preserved total; ModuleClusters respects rowLimit.
	if recs, tot, err := store.FindSymbols(ctx, SymbolQuery{Offset: 100}); err != nil || recs != nil || tot != 0 {
		t.Fatalf("FindSymbols(past end) = (%v, %d, %v)", recs, tot, err)
	}
	if res, err := store.FindDeadCode(ctx, DeadCodeQuery{Offset: 100}); err != nil || res.Items != nil || res.Total != 0 {
		t.Fatalf("FindDeadCode(past end) = (%+v, %v)", res, err)
	}
	if hits, tot, err := store.GetCallers(ctx, "no-uid", 2, 10, 100); err != nil || hits != nil || tot != 0 {
		t.Fatalf("GetCallers(past end) = (%v, %d, %v)", hits, tot, err)
	}
	if res, err := store.FindCallChains(ctx, "u1", "u2", 2, 10, 100); err != nil || res.Chains != nil || res.Total != 0 || res.WalkTruncated {
		t.Fatalf("FindCallChains(past end) = (%+v, %v)", res, err)
	}
	if mods, err := store.ModuleClusters(ctx, 1); err != nil || len(mods) > 1 {
		t.Fatalf("ModuleClusters(limit=1) = (%v, %v)", mods, err)
	}
	if recs, err := store.SymbolsByFileRanges(ctx, "   ", nil); err != nil || recs != nil {
		t.Fatalf("SymbolsByFileRanges(blank) = (%v, %v)", recs, err)
	}

	// cleanGitEnv strips ambient GIT_* variables; resolveCanonicalDir accepts file path.
	cleaned := cleanGitEnv([]string{"PATH=/bin", "GIT_DIR=/x", "GIT_INDEX_FILE=/y", "HOME=/tmp"})
	if len(cleaned) != 2 {
		t.Fatalf("cleanGitEnv = %v, want 2 entries", cleaned)
	}
	fileInDir := filepath.Join(resolvedRoot, "new.go")
	if gotDir, err := resolveCanonicalDir(fileInDir); err != nil || gotDir != resolvedRoot {
		t.Fatalf("resolveCanonicalDir(file) = (%q, %v), want %q", gotDir, err, resolvedRoot)
	}
	if ruleMatches(gitignoreRule{baseDir: "sub", pattern: "*.go"}, "other/a.go") {
		t.Fatal("ruleMatches should reject mismatched baseDir")
	}
	if !ruleMatches(gitignoreRule{baseDir: "sub", pattern: "*.go"}, "sub/a.go") {
		t.Fatal("ruleMatches should match matching baseDir")
	}
	if clampPositive(999, 10, 50) != 50 || clampPositive(0, 10, 50) != 10 {
		t.Fatal("clampPositive edge cases failed")
	}
}

func TestCorruptDBHomeErrorsAndClosedStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	repoDir := t.TempDir()
	resolvedRoot, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	fileInDir := filepath.Join(resolvedRoot, "new.go")
	if err := os.WriteFile(fileInDir, []byte("package a\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(new.go): %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "closed.sqlite")
	createFixtureDB(t, dbPath, 1, nil)

	// Corrupt non-SQLite file fails closed on Open.
	corruptPath := filepath.Join(t.TempDir(), "corrupt.sqlite")
	if err := os.WriteFile(corruptPath, []byte("not a valid sqlite database file"), 0o644); err != nil {
		t.Fatalf("WriteFile(corrupt): %v", err)
	}
	if _, err := Open(ctx, corruptPath); err == nil {
		t.Fatal("Open(corrupt) succeeded, want error")
	}

	// ResolveHomeDir propagates userHomeDir error across platforms.
	badHome := func() (string, error) { return "", errors.New("no home") }
	emptyEnv := func(string) string { return "" }
	for _, goos := range []string{"darwin", "linux", "windows"} {
		if _, err := ResolveHomeDir(emptyEnv, badHome, goos); err == nil {
			t.Errorf("ResolveHomeDir(%s) with failing home succeeded, want error", goos)
		}
	}
	if _, err := ResolveHomeDir(func(k string) string {
		if k == "ESHU_HOME" {
			return "~/x"
		}
		return ""
	}, badHome, "linux"); err == nil {
		t.Fatal("ResolveHomeDir(~/x) with failing home succeeded, want error")
	}

	// Canceled context during walk/hash fails cleanly.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := discoverWorkspaceFiles(canceled, resolvedRoot, defaultMaxFileBytes, nil); err == nil {
		t.Fatal("discoverWorkspaceFiles(canceled) succeeded, want error")
	}
	if _, _, err := diffFilesAgainstIndex(canceled, []discoveredFile{{RelPath: "new.go", AbsPath: fileInDir}}, nil, 2, defaultNow()); err == nil {
		t.Fatal("diffFilesAgainstIndex(canceled) succeeded, want error")
	}

	// Querying a closed store surfaces wrapped DB errors on every query method.
	closedStore, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open(closedStore): %v", err)
	}
	if err := closedStore.Close(); err != nil {
		t.Fatalf("Close(): %v", err)
	}
	if _, _, err := closedStore.FindSymbols(ctx, SymbolQuery{Symbol: "A"}); err == nil {
		t.Fatal("FindSymbols on closed store expected error")
	}
	if _, err := closedStore.SymbolsByFileRanges(ctx, "a.go", nil); err == nil {
		t.Fatal("SymbolsByFileRanges on closed store expected error")
	}
	if _, _, err := closedStore.GetCallers(ctx, "u1", 2, 10, 0); err == nil {
		t.Fatal("GetCallers on closed store expected error")
	}
	if _, _, err := closedStore.GetCallees(ctx, "u1", 2, 10, 0); err == nil {
		t.Fatal("GetCallees on closed store expected error")
	}
	if _, err := closedStore.FindCallChains(ctx, "u1", "u2", 2, 10, 0); err == nil {
		t.Fatal("FindCallChains on closed store expected error")
	}
	if _, err := closedStore.FindDeadCode(ctx, DeadCodeQuery{Limit: 10}); err == nil {
		t.Fatal("FindDeadCode on closed store expected error")
	}
	if _, err := closedStore.TopHubs(ctx, 5); err == nil {
		t.Fatal("TopHubs on closed store expected error")
	}
	if _, err := closedStore.ModuleClusters(ctx, 5); err == nil {
		t.Fatal("ModuleClusters on closed store expected error")
	}
	if _, err := closedStore.Status(ctx); err == nil {
		t.Fatal("Status on closed store expected error")
	}
	if _, err := closedStore.CheckFreshness(ctx, resolvedRoot); err == nil {
		t.Fatal("CheckFreshness on closed store expected error")
	}
}
