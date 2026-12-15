// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestTraceRepoToInfrastructureRouteResolution pins route resolution for the
// Wave 4 read-only tool trace_repo_to_infrastructure (eshu-hq/eshu#12222):
// path escaping of repo_id, optional filter forwarding, skipping nil and
// empty/whitespace-only optional filters (matching setVerbatimQueryArg in
// routes_cloud_inventory.go), verbatim forwarding of present non-empty scalar
// and wrong-typed/non-integral values, dropping undeclared keys, and
// structured refusal when repo_id is missing or empty.
func TestTraceRepoToInfrastructureRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name:      "repo_id only with URL path escaping",
			args:      map[string]any{"repo_id": "org/payments-api"},
			wantPath:  "/api/v0/repositories/org%2Fpayments-api/deployed-infrastructure",
			wantQuery: map[string]string{},
		},
		{
			name: "skips nil, empty, and whitespace-only optional filters",
			args: map[string]any{
				"repo_id":       "repo-1",
				"provider":      nil,
				"account_id":    "",
				"region":        "   ",
				"resource_type": nil,
				"environment":   "",
				"include_dns":   nil,
				"limit":         nil,
				"cursor":        nil,
			},
			wantPath:  "/api/v0/repositories/repo-1/deployed-infrastructure",
			wantQuery: map[string]string{},
		},
		{
			name: "all filters including include_dns false and ignores unknown keys",
			args: map[string]any{
				"repo_id":       "repo-1",
				"provider":      "aws",
				"account_id":    "123456789012",
				"region":        "us-east-1",
				"resource_type": "aws_lb",
				"environment":   "prod",
				"include_dns":   false,
				"limit":         float64(25),
				"cursor":        "opaque-token",
				"unknown_extra": "must-not-forward",
			},
			wantPath: "/api/v0/repositories/repo-1/deployed-infrastructure",
			wantQuery: map[string]string{
				"provider":      "aws",
				"account_id":    "123456789012",
				"region":        "us-east-1",
				"resource_type": "aws_lb",
				"environment":   "prod",
				"include_dns":   "false",
				"limit":         "25",
				"cursor":        "opaque-token",
			},
		},
		{
			name: "forwards wrong-typed, non-integral, and non-scalar args verbatim while skipping nil and empty strings",
			args: map[string]any{
				"repo_id":       "repo-1",
				"limit":         12.5,
				"include_dns":   "not-a-bool",
				"provider":      float64(42),
				"account_id":    int64(99),
				"region":        float32(1.25),
				"resource_type": []string{"aws_lb"},
				"environment":   nil,
				"cursor":        "",
			},
			wantPath: "/api/v0/repositories/repo-1/deployed-infrastructure",
			wantQuery: map[string]string{
				"limit":         "12.5",
				"include_dns":   "not-a-bool",
				"provider":      "42",
				"account_id":    "99",
				"region":        "1.25",
				"resource_type": "[aws_lb]",
			},
		},
		{
			name: "forwards zero int, NaN, Inf, and unmarshalable slice verbatim",
			args: map[string]any{
				"repo_id":     "repo-1",
				"limit":       0,
				"provider":    math.NaN(),
				"region":      math.Inf(1),
				"environment": []float64{math.NaN()},
				"include_dns": true,
			},
			wantPath: "/api/v0/repositories/repo-1/deployed-infrastructure",
			wantQuery: map[string]string{
				"limit":       "0",
				"provider":    "NaN",
				"region":      "+Inf",
				"environment": "[NaN]",
				"include_dns": "true",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute("trace_repo_to_infrastructure", tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(trace_repo_to_infrastructure) error = %v, want nil", err)
			}
			if route.Method != "GET" {
				t.Errorf("Method = %q, want GET", route.Method)
			}
			if route.Path != tc.wantPath {
				t.Errorf("Path = %q, want %q", route.Path, tc.wantPath)
			}
			if route.Body != nil {
				t.Errorf("Body = %#v, want nil", route.Body)
			}
			if !reflect.DeepEqual(route.Query, tc.wantQuery) {
				t.Errorf("Query = %#v, want %#v", route.Query, tc.wantQuery)
			}
		})
	}

	t.Run("missing repo_id refused with MissingSelectorError", func(t *testing.T) {
		t.Parallel()

		_, err := ResolveRoute("trace_repo_to_infrastructure", map[string]any{"provider": "aws"})
		if err == nil {
			t.Fatal("ResolveRoute(missing repo_id) error = nil, want MissingSelectorError")
		}
		var missing *routecontract.MissingSelectorError
		if !errors.As(err, &missing) {
			t.Fatalf("error = %T (%v), want *routecontract.MissingSelectorError", err, err)
		}
		if missing.Tool != "trace_repo_to_infrastructure" || !reflect.DeepEqual(missing.Fields, []string{"repo_id"}) {
			t.Errorf("MissingSelectorError = %+v, want tool=trace_repo_to_infrastructure fields=[repo_id]", missing)
		}
	})
}

// TestTraceRepoToInfrastructureDispatchToCore proves trace_repo_to_infrastructure
// dispatches over HTTP GET with caller Authorization preserved, URL-escaped
// repo_id, query params verbatim, and passes through upstream 200, 400, and 404
// responses.
func TestTraceRepoToInfrastructureDispatchToCore(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 200,
			body:   `{"data":{"repository":{"id":"org/payments-api"},"items":[{"kind":"cloud_resource","resource_type":"aws_lb"}],"count":1,"limit":25,"truncated":false},"truth":null,"error":null}`,
		}
		result, err := dispatchAgainstStub(t, stub, "trace_repo_to_infrastructure", map[string]any{
			"repo_id":     "org/payments-api",
			"provider":    "aws",
			"include_dns": false,
			"limit":       25,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(trace_repo_to_infrastructure) error = %v, want nil", err)
		}
		if result.IsError {
			t.Errorf("Dispatch(trace_repo_to_infrastructure) IsError = true, want false")
		}
		if stub.seenMethod != "GET" {
			t.Errorf("method = %q, want GET", stub.seenMethod)
		}
		if stub.seenEscapedPath != "/api/v0/repositories/org%2Fpayments-api/deployed-infrastructure" {
			t.Errorf("escaped path = %q, want /api/v0/repositories/org%%2Fpayments-api/deployed-infrastructure", stub.seenEscapedPath)
		}
		if stub.seenQuery != "include_dns=false&limit=25&provider=aws" {
			t.Errorf("query = %q, want include_dns=false&limit=25&provider=aws", stub.seenQuery)
		}
		if stub.seenAuth != "Bearer [REDACTED]" {
			t.Errorf("Authorization = %q, want caller credential verbatim", stub.seenAuth)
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
		rendered := RenderToolResult("trace_repo_to_infrastructure", result)
		if rendered.IsError || rendered.StructuredContent == nil {
			t.Errorf("RenderToolResult = %+v, want non-error with structuredContent", rendered)
		}
	})

	t.Run("upstream_400", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 400,
			body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"limit must be an integer between 1 and 200"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "trace_repo_to_infrastructure", map[string]any{
			"repo_id":     "repo-1",
			"limit":       12.5,
			"include_dns": "not-a-bool",
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(trace_repo_to_infrastructure) error = %v, want nil", err)
		}
		if !result.IsError {
			t.Fatal("IsError = false on HTTP 400, want true")
		}
		if stub.seenQuery != "include_dns=not-a-bool&limit=12.5" {
			t.Errorf("query = %q, want include_dns=not-a-bool&limit=12.5 forwarded verbatim", stub.seenQuery)
		}
		if result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatal("Envelope.Error = nil on HTTP 400, want upstream error envelope")
		}
		if !strings.Contains(result.Envelope.Error.Message, "limit must be an integer between 1 and 200") {
			t.Errorf("Envelope.Error.Message = %q, want upstream 400 message passed through", result.Envelope.Error.Message)
		}
		rendered := RenderToolResult("trace_repo_to_infrastructure", result)
		if !rendered.IsError || len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "limit must be an integer between 1 and 200") {
			t.Errorf("rendered error = %+v, want upstream 400 text passed through", rendered)
		}
	})

	t.Run("upstream_404", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 404,
			body:   `{"data":null,"truth":null,"error":{"code":"not_found","message":"repository not found"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "trace_repo_to_infrastructure", map[string]any{
			"repo_id": "missing-repo",
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(trace_repo_to_infrastructure) error = %v, want nil", err)
		}
		if !result.IsError {
			t.Fatal("IsError = false on HTTP 404, want true")
		}
		if stub.seenPath != "/api/v0/repositories/missing-repo/deployed-infrastructure" {
			t.Errorf("path = %q, want /api/v0/repositories/missing-repo/deployed-infrastructure", stub.seenPath)
		}
		if result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatal("Envelope.Error = nil on HTTP 404, want upstream error envelope")
		}
		if !strings.Contains(result.Envelope.Error.Message, "repository not found") {
			t.Errorf("Envelope.Error.Message = %q, want upstream 404 message passed through", result.Envelope.Error.Message)
		}
		rendered := RenderToolResult("trace_repo_to_infrastructure", result)
		if !rendered.IsError || len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "repository not found") {
			t.Errorf("rendered error = %+v, want upstream 404 text passed through", rendered)
		}
	})
}

// TestTraceRepoToInfrastructureRouteForwardedKeysDeclaredInSchema binds the
// live dispatcher filter key list and resolved GET query map directly to the
// served tool schema so adding any undeclared forwarded key or omitting a
// schema property in routes_repositories.go fails.
func TestTraceRepoToInfrastructureRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	const tool = "trace_repo_to_infrastructure"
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

	args := map[string]any{"repo_id": "probe-repo"}
	for _, key := range deployedInfrastructureFilterKeys {
		if _, declared := props[key]; !declared {
			t.Errorf("%s dispatcher forwards undeclared filter key %q", tool, key)
		}
		args[key] = "probe-" + key
	}

	route, err := ResolveRoute(tool, args)
	if err != nil {
		t.Fatalf("ResolveRoute(%s) error = %v, want nil", tool, err)
	}
	for qk := range route.Query {
		if _, declared := props[qk]; !declared {
			t.Errorf("%s ResolveRoute emitted undeclared query key %q", tool, qk)
		}
	}
	for pk := range props {
		if pk == "fields" {
			continue
		}
		if pk == "repo_id" {
			if !strings.Contains(route.Path, "/probe-repo/") {
				t.Errorf("%s ResolveRoute path %q did not embed repo_id", tool, route.Path)
			}
			continue
		}
		if _, emitted := route.Query[pk]; !emitted {
			t.Errorf("%s schema declares property %q that ResolveRoute did not emit", tool, pk)
		}
	}
}
