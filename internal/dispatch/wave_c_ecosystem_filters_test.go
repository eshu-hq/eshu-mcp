// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"strings"
	"testing"
)

// TestEcosystemDependencyGraphWaveCFiltersRouteResolution pins eshu-hq/eshu#12711
// query forwarding on GET /api/v0/ecosystem/dependency-graph: org and
// include_stubs forward verbatim when present and non-empty, verbs and
// exclude_tools comma-join non-empty []any and []string arrays, and empty,
// null, or absent values are omitted.
func TestEcosystemDependencyGraphWaveCFiltersRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      map[string]any
		wantQuery map[string]string
	}{
		{
			name:      "empty_args_omit_new_filters",
			args:      map[string]any{},
			wantQuery: map[string]string{},
		},
		{
			name: "org_include_stubs_verbs_and_exclude_tools",
			args: map[string]any{
				"org":           "eshu-hq",
				"include_stubs": true,
				"verbs":         []any{"DEPENDS_ON", "SATISFIED_BY"},
				"exclude_tools": []any{"kustomize", "helm"},
			},
			wantQuery: map[string]string{
				"org":           "eshu-hq",
				"include_stubs": "true",
				"verbs":         "DEPENDS_ON,SATISFIED_BY",
				"exclude_tools": "kustomize,helm",
			},
		},
		{
			name: "string_slices_trimmed_and_joined",
			args: map[string]any{
				"org":           "  acme  ",
				"include_stubs": false,
				"verbs":         []string{"  DEPLOYS_FROM ", "READS_CONFIG_FROM"},
				"exclude_tools": []string{"terraform"},
			},
			wantQuery: map[string]string{
				"org":           "acme",
				"include_stubs": "false",
				"verbs":         "DEPLOYS_FROM,READS_CONFIG_FROM",
				"exclude_tools": "terraform",
			},
		},
		{
			name: "empty_and_null_filters_omitted",
			args: map[string]any{
				"scope":         "connected",
				"org":           "   ",
				"include_stubs": nil,
				"verbs":         []any{},
				"exclude_tools": []string{},
			},
			wantQuery: map[string]string{"scope": "connected"},
		},
	}

	for _, tc := range cases {
		route, err := ResolveRoute("get_ecosystem_dependency_graph", tc.args)
		if err != nil {
			t.Fatalf("ResolveRoute(%s) error = %v, want nil", tc.name, err)
		}
		if route.Method != "GET" || route.Path != "/api/v0/ecosystem/dependency-graph" {
			t.Fatalf("ResolveRoute(%s) = %s %s, want GET /api/v0/ecosystem/dependency-graph", tc.name, route.Method, route.Path)
		}
		if len(route.Query) != len(tc.wantQuery) {
			t.Fatalf("ResolveRoute(%s) query = %v, want %v", tc.name, route.Query, tc.wantQuery)
		}
		for key, want := range tc.wantQuery {
			if route.Query[key] != want {
				t.Errorf("ResolveRoute(%s) query[%q] = %q, want %q", tc.name, key, route.Query[key], want)
			}
		}
	}
}

// TestEcosystemDependencyGraphWaveCFiltersRejectBadElements pins fail-closed
// rejection for wrong-typed or empty verbs/exclude_tools elements, matching
// the match-argument contract.
func TestEcosystemDependencyGraphWaveCFiltersRejectBadElements(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		args    map[string]any
		wantErr string
	}{
		{
			name:    "verbs_non_string_element",
			args:    map[string]any{"verbs": []any{"DEPENDS_ON", 42}},
			wantErr: "verbs[1] must be a string",
		},
		{
			name:    "verbs_empty_element",
			args:    map[string]any{"verbs": []any{"   "}},
			wantErr: "verbs[0] must not be empty",
		},
		{
			name:    "verbs_wrong_type",
			args:    map[string]any{"verbs": "DEPENDS_ON"},
			wantErr: "verbs must be an array of strings",
		},
		{
			name:    "exclude_tools_non_string_element",
			args:    map[string]any{"exclude_tools": []any{"helm", false}},
			wantErr: "exclude_tools[1] must be a string",
		},
		{
			name:    "exclude_tools_empty_element",
			args:    map[string]any{"exclude_tools": []string{""}},
			wantErr: "exclude_tools[0] must not be empty",
		},
	} {
		if _, err := ResolveRoute("get_ecosystem_dependency_graph", tc.args); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("ResolveRoute(%s) error = %v, want substring %q", tc.name, err, tc.wantErr)
		}
	}
}

// TestEcosystemDependencyGraphSummarySurfacesEdgesTruncated pins eshu-hq/eshu#12711
// summary coverage: edges_truncated appears only when the response carries it
// as true, distinguishing a capped edge set from an ordinary has_more page.
func TestEcosystemDependencyGraphSummarySurfacesEdgesTruncated(t *testing.T) {
	t.Parallel()

	base := map[string]any{
		"scope":        "connected",
		"total_count":  float64(2),
		"has_more":     true,
		"truncated":    true,
		"next_cursor":  "cur-2",
		"repositories": []any{},
	}
	capped := map[string]any{}
	for key, value := range base {
		capped[key] = value
	}
	capped["edges_truncated"] = true

	cappedSummary := summarizeToolText("get_ecosystem_dependency_graph", &ResponseEnvelope{Data: capped})
	if !strings.Contains(cappedSummary, "edges_truncated") {
		t.Errorf("capped summary = %q, want edges_truncated substring", cappedSummary)
	}
	ordinarySummary := summarizeToolText("get_ecosystem_dependency_graph", &ResponseEnvelope{Data: base})
	if strings.Contains(ordinarySummary, "edges_truncated") {
		t.Errorf("ordinary has_more summary = %q, want no edges_truncated substring", ordinarySummary)
	}
	if !strings.Contains(ordinarySummary, "truncated") {
		t.Errorf("ordinary has_more summary = %q, want truncated substring", ordinarySummary)
	}
}
