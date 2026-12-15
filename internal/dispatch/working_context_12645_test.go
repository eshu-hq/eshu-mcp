// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestRepoWorkingContextRouteResolution pins route resolution for
// get_repo_working_context (eshu-hq/eshu#12645): URL path escaping of repo_id,
// optional environment forwarding, skipping nil/empty/whitespace environment,
// dropping undeclared keys, and structured MissingSelectorError refusal when
// repo_id is absent or empty.
func TestRepoWorkingContextRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name:      "repo_id only with URL path escaping",
			args:      map[string]any{"repo_id": "acme/orders-api"},
			wantPath:  "/api/v0/repositories/acme%2Forders-api/working-context",
			wantQuery: map[string]string{},
		},
		{
			name: "with canonical environment filter",
			args: map[string]any{
				"repo_id":     "repo-hub",
				"environment": "production",
			},
			wantPath:  "/api/v0/repositories/repo-hub/working-context",
			wantQuery: map[string]string{"environment": "production"},
		},
		{
			name: "skips nil, empty, and whitespace-only environment and ignores unknown keys",
			args: map[string]any{
				"repo_id":       "repo-hub",
				"environment":   "   ",
				"unknown_extra": "must-not-forward",
			},
			wantPath:  "/api/v0/repositories/repo-hub/working-context",
			wantQuery: map[string]string{},
		},
		{
			name: "skips nil environment",
			args: map[string]any{
				"repo_id":     "repo-hub",
				"environment": nil,
			},
			wantPath:  "/api/v0/repositories/repo-hub/working-context",
			wantQuery: map[string]string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute("get_repo_working_context", tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(get_repo_working_context) error = %v, want nil", err)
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

	for _, name := range []string{"missing", "empty"} {
		t.Run("refuses_"+name+"_repo_id", func(t *testing.T) {
			t.Parallel()

			args := map[string]any{"environment": "prod"}
			if name == "empty" {
				args["repo_id"] = ""
			}
			_, err := ResolveRoute("get_repo_working_context", args)
			if err == nil {
				t.Fatal("ResolveRoute(missing/empty repo_id) error = nil, want MissingSelectorError")
			}
			var missing *routecontract.MissingSelectorError
			if !errors.As(err, &missing) {
				t.Fatalf("error = %T (%v), want *routecontract.MissingSelectorError", err, err)
			}
			if missing.Tool != "get_repo_working_context" || !reflect.DeepEqual(missing.Fields, []string{"repo_id"}) {
				t.Errorf("MissingSelectorError = %+v, want tool=get_repo_working_context fields=[repo_id]", missing)
			}
		})
	}
}

// TestRepoWorkingContextDispatchAndSummary proves get_repo_working_context
// dispatches over HTTP GET with caller Authorization preserved, forwards
// ?environment=, passes through 200/400/404/503 envelopes, and renders a
// compact bounded text summary.
func TestRepoWorkingContextDispatchAndSummary(t *testing.T) {
	t.Parallel()

	t.Run("ok_with_environment_and_truncation_signals", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 200,
			body: `{
				"data": {
					"repo": {"id": "repo-hub-1", "name": "platform-hub", "repo_slug": "acme/platform-hub"},
					"filters": {"environment": "prod"},
					"gitops_controllers": {"total": 12, "total_exact": true, "cap": 10, "truncated": true, "items": []},
					"platform_providers": {"total": 4, "total_exact": true, "cap": 10, "truncated": false, "items": []},
					"ci_cd_dependencies": {"total": 6, "total_exact": true, "cap": 10, "truncated": false, "items": []},
					"package_and_tf_deps": {"total": 18, "total_exact": false, "cap": 10, "truncated": true, "items": []},
					"other_relationships_count": 3,
					"environments": {"total": 1, "cap": 10, "truncated": false, "items": [{"name": "prod", "workload_count": 5, "instance_count": 12, "evidence_count": 8}]},
					"reverse_dependents_count": 140,
					"reverse_dependents_sample": [{"id": "repo-a", "name": "service-a"}],
					"risk_tier": "critical",
					"risk_signals": {"reverse_dependents": 140, "gitops_targets": 12, "platform_consumers": 4, "environments": 5},
					"budget": {"max_bytes": 10240, "relationship_scan_limit": 2000, "relationship_scan_truncated": true, "byte_budget_trimmed": true, "strings_truncated": false}
				},
				"truth": {"level": "authoritative", "freshness": {"state": "fresh"}, "capability": "platform_impact.context_overview"},
				"error": null
			}`,
		}
		result, err := dispatchAgainstStub(t, stub, "get_repo_working_context", map[string]any{
			"repo_id":     "acme/platform-hub",
			"environment": "production",
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(get_repo_working_context) error = %v, want nil", err)
		}
		if result.IsError {
			t.Fatal("Dispatch(get_repo_working_context) IsError = true, want false")
		}
		if stub.seenMethod != "GET" {
			t.Errorf("method = %q, want GET", stub.seenMethod)
		}
		if stub.seenEscapedPath != "/api/v0/repositories/acme%2Fplatform-hub/working-context" {
			t.Errorf("escaped path = %q, want /api/v0/repositories/acme%%2Fplatform-hub/working-context", stub.seenEscapedPath)
		}
		if stub.seenQuery != "environment=production" {
			t.Errorf("query = %q, want environment=production", stub.seenQuery)
		}
		if stub.seenAuth != "Bearer [REDACTED]" {
			t.Errorf("Authorization = %q, want caller credential verbatim", stub.seenAuth)
		}

		rendered := RenderToolResult("get_repo_working_context", result)
		if rendered.IsError || rendered.StructuredContent == nil || len(rendered.Content) == 0 {
			t.Fatalf("RenderToolResult = %+v, want non-error with content and structuredContent", rendered)
		}
		summary := rendered.Content[0].Text
		if len(summary) > maxSummaryLength {
			t.Errorf("summary length = %d, want <= %d", len(summary), maxSummaryLength)
		}
		for _, want := range []string{
			"authoritative/fresh",
			"platform-hub (risk: critical)",
			"reverse_dependents 140",
			"gitops 12, platform 4, ci_cd 6, pkg_tf 18",
			"other 3",
			"envs 1 (filter: prod)",
			"scan_truncated",
			"budget_trimmed",
			"sections_capped",
		} {
			if !strings.Contains(summary, want) {
				t.Errorf("summary = %q, want substring %q", summary, want)
			}
		}
	})

	t.Run("upstream_400_invalid_environment", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 400,
			body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"environment must be at most 128 characters"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "get_repo_working_context", map[string]any{
			"repo_id":     "repo-1",
			"environment": strings.Repeat("a", 129),
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(400) error = %v, want nil", err)
		}
		if !result.IsError || result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatalf("Dispatch(400) = %+v, want structured error envelope", result)
		}
		if !strings.Contains(result.Envelope.Error.Message, "at most 128 characters") {
			t.Errorf("error message = %q, want 400 message passed through", result.Envelope.Error.Message)
		}
	})

	t.Run("upstream_404_not_found", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 404,
			body:   `{"data":null,"truth":null,"error":{"code":"not_found","message":"repository not found"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "get_repo_working_context", map[string]any{
			"repo_id": "missing-repo",
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(404) error = %v, want nil", err)
		}
		if !result.IsError || result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatalf("Dispatch(404) = %+v, want structured error envelope", result)
		}
		if stub.seenPath != "/api/v0/repositories/missing-repo/working-context" {
			t.Errorf("path = %q, want /api/v0/repositories/missing-repo/working-context", stub.seenPath)
		}
	})
}

func TestSummarizeRepoWorkingContextEdgeCases(t *testing.T) {
	t.Parallel()

	if got := summarizeRepoWorkingContext(nil); got != "" {
		t.Errorf("summarizeRepoWorkingContext(nil) = %q, want empty", got)
	}
	if got := summarizeRepoWorkingContext(map[string]any{}); got != "" {
		t.Errorf("summarizeRepoWorkingContext({}) = %q, want empty", got)
	}

	slugFallback := summarizeRepoWorkingContext(map[string]any{
		"repo":                     map[string]any{"repo_slug": "acme/billing"},
		"risk_tier":                "low",
		"reverse_dependents_count": float64(2),
		"gitops_controllers":       map[string]any{"total": float64(1)},
		"platform_providers":       map[string]any{"total": float64(0)},
		"ci_cd_dependencies":       map[string]any{"total": float64(1)},
		"package_and_tf_deps":      map[string]any{"total": float64(3)},
		"environments":             map[string]any{"total": float64(2)},
	})
	if !strings.Contains(slugFallback, "acme/billing (risk: low)") {
		t.Errorf("slug fallback summary = %q, want acme/billing (risk: low)", slugFallback)
	}
	if strings.Contains(slugFallback, "other ") || strings.Contains(slugFallback, "truncated") {
		t.Errorf("clean low-risk summary = %q, must omit zero other/truncation notes", slugFallback)
	}

	idFallback := summarizeRepoWorkingContext(map[string]any{
		"repo":      map[string]any{"id": "repo-42"},
		"risk_tier": "medium",
	})
	if !strings.Contains(idFallback, "repo-42 (risk: medium)") {
		t.Errorf("id fallback summary = %q, want repo-42 (risk: medium)", idFallback)
	}

	defaultFallback := summarizeRepoWorkingContext(map[string]any{
		"risk_tier": "low",
	})
	if !strings.Contains(defaultFallback, "repository (risk: low)") {
		t.Errorf("default fallback summary = %q, want repository (risk: low)", defaultFallback)
	}
}

// TestRepoWorkingContextRouteForwardedKeysDeclaredInSchema binds the live
// dispatcher route resolution directly to the served tool schema.
func TestRepoWorkingContextRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	const tool = "get_repo_working_context"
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
		"repo_id":     "probe-repo",
		"environment": "prod",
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
