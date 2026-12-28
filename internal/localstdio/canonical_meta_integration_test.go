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

func serveCanonicalMetaScenario(t *testing.T, extraMeta map[string]string) []string {
	t.Helper()
	ctx := context.Background()
	wtRoot := t.TempDir()
	src := []byte("package pkg\nfunc Entry() {}\n")
	sum := sha256.Sum256(src)
	hash := hex.EncodeToString(sum[:])
	abs := filepath.Join(wtRoot, "pkg", "a.go")
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(abs, src, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "canonical.sqlite")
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
	mustExec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1')`)
	for k, v := range extraMeta {
		mustExec(`INSERT INTO meta(key, value) VALUES (?, ?)`, k, v)
	}
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)
	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', 'pkg/a.go', ?, 'go', 'go_ast', 2, ?, ?, '2026-04-01T00:00:00Z')`, hash, info.Size(), info.ModTime().UnixNano())
	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES ('wt1', 'uid:Entry', 'pkg/a.go', 'Entry', 'pkg.Entry', 'function', 'go', 'go_ast', 1, 0, 2, 2, 'func Entry()', '', 'pkg', ?)`, hash)
	if err := db.Close(); err != nil {
		t.Fatalf("db.Close(): %v", err)
	}
	store, err := localsqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("localsqlite.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	})
	svc := localquery.NewService(store, localquery.WithWorktreeRoot(wtRoot), localquery.WithGoASTExactProven(true))
	srv := NewServer(svc, WithSurface(SurfaceFull), WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))
	frames := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_index_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Entry"}}}`,
	}
	var out bytes.Buffer
	if err := srv.ServeStdio(ctx, strings.NewReader(strings.Join(frames, "\n")+"\n"), &out); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != len(frames) {
		t.Fatalf("got %d lines, want %d: %s", len(lines), len(frames), out.String())
	}
	return lines
}

func decodeStdioTruth(t *testing.T, line string) (wirecontract.TruthEnvelope, json.RawMessage) {
	t.Helper()
	var resp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Data  json.RawMessage            `json:"data"`
				Truth wirecontract.TruthEnvelope `json:"truth"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, line)
	}
	if resp.Result.IsError {
		t.Fatalf("isError response: %s", line)
	}
	return resp.Result.StructuredContent.Truth, resp.Result.StructuredContent.Data
}

func TestStdioCanonicalUnsupportedMeta(t *testing.T) {
	t.Parallel()

	t.Run("total zero stays exact and omits empty fields", func(t *testing.T) {
		lines := serveCanonicalMetaScenario(t, map[string]string{
			"unsupported_files:wt1":     `{"total":0,"by_extension":{}}`,
			"skipped_file_blockers:wt1": `[]`,
		})
		if strings.Contains(lines[0], "unsupported_by_extension") || strings.Contains(lines[0], "skipped_file_blockers") {
			t.Errorf("empty canonical meta should omit fields: %s", lines[0])
		}
		truth, _ := decodeStdioTruth(t, lines[1])
		if truth.Level != wirecontract.TruthLevelExact || len(truth.Omissions) != 0 {
			t.Errorf("find_symbol truth = %+v, want exact no omissions", truth)
		}
	})

	t.Run("total two surfaces status fields and downgrades find_symbol", func(t *testing.T) {
		lines := serveCanonicalMetaScenario(t, map[string]string{
			"unsupported_files:wt1":     `{"total":2,"by_extension":{".astro":1,".vue":1}}`,
			"skipped_file_blockers:wt1": `[{"path":"big.go","blocker_kind":"skipped_source_file","detail":"exceeds max_file_bytes (1048576)"}]`,
		})
		_, data := decodeStdioTruth(t, lines[0])
		var decoded struct {
			Status localsqlite.IndexStatus `json:"status"`
		}
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal status data: %v (%s)", err, string(data))
		}
		st := decoded.Status
		if st.UnsupportedFileCount != 2 {
			t.Errorf("unsupported_file_count = %d, want 2", st.UnsupportedFileCount)
		}
		if len(st.UnsupportedExtensions) != 2 || st.UnsupportedExtensions[0] != ".astro" || st.UnsupportedExtensions[1] != ".vue" {
			t.Errorf("unsupported_extensions = %v, want [.astro .vue]", st.UnsupportedExtensions)
		}
		if st.UnsupportedByExtension[".astro"] != 1 || st.UnsupportedByExtension[".vue"] != 1 {
			t.Errorf("unsupported_by_extension = %v", st.UnsupportedByExtension)
		}
		if len(st.SkippedFileBlockers) != 1 || st.SkippedFileBlockers[0].Path != "big.go" || st.SkippedFileBlockers[0].BlockerKind != "skipped_source_file" {
			t.Errorf("skipped_file_blockers = %+v", st.SkippedFileBlockers)
		}
		for _, want := range []string{`"unsupported_by_extension"`, `"skipped_file_blockers"`, `"unsupported_file_count":2`} {
			if !strings.Contains(lines[0], want) {
				t.Errorf("get_index_status missing %s: %s", want, lines[0])
			}
		}
		truth, _ := decodeStdioTruth(t, lines[1])
		if truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("find_symbol level = %q, want derived", truth.Level)
		}
		found := false
		for _, o := range truth.Omissions {
			if o.Section == "unsupported_files" && o.Total == 2 {
				found = true
			}
		}
		if !found {
			t.Errorf("find_symbol omissions = %+v, want unsupported_files total=2", truth.Omissions)
		}
	})
}
