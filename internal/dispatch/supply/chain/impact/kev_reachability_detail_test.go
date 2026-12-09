// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package supplychainimpacttools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestKEVReachabilityDetailAndInventoryGroupByForwarding(t *testing.T) {
	t.Parallel()

	t.Run("list_forwards_kev_reachability_detail", func(t *testing.T) {
		t.Parallel()
		req, ok := Route("list_supply_chain_impact_findings", routecontract.Arguments{
			"cve_id":       "CVE-2024-3094",
			"kev":          true,
			"reachability": "reachable",
			"detail":       "handles",
			"limit":        25,
		})
		if !ok {
			t.Fatal("list_supply_chain_impact_findings not handled")
		}
		if req.Query["kev"] != "true" {
			t.Errorf("kev = %q, want true", req.Query["kev"])
		}
		if req.Query["reachability"] != "reachable" {
			t.Errorf("reachability = %q, want reachable", req.Query["reachability"])
		}
		if req.Query["detail"] != "handles" {
			t.Errorf("detail = %q, want handles", req.Query["detail"])
		}
	})

	t.Run("list_omits_unset_kev_reachability_detail_and_preserves_false_kev", func(t *testing.T) {
		t.Parallel()
		req, ok := Route("list_supply_chain_impact_findings", routecontract.Arguments{
			"cve_id": "CVE-2024-3094",
			"kev":    false,
		})
		if !ok {
			t.Fatal("list_supply_chain_impact_findings not handled")
		}
		if req.Query["kev"] != "false" {
			t.Errorf("kev = %q, want false", req.Query["kev"])
		}
		if _, exists := req.Query["reachability"]; exists {
			t.Errorf("reachability unexpectedly present: %q", req.Query["reachability"])
		}
		if _, exists := req.Query["detail"]; exists {
			t.Errorf("detail unexpectedly present: %q", req.Query["detail"])
		}
	})

	t.Run("count_and_inventory_forward_kev_reachability_and_new_group_by", func(t *testing.T) {
		t.Parallel()
		countReq, ok := Route("count_supply_chain_impact_findings", routecontract.Arguments{
			"kev":          true,
			"reachability": "unreachable",
		})
		if !ok {
			t.Fatal("count_supply_chain_impact_findings not handled")
		}
		if countReq.Query["kev"] != "true" || countReq.Query["reachability"] != "unreachable" {
			t.Errorf("count query = %#v", countReq.Query)
		}

		for _, dim := range []string{"cve_id", "package_id"} {
			invReq, ok := Route("get_supply_chain_impact_inventory", routecontract.Arguments{
				"group_by":     dim,
				"kev":          false,
				"reachability": "unknown",
			})
			if !ok {
				t.Fatalf("get_supply_chain_impact_inventory(%s) not handled", dim)
			}
			if invReq.Query["group_by"] != dim {
				t.Errorf("group_by = %q, want %q", invReq.Query["group_by"], dim)
			}
			if invReq.Query["kev"] != "false" || invReq.Query["reachability"] != "unknown" {
				t.Errorf("inventory(%s) query = %#v", dim, invReq.Query)
			}
		}
	})
}
