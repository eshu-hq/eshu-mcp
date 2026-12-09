// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestDirectAndRoutedSecurityFindings proves direct tools/call and routed
// call_tool dispatch list_security_findings cleanly, preserve {data, truth,
// error} envelopes, reject schema violations before dispatch, advertise the
// updated seven-domain investigate_host_blast_radius description, and discover
// list_security_findings via find_tool.
func TestDirectAndRoutedSecurityFindings(t *testing.T) {
	t.Parallel()

	t.Run("direct_200_envelope", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{
			status: 200,
			body:   `{"data":{"findings":[{"uid":"csf:1","source_service":"guardduty","severity_label":"CRITICAL","record_state":"ACTIVE"}],"count":1,"limit":50,"offset":0,"truncated":false,"filters":{"status":"ACTIVE"}},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`,
		}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "list_security_findings",
				"arguments": map[string]any{
					"account_id":     "111122223333",
					"region":         "us-east-1",
					"source_service": "guardduty",
					"category":       "threat",
					"severity":       "CRITICAL",
					"status":         "ACTIVE",
					"resource":       "i-0123",
					"limit":          50,
					"offset":         0,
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
		if core.calls != 1 || core.seenMethod != http.MethodGet || core.seenPath != "/api/v0/security/findings" {
			t.Fatalf("core got calls=%d %s %s, want 1 GET /api/v0/security/findings", core.calls, core.seenMethod, core.seenPath)
		}
		wantQuery := "account_id=111122223333&category=threat&limit=50&offset=0&region=us-east-1&resource=i-0123&severity=CRITICAL&source_service=guardduty&status=ACTIVE"
		if core.seenQuery != wantQuery {
			t.Errorf("query = %q, want %q", core.seenQuery, wantQuery)
		}
		structured := mustMap(t, result["structuredContent"])
		for _, field := range []string{"data", "truth", "error"} {
			if _, ok := structured[field]; !ok {
				t.Errorf("envelope missing %s: %v", field, structured)
			}
		}
	})

	t.Run("routed_nil_filters_skipped", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{
			status: 200,
			body:   `{"data":{"findings":[],"count":0,"limit":10,"offset":0,"truncated":false,"filters":{"status":"ACTIVE"}},"truth":null,"error":null}`,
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
					"name": "list_security_findings",
					"arguments": map[string]any{
						"account_id": nil,
						"severity":   "HIGH",
						"status":     "ALL",
						"limit":      10,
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
		if core.seenQuery != "limit=10&severity=HIGH&status=ALL" {
			t.Errorf("query = %q, want limit=10&severity=HIGH&status=ALL", core.seenQuery)
		}
	})

	t.Run("direct_canonicalizes_lowercase_severity_enum", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"findings":[],"count":0,"limit":50,"offset":0,"truncated":false},"truth":null,"error":null}`,
		}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      21,
			"method":  "tools/call",
			"params":  map[string]any{"name": "list_security_findings", "arguments": map[string]any{"severity": "critical"}},
		})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
		result := mustMap(t, decoded["result"])
		if result["isError"] == true {
			t.Fatalf("isError = true, want canonicalized dispatch: %v", result)
		}
		if core.calls != 1 || core.seenQuery != "severity=CRITICAL" {
			t.Errorf("core got calls=%d query=%q, want 1 query=severity=CRITICAL", core.calls, core.seenQuery)
		}
	})

	t.Run("direct_rejects_schema_violations_before_dispatch", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			args        map[string]any
			wantPath    string
			wantKeyword string
		}{
			{
				args:        map[string]any{"severity": "EXTREME"},
				wantPath:    "severity",
				wantKeyword: "enum",
			},
			{
				args:        map[string]any{"status": "UNKNOWN"},
				wantPath:    "status",
				wantKeyword: "enum",
			},
			{
				args:        map[string]any{"limit": 201},
				wantPath:    "limit",
				wantKeyword: "maximum",
			},
			{
				args:        map[string]any{"scope_ids": []string{"s1"}},
				wantPath:    "scope_ids",
				wantKeyword: "additionalProperties",
			},
		} {
			core := &stubCore{t: t, status: 200, body: `{}`}
			mcp, cleanup := testServer(core, registry.Definitions())

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      3,
				"method":  "tools/call",
				"params":  map[string]any{"name": "list_security_findings", "arguments": tc.args},
			})
			if err != nil {
				cleanup()
				t.Fatalf("marshal request: %v", err)
			}
			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			cleanup()
			if core.calls != 0 {
				t.Fatalf("invalid args reached core (%d calls)", core.calls)
			}
			result := mustMap(t, decoded["result"])
			if result["isError"] != true {
				t.Fatalf("isError = %v, want true", result["isError"])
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
				t.Errorf("field_errors = %v, want path=%q keyword=%q", fieldErrors, tc.wantPath, tc.wantKeyword)
			}
		}
	})

	t.Run("find_tool_discovers_list_security_findings_and_host_desc_mentions_active_findings", func(t *testing.T) {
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

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      4,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      "find_tool",
				"arguments": map[string]any{"intent": "guardduty securityhub inspector2 config findings", "limit": 5},
			},
		})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		_, decoded := postMessage(t, mux, string(payload), "Bearer k")
		result := mustMap(t, decoded["result"])
		if result["isError"] == true {
			t.Fatalf("find_tool isError = true: %v", result)
		}
		structured := mustMap(t, result["structuredContent"])
		candidates := mustSlice(t, structured["candidates"])
		found := false
		for _, raw := range candidates {
			cand := mustMap(t, raw)
			if cand["name"] == "list_security_findings" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("find_tool candidates = %v, want list_security_findings included", candidates)
		}

		hostDef, ok := registry.Definition("investigate_host_blast_radius")
		if !ok {
			t.Fatal("investigate_host_blast_radius missing from registry")
		}
		if !strings.Contains(hostDef.Description, "seven-domain") || !strings.Contains(hostDef.Description, "active_security_findings") {
			t.Errorf("investigate_host_blast_radius description = %q, want seven-domain and active_security_findings", hostDef.Description)
		}
	})
}
