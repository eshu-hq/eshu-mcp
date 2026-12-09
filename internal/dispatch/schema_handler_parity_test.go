// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"errors"
	"slices"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	securitytools "github.com/eshu-hq/eshu-mcp/internal/dispatch/security"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestSchemaVsHandlerContractParity automates schema-vs-handler contract
// verification across the full MCP registry (eshu-hq/eshu-mcp#106):
//
//  1. OpenAI MCP contract: zero tools declare top-level anyOf or oneOf.
//  2. Every schema-declared required field exists in inputSchema.properties.
//  3. Every dispatch-enforced MissingSelectorError (single-selector path
//     segment or multi-selector anyOf guard) names only fields declared in the
//     tool's inputSchema.properties, never creates an impossible required set,
//     and matches either schema.required (single required field) or the edge
//     contract text in the tool's description (multi-selector alternatives).
//  4. Every route key list owned by the security, deployed-infrastructure,
//     cloud summary, and supply-chain impact handlers has exact 1:1 parity with
//     the tool's declared inputSchema.properties.
func TestSchemaVsHandlerContractParity(t *testing.T) {
	t.Parallel()

	defs := registry.Definitions()
	byName := make(map[string]registry.ToolDefinition, len(defs))
	for _, tool := range defs {
		byName[tool.Name] = tool
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s: InputSchema is %T, want map[string]any", tool.Name, tool.InputSchema)
		}
		for _, forbidden := range []string{"anyOf", "oneOf"} {
			if _, exists := schema[forbidden]; exists {
				t.Errorf("%s: top-level %s is forbidden by OpenAI MCP contract", tool.Name, forbidden)
			}
		}
		props, _ := schema["properties"].(map[string]any)
		for _, req := range registry.RequiredArguments(tool.Name) {
			if _, declared := props[req]; !declared {
				t.Errorf("%s: required field %q is not declared in inputSchema.properties", tool.Name, req)
			}
		}
	}

	// Verify every dispatch-level MissingSelectorError matches its tool's
	// declared properties and required/edge-contract wording.
	selectorTools := selectorRefusalCases()
	selectorTools["find_unmanaged_resources"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"scope_id", "account_id"},
	}
	selectorTools["list_security_alert_reconciliations"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"repository_id", "provider", "package_id", "cve_id", "ghsa_id"},
	}
	selectorTools["correlate_cve_end_to_end"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"cve_id"},
	}

	for toolName, tc := range selectorTools {
		tool, ok := byName[toolName]
		if !ok {
			t.Errorf("selector tool %q missing from registry", toolName)
			continue
		}
		_, err := ResolveRoute(toolName, tc.args)
		var selErr *routecontract.MissingSelectorError
		if !errors.As(err, &selErr) {
			t.Errorf("ResolveRoute(%s, %v) err = %v, want *routecontract.MissingSelectorError", toolName, tc.args, err)
			continue
		}
		schema := tool.InputSchema.(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		required := registry.RequiredArguments(toolName)
		descLower := strings.ToLower(tool.Description)

		for _, field := range selErr.Fields {
			if _, declared := props[field]; !declared {
				t.Errorf("%s: dispatch selector field %q not declared in inputSchema.properties", toolName, field)
			}
		}
		if len(selErr.Fields) == 1 {
			field := selErr.Fields[0]
			if !slices.Contains(required, field) && !strings.Contains(descLower, strings.ToLower(field)) {
				t.Errorf("%s: single required selector %q neither in schema.required nor described in tool description", toolName, field)
			}
		} else if len(selErr.Fields) > 1 {
			allRequired := true
			for _, field := range selErr.Fields {
				if !slices.Contains(required, field) {
					allRequired = false
				}
				if !strings.Contains(descLower, strings.ToLower(field)) {
					t.Errorf("%s: multi-selector alternative %q missing from edge-contract description", toolName, field)
				}
			}
			if allRequired {
				t.Errorf("%s: schema.required %v marks all selector alternatives %v as unconditionally required", toolName, required, selErr.Fields)
			}
		}
	}

	// Exact 1:1 parity between route-read key sets and schema properties for
	// Wave 0/1/#12350/#106 audited tools.
	routeReadSets := map[string][]string{
		securitytools.ToolName:                securitytools.FilterKeys,
		securitytools.FindingsToolName:        securitytools.FindingsFilterKeys,
		securitytools.FindingsSummaryToolName: securitytools.FindingsSummaryFilterKeys,
		securitytools.CVECorrelationToolName:  {"cve_id"},
		securitytools.PostureToolName:         securitytools.PostureFilterKeys,
		securitytools.RemediationToolName:     securitytools.RemediationFilterKeys,
		"trace_repo_to_infrastructure":        append([]string{"repo_id"}, deployedInfrastructureFilterKeys...),
		"count_cloud_resources":               append([]string{"group_by", "limit"}, cloudResourcesSummaryStringFilterKeys...),
		"list_supply_chain_impact_findings": {
			"advisory_id", "after_finding_id", "cve_id", "detail", "ecosystem", "environment",
			"ghsa_id", "image_ref", "impact_status", "include_suppressed", "kev", "limit",
			"min_priority_score", "osv_id", "package_id", "priority_bucket", "profile",
			"reachability", "repository_id", "service_id", "severity", "sort", "subject_digest",
			"suppression_state", "workload_id",
		},
		"count_supply_chain_impact_findings": {
			"advisory_id", "cve_id", "ecosystem", "environment", "ghsa_id", "image_ref",
			"impact_status", "include_suppressed", "kev", "min_priority_score", "osv_id",
			"package_id", "priority_bucket", "profile", "reachability", "repository_id",
			"service_id", "severity", "subject_digest", "suppression_state", "workload_id",
		},
		"get_supply_chain_impact_inventory": {
			"advisory_id", "cve_id", "ecosystem", "environment", "ghsa_id", "group_by",
			"image_ref", "impact_status", "include_suppressed", "kev", "limit",
			"min_priority_score", "offset", "osv_id", "package_id", "priority_bucket",
			"profile", "reachability", "repository_id", "service_id", "severity",
			"subject_digest", "suppression_state", "workload_id",
		},
	}

	for toolName, routeKeys := range routeReadSets {
		tool, ok := byName[toolName]
		if !ok {
			t.Fatalf("tool %q missing from registry", toolName)
		}
		props, _ := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
		schemaKeys := make([]string, 0, len(props))
		for k := range props {
			schemaKeys = append(schemaKeys, k)
		}
		wantKeys := append([]string(nil), routeKeys...)
		slices.Sort(schemaKeys)
		slices.Sort(wantKeys)
		if !slices.Equal(schemaKeys, wantKeys) {
			t.Errorf("%s schema/handler key drift:\n schema: %v\nhandler: %v", toolName, schemaKeys, wantKeys)
		}
	}
}
