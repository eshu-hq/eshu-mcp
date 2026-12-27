// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import "slices"

var (
	kindsGit           = []string{"git"}
	kindsAWS           = []string{"aws"}
	kindsCloud         = []string{"aws", "azure", "gcp", "cloudflare"}
	kindsCloudIaC      = []string{"aws", "azure", "gcp", "cloudflare", "terraform_state"}
	kindsTFState       = []string{"terraform_state"}
	kindsK8s           = []string{"kubernetes_live"}
	kindsOCI           = []string{"oci_registry"}
	kindsPkgRegistry   = []string{"package_registry"}
	kindsVulnIntel     = []string{"vulnerability_intelligence"}
	kindsSBOM          = []string{"sbom_attestation"}
	kindsSecurityAlert = []string{"security_alert"}
	kindsCICD          = []string{"ci_cd_run"}
	kindsPagerDuty     = []string{"pagerduty"}
	kindsJira          = []string{"jira"}
	kindsScanner       = []string{"scanner_worker"}
	kindsDocumentation = []string{"documentation"}
	kindsSemantic      = []string{"semantic_extraction"}
	kindsVault         = []string{"vault_live"}
	kindsSecretsIAM    = []string{"vault_live", "kubernetes_live", "aws"}
	kindsObservability = []string{"prometheus_mimir", "tempo", "grafana", "loki"}
	kindsDevSecOps     = []string{"git", "aws", "vulnerability_intelligence", "security_alert"}
)

// toolCollectorKinds maps each domain tool to the canonical Eshu collector_kind
// family or families that populate its data. Platform status, catalog, and
// generic graph-inspection tools are intentionally omitted and report "unknown"
// so they are never softly downranked when a domain collector is disabled.
var toolCollectorKinds = map[string][]string{
	// Code, repository, symbol, and service intelligence (git collector).
	"detect_changes":                        kindsGit,
	"get_repo_map":                          kindsGit,
	"find_code":                             kindsGit,
	"find_symbol":                           kindsGit,
	"inspect_code_inventory":                kindsGit,
	"investigate_import_dependencies":       kindsGit,
	"inspect_call_graph_metrics":            kindsGit,
	"trace_route_callers":                   kindsGit,
	"investigate_code_topic":                kindsGit,
	"investigate_hardcoded_secrets":         kindsGit,
	"get_code_relationship_story":           kindsGit,
	"analyze_code_relationships":            kindsGit,
	"find_dead_code":                        kindsGit,
	"investigate_dead_code":                 kindsGit,
	"find_cross_repo_dead_code":             kindsGit,
	"calculate_cyclomatic_complexity":       kindsGit,
	"find_most_complex_functions":           kindsGit,
	"inspect_code_quality":                  kindsGit,
	"find_code_divergence":                  kindsGit,
	"investigate_code_divergence":           kindsGit,
	"report_code_divergence":                kindsGit,
	"list_indexed_repositories":             kindsGit,
	"get_repository_stats":                  kindsGit,
	"execute_language_query":                kindsGit,
	"find_function_call_chain":              kindsGit,
	"compare_code_paths":                    kindsGit,
	"dispatch_taint_path":                   kindsGit,
	"dispatch_reaching_def":                 kindsGit,
	"dispatch_cfg_summary":                  kindsGit,
	"dispatch_pdg_summary":                  kindsGit,
	"count_repositories_by_language":        kindsGit,
	"list_repositories_by_language":         kindsGit,
	"get_repository_language_inventory":     kindsGit,
	"investigate_contract_impact":           kindsGit,
	"investigate_deployment_config":         kindsGit,
	"find_blast_radius":                     kindsGit,
	"get_repo_summary":                      kindsGit,
	"get_repo_context":                      kindsGit,
	"get_repo_working_context":              kindsGit,
	"get_ecosystem_dependency_graph":        kindsGit,
	"list_repository_manifest_dependencies": kindsGit,
	"analyze_pre_change_impact":             kindsGit,
	"plan_developer_change":                 kindsGit,
	"get_repo_story":                        kindsGit,
	"get_repository_coverage":               kindsGit,
	"explain_dependency_path":               kindsGit,
	"find_change_surface":                   kindsGit,
	"investigate_change_surface":            kindsGit,
	"list_codeowners_ownership":             kindsGit,
	"list_service_catalog_correlations":     kindsGit,
	"get_repository_freshness":              kindsGit,
	"get_service_changed_since":             kindsGit,
	"get_workload_context":                  kindsGit,
	"get_workload_story":                    kindsGit,
	"get_service_context":                   kindsGit,
	"get_service_story":                     kindsGit,
	"list_service_api_endpoints":            kindsGit,
	"list_service_downstream_consumers":     kindsGit,
	"investigate_service":                   kindsGit,
	"get_service_intelligence_report":       kindsGit,
	"get_file_content":                      kindsGit,
	"get_file_lines":                        kindsGit,
	"get_entity_content":                    kindsGit,
	"search_file_content":                   kindsGit,
	"search_entity_content":                 kindsGit,
	"export_deployable_unit_packet":         kindsGit,
	"list_repository_files":                 kindsGit,
	"list_runtime_version_declarations":     kindsGit,
	"search_dockerfile_installs":            kindsGit,
	"search_php_configuration":              kindsGit,
	"list_terraform_providers":              kindsGit,
	"list_terraform_modules":                kindsGit,
	"list_deployment_config_inventory":      kindsGit,

	// AWS-specific security, host, and runtime drift tools.
	"list_aws_runtime_drift_findings":   kindsAWS,
	"list_ssm_host_inventory":           kindsAWS,
	"count_ssm_host_inventory":          kindsAWS,
	"list_toxic_exposure_combinations":  kindsAWS,
	"investigate_host_blast_radius":     kindsAWS,
	"list_security_findings":            kindsAWS,
	"count_security_findings":           kindsAWS,
	"get_security_findings_coverage":    kindsAWS,
	"get_security_cloudtrail_activity":  kindsAWS,
	"count_compute_posture":             kindsAWS,
	"list_compute_posture":              kindsAWS,
	"get_security_remediation_progress": {"aws", "jira"},
	"count_trusted_advisor_checks":      kindsAWS,
	"list_trusted_advisor_checks":       kindsAWS,
	"list_trusted_advisor_resources":    kindsAWS,
	"list_security_group_rules":         kindsAWS,

	// Multi-cloud inventory, DNS, drift, and runtime tracing tools.
	"list_cloud_resources":              kindsCloud,
	"count_cloud_resources":             kindsCloud,
	"list_cloud_resource_types":         kindsCloud,
	"list_cloud_resource_relationships": kindsCloud,
	"list_cloud_resource_inventory":     kindsCloud,
	"list_cloud_runtime_drift_findings": kindsCloud,
	"export_cloud_runtime_drift_packet": kindsCloud,
	"list_dns_records":                  kindsCloud,
	"find_infra_resources":              kindsCloud,
	"count_infra_resources":             kindsCloud,
	"get_infra_resource_inventory":      kindsCloud,
	"investigate_resource":              kindsCloud,
	"analyze_infra_relationships":       kindsCloud,
	"compare_environments":              kindsCloud,
	"compose_replatforming_plan":        kindsCloud,
	"get_replatforming_rollups":         kindsCloud,
	"trace_deployment_chain":            kindsCloud,
	"trace_exposure_path":               kindsCloud,
	"trace_resource_to_code":            kindsCloud,

	// Cross cloud + Terraform state tools.
	"find_unmanaged_resources":       kindsCloudIaC,
	"find_unmanaged_resource_owners": kindsCloudIaC,
	"propose_terraform_import_plan":  kindsCloudIaC,
	"trace_repo_to_infrastructure":   kindsCloudIaC,

	// Terraform state / IaC management tools.
	"list_iac_resources":                         kindsTFState,
	"list_terraform_config_state_drift_findings": kindsTFState,
	"find_dead_iac":                              kindsTFState,
	"get_iac_management_status":                  kindsTFState,
	"explain_iac_management_status":              kindsTFState,

	// Live Kubernetes cluster tools.
	"list_kubernetes_resources":    kindsK8s,
	"count_kubernetes_resources":   kindsK8s,
	"get_kubernetes_topology":      kindsK8s,
	"list_kubernetes_correlations": kindsK8s,

	// Container / OCI registry tools.
	"list_container_image_identities":        kindsOCI,
	"list_container_image_tag_history":       kindsOCI,
	"count_container_image_identities":       kindsOCI,
	"get_container_image_identity_inventory": kindsOCI,
	"list_container_images":                  kindsOCI,

	// Package registry tools.
	"list_package_registry_packages":         kindsPkgRegistry,
	"list_package_registry_versions":         kindsPkgRegistry,
	"list_package_registry_dependencies":     kindsPkgRegistry,
	"list_package_registry_correlations":     kindsPkgRegistry,
	"count_package_registry_packages":        kindsPkgRegistry,
	"get_package_registry_package_inventory": kindsPkgRegistry,
	"list_package_dependency_chains":         kindsPkgRegistry,
	"list_dependencies":                      kindsPkgRegistry,

	// Vulnerability intelligence & supply-chain impact tools.
	"list_advisory_evidence":             kindsVulnIntel,
	"list_supply_chain_impact_findings":  kindsVulnIntel,
	"explain_supply_chain_impact":        kindsVulnIntel,
	"count_supply_chain_impact_findings": kindsVulnIntel,
	"get_supply_chain_impact_inventory":  kindsVulnIntel,
	"export_supply_chain_impact_packet":  kindsVulnIntel,
	"correlate_cve_end_to_end":           kindsVulnIntel,
	"list_advisories":                    kindsVulnIntel,
	"get_vulnerability_detail":           kindsVulnIntel,

	// SBOM & attestation attachment tools.
	"list_sbom_attestation_attachments":         kindsSBOM,
	"count_sbom_attestation_attachments":        kindsSBOM,
	"get_sbom_attestation_attachment_inventory": kindsSBOM,
	"list_sbom_components":                      kindsSBOM,

	// Security alert reconciliation tools.
	"list_security_alert_reconciliations":         kindsSecurityAlert,
	"count_security_alert_reconciliations":        kindsSecurityAlert,
	"get_security_alert_reconciliation_inventory": kindsSecurityAlert,
	"list_code_scanning_alerts":                   kindsSecurityAlert,
	"list_secret_scanning_alerts":                 kindsSecurityAlert,

	// CI/CD run correlation tools.
	"list_ci_cd_run_correlations":         kindsCICD,
	"count_ci_cd_run_correlations":        kindsCICD,
	"get_ci_cd_run_correlation_inventory": kindsCICD,
	"list_ci_cd_runs":                     kindsCICD,
	"list_ci_cd_deployments":              kindsCICD,

	// Incident & work-item collectors.
	"get_incident_context":     kindsPagerDuty,
	"list_incidents":           kindsPagerDuty,
	"list_pagerduty_services":  kindsPagerDuty,
	"list_escalation_policies": kindsPagerDuty,
	"get_oncall_schedule":      kindsPagerDuty,
	"list_work_item_evidence":  kindsJira,
	"list_work_items":          kindsJira,
	"get_work_item_detail":     kindsJira,

	// Scanner worker & admission tools.
	"get_vulnerability_scanner_read_contract": kindsScanner,
	"list_admission_decisions":                kindsScanner,

	// Documentation & semantic extraction collectors.
	"list_documentation_findings":                   kindsDocumentation,
	"list_documentation_facts":                      kindsDocumentation,
	"search_documentation":                          kindsDocumentation,
	"get_documentation_evidence_packet":             kindsDocumentation,
	"check_documentation_evidence_packet_freshness": kindsDocumentation,
	"count_documentation_findings":                  kindsDocumentation,
	"get_documentation_finding_inventory":           kindsDocumentation,
	"list_semantic_documentation_observations":      kindsSemantic,
	"list_semantic_code_hints":                      kindsSemantic,
	"search_semantic_context":                       kindsSemantic,
	"get_semantic_capability_status":                kindsSemantic,

	// Secrets, Vault, and IAM posture tools.
	"list_vault_inventory":                            kindsVault,
	"list_secrets_iam_secret_access_paths":            kindsVault,
	"list_secrets_iam_identity_trust_chains":          kindsSecretsIAM,
	"list_secrets_iam_privilege_posture_observations": kindsSecretsIAM,
	"list_secrets_iam_posture_gaps":                   kindsSecretsIAM,
	"count_secrets_iam_posture":                       kindsSecretsIAM,

	// Observability coverage tools.
	"list_observability_coverage_correlations": kindsObservability,
	"list_observability_dashboards":            kindsObservability,
	"list_observability_rules":                 kindsObservability,
	"list_observability_signals":               kindsObservability,

	// Composite DevSecOps tools.
	"get_devsecops_posture":    kindsDevSecOps,
	"rank_remediation_actions": kindsDevSecOps,
}

// ToolCollectorKinds returns a copy of the canonical collector_kind family names
// backing toolName, or nil when the tool is a platform/status/generic query tool
// not tied to a specific collector family.
func ToolCollectorKinds(toolName string) []string {
	kinds, ok := toolCollectorKinds[toolName]
	if !ok {
		return nil
	}
	return slices.Clone(kinds)
}

// ResolveToolReadiness resolves the aggregated collector_readiness badge for
// toolName from snap. When snap is empty or toolName has no mapped collector
// kinds, it returns ReadinessUnknown. For multi-kind tools, any live kind yields
// ReadinessLive, else any zero_observations kind yields ReadinessZeroObservations,
// else all disabled kinds yields ReadinessDisabled, otherwise ReadinessUnknown.
func ResolveToolReadiness(toolName string, snap ReadinessSnapshot) CollectorReadinessState {
	if len(snap) == 0 {
		return ReadinessUnknown
	}
	kinds, ok := toolCollectorKinds[toolName]
	if !ok || len(kinds) == 0 {
		return ReadinessUnknown
	}
	hasZero := false
	allDisabled := true
	for _, kind := range kinds {
		state, present := snap[kind]
		if !present {
			allDisabled = false
			continue
		}
		switch state {
		case ReadinessLive:
			return ReadinessLive
		case ReadinessZeroObservations:
			hasZero = true
			allDisabled = false
		case ReadinessDisabled:
			// Keep allDisabled true unless another kind overrides it.
		default:
			allDisabled = false
		}
	}
	if hasZero {
		return ReadinessZeroObservations
	}
	if allDisabled {
		return ReadinessDisabled
	}
	return ReadinessUnknown
}
