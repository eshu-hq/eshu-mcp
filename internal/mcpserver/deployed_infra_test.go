// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// TestDirectCallTraceRepoToInfrastructureValid proves direct tools/call
// dispatches trace_repo_to_infrastructure to
// GET /api/v0/repositories/{repo_id}/deployed-infrastructure with path
// escaping and query parameters intact, and passes through upstream 200, 400,
// and 404 envelopes.
func TestDirectCallTraceRepoToInfrastructureValid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        map[string]any
		coreStatus  int
		coreBody    string
		wantPath    string
		wantQuery   string
		wantIsError bool
		wantText    string
		wantDataKey string
	}{
		{
			name:        "repo_id only",
			args:        map[string]any{"repo_id": "repo-payments"},
			coreStatus:  200,
			coreBody:    `{"data":{"items":[{"kind":"cloud_resource","resource_type":"aws_lb"}],"count":1,"limit":50,"truncated":false},"truth":null,"error":null}`,
			wantPath:    "/api/v0/repositories/repo-payments/deployed-infrastructure",
			wantQuery:   "",
			wantIsError: false,
			wantDataKey: "items",
		},
		{
			name: "slashed repo_id with all filters and include_dns false",
			args: map[string]any{
				"repo_id":       "org/payments-api",
				"provider":      "aws",
				"account_id":    "123456789012",
				"region":        "us-east-1",
				"resource_type": "aws_lb",
				"environment":   "prod",
				"include_dns":   false,
				"limit":         25,
				"cursor":        "opaque-cursor-1",
			},
			coreStatus:  200,
			coreBody:    `{"data":{"items":[],"count":0,"limit":25,"truncated":false},"truth":null,"error":null}`,
			wantPath:    "/api/v0/repositories/org%2Fpayments-api/deployed-infrastructure",
			wantQuery:   "account_id=123456789012&cursor=opaque-cursor-1&environment=prod&include_dns=false&limit=25&provider=aws&region=us-east-1&resource_type=aws_lb",
			wantIsError: false,
			wantDataKey: "items",
		},
		{
			name:        "upstream 400 invalid cursor passed through",
			args:        map[string]any{"repo_id": "repo-payments", "cursor": "bad-cursor"},
			coreStatus:  400,
			coreBody:    `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"invalid pagination cursor"}}`,
			wantPath:    "/api/v0/repositories/repo-payments/deployed-infrastructure",
			wantQuery:   "cursor=bad-cursor",
			wantIsError: true,
			wantText:    "invalid pagination cursor",
		},
		{
			name:        "upstream 404 repository not found passed through",
			args:        map[string]any{"repo_id": "unknown-repo"},
			coreStatus:  404,
			coreBody:    `{"data":null,"truth":null,"error":{"code":"not_found","message":"repository not found"}}`,
			wantPath:    "/api/v0/repositories/unknown-repo/deployed-infrastructure",
			wantQuery:   "",
			wantIsError: true,
			wantText:    "repository not found",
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
				"params":  map[string]any{"name": "trace_repo_to_infrastructure", "arguments": tc.args},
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
			if core.seenMethod != "GET" {
				t.Errorf("method = %q, want GET", core.seenMethod)
			}
			if core.seenEscapedPath != tc.wantPath {
				t.Errorf("escaped path = %q, want %q", core.seenEscapedPath, tc.wantPath)
			}
			if core.seenQuery != tc.wantQuery {
				t.Errorf("query = %q, want %q", core.seenQuery, tc.wantQuery)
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

// TestDirectCallTraceRepoToInfrastructureRejectsInvalid proves direct
// tools/call enforces required repo_id, closed-world additionalProperties,
// boolean include_dns, and integer limit bounds (1..200) before dispatching.
func TestDirectCallTraceRepoToInfrastructureRejectsInvalid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        map[string]any
		wantPath    string
		wantKeyword string
	}{
		{
			name:        "missing required repo_id",
			args:        map[string]any{"provider": "aws"},
			wantPath:    "repo_id",
			wantKeyword: "required",
		},
		{
			name:        "undeclared extra property",
			args:        map[string]any{"repo_id": "repo-1", "extra_filter": "nope"},
			wantPath:    "extra_filter",
			wantKeyword: "additionalProperties",
		},
		{
			name:        "include_dns wrong type",
			args:        map[string]any{"repo_id": "repo-1", "include_dns": "false"},
			wantPath:    "include_dns",
			wantKeyword: "type",
		},
		{
			name:        "limit below minimum",
			args:        map[string]any{"repo_id": "repo-1", "limit": 0},
			wantPath:    "limit",
			wantKeyword: "minimum",
		},
		{
			name:        "limit above maximum",
			args:        map[string]any{"repo_id": "repo-1", "limit": 201},
			wantPath:    "limit",
			wantKeyword: "maximum",
		},
		{
			name:        "non-integer limit",
			args:        map[string]any{"repo_id": "repo-1", "limit": 12.5},
			wantPath:    "limit",
			wantKeyword: "type",
		},
		{
			name:        "provider wrong type",
			args:        map[string]any{"repo_id": "repo-1", "provider": 42},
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
				"params":  map[string]any{"name": "trace_repo_to_infrastructure", "arguments": tc.args},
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
			if details["tool"] != "trace_repo_to_infrastructure" {
				t.Errorf("details.tool = %v, want trace_repo_to_infrastructure", details["tool"])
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

// TestTraceRepoToInfrastructureSkipsNilAndEmptyOptionalFilters proves both
// direct tools/call and routed call_tool treat nil optional filter values and
// empty/whitespace-only string filters as absent, dispatching with zero query
// parameters (matching ValidateArguments and setVerbatimQueryArg).
func TestTraceRepoToInfrastructureSkipsNilAndEmptyOptionalFilters(t *testing.T) {
	t.Parallel()

	const okBody = `{"data":{"items":[],"count":0,"limit":50,"truncated":false},"truth":null,"error":null}`

	argCases := []struct {
		name string
		args map[string]any
	}{
		{
			name: "nil optional filters",
			args: map[string]any{
				"repo_id":     "r",
				"provider":    nil,
				"limit":       nil,
				"include_dns": nil,
				"cursor":      nil,
			},
		},
		{
			name: "empty and whitespace string filters",
			args: map[string]any{
				"repo_id":       "r",
				"provider":      "",
				"account_id":    "   ",
				"region":        "",
				"resource_type": "",
				"environment":   "  ",
				"cursor":        "",
			},
		},
	}

	paths := []struct {
		name   string
		params func(args map[string]any) map[string]any
	}{
		{
			name: "direct_tools_call",
			params: func(args map[string]any) map[string]any {
				return map[string]any{
					"name":      "trace_repo_to_infrastructure",
					"arguments": args,
				}
			},
		},
		{
			name: "routed_call_tool",
			params: func(args map[string]any) map[string]any {
				return map[string]any{
					"name": "call_tool",
					"arguments": map[string]any{
						"name":      "trace_repo_to_infrastructure",
						"arguments": args,
					},
				}
			},
		},
	}

	for _, p := range paths {
		for _, ac := range argCases {
			t.Run(p.name+"/"+ac.name, func(t *testing.T) {
				t.Parallel()

				core := &stubCore{t: t, status: 200, body: okBody}
				mcp, cleanup := testServer(core, registry.Definitions())
				defer cleanup()

				payload, err := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      3,
					"method":  "tools/call",
					"params":  p.params(ac.args),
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
				if core.seenMethod != "GET" {
					t.Errorf("method = %q, want GET", core.seenMethod)
				}
				if core.seenEscapedPath != "/api/v0/repositories/r/deployed-infrastructure" {
					t.Errorf("escaped path = %q, want /api/v0/repositories/r/deployed-infrastructure", core.seenEscapedPath)
				}
				if core.seenQuery != "" {
					t.Errorf("query = %q, want empty (zero query params)", core.seenQuery)
				}
			})
		}
	}
}
