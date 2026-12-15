// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	deployconfigtools "github.com/eshu-hq/eshu-mcp/internal/dispatch/deploy/config"
)

// TestDeploymentConfigInventoryRouteResolution pins route resolution for
// list_deployment_config_inventory (eshu-hq/eshu#12308): POST to
// /api/v0/deployment-config/query forwarding all provided arguments untouched so
// the strict HTTP handler validates filters.
func TestDeploymentConfigInventoryRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     map[string]any
		wantBody map[string]any
	}{
		{
			name:     "empty arguments yields empty body",
			args:     map[string]any{},
			wantBody: map[string]any{},
		},
		{
			name: "all filters forwarded verbatim",
			args: map[string]any{
				"repo_id":      "repository:payments",
				"service_id":   "service:orders",
				"service_name": "orders",
				"config_kind":  "datasource",
				"provider":     "vault",
				"jndi_name":    "jdbc/OrdersDS",
				"host":         "db.internal",
				"limit":        25,
				"cursor":       "opaque-cursor-1",
			},
			wantBody: map[string]any{
				"repo_id":      "repository:payments",
				"service_id":   "service:orders",
				"service_name": "orders",
				"config_kind":  "datasource",
				"provider":     "vault",
				"jndi_name":    "jdbc/OrdersDS",
				"host":         "db.internal",
				"limit":        25,
				"cursor":       "opaque-cursor-1",
			},
		},
		{
			name: "unknown and wrong-typed args forwarded untouched for strict handler rejection",
			args: map[string]any{
				"limit":       "not-an-int",
				"config_kind": "unknown_kind",
				"extra_field": true,
			},
			wantBody: map[string]any{
				"limit":       "not-an-int",
				"config_kind": "unknown_kind",
				"extra_field": true,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute("list_deployment_config_inventory", tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(list_deployment_config_inventory) error = %v, want nil", err)
			}
			if route.Method != "POST" {
				t.Errorf("Method = %q, want POST", route.Method)
			}
			if route.Path != "/api/v0/deployment-config/query" {
				t.Errorf("Path = %q, want /api/v0/deployment-config/query", route.Path)
			}
			if len(route.Query) != 0 {
				t.Errorf("Query = %#v, want empty", route.Query)
			}
			body, ok := route.Body.(map[string]any)
			if !ok {
				t.Fatalf("Body = %T, want map[string]any", route.Body)
			}
			if !reflect.DeepEqual(body, tc.wantBody) {
				t.Errorf("Body = %#v, want %#v", body, tc.wantBody)
			}
		})
	}
}

// TestDeploymentConfigInventoryDispatchToCore proves
// list_deployment_config_inventory dispatches over HTTP POST with JSON body,
// caller Authorization preserved, and passes through upstream 200 and 400
// envelopes verbatim.
func TestDeploymentConfigInventoryDispatchToCore(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 200,
			body:   `{"data":{"items":[{"config_kind":"datasource","jndi_name":"jdbc/OrdersDS"}],"count":1,"limit":25,"truncated":false},"truth":null,"error":null}`,
		}
		result, err := dispatchAgainstStub(t, stub, "list_deployment_config_inventory", map[string]any{
			"service_name": "orders",
			"config_kind":  "datasource",
			"limit":        25,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(list_deployment_config_inventory) error = %v, want nil", err)
		}
		if result.IsError {
			t.Errorf("Dispatch(list_deployment_config_inventory) IsError = true, want false")
		}
		if stub.seenMethod != "POST" {
			t.Errorf("method = %q, want POST", stub.seenMethod)
		}
		if stub.seenPath != "/api/v0/deployment-config/query" {
			t.Errorf("path = %q, want /api/v0/deployment-config/query", stub.seenPath)
		}
		if stub.seenCT != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", stub.seenCT)
		}
		if stub.seenAuth != "Bearer [REDACTED]" {
			t.Errorf("Authorization = %q, want caller credential verbatim", stub.seenAuth)
		}
		var sent map[string]any
		if err := json.Unmarshal([]byte(stub.seenBody), &sent); err != nil {
			t.Fatalf("unmarshal sent body: %v (raw=%q)", err, stub.seenBody)
		}
		wantSent := map[string]any{"service_name": "orders", "config_kind": "datasource", "limit": float64(25)}
		if !reflect.DeepEqual(sent, wantSent) {
			t.Errorf("sent body = %#v, want %#v", sent, wantSent)
		}
		if result.Envelope == nil {
			t.Fatal("Envelope = nil, want parsed response envelope")
		}
		data, ok := result.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("Envelope.Data = %T, want map[string]any", result.Envelope.Data)
		}
		if _, ok := data["items"]; !ok {
			t.Errorf("Envelope.Data = %v, want upstream key \"items\"", data)
		}
		rendered := RenderToolResult("list_deployment_config_inventory", result)
		if rendered.IsError || rendered.StructuredContent == nil {
			t.Errorf("RenderToolResult = %+v, want non-error with structuredContent", rendered)
		}
	})

	t.Run("upstream_400", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 400,
			body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"config_kind must be one of datasource, jndi_resource, servlet_declaration, secret_reference"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "list_deployment_config_inventory", map[string]any{
			"config_kind": "bad_kind",
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(list_deployment_config_inventory) error = %v, want nil", err)
		}
		if !result.IsError {
			t.Fatal("IsError = false on HTTP 400, want true")
		}
		if result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatal("Envelope.Error = nil on HTTP 400, want upstream error envelope")
		}
		if !strings.Contains(result.Envelope.Error.Message, "config_kind must be one of") {
			t.Errorf("Envelope.Error.Message = %q, want upstream 400 message passed through", result.Envelope.Error.Message)
		}
		rendered := RenderToolResult("list_deployment_config_inventory", result)
		if !rendered.IsError || len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "config_kind must be one of") {
			t.Errorf("rendered error = %+v, want upstream 400 text passed through", rendered)
		}
	})
}

// TestDeploymentConfigInventoryRouteForwardedKeysDeclaredInSchema binds the
// live deploy/config filter key list and resolved POST body directly to the
// served tool schema so adding any undeclared forwarded key or omitting a
// schema property fails.
func TestDeploymentConfigInventoryRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	const tool = deployconfigtools.ToolName
	def, ok := registry.Definition(tool)
	if !ok {
		t.Fatalf("registry.Definition(%s) missing", tool)
	}
	schema, ok := def.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("InputSchema for %s is %T, want map[string]any", tool, def.InputSchema)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("InputSchema properties for %s is %T, want map[string]any", tool, schema["properties"])
	}

	args := make(map[string]any, len(deployconfigtools.FilterKeys))
	for _, key := range deployconfigtools.FilterKeys {
		if _, declared := props[key]; !declared {
			t.Errorf("%s dispatcher declares undeclared filter key %q", tool, key)
		}
		args[key] = "probe-" + key
	}

	route, err := ResolveRoute(tool, args)
	if err != nil {
		t.Fatalf("ResolveRoute(%s) error = %v, want nil", tool, err)
	}
	body, ok := route.Body.(map[string]any)
	if !ok {
		t.Fatalf("ResolveRoute(%s).Body = %T, want map[string]any", tool, route.Body)
	}
	for bk := range body {
		if _, declared := props[bk]; !declared {
			t.Errorf("%s ResolveRoute emitted undeclared body key %q", tool, bk)
		}
	}
	for pk := range props {
		if pk == "fields" {
			continue
		}
		if _, emitted := body[pk]; !emitted {
			t.Errorf("%s schema declares property %q that ResolveRoute did not emit", tool, pk)
		}
	}
}
