// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	_ "github.com/ncruces/go-sqlite3/driver"
)

// TestStdioSCIPTraversalAndCallChainDowngradeWithUnindexedFiles proves against
// a real SQLite store over ServeStdio that SCIP-covered hit/zero-hit
// get_callers, get_callees, and find_function_call_chain promote to exact when
// clean, and downgrade to derived with omissions when skipped_files or
// unsupported_files are recorded in SQLite meta.
func TestStdioSCIPTraversalAndCallChainDowngradeWithUnindexedFiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	runScenario := func(t *testing.T, extraMeta map[string]string, wantLevel wirecontract.TruthLevel, wantOmissionSection string) {
		t.Helper()
		wtRoot := t.TempDir()
		src := []byte("package app\nfunc A() {}\nfunc B() {}\n")
		sum := sha256.Sum256(src)
		srcHash := hex.EncodeToString(sum[:])

		for _, rel := range []string{"pkg/a.go", "pkg/b.go"} {
			abs := filepath.Join(wtRoot, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			if err := os.WriteFile(abs, src, 0o644); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
		}

		dbPath := filepath.Join(t.TempDir(), "scip-coverage.sqlite")
		db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)")
		if err != nil {
			t.Fatalf("sql.Open: %v", err)
		}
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
		mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('scip_covered_files:wt1', '["pkg/a.go","pkg/b.go"]')`)
		for k, v := range extraMeta {
			mustExec(`INSERT INTO meta(key, value) VALUES (?, ?)`, k, v)
		}
		mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)
		for _, rel := range []string{"pkg/a.go", "pkg/b.go"} {
			info, err := os.Stat(filepath.Join(wtRoot, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("Stat(%s): %v", rel, err)
			}
			mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', ?, ?, 'go', 'go_ast', 3, ?, ?, '2026-04-01T00:00:00Z')`,
				rel, srcHash, info.Size(), info.ModTime().UnixNano())
		}
		mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
			('wt1', 'uid:A', 'pkg/a.go', 'FuncA', 'pkg.FuncA', 'function', 'go', 'go_ast', 1, 0, 2, 2, 'func FuncA()', '', 'pkg', ?),
			('wt1', 'uid:B', 'pkg/b.go', 'FuncB', 'pkg.FuncB', 'function', 'go', 'go_ast', 1, 0, 3, 3, 'func FuncB()', '', 'pkg', ?)`,
			srcHash, srcHash)
		mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
			('wt1', 'uid:A', 'uid:B', 'CALLS', 'pkg/a.go', 2, 'scip')`)
		if err := db.Close(); err != nil {
			t.Fatalf("db.Close(): %v", err)
		}

		store, err := localsqlite.Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("localsqlite.Open: %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		svc := localquery.NewService(store, localquery.WithWorktreeRoot(wtRoot), localquery.WithGoASTExactProven(true))
		srv := NewServer(svc, WithSurface(SurfaceFull), WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))

		frames := []string{
			`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_callers","arguments":{"symbol":"FuncA"}}}`,
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_callers","arguments":{"symbol":"FuncB"}}}`,
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_callees","arguments":{"symbol":"FuncB"}}}`,
			`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_callees","arguments":{"symbol":"FuncA"}}}`,
			`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"find_function_call_chain","arguments":{"start":"FuncA","end":"FuncB"}}}`,
		}
		var out bytes.Buffer
		if err := srv.ServeStdio(ctx, strings.NewReader(strings.Join(frames, "\n")+"\n"), &out); err != nil {
			t.Fatalf("ServeStdio: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != len(frames) {
			t.Fatalf("got %d response lines, want %d", len(lines), len(frames))
		}
		for i, line := range lines {
			var resp struct {
				Result struct {
					IsError           bool `json:"isError"`
					StructuredContent struct {
						Truth wirecontract.TruthEnvelope `json:"truth"`
					} `json:"structuredContent"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(line), &resp); err != nil {
				t.Fatalf("unmarshal frame %d: %v", i, err)
			}
			if resp.Result.IsError {
				t.Fatalf("frame %d returned isError: %s", i, line)
			}
			if resp.Result.StructuredContent.Truth.Level != wantLevel {
				t.Errorf("frame %d truth.level = %q, want %q (%s)", i, resp.Result.StructuredContent.Truth.Level, wantLevel, line)
			}
			if wantOmissionSection != "" {
				omissions := resp.Result.StructuredContent.Truth.Omissions
				if len(omissions) == 0 || omissions[0].Section != wantOmissionSection {
					t.Errorf("frame %d omissions = %+v, want section %q", i, omissions, wantOmissionSection)
				}
			}
		}
	}

	t.Run("clean SCIP index promotes hit and zero-hit traversals and chains to exact", func(t *testing.T) {
		runScenario(t, nil, wirecontract.TruthLevelExact, "")
	})
	t.Run("skipped_files downgrades SCIP hit and zero-hit traversals and chains to derived", func(t *testing.T) {
		runScenario(t, map[string]string{"skipped_files:wt1": `["pkg/huge.go"]`}, wirecontract.TruthLevelDerived, "skipped_files")
	})
	t.Run("unsupported_files downgrades SCIP hit and zero-hit traversals and chains to derived", func(t *testing.T) {
		runScenario(t, map[string]string{"unsupported_files:wt1": `["Badge.astro"]`}, wirecontract.TruthLevelDerived, "unsupported_files")
	})
}
