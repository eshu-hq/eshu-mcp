// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/localmcp"
)

func TestResolveIndexerBinaryAndInvocationHelpers(t *testing.T) {
	t.Parallel()

	foundLookPath := func(name string) (string, error) {
		if name == "eshu-local" {
			return "/usr/local/bin/eshu-local", nil
		}
		return "", errors.New("not found")
	}
	missingLookPath := func(string) (string, error) {
		return "", errors.New("not found")
	}

	if got := resolveIndexerBinary("", "", foundLookPath); got != "eshu-local" {
		t.Fatalf("resolveIndexerBinary(found) = %q, want eshu-local", got)
	}
	if got := resolveIndexerBinary("", "", missingLookPath); got != "eshu" {
		t.Fatalf("resolveIndexerBinary(missing) = %q, want eshu", got)
	}
	if got := resolveIndexerBinary("", "/env/eshu", foundLookPath); got != "/env/eshu" {
		t.Fatalf("resolveIndexerBinary(env) = %q, want /env/eshu", got)
	}
	if got := resolveIndexerBinary("/flag/eshu-local", "/env/eshu", missingLookPath); got != "/flag/eshu-local" {
		t.Fatalf("resolveIndexerBinary(flag) = %q, want /flag/eshu-local", got)
	}

	for _, tc := range []struct {
		bin        string
		standalone bool
		wantArgs   []string
	}{
		{"eshu-local", true, []string{"index", "--quiet", "--worktree", "/repo"}},
		{"/usr/local/bin/eshu-local", true, []string{"index", "--quiet", "--worktree", "/repo"}},
		{"/opt/bin/eshu-local.exe", true, []string{"index", "--quiet", "--worktree", "/repo"}},
		{"eshu", false, []string{"local", "index", "--quiet", "--worktree", "/repo"}},
		{"/opt/bin/eshu", false, []string{"local", "index", "--quiet", "--worktree", "/repo"}},
		{"/tmp/fake-eshu", false, []string{"local", "index", "--quiet", "--worktree", "/repo"}},
	} {
		if got := isStandaloneLocalBinary(tc.bin); got != tc.standalone {
			t.Errorf("isStandaloneLocalBinary(%q) = %v, want %v", tc.bin, got, tc.standalone)
		}
		if got := indexerArgs(tc.bin, "/repo"); !reflect.DeepEqual(got, tc.wantArgs) {
			t.Errorf("indexerArgs(%q) = %v, want %v", tc.bin, got, tc.wantArgs)
		}
	}

	if got := indexerCommandString("eshu-local", ""); got != "eshu-local index" {
		t.Fatalf("indexerCommandString(eshu-local, empty) = %q", got)
	}
	if got := indexerCommandString("eshu", ""); got != "eshu local index" {
		t.Fatalf("indexerCommandString(eshu, empty) = %q", got)
	}
	if got := indexerRemediationHint("eshu-local", "/repo"); !strings.Contains(got, `"eshu-local index --worktree /repo"`) ||
		!strings.Contains(got, localIndexerBinEnv) {
		t.Fatalf("indexerRemediationHint(eshu-local) = %q", got)
	}
}

func TestLocalStdioIndexerBinaryFallbackAndStandaloneArgs(t *testing.T) {
	writeFakeIndexer := func(t *testing.T, dir, name, markerPath, stagingDB, destDB string) string {
		t.Helper()
		binPath := filepath.Join(dir, name)
		script := "#!/bin/sh\nset -e\nPATH=\"/bin:/usr/bin:$PATH\"\necho \"$@\" > \"" + markerPath + "\"\nmkdir -p \"" + filepath.Dir(destDB) + "\"\ncp \"" + stagingDB + "\" \"" + destDB + "\"\n"
		if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
			t.Fatalf("WriteFile(%s): %v", binPath, err)
		}
		return binPath
	}

	frame := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Hello"}}}` + "\n"
	src := []byte("package main\nfunc Hello() {}\n")

	t.Run("default prefers eshu-local when on PATH with index args", func(t *testing.T) {
		homeDir := t.TempDir()
		t.Setenv("ESHU_HOME", homeDir)
		wtRoot := t.TempDir()
		if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		id, err := localmcp.ResolveWorktreeIdentity(wtRoot)
		if err != nil {
			t.Fatalf("ResolveWorktreeIdentity: %v", err)
		}
		stagingDB := filepath.Join(t.TempDir(), "staged.sqlite")
		seedLocalSQLiteDB(t, stagingDB, id.WorktreeID, id.WorktreeRoot, src)

		binDir := t.TempDir()
		markerPath := filepath.Join(t.TempDir(), "args.txt")
		writeFakeIndexer(t, binDir, "eshu-local", markerPath, stagingDB, id.DBPath)
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv(localIndexerBinEnv, "")

		var stdout, stderr bytes.Buffer
		args := []string{"--transport", "stdio", "--local-sqlite", "--worktree", wtRoot, "--auto-index=true"}
		if err := runWithIO(context.Background(), args, os.Getenv, strings.NewReader(frame), &stdout, &stderr, nil); err != nil {
			t.Fatalf("runWithIO: %v", err)
		}
		gotArgs, err := os.ReadFile(markerPath)
		if err != nil {
			t.Fatalf("expected eshu-local to run: %v", err)
		}
		trimmed := strings.TrimSpace(string(gotArgs))
		if !strings.HasPrefix(trimmed, "index --quiet --worktree ") {
			t.Fatalf("eshu-local args = %q, want prefix 'index --quiet --worktree '", trimmed)
		}
		if !strings.Contains(stdout.String(), `"Hello"`) {
			t.Fatalf("expected Hello after eshu-local auto-index, got %s", stdout.String())
		}
	})

	t.Run("default falls back to eshu with local index args when eshu-local absent", func(t *testing.T) {
		homeDir := t.TempDir()
		t.Setenv("ESHU_HOME", homeDir)
		wtRoot := t.TempDir()
		if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		id, err := localmcp.ResolveWorktreeIdentity(wtRoot)
		if err != nil {
			t.Fatalf("ResolveWorktreeIdentity: %v", err)
		}
		stagingDB := filepath.Join(t.TempDir(), "staged.sqlite")
		seedLocalSQLiteDB(t, stagingDB, id.WorktreeID, id.WorktreeRoot, src)

		binDir := t.TempDir()
		markerPath := filepath.Join(t.TempDir(), "args.txt")
		writeFakeIndexer(t, binDir, "eshu", markerPath, stagingDB, id.DBPath)
		// Isolate PATH to binDir only so no host eshu-local can interfere.
		t.Setenv("PATH", binDir)
		t.Setenv(localIndexerBinEnv, "")

		var stdout, stderr bytes.Buffer
		args := []string{"--transport", "stdio", "--local-sqlite", "--worktree", wtRoot, "--auto-index=true"}
		if err := runWithIO(context.Background(), args, os.Getenv, strings.NewReader(frame), &stdout, &stderr, nil); err != nil {
			t.Fatalf("runWithIO: %v", err)
		}
		gotArgs, err := os.ReadFile(markerPath)
		if err != nil {
			t.Fatalf("expected fallback eshu to run: %v", err)
		}
		trimmed := strings.TrimSpace(string(gotArgs))
		if !strings.HasPrefix(trimmed, "local index --quiet --worktree ") {
			t.Fatalf("fallback eshu args = %q, want prefix 'local index --quiet --worktree '", trimmed)
		}
		if !strings.Contains(stdout.String(), `"Hello"`) {
			t.Fatalf("expected Hello after eshu fallback auto-index, got %s", stdout.String())
		}
	})

	t.Run("explicit eshu-local binary uses index args and custom remediation hint", func(t *testing.T) {
		homeDir := t.TempDir()
		t.Setenv("ESHU_HOME", homeDir)
		wtRoot := t.TempDir()
		if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		id, err := localmcp.ResolveWorktreeIdentity(wtRoot)
		if err != nil {
			t.Fatalf("ResolveWorktreeIdentity: %v", err)
		}
		stagingDB := filepath.Join(t.TempDir(), "staged.sqlite")
		seedLocalSQLiteDB(t, stagingDB, id.WorktreeID, id.WorktreeRoot, src)

		markerPath := filepath.Join(t.TempDir(), "args.txt")
		explicitBin := writeFakeIndexer(t, t.TempDir(), "eshu-local", markerPath, stagingDB, id.DBPath)

		// First verify --auto-index=false surfaces configured --indexer-binary remediation hint.
		var hintOut, hintErr bytes.Buffer
		if err := runWithIO(context.Background(), []string{
			"--transport", "stdio",
			"--local-sqlite",
			"--worktree", wtRoot,
			"--auto-index=false",
			"--indexer-binary", explicitBin,
		}, os.Getenv, strings.NewReader(frame), &hintOut, &hintErr, nil); err != nil {
			t.Fatalf("runWithIO(no-auto-index): %v", err)
		}
		if !strings.Contains(hintOut.String(), explicitBin+" index --worktree") ||
			!strings.Contains(hintOut.String(), localIndexerBinEnv) {
			t.Fatalf("expected configured eshu-local remediation hint, got %s", hintOut.String())
		}

		// Then verify --auto-index=true invokes explicit eshu-local with `index --quiet --worktree`.
		var stdout, stderr bytes.Buffer
		if err := runWithIO(context.Background(), []string{
			"--transport", "stdio",
			"--local-sqlite",
			"--worktree", wtRoot,
			"--auto-index=true",
			"--indexer-binary", explicitBin,
		}, os.Getenv, strings.NewReader(frame), &stdout, &stderr, nil); err != nil {
			t.Fatalf("runWithIO(explicit eshu-local): %v", err)
		}
		gotArgs, err := os.ReadFile(markerPath)
		if err != nil {
			t.Fatalf("expected explicit eshu-local to run: %v", err)
		}
		if trimmed := strings.TrimSpace(string(gotArgs)); !strings.HasPrefix(trimmed, "index --quiet --worktree ") {
			t.Fatalf("explicit eshu-local args = %q, want prefix 'index --quiet --worktree '", trimmed)
		}
		if !strings.Contains(stdout.String(), `"Hello"`) {
			t.Fatalf("expected Hello after explicit eshu-local auto-index, got %s", stdout.String())
		}
	})
}
