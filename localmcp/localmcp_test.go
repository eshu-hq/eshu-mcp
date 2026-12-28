// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localmcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localstdio"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
	_ "github.com/ncruces/go-sqlite3/driver"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func seedTestSQLiteDB(t *testing.T, dbPath, wtID, wtRoot, symbolName string, fileBody []byte) {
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
		`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS worktrees (worktree_id TEXT PRIMARY KEY, common_dir TEXT NOT NULL, worktree_root TEXT NOT NULL, head_sha TEXT NOT NULL DEFAULT '', indexed_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS files (worktree_id TEXT NOT NULL, path TEXT NOT NULL, content_hash TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, line_count INTEGER NOT NULL DEFAULT 0, size_bytes INTEGER NOT NULL DEFAULT 0, mtime_ns INTEGER NOT NULL DEFAULT 0, indexed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id) REFERENCES worktrees(worktree_id) ON DELETE CASCADE)`,
		`CREATE TABLE IF NOT EXISTS nodes (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, name TEXT NOT NULL, qualified TEXT NOT NULL, kind TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, exported INTEGER NOT NULL DEFAULT 0, is_test INTEGER NOT NULL DEFAULT 0, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL, signature TEXT NOT NULL DEFAULT '', receiver TEXT NOT NULL DEFAULT '', module_path TEXT NOT NULL DEFAULT '', content_hash TEXT NOT NULL, PRIMARY KEY (worktree_id, uid), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE IF NOT EXISTS edges (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, target_uid TEXT NOT NULL, edge_kind TEXT NOT NULL, source_path TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, resolution_method TEXT NOT NULL, PRIMARY KEY (worktree_id, source_uid, target_uid, edge_kind, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE IF NOT EXISTS raw_refs (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, source_path TEXT NOT NULL, edge_kind TEXT NOT NULL, target_name TEXT NOT NULL, qualifier TEXT NOT NULL DEFAULT '', line INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (worktree_id, source_uid, edge_kind, target_name, qualifier, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE INDEX IF NOT EXISTS idx_files_hash ON files(worktree_id, content_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_path_lines ON nodes(worktree_id, path, start_line, end_line)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_name ON nodes(worktree_id, name)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_kind_exported ON nodes(worktree_id, kind, exported, is_test)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_module ON nodes(worktree_id, module_path)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_target ON edges(worktree_id, edge_kind, target_uid, source_uid)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_source ON edges(worktree_id, edge_kind, source_uid, target_uid)`,
		`CREATE INDEX IF NOT EXISTS idx_edges_source_path ON edges(worktree_id, source_path)`,
		`DELETE FROM worktrees`,
		`DELETE FROM meta`,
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
	uid := "hello.go:function:" + symbolName
	sig := "func " + symbolName + "()"
	if _, err := db.Exec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES (?, ?, 'hello.go', ?, ?, 'function', 'go', 'go_ast', 1, 0, 2, 2, ?, '', '.', ?)`,
		wtID, uid, symbolName, symbolName, sig, hashHex); err != nil {
		t.Fatalf("insert node: %v", err)
	}
}

func TestSurfaceAndPathHelpers(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		raw      string
		want     Surface
		internal localstdio.Surface
	}{
		{"", SurfaceCoreRouter, localstdio.SurfaceCoreRouter},
		{"core_router", SurfaceCoreRouter, localstdio.SurfaceCoreRouter},
		{"router", SurfaceRouter, localstdio.SurfaceRouter},
		{"full", SurfaceFull, localstdio.SurfaceFull},
	} {
		got, err := ParseSurface(tc.raw)
		if err != nil || got != tc.want || string(got) != string(tc.internal) {
			t.Fatalf("ParseSurface(%q) = (%q, %v), want (%q / %q, nil)", tc.raw, got, err, tc.want, tc.internal)
		}
	}
	if _, err := ParseSurface("bogus"); err == nil {
		t.Fatal("ParseSurface(bogus) succeeded, want error")
	}

	homeFn := func() (string, error) { return "/Users/dev", nil }
	emptyEnv := func(string) string { return "" }
	if got, err := ResolveHomeDir(emptyEnv, homeFn, "darwin"); err != nil || got != filepath.Join("/Users/dev", "Library", "Application Support", "eshu") {
		t.Fatalf("ResolveHomeDir(darwin) = (%q, %v)", got, err)
	}
	if got, err := ResolveHomeDir(func(k string) string {
		if k == "ESHU_HOME" {
			return "/custom/eshu"
		}
		return ""
	}, nil, ""); err != nil || got != "/custom/eshu" {
		t.Fatalf("ResolveHomeDir(ESHU_HOME) = (%q, %v)", got, err)
	}
	if got, err := ResolveHomeDir(nil, nil, ""); err != nil || strings.TrimSpace(got) == "" {
		t.Fatalf("ResolveHomeDir(defaults) = (%q, %v)", got, err)
	}

	base := t.TempDir()
	nested := filepath.Join(base, "sub", "dir")
	if err := os.MkdirAll(nested, 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(base, ".eshu.yaml"), []byte("version: 1\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	gotRoot, err := ResolveWorkspaceRoot(nested, "")
	if err != nil || gotRoot != resolvedBase {
		t.Fatalf("ResolveWorkspaceRoot = (%q, %v), want %q", gotRoot, err, resolvedBase)
	}

	id, err := ResolveWorktreeIdentity(base)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}
	if id.WorktreeRoot != resolvedBase || id.WorktreeID == "" || id.DBPath == "" {
		t.Fatalf("unexpected WorktreeIdentity: %+v", id)
	}
	if _, err := ResolveWorktreeIdentity(filepath.Join(base, "missing")); err == nil {
		t.Fatal("ResolveWorktreeIdentity(missing) succeeded, want error")
	}
}

func TestServeStdioValidation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	var nilCtx context.Context
	var out bytes.Buffer
	if err := ServeStdio(nilCtx, Config{}, strings.NewReader(""), &out); err == nil || !strings.Contains(err.Error(), "context is required") {
		t.Fatalf("ServeStdio(nil ctx) = %v, want context is required error", err)
	}
	if err := ServeStdio(ctx, Config{}, nil, &out); err == nil {
		t.Fatal("ServeStdio(nil in) succeeded, want error")
	}
	if err := ServeStdio(ctx, Config{}, strings.NewReader(""), nil); err == nil {
		t.Fatal("ServeStdio(nil out) succeeded, want error")
	}
	if err := ServeStdio(ctx, Config{Surface: "bogus"}, strings.NewReader(""), &out); err == nil || !strings.Contains(err.Error(), "surface") {
		t.Fatalf("ServeStdio(bogus surface) = %v, want surface error", err)
	}
	if err := ServeStdio(ctx, Config{Shape: "bogus"}, strings.NewReader(""), &out); err == nil || !strings.Contains(err.Error(), "shape") {
		t.Fatalf("ServeStdio(bogus shape) = %v, want shape error", err)
	}
	if err := ServeStdio(ctx, Config{WorktreeRoot: filepath.Join(t.TempDir(), "does-not-exist")}, strings.NewReader(""), &out); err == nil {
		t.Fatal("ServeStdio(missing worktree) succeeded, want error")
	}
	// Empty WorktreeRoot resolves from cwd and exits cleanly on immediate EOF.
	if err := ServeStdio(ctx, Config{Logger: quietLogger()}, strings.NewReader(""), &out); err != nil {
		t.Fatalf("ServeStdio(default cwd, EOF) = %v, want nil", err)
	}
}

func TestServeStdioPipesAndInProcessRefreshIndex(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	src := []byte("package main\nfunc Hello() {}\n")
	if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	id, err := ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}

	var refreshCalls atomic.Int32
	var refreshedRoot string
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	serveDone := make(chan error, 1)
	go func() {
		serveErr := ServeStdio(context.Background(), Config{
			WorktreeRoot:  wtRoot,
			Surface:       SurfaceFull,
			Shape:         resultshape.Dual,
			Compact:       false,
			AutoIndex:     true,
			ByteBudget:    32768,
			ServerName:    "eshu-local",
			ServerVersion: "0.9.0",
			Logger:        logger,
			RefreshIndex: func(_ context.Context, root string) error {
				refreshCalls.Add(1)
				refreshedRoot = root
				seedTestSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, "Hello", src)
				return nil
			},
		}, inR, outW)
		if closeErr := outW.Close(); closeErr != nil {
			t.Errorf("outW.Close(): %v", closeErr)
		}
		serveDone <- serveErr
	}()

	reader := bufio.NewReader(outR)
	sendAndRead := func(frame string) localstdio.JSONRPCResponse {
		t.Helper()
		if _, writeErr := io.WriteString(inW, frame+"\n"); writeErr != nil {
			t.Fatalf("write frame: %v", writeErr)
		}
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatalf("read response: %v", readErr)
		}
		var resp localstdio.JSONRPCResponse
		if unmarshalErr := json.Unmarshal([]byte(line), &resp); unmarshalErr != nil {
			t.Fatalf("unmarshal response %q: %v", line, unmarshalErr)
		}
		if resp.JSONRPC != "2.0" || resp.Error != nil {
			t.Fatalf("unexpected JSON-RPC response: %+v", resp)
		}
		return resp
	}

	initResp := sendAndRead(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	initJSON, err := json.Marshal(initResp.Result)
	if err != nil {
		t.Fatalf("marshal init result: %v", err)
	}
	var initResult struct {
		ServerInfo struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(initJSON, &initResult); err != nil {
		t.Fatalf("unmarshal init result: %v", err)
	}
	if initResult.ServerInfo.Name != "eshu-local" || initResult.ServerInfo.Version != "0.9.0" {
		t.Fatalf("serverInfo = %+v, want {Name:eshu-local Version:0.9.0}", initResult.ServerInfo)
	}

	if _, err := io.WriteString(inW, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"); err != nil {
		t.Fatalf("write initialized notification: %v", err)
	}

	listResp := sendAndRead(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	listJSON, err := json.Marshal(listResp.Result)
	if err != nil {
		t.Fatalf("marshal tools/list result: %v", err)
	}
	if !strings.Contains(string(listJSON), `"get_index_status"`) {
		t.Fatalf("SurfaceFull tools/list missing get_index_status: %s", string(listJSON))
	}

	// First domain tool call triggers in-process RefreshIndex once.
	findResp := sendAndRead(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Hello"}}}`)
	findJSON, err := json.Marshal(findResp.Result)
	if err != nil {
		t.Fatalf("marshal find_symbol result: %v", err)
	}
	if !strings.Contains(string(findJSON), `"Hello"`) || !strings.Contains(string(findJSON), `"eshu://local/find_symbol"`) {
		t.Fatalf("find_symbol dual response unexpected: %s", string(findJSON))
	}
	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("refreshCalls after cold start = %d, want 1", got)
	}
	if refreshedRoot != id.WorktreeRoot {
		t.Fatalf("refreshedRoot = %q, want %q", refreshedRoot, id.WorktreeRoot)
	}

	// Second domain tool call sees a fresh index and must NOT call RefreshIndex again.
	statusResp := sendAndRead(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_index_status","arguments":{}}}`)
	statusJSON, err := json.Marshal(statusResp.Result)
	if err != nil {
		t.Fatalf("marshal get_index_status result: %v", err)
	}
	if !strings.Contains(string(statusJSON), `"sqlite"`) {
		t.Fatalf("get_index_status response unexpected: %s", string(statusJSON))
	}
	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("refreshCalls after fresh second call = %d, want 1", got)
	}

	if err := inW.Close(); err != nil {
		t.Fatalf("close pipe writer: %v", err)
	}
	if err := <-serveDone; err != nil {
		t.Fatalf("ServeStdio returned error: %v", err)
	}
	if !strings.Contains(logBuf.String(), "localmcp stdio stopped") {
		t.Fatalf("expected structured stop log, got: %s", logBuf.String())
	}
}

func TestServeStdioAutoIndexErrorsAndDisabled(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	frame := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Hello"}}}` + "\n"

	// AutoIndex=true with nil RefreshIndex returns structured backend_unavailable.
	var nilCbOut bytes.Buffer
	if err := ServeStdio(context.Background(), Config{
		WorktreeRoot: wtRoot,
		AutoIndex:    true,
		Logger:       quietLogger(),
	}, strings.NewReader(frame), &nilCbOut); err != nil {
		t.Fatalf("ServeStdio(nil callback) = %v", err)
	}
	if !strings.Contains(nilCbOut.String(), `"backend_unavailable"`) || !strings.Contains(nilCbOut.String(), "callback") {
		t.Fatalf("expected backend_unavailable for nil RefreshIndex, got %s", nilCbOut.String())
	}

	// AutoIndex=true with failing RefreshIndex returns structured backend_unavailable.
	var failCbOut bytes.Buffer
	if err := ServeStdio(context.Background(), Config{
		WorktreeRoot: wtRoot,
		AutoIndex:    true,
		Logger:       quietLogger(),
		RefreshIndex: func(context.Context, string) error {
			return errors.New("boom-in-process")
		},
	}, strings.NewReader(frame), &failCbOut); err != nil {
		t.Fatalf("ServeStdio(failing callback) = %v", err)
	}
	if !strings.Contains(failCbOut.String(), `"backend_unavailable"`) || !strings.Contains(failCbOut.String(), "boom-in-process") {
		t.Fatalf("expected backend_unavailable with callback error, got %s", failCbOut.String())
	}

	// AutoIndex=true where RefreshIndex succeeds without creating the DB fails reopen cleanly.
	var noDBOut bytes.Buffer
	if err := ServeStdio(context.Background(), Config{
		WorktreeRoot: wtRoot,
		AutoIndex:    true,
		Logger:       quietLogger(),
		RefreshIndex: func(context.Context, string) error { return nil },
	}, strings.NewReader(frame), &noDBOut); err != nil {
		t.Fatalf("ServeStdio(no-op callback) = %v", err)
	}
	if !strings.Contains(noDBOut.String(), `"backend_unavailable"`) || !strings.Contains(noDBOut.String(), "reopen") {
		t.Fatalf("expected backend_unavailable on reopen failure, got %s", noDBOut.String())
	}

	// AutoIndex=false must not invoke RefreshIndex.
	var called bool
	var disabledOut bytes.Buffer
	if err := ServeStdio(context.Background(), Config{
		WorktreeRoot: wtRoot,
		AutoIndex:    false,
		Logger:       quietLogger(),
		RefreshIndex: func(context.Context, string) error {
			called = true
			return nil
		},
	}, strings.NewReader(frame), &disabledOut); err != nil {
		t.Fatalf("ServeStdio(AutoIndex=false) = %v", err)
	}
	if called {
		t.Fatal("RefreshIndex must not be called when AutoIndex=false")
	}
	if !strings.Contains(disabledOut.String(), `"backend_unavailable"`) ||
		!strings.Contains(disabledOut.String(), "eshu-local index --worktree") ||
		!strings.Contains(disabledOut.String(), "eshu local index --worktree") {
		t.Fatalf("expected backend_unavailable with default remediation when DB missing and AutoIndex=false, got %s", disabledOut.String())
	}

	// Custom RemediationHint overrides the default SQLite open error guidance.
	const wantCustomHint = "run custom-indexer --worktree here"
	var customHintOut bytes.Buffer
	if err := ServeStdio(context.Background(), Config{
		WorktreeRoot:    wtRoot,
		AutoIndex:       false,
		Logger:          quietLogger(),
		RemediationHint: wantCustomHint,
	}, strings.NewReader(frame), &customHintOut); err != nil {
		t.Fatalf("ServeStdio(custom RemediationHint) = %v", err)
	}
	var customResp struct {
		Result struct {
			StructuredContent struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(customHintOut.Bytes()), &customResp); err != nil {
		t.Fatalf("unmarshal custom hint response: %v (%s)", err, customHintOut.String())
	}
	if customResp.Result.StructuredContent.Error.Code != "backend_unavailable" {
		t.Fatalf("error code = %q, want backend_unavailable", customResp.Result.StructuredContent.Error.Code)
	}
	if !strings.HasSuffix(customResp.Result.StructuredContent.Error.Message, " ("+wantCustomHint+")") {
		t.Fatalf("error message = %q, want exact suffix %q", customResp.Result.StructuredContent.Error.Message, " ("+wantCustomHint+")")
	}
}
