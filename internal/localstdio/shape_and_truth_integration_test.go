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
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
	_ "github.com/ncruces/go-sqlite3/driver"
)

func TestShapeDualVsStructuredSummaryAndStdioRoundTrip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		shape     resultshape.Mode
		compact   bool
		truncated bool
		wantText  string
		wantCount int
	}{
		{
			name:      "structured compact normal",
			shape:     resultshape.Structured,
			compact:   true,
			truncated: false,
			wantText:  "find_symbol ok truth=derived",
			wantCount: 1,
		},
		{
			name:      "structured compact truncated",
			shape:     resultshape.Structured,
			compact:   true,
			truncated: true,
			wantText:  "find_symbol ok truth=derived truncated=true",
			wantCount: 1,
		},
		{
			name:      "structured verbose normal",
			shape:     resultshape.Structured,
			compact:   false,
			truncated: false,
			wantText:  "Tool find_symbol completed (truth=derived; see structuredContent).",
			wantCount: 1,
		},
		{
			name:      "structured verbose truncated",
			shape:     resultshape.Structured,
			compact:   false,
			truncated: true,
			wantText:  "Tool find_symbol completed (truth=derived, truncated=true; see structuredContent for rows and next_offset).",
			wantCount: 1,
		},
		{
			name:      "dual compact normal",
			shape:     resultshape.Dual,
			compact:   true,
			truncated: false,
			wantText:  "find_symbol ok truth=derived shape=dual",
			wantCount: 2,
		},
		{
			name:      "dual compact truncated",
			shape:     resultshape.Dual,
			compact:   true,
			truncated: true,
			wantText:  "find_symbol ok truth=derived shape=dual truncated=true",
			wantCount: 2,
		},
		{
			name:      "dual verbose normal",
			shape:     resultshape.Dual,
			compact:   false,
			truncated: false,
			wantText:  "Tool find_symbol completed (truth=derived; see embedded resource and structuredContent).",
			wantCount: 2,
		},
		{
			name:      "dual verbose truncated",
			shape:     resultshape.Dual,
			compact:   false,
			truncated: true,
			wantText:  "Tool find_symbol completed (truth=derived, truncated=true; see embedded resource and structuredContent for rows and next_offset).",
			wantCount: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := wirecontract.ResponseEnvelope{
				Data: map[string]any{
					"store": "sqlite",
					"items": []map[string]any{{"uid": "pkg/a.go:function:Foo"}},
				},
				Truth: &wirecontract.TruthEnvelope{
					Level:      wirecontract.TruthLevelDerived,
					Capability: "localgraph.find_symbol",
					Profile:    wirecontract.ProfileLocalLightweight,
					Basis:      wirecontract.TruthBasisSemanticFacts,
					Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh},
					Truncated:  tc.truncated,
				},
			}

			exec := &stubExecutor{
				fn: func(_ context.Context, _ string, _ map[string]any) (wirecontract.ResponseEnvelope, error) {
					return env, nil
				},
			}
			srv := NewServer(
				exec,
				WithShape(tc.shape),
				WithCompact(tc.compact),
				WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))),
			)

			req := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Foo"}}}` + "\n"
			var out bytes.Buffer
			if err := srv.ServeStdio(context.Background(), strings.NewReader(req), &out); err != nil {
				t.Fatalf("ServeStdio() error = %v", err)
			}

			var resp struct {
				Result ToolResult `json:"result"`
			}
			if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
				t.Fatalf("json.Unmarshal: %v (%s)", err, out.String())
			}
			if len(resp.Result.Content) != tc.wantCount {
				t.Fatalf("content block count = %d, want %d (%+v)", len(resp.Result.Content), tc.wantCount, resp.Result.Content)
			}
			if resp.Result.Content[0].Text != tc.wantText {
				t.Errorf("content[0].text = %q, want %q", resp.Result.Content[0].Text, tc.wantText)
			}
			if tc.shape == resultshape.Dual {
				resBlock := resp.Result.Content[1]
				if resBlock.Type != "resource" || resBlock.Resource == nil {
					t.Fatalf("expected embedded resource block, got %+v", resBlock)
				}
				if resBlock.Resource.URI != "eshu://local/find_symbol" || resBlock.Resource.MIMEType != EnvelopeMIMEType {
					t.Errorf("resource metadata = (%q, %q), want (eshu://local/find_symbol, %q)",
						resBlock.Resource.URI, resBlock.Resource.MIMEType, EnvelopeMIMEType)
				}
			}
		})
	}

	t.Run("get_repo_map 6000-byte cap stays scoped to structured only while dual stays under 64 KiB", func(t *testing.T) {
		hubs := make([]map[string]any, 30)
		for i := range hubs {
			hubs[i] = map[string]any{
				"uid":       "pkg/service/handler.go:function:Hub",
				"path":      strings.Repeat("nested/", 10) + "handler.go",
				"signature": strings.Repeat("a", 120),
			}
		}
		rmEnv := wirecontract.ResponseEnvelope{
			Data: map[string]any{
				"store":    "sqlite",
				"hubs":     hubs,
				"clusters": []any{},
			},
			Truth: &wirecontract.TruthEnvelope{
				Level:      wirecontract.TruthLevelDerived,
				Capability: "localgraph.get_repo_map",
				Profile:    wirecontract.ProfileLocalLightweight,
				Basis:      wirecontract.TruthBasisSemanticFacts,
				Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh},
			},
		}

		structRes, structCut, structLen, err := RenderEnvelope(ToolGetRepoMap, rmEnv, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: DefaultResponseByteBudget,
		})
		if err != nil || !structCut || structLen > RepoMapResponseByteBudget || structRes.IsError {
			t.Fatalf("structured get_repo_map = (cut=%v len=%d isErr=%v err=%v), want cut <= 6000",
				structCut, structLen, structRes.IsError, err)
		}

		dualRes, dualCut, dualLen, err := RenderEnvelope(ToolGetRepoMap, rmEnv, RenderOptions{
			Shape:      resultshape.Dual,
			Compact:    true,
			ByteBudget: DefaultResponseByteBudget,
		})
		if err != nil || dualCut || dualLen <= RepoMapResponseByteBudget || dualLen > DefaultResponseByteBudget || dualRes.IsError {
			t.Fatalf("dual get_repo_map = (cut=%v len=%d isErr=%v err=%v), want uncut between 6000 and 65536",
				dualCut, dualLen, dualRes.IsError, err)
		}
		if dualRes.Content[0].Text != "get_repo_map ok truth=derived shape=dual" {
			t.Errorf("dual get_repo_map text = %q", dualRes.Content[0].Text)
		}
	})
}

func TestStdioEndToEndCompilerGoCallChainDedupAndCoverageTruth(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	wtRoot := t.TempDir()
	srcBytes := []byte("package pkg\n")
	sum := sha256.Sum256(srcBytes)
	srcHash := hex.EncodeToString(sum[:])
	for _, rel := range []string{"pkg/a.go", "pkg/b.go"} {
		abs := filepath.Join(wtRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(abs, srcBytes, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	dbPath := filepath.Join(t.TempDir(), "e2e.sqlite")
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
	mustExec(`INSERT INTO meta(key, value) VALUES ('skipped_files:wt1', '["pkg/broken.go"]')`)
	mustExec(`INSERT INTO meta(key, value) VALUES ('unsupported_extensions:wt1', '{".proto": 2}')`)
	mustExec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot)
	for _, rel := range []string{"pkg/a.go", "pkg/b.go"} {
		info, err := os.Stat(filepath.Join(wtRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("Stat(%s): %v", rel, err)
		}
		mustExec(`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', ?, ?, 'go', 'go_ast', 1, ?, ?, '2026-04-01T00:00:00Z')`,
			rel, srcHash, info.Size(), info.ModTime().UnixNano())
	}
	mustExec(`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
		('wt1', 'uid:Entry', 'pkg/a.go', 'Entry', 'pkg.Entry', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func Entry()', '', 'pkg', ?),
		('wt1', 'uid:Mid', 'pkg/a.go', 'Mid', 'pkg.Mid', 'function', 'go', 'go_ast', 1, 0, 12, 20, 'func Mid()', '', 'pkg', ?),
		('wt1', 'uid:Target', 'pkg/b.go', 'Target', 'pkg.Target', 'function', 'go', 'go_ast', 1, 0, 1, 10, 'func Target()', '', 'pkg', ?),
		('wt1', 'uid:Leaf', 'pkg/b.go', 'Leaf', 'pkg.Leaf', 'function', 'go', 'go_ast', 1, 0, 12, 20, 'func Leaf()', '', 'pkg', ?)`,
		srcHash, srcHash, srcHash, srcHash)
	// Multi-line edges: Entry->Mid (same_file + compiler_go), Mid->Target (compiler_go + scip),
	// plus single-line Target->Leaf (compiler_go) for unambiguous traversal assertions.
	mustExec(`INSERT INTO edges(worktree_id, source_uid, target_uid, edge_kind, source_path, line, resolution_method) VALUES
		('wt1', 'uid:Entry', 'uid:Mid', 'CALLS', 'pkg/a.go', 3, 'same_file'),
		('wt1', 'uid:Entry', 'uid:Mid', 'CALLS', 'pkg/a.go', 4, 'compiler_go'),
		('wt1', 'uid:Mid', 'uid:Target', 'CALLS', 'pkg/a.go', 15, 'compiler_go'),
		('wt1', 'uid:Mid', 'uid:Target', 'CALLS', 'pkg/a.go', 16, 'scip'),
		('wt1', 'uid:Target', 'uid:Leaf', 'CALLS', 'pkg/b.go', 5, 'compiler_go')`)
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

	gitRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("diff --git a/pkg/b.go b/pkg/b.go\n--- a/pkg/b.go\n+++ b/pkg/b.go\n@@ -14,1 +14,2 @@\n"), nil
	}
	svc := localquery.NewService(
		store,
		localquery.WithWorktreeRoot(wtRoot),
		localquery.WithGoASTExactProven(true),
		localquery.WithGitRunner(gitRunner),
	)
	srv := NewServer(
		svc,
		WithShape(resultshape.Dual),
		WithCompact(true),
		WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))),
	)

	frames := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_function_call_chain","arguments":{"start":"Entry","end":"Target","max_depth":3}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Entry"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_callees","arguments":{"symbol":"Target","max_depth":1}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_callers","arguments":{"symbol":"Leaf","max_depth":1}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"detect_changes","arguments":{}}}`,
	}
	var out bytes.Buffer
	if err := srv.ServeStdio(ctx, strings.NewReader(strings.Join(frames, "\n")+"\n"), &out); err != nil {
		t.Fatalf("ServeStdio() error = %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5:\n%s", len(lines), out.String())
	}

	// Frame 1: find_function_call_chain deduplicated to 1 chain with [compiler_go, scip] and truth=derived.
	var chainResp struct {
		Result struct {
			Content           []ContentBlock `json:"content"`
			StructuredContent struct {
				Data  localquery.CallChainData   `json:"data"`
				Truth wirecontract.TruthEnvelope `json:"truth"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &chainResp); err != nil {
		t.Fatalf("unmarshal chain response: %v", err)
	}
	if chainResp.Result.Content[0].Text != "find_function_call_chain ok truth=derived shape=dual" {
		t.Errorf("chain content[0].text = %q", chainResp.Result.Content[0].Text)
	}
	if chainResp.Result.StructuredContent.Data.Total != 1 || len(chainResp.Result.StructuredContent.Data.Chains) != 1 {
		t.Fatalf("expected 1 deduplicated chain, got total=%d len=%d",
			chainResp.Result.StructuredContent.Data.Total, len(chainResp.Result.StructuredContent.Data.Chains))
	}
	gotMethods := chainResp.Result.StructuredContent.Data.Chains[0].ResolutionMethods
	if len(gotMethods) != 2 || gotMethods[0] != localsqlite.ResolutionCompilerGo || gotMethods[1] != localsqlite.ResolutionSCIP {
		t.Errorf("chain ResolutionMethods = %v, want [compiler_go scip]", gotMethods)
	}
	if chainResp.Result.StructuredContent.Truth.Level != wirecontract.TruthLevelDerived {
		t.Errorf("chain truth.level = %q, want derived", chainResp.Result.StructuredContent.Truth.Level)
	}

	// Frame 2: find_symbol downgraded to derived with skipped_files and unsupported_files omissions.
	var symResp struct {
		Result struct {
			Content           []ContentBlock `json:"content"`
			StructuredContent struct {
				Truth wirecontract.TruthEnvelope `json:"truth"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &symResp); err != nil {
		t.Fatalf("unmarshal find_symbol response: %v", err)
	}
	if symResp.Result.StructuredContent.Truth.Level != wirecontract.TruthLevelDerived {
		t.Errorf("find_symbol truth.level = %q, want derived", symResp.Result.StructuredContent.Truth.Level)
	}
	if len(symResp.Result.StructuredContent.Truth.Omissions) != 2 {
		t.Errorf("find_symbol truth.omissions = %+v, want 2 omissions", symResp.Result.StructuredContent.Truth.Omissions)
	}

	// Frames 3 & 4: get_callees and get_callers preserve compiler_go on wire and stay derived.
	for _, tc := range []struct {
		name string
		line string
	}{
		{"get_callees", lines[2]},
		{"get_callers", lines[3]},
	} {
		var travResp struct {
			Result struct {
				StructuredContent struct {
					Data  localquery.TraversalData   `json:"data"`
					Truth wirecontract.TruthEnvelope `json:"truth"`
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(tc.line), &travResp); err != nil {
			t.Fatalf("unmarshal %s: %v", tc.name, err)
		}
		if travResp.Result.StructuredContent.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("%s truth.level = %q, want derived", tc.name, travResp.Result.StructuredContent.Truth.Level)
		}
		if len(travResp.Result.StructuredContent.Data.Items) != 1 ||
			travResp.Result.StructuredContent.Data.Items[0].ResolutionMethod != localsqlite.ResolutionCompilerGo {
			t.Errorf("%s items = %+v, want single compiler_go hit", tc.name, travResp.Result.StructuredContent.Data.Items)
		}
	}

	// Frame 5: detect_changes still normalizes compiler_go/scip onto the 4-value local enum.
	var dcResp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Data  json.RawMessage            `json:"data"`
				Truth wirecontract.TruthEnvelope `json:"truth"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[4]), &dcResp); err != nil {
		t.Fatalf("unmarshal detect_changes: %v", err)
	}
	if dcResp.Result.IsError || dcResp.Result.StructuredContent.Truth.Level != wirecontract.TruthLevelDerived {
		t.Fatalf("detect_changes failed or unexpected level: %s", lines[4])
	}
	if strings.Contains(string(dcResp.Result.StructuredContent.Data), `"compiler_go"`) ||
		strings.Contains(string(dcResp.Result.StructuredContent.Data), `"scip"`) {
		t.Errorf("detect_changes leaked non-local resolution method: %s", string(dcResp.Result.StructuredContent.Data))
	}

	// Fail-closed corrupt metadata over ServeStdio.
	corruptDBPath := filepath.Join(t.TempDir(), "corrupt.sqlite")
	cdb, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(corruptDBPath)+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("sql.Open(corrupt): %v", err)
	}
	for _, stmt := range schema {
		if _, err := cdb.Exec(stmt); err != nil {
			t.Fatalf("exec corrupt schema: %v", err)
		}
	}
	if _, err := cdb.Exec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1'), ('unsupported_extensions:wt1', '{".proto": -2}')`); err != nil {
		t.Fatalf("insert corrupt meta: %v", err)
	}
	if _, err := cdb.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-04-01T00:00:00Z')`, wtRoot, wtRoot); err != nil {
		t.Fatalf("insert corrupt worktree: %v", err)
	}
	if err := cdb.Close(); err != nil {
		t.Fatalf("cdb.Close(): %v", err)
	}
	cStore, err := localsqlite.Open(ctx, corruptDBPath)
	if err != nil {
		t.Fatalf("localsqlite.Open(corrupt): %v", err)
	}
	defer func() {
		if closeErr := cStore.Close(); closeErr != nil {
			t.Errorf("cStore.Close(): %v", closeErr)
		}
	}()
	cSrv := NewServer(
		localquery.NewService(cStore, localquery.WithWorktreeRoot(wtRoot)),
		WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))),
	)
	var cOut bytes.Buffer
	if err := cSrv.ServeStdio(ctx, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"Entry"}}}`+"\n"), &cOut); err != nil {
		t.Fatalf("ServeStdio(corrupt) error = %v", err)
	}
	if !strings.Contains(cOut.String(), `"isError":true`) || !strings.Contains(cOut.String(), "unsupported_extensions:wt1") {
		t.Errorf("corrupt metadata stdio response did not fail closed with key name: %s", cOut.String())
	}
}
