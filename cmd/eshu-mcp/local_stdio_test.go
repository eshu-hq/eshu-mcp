// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-mcp/internal/localstdio"
	_ "github.com/ncruces/go-sqlite3/driver"
)

func TestIsStdioModeArgsAndEnv(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		env  map[string]string
		want bool
	}{
		{"default http", nil, nil, false},
		{"flag --transport stdio", []string{"--transport", "stdio", "--local-sqlite"}, nil, true},
		{"flag --transport=stdio", []string{"--transport=stdio"}, nil, true},
		{"flag -transport stdio", []string{"-transport", "stdio"}, nil, true},
		{"flag -transport=STDIO", []string{"-transport=STDIO"}, nil, true},
		{"env stdio", nil, map[string]string{"ESHU_MCP_TRANSPORT": "stdio"}, true},
		{"flag http overrides env stdio", []string{"--transport", "http"}, map[string]string{"ESHU_MCP_TRANSPORT": "stdio"}, false},
		{"empty transport flag falls back to env stdio", []string{"--transport="}, map[string]string{"ESHU_MCP_TRANSPORT": "stdio"}, true},
		{"after double dash ignored", []string{"--", "--transport", "stdio"}, nil, false},
		{"last transport flag wins stdio", []string{"--transport", "http", "--transport", "stdio", "--local-sqlite"}, nil, true},
		{"last transport flag wins http", []string{"--transport", "stdio", "--transport=http"}, nil, false},
		{"transport flag before double dash wins over after", []string{"--transport", "stdio", "--", "--transport", "http"}, nil, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := isStdioTransport(tc.args, e2eEnvGetter(tc.env))
			if got != tc.want {
				t.Errorf("isStdioTransport(%v, %v) = %v, want %v", tc.args, tc.env, got, tc.want)
			}
		})
	}
}

func TestFailClosedTransportAndLocalSQLiteCombinations(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		args    []string
		env     map[string]string
		wantSub string
	}{
		{
			name:    "stdio flag without local-sqlite",
			args:    []string{"--transport", "stdio"},
			wantSub: "--local-sqlite",
		},
		{
			name:    "stdio env without local-sqlite",
			args:    []string{"--core-base-url", "https://core:8443"},
			env:     map[string]string{"ESHU_MCP_TRANSPORT": "stdio", "ESHU_API_KEY": "k"},
			wantSub: "not supported",
		},
		{
			name:    "local-sqlite with default http transport",
			args:    []string{"--local-sqlite"},
			wantSub: "--transport stdio",
		},
		{
			name:    "local-sqlite with explicit http transport",
			args:    []string{"--transport", "http", "--local-sqlite"},
			wantSub: "--transport stdio",
		},
		{
			name:    "unknown transport flag",
			args:    []string{"--transport", "grpc"},
			wantSub: "not supported",
		},
		{
			name:    "invalid surface in stdio mode",
			args:    []string{"--transport", "stdio", "--local-sqlite", "--surface", "bogus"},
			wantSub: "surface",
		},
		{
			name:    "invalid shape in stdio mode",
			args:    []string{"--transport", "stdio", "--local-sqlite", "--shape", "bogus"},
			wantSub: "shape",
		},
		{
			name:    "missing worktree directory in stdio mode",
			args:    []string{"--transport", "stdio", "--local-sqlite", "--worktree", filepath.Join(t.TempDir(), "does-not-exist")},
			wantSub: "worktree",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			err := runWithIO(context.Background(), tc.args, e2eEnvGetter(tc.env), strings.NewReader(""), &out, &errOut, quietLogger())
			if err == nil {
				t.Fatalf("runWithIO(%v) succeeded, want error containing %q", tc.args, tc.wantSub)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantSub)) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantSub)
			}
			if out.Len() != 0 {
				t.Fatalf("stdout must be empty on error, got %q", out.String())
			}
		})
	}
}

func seedLocalSQLiteDB(t *testing.T, dbPath, wtID, wtRoot string, fileBody []byte) {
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

	stmts := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE worktrees (worktree_id TEXT PRIMARY KEY, common_dir TEXT NOT NULL, worktree_root TEXT NOT NULL, head_sha TEXT NOT NULL DEFAULT '', indexed_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE files (worktree_id TEXT NOT NULL, path TEXT NOT NULL, content_hash TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, line_count INTEGER NOT NULL DEFAULT 0, size_bytes INTEGER NOT NULL DEFAULT 0, mtime_ns INTEGER NOT NULL DEFAULT 0, indexed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id) REFERENCES worktrees(worktree_id) ON DELETE CASCADE)`,
		`CREATE TABLE nodes (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, name TEXT NOT NULL, qualified TEXT NOT NULL, kind TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, exported INTEGER NOT NULL DEFAULT 0, is_test INTEGER NOT NULL DEFAULT 0, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL, signature TEXT NOT NULL DEFAULT '', receiver TEXT NOT NULL DEFAULT '', module_path TEXT NOT NULL DEFAULT '', content_hash TEXT NOT NULL, PRIMARY KEY (worktree_id, uid), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE edges (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, target_uid TEXT NOT NULL, edge_kind TEXT NOT NULL, source_path TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, resolution_method TEXT NOT NULL, PRIMARY KEY (worktree_id, source_uid, target_uid, edge_kind, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE raw_refs (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, source_path TEXT NOT NULL, edge_kind TEXT NOT NULL, target_name TEXT NOT NULL, qualifier TEXT NOT NULL DEFAULT '', line INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (worktree_id, source_uid, edge_kind, target_name, qualifier, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE INDEX idx_files_hash ON files(worktree_id, content_hash)`,
		`CREATE INDEX idx_nodes_path_lines ON nodes(worktree_id, path, start_line, end_line)`,
		`CREATE INDEX idx_nodes_name ON nodes(worktree_id, name)`,
		`CREATE INDEX idx_nodes_kind_exported ON nodes(worktree_id, kind, exported, is_test)`,
		`CREATE INDEX idx_nodes_module ON nodes(worktree_id, module_path)`,
		`CREATE INDEX idx_edges_target ON edges(worktree_id, edge_kind, target_uid, source_uid)`,
		`CREATE INDEX idx_edges_source ON edges(worktree_id, edge_kind, source_uid, target_uid)`,
		`CREATE INDEX idx_edges_source_path ON edges(worktree_id, source_path)`,
		`PRAGMA user_version = 1`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}

	sum := sha256.Sum256(fileBody)
	hashHex := hex.EncodeToString(sum[:])
	info, err := os.Stat(filepath.Join(wtRoot, "hello.go"))
	if err != nil {
		t.Fatalf("Stat hello.go: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1')`); err != nil {
		t.Fatalf("insert meta: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, '', '2026-04-01T00:00:00Z')`, wtID, wtRoot, wtRoot); err != nil {
		t.Fatalf("insert worktree: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES (?, 'hello.go', ?, 'go', 'go_ast', 2, ?, ?, '2026-04-01T00:00:00Z')`,
		wtID, hashHex, info.Size(), info.ModTime().UnixNano()); err != nil {
		t.Fatalf("insert file: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES (?, 'hello.go:function:Hello', 'hello.go', 'Hello', 'Hello', 'function', 'go', 'go_ast', 1, 0, 2, 2, 'func Hello()', '', '.', ?)`,
		wtID, hashHex); err != nil {
		t.Fatalf("insert node: %v", err)
	}
}

func TestLocalStdioSessionStdoutPurityAndQueries(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	src := []byte("package main\nfunc Hello() {}\n")
	if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	id, err := localsqlite.ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}
	seedLocalSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, src)

	frames := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Hello"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_repo_map","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"get_index_status","arguments":{}}}`,
	}, "\n") + "\n"

	var stdout, stderr bytes.Buffer
	args := []string{
		"--transport", "stdio",
		"--local-sqlite",
		"--worktree", wtRoot,
		"--auto-index=false",
	}
	if err := runWithIO(context.Background(), args, os.Getenv, strings.NewReader(frames), &stdout, &stderr, nil); err != nil {
		t.Fatalf("runWithIO(stdio) error = %v (stderr=%s)", err, stderr.String())
	}

	// Every single line on stdout MUST be valid JSON-RPC 2.0; logs MUST go to stderr only.
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d stdout lines, want 5:\n%s", len(lines), stdout.String())
	}
	for i, line := range lines {
		var resp localstdio.JSONRPCResponse
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("stdout line %d is not valid JSON-RPC: %v (%q)", i, err, line)
		}
		if resp.JSONRPC != "2.0" || resp.Error != nil {
			t.Fatalf("stdout line %d unexpected JSON-RPC response: %+v", i, resp)
		}
	}
	if stderr.Len() == 0 {
		t.Fatal("expected structured slog output on stderr")
	}
	if !strings.Contains(lines[2], `"Hello"`) || !strings.Contains(lines[2], `"exact"`) {
		t.Fatalf("find_symbol response unexpected: %s", lines[2])
	}
	if len(lines[3]) > 65536 || !strings.Contains(lines[3], `"bytes_div_4"`) {
		t.Fatalf("get_repo_map response unexpected: %s", lines[3])
	}
}

func TestLocalStdioAutoIndexSubprocessHookAndFallback(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	src := []byte("package main\nfunc Hello() {}\n")
	if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	id, err := localsqlite.ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}

	// Pre-build a fixture DB in a staging path; the fake indexer binary copies it
	// into id.DBPath only when invoked with `local index --quiet --worktree <root>`.
	stagingDB := filepath.Join(t.TempDir(), "staged.sqlite")
	seedLocalSQLiteDB(t, stagingDB, id.WorktreeID, id.WorktreeRoot, src)

	markerPath := filepath.Join(t.TempDir(), "indexer-args.txt")
	fakeBin := filepath.Join(t.TempDir(), "fake-eshu")
	script := "#!/bin/sh\nset -e\necho \"$@\" > " + markerPath + "\nmkdir -p \"" + filepath.Dir(id.DBPath) + "\"\ncp \"" + stagingDB + "\" \"" + id.DBPath + "\"\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile(fake-eshu): %v", err)
	}

	frames := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Hello"}}}` + "\n"
	var stdout, stderr bytes.Buffer
	args := []string{
		"--transport", "stdio",
		"--local-sqlite",
		"--worktree", wtRoot,
		"--auto-index=true",
		"--indexer-binary", fakeBin,
	}
	if err := runWithIO(context.Background(), args, os.Getenv, strings.NewReader(frames), &stdout, &stderr, nil); err != nil {
		t.Fatalf("runWithIO(auto-index) error = %v", err)
	}
	gotArgs, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatalf("expected fake indexer to run: %v", err)
	}
	if !strings.Contains(string(gotArgs), "local index --quiet --worktree ") {
		t.Fatalf("indexer args = %q, want 'local index --quiet --worktree ...'", string(gotArgs))
	}
	if !strings.Contains(stdout.String(), `"Hello"`) {
		t.Fatalf("expected Hello after auto-index, got %s", stdout.String())
	}

	// Missing indexer binary + missing DB returns structured backend_unavailable with remediation.
	emptyHome := t.TempDir()
	t.Setenv("ESHU_HOME", emptyHome)
	var failOut, failErr bytes.Buffer
	failArgs := []string{
		"--transport", "stdio",
		"--local-sqlite",
		"--worktree", wtRoot,
		"--auto-index=true",
		"--indexer-binary", filepath.Join(t.TempDir(), "no-such-binary"),
	}
	if err := runWithIO(context.Background(), failArgs, os.Getenv, strings.NewReader(frames), &failOut, &failErr, nil); err != nil {
		t.Fatalf("runWithIO(missing binary) returned transport error %v, want structured backend_unavailable", err)
	}
	if !strings.Contains(failOut.String(), `"backend_unavailable"`) || !strings.Contains(failOut.String(), "local index") {
		t.Fatalf("expected backend_unavailable + remediation guidance, got %s", failOut.String())
	}

	// Failing indexer binary (non-zero exit with stderr) also returns backend_unavailable.
	badBin := filepath.Join(t.TempDir(), "failing-eshu")
	if err := os.WriteFile(badBin, []byte("#!/bin/sh\necho 'disk full' >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatalf("WriteFile(badBin): %v", err)
	}
	var badOut, badErr bytes.Buffer
	t.Setenv(localIndexerBinEnv, badBin)
	if err := runWithIO(context.Background(), []string{
		"--transport", "stdio",
		"--local-sqlite",
		"--worktree", wtRoot,
		"--auto-index=true",
		"--surface", "full",
		"--shape", "dual",
		"--compact=false",
	}, os.Getenv, strings.NewReader(frames), &badOut, &badErr, nil); err != nil {
		t.Fatalf("runWithIO(failing indexer) error = %v", err)
	}
	if !strings.Contains(badOut.String(), `"backend_unavailable"`) || !strings.Contains(badOut.String(), "disk full") {
		t.Fatalf("expected backend_unavailable with stderr detail, got %s", badOut.String())
	}

	// --auto-index=false with missing DB returns structured backend_unavailable.
	var noIdxOut, noIdxErr bytes.Buffer
	if err := runWithIO(context.Background(), []string{
		"--transport", "stdio",
		"--local-sqlite",
		"--worktree", wtRoot,
		"--auto-index=false",
	}, os.Getenv, strings.NewReader(frames), &noIdxOut, &noIdxErr, nil); err != nil {
		t.Fatalf("runWithIO(no-auto-index missing DB) error = %v", err)
	}
	if !strings.Contains(noIdxOut.String(), `"backend_unavailable"`) {
		t.Fatalf("expected backend_unavailable when DB missing and auto-index=false, got %s", noIdxOut.String())
	}
}

func TestManagedLocalReaderAllMethods(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	src := []byte("package main\nfunc Hello() {}\n")
	if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	id, err := localsqlite.ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}
	seedLocalSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, src)

	ctx := context.Background()
	r := newManagedLocalReader(id, "eshu", quietLogger())
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Errorf("r.Close(): %v", closeErr)
		}
	}()

	if r.WorktreeRoot() != id.WorktreeRoot {
		t.Fatalf("WorktreeRoot = %q, want %q", r.WorktreeRoot(), id.WorktreeRoot)
	}
	if err := r.EnsureFresh(ctx); err != nil {
		t.Fatalf("EnsureFresh(already fresh) = %v", err)
	}
	if _, _, err := r.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Hello"}); err != nil {
		t.Fatalf("FindSymbols: %v", err)
	}
	if _, err := r.SymbolsByFileRanges(ctx, "hello.go", nil); err != nil {
		t.Fatalf("SymbolsByFileRanges: %v", err)
	}
	if _, _, err := r.GetCallers(ctx, "hello.go:function:Hello", 2, 10, 0); err != nil {
		t.Fatalf("GetCallers: %v", err)
	}
	if _, _, err := r.GetCallees(ctx, "hello.go:function:Hello", 2, 10, 0); err != nil {
		t.Fatalf("GetCallees: %v", err)
	}
	if _, _, err := r.FindCallChains(ctx, "hello.go:function:Hello", "hello.go:function:Other", 3, 5, 0); err != nil {
		t.Fatalf("FindCallChains: %v", err)
	}
	if _, err := r.FindDeadCode(ctx, localsqlite.DeadCodeQuery{Limit: 10}); err != nil {
		t.Fatalf("FindDeadCode: %v", err)
	}
	if _, err := r.LoadDeadCodeSnapshot(ctx); !errors.Is(err, localsqlite.ErrSchemaMismatch) {
		t.Fatalf("LoadDeadCodeSnapshot(v1) err = %v, want ErrSchemaMismatch", err)
	}
	if _, err := r.TopHubs(ctx, 5); err != nil {
		t.Fatalf("TopHubs: %v", err)
	}
	if _, err := r.ModuleClusters(ctx, 5); err != nil {
		t.Fatalf("ModuleClusters: %v", err)
	}
	if _, err := r.Status(ctx); err != nil {
		t.Fatalf("Status: %v", err)
	}
	if _, err := r.CheckFreshness(ctx, id.WorktreeRoot); err != nil {
		t.Fatalf("CheckFreshness: %v", err)
	}

	// Missing DB propagates ErrNotIndexed with remediation hint on every Reader method.
	missingID := id
	missingID.DBPath = filepath.Join(t.TempDir(), "missing.sqlite")
	missing := newManagedLocalReader(missingID, "eshu", quietLogger())
	defer func() {
		if closeErr := missing.Close(); closeErr != nil {
			t.Errorf("missing.Close(): %v", closeErr)
		}
	}()
	if _, _, err := missing.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Hello"}); err == nil {
		t.Fatal("FindSymbols(missing) expected error")
	}
	if _, err := missing.SymbolsByFileRanges(ctx, "hello.go", nil); err == nil {
		t.Fatal("SymbolsByFileRanges(missing) expected error")
	}
	if _, _, err := missing.GetCallers(ctx, "u", 2, 10, 0); err == nil {
		t.Fatal("GetCallers(missing) expected error")
	}
	if _, _, err := missing.GetCallees(ctx, "u", 2, 10, 0); err == nil {
		t.Fatal("GetCallees(missing) expected error")
	}
	if _, _, err := missing.FindCallChains(ctx, "u1", "u2", 2, 5, 0); err == nil {
		t.Fatal("FindCallChains(missing) expected error")
	}
	if _, err := missing.FindDeadCode(ctx, localsqlite.DeadCodeQuery{Limit: 10}); err == nil {
		t.Fatal("FindDeadCode(missing) expected error")
	}
	if _, err := missing.LoadDeadCodeSnapshot(ctx); err == nil {
		t.Fatal("LoadDeadCodeSnapshot(missing) expected error")
	}
	if _, err := missing.TopHubs(ctx, 5); err == nil {
		t.Fatal("TopHubs(missing) expected error")
	}
	if _, err := missing.ModuleClusters(ctx, 5); err == nil {
		t.Fatal("ModuleClusters(missing) expected error")
	}
	if _, err := missing.Status(ctx); err == nil {
		t.Fatal("Status(missing) expected error")
	}
	if _, err := missing.CheckFreshness(ctx, missingID.WorktreeRoot); err == nil {
		t.Fatal("CheckFreshness(missing) expected error")
	}
}

func TestHelpExitsCleanly(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"--help"}, {"-h"}, {"--transport", "stdio", "--help"}, {"--transport", "stdio", "-h"},
	} {
		var out, errOut, logBuf bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
		err := runWithIO(context.Background(), args, e2eEnvGetter(nil), strings.NewReader(""), &out, &errOut, logger)
		if err != nil {
			t.Fatalf("runWithIO(%v) = %v, want nil", args, err)
		}
		if out.Len() != 0 {
			t.Errorf("runWithIO(%v) stdout = %q, want empty", args, out.String())
		}
		if strings.Contains(logBuf.String(), `"level":"ERROR"`) || strings.Contains(logBuf.String(), "ERROR") {
			t.Errorf("runWithIO(%v) logged ERROR: %s", args, logBuf.String())
		}
		for _, want := range []string{"--local-sqlite", "--transport", "--shape", "--surface", "--compact", "--worktree", "--auto-index"} {
			if !strings.Contains(errOut.String(), want) {
				t.Errorf("runWithIO(%v) usage missing %q: %q", args, want, errOut.String())
			}
		}
	}
}
