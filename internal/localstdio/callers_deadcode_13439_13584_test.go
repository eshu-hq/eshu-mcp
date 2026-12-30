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
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	_ "github.com/ncruces/go-sqlite3/driver"
)

func createV2StdioFixtureDB(t *testing.T, ctx context.Context, dbPath string) *sql.DB {
	t.Helper()
	rawDB, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := rawDB.Close(); closeErr != nil {
			t.Errorf("close rawDB: %v", closeErr)
		}
	})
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
		`CREATE INDEX idx_nodes_path_lines ON nodes(worktree_id, path, start_line, end_line)`,
		`CREATE INDEX idx_edges_target ON edges(worktree_id, edge_kind, target_uid, source_uid)`,
		`CREATE INDEX idx_edges_source ON edges(worktree_id, edge_kind, source_uid, target_uid)`,
		`PRAGMA user_version = 2`,
	} {
		if _, execErr := rawDB.ExecContext(ctx, stmt); execErr != nil {
			t.Fatalf("exec %q: %v", stmt, execErr)
		}
	}
	return rawDB
}

func writeWorktreeFile(t *testing.T, wt, rel, content string) (hash string, size int64, mtimeNS int64) {
	t.Helper()
	abs := filepath.Join(wt, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	raw := []byte(content)
	if err := os.WriteFile(abs, raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		t.Fatalf("stat %s: %v", rel, err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), info.Size(), info.ModTime().UnixNano()
}

func callStdioTool(t *testing.T, srv *Server, toolName string, args map[string]any) (dataMap map[string]any, truthMap map[string]any) {
	t.Helper()
	reqPayload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	}
	line := string(mustMarshalJSON(t, reqPayload)) + "\n"
	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(line), &out); err != nil {
		t.Fatalf("ServeStdio(%s) error = %v", toolName, err)
	}
	var resp JSONRPCResponse
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
		t.Fatalf("unmarshal response (%s): %v\nraw=%s", toolName, err, out.String())
	}
	if resp.Error != nil {
		t.Fatalf("JSON-RPC error (%s): %+v", toolName, resp.Error)
	}
	resMap, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result not map: %T", resp.Result)
	}
	if isErr, ok := resMap["isError"].(bool); ok && isErr {
		t.Fatalf("tool %s returned isError=true: %s", toolName, out.String())
	}
	sc, ok := resMap["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("structuredContent not map: %T", resMap["structuredContent"])
	}
	dataMap, ok = sc["data"].(map[string]any)
	if !ok {
		t.Fatalf("data not map: %T", sc["data"])
	}
	truthMap, ok = sc["truth"].(map[string]any)
	if !ok {
		t.Fatalf("truth not map: %T", sc["truth"])
	}
	return dataMap, truthMap
}

func mustMapVal(t *testing.T, v any, label string) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s not map[string]any: %T", label, v)
	}
	return m
}

func mustSliceVal(t *testing.T, v any, label string) []any {
	t.Helper()
	s, ok := v.([]any)
	if !ok {
		t.Fatalf("%s not []any: %T", label, v)
	}
	return s
}

func mustBoolVal(t *testing.T, v any, label string) bool {
	t.Helper()
	b, ok := v.(bool)
	if !ok {
		t.Fatalf("%s not bool: %T", label, v)
	}
	return b
}

func mustStringVal(t *testing.T, v any, label string) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("%s not string: %T", label, v)
	}
	return s
}

func TestStdioGetCallersFileScopeAndReferences13439(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	wt := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "callers.sqlite")

	demoHash, demoSize, demoMtime := writeWorktreeFile(t, wt, "demo.ts", "function refresh() {\n  target()\n}\ntarget()\ntarget()\ntarget()\nfunction target() {}\n")
	viewHash, viewSize, viewMtime := writeWorktreeFile(t, wt, "src/view.tsx", "export function onClick() {}\nconst items = [1];\nitems.map(onClick);\n")

	db := createV2StdioFixtureDB(t, ctx, dbPath)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}

	const wtID = "wt-13439-stdio"
	const now = "2026-12-28T16:30:00Z"
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, '', ?)`, wtID, wt, wt, now)
	mustExec(`INSERT INTO meta(key, value) VALUES (?, ?), (?, ?), (?, ?)`,
		"unsupported_files:"+wtID, `{"total":0,"by_extension":{}}`,
		"skipped_files:"+wtID, `[]`,
		"skipped_file_blockers:"+wtID, `[]`,
	)
	mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
		(?, 'demo.ts', ?, 'typescript', 'tree_sitter', 7, ?, ?, ?),
		(?, 'src/view.tsx', ?, 'tsx', 'tree_sitter', 3, ?, ?, ?)`,
		wtID, demoHash, demoSize, demoMtime, now,
		wtID, viewHash, viewSize, viewMtime, now,
	)
	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		(?, 'demo.ts:function:refresh', 'demo.ts', 'refresh', 'demo.refresh', 'function', 'typescript', 'tree_sitter', 0, 0, 1, 3, 'function refresh()', '', '.', ?),
		(?, 'demo.ts:function:target', 'demo.ts', 'target', 'demo.target', 'function', 'typescript', 'tree_sitter', 0, 0, 7, 7, 'function target()', '', '.', ?),
		(?, 'src/view.tsx:function:onClick', 'src/view.tsx', 'onClick', 'view.onClick', 'function', 'tsx', 'tree_sitter', 1, 0, 1, 1, 'export function onClick()', '', 'src', ?)`,
		wtID, demoHash, wtID, demoHash, wtID, viewHash,
	)
	mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		(?, 'demo.ts:function:refresh', 'demo.ts:function:target', 'CALLS', 'demo.ts', 2, 'same_file'),
		(?, 'file:demo.ts', 'demo.ts:function:target', 'CALLS', 'demo.ts', 3, 'same_file'),
		(?, 'file:demo.ts', 'demo.ts:function:target', 'CALLS', 'demo.ts', 4, 'same_file'),
		(?, 'file:demo.ts', 'demo.ts:function:target', 'CALLS', 'demo.ts', 5, 'same_file'),
		(?, 'file:src/view.tsx', 'src/view.tsx:function:onClick', 'REFERENCES', 'src/view.tsx', 3, 'same_file')`,
		wtID, wtID, wtID, wtID, wtID,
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

	svc := localquery.NewService(store, localquery.WithWorktreeRoot(wt))
	srv := NewServer(svc, WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))

	data, truth := callStdioTool(t, srv, ToolGetCallers, map[string]any{"symbol": "target", "max_depth": 1})
	if truth["level"] != string(wirecontract.TruthLevelDerived) {
		t.Fatalf("get_callers(target) truth.level = %v, want derived (truth=%+v)", truth["level"], truth)
	}
	if total, _ := intFromAny(data["total"]); total != 4 {
		t.Fatalf("get_callers(target) total = %v, want 4", data["total"])
	}
	items, ok := data["items"].([]any)
	if !ok || len(items) != 4 {
		t.Fatalf("get_callers(target) items len = %d, want 4", len(items))
	}
	gotLines := make([]int, 0, 4)
	for _, raw := range items {
		hit, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("hit not map: %T", raw)
		}
		line, _ := intFromAny(hit["call_line"])
		gotLines = append(gotLines, line)
	}
	if !slices.Equal(gotLines, []int{2, 3, 4, 5}) {
		t.Fatalf("get_callers(target) call_lines = %v, want [2 3 4 5]", gotLines)
	}

	cbData, cbTruth := callStdioTool(t, srv, ToolGetCallers, map[string]any{"symbol": "onClick", "max_depth": 1})
	if cbTruth["level"] != string(wirecontract.TruthLevelDerived) {
		t.Fatalf("get_callers(onClick) truth.level = %v, want derived", cbTruth["level"])
	}
	cbItems, ok := cbData["items"].([]any)
	if !ok || len(cbItems) != 1 {
		t.Fatalf("get_callers(onClick) items = %+v, want 1", cbData["items"])
	}
	cbHit := mustMapVal(t, cbItems[0], "cbItems[0]")
	cbSym := mustMapVal(t, cbHit["symbol"], "cbHit.symbol")
	if cbSym["uid"] != "file:src/view.tsx" || cbSym["kind"] != "file" || cbSym["name"] != "view.tsx" {
		t.Fatalf("get_callers(onClick) synthetic file symbol = %+v", cbSym)
	}
}

func TestStdioFindDeadCode410RustPaginationAndBudget13584(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	wt := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "deadcode_410.sqlite")

	const totalDead = 410
	rsHash, rsSize, rsMtime := writeWorktreeFile(t, wt, "src/engine/worker.rs", "pub fn entry() {}\n")

	db := createV2StdioFixtureDB(t, ctx, dbPath)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}

	const wtID = "wt-13584-rust"
	const now = "2026-12-28T16:30:00Z"
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES (?, ?, ?, '', ?)`, wtID, wt, wt, now)
	mustExec(`INSERT INTO meta(key, value) VALUES (?, ?), (?, ?), (?, ?)`,
		"unsupported_files:"+wtID, `{"total":0,"by_extension":{}}`,
		"skipped_files:"+wtID, `[]`,
		"skipped_file_blockers:"+wtID, `[]`,
	)
	mustExec(
		`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at)
		 VALUES (?, 'src/engine/worker.rs', ?, 'rust', 'tree_sitter', 1000, ?, ?, ?)`,
		wtID, rsHash, rsSize, rsMtime, now,
	)
	for i := range totalDead {
		uid := fmt.Sprintf("src/engine/worker.rs:function:unused_pipeline_handler_%03d", i)
		name := fmt.Sprintf("unused_pipeline_handler_%03d", i)
		sig := fmt.Sprintf("pub async fn %s(ctx: &ExecutionContext, payload: Vec<u8>, options: &DispatchOptions) -> Result<DispatchOutcome, EngineError>", name)
		mustExec(
			`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash)
			 VALUES (?, ?, 'src/engine/worker.rs', ?, ?, 'function', 'rust', 'tree_sitter', 1, 0, ?, ?, ?, '', 'src/engine', ?)`,
			wtID, uid, name, "crate::engine::worker::"+name, i+1, i+2, sig, rsHash,
		)
	}

	store, err := localsqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("localsqlite.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("close store: %v", closeErr)
		}
	})

	svc := localquery.NewService(store, localquery.WithWorktreeRoot(wt))
	srv := NewServer(svc, WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))

	t.Run("compact_fields_exact_pagination", func(t *testing.T) {
		seen := make(map[string]struct{}, totalDead)
		for _, tc := range []struct {
			offset    int
			wantCount int
			wantTrunc bool
			wantNext  int
		}{
			{0, 200, true, 200},
			{200, 200, true, 400},
			{400, 10, false, 0},
		} {
			data, truth := callStdioTool(t, srv, ToolFindDeadCode, map[string]any{
				"limit":  200,
				"offset": tc.offset,
				"fields": []string{"uid", "path", "name", "start_line"},
			})
			if truth["level"] != string(wirecontract.TruthLevelDerived) {
				t.Fatalf("compact offset=%d truth.level = %v, want derived", tc.offset, truth["level"])
			}
			gotTotal, _ := intFromAny(data["total"])
			gotCount, _ := intFromAny(data["count"])
			items := mustSliceVal(t, data["items"], "compact data.items")
			if gotTotal != totalDead || gotCount != tc.wantCount || len(items) != tc.wantCount {
				t.Fatalf("compact offset=%d: count=%d len=%d total=%d; want count=%d total=%d",
					tc.offset, gotCount, len(items), gotTotal, tc.wantCount, totalDead)
			}
			if trunc := mustBoolVal(t, data["truncated"], "compact data.truncated"); trunc != tc.wantTrunc {
				t.Fatalf("compact offset=%d truncated=%v, want %v", tc.offset, trunc, tc.wantTrunc)
			}
			if tc.wantTrunc {
				nextOff, ok := intFromAny(data["next_offset"])
				if !ok || nextOff != tc.wantNext {
					t.Fatalf("compact offset=%d next_offset=%v (ok=%v), want %d", tc.offset, data["next_offset"], ok, tc.wantNext)
				}
			} else if _, hasNext := data["next_offset"]; hasNext {
				t.Fatalf("compact offset=%d unexpectedly included next_offset=%v", tc.offset, data["next_offset"])
			}
			for _, raw := range items {
				itemMap := mustMapVal(t, raw, "compact item")
				uid := mustStringVal(t, itemMap["uid"], "compact item.uid")
				if _, dup := seen[uid]; dup {
					t.Fatalf("duplicate uid %q in compact pagination", uid)
				}
				seen[uid] = struct{}{}
			}
		}
		if len(seen) != totalDead {
			t.Fatalf("compact pagination visited %d unique items, want %d", len(seen), totalDead)
		}
	})

	t.Run("full_fields_budget_cut_clarity_and_next_offset_walk", func(t *testing.T) {
		seen := make(map[string]struct{}, totalDead)
		offset := 0
		for page := 0; page < 15; page++ {
			data, truth := callStdioTool(t, srv, ToolFindDeadCode, map[string]any{
				"limit":  200,
				"offset": offset,
			})
			gotTotal, _ := intFromAny(data["total"])
			gotCount, _ := intFromAny(data["count"])
			items := mustSliceVal(t, data["items"], "full data.items")
			if gotTotal != totalDead || gotCount != len(items) || gotCount == 0 {
				t.Fatalf("page %d (offset=%d): count=%d len=%d total=%d", page, offset, gotCount, len(items), gotTotal)
			}
			for _, raw := range items {
				itemMap := mustMapVal(t, raw, "full item")
				uid := mustStringVal(t, itemMap["uid"], "full item.uid")
				if _, dup := seen[uid]; dup {
					t.Fatalf("page %d duplicate uid %q", page, uid)
				}
				seen[uid] = struct{}{}
			}

			if page == 0 {
				if gotCount >= 200 {
					t.Fatalf("expected page 0 full-field 200-item payload to trigger 64 KiB budget cut, got count=%d", gotCount)
				}
				nextOff, ok := intFromAny(data["next_offset"])
				if !ok || nextOff != gotCount {
					t.Fatalf("page 0 next_offset = %v (ok=%v), want %d", data["next_offset"], ok, gotCount)
				}
				if truth["level"] != string(wirecontract.TruthLevelPartial) {
					t.Fatalf("page 0 truth.level = %v, want partial", truth["level"])
				}
				if !mustBoolVal(t, truth["truncated"], "page 0 truth.truncated") {
					t.Fatalf("page 0 truth.truncated = %v, want true", truth["truncated"])
				}
				reason := mustStringVal(t, truth["reason"], "page 0 truth.reason")
				wantNextToken := fmt.Sprintf("next_offset=%d", gotCount)
				if !strings.Contains(reason, "MCP byte budget") || !strings.Contains(reason, wantNextToken) {
					t.Fatalf("page 0 truth.reason = %q, want MCP byte budget and %q", reason, wantNextToken)
				}
				omissions := mustSliceVal(t, truth["omissions"], "page 0 truth.omissions")
				if len(omissions) == 0 {
					t.Fatalf("page 0 missing truth.omissions: %+v", truth)
				}
				foundBudgetOmission := false
				for _, rawOm := range omissions {
					om := mustMapVal(t, rawOm, "page 0 omission")
					if om["section"] == "items" && om["detail"] == "response_byte_budget" {
						foundBudgetOmission = true
						omTotal, _ := intFromAny(om["total"])
						if omTotal != totalDead {
							t.Fatalf("budget omission total = %d, want full result set total %d", omTotal, totalDead)
						}
					}
				}
				if !foundBudgetOmission {
					t.Fatalf("page 0 missing items/response_byte_budget omission: %+v", omissions)
				}
			}

			if !mustBoolVal(t, data["truncated"], "full data.truncated") {
				if _, hasNext := data["next_offset"]; hasNext {
					t.Fatalf("final page %d unexpectedly had next_offset=%v", page, data["next_offset"])
				}
				break
			}
			nextOff, ok := intFromAny(data["next_offset"])
			if !ok || nextOff <= offset {
				t.Fatalf("page %d invalid next_offset=%v for offset=%d", page, data["next_offset"], offset)
			}
			offset = nextOff
		}
		if len(seen) != totalDead {
			t.Fatalf("next_offset walk visited %d unique items, want %d", len(seen), totalDead)
		}
	})
}
