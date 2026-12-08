// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallDeploymentConfigInventoryValidAndInvalid proves routed call_tool
// accepts valid shapes for list_deployment_config_inventory (eshu-hq/eshu#12308),
// rejects invalid/undeclared arguments with mcp_router_invalid_arguments before
// dispatch under additionalProperties: false, and rejects undeclared call_tool
// wrapper keys.
func TestCallDeploymentConfigInventoryValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	validCases := []struct {
		name string
		args map[string]any
	}{
		{
			name: "empty args",
			args: map[string]any{},
		},
		{
			name: "all filters",
			args: map[string]any{
				"repo_id":      "repository:payments",
				"service_id":   "service:orders",
				"service_name": "orders",
				"config_kind":  "secret_reference",
				"provider":     "ansible_vault",
				"jndi_name":    "jdbc/OrdersDS",
				"host":         "db.internal",
				"limit":        50,
				"cursor":       "opaque-cursor",
			},
		},
		{
			name: "datasource kind",
			args: map[string]any{"config_kind": "datasource", "host": "postgres.prod"},
		},
		{
			name: "jndi_resource kind",
			args: map[string]any{"config_kind": "jndi_resource", "jndi_name": "java:comp/env/jdbc/AppDB"},
		},
		{
			name: "servlet_declaration kind",
			args: map[string]any{"config_kind": "servlet_declaration", "service_name": "gateway"},
		},
	}

	for _, tc := range validCases {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
				map[string]any{"name": "list_deployment_config_inventory", "arguments": tc.args})
			if !out.Dispatched {
				body, err := json.Marshal(out.Result.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structured content: %v", err)
				}
				t.Fatalf("Call(list_deployment_config_inventory) Dispatched = false, want true: %s", body)
			}
		})
	}

	invalidCases := []struct {
		name      string
		args      map[string]any
		wantField string
	}{
		{
			name:      "undeclared property rejected",
			args:      map[string]any{"service_name": "orders", "extra": "nope"},
			wantField: "extra",
		},
		{
			name:      "invalid config_kind enum",
			args:      map[string]any{"config_kind": "unknown_kind"},
			wantField: "config_kind",
		},
		{
			name:      "limit below minimum",
			args:      map[string]any{"limit": 0},
			wantField: "limit",
		},
		{
			name:      "limit above maximum",
			args:      map[string]any{"limit": 201},
			wantField: "limit",
		},
		{
			name:      "non-integer limit",
			args:      map[string]any{"limit": 12.5},
			wantField: "limit",
		},
		{
			name:      "non-string provider",
			args:      map[string]any{"provider": 42},
			wantField: "provider",
		},
	}

	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			text := invalidArgumentsBody(t, callMissingArgs(t, engine, "list_deployment_config_inventory", tc.args))
			if !strings.Contains(text, tc.wantField) {
				t.Errorf("Call(list_deployment_config_inventory) field errors lack %q: %s", tc.wantField, text)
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
			"name":      "list_deployment_config_inventory",
			"arguments": map[string]any{"service_name": "orders"},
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
