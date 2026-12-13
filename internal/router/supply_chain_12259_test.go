// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallSupplyChain12259ValidAndInvalid proves routed call_tool dispatches
// valid shapes for the eshu-hq/eshu#12259 tools and the kev/reachability
// filters on the supply-chain impact trio, and refuses a non-boolean kev, an
// out-of-enum reachability or direction, an out-of-bound limit, and a missing
// required selector with mcp_router_invalid_arguments before dispatch.
func TestCallSupplyChain12259ValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	valid := []struct {
		tool string
		args map[string]any
	}{
		{"list_container_images", map[string]any{"digest": "sha256:abc", "limit": 200, "offset": 0}},
		{"list_package_dependency_chains", map[string]any{"repository_id": "repository:r_1"}},
		{"list_dependencies", map[string]any{"direction": "reverse", "package": "lodash"}},
		{"list_repository_manifest_dependencies", map[string]any{"repository_id": "repository:r_1", "include_dev_dependencies": true}},
		{"list_advisories", map[string]any{"kev": true, "after_cvss": 9.8, "after_advisory_key": "k"}},
		{"list_advisories", map[string]any{"kev": false}},
		{"get_vulnerability_detail", map[string]any{"advisory_id": "CVE-2026-1234"}},
		{"list_sbom_components", map[string]any{"purl": "pkg:npm/lodash@4.17.21"}},
		{"list_code_scanning_alerts", map[string]any{"state": "open"}},
		{"list_secret_scanning_alerts", map[string]any{"validity": "active", "secret_type": "aws_access_key_id"}},
		{"list_ci_cd_runs", map[string]any{"branch": "main"}},
		{"list_ci_cd_deployments", map[string]any{"environment": "prod"}},
		{"list_supply_chain_impact_findings", map[string]any{"cve_id": "CVE-2024-3094", "kev": true, "reachability": "reachable"}},
		{"count_supply_chain_impact_findings", map[string]any{"kev": false, "reachability": "unreachable"}},
		{"get_supply_chain_impact_inventory", map[string]any{"kev": true, "reachability": "unknown"}},
	}
	for _, tc := range valid {
		out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
			map[string]any{"name": tc.tool, "arguments": tc.args})
		if !out.Dispatched {
			body, err := json.Marshal(out.Result.StructuredContent)
			if err != nil {
				t.Fatalf("marshal structured content: %v", err)
			}
			t.Fatalf("Call(%s, %#v) Dispatched = false: %s", tc.tool, tc.args, body)
		}
	}

	invalid := []struct {
		tool      string
		args      map[string]any
		wantField string
	}{
		{"list_advisories", map[string]any{"kev": "true"}, "kev"},
		{"list_advisories", map[string]any{"kev": 1}, "kev"},
		{"list_advisories", map[string]any{"after_cvss": "high"}, "after_cvss"},
		{"list_supply_chain_impact_findings", map[string]any{"cve_id": "CVE-2024-3094", "kev": "yes"}, "kev"},
		{"list_supply_chain_impact_findings", map[string]any{"cve_id": "CVE-2024-3094", "reachability": "maybe"}, "reachability"},
		{"count_supply_chain_impact_findings", map[string]any{"kev": "false"}, "kev"},
		{"count_supply_chain_impact_findings", map[string]any{"reachability": "called"}, "reachability"},
		{"get_supply_chain_impact_inventory", map[string]any{"kev": 0}, "kev"},
		{"get_supply_chain_impact_inventory", map[string]any{"reachability": "REACHABLE "}, "reachability"},
		{"get_vulnerability_detail", map[string]any{}, "advisory_id"},
		{"list_package_dependency_chains", map[string]any{}, "repository_id"},
		{"list_repository_manifest_dependencies", map[string]any{"repository_id": "r", "include_dev_dependencies": "true"}, "include_dev_dependencies"},
		{"list_dependencies", map[string]any{"direction": "sideways"}, "direction"},
		{"list_container_images", map[string]any{"limit": 201}, "limit"},
		{"list_container_images", map[string]any{"offset": -1}, "offset"},
		{"list_sbom_components", map[string]any{"limit": 0}, "limit"},
		{"list_secret_scanning_alerts", map[string]any{"secret_type": 42}, "secret_type"},
		{"list_ci_cd_runs", map[string]any{"limit": 12.5}, "limit"},
	}
	for _, tc := range invalid {
		text := invalidArgumentsBody(t, callMissingArgs(t, engine, tc.tool, tc.args))
		if !strings.Contains(text, tc.wantField) {
			t.Errorf("Call(%s, %#v) field errors lack %q: %s", tc.tool, tc.args, tc.wantField, text)
		}
	}
}
