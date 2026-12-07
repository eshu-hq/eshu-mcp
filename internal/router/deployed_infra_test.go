// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallTraceRepoToInfrastructureValidAndInvalid proves routed call_tool
// accepts valid shapes for trace_repo_to_infrastructure (eshu-hq/eshu#12222),
// rejects invalid/missing/undeclared arguments with
// mcp_router_invalid_arguments before dispatch, and rejects undeclared
// call_tool wrapper keys under additionalProperties: false.
func TestCallTraceRepoToInfrastructureValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	validCases := []struct {
		name string
		args map[string]any
	}{
		{
			name: "repo_id only",
			args: map[string]any{"repo_id": "repo-payments"},
		},
		{
			name: "all filters with include_dns false",
			args: map[string]any{
				"repo_id":       "org/payments-api",
				"provider":      "aws",
				"account_id":    "123456789012",
				"region":        "us-east-1",
				"resource_type": "aws_lb",
				"environment":   "prod",
				"include_dns":   false,
				"limit":         50,
				"cursor":        "opaque-cursor",
			},
		},
	}

	for _, tc := range validCases {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
				map[string]any{"name": "trace_repo_to_infrastructure", "arguments": tc.args})
			if !out.Dispatched {
				body, err := json.Marshal(out.Result.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structured content: %v", err)
				}
				t.Fatalf("Call(trace_repo_to_infrastructure) Dispatched = false, want true: %s", body)
			}
		})
	}

	invalidCases := []struct {
		name      string
		args      map[string]any
		wantField string
	}{
		{
			name:      "missing repo_id",
			args:      map[string]any{"provider": "aws"},
			wantField: "repo_id",
		},
		{
			name:      "undeclared property rejected",
			args:      map[string]any{"repo_id": "repo-1", "extra": "nope"},
			wantField: "extra",
		},
		{
			name:      "string include_dns rejected",
			args:      map[string]any{"repo_id": "repo-1", "include_dns": "false"},
			wantField: "include_dns",
		},
		{
			name:      "limit below minimum",
			args:      map[string]any{"repo_id": "repo-1", "limit": 0},
			wantField: "limit",
		},
		{
			name:      "limit above maximum",
			args:      map[string]any{"repo_id": "repo-1", "limit": 201},
			wantField: "limit",
		},
		{
			name:      "non-integer limit",
			args:      map[string]any{"repo_id": "repo-1", "limit": 12.5},
			wantField: "limit",
		},
	}

	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			text := invalidArgumentsBody(t, callMissingArgs(t, engine, "trace_repo_to_infrastructure", tc.args))
			if !strings.Contains(text, tc.wantField) {
				t.Errorf("Call(trace_repo_to_infrastructure) field errors lack %q: %s", tc.wantField, text)
			}
		})
	}

	t.Run("wrapper rejects undeclared key", func(t *testing.T) {
		t.Parallel()

		called := false
		out := engine.Call(context.Background(), Request{Dispatch: func(context.Context, string, map[string]any) (any, error) {
			called = true
			return nil, nil
		}}, map[string]any{
			"name":      "trace_repo_to_infrastructure",
			"arguments": map[string]any{"repo_id": "repo-1"},
			"extra":     true,
		})
		if out.Dispatched || called {
			t.Fatal("Call() dispatched with undeclared wrapper key, want rejection")
		}
		text := invalidArgumentsBody(t, out)
		if !strings.Contains(text, "extra") || !strings.Contains(text, "additionalProperties") {
			t.Errorf("Call() error = %s, want extra/additionalProperties", text)
		}
	})
}
