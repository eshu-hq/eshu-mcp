// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestDirectAndRoutedToxicCombinationsAndHostBlastRadius proves direct
// tools/call and routed call_tool dispatch list_toxic_exposure_combinations and
// investigate_host_blast_radius cleanly, preserve {data, truth, error}
// envelopes and < 256 KiB budget bounds, and reject schema violations before
// dispatch.
func TestDirectAndRoutedToxicCombinationsAndHostBlastRadius(t *testing.T) {
	t.Parallel()

	t.Run("direct_toxic_combinations_200_envelope", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{
			status: 200,
			body:   `{"data":{"items":[{"finding_id":"tc-1","severity":"critical"}],"count":1,"limit":25,"offset":0,"truncated":false},"truth":{"level":"derived","freshness":{"state":"fresh"},"omissions":[{"section":"collector:ssm","detail":"omitted: optional SSM host telemetry absent for host","total":1}]},"error":null}`,
		}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "list_toxic_exposure_combinations",
				"arguments": map[string]any{
					"account":     "111122223333",
					"environment": "prod",
					"min_factors": 2,
					"severity":    "critical",
					"limit":       25,
					"offset":      0,
				},
			},
		})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}

		_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
		result := mustMap(t, decoded["result"])
		if result["isError"] == true {
			t.Fatalf("isError = true, want false: %v", result)
		}
		if core.calls != 1 || core.seenMethod != http.MethodGet || core.seenPath != "/api/v0/security/toxic-combinations" {
			t.Fatalf("core got calls=%d %s %s, want 1 GET /api/v0/security/toxic-combinations", core.calls, core.seenMethod, core.seenPath)
		}
		if core.seenQuery != "account=111122223333&environment=prod&limit=25&min_factors=2&offset=0&severity=critical" {
			t.Errorf("query = %q", core.seenQuery)
		}
		structured := mustMap(t, result["structuredContent"])
		if _, ok := structured["data"]; !ok {
			t.Errorf("envelope missing data: %v", structured)
		}
		if _, ok := structured["truth"]; !ok {
			t.Errorf("envelope missing truth: %v", structured)
		}
		if _, ok := structured["error"]; !ok {
			t.Errorf("envelope missing error: %v", structured)
		}
	})

	t.Run("routed_toxic_combinations_and_nil_filters", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{
			status: 200,
			body:   `{"data":{"items":[],"count":0},"truth":null,"error":null}`,
		}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      2,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "call_tool",
				"arguments": map[string]any{
					"name": "list_toxic_exposure_combinations",
					"arguments": map[string]any{
						"account":  nil,
						"severity": "high",
						"limit":    10,
					},
				},
			},
		})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}

		_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
		result := mustMap(t, decoded["result"])
		if result["isError"] == true {
			t.Fatalf("isError = true, want false: %v", result)
		}
		if core.seenQuery != "limit=10&severity=high" {
			t.Errorf("query = %q, want limit=10&severity=high", core.seenQuery)
		}
	})

	for _, routed := range []bool{false, true} {
		mode := "direct"
		if routed {
			mode = "routed"
		}
		t.Run(mode+"_host_blast_radius_200_and_400", func(t *testing.T) {
			t.Parallel()

			core := &stubCore{
				status: 200,
				body:   `{"data":{"host":{"instance_id":"i-0123"},"forensic_log_locations":[]},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`,
			}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			args := map[string]any{"instance_id": "i-0123", "limit": 15, "uid": nil}
			params := map[string]any{"name": "investigate_host_blast_radius", "arguments": args}
			if routed {
				params = map[string]any{
					"name":      "call_tool",
					"arguments": params,
				}
			}
			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      3,
				"method":  "tools/call",
				"params":  params,
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}

			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			result := mustMap(t, decoded["result"])
			if result["isError"] == true {
				t.Fatalf("isError = true, want false: %v", result)
			}
			if core.seenMethod != http.MethodPost || core.seenPath != "/api/v0/impact/host-blast-radius" {
				t.Fatalf("core got %s %s, want POST /api/v0/impact/host-blast-radius", core.seenMethod, core.seenPath)
			}
			var sent map[string]any
			if err := json.Unmarshal(core.seenBody, &sent); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}
			wantBody := map[string]any{"instance_id": "i-0123", "limit": float64(15)}
			if !reflect.DeepEqual(sent, wantBody) {
				t.Errorf("sent body = %#v, want %#v", sent, wantBody)
			}
			structured := mustMap(t, result["structuredContent"])
			if _, ok := structured["data"]; !ok {
				t.Errorf("envelope missing data: %v", structured)
			}
			if _, ok := structured["truth"]; !ok {
				t.Errorf("envelope missing truth: %v", structured)
			}
			if _, ok := structured["error"]; !ok {
				t.Errorf("envelope missing error: %v", structured)
			}

			// Upstream 400 error envelope passes through verbatim with isError=true.
			errCore := &stubCore{
				status: 400,
				body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"provide at least one of uid, arn, instance_id, or hostname"}}`,
			}
			errMcp, errCleanup := testServer(errCore, registry.Definitions())
			defer errCleanup()

			errParams := map[string]any{"name": "investigate_host_blast_radius", "arguments": map[string]any{}}
			if routed {
				errParams = map[string]any{"name": "call_tool", "arguments": errParams}
			}
			errPayload, marshalErr := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      30,
				"method":  "tools/call",
				"params":  errParams,
			})
			if marshalErr != nil {
				t.Fatalf("marshal 400 request: %v", marshalErr)
			}
			_, errDecoded := postMessage(t, errMcp.Handler(nil), string(errPayload), "Bearer k")
			errResult := mustMap(t, errDecoded["result"])
			if errResult["isError"] != true {
				t.Fatalf("400 isError = %v, want true", errResult["isError"])
			}
			errStructured := mustMap(t, errResult["structuredContent"])
			errEnv := mustMap(t, errStructured["error"])
			if errEnv["code"] != "invalid_argument" {
				t.Errorf("400 error.code = %v, want invalid_argument", errEnv["code"])
			}
		})
	}

	t.Run("over_budget_256kib_rejected_cleanly", func(t *testing.T) {
		t.Parallel()

		oversized := `{"data":{"items":[{"payload":"` + strings.Repeat("a", dispatch.DefaultOptions().ResponseByteBudget+1) + `"}]},"truth":null,"error":null}`
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{tool: "list_toxic_exposure_combinations", args: map[string]any{"limit": 5}},
			{tool: "investigate_host_blast_radius", args: map[string]any{"instance_id": "i-0123"}},
		} {
			t.Run(tc.tool, func(t *testing.T) {
				t.Parallel()

				core := &stubCore{t: t, status: 200, body: oversized}
				mcp, cleanup := testServer(core, registry.Definitions())
				defer cleanup()

				payload, err := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      4,
					"method":  "tools/call",
					"params": map[string]any{
						"name":      tc.tool,
						"arguments": tc.args,
					},
				})
				if err != nil {
					t.Fatalf("marshal request: %v", err)
				}

				_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
				result := mustMap(t, decoded["result"])
				if result["isError"] != true {
					t.Fatalf("%s isError = %v, want true for over-budget response", tc.tool, result["isError"])
				}
				structured := mustMap(t, result["structuredContent"])
				errObj := mustMap(t, structured["error"])
				if errObj["code"] != "mcp_response_over_budget" {
					t.Errorf("%s error.code = %v, want mcp_response_over_budget", tc.tool, errObj["code"])
				}
			})
		}
	})

	t.Run("direct_rejects_invalid_schema_before_dispatch", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			tool        string
			args        map[string]any
			wantPath    string
			wantKeyword string
		}{
			{
				tool:        "list_toxic_exposure_combinations",
				args:        map[string]any{"severity": "bogus"},
				wantPath:    "severity",
				wantKeyword: "enum",
			},
			{
				tool:        "list_toxic_exposure_combinations",
				args:        map[string]any{"undeclared": "x"},
				wantPath:    "undeclared",
				wantKeyword: "additionalProperties",
			},
			{
				tool:        "investigate_host_blast_radius",
				args:        map[string]any{"limit": 51},
				wantPath:    "limit",
				wantKeyword: "maximum",
			},
			{
				tool:        "investigate_host_blast_radius",
				args:        map[string]any{"instance_id": "i-1", "extra": 1},
				wantPath:    "extra",
				wantKeyword: "additionalProperties",
			},
		} {
			core := &stubCore{t: t, status: 200, body: `{}`}
			mcp, cleanup := testServer(core, registry.Definitions())

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      5,
				"method":  "tools/call",
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
			})
			if err != nil {
				cleanup()
				t.Fatalf("marshal request: %v", err)
			}
			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			cleanup()
			if core.calls != 0 {
				t.Fatalf("%s invalid args reached core (%d calls)", tc.tool, core.calls)
			}
			result := mustMap(t, decoded["result"])
			if result["isError"] != true {
				t.Fatalf("%s isError = %v, want true", tc.tool, result["isError"])
			}
			structured := mustMap(t, result["structuredContent"])
			failure := mustMap(t, structured["error"])
			if failure["code"] != "mcp_router_invalid_arguments" {
				t.Fatalf("error.code = %v, want mcp_router_invalid_arguments", failure["code"])
			}
			details := mustMap(t, failure["details"])
			fieldErrors := mustSlice(t, details["field_errors"])
			found := false
			for _, raw := range fieldErrors {
				fe := mustMap(t, raw)
				if fe["path"] == tc.wantPath && fe["keyword"] == tc.wantKeyword {
					found = true
				}
			}
			if !found {
				t.Errorf("%s field_errors = %v, want path=%q keyword=%q", tc.tool, fieldErrors, tc.wantPath, tc.wantKeyword)
			}
		}
	})

	t.Run("find_tool_discovers_both_tools", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{t: t, status: 200, body: `{}`}
		mcp, cleanup := testServer(core, registry.Definitions(),
			WithToolSurface(router.SurfaceRouter),
			WithRouterRanker(func(tools []registry.ToolDefinition) router.Ranker {
				return rank.New(tools, registry.RouterCatalog())
			}),
		)
		defer cleanup()
		mux := mcp.Handler(nil)

		for _, tc := range []struct {
			intent   string
			wantTool string
		}{
			{intent: "toxic exposure combinations", wantTool: "list_toxic_exposure_combinations"},
			{intent: "host blast radius dossier", wantTool: "investigate_host_blast_radius"},
		} {
			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      6,
				"method":  "tools/call",
				"params": map[string]any{
					"name":      "find_tool",
					"arguments": map[string]any{"intent": tc.intent, "limit": 5},
				},
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}
			_, decoded := postMessage(t, mux, string(payload), "Bearer k")
			result := mustMap(t, decoded["result"])
			if result["isError"] == true {
				t.Fatalf("find_tool(%q) isError = true: %v", tc.intent, result)
			}
			structured := mustMap(t, result["structuredContent"])
			candidates := mustSlice(t, structured["candidates"])
			found := false
			for _, raw := range candidates {
				cand := mustMap(t, raw)
				if cand["name"] == tc.wantTool {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("find_tool(%q) candidates = %v, want %q included", tc.intent, candidates, tc.wantTool)
			}
		}
	})
}
