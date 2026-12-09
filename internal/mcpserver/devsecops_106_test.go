// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

func TestDevSecOps106ToolsWireAnnotationsAndOutputSchema(t *testing.T) {
	t.Parallel()

	newTools := map[string]bool{
		"count_security_findings":  false,
		"correlate_cve_end_to_end": false,
		"get_devsecops_posture":    false,
		"rank_remediation_actions": false,
	}

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	// 2024-11-05: readOnlyHint annotations present, outputSchema omitted.
	status, init2024 := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		"Bearer k")
	if status != http.StatusOK || init2024["error"] != nil {
		t.Fatalf("initialize 2024-11-05 failed: status=%d resp=%v", status, init2024)
	}
	status, list2024 := postMessage(t, mux, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "Bearer k")
	if status != http.StatusOK {
		t.Fatalf("tools/list 2024-11-05 status=%d", status)
	}
	for _, raw := range mustSlice(t, mustMap(t, list2024["result"])["tools"]) {
		tool := mustMap(t, raw)
		name, ok := tool["name"].(string)
		if !ok {
			t.Fatalf("2024-11-05 tool name is %T, want string", tool["name"])
		}
		if _, tracked := newTools[name]; !tracked {
			continue
		}
		newTools[name] = true
		assertWireToolAnnotations(t, "2024-11-05", tool)
		if _, hasOut := tool["outputSchema"]; hasOut {
			t.Errorf("2024-11-05 %s unexpectedly carries outputSchema", name)
		}
	}
	for name, seen := range newTools {
		if !seen {
			t.Errorf("2024-11-05 tools/list missing %s", name)
		}
	}

	// 2025-06-18 Streamable HTTP: outputSchema projected on all 4 new tools.
	initResp := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		map[string]string{
			"Authorization": "Bearer k",
			"Accept":        "application/json, text/event-stream",
		})
	if initResp.Code != http.StatusOK {
		t.Fatalf("streamable initialize status=%d body=%s", initResp.Code, initResp.Body.String())
	}
	sid := initResp.Header().Get("Mcp-Session-Id")
	listResp := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		map[string]string{
			"Authorization":        "Bearer k",
			"Accept":               "application/json, text/event-stream",
			"MCP-Protocol-Version": protocolVersion20250618,
			"Mcp-Session-Id":       sid,
		})
	if listResp.Code != http.StatusOK {
		t.Fatalf("streamable tools/list status=%d body=%s", listResp.Code, listResp.Body.String())
	}
	var wire map[string]any
	if err := json.Unmarshal(listResp.Body.Bytes(), &wire); err != nil {
		t.Fatalf("decode streamable tools/list: %v", err)
	}
	found2025 := 0
	for _, raw := range mustSlice(t, mustMap(t, wire["result"])["tools"]) {
		tool := mustMap(t, raw)
		name, ok := tool["name"].(string)
		if !ok {
			t.Fatalf("2025-06-18 tool name is %T, want string", tool["name"])
		}
		if _, tracked := newTools[name]; !tracked {
			continue
		}
		found2025++
		assertWireToolAnnotations(t, "2025-06-18", tool)
		outSchema, ok := tool["outputSchema"].(map[string]any)
		if !ok || outSchema["type"] != "object" {
			t.Errorf("2025-06-18 %s missing canonical outputSchema: %#v", name, tool["outputSchema"])
		}
	}
	if found2025 != len(newTools) {
		t.Errorf("2025-06-18 tools/list saw %d of %d new tools", found2025, len(newTools))
	}
}

func TestDevSecOps106WireSeverityCanonicalizationAndSelectorRefusals(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name:     "list_security_findings_lowercase_to_uppercase",
			tool:     "list_security_findings",
			args:     map[string]any{"severity": "high", "exploit_available": true, "fix_available": false, "deduped_only": true},
			wantPath: "/api/v0/security/findings",
			wantQuery: map[string]string{
				"severity":          "HIGH",
				"exploit_available": "true",
				"fix_available":     "false",
				"deduped_only":      "true",
			},
		},
		{
			name:     "count_security_findings_lowercase_to_uppercase",
			tool:     "count_security_findings",
			args:     map[string]any{"severity": "critical", "group_by": "source_service"},
			wantPath: "/api/v0/security/findings/summary",
			wantQuery: map[string]string{
				"severity": "CRITICAL",
				"group_by": "source_service",
			},
		},
		{
			name: "list_supply_chain_impact_findings_uppercase_to_lowercase_with_kev_reachability_detail",
			tool: "list_supply_chain_impact_findings",
			args: map[string]any{
				"cve_id":       "CVE-2024-3094",
				"severity":     "HIGH",
				"kev":          true,
				"reachability": "REACHABLE",
				"detail":       "HANDLES",
			},
			wantPath: "/api/v0/supply-chain/impact/findings",
			wantQuery: map[string]string{
				"cve_id":       "CVE-2024-3094",
				"severity":     "high",
				"kev":          "true",
				"reachability": "reachable",
				"detail":       "handles",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			core := &stubCore{status: 200, body: `{"data":{"count":0},"truth":null,"error":null}`}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()
			mux := mcp.Handler(nil)

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/call",
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("json.Marshal request: %v", err)
			}
			status, resp := postMessage(t, mux, string(payload), "Bearer k")
			if status != http.StatusOK {
				t.Fatalf("tools/call status=%d resp=%v", status, resp)
			}
			result := mustMap(t, resp["result"])
			if isErr, ok := result["isError"].(bool); ok && isErr {
				t.Fatalf("tools/call returned isError=true: %v", result)
			}
			if core.seenPath != tc.wantPath {
				t.Errorf("core path = %q, want %q", core.seenPath, tc.wantPath)
			}
			gotQuery, err := url.ParseQuery(core.seenQuery)
			if err != nil {
				t.Fatalf("url.ParseQuery(%q): %v", core.seenQuery, err)
			}
			for k, want := range tc.wantQuery {
				if got := gotQuery.Get(k); got != want {
					t.Errorf("core query[%q] = %q, want %q (all=%v)", k, got, want, gotQuery)
				}
			}
		})
	}

	// Selectorless calls to find_unmanaged_resources and
	// list_security_alert_reconciliations fail fast without hitting core.
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"find_unmanaged_resources", map[string]any{}, "scope_id"},
		{"list_security_alert_reconciliations", map[string]any{"provider_state": "open"}, "repository_id"},
	} {
		t.Run("selector_refusal_"+tc.tool, func(t *testing.T) {
			t.Parallel()
			core := &stubCore{status: 500, body: `{"error":"must not reach core"}`}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()
			mux := mcp.Handler(nil)

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/call",
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("json.Marshal request: %v", err)
			}
			status, resp := postMessage(t, mux, string(payload), "Bearer k")
			if status != http.StatusOK {
				t.Fatalf("status=%d resp=%v", status, resp)
			}
			if core.calls != 0 {
				t.Errorf("core was called %d time(s), want 0 (must fail fast locally)", core.calls)
			}
			raw, err := json.Marshal(resp["result"])
			if err != nil {
				t.Fatalf("json.Marshal result: %v", err)
			}
			if !strings.Contains(string(raw), "mcp_router_invalid_arguments") || !strings.Contains(string(raw), tc.want) {
				t.Errorf("result = %s, want mcp_router_invalid_arguments naming %q", raw, tc.want)
			}
		})
	}
}
