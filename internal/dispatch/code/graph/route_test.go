// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package codegraphtools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteSelectsHostedCodeGraphEndpoints(t *testing.T) {
	t.Parallel()

	t.Run("detect_changes_defaults", func(t *testing.T) {
		t.Parallel()
		req, ok := Route("detect_changes", routecontract.Arguments{"repo_id": " eshu-hq/eshu "})
		if !ok {
			t.Fatal("Route(detect_changes) handled = false, want true")
		}
		if req.Method != "POST" || req.Path != "/api/v0/code/detect-changes" {
			t.Fatalf("req = %s %s, want POST /api/v0/code/detect-changes", req.Method, req.Path)
		}
		want := map[string]any{
			"repo_id":                "eshu-hq/eshu",
			"staged":                 false,
			"include_untracked":      false,
			"max_depth":              DefaultDetectChangesMaxDepth,
			"max_callers_per_symbol": DefaultMaxCallersPerSymbol,
			"limit":                  DefaultDetectChangesLimit,
			"offset":                 0,
		}
		if !reflect.DeepEqual(req.Body, want) {
			t.Errorf("Body = %#v, want %#v", req.Body, want)
		}
	})

	t.Run("detect_changes_optional_fields", func(t *testing.T) {
		t.Parallel()
		files := []any{map[string]any{"path": "a.go", "status": "modified", "ranges": []any{}}}
		req, ok := Route("detect_changes", routecontract.Arguments{
			"repo_id":                "eshu-hq/eshu",
			"base_ref":               "origin/main",
			"commit_range":           "HEAD~1..HEAD",
			"changed_files":          files,
			"staged":                 true,
			"include_untracked":      true,
			"max_depth":              float64(6),
			"max_callers_per_symbol": float64(50),
			"limit":                  float64(100),
			"offset":                 float64(25),
		})
		if !ok {
			t.Fatal("Route(detect_changes) handled = false, want true")
		}
		want := map[string]any{
			"repo_id":                "eshu-hq/eshu",
			"base_ref":               "origin/main",
			"commit_range":           "HEAD~1..HEAD",
			"changed_files":          files,
			"staged":                 true,
			"include_untracked":      true,
			"max_depth":              6,
			"max_callers_per_symbol": 50,
			"limit":                  100,
			"offset":                 25,
		}
		if !reflect.DeepEqual(req.Body, want) {
			t.Errorf("Body = %#v, want %#v", req.Body, want)
		}
	})

	t.Run("get_repo_map_defaults_and_overrides", func(t *testing.T) {
		t.Parallel()
		req, ok := Route("get_repo_map", routecontract.Arguments{"repo_id": "eshu-hq/eshu"})
		if !ok {
			t.Fatal("Route(get_repo_map) handled = false, want true")
		}
		if req.Method != "POST" || req.Path != "/api/v0/code/repo-map" {
			t.Fatalf("req = %s %s, want POST /api/v0/code/repo-map", req.Method, req.Path)
		}
		want := map[string]any{
			"repo_id":      "eshu-hq/eshu",
			"max_hubs":     DefaultRepoMapMaxHubs,
			"max_clusters": DefaultRepoMapMaxClusters,
			"max_bytes":    DefaultRepoMapMaxBytes,
		}
		if !reflect.DeepEqual(req.Body, want) {
			t.Errorf("Body = %#v, want %#v", req.Body, want)
		}
	})

	t.Run("unclaimed_tool_returns_false", func(t *testing.T) {
		t.Parallel()
		if _, ok := Route("find_symbol", routecontract.Arguments{}); ok {
			t.Fatal("Route(find_symbol) handled = true, want false")
		}
	})
}
