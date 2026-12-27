// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"reflect"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestHostedCodeGraphDiscoveryAndAdvertisement proves detect_changes and
// get_repo_map are advertised directly on SurfaceCoreRouter, rank #1 for their
// curated discovery intents under find_tool, and map to the git collector
// family in toolCollectorKinds.
func TestHostedCodeGraphDiscoveryAndAdvertisement(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	coreAdvertised := router.Advertise(tools, router.SurfaceCoreRouter)
	coreSet := make(map[string]bool, len(coreAdvertised))
	for _, tool := range coreAdvertised {
		coreSet[tool.Name] = true
	}
	for _, want := range []string{"detect_changes", "get_repo_map"} {
		if !coreSet[want] {
			t.Errorf("Advertise(core_router) missing %q", want)
		}
		if got := router.ToolCollectorKinds(want); !reflect.DeepEqual(got, []string{"git"}) {
			t.Errorf("ToolCollectorKinds(%s) = %v, want [git]", want, got)
		}
	}

	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	for _, tc := range []struct {
		intent string
		want   string
	}{
		{"detect code change blast radius from diff", "detect_changes"},
		{"which tests and callers are affected by changed files", "detect_changes"},
		{"get architectural repository map of top hubs and module clusters", "get_repo_map"},
		{"compact repo map of hub symbols and modules", "get_repo_map"},
	} {
		t.Run(tc.intent, func(t *testing.T) {
			t.Parallel()
			got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", tc.intent, err)
			}
			if len(got) == 0 || got[0].Name != tc.want {
				names := make([]string, 0, len(got))
				for _, c := range got {
					names = append(names, c.Name)
				}
				t.Errorf("Rank(%q) top-5 = %v, want %q ranked #1", tc.intent, names, tc.want)
			}
		})
	}
}

// TestHostedCodeGraphArgumentValidation exercises closed-world schema
// validation for detect_changes and get_repo_map, including nested
// changed_files/ranges validation and rejection of unknown keys.
func TestHostedCodeGraphArgumentValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool  string
		valid map[string]any
		bad   map[string]map[string]any
	}{
		{
			tool: "detect_changes",
			valid: map[string]any{
				"repo_id":      "eshu-hq/eshu",
				"base_ref":     "origin/main",
				"commit_range": "HEAD~1..HEAD",
				"changed_files": []any{
					map[string]any{
						"path":   "internal/auth/login.go",
						"status": "modified",
						"ranges": []any{
							map[string]any{"start": float64(10), "end": float64(25)},
						},
					},
				},
				"staged":                 true,
				"include_untracked":      false,
				"max_depth":              float64(4),
				"max_callers_per_symbol": float64(25),
				"limit":                  float64(50),
				"offset":                 float64(0),
				"fields":                 []any{"symbol.name", "total_callers"},
			},
			bad: map[string]map[string]any{
				"missing_repo_id":        {"base_ref": "main"},
				"max_depth_too_high":     {"repo_id": "r1", "max_depth": float64(7)},
				"max_depth_too_low":      {"repo_id": "r1", "max_depth": float64(0)},
				"max_callers_too_high":   {"repo_id": "r1", "max_callers_per_symbol": float64(51)},
				"limit_too_high":         {"repo_id": "r1", "limit": float64(201)},
				"offset_too_high":        {"repo_id": "r1", "offset": float64(10001)},
				"non_bool_staged":        {"repo_id": "r1", "staged": "yes"},
				"unknown_top_level_key":  {"repo_id": "r1", "head_ref": "HEAD"},
				"bad_changed_file_enum":  {"repo_id": "r1", "changed_files": []any{map[string]any{"path": "a.go", "status": "copied", "ranges": []any{}}}},
				"bad_changed_file_extra": {"repo_id": "r1", "changed_files": []any{map[string]any{"path": "a.go", "status": "modified", "ranges": []any{}, "extra": 1}}},
				"bad_range_start":        {"repo_id": "r1", "changed_files": []any{map[string]any{"path": "a.go", "status": "modified", "ranges": []any{map[string]any{"start": float64(0), "end": float64(5)}}}}},
				"missing_range_end":      {"repo_id": "r1", "changed_files": []any{map[string]any{"path": "a.go", "status": "modified", "ranges": []any{map[string]any{"start": float64(1)}}}}},
			},
		},
		{
			tool: "get_repo_map",
			valid: map[string]any{
				"repo_id":      "eshu-hq/eshu",
				"max_hubs":     float64(20),
				"max_clusters": float64(15),
				"max_bytes":    float64(6000),
				"fields":       []any{"hubs", "clusters"},
			},
			bad: map[string]map[string]any{
				"missing_repo_id":       {"max_hubs": float64(10)},
				"max_hubs_too_high":     {"repo_id": "r1", "max_hubs": float64(101)},
				"max_hubs_too_low":      {"repo_id": "r1", "max_hubs": float64(0)},
				"max_clusters_too_high": {"repo_id": "r1", "max_clusters": float64(101)},
				"max_bytes_too_low":     {"repo_id": "r1", "max_bytes": float64(511)},
				"max_bytes_too_high":    {"repo_id": "r1", "max_bytes": float64(6001)},
				"unknown_key":           {"repo_id": "r1", "depth": float64(2)},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()
			def, ok := registry.Definition(tc.tool)
			if !ok {
				t.Fatalf("Definition(%s) missing", tc.tool)
			}
			if errs := router.ValidateArguments(def.InputSchema, tc.valid); len(errs) != 0 {
				t.Errorf("ValidateArguments(%s, valid) = %v, want empty", tc.tool, errs)
			}
			for name, bad := range tc.bad {
				if errs := router.ValidateArguments(def.InputSchema, bad); len(errs) == 0 {
					t.Errorf("ValidateArguments(%s, %s) succeeded, want error", tc.tool, name)
				}
			}
		})
	}
}
