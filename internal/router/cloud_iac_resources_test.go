// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallCloudAndIaCResourcesValidAndInvalid proves routed call_tool accepts
// valid filter shapes for the three eshu-hq/eshu#12223 tools, rejects invalid
// enums/bounds/types with mcp_router_invalid_arguments before dispatch, and
// rejects undeclared call_tool wrapper keys under additionalProperties: false.
func TestCallCloudAndIaCResourcesValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	validCases := []struct {
		tool string
		args map[string]any
	}{
		{
			tool: "list_cloud_resources",
			args: map[string]any{
				"provider":          "aws",
				"resource_type":     "aws_s3_bucket",
				"management_origin": "declared",
				"limit":             50,
			},
		},
		{
			tool: "count_cloud_resources",
			args: map[string]any{
				"group_by":          "region",
				"provider":          "aws",
				"management_origin": "applied",
				"limit":             100,
			},
		},
		{
			tool: "list_iac_resources",
			args: map[string]any{
				"kind":           "data-source",
				"provider":       "aws",
				"include_facets": true,
				"limit":          50,
			},
		},
	}

	for _, tc := range validCases {
		t.Run("valid/"+tc.tool, func(t *testing.T) {
			t.Parallel()

			out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
				map[string]any{"name": tc.tool, "arguments": tc.args})
			if !out.Dispatched {
				body, err := json.Marshal(out.Result.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structured content: %v", err)
				}
				t.Fatalf("Call(%s) Dispatched = false, want true: %s", tc.tool, body)
			}
		})
	}

	invalidCases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantField string
	}{
		{
			name:      "list_cloud_resources bad management_origin",
			tool:      "list_cloud_resources",
			args:      map[string]any{"management_origin": "unknown"},
			wantField: "management_origin",
		},
		{
			name:      "list_cloud_resources non-string provider",
			tool:      "list_cloud_resources",
			args:      map[string]any{"provider": 42},
			wantField: "provider",
		},
		{
			name:      "count_cloud_resources bad group_by",
			tool:      "count_cloud_resources",
			args:      map[string]any{"group_by": "cluster"},
			wantField: "group_by",
		},
		{
			name:      "count_cloud_resources limit above maximum",
			tool:      "count_cloud_resources",
			args:      map[string]any{"limit": 501},
			wantField: "limit",
		},
		{
			name:      "list_iac_resources bad kind",
			tool:      "list_iac_resources",
			args:      map[string]any{"kind": "output"},
			wantField: "kind",
		},
		{
			name:      "list_iac_resources non-bool include_facets",
			tool:      "list_iac_resources",
			args:      map[string]any{"include_facets": "yes"},
			wantField: "include_facets",
		},
	}

	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			text := invalidArgumentsBody(t, callMissingArgs(t, engine, tc.tool, tc.args))
			if !strings.Contains(text, tc.wantField) {
				t.Errorf("Call(%s) field errors lack %q: %s", tc.tool, tc.wantField, text)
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
			"name":      "list_cloud_resources",
			"arguments": map[string]any{"provider": "aws"},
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
