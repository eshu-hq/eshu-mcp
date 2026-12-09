// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

func TestFindToolDiscoversDevSecOps106Tools(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	engine := router.NewEngine(router.Config{
		Registry: tools,
		Ranker:   rank.New(tools, registry.RouterCatalog()),
	})
	cases := []struct {
		name     string
		intent   string
		anchors  map[string]any
		wantTool string
	}{
		{
			name:     "count_security_findings_summary",
			intent:   "count cloud security findings by severity or account",
			anchors:  map[string]any{"account_id": "123456789012"},
			wantTool: "count_security_findings",
		},
		{
			name:     "correlate_cve_end_to_end",
			intent:   "correlate cve end to end across code containers and cloud findings",
			anchors:  map[string]any{"cve_id": "CVE-2024-3094"},
			wantTool: "correlate_cve_end_to_end",
		},
		{
			name:     "get_devsecops_posture",
			intent:   "executive devsecops security posture overview across code and cloud",
			anchors:  map[string]any{"environment": "prod"},
			wantTool: "get_devsecops_posture",
		},
		{
			name:     "rank_remediation_actions",
			intent:   "rank top security remediation actions by blast radius reduction",
			anchors:  map[string]any{"account_id": "123456789012"},
			wantTool: "rank_remediation_actions",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			args := map[string]any{"intent": tc.intent, "limit": 5}
			if len(tc.anchors) > 0 {
				args["anchors"] = tc.anchors
			}
			res := engine.Find(context.Background(), router.Request{Visible: tools}, args)
			if res.IsError {
				t.Fatalf("Find(%q) failed: %+v", tc.intent, res.StructuredContent)
			}
			raw, err := json.Marshal(res.StructuredContent)
			if err != nil {
				t.Fatalf("marshal StructuredContent: %v", err)
			}
			var body struct {
				Candidates []struct {
					Name string `json:"name"`
				} `json:"candidates"`
			}
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatalf("unmarshal candidates: %v", err)
			}
			names := make([]string, 0, len(body.Candidates))
			for _, c := range body.Candidates {
				names = append(names, c.Name)
			}
			if !slices.Contains(names, tc.wantTool) {
				t.Errorf("Find(%q) top-5 = %v, want %q included", tc.intent, names, tc.wantTool)
			}
		})
	}
}

func TestSeverityCaseInsensitiveCanonicalizationAcrossSecurityAndSupplyChain(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	engine := router.NewEngine(router.Config{Registry: tools})

	cases := []struct {
		tool     string
		input    string
		wantSev  string
		extraArg map[string]any
	}{
		{"list_security_findings", "high", "HIGH", nil},
		{"list_security_findings", "HIGH", "HIGH", nil},
		{"list_security_findings", "Critical", "CRITICAL", nil},
		{"count_security_findings", "high", "HIGH", map[string]any{"group_by": "severity"}},
		{"count_security_findings", "HIGH", "HIGH", map[string]any{"group_by": "severity"}},
		{"count_security_findings", "informational", "INFORMATIONAL", nil},
		{"list_supply_chain_impact_findings", "HIGH", "high", map[string]any{"cve_id": "CVE-2024-3094"}},
		{"list_supply_chain_impact_findings", "high", "high", map[string]any{"cve_id": "CVE-2024-3094"}},
		{"list_supply_chain_impact_findings", "CRITICAL", "critical", map[string]any{"cve_id": "CVE-2024-3094"}},
		{"count_supply_chain_impact_findings", "HIGH", "high", nil},
		{"count_supply_chain_impact_findings", "high", "high", nil},
		{"get_supply_chain_impact_inventory", "MEDIUM", "medium", map[string]any{"group_by": "cve_id"}},
		{"get_supply_chain_impact_inventory", "medium", "medium", map[string]any{"group_by": "package_id"}},
	}

	for _, tc := range cases {
		t.Run(tc.tool+"_"+tc.input, func(t *testing.T) {
			t.Parallel()
			args := map[string]any{"severity": tc.input}
			for k, v := range tc.extraArg {
				args[k] = v
			}

			canon, invalid := router.PrepareDirectCall(tools, tc.tool, args)
			if invalid != nil {
				t.Fatalf("PrepareDirectCall(%s, %q) rejected: %+v", tc.tool, tc.input, invalid.StructuredContent)
			}
			if canon["severity"] != tc.wantSev {
				t.Errorf("PrepareDirectCall(%s, %q) severity = %v, want %q", tc.tool, tc.input, canon["severity"], tc.wantSev)
			}

			var dispatchedArgs map[string]any
			out := engine.Call(context.Background(), router.Request{
				Dispatch: func(_ context.Context, _ string, a map[string]any) (any, error) {
					dispatchedArgs = a
					return map[string]any{"ok": true}, nil
				},
			}, map[string]any{"name": tc.tool, "arguments": args})
			if !out.Dispatched {
				t.Fatalf("Call(%s, %q) refused: %+v", tc.tool, tc.input, out.Result.StructuredContent)
			}
			if dispatchedArgs["severity"] != tc.wantSev {
				t.Errorf("Call(%s, %q) dispatched severity = %v, want %q", tc.tool, tc.input, dispatchedArgs["severity"], tc.wantSev)
			}
		})
	}

	for _, tool := range []string{"list_security_findings", "count_security_findings", "list_supply_chain_impact_findings"} {
		_, invalid := router.PrepareDirectCall(tools, tool, map[string]any{"severity": "urgent"})
		if invalid == nil || !invalid.IsError {
			t.Errorf("PrepareDirectCall(%s, urgent) accepted invalid severity", tool)
		}
	}
}

func TestCorrelateCVEPatternValidationAndNewFilterEnums(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()

	for _, validCVE := range []string{"CVE-2024-3094", "cve-2024-3094", "CVE-2026-123456"} {
		if _, invalid := router.PrepareDirectCall(tools, "correlate_cve_end_to_end", map[string]any{"cve_id": validCVE}); invalid != nil {
			t.Errorf("PrepareDirectCall(correlate_cve_end_to_end, %q) rejected: %+v", validCVE, invalid.StructuredContent)
		}
	}
	if _, invalid := router.PrepareDirectCall(tools, "correlate_cve_end_to_end", map[string]any{"cve_id": "not-a-cve"}); invalid == nil {
		t.Error("PrepareDirectCall(correlate_cve_end_to_end, not-a-cve) should fail pattern check")
	}
	if _, invalid := router.PrepareDirectCall(tools, "count_cloud_resources", map[string]any{"group_by": "PROVIDER"}); invalid != nil {
		t.Errorf("count_cloud_resources(group_by=PROVIDER) failed: %+v", invalid.StructuredContent)
	}
	if _, invalid := router.PrepareDirectCall(tools, "list_supply_chain_impact_findings", map[string]any{
		"cve_id":       "CVE-2024-3094",
		"kev":          true,
		"reachability": "REACHABLE",
		"detail":       "HANDLES",
	}); invalid != nil {
		t.Errorf("list_supply_chain_impact_findings valid #12350 args failed: %+v", invalid.StructuredContent)
	}
}
