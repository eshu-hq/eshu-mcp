// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

func lexicalRanker(tools []registry.ToolDefinition) router.Ranker {
	return rank.New(tools, registry.RouterCatalog())
}

// TestMCPServerRouterAndDirectFieldsAndBudget pins #12758 / #135 end-to-end
// through the MCP JSON-RPC server: fields on find_tool and call_tool, custom
// WithResponseByteBudget enforcement, and router response budgeting.
func TestMCPServerRouterAndDirectFieldsAndBudget(t *testing.T) {
	t.Parallel()

	t.Run("find_tool_projects_fields_and_respects_budget", func(t *testing.T) {
		t.Parallel()
		core := &stubCore{status: 200, body: `{"data":{},"truth":null,"error":null}`}
		srv, cleanup := testServer(core, registry.Definitions(), WithRouterRanker(lexicalRanker))
		defer cleanup()

		raw := callToolsCall(t, srv, "find_tool", map[string]any{
			"intent": "list cloud security findings",
			"fields": []any{"name"},
		})
		if raw.IsError {
			t.Fatalf("find_tool with fields returned error: %+v", raw)
		}
		sc, ok := raw.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("structuredContent = %T, want map[string]any", raw.StructuredContent)
		}
		cands, ok := sc["candidates"].([]any)
		if !ok || len(cands) == 0 {
			t.Fatalf("candidates = %#v, want non-empty", sc["candidates"])
		}
		first, ok := cands[0].(map[string]any)
		if !ok {
			t.Fatalf("candidates[0] = %T, want map[string]any", cands[0])
		}
		if _, hasName := first["name"]; !hasName {
			t.Errorf("projected candidate missing name: %#v", first)
		}
		if _, hasDesc := first["description"]; hasDesc {
			t.Errorf("projected candidate leaked unrequested description: %#v", first)
		}

		// Router results over a tiny configured budget fail closed.
		tiny, cleanupTiny := testServer(core, registry.Definitions(), WithRouterRanker(lexicalRanker), WithResponseByteBudget(64))
		defer cleanupTiny()
		over := callToolsCall(t, tiny, "find_tool", map[string]any{
			"intent": "list cloud security findings",
		})
		if !over.IsError {
			t.Fatalf("find_tool over 64-byte budget = %+v, want IsError=true", over)
		}
	})

	t.Run("call_tool_supports_top_level_fields_with_custom_budget", func(t *testing.T) {
		t.Parallel()
		var sawFields bool
		rows := make([]any, 0, 12)
		for i := range 12 {
			rows = append(rows, map[string]any{
				"finding_id":   fmt.Sprintf("f-%02d", i),
				"severity":     "HIGH",
				"finding_type": "Policy:IAMUser/RootCredentialUsage",
				"details":      strings.Repeat("x", 1500),
			})
		}
		coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := r.URL.Query()["fields"]; ok {
				sawFields = true
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"findings":  rows,
					"count":     len(rows),
					"limit":     12,
					"offset":    0,
					"truncated": false,
				},
				"truth": map[string]any{
					"level": "authoritative",
					"freshness": map[string]any{
						"state": "fresh",
					},
				},
				"error": nil,
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(coreSrv.Close)

		client, err := readcontract.NewClient(readcontract.DefaultConfig(coreSrv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}
		quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
		opts := dispatch.DefaultOptions()
		opts.ResponseByteBudget = 4096
		dispatchFunc := func(ctx context.Context, name string, args map[string]any, authHeader string) (any, error) {
			result, err := dispatch.Dispatch(ctx, client, name, args, authHeader, quiet, opts)
			if err != nil {
				return nil, err
			}
			return dispatch.RenderToolResult(name, result), nil
		}
		srv := NewServer(registry.Definitions(), dispatchFunc, quiet, "eshu-mcp-test", "test",
			WithRouterRanker(lexicalRanker), WithResponseByteBudget(4096))

		// Top-level fields on call_tool projects target rows before 4 KiB sizing so all 12 fit.
		res := callToolsCall(t, srv, "call_tool", map[string]any{
			"name":      "list_security_findings",
			"arguments": map[string]any{"limit": float64(12)},
			"fields":    []any{"finding_id", "severity"},
		})
		if res.IsError {
			t.Fatalf("call_tool with top-level fields returned error: %+v", res)
		}
		if sawFields {
			t.Errorf("fields leaked onto core HTTP query string")
		}
		sc, ok := res.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("structuredContent = %T, want map[string]any", res.StructuredContent)
		}
		data, ok := sc["data"].(map[string]any)
		if !ok {
			t.Fatalf("data = %T, want map[string]any", sc["data"])
		}
		gotRows, ok := data["findings"].([]any)
		if !ok || len(gotRows) != 12 {
			t.Fatalf("projected findings count = %d, want all 12", len(gotRows))
		}
		row0, ok := gotRows[0].(map[string]any)
		if !ok {
			t.Fatalf("findings[0] = %T, want map[string]any", gotRows[0])
		}
		if _, leaked := row0["details"]; leaked {
			t.Errorf("unrequested details field leaked through call_tool projection")
		}

		// Top-level fields on call_tool when arguments is omitted must still project target rows.
		resOmitted := callToolsCall(t, srv, "call_tool", map[string]any{
			"name":   "list_security_findings",
			"fields": []any{"finding_id", "severity"},
		})
		if resOmitted.IsError {
			t.Fatalf("call_tool with omitted arguments and top-level fields returned error: %+v", resOmitted)
		}
		scOmitted, ok := resOmitted.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("omitted structuredContent = %T, want map[string]any", resOmitted.StructuredContent)
		}
		dataOmitted, ok := scOmitted["data"].(map[string]any)
		if !ok {
			t.Fatalf("omitted data = %T, want map[string]any", scOmitted["data"])
		}
		omittedRows, ok := dataOmitted["findings"].([]any)
		if !ok || len(omittedRows) != 12 {
			t.Fatalf("omitted projected findings count = %d, want all 12", len(omittedRows))
		}
		omittedRow0, ok := omittedRows[0].(map[string]any)
		if !ok {
			t.Fatalf("omitted findings[0] = %T, want map[string]any", omittedRows[0])
		}
		if _, leaked := omittedRow0["details"]; leaked {
			t.Errorf("unrequested details field leaked when call_tool omitted arguments")
		}
	})

	t.Run("batch_call_tools_evicts_oversized_items_under_64kib_budget", func(t *testing.T) {
		t.Parallel()
		chunk := strings.Repeat("b", 26*1024)
		coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"status": "ok",
					"blob":   chunk,
				},
				"truth": map[string]any{
					"level":     "authoritative",
					"freshness": map[string]any{"state": "fresh"},
				},
				"error": nil,
			}); err != nil {
				t.Errorf("encode batch item response: %v", err)
			}
		}))
		t.Cleanup(coreSrv.Close)

		client, err := readcontract.NewClient(readcontract.DefaultConfig(coreSrv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}
		quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
		opts := dispatch.DefaultOptions()
		opts.ResponseByteBudget = 64 * 1024
		dispatchFunc := func(ctx context.Context, name string, args map[string]any, authHeader string) (any, error) {
			result, err := dispatch.Dispatch(ctx, client, name, args, authHeader, quiet, opts)
			if err != nil {
				return nil, err
			}
			return dispatch.RenderToolResult(name, result), nil
		}
		srv := NewServer(registry.Definitions(), dispatchFunc, quiet, "eshu-mcp-test", "test",
			WithRouterRanker(lexicalRanker), WithResponseByteBudget(64*1024))

		res := callToolsCall(t, srv, "batch_call_tools", map[string]any{
			"calls": []any{
				map[string]any{"name": "get_index_status"},
				map[string]any{"name": "get_hosted_readiness"},
				map[string]any{"name": "get_collector_readiness"},
			},
		})
		if res.IsError {
			t.Fatalf("batch_call_tools returned whole-batch error instead of evicting oversized items: %+v", res)
		}
		wire, err := json.Marshal(res)
		if err != nil {
			t.Fatalf("marshal batch result: %v", err)
		}
		if len(wire) > 64*1024 {
			t.Fatalf("batch wire bytes = %d, exceeds 64 KiB budget", len(wire))
		}
		sc, ok := res.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("batch structuredContent = %T, want map[string]any", res.StructuredContent)
		}
		if sc["truncated"] != true {
			t.Errorf("batch truncated = %v, want true", sc["truncated"])
		}
		results, ok := sc["results"].([]any)
		if !ok || len(results) != 3 {
			t.Fatalf("batch results = %#v, want 3 items", sc["results"])
		}
		succeeded, evicted := 0, 0
		for i, rawItem := range results {
			item, ok := rawItem.(map[string]any)
			if !ok {
				t.Fatalf("results[%d] = %T, want map[string]any", i, rawItem)
			}
			if item["isError"] == true {
				evicted++
				itemJSON, err := json.Marshal(item["result"])
				if err != nil {
					t.Fatalf("marshal evicted item %d: %v", i, err)
				}
				if !strings.Contains(string(itemJSON), "mcp_response_over_budget") {
					t.Errorf("evicted item %d = %s, want mcp_response_over_budget", i, itemJSON)
				}
			} else {
				succeeded++
			}
		}
		if succeeded < 1 || evicted < 1 {
			t.Errorf("batch outcomes succeeded=%d evicted=%d, want partial eviction with at least 1 success and 1 eviction", succeeded, evicted)
		}
	})
}

func TestNewServerWithResponseByteBudgetDoesNotReparseEnv(t *testing.T) {
	t.Setenv(dispatch.ResponseByteBudgetEnv, "not-a-number")
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	srv := NewServer(registry.Definitions(), nil, logger, "eshu-mcp-test", "test", WithResponseByteBudget(32*1024))
	if srv.byteBudget() != 32*1024 {
		t.Fatalf("byteBudget() = %d, want 32768", srv.byteBudget())
	}
	if logBuf.Len() != 0 {
		t.Errorf("NewServer with explicit WithResponseByteBudget logged env parse error: %s", logBuf.String())
	}
}

func callToolsCall(t *testing.T, srv *Server, name string, args map[string]any) dispatch.ToolResult {
	t.Helper()
	params, err := json.Marshal(map[string]any{"name": name, "arguments": args})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	resp := srv.handleMessage(context.Background(), &jsonrpcRequest{
		JSONRPC: "2.0",
		ID:      float64(1),
		Method:  "tools/call",
		Params:  params,
	}, "")
	if resp == nil || resp.Error != nil {
		t.Fatalf("handleMessage(%s) = %#v, want tool result", name, resp)
	}
	raw, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var out dispatch.ToolResult
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal ToolResult: %v", err)
	}
	return out
}
