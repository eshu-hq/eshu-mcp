// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"errors"
	"fmt"
	"net/url"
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
//     tool's inputSchema.properties, matches the expected selector field list,
//     never creates an impossible required set, and matches either
//     schema.required (single required field) or the edge contract text in the
//     tool's description (multi-selector alternatives).
//  4. Invoking ResolveRoute with every declared inputSchema.properties key
//     populated emits exact 1:1 parity between schema properties and the live
//     route's query and path-bound parameters for every audited security,
//     deployed-infrastructure, cloud summary, and supply-chain impact tool.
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
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			props = map[string]any{}
		}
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
	selectorTools["get_work_item_detail"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"work_item_key"},
	}
	selectorTools["list_cloud_resource_relationships"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"id"},
	}
	selectorTools["detect_changes"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"repo_id"},
	}
	selectorTools["get_repo_map"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"repo_id"},
	}
	selectorTools["describe_rule_pack"] = selectorRefusalCase{
		args:   map[string]any{},
		fields: []string{"name"},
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
		if len(selErr.Fields) == 0 {
			t.Errorf("%s: MissingSelectorError.Fields is empty, want %v", toolName, tc.fields)
			continue
		}
		if !slices.Equal(selErr.Fields, tc.fields) {
			t.Errorf("%s: MissingSelectorError.Fields = %v, want %v", toolName, selErr.Fields, tc.fields)
		}
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s: InputSchema is %T, want map[string]any", toolName, tool.InputSchema)
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			props = map[string]any{}
		}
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

	// Exact 1:1 parity between schema properties and live ResolveRoute output
	// (query keys + path-bound parameters) for Wave 0/1/#12350/#106 audited tools.
	auditedRoutes := []struct {
		name       string
		pathParams []string
	}{
		{name: securitytools.ToolName},
		{name: securitytools.FindingsToolName},
		{name: securitytools.FindingsSummaryToolName},
		{name: securitytools.FindingsCoverageToolName},
		{name: securitytools.CloudTrailActivityToolName},
		{name: securitytools.CVECorrelationToolName, pathParams: []string{"cve_id"}},
		{name: securitytools.PostureToolName},
		{name: securitytools.RemediationToolName},
		{name: securitytools.ComputePostureSummaryToolName},
		{name: securitytools.ComputePostureListToolName},
		{name: securitytools.RemediationProgressToolName},
		{name: securitytools.TrustedAdvisorChecksSummaryToolName},
		{name: securitytools.TrustedAdvisorChecksListToolName},
		{name: securitytools.TrustedAdvisorResourcesListToolName},
		{name: securitytools.SecurityGroupRulesListToolName},
		{name: "list_ssm_host_inventory"},
		{name: "count_ssm_host_inventory"},
		{name: "trace_repo_to_infrastructure", pathParams: []string{"repo_id"}},
		{name: "get_repo_working_context", pathParams: []string{"repo_id"}},
		{name: "get_ecosystem_dependency_graph"},
		{name: "count_cloud_resources"},
		{name: "list_supply_chain_impact_findings"},
		{name: "count_supply_chain_impact_findings"},
		{name: "get_supply_chain_impact_inventory"},
		{name: "list_container_images"},
		{name: "list_package_dependency_chains"},
		{name: "list_dependencies"},
		{name: "list_repository_manifest_dependencies"},
		{name: "list_advisories"},
		{name: "get_vulnerability_detail", pathParams: []string{"advisory_id"}},
		{name: "list_sbom_components"},
		{name: "list_code_scanning_alerts"},
		{name: "list_secret_scanning_alerts"},
		{name: "list_ci_cd_runs"},
		{name: "list_ci_cd_deployments"},
		{name: "list_vault_inventory"},
		{name: "list_work_items"},
		{name: "get_work_item_detail", pathParams: []string{"work_item_key"}},
		{name: "search_documentation"},
		{name: "list_secrets_iam_identity_trust_chains"},
		{name: "list_secrets_iam_secret_access_paths"},
		{name: "list_cloud_resource_inventory"},
		{name: "list_cloud_resources"},
		{name: "list_cloud_resource_types"},
		{name: "list_cloud_resource_relationships", pathParams: []string{"id"}},
		{name: "list_documentation_facts"},
		{name: "list_documentation_findings"},
		{name: "list_rule_packs"},
		{name: "describe_rule_pack", pathParams: []string{"name"}},
	}

	for _, tc := range auditedRoutes {
		tool, ok := byName[tc.name]
		if !ok {
			t.Fatalf("tool %q missing from registry", tc.name)
		}
		toolSchema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s: InputSchema is %T, want map[string]any", tc.name, tool.InputSchema)
		}
		props, ok := toolSchema["properties"].(map[string]any)
		if !ok {
			props = map[string]any{}
		}
		schemaKeys := make([]string, 0, len(props))
		syntheticArgs := make(map[string]any, len(props))
		wantWire := make(map[string]string, len(props))
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("%s: inputSchema.properties missing universal dispatch property \"fields\"", tc.name)
		}
		for k, rawProp := range props {
			if k == "fields" {
				// fields is stripped by dispatch before ResolveRoute for projection.
				continue
			}
			schemaKeys = append(schemaKeys, k)
			argVal, wireVal := syntheticSentinelForProperty(t, tc.name, k, rawProp)
			syntheticArgs[k] = argVal
			wantWire[k] = wireVal
		}

		req, err := ResolveRoute(tc.name, syntheticArgs)
		if err != nil {
			t.Errorf("ResolveRoute(%s, syntheticArgs) err = %v", tc.name, err)
			continue
		}

		emittedKeys := make([]string, 0, len(req.Query)+len(tc.pathParams))
		for k, gotVal := range req.Query {
			emittedKeys = append(emittedKeys, k)
			if expectedVal, declared := wantWire[k]; declared && gotVal != expectedVal {
				t.Errorf("%s: ResolveRoute query[%q] = %q, want %q", tc.name, k, gotVal, expectedVal)
			}
		}

		pathSegments := strings.Split(req.Path, "/")
		for _, param := range tc.pathParams {
			if _, alsoInQuery := req.Query[param]; alsoInQuery {
				t.Errorf("%s: path-bound parameter %q was also emitted in req.Query", tc.name, param)
				continue
			}
			expectedVal, declared := wantWire[param]
			if !declared {
				t.Errorf("%s: path-bound parameter %q is not declared in inputSchema.properties", tc.name, param)
				continue
			}
			if !slices.Contains(pathSegments, url.PathEscape(expectedVal)) {
				t.Errorf("%s: req.Path %q does not contain escaped path parameter %s=%q", tc.name, req.Path, param, expectedVal)
				continue
			}
			emittedKeys = append(emittedKeys, param)
		}

		slices.Sort(schemaKeys)
		slices.Sort(emittedKeys)
		if !slices.Equal(schemaKeys, emittedKeys) {
			t.Errorf("%s schema/handler key drift via ResolveRoute:\n schema: %v\nemitted: %v", tc.name, schemaKeys, emittedKeys)
		}
	}
}

func syntheticSentinelForProperty(t *testing.T, toolName, propName string, rawProp any) (any, string) {
	t.Helper()
	if propName == "cve_id" {
		return "CVE-2026-42043", "CVE-2026-42043"
	}
	prop, ok := rawProp.(map[string]any)
	if !ok {
		t.Fatalf("%s.%s: property schema is %T, want map[string]any", toolName, propName, rawProp)
	}
	if rawEnum, hasEnum := prop["enum"]; hasEnum {
		switch vals := rawEnum.(type) {
		case []any:
			if len(vals) > 0 {
				return vals[0], fmt.Sprint(vals[0])
			}
		case []string:
			if len(vals) > 0 {
				return vals[0], vals[0]
			}
		}
	}
	typ, ok := prop["type"].(string)
	if !ok {
		t.Fatalf("%s.%s: property schema type is %T, want string", toolName, propName, prop["type"])
	}
	switch typ {
	case "string":
		return "x", "x"
	case "boolean":
		return true, "true"
	case "integer":
		return 5, "5"
	case "number":
		return 5.5, "5.5"
	case "array":
		return []any{"x"}, "x"
	case "object":
		// Object filters (attributes/attribute_prefix, eshu#12976) ride the
		// query as one JSON object; the single-key probe keeps the wire
		// expectation deterministic.
		return map[string]any{"probe": "probe"}, `{"probe":"probe"}`
	default:
		t.Fatalf("%s.%s: unsupported property schema type %v", toolName, propName, prop["type"])
		return nil, ""
	}
}
