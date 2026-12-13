// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestFindToolDiscoversSupplyChain12259Tools proves the seeded router_catalog
// ranks each eshu-hq/eshu#12259 tool into the top 5 for its first upstream
// intent phrase.
func TestFindToolDiscoversSupplyChain12259Tools(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []struct {
		intent   string
		wantTool string
	}{
		{"list container images", "list_container_images"},
		{"package dependency chains for repository", "list_package_dependency_chains"},
		{"forward and reverse package dependencies", "list_dependencies"},
		{"declared manifest dependencies for repository", "list_repository_manifest_dependencies"},
		{"list vulnerability advisories", "list_advisories"},
		{"get vulnerability detail", "get_vulnerability_detail"},
		{"list sbom components", "list_sbom_components"},
		{"list code scanning alerts", "list_code_scanning_alerts"},
		{"list secret scanning alerts", "list_secret_scanning_alerts"},
		{"list ci cd workflow runs", "list_ci_cd_runs"},
		{"list ci cd deployments", "list_ci_cd_deployments"},
	}
	for _, tc := range cases {
		got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Limit: 5}, tools, allow)
		if err != nil {
			t.Fatalf("Rank(%q) error = %v", tc.intent, err)
		}
		found := false
		names := make([]string, 0, len(got))
		for _, cand := range got {
			names = append(names, cand.Name)
			if cand.Name == tc.wantTool {
				found = true
			}
		}
		if !found {
			t.Errorf("Rank(%q) top-5 = %v, want %q included", tc.intent, names, tc.wantTool)
		}
	}
}
