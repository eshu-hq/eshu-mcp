// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// TestEcosystemDependencyGraphRouteResolution pins route resolution for
// get_ecosystem_dependency_graph (eshu-hq/eshu#12675, #12697): GET path,
// optional scope/limit/cursor forwarding, comma-joining match string arrays
// when non-empty, explicit include_summaries and include_edges true/false
// forwarding, skipping nil/empty optional values, and fail-closed rejection on
// wrong-typed or non-string match elements.
func TestEcosystemDependencyGraphRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      map[string]any
		wantQuery map[string]string
	}{
		{
			name:      "empty_args_uses_server_defaults",
			args:      map[string]any{},
			wantQuery: map[string]string{},
		},
		{
			name: "scope_match_include_summaries_false_include_edges_false_limit_and_cursor",
			args: map[string]any{
				"scope":             "platform",
				"match":             []any{"terraform-stack-*", "api-node-*"},
				"include_summaries": false,
				"include_edges":     false,
				"limit":             150,
				"cursor":            "  eyJuYW1lIjoib3JkZXJzLWFwaSJ9  ",
			},
			wantQuery: map[string]string{
				"scope":             "platform",
				"match":             "terraform-stack-*,api-node-*",
				"include_summaries": "false",
				"include_edges":     "false",
				"limit":             "150",
				"cursor":            "eyJuYW1lIjoib3JkZXJzLWFwaSJ9",
			},
		},
		{
			name: "match_string_slice_float_limit_and_include_flags_true",
			args: map[string]any{
				"scope":             "all",
				"match":             []string{"  svc-* ", "lib-*"},
				"include_summaries": true,
				"include_edges":     true,
				"limit":             float64(200),
			},
			wantQuery: map[string]string{
				"scope":             "all",
				"match":             "svc-*,lib-*",
				"include_summaries": "true",
				"include_edges":     "true",
				"limit":             "200",
			},
		},
		{
			name: "skips_nil_empty_match_whitespace_scope_cursor_and_unknown_keys",
			args: map[string]any{
				"scope":             "   ",
				"cursor":            " \t ",
				"limit":             nil,
				"match":             []any{},
				"include_summaries": nil,
				"include_edges":     nil,
				"unknown_extra":     "must-not-forward",
			},
			wantQuery: map[string]string{},
		},
		{
			name: "skips_nil_match_and_empty_string_slice",
			args: map[string]any{
				"match": []string{},
			},
			wantQuery: map[string]string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute("get_ecosystem_dependency_graph", tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(get_ecosystem_dependency_graph) error = %v, want nil", err)
			}
			if route.Method != "GET" {
				t.Errorf("Method = %q, want GET", route.Method)
			}
			if route.Path != "/api/v0/ecosystem/dependency-graph" {
				t.Errorf("Path = %q, want /api/v0/ecosystem/dependency-graph", route.Path)
			}
			if route.Body != nil {
				t.Errorf("Body = %#v, want nil", route.Body)
			}
			if !reflect.DeepEqual(route.Query, tc.wantQuery) {
				t.Errorf("Query = %#v, want %#v", route.Query, tc.wantQuery)
			}
		})
	}

	badMatchCases := []struct {
		name string
		val  any
	}{
		{name: "non_string_element_int", val: []any{"svc-*", 42}},
		{name: "non_string_element_nil", val: []any{"svc-*", nil}},
		{name: "empty_element_any", val: []any{"svc-*", "   "}},
		{name: "empty_element_string_slice", val: []string{""}},
		{name: "wrong_top_level_type_string", val: "svc-*"},
		{name: "wrong_top_level_type_int", val: 123},
	}
	for _, tc := range badMatchCases {
		t.Run("rejects_"+tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := ResolveRoute("get_ecosystem_dependency_graph", map[string]any{"match": tc.val})
			if err == nil {
				t.Fatalf("ResolveRoute(match=%#v) error = nil, want fail-closed error", tc.val)
			}
		})
	}
}

// TestEcosystemDependencyGraphDispatchAndSummary proves HTTP GET dispatch
// preserves caller Authorization, forwards query params, passes through
// 200/400/503 envelopes, and renders a bounded summary with org, scope,
// total_repos, returned repo count, edge count, and truncation marker.
func TestEcosystemDependencyGraphDispatchAndSummary(t *testing.T) {
	t.Parallel()

	t.Run("ok_with_scope_match_summaries_and_truncation", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 200,
			body: `{
				"data": {
					"org": "acme",
					"generated_at": "2026-12-12T15:00:00Z",
					"scope": "platform",
					"total_repos": 2,
					"truncated": true,
					"repositories": [
						{
							"name": "platform-infra",
							"repo_slug": "acme/platform-infra",
							"file_count": 48,
							"entity_count": 120,
							"languages": ["hcl", "yaml"],
							"entity_types": ["TerraformResource", "K8sDeployment"],
							"dependencies": ["shared-modules", "xrd-network"],
							"edges": [
								{"target": "shared-modules", "verb": "USES_MODULE", "source_tool": "terraform"},
								{"target": "xrd-network", "verb": "SATISFIED_BY", "source_tool": "crossplane"}
							]
						},
						{
							"name": "orders-api",
							"repo_slug": "acme/orders-api",
							"file_count": 30,
							"entity_count": 85,
							"languages": ["go"],
							"entity_types": ["Function"],
							"dependencies": ["platform-infra"],
							"edges": [
								{"target": "platform-infra", "verb": "DEPLOYS_FROM", "source_tool": "argocd"}
							]
						}
					]
				},
				"truth": {"level": "partial", "freshness": {"state": "fresh"}, "capability": "platform_impact.context_overview"},
				"error": null
			}`,
		}
		result, err := dispatchAgainstStub(t, stub, "get_ecosystem_dependency_graph", map[string]any{
			"scope":             "platform",
			"match":             []any{"platform-*", "orders-*"},
			"include_summaries": false,
			"include_edges":     false,
			"limit":             2,
			"cursor":            "cur-1",
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(get_ecosystem_dependency_graph) error = %v, want nil", err)
		}
		if result.IsError {
			t.Fatal("Dispatch(get_ecosystem_dependency_graph) IsError = true, want false")
		}
		if stub.seenMethod != "GET" {
			t.Errorf("method = %q, want GET", stub.seenMethod)
		}
		if stub.seenPath != "/api/v0/ecosystem/dependency-graph" {
			t.Errorf("path = %q, want /api/v0/ecosystem/dependency-graph", stub.seenPath)
		}
		if stub.seenAuth != "Bearer [REDACTED]" {
			t.Errorf("Authorization = %q, want caller credential verbatim", stub.seenAuth)
		}
		for _, wantParam := range []string{
			"cursor=cur-1",
			"include_edges=false",
			"include_summaries=false",
			"limit=2",
			"match=platform-%2A%2Corders-%2A",
			"scope=platform",
		} {
			if !strings.Contains(stub.seenQuery, wantParam) {
				t.Errorf("query = %q, want substring %q", stub.seenQuery, wantParam)
			}
		}

		rendered := RenderToolResult("get_ecosystem_dependency_graph", result)
		if rendered.IsError || rendered.StructuredContent == nil || len(rendered.Content) == 0 {
			t.Fatalf("RenderToolResult = %+v, want non-error with content and structuredContent", rendered)
		}
		summary := rendered.Content[0].Text
		if len(summary) > maxSummaryLength {
			t.Errorf("summary length = %d, want <= %d", len(summary), maxSummaryLength)
		}
		for _, want := range []string{
			"partial/fresh",
			"acme",
			"scope: platform",
			"2/2 repo(s)",
			"3 edge(s)",
			"truncated",
		} {
			if !strings.Contains(summary, want) {
				t.Errorf("summary = %q, want substring %q", summary, want)
			}
		}
	})

	t.Run("upstream_400_invalid_match_glob", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 400,
			body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"invalid match pattern \"[bad\""}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "get_ecosystem_dependency_graph", map[string]any{
			"match": []any{"[bad"},
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(400) error = %v, want nil", err)
		}
		if !result.IsError || result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatalf("Dispatch(400) = %+v, want structured error envelope", result)
		}
		if !strings.Contains(result.Envelope.Error.Message, "invalid match pattern") {
			t.Errorf("error message = %q, want 400 message passed through", result.Envelope.Error.Message)
		}
	})

	t.Run("upstream_503_graph_unavailable", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 503,
			body:   `{"data":null,"truth":null,"error":{"code":"backend_unavailable","message":"ecosystem dependency graph read failed"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "get_ecosystem_dependency_graph", map[string]any{}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(503) error = %v, want nil", err)
		}
		if !result.IsError || result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatalf("Dispatch(503) = %+v, want structured error envelope", result)
		}
	})
}

func TestSummarizeEcosystemDependencyGraphEdgeCases(t *testing.T) {
	t.Parallel()

	if got := summarizeEcosystemDependencyGraph(nil); got != "" {
		t.Errorf("summarizeEcosystemDependencyGraph(nil) = %q, want empty", got)
	}
	if got := summarizeEcosystemDependencyGraph(map[string]any{}); got != "" {
		t.Errorf("summarizeEcosystemDependencyGraph({}) = %q, want empty", got)
	}

	emptyGraph := summarizeEcosystemDependencyGraph(map[string]any{
		"org":          "",
		"scope":        "connected",
		"total_repos":  float64(0),
		"truncated":    false,
		"repositories": []any{},
	})
	for _, want := range []string{"scope: connected", "0/0 repo(s)", "0 edge(s)"} {
		if !strings.Contains(emptyGraph, want) {
			t.Errorf("empty graph summary = %q, want substring %q", emptyGraph, want)
		}
	}
	if strings.Contains(emptyGraph, "truncated") {
		t.Errorf("non-truncated summary = %q, must not mention truncated", emptyGraph)
	}

	orgOnly := summarizeEcosystemDependencyGraph(map[string]any{
		"org":         "acme",
		"total_repos": float64(5),
		"repositories": []map[string]any{
			{"name": "a", "edges": []any{map[string]any{"target": "b"}}},
			{"name": "b", "edges": []any{}},
		},
	})
	for _, want := range []string{"(acme)", "2/5 repo(s)", "1 edge(s)"} {
		if !strings.Contains(orgOnly, want) {
			t.Errorf("org-only summary = %q, want substring %q", orgOnly, want)
		}
	}

	minimal := summarizeEcosystemDependencyGraph(map[string]any{
		"total_repos": float64(1),
	})
	if !strings.Contains(minimal, "ecosystem dependency graph; 0/1 repo(s); 0 edge(s)") {
		t.Errorf("minimal summary = %q, want fallback header with counts", minimal)
	}

	paginatedCompact := summarizeEcosystemDependencyGraph(map[string]any{
		"org":         "acme",
		"scope":       "all",
		"total_count": float64(508),
		"total_repos": float64(508),
		"has_more":    true,
		"truncated":   true,
		"next_cursor": "eyJuYW1lIjoicmVwby0yMDAifQ",
		"repositories": []any{
			map[string]any{"name": "repo-1", "dependencies": []any{"dep-a", "dep-b"}},
			map[string]any{"name": "repo-2", "dependencies": []any{"dep-c"}},
		},
	})
	for _, want := range []string{
		"scope: all",
		"2/508 repo(s)",
		"3 dep(s)",
		"truncated",
		"next_cursor",
	} {
		if !strings.Contains(paginatedCompact, want) {
			t.Errorf("paginated compact summary = %q, want substring %q", paginatedCompact, want)
		}
	}
}

// TestEcosystemDependencyGraphRouteForwardedKeysDeclaredInSchema binds the
// live dispatcher route resolution directly to the served tool schema.
func TestEcosystemDependencyGraphRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	const tool = "get_ecosystem_dependency_graph"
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

	route, err := ResolveRoute(tool, map[string]any{
		"scope":             "connected",
		"match":             []any{"terraform-stack-*", "api-node-*"},
		"include_summaries": false,
		"include_edges":     false,
		"limit":             100,
		"cursor":            "cur-1",
		"org":               "eshu-hq",
		"include_stubs":     true,
		"verbs":             []any{"DEPENDS_ON", "SATISFIED_BY"},
		"exclude_tools":     []any{"kustomize", "helm"},
	})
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
		if _, emitted := route.Query[pk]; !emitted {
			t.Errorf("%s schema declares property %q that ResolveRoute did not emit", tool, pk)
		}
	}
}
