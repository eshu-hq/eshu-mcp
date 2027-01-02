// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sqlite3 "github.com/ncruces/go-sqlite3"
)

func TestResolveHomeDirAndWorkspaceRootVariants(t *testing.T) {
	t.Parallel()

	homeFn := func() (string, error) { return "/home/alice", nil }
	envFn := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	cases := []struct {
		name string
		env  map[string]string
		goos string
		want string
	}{
		{"ESHU_HOME tilde", map[string]string{"ESHU_HOME": "~/custom-eshu"}, "linux", filepath.Join("/home/alice", "custom-eshu")},
		{"darwin default", nil, "darwin", filepath.Join("/home/alice", "Library", "Application Support", "eshu")},
		{"windows LOCALAPPDATA", map[string]string{"LOCALAPPDATA": `C:\AppData`}, "windows", filepath.Join(`C:\AppData`, "eshu")},
		{"windows fallback", nil, "windows", filepath.Join("/home/alice", "AppData", "Local", "eshu")},
		{"linux XDG_DATA_HOME", map[string]string{"XDG_DATA_HOME": "~/xdg"}, "linux", filepath.Join("/home/alice", "xdg", "eshu")},
		{"linux default", nil, "linux", filepath.Join("/home/alice", ".local", "share", "eshu")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveHomeDir(envFn(tc.env), homeFn, tc.goos)
			if err != nil || got != tc.want {
				t.Fatalf("ResolveHomeDir(%s) = (%q, %v), want %q", tc.name, got, err, tc.want)
			}
		})
	}

	// ResolveWorkspaceRoot with .eshu.yaml, .git, and plain directory.
	base := t.TempDir()
	nested := filepath.Join(base, "a", "b")
	if err := os.MkdirAll(nested, 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatalf("EvalSymlinks(base): %v", err)
	}
	resolvedNested, err := filepath.EvalSymlinks(nested)
	if err != nil {
		t.Fatalf("EvalSymlinks(nested): %v", err)
	}

	gotPlain, err := ResolveWorkspaceRoot(nested, "")
	if err != nil || gotPlain != resolvedNested {
		t.Fatalf("ResolveWorkspaceRoot(plain) = (%q, %v), want %q", gotPlain, err, resolvedNested)
	}
	if err := os.WriteFile(filepath.Join(base, ".eshu.yaml"), []byte("version: 1\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(.eshu.yaml): %v", err)
	}
	gotMarker, err := ResolveWorkspaceRoot(nested, "")
	if err != nil || gotMarker != resolvedBase {
		t.Fatalf("ResolveWorkspaceRoot(.eshu.yaml) = (%q, %v), want %q", gotMarker, err, resolvedBase)
	}
	gotExplicit, err := ResolveWorkspaceRoot(base, nested)
	if err != nil || gotExplicit != resolvedNested {
		t.Fatalf("ResolveWorkspaceRoot(explicit) = (%q, %v), want %q", gotExplicit, err, resolvedNested)
	}
}

func TestFreshnessEdgeCasesAndGitignore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Gitignore pattern matching coverage (anchored, unanchored, dirOnly, negated, **).
	matcher := &gitignoreMatcher{}
	matcher.addRules([]gitignoreRule{
		parseGitignoreLine("", "*.tmp"),
		parseGitignoreLine("", "gen/"),
		parseGitignoreLine("", "/rootonly.go"),
		parseGitignoreLine("", "**/nested/*.go"),
		parseGitignoreLine("", "sub/**"),
		parseGitignoreLine("", "a/**/b.go"),
		parseGitignoreLine("", "!keep.tmp"),
	})
	if !matcher.isIgnored("x.tmp", false) || matcher.isIgnored("keep.tmp", false) {
		t.Fatal("negated gitignore rule failed")
	}
	if !matcher.isIgnored("gen", true) || matcher.isIgnored("gen", false) {
		t.Fatal("dirOnly gitignore rule failed")
	}
	if !matcher.isIgnored("rootonly.go", false) || matcher.isIgnored("other/rootonly.go", false) {
		t.Fatal("anchored gitignore rule failed")
	}
	if !matcher.isIgnored("x/nested/f.go", false) || !matcher.isIgnored("sub/x/y.go", false) || !matcher.isIgnored("a/x/y/b.go", false) {
		t.Fatal("** glob gitignore rule failed")
	}

	// Empty worktrees table -> ErrNotIndexed on query, unavailable on freshness.
	emptyDB := filepath.Join(t.TempDir(), "empty.sqlite")
	createFixtureDB(t, emptyDB, 1, nil)
	emptyStore, err := Open(ctx, emptyDB, WithBusyTimeoutMS(2000), WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err != nil {
		t.Fatalf("Open(emptyDB): %v", err)
	}
	defer func() {
		if closeErr := emptyStore.Close(); closeErr != nil {
			t.Errorf("emptyStore.Close(): %v", closeErr)
		}
	}()

	if emptyStore.DBPath() == "" {
		t.Fatal("DBPath should be non-empty")
	}
	if _, _, err := emptyStore.FindSymbols(ctx, SymbolQuery{Symbol: "X"}); !errors.Is(err, ErrNotIndexed) {
		t.Fatalf("FindSymbols(empty) err = %v, want ErrNotIndexed", err)
	}
	rep, err := emptyStore.CheckFreshness(ctx, "")
	if err != nil || rep.State != "unavailable" {
		t.Fatalf("CheckFreshness(empty) = (%+v, %v), want unavailable", rep, err)
	}
	if st, err := emptyStore.Status(ctx); err != nil || st.FileCount != 0 {
		t.Fatalf("Status(empty) = (%+v, %v)", st, err)
	}
}

func TestFreshnessInProgressMovedHeadAndBusy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// In-progress index flag -> stale; moved HEAD -> stale; deleted file -> stale.
	repoDir := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGit("add", ".")
	runGit("commit", "-q", "-m", "c1")
	head1 := runGit("rev-parse", "HEAD")
	resolvedRepo, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		t.Fatalf("EvalSymlinks(repoDir): %v", err)
	}

	// In-progress DB
	inProgDB := filepath.Join(t.TempDir(), "inprog.sqlite")
	createFixtureDB(t, inProgDB, 1, func(db *sql.DB) {
		if _, execErr := db.Exec(`INSERT INTO meta(key, value) VALUES ('worktree_in_progress:wt', '1')`); execErr != nil {
			t.Fatalf("insert meta: %v", execErr)
		}
		if _, execErr := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt', ?, ?, ?, '2026-04-01T00:00:00Z')`, resolvedRepo, resolvedRepo, head1); execErr != nil {
			t.Fatalf("insert worktrees: %v", execErr)
		}
	})
	stInProg, err := Open(ctx, inProgDB)
	if err != nil {
		t.Fatalf("Open(inProgDB): %v", err)
	}
	defer func() {
		if closeErr := stInProg.Close(); closeErr != nil {
			t.Errorf("stInProg.Close(): %v", closeErr)
		}
	}()
	repInProg, err := stInProg.CheckFreshness(ctx, resolvedRepo)
	if err != nil || repInProg.State != "stale" {
		t.Fatalf("in-progress freshness = (%+v, %v), want stale", repInProg, err)
	}

	// Moved HEAD DB
	if err := os.WriteFile(filepath.Join(repoDir, "b.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(b.go): %v", err)
	}
	runGit("add", ".")
	runGit("commit", "-q", "-m", "c2")

	movedDB := filepath.Join(t.TempDir(), "moved.sqlite")
	createFixtureDB(t, movedDB, 1, func(db *sql.DB) {
		if _, execErr := db.Exec(`INSERT INTO meta(key, value) VALUES ('worktree_clean:wt', '1')`); execErr != nil {
			t.Fatalf("insert meta: %v", execErr)
		}
		if _, execErr := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt', ?, ?, ?, '2026-04-01T00:00:00Z')`, resolvedRepo, resolvedRepo, head1); execErr != nil {
			t.Fatalf("insert worktrees: %v", execErr)
		}
	})
	stMoved, err := Open(ctx, movedDB)
	if err != nil {
		t.Fatalf("Open(movedDB): %v", err)
	}
	defer func() {
		if closeErr := stMoved.Close(); closeErr != nil {
			t.Errorf("stMoved.Close(): %v", closeErr)
		}
	}()
	repMoved, err := stMoved.CheckFreshness(ctx, resolvedRepo)
	if err != nil || repMoved.State != "stale" || !strings.Contains(repMoved.Reason, "HEAD moved") {
		t.Fatalf("moved HEAD freshness = (%+v, %v), want stale HEAD moved", repMoved, err)
	}

	// Busy error classification + FindDeadCode offset bound + directory path Open error
	if !isBusyOrLockedErr(sqlite3.BUSY) || !isBusyOrLockedErr(sqlite3.LOCKED) || !isBusyOrLockedErr(errors.New("database is locked")) {
		t.Fatal("isBusyOrLockedErr failed to classify busy/locked errors")
	}
	if _, err := Open(ctx, t.TempDir()); !errors.Is(err, ErrNotIndexed) {
		t.Fatalf("Open(dir) error = %v, want ErrNotIndexed", err)
	}
	if _, err := stMoved.FindDeadCode(ctx, DeadCodeQuery{Offset: 5000}); err == nil {
		t.Fatal("FindDeadCode(offset=5000) succeeded, want max offset error")
	}
	if hits, tot, err := stMoved.GetCallers(ctx, " ", 2, 10, 0); err != nil || len(hits) != 0 || tot != 0 {
		t.Fatalf("GetCallers(blank uid) = (%v, %d, %v)", hits, tot, err)
	}
	if res, err := stMoved.FindCallChains(ctx, "u1", "u1", 2, 10, 0); err != nil || len(res.Chains) != 0 || res.Total != 0 || res.WalkTruncated {
		t.Fatalf("FindCallChains(same uid) = (%+v, %v)", res, err)
	}
}
