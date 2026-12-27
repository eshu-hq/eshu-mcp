// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// TestHostedCodeGraphToolsOverHTTP exercises detect_changes and get_repo_map
// end-to-end over the hosted HTTP MCP server: core_router advertisement,
// direct tools/call and call_tool dispatch to POST /api/v0/code/detect-changes
// and POST /api/v0/code/repo-map with shape=structured, and closed-world edge
// argument rejection.
func TestHostedCodeGraphToolsOverHTTP(t *testing.T) {
	t.Parallel()

	t.Run("core_router_advertises_codegraph_tools", func(t *testing.T) {
		t.Parallel()
		core := &stubCore{t: t, status: 200, body: `{}`}
		srv, cleanup := testServer(core, registry.Definitions(), WithToolSurface(router.SurfaceCoreRouter))
		defer cleanup()

		_, decoded := postMessage(t, srv.Handler(nil), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "Bearer k")
		tools := mustSlice(t, mustMap(t, decoded["result"])["tools"])
		seen := map[string]bool{}
		for _, item := range tools {
			if name, ok := mustMap(t, item)["name"].(string); ok {
				seen[name] = true
			}
		}
		for _, want := range []string{"detect_changes", "get_repo_map"} {
			if !seen[want] {
				t.Errorf("core_router tools/list missing %q", want)
			}
		}
	})

	t.Run("direct_tools_call_and_call_tool_route_with_structured_shape", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name     string
			viaCall  bool
			tool     string
			args     map[string]any
			wantPath string
			body     string
		}{
			{
				name:     "direct_detect_changes",
				tool:     "detect_changes",
				args:     map[string]any{"repo_id": "eshu-hq/eshu", "max_depth": 4},
				wantPath: "/api/v0/code/detect-changes",
				body:     `{"data":{"store":"neo4j","file_list_truth":"exact","staged":false,"risk":"low","risk_reasons":[],"summary":{"changed_files_count":1,"changed_symbols_count":1,"direct_callers_count":0,"total_callers_count":0,"affected_tests_count":0,"exported_touched":0,"cross_module_callers":0},"changed_files":[],"changed_symbols":[],"affected_tests":[],"count":0,"total":0,"limit":50,"offset":0,"truncated":false},"truth":{"level":"exact","capability":"codegraph.detect_changes","profile":"production","basis":"authoritative_graph","backend":"neo4j","freshness":{"state":"fresh"}},"error":null}`,
			},
			{
				name:     "call_tool_get_repo_map",
				viaCall:  true,
				tool:     "get_repo_map",
				args:     map[string]any{"repo_id": "eshu-hq/eshu", "max_hubs": 10, "max_bytes": 4096},
				wantPath: "/api/v0/code/repo-map",
				body:     `{"data":{"store":"neo4j","file_count":10,"node_count":50,"edge_count":80,"hubs":[],"clusters":[],"byte_size":320,"estimated_tokens":80,"token_estimate_method":"bytes_div_4"},"truth":{"level":"exact","capability":"codegraph.get_repo_map","profile":"production","basis":"authoritative_graph","backend":"neo4j","freshness":{"state":"fresh"}},"error":null}`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				core := &stubCore{t: t, status: 200, body: tc.body}
				srv, cleanup := testServer(core, registry.Definitions(),
					WithToolSurface(router.SurfaceCoreRouter),
					WithResultShape(resultshape.Structured),
				)
				defer cleanup()

				params := map[string]any{"name": tc.tool, "arguments": tc.args}
				if tc.viaCall {
					params = map[string]any{
						"name":      "call_tool",
						"arguments": map[string]any{"name": tc.tool, "arguments": tc.args},
					}
				}
				payload, err := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"method":  "tools/call",
					"params":  params,
				})
				if err != nil {
					t.Fatalf("marshal request: %v", err)
				}
				req := httptest.NewRequest(http.MethodPost, "/mcp/message?shape=structured", strings.NewReader(string(payload)))
				req.Header.Set("Authorization", "Bearer k")
				rec := httptest.NewRecorder()
				srv.Handler(nil).ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200", rec.Code)
				}
				var decoded map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				result := mustMap(t, decoded["result"])
				if result["isError"] == true {
					t.Fatalf("isError = true, want false: %v", result)
				}
				if core.calls != 1 || core.seenMethod != http.MethodPost || core.seenPath != tc.wantPath {
					t.Fatalf("core saw calls=%d %s %s, want 1 POST %s", core.calls, core.seenMethod, core.seenPath, tc.wantPath)
				}
				content := mustSlice(t, result["content"])
				if len(content) != 1 || mustMap(t, content[0])["type"] != "text" {
					t.Errorf("structured shape content = %v, want single compact text block", content)
				}
				sc := mustMap(t, result["structuredContent"])
				if sc["data"] == nil || sc["truth"] == nil {
					t.Errorf("structuredContent = %v, want canonical {data, truth, error}", sc)
				}
			})
		}
	})

	t.Run("invalid_and_unknown_args_rejected_at_edge", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			tool      string
			args      map[string]any
			wantField string
		}{
			{"detect_changes", map[string]any{"max_depth": 3}, "repo_id"},
			{"detect_changes", map[string]any{"repo_id": "r1", "unknown_flag": true}, "unknown_flag"},
			{"get_repo_map", map[string]any{"repo_id": "r1", "max_bytes": 9999}, "max_bytes"},
			{"get_repo_map", map[string]any{"repo_id": "r1", "bogus": 1}, "bogus"},
		} {
			core := &stubCore{t: t, status: 200, body: `{"data":{},"truth":null,"error":null}`}
			srv, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/call",
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			_, decoded := postMessage(t, srv.Handler(nil), string(payload), "Bearer k")
			result := mustMap(t, decoded["result"])
			if result["isError"] != true {
				t.Fatalf("%s(%v): isError = %v, want true", tc.tool, tc.args, result["isError"])
			}
			if core.calls != 0 {
				t.Fatalf("%s(%v): core called %d times, want 0", tc.tool, tc.args, core.calls)
			}
			raw, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			if !strings.Contains(string(raw), "mcp_router_invalid_arguments") || !strings.Contains(string(raw), tc.wantField) {
				t.Errorf("%s(%v): error = %s, want mcp_router_invalid_arguments naming %q", tc.tool, tc.args, raw, tc.wantField)
			}
		}
	})
}
