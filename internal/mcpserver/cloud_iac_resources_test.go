// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// TestDirectCallCloudAndIaCResourcesValid proves direct tools/call dispatches
// list_cloud_resources, count_cloud_resources, and list_iac_resources to their
// expected core HTTP routes with query parameters intact.
func TestDirectCallCloudAndIaCResourcesValid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery string
	}{
		{
			name:      "list_cloud_resources default",
			tool:      "list_cloud_resources",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/resources",
			wantQuery: "limit=50",
		},
		{
			name: "list_cloud_resources filtered",
			tool: "list_cloud_resources",
			args: map[string]any{
				"provider":          "aws",
				"resource_type":     "aws_ec2_instance",
				"region":            "us-east-1",
				"management_origin": "applied",
				"limit":             10,
			},
			wantPath:  "/api/v0/cloud/resources",
			wantQuery: "limit=10&management_origin=applied&provider=aws&region=us-east-1&resource_type=aws_ec2_instance",
		},
		{
			name:      "count_cloud_resources default",
			tool:      "count_cloud_resources",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/resources/summary",
			wantQuery: "group_by=resource_type&limit=100",
		},
		{
			name: "count_cloud_resources filtered",
			tool: "count_cloud_resources",
			args: map[string]any{
				"group_by":          "account_id",
				"provider":          "aws",
				"management_origin": "declared",
				"limit":             25,
			},
			wantPath:  "/api/v0/cloud/resources/summary",
			wantQuery: "group_by=account_id&limit=25&management_origin=declared&provider=aws",
		},
		{
			name:      "list_iac_resources default",
			tool:      "list_iac_resources",
			args:      map[string]any{},
			wantPath:  "/api/v0/iac/resources",
			wantQuery: "limit=50",
		},
		{
			name: "list_iac_resources filtered with facets",
			tool: "list_iac_resources",
			args: map[string]any{
				"kind":           "module",
				"provider":       "aws",
				"include_facets": true,
				"limit":          15,
			},
			wantPath:  "/api/v0/iac/resources",
			wantQuery: "include_facets=true&kind=module&limit=15&provider=aws",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{t: t, status: 200, body: `{"data":{"items":[]},"truth":null,"error":null}`}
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
			if result["isError"] == true {
				t.Fatalf("direct tools/call(%s) isError = true, want valid dispatch: %v", tc.tool, result)
			}
			if core.calls != 1 {
				t.Fatalf("core calls = %d, want 1", core.calls)
			}
			if core.seenMethod != "GET" {
				t.Errorf("method = %q, want GET", core.seenMethod)
			}
			if core.seenPath != tc.wantPath {
				t.Errorf("path = %q, want %q", core.seenPath, tc.wantPath)
			}
			if core.seenQuery != tc.wantQuery {
				t.Errorf("query = %q, want %q", core.seenQuery, tc.wantQuery)
			}
		})
	}
}

// TestDirectCallCloudAndIaCResourcesRejectsInvalid proves direct tools/call
// validates schema enums, bounds, and types for list_cloud_resources,
// count_cloud_resources, and list_iac_resources before dispatching to core.
func TestDirectCallCloudAndIaCResourcesRejectsInvalid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		tool        string
		args        map[string]any
		wantPath    string
		wantKeyword string
	}{
		{
			name:        "list_cloud_resources invalid management_origin enum",
			tool:        "list_cloud_resources",
			args:        map[string]any{"management_origin": "untracked"},
			wantPath:    "management_origin",
			wantKeyword: "enum",
		},
		{
			name:        "list_cloud_resources limit above maximum",
			tool:        "list_cloud_resources",
			args:        map[string]any{"limit": 201},
			wantPath:    "limit",
			wantKeyword: "maximum",
		},
		{
			name:        "count_cloud_resources invalid group_by enum",
			tool:        "count_cloud_resources",
			args:        map[string]any{"group_by": "owner"},
			wantPath:    "group_by",
			wantKeyword: "enum",
		},
		{
			name:        "count_cloud_resources limit below minimum",
			tool:        "count_cloud_resources",
			args:        map[string]any{"limit": 0},
			wantPath:    "limit",
			wantKeyword: "minimum",
		},
		{
			name:        "list_iac_resources invalid kind enum",
			tool:        "list_iac_resources",
			args:        map[string]any{"kind": "provider"},
			wantPath:    "kind",
			wantKeyword: "enum",
		},
		{
			name:        "list_iac_resources wrong include_facets type",
			tool:        "list_iac_resources",
			args:        map[string]any{"include_facets": "true"},
			wantPath:    "include_facets",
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
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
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
			if details["tool"] != tc.tool {
				t.Errorf("details.tool = %v, want %q", details["tool"], tc.tool)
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
