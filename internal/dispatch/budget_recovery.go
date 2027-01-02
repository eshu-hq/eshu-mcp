// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"slices"
	"strings"

	registry "github.com/eshu-hq/eshu-mcp"
)

// overBudgetSuggestedTools maps composite dossier tools (which cannot be
// row-trimmed) and list tools (when a single oversized row or unpageable mode
// still trips the budget) to narrower registered follow-up or rollup tools.
// Every key and value is pinned against the embedded registry by
// TestOverBudgetSuggestedToolsExistInRegistry.
var overBudgetSuggestedTools = map[string][]string{
	// Non-list composite dossier / story / overview tools
	"get_ecosystem_dependency_graph": {
		"get_ecosystem_overview",
		"get_repo_working_context",
		"list_indexed_repositories",
	},
	"get_repo_story": {
		"get_repo_working_context",
		"get_repo_summary",
		"get_repository_stats",
		"trace_repo_to_infrastructure",
		"find_infra_resources",
	},
	"get_repo_context": {
		"get_repo_working_context",
		"get_repo_summary",
		"get_repository_stats",
		"trace_repo_to_infrastructure",
		"find_infra_resources",
	},
	"get_service_story": {
		"get_service_context",
		"find_infra_resources",
		"list_kubernetes_resources",
		"list_deployment_config_inventory",
	},
	"get_service_context": {
		"get_workload_context",
		"find_infra_resources",
		"list_kubernetes_resources",
	},
	"get_workload_story": {
		"get_workload_context",
		"list_kubernetes_resources",
		"find_infra_resources",
	},
	"get_workload_context": {
		"list_kubernetes_resources",
		"find_infra_resources",
	},
	"investigate_service": {
		"get_service_story",
		"get_service_context",
		"find_infra_resources",
		"list_kubernetes_resources",
	},
	"correlate_cve_end_to_end": {
		"count_supply_chain_impact_findings",
		"get_supply_chain_impact_inventory",
		"list_supply_chain_impact_findings",
		"list_advisory_evidence",
	},
	"explain_supply_chain_impact": {
		"count_supply_chain_impact_findings",
		"get_supply_chain_impact_inventory",
		"list_supply_chain_impact_findings",
	},
	"get_devsecops_posture": {
		"count_security_findings",
		"count_supply_chain_impact_findings",
		"count_cloud_resources",
	},
	"get_security_remediation_progress": {
		"count_compute_posture",
		"count_security_findings",
	},
	"get_kubernetes_topology": {
		"count_kubernetes_resources",
		"list_kubernetes_resources",
	},
	"explain_dependency_path": {
		"find_blast_radius",
		"trace_resource_to_code",
	},
	"get_entity_context": {
		"get_entity_content",
		"get_code_relationship_story",
	},
	// List tools with aggregate rollup counterparts
	"list_cloud_resources": {
		"count_cloud_resources",
	},
	"list_cloud_resource_inventory": {
		"count_cloud_resources",
	},
	"list_kubernetes_resources": {
		"count_kubernetes_resources",
	},
	"list_security_findings": {
		"count_security_findings",
	},
	"list_compute_posture": {
		"count_compute_posture",
	},
	"list_trusted_advisor_checks": {
		"count_trusted_advisor_checks",
	},
	"list_trusted_advisor_resources": {
		"count_trusted_advisor_checks",
	},
	"list_ssm_host_inventory": {
		"count_ssm_host_inventory",
	},
	"list_supply_chain_impact_findings": {
		"count_supply_chain_impact_findings",
		"get_supply_chain_impact_inventory",
	},
	"list_security_alert_reconciliations": {
		"count_security_alert_reconciliations",
		"get_security_alert_reconciliation_inventory",
	},
	"find_infra_resources": {
		"count_infra_resources",
		"get_infra_resource_inventory",
	},
	"list_ci_cd_run_correlations": {
		"count_ci_cd_run_correlations",
		"get_ci_cd_run_correlation_inventory",
	},
	"list_container_image_identities": {
		"count_container_image_identities",
		"get_container_image_identity_inventory",
	},
	"list_documentation_findings": {
		"count_documentation_findings",
		"get_documentation_finding_inventory",
	},
	"list_sbom_attestation_attachments": {
		"count_sbom_attestation_attachments",
		"get_sbom_attestation_attachment_inventory",
	},
	"list_secrets_iam_posture_gaps": {
		"count_secrets_iam_posture",
	},
	"list_secrets_iam_privilege_posture_observations": {
		"count_secrets_iam_posture",
	},
	"get_collector_readiness": {
		"list_collectors",
	},
	"search_documentation": {
		"list_documentation_facts",
		"count_documentation_findings",
	},
}

// evidenceDetailDefaultsToHandles lists tools whose MCP route builder sends
// evidence_detail=handles when the caller omits evidence_detail.
var evidenceDetailDefaultsToHandles = map[string]bool{
	"find_cross_repo_dead_code": true,
	"get_repo_context":          true,
	"get_repo_story":            true,
	"get_service_context":       true,
	"get_service_story":         true,
	"get_workload_context":      true,
}

// hasNamedSections mirrors impacttools.namesSections for trace_deployment_chain:
// nil and empty lists keep evidence_detail at its MCP "handles" default; any
// other value counts as named sections (which defaults evidence_detail to "full").
func hasNamedSections(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case []any:
		return len(typed) > 0
	case []string:
		return len(typed) > 0
	default:
		return true
	}
}

func isAlreadyUsingHandles(toolName string, args map[string]any) bool {
	if args == nil {
		return false
	}
	detail := strings.ToLower(strings.TrimSpace(str(args, "evidence_detail")))
	if detail == "handles" {
		return true
	}
	if detail != "" {
		return false
	}
	if toolName == "trace_deployment_chain" {
		return !hasNamedSections(args["sections"])
	}
	return evidenceDetailDefaultsToHandles[toolName]
}

var overBudgetScopeFilterProps = []string{
	"repo_id",
	"repo_ids",
	"repository_id",
	"scope_id",
	"environment",
	"account_id",
	"cluster_id",
	"namespace",
	"provider",
	"category",
	"service_id",
	"workload_id",
	"resource_type",
	"query",
}

// overBudgetRecoveryWithArgs builds tool-aware guidance text and a structured
// recovery_hint object matching timeoutRecoveryHint's conventions. Registered
// tools only mention shrinking knobs declared in their own input schema, plus
// any curated narrower or rollup tools; unregistered/synthetic tool names keep
// the generic guidance fallback. When evidence_detail=handles is already active
// (explicitly passed or defaulted on MCP), guidance avoids advising it again.
func overBudgetRecoveryWithArgs(toolName string, args map[string]any) (string, map[string]any) {
	def, registered := registry.Definition(toolName)
	suggested := slices.Clone(overBudgetSuggestedTools[toolName])
	if !registered {
		guidance := responseBudgetGuidance()
		hint := map[string]any{
			"summary": guidance,
			"actions": []string{
				"lower_limit",
				"narrow_scope_or_filters",
				"use_count_or_summary_rollup",
			},
		}
		if toolName != "" {
			hint["tool"] = toolName
		}
		return guidance, hint
	}

	if toolName == "get_ecosystem_dependency_graph" {
		return ecosystemDepGraphOverBudgetRecovery(suggested)
	}

	props := schemaProperties(def.InputSchema)
	var clauses []string
	var actions []string

	if _, ok := props["limit"]; ok {
		clauses = append(clauses, "lower limit")
		actions = append(actions, "lower_limit")
	}
	if _, ok := props["downstream_read_limit"]; ok {
		clauses = append(clauses, "lower downstream_read_limit")
		actions = append(actions, "lower_downstream_read_limit")
	}
	if _, ok := props["evidence_detail"]; ok {
		if isAlreadyUsingHandles(toolName, args) {
			clauses = append(clauses, "already using evidence_detail=handles")
			actions = append(actions, "already_using_evidence_detail_handles")
		} else {
			clauses = append(clauses, "use evidence_detail=handles")
			actions = append(actions, "use_evidence_detail_handles")
		}
	}
	if _, ok := props["detail"]; ok {
		clauses = append(clauses, "use a compact detail mode (for example detail=summary or detail=handles)")
		actions = append(actions, "use_compact_detail")
	}
	if _, ok := props["max_depth"]; ok {
		clauses = append(clauses, "lower max_depth")
		actions = append(actions, "lower_max_depth")
	}
	if _, ok := props["token_budget"]; ok {
		clauses = append(clauses, "set a smaller token_budget")
		actions = append(actions, "lower_token_budget")
	}
	if _, hasRel := props["relationship_type"]; hasRel || hasProp(props, "relationship_types") || hasProp(props, "direction") {
		clauses = append(clauses, "request a single relationship_type or direction")
		actions = append(actions, "narrow_relationship_filter")
	}
	if _, ok := props["fields"]; ok {
		clauses = append(clauses, "pass fields to return only the item fields you need")
		actions = append(actions, "select_fields")
	}
	if hasAnyProp(props, overBudgetScopeFilterProps) {
		clauses = append(clauses, "add narrower scope/filter arguments")
		actions = append(actions, "narrow_scope_or_filters")
	}
	if len(suggested) > 0 {
		clauses = append(clauses, "call narrower tools: "+strings.Join(suggested, ", "))
		actions = append(actions, "use_narrower_tools")
	}
	if len(clauses) == 0 {
		clauses = append(clauses, "narrow the target selector or query a count/summary tool first")
		actions = append(actions, "narrow_scope_or_filters")
	}

	guidance := "response exceeded the MCP response budget; " + strings.Join(clauses, "; ")
	switch toolName {
	case "search_entity_content", "find_symbol", "inspect_code_inventory":
		guidance += "; a row with source_cache_clipped=true has a clipped body, so call get_entity_content for its full text"
	}

	hint := map[string]any{
		"tool":    toolName,
		"summary": guidance,
		"actions": actions,
	}
	if len(suggested) > 0 {
		hint["suggested_tools"] = suggested
	}
	return guidance, hint
}

func ecosystemDepGraphOverBudgetRecovery(suggested []string) (string, map[string]any) {
	const toolName = "get_ecosystem_dependency_graph"
	clauses := []string{
		"set include_edges: false (omits verbose edges[] while preserving compact dependencies[])",
		"set include_summaries: false",
		"filter repositories with match: [\"...\"]",
		"or paginate with a lower limit (1..500, default 200) and pass data.next_cursor as cursor on subsequent pages",
	}
	actions := []string{
		"disable_include_edges",
		"disable_include_summaries",
		"filter_with_match",
		"lower_limit_and_paginate_cursor",
	}
	if len(suggested) > 0 {
		clauses = append(clauses, "call narrower tools: "+strings.Join(suggested, ", "))
		actions = append(actions, "use_narrower_tools")
	}
	guidance := "response exceeded the MCP response budget; " + strings.Join(clauses, "; ")
	hint := map[string]any{
		"tool":    toolName,
		"summary": guidance,
		"actions": actions,
		"recommended_arguments": map[string]any{
			"include_edges":     false,
			"include_summaries": false,
			"limit":             100,
		},
	}
	if len(suggested) > 0 {
		hint["suggested_tools"] = suggested
	}
	return guidance, hint
}

func schemaProperties(raw any) map[string]any {
	schema, ok := raw.(map[string]any)
	if !ok || schema == nil {
		return nil
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		return nil
	}
	return props
}

func hasProp(props map[string]any, key string) bool {
	if props == nil {
		return false
	}
	_, ok := props[key]
	return ok
}

func hasAnyProp(props map[string]any, keys []string) bool {
	for _, k := range keys {
		if hasProp(props, k) {
			return true
		}
	}
	return false
}
