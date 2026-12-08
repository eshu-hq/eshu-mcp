// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// TestDirectCallDeploymentConfigInventoryValid proves direct tools/call
// dispatches list_deployment_config_inventory to
// POST /api/v0/deployment-config/query with a JSON body and passes through
// upstream 200 and 400 envelopes verbatim.
func TestDirectCallDeploymentConfigInventoryValid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        map[string]any
		coreStatus  int
		coreBody    string
		wantBody    map[string]any
		wantIsError bool
		wantText    string
		wantDataKey string
	}{
		{
			name:        "empty args",
			args:        map[string]any{},
			coreStatus:  200,
			coreBody:    `{"data":{"items":[{"config_kind":"datasource","jndi_name":"jdbc/OrdersDS"}],"count":1,"limit":50,"truncated":false},"truth":null,"error":null}`,
			wantBody:    map[string]any{},
			wantIsError: false,
			wantDataKey: "items",
		},
		{
			name: "all filters",
			args: map[string]any{
				"repo_id":      "repository:payments",
				"service_id":   "service:orders",
				"service_name": "orders",
				"config_kind":  "secret_reference",
				"provider":     "vault",
				"jndi_name":    "jdbc/OrdersDS",
				"host":         "db.internal",
				"limit":        25,
				"cursor":       "opaque-cursor-1",
			},
			coreStatus: 200,
			coreBody:   `{"data":{"items":[],"count":0,"limit":25,"truncated":false},"truth":null,"error":null}`,
			wantBody: map[string]any{
				"repo_id":      "repository:payments",
				"service_id":   "service:orders",
				"service_name": "orders",
				"config_kind":  "secret_reference",
				"provider":     "vault",
				"jndi_name":    "jdbc/OrdersDS",
				"host":         "db.internal",
				"limit":        float64(25),
				"cursor":       "opaque-cursor-1",
			},
			wantIsError: false,
			wantDataKey: "items",
		},
		{
			name:        "upstream 400 invalid cursor passed through",
			args:        map[string]any{"cursor": "bad-cursor"},
			coreStatus:  400,
			coreBody:    `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"invalid pagination cursor"}}`,
			wantBody:    map[string]any{"cursor": "bad-cursor"},
			wantIsError: true,
			wantText:    "invalid pagination cursor",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{t: t, status: tc.coreStatus, body: tc.coreBody}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/call",
				"params":  map[string]any{"name": "list_deployment_config_inventory", "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}

			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			result := mustMap(t, decoded["result"])
			if gotErr := result["isError"] == true; gotErr != tc.wantIsError {
				t.Fatalf("isError = %v, want %v: %v", gotErr, tc.wantIsError, result)
			}
			if core.calls != 1 {
				t.Fatalf("core calls = %d, want 1", core.calls)
			}
			if core.seenMethod != "POST" {
				t.Errorf("method = %q, want POST", core.seenMethod)
			}
			if core.seenPath != "/api/v0/deployment-config/query" {
				t.Errorf("path = %q, want /api/v0/deployment-config/query", core.seenPath)
			}
			if core.seenQuery != "" {
				t.Errorf("query = %q, want empty", core.seenQuery)
			}
			var sent map[string]any
			if err := json.Unmarshal(core.seenBody, &sent); err != nil {
				t.Fatalf("unmarshal core body: %v (raw=%q)", err, string(core.seenBody))
			}
			if !reflect.DeepEqual(sent, tc.wantBody) {
				t.Errorf("sent body = %#v, want %#v", sent, tc.wantBody)
			}
			if tc.wantDataKey != "" {
				structured := mustMap(t, result["structuredContent"])
				data := mustMap(t, structured["data"])
				if _, ok := data[tc.wantDataKey]; !ok {
					t.Errorf("structuredContent.data = %v, want key %q passed through", data, tc.wantDataKey)
				}
			}
			if tc.wantText != "" {
				content := mustSlice(t, result["content"])
				first := mustMap(t, content[0])
				text, ok := first["text"].(string)
				if !ok || !strings.Contains(text, tc.wantText) {
					t.Errorf("content[0].text = %v, want substring %q", first["text"], tc.wantText)
				}
			}
		})
	}
}

// TestDirectCallDeploymentConfigInventoryRejectsInvalid proves direct
// tools/call enforces closed-world additionalProperties, config_kind enum,
// scalar types, and integer limit bounds (1..200) before dispatching.
func TestDirectCallDeploymentConfigInventoryRejectsInvalid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        map[string]any
		wantPath    string
		wantKeyword string
	}{
		{
			name:        "undeclared extra property",
			args:        map[string]any{"service_name": "orders", "extra_filter": "nope"},
			wantPath:    "extra_filter",
			wantKeyword: "additionalProperties",
		},
		{
			name:        "invalid config_kind enum",
			args:        map[string]any{"config_kind": "unknown_kind"},
			wantPath:    "config_kind",
			wantKeyword: "enum",
		},
		{
			name:        "limit below minimum",
			args:        map[string]any{"limit": 0},
			wantPath:    "limit",
			wantKeyword: "minimum",
		},
		{
			name:        "limit above maximum",
			args:        map[string]any{"limit": 201},
			wantPath:    "limit",
			wantKeyword: "maximum",
		},
		{
			name:        "non-integer limit",
			args:        map[string]any{"limit": 12.5},
			wantPath:    "limit",
			wantKeyword: "type",
		},
		{
			name:        "provider wrong type",
			args:        map[string]any{"provider": 42},
			wantPath:    "provider",
			wantKeyword: "type",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{t: t, status: 200, body: `{}`}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      2,
				"method":  "tools/call",
				"params":  map[string]any{"name": "list_deployment_config_inventory", "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}

			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			if core.calls != 0 {
				t.Fatalf("core calls = %d, want 0 (validation must block dispatch)", core.calls)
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
			if details["tool"] != "list_deployment_config_inventory" {
				t.Errorf("details.tool = %v, want list_deployment_config_inventory", details["tool"])
			}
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
		})
	}
}

// TestDeploymentConfigInventoryNilOptionalFilters proves both direct
// tools/call and routed call_tool accept JSON null optional filters (treated as
// absent by ValidateArguments) and forward them cleanly over POST.
func TestDeploymentConfigInventoryNilOptionalFilters(t *testing.T) {
	t.Parallel()

	const okBody = `{"data":{"items":[],"count":0,"limit":50,"truncated":false},"truth":null,"error":null}`
	args := map[string]any{
		"repo_id":      nil,
		"service_id":   nil,
		"service_name": "orders",
		"config_kind":  nil,
		"limit":        nil,
		"cursor":       nil,
	}

	paths := []struct {
		name   string
		params func(map[string]any) map[string]any
	}{
		{
			name: "direct_tools_call",
			params: func(a map[string]any) map[string]any {
				return map[string]any{"name": "list_deployment_config_inventory", "arguments": a}
			},
		},
		{
			name: "routed_call_tool",
			params: func(a map[string]any) map[string]any {
				return map[string]any{
					"name":      "call_tool",
					"arguments": map[string]any{"name": "list_deployment_config_inventory", "arguments": a},
				}
			},
		},
	}

	for _, p := range paths {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{t: t, status: 200, body: okBody}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      3,
				"method":  "tools/call",
				"params":  p.params(args),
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
			if core.seenMethod != "POST" || core.seenPath != "/api/v0/deployment-config/query" {
				t.Errorf("dispatched %s %s, want POST /api/v0/deployment-config/query", core.seenMethod, core.seenPath)
			}
			var sent map[string]any
			if err := json.Unmarshal(core.seenBody, &sent); err != nil {
				t.Fatalf("unmarshal core body: %v", err)
			}
			if !reflect.DeepEqual(sent, args) {
				t.Errorf("sent body = %#v, want %#v", sent, args)
			}
		})
	}
}
