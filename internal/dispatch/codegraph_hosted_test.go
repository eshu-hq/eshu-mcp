// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func dispatchCodeGraphWithContext(ctx context.Context, t *testing.T, stub *stubCore, tool string, args map[string]any, auth string, opts Options) (*Result, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(stub.handler))
	t.Cleanup(srv.Close)
	client := testClient(t, srv.URL)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	return Dispatch(ctx, client, tool, args, auth, quiet, opts)
}

func TestHostedCodeGraphRouteResolution(t *testing.T) {
	t.Parallel()

	t.Run("detect_changes_defaults_and_full_body", func(t *testing.T) {
		t.Parallel()
		req, err := ResolveRoute("detect_changes", map[string]any{
			"repo_id": "eshu-hq/eshu",
		})
		if err != nil {
			t.Fatalf("ResolveRoute(detect_changes) error = %v", err)
		}
		if req.Method != "POST" || req.Path != "/api/v0/code/detect-changes" {
			t.Fatalf("route = %s %s, want POST /api/v0/code/detect-changes", req.Method, req.Path)
		}
		body := mustMap(t, req.Body, "body")
		if body["repo_id"] != "eshu-hq/eshu" ||
			body["max_depth"] != 3 ||
			body["max_callers_per_symbol"] != 15 ||
			body["limit"] != 50 ||
			body["offset"] != 0 ||
			body["staged"] != false ||
			body["include_untracked"] != false {
			t.Errorf("detect_changes default body = %#v", body)
		}

		fullReq, err := ResolveRoute("detect_changes", map[string]any{
			"repo_id":      "eshu-hq/eshu",
			"base_ref":     "origin/main",
			"commit_range": "HEAD~2..HEAD",
			"changed_files": []any{
				map[string]any{
					"path":   "pkg/a.go",
					"status": "modified",
					"ranges": []any{map[string]any{"start": float64(1), "end": float64(12)}},
				},
			},
			"staged":                 true,
			"include_untracked":      true,
			"max_depth":              float64(5),
			"max_callers_per_symbol": float64(25),
			"limit":                  float64(10),
			"offset":                 float64(20),
		})
		if err != nil {
			t.Fatalf("ResolveRoute(detect_changes full) error = %v", err)
		}
		fullBody := mustMap(t, fullReq.Body, "full body")
		if fullBody["base_ref"] != "origin/main" || fullBody["commit_range"] != "HEAD~2..HEAD" ||
			fullBody["max_depth"] != 5 || fullBody["max_callers_per_symbol"] != 25 ||
			fullBody["limit"] != 10 || fullBody["offset"] != 20 ||
			fullBody["staged"] != true || fullBody["include_untracked"] != true {
			t.Errorf("detect_changes full body = %#v", fullBody)
		}
		if files := mustSlice(t, fullBody["changed_files"], "changed_files"); len(files) != 1 {
			t.Errorf("changed_files = %#v, want 1 entry", files)
		}
	})

	t.Run("get_repo_map_defaults_and_overrides", func(t *testing.T) {
		t.Parallel()
		req, err := ResolveRoute("get_repo_map", map[string]any{
			"repo_id": "eshu-hq/eshu",
		})
		if err != nil {
			t.Fatalf("ResolveRoute(get_repo_map) error = %v", err)
		}
		if req.Method != "POST" || req.Path != "/api/v0/code/repo-map" {
			t.Fatalf("route = %s %s, want POST /api/v0/code/repo-map", req.Method, req.Path)
		}
		body := mustMap(t, req.Body, "body")
		if body["repo_id"] != "eshu-hq/eshu" ||
			body["max_hubs"] != 20 ||
			body["max_clusters"] != 15 ||
			body["max_bytes"] != 6000 {
			t.Errorf("get_repo_map default body = %#v", body)
		}

		customReq, err := ResolveRoute("get_repo_map", map[string]any{
			"repo_id":      "eshu-hq/eshu",
			"max_hubs":     float64(10),
			"max_clusters": float64(8),
			"max_bytes":    float64(4096),
		})
		if err != nil {
			t.Fatalf("ResolveRoute(get_repo_map custom) error = %v", err)
		}
		customBody := mustMap(t, customReq.Body, "custom body")
		if customBody["max_hubs"] != 10 || customBody["max_clusters"] != 8 || customBody["max_bytes"] != 4096 {
			t.Errorf("get_repo_map custom body = %#v", customBody)
		}
	})

	t.Run("missing_repo_id_refused_with_missing_selector_error", func(t *testing.T) {
		t.Parallel()
		for _, tool := range []string{"detect_changes", "get_repo_map"} {
			_, err := ResolveRoute(tool, map[string]any{"repo_id": "   "})
			var selErr *routecontract.MissingSelectorError
			if !errors.As(err, &selErr) {
				t.Errorf("ResolveRoute(%s, blank repo_id) err = %v, want *routecontract.MissingSelectorError", tool, err)
				continue
			}
			if len(selErr.Fields) != 1 || selErr.Fields[0] != "repo_id" {
				t.Errorf("ResolveRoute(%s) MissingSelectorError.Fields = %v, want [repo_id]", tool, selErr.Fields)
			}
		}
	})
}

func TestHostedCodeGraphDispatchFieldsBudgetAndSummaries(t *testing.T) {
	t.Parallel()

	t.Run("detect_changes_fields_projection_and_summary", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{t: t, status: 200, body: `{
			"data": {
				"store": "neo4j",
				"file_list_truth": "exact",
				"staged": false,
				"risk": "high",
				"risk_reasons": ["cross-repository callers impacted (1)"],
				"summary": {
					"changed_files_count": 2,
					"changed_symbols_count": 3,
					"direct_callers_count": 4,
					"total_callers_count": 7,
					"affected_tests_count": 2,
					"exported_touched": 1,
					"cross_module_callers": 2
				},
				"changed_files": [{"path": "a.go", "status": "modified", "ranges": [{"start": 1, "end": 5}]}],
				"changed_symbols": [{
					"symbol": {"uid": "s1", "name": "Verify", "path": "a.go", "kind": "function"},
					"callers": [{"symbol": {"uid": "c1", "name": "Handle"}, "depth": 1, "resolution_method": "scip"}],
					"affected_tests": [],
					"total_callers": 7
				}],
				"affected_tests": [],
				"affected_services": ["auth-api"],
				"cross_repo_callers": [{"symbol": {"uid": "x1", "name": "Call"}, "depth": 2, "resolution_method": "scip"}],
				"count": 1,
				"total": 3,
				"limit": 1,
				"offset": 0,
				"truncated": true,
				"next_offset": 1
			},
			"truth": {"level": "exact", "capability": "codegraph.detect_changes", "profile": "production", "basis": "authoritative_graph", "backend": "neo4j", "freshness": {"state": "fresh"}},
			"error": null
		}`}
		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := dispatchCodeGraphWithContext(ctx, t, stub, "detect_changes", map[string]any{
			"repo_id": "eshu-hq/eshu",
			"limit":   float64(1),
			"fields":  []any{"symbol.name", "total_callers"},
		}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch(detect_changes) = (%+v, %v), want success", res, err)
		}
		if stub.seenMethod != "POST" || stub.seenPath != "/api/v0/code/detect-changes" {
			t.Fatalf("core saw %s %s, want POST /api/v0/code/detect-changes", stub.seenMethod, stub.seenPath)
		}
		var sentBody map[string]any
		if err := json.Unmarshal([]byte(stub.seenBody), &sentBody); err != nil {
			t.Fatalf("unmarshal sent body: %v", err)
		}
		if _, leaked := sentBody["fields"]; leaked {
			t.Errorf("fields leaked onto POST /api/v0/code/detect-changes body: %#v", sentBody)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		syms := mustSlice(t, data["changed_symbols"], "changed_symbols")
		sym0 := mustMap(t, syms[0], "changed_symbols[0]")
		if _, leaked := sym0["callers"]; leaked {
			t.Errorf("unrequested callers leaked past fields projection: %#v", sym0)
		}
		rendered := RenderToolResult("detect_changes", res)
		if len(rendered.Content) != 1 || rendered.Content[0].Type != "text" {
			t.Fatalf("structured render content = %+v, want single text block", rendered.Content)
		}
		if !strings.Contains(rendered.Content[0].Text, "risk: high") || !strings.Contains(rendered.Content[0].Text, "next_offset=1") {
			t.Errorf("summary = %q, want risk and next_offset", rendered.Content[0].Text)
		}
	})

	t.Run("get_repo_map_summary_and_structured_shape", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{t: t, status: 200, body: `{
			"data": {
				"store": "neo4j",
				"file_count": 42,
				"node_count": 310,
				"edge_count": 512,
				"languages": ["go"],
				"hubs": [{"uid": "h1", "name": "Dispatch", "kind": "function", "path": "internal/dispatch/runner.go", "start_line": 65, "in_degree": 19, "out_degree": 4}],
				"clusters": [{"module_path": "internal/dispatch", "file_count": 12, "symbol_count": 90, "languages": ["go"], "top_symbols": ["Dispatch"], "incoming_refs": 45}],
				"byte_size": 480,
				"estimated_tokens": 120,
				"token_estimate_method": "bytes_div_4"
			},
			"truth": {"level": "exact", "capability": "codegraph.get_repo_map", "profile": "production", "basis": "authoritative_graph", "backend": "neo4j", "freshness": {"state": "fresh"}},
			"error": null
		}`}
		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := dispatchCodeGraphWithContext(ctx, t, stub, "get_repo_map", map[string]any{
			"repo_id": "eshu-hq/eshu",
			"fields":  []any{"name", "in_degree"},
		}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch(get_repo_map) = (%+v, %v), want success", res, err)
		}
		if stub.seenMethod != "POST" || stub.seenPath != "/api/v0/code/repo-map" {
			t.Fatalf("core saw %s %s, want POST /api/v0/code/repo-map", stub.seenMethod, stub.seenPath)
		}
		var sent map[string]any
		if err := json.Unmarshal([]byte(stub.seenBody), &sent); err != nil {
			t.Fatalf("unmarshal sent body: %v", err)
		}
		if _, leaked := sent["fields"]; leaked {
			t.Fatalf("fields leaked into core request body: %v", sent)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		hubs := mustSlice(t, data["hubs"], "hubs")
		hub0 := mustMap(t, hubs[0], "hubs[0]")
		if hub0["name"] != "Dispatch" || hub0["in_degree"] != float64(19) {
			t.Errorf("hubs[0] = %#v, want name=Dispatch in_degree=19", hub0)
		}
		if _, leaked := hub0["uid"]; leaked {
			t.Errorf("unrequested uid leaked past fields projection: %#v", hub0)
		}
		if _, leaked := hub0["path"]; leaked {
			t.Errorf("unrequested path leaked past fields projection: %#v", hub0)
		}
		clusters := mustSlice(t, data["clusters"], "clusters")
		cluster0 := mustMap(t, clusters[0], "clusters[0]")
		if cluster0["module_path"] != "internal/dispatch" {
			t.Errorf("clusters[0] corrupted by hubs fields projection: %#v", cluster0)
		}
		rendered := RenderToolResult("get_repo_map", res)
		if len(rendered.Content) != 1 || !strings.Contains(rendered.Content[0].Text, "42 file(s)") || !strings.Contains(rendered.Content[0].Text, "1 hub(s)") {
			t.Errorf("summary = %+v, want file and hub counts", rendered.Content)
		}
	})

	t.Run("detect_changes_auto_pages_over_64kib_budget", func(t *testing.T) {
		t.Parallel()
		pad := strings.Repeat("x", 3000)
		rows := make([]any, 0, 30)
		for i := range 30 {
			rows = append(rows, map[string]any{
				"symbol": map[string]any{
					"uid":       fmt.Sprintf("sym-%02d", i),
					"name":      fmt.Sprintf("Fn%02d", i),
					"path":      "pkg/a.go",
					"signature": pad,
				},
				"callers":        []any{},
				"affected_tests": []any{},
				"total_callers":  0,
			})
		}
		raw, err := json.Marshal(map[string]any{
			"data": map[string]any{
				"store":           "neo4j",
				"file_list_truth": "exact",
				"staged":          false,
				"risk":            "medium",
				"risk_reasons":    []string{},
				"summary": map[string]any{
					"changed_files_count":   1,
					"changed_symbols_count": 30,
				},
				"changed_files":   []any{map[string]any{"path": "pkg/a.go", "status": "modified", "ranges": []any{}}},
				"changed_symbols": rows,
				"affected_tests":  []any{},
				"count":           30,
				"total":           30,
				"limit":           50,
				"offset":          0,
				"truncated":       false,
			},
			"truth": freshTruth(),
			"error": nil,
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		stub := &stubCore{t: t, status: 200, body: string(raw)}
		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := dispatchCodeGraphWithContext(ctx, t, stub, "detect_changes", map[string]any{
			"repo_id": "eshu-hq/eshu",
		}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch(over-budget detect_changes) = (%+v, %v), want budget-paged success", res, err)
		}
		rendered := RenderToolResult("detect_changes", res)
		wire, err := json.Marshal(rendered)
		if err != nil {
			t.Fatalf("marshal rendered: %v", err)
		}
		if len(wire) > 64*1024 {
			t.Errorf("wire size = %d bytes, exceeds 64 KiB budget", len(wire))
		}
		data := mustMap(t, res.Envelope.Data, "data")
		if data["truncated"] != true {
			t.Errorf("budget-paged truncated = %v, want true", data["truncated"])
		}
		if kept := mustSlice(t, data["changed_symbols"], "changed_symbols"); len(kept) >= 30 || len(kept) == 0 {
			t.Errorf("budget-paged changed_symbols len = %d, want trimmed positive page < 30", len(kept))
		}
	})

	t.Run("summary_edge_branches", func(t *testing.T) {
		t.Parallel()
		if got := summarizeDetectChanges(nil); got != "" {
			t.Errorf("summarizeDetectChanges(nil) = %q, want empty", got)
		}
		if got := summarizeDetectChanges(map[string]any{"store": "neo4j"}); got != "" {
			t.Errorf("summarizeDetectChanges(no summary/risk) = %q, want empty", got)
		}
		if got := summarizeDetectChanges(map[string]any{
			"summary":   map[string]any{"changed_files_count": 1, "changed_symbols_count": 2},
			"truncated": true,
		}); !strings.Contains(got, "risk: unknown") || !strings.HasSuffix(got, "; truncated.") {
			t.Errorf("summarizeDetectChanges(unknown risk, truncated without next_offset) = %q", got)
		}
		if got := summarizeRepoMap(nil); got != "" {
			t.Errorf("summarizeRepoMap(nil) = %q, want empty", got)
		}
		if got := summarizeRepoMap(map[string]any{"store": "neo4j"}); got != "" {
			t.Errorf("summarizeRepoMap(no hubs/file_count) = %q, want empty", got)
		}
	})
}
