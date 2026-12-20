// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

// Ported from go/internal/mcp/security/{tools.go,routes.go} at eshu-hq/eshu#12396
// (b6c9244e4a0b) and extended for eshu-hq/eshu#12406 (9759df51a618) and
// eshu-hq/eshu-mcp#106 (Wave 2-B of eshu-hq/eshu#12415): only the tool-name
// constants and schema-declared filter key lists the route selector and schema
// parity tests need. The served definitions (descriptions and input schemas)
// live in contracts/tool-registry/v1/tool_definitions.json so the JSON contract
// stays the single source of advertised truth.

// ToolName is the read-only MCP tool for pre-materialized toxic exposure combinations.
const ToolName = "list_toxic_exposure_combinations"

// FindingsToolName is the read-only MCP tool for materialized cloud security findings.
const FindingsToolName = "list_security_findings"

// FindingsSummaryToolName is the read-only MCP tool for grouped cloud security finding counts.
const FindingsSummaryToolName = "count_security_findings"

// FindingsCoverageToolName is the read-only MCP tool for the per-(account, region, service) scan coverage matrix.
const FindingsCoverageToolName = "get_security_findings_coverage"

// CloudTrailActivityToolName is the read-only MCP tool for stored finding-anchored CloudTrail activity summaries.
const CloudTrailActivityToolName = "get_security_cloudtrail_activity"

// CVECorrelationToolName is the read-only MCP tool for end-to-end CVE correlation.
const CVECorrelationToolName = "correlate_cve_end_to_end"

// PostureToolName is the read-only MCP tool for composite DevSecOps security posture.
const PostureToolName = "get_devsecops_posture"

// RemediationToolName is the read-only MCP tool for ranked top DevSecOps remediation actions.
const RemediationToolName = "rank_remediation_actions"

// ComputePostureSummaryToolName is the fleet compute vulnerability posture rollup MCP tool.
const ComputePostureSummaryToolName = "count_compute_posture"

// ComputePostureListToolName is the per-resource fleet compute vulnerability posture MCP tool.
const ComputePostureListToolName = "list_compute_posture"

// RemediationProgressToolName is the longitudinal remediation progress and Jira ticket verification MCP tool.
const RemediationProgressToolName = "get_security_remediation_progress"

// TrustedAdvisorChecksSummaryToolName summarizes AWS Trusted Advisor checks.
const TrustedAdvisorChecksSummaryToolName = "count_trusted_advisor_checks"

// TrustedAdvisorChecksListToolName lists bounded AWS Trusted Advisor checks.
const TrustedAdvisorChecksListToolName = "list_trusted_advisor_checks"

// TrustedAdvisorResourcesListToolName lists bounded flagged AWS Trusted Advisor resources.
const TrustedAdvisorResourcesListToolName = "list_trusted_advisor_resources"

// SecurityGroupRulesListToolName lists structured AWS security-group rules
// with public-exposure classification (eshu#13061).
const SecurityGroupRulesListToolName = "list_security_group_rules"

// FilterKeys lists the exact query parameter keys declared for
// list_toxic_exposure_combinations.
var FilterKeys = []string{
	"account",
	"environment",
	"min_factors",
	"severity",
	"limit",
	"offset",
}

// FindingsFilterKeys lists the exact query parameter keys declared for
// list_security_findings.
var FindingsFilterKeys = []string{
	"account_id",
	"region",
	"source_service",
	"category",
	"finding_type",
	"since",
	"until",
	"first_seen_since",
	"first_seen_until",
	"remote_ip",
	"principal_arn",
	"access_key_id",
	"role_session_name",
	"include_samples",
	"q",
	"sort",
	"severity",
	"status",
	"exploit_available",
	"fix_available",
	"deduped_only",
	"view",
	"resource",
	"paged",
	"limit",
	"offset",
}

// FindingsSummaryFilterKeys lists the exact query parameter keys declared for
// count_security_findings.
var FindingsSummaryFilterKeys = []string{
	"group_by",
	"sort",
	"account_id",
	"region",
	"source_service",
	"category",
	"finding_type",
	"since",
	"until",
	"first_seen_since",
	"first_seen_until",
	"remote_ip",
	"principal_arn",
	"access_key_id",
	"role_session_name",
	"include_samples",
	"severity",
	"status",
	"exploit_available",
	"fix_available",
	"deduped_only",
	"limit",
	"offset",
}

// FindingsCoverageFilterKeys lists the exact query parameter keys declared for
// get_security_findings_coverage.
var FindingsCoverageFilterKeys = []string{
	"account_id",
	"region",
	"source_service",
	"status",
	"limit",
	"offset",
}

// CloudTrailActivityFilterKeys lists the exact query parameter keys declared
// for get_security_cloudtrail_activity.
var CloudTrailActivityFilterKeys = []string{
	"finding_uid",
	"account_id",
	"region",
	"anchor_kind",
	"anchor_value",
	"limit",
	"offset",
}

// PostureFilterKeys lists the exact query parameter keys declared for
// get_devsecops_posture.
var PostureFilterKeys = []string{
	"account_id",
	"environment",
}

// RemediationFilterKeys lists the exact query parameter keys declared for
// rank_remediation_actions.
var RemediationFilterKeys = []string{
	"limit",
	"account_id",
	"environment",
}

// ComputePostureSummaryFilterKeys lists the exact query parameter keys declared
// for count_compute_posture.
var ComputePostureSummaryFilterKeys = []string{
	"account_id",
	"env",
	"region",
	"resource_type",
	"platform",
	"eol_only",
	"exposure_tier",
	"has_public_exploit",
	"fix_available",
	"image_digest",
	"scan_status",
	"group_by",
	"limit",
}

// ComputePostureListFilterKeys lists the exact query parameter keys declared
// for list_compute_posture.
var ComputePostureListFilterKeys = []string{
	"account_id",
	"env",
	"region",
	"resource_type",
	"platform",
	"eol_only",
	"exposure_tier",
	"has_public_exploit",
	"fix_available",
	"image_digest",
	"scan_status",
	"limit",
	"offset",
}

// RemediationProgressFilterKeys lists the exact query parameter keys declared
// for get_security_remediation_progress.
var RemediationProgressFilterKeys = []string{
	"account_id",
	"region",
	"resource_type",
	"cve_id",
	"project_key",
	"baseline_date",
	"baseline_window_days",
	"current_date",
	"max_deltas",
	"max_tickets",
}

// TrustedAdvisorChecksSummaryFilterKeys lists the exact query parameter keys
// declared for count_trusted_advisor_checks.
var TrustedAdvisorChecksSummaryFilterKeys = []string{
	"account_id",
	"check_id",
	"status",
	"source",
	"aws_service",
	"category",
	"group_by",
	"limit",
}

// TrustedAdvisorChecksListFilterKeys lists the exact query parameter keys
// declared for list_trusted_advisor_checks.
var TrustedAdvisorChecksListFilterKeys = []string{
	"account_id",
	"check_id",
	"status",
	"source",
	"aws_service",
	"category",
	"limit",
	"offset",
}

// TrustedAdvisorResourcesListFilterKeys lists the exact query parameter keys
// declared for list_trusted_advisor_resources.
var TrustedAdvisorResourcesListFilterKeys = []string{
	"account_id",
	"check_id",
	"status",
	"target_resource_id",
	"resource_arn",
	"include_excluded",
	"limit",
	"offset",
}

// SecurityGroupRulesListFilterKeys lists the exact query parameter keys
// declared for list_security_group_rules, matching core sgRulesKeys at
// 2d6bff996b (go/internal/mcp/security/routes.go).
var SecurityGroupRulesListFilterKeys = []string{
	"account_id",
	"region",
	"vpc_id",
	"security_group_id",
	"security_group_name",
	"direction",
	"protocol",
	"port",
	"peer_kind",
	"public_only",
	"is_public",
	"exposure_class",
	"cidr_scope",
	"limit",
	"cursor",
}
