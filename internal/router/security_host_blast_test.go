// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallToxicCombinationsAndHostBlastRadiusValidAndInvalid proves routed
// call_tool accepts valid shapes for list_toxic_exposure_combinations and
// investigate_host_blast_radius (eshu-hq/eshu#12306 / #12396), rejects
// invalid/undeclared arguments with mcp_router_invalid_arguments before
// dispatch under additionalProperties: false, and rejects undeclared call_tool
// wrapper keys.
func TestCallToxicCombinationsAndHostBlastRadiusValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	t.Run("toxic_combinations_valid", func(t *testing.T) {
		t.Parallel()

		for _, args := range []map[string]any{
			{},
			{
				"account":     "111122223333",
				"environment": "prod",
				"min_factors": 3,
				"severity":    "critical",
				"limit":       25,
				"offset":      0,
			},
			{"severity": "high", "limit": 100},
		} {
			out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
				map[string]any{"name": "list_toxic_exposure_combinations", "arguments": args})
			if !out.Dispatched {
				body, err := json.Marshal(out.Result.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structured content: %v", err)
				}
				t.Fatalf("Call(list_toxic_exposure_combinations, %#v) Dispatched = false: %s", args, body)
			}
		}
	})

	t.Run("host_blast_radius_valid", func(t *testing.T) {
		t.Parallel()

		for _, args := range []map[string]any{
			{"uid": "host-uid-1"},
			{"arn": "arn:aws:ec2:us-east-1:111122223333:instance/i-0123"},
			{"instance_id": "i-0123", "limit": 25},
			{"hostname": "web-01.prod", "limit": 50},
		} {
			out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
				map[string]any{"name": "investigate_host_blast_radius", "arguments": args})
			if !out.Dispatched {
				body, err := json.Marshal(out.Result.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structured content: %v", err)
				}
				t.Fatalf("Call(investigate_host_blast_radius, %#v) Dispatched = false: %s", args, body)
			}
		}
	})

	invalidCases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantField string
	}{
		{
			name:      "toxic undeclared property",
			tool:      "list_toxic_exposure_combinations",
			args:      map[string]any{"extra": "nope"},
			wantField: "extra",
		},
		{
			name:      "toxic invalid severity enum",
			tool:      "list_toxic_exposure_combinations",
			args:      map[string]any{"severity": "extreme"},
			wantField: "severity",
		},
		{
			name:      "toxic min_factors below minimum",
			tool:      "list_toxic_exposure_combinations",
			args:      map[string]any{"min_factors": 0},
			wantField: "min_factors",
		},
		{
			name:      "toxic min_factors above maximum",
			tool:      "list_toxic_exposure_combinations",
			args:      map[string]any{"min_factors": 21},
			wantField: "min_factors",
		},
		{
			name:      "toxic limit above maximum",
			tool:      "list_toxic_exposure_combinations",
			args:      map[string]any{"limit": 101},
			wantField: "limit",
		},
		{
			name:      "toxic negative offset",
			tool:      "list_toxic_exposure_combinations",
			args:      map[string]any{"offset": -1},
			wantField: "offset",
		},
		{
			name:      "host undeclared property",
			tool:      "investigate_host_blast_radius",
			args:      map[string]any{"instance_id": "i-1", "extra": true},
			wantField: "extra",
		},
		{
			name:      "host limit above maximum",
			tool:      "investigate_host_blast_radius",
			args:      map[string]any{"instance_id": "i-1", "limit": 51},
			wantField: "limit",
		},
		{
			name:      "host non-integer limit",
			tool:      "investigate_host_blast_radius",
			args:      map[string]any{"instance_id": "i-1", "limit": 12.5},
			wantField: "limit",
		},
		{
			name:      "host non-string uid",
			tool:      "investigate_host_blast_radius",
			args:      map[string]any{"uid": 42},
			wantField: "uid",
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
			"name":      "investigate_host_blast_radius",
			"arguments": map[string]any{"instance_id": "i-1"},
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
