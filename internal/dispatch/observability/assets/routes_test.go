// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package observabilityassettools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteSelectsExpectedPathsAndQueryFilters(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool     string
		wantPath string
	}{
		{tool: "list_observability_dashboards", wantPath: "/api/v0/observability/dashboards"},
		{tool: "list_observability_rules", wantPath: "/api/v0/observability/rules"},
		{tool: "list_observability_signals", wantPath: "/api/v0/observability/signals"},
	}

	args := routecontract.Arguments{
		"asset_kind":           "alert_rule",
		"cursor":               "opaque-cursor",
		"namespace":            "prod",
		"pagerduty_service_id": "P123",
		"provider":             "grafana",
		"q":                    "checkout",
		"repo_id":              "repo:checkout",
		"scope_id":             "obs:grafana:prod",
		"service_name":         "checkout",
		"severity":             "critical",
		"state":                "firing",
		"workload_id":          "wl:checkout",
		"limit":                25,
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()

			req, ok := Route(tc.tool, args)
			if !ok {
				t.Fatalf("Route(%q) handled = false, want true", tc.tool)
			}
			if req.Method != "GET" || req.Path != tc.wantPath {
				t.Fatalf("Route(%q) = %s %s, want GET %s", tc.tool, req.Method, req.Path, tc.wantPath)
			}
			if req.Query["limit"] != "25" {
				t.Errorf("limit = %q, want 25", req.Query["limit"])
			}
			for _, key := range assetFilterKeys {
				if req.Query[key] != args.String(key) {
					t.Errorf("query[%q] = %q, want %q", key, req.Query[key], args.String(key))
				}
			}

			defReq, ok := Route(tc.tool, routecontract.Arguments{})
			if !ok {
				t.Fatalf("default Route(%q) handled = false, want true", tc.tool)
			}
			if defReq.Query["limit"] != "50" || len(defReq.Query) != 1 {
				t.Errorf("default query = %#v, want only limit=50", defReq.Query)
			}
		})
	}

	if _, ok := Route("unknown_tool", args); ok {
		t.Fatal("unknown_tool should not be handled")
	}
}
