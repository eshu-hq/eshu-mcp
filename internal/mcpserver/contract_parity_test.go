// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// TestDirectCallParity12319ValidAndInvalid proves direct tools/call enforces
// the updated schemas and wire shapes for list_advisory_evidence (#12312),
// search_file_content (#12314), and resolve_entity (#12315).
func TestDirectCallParity12319ValidAndInvalid(t *testing.T) {
	t.Parallel()

	t.Run("list_advisory_evidence defaults detail=summary and limit=10", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{t: t, status: 200, body: `{"data":{"advisories":[]},"truth":null,"error":null}`}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      "list_advisory_evidence",
				"arguments": map[string]any{"cve_id": "CVE-2026-0001"},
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
		if core.calls != 1 {
			t.Fatalf("core calls = %d, want 1", core.calls)
		}
		query, err := url.ParseQuery(core.seenQuery)
		if err != nil {
			t.Fatalf("parse query %q: %v", core.seenQuery, err)
		}
		if got := query.Get("detail"); got != "summary" {
			t.Errorf("query detail = %q, want \"summary\"", got)
		}
		if got := query.Get("limit"); got != "10" {
			t.Errorf("query limit = %q, want \"10\"", got)
		}
	})

	t.Run("search_file_content group_by repo_id defaults limit=50", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{t: t, status: 200, body: `{"data":{"results":[]},"truth":null,"error":null}`}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "search_file_content",
				"arguments": map[string]any{
					"pattern":  "terraform",
					"group_by": "repo_id",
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
		if core.calls != 1 {
			t.Fatalf("core calls = %d, want 1", core.calls)
		}
		var body map[string]any
		if err := json.Unmarshal(core.seenBody, &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["group_by"] != "repo_id" || body["limit"] != float64(50) {
			t.Errorf("core body = %#v, want group_by=repo_id and limit=50", body)
		}
	})

	t.Run("resolve_entity type cloud_resource forwards cleanly", func(t *testing.T) {
		t.Parallel()

		core := &stubCore{t: t, status: 200, body: `{"data":{"matches":[]},"truth":null,"error":null}`}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "resolve_entity",
				"arguments": map[string]any{
					"query": "orders-db",
					"type":  "cloud_resource",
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
		if core.calls != 1 {
			t.Fatalf("core calls = %d, want 1", core.calls)
		}
		var body map[string]any
		if err := json.Unmarshal(core.seenBody, &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["name"] != "orders-db" || body["type"] != "cloud_resource" {
			t.Errorf("core body = %#v, want name=orders-db and type=cloud_resource", body)
		}
	})

	for _, tc := range []struct {
		name      string
		tool      string
		args      map[string]any
		wantField string
	}{
		{
			name:      "list_advisory_evidence rejects invalid detail enum at edge",
			tool:      "list_advisory_evidence",
			args:      map[string]any{"cve_id": "CVE-2026-0001", "detail": "bogus"},
			wantField: "detail",
		},
		{
			name:      "search_file_content rejects invalid group_by enum at edge",
			tool:      "search_file_content",
			args:      map[string]any{"pattern": "terraform", "group_by": "bogus"},
			wantField: "group_by",
		},
		{
			name:      "search_file_content rejects invalid order enum at edge",
			tool:      "search_file_content",
			args:      map[string]any{"pattern": "terraform", "order": "bogus"},
			wantField: "order",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{t: t, status: 200, body: `{"data":{},"truth":null,"error":null}`}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/call",
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}
			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			result := mustMap(t, decoded["result"])
			if result["isError"] != true {
				t.Fatalf("isError = %v, want true", result["isError"])
			}
			if core.calls != 0 {
				t.Fatalf("core calls = %d, want 0 (edge validation should reject)", core.calls)
			}
			raw, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			if !strings.Contains(string(raw), "mcp_router_invalid_arguments") || !strings.Contains(string(raw), tc.wantField) {
				t.Errorf("error result = %s, want mcp_router_invalid_arguments naming %q", raw, tc.wantField)
			}
		})
	}
}
