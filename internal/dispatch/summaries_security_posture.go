// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "fmt"

// summarizeComputePostureSummary renders a compact, deterministic summary for
// count_compute_posture (GET /api/v0/security/compute-posture/summary).
func summarizeComputePostureSummary(data map[string]any) string {
	if data == nil {
		return ""
	}
	totals := mcpMapField(data, "totals")
	_, hasGroups := data["groups"]
	if totals == nil && !hasGroups {
		return ""
	}
	groupBy := stringVal(data, "group_by")
	groups := mcpSliceLen(data, "groups")

	totalResources := intVal(totals, "total_resources")
	eolResources := intVal(totals, "eol_resources")
	withExploit := intVal(totals, "with_public_exploit")
	withFix := intVal(totals, "with_fix_available")
	criticalCount := intVal(totals, "critical_count")

	summary := fmt.Sprintf(
		"%d compute resource(s) (eol: %d, public_exploit: %d, fix_available: %d, critical_findings: %d)",
		totalResources,
		eolResources,
		withExploit,
		withFix,
		criticalCount,
	)
	if groupBy != "" {
		summary += fmt.Sprintf(" across %d %s group(s)", groups, clampField(groupBy))
	} else if groups > 0 {
		summary += fmt.Sprintf(" across %d group(s)", groups)
	}
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}

// summarizeComputePostureList renders a compact summary for list_compute_posture
// (GET /api/v0/security/compute-posture), preserving canonical pagination text
// whenever pagination metadata is present.
func summarizeComputePostureList(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, hasPag := data["pagination"].(map[string]any); hasPag {
		if pag := summarizePagination(data); pag != "" {
			return pag
		}
	}
	if _, ok := data["items"]; !ok {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "items")
	}
	summary := fmt.Sprintf("Returned %d compute posture resource(s)", count)
	if first := mcpFirstStringInSlice(data, "items", "resource_id"); first != "" {
		summary += fmt.Sprintf(" (first: %s)", clampField(first))
	}
	if boolVal(data, "truncated") {
		summary += "; truncated"
	}
	return summary + "."
}

// summarizeSecurityRemediationProgress renders a compact, deterministic summary
// for get_security_remediation_progress (GET /api/v0/security/remediation/progress).
func summarizeSecurityRemediationProgress(data map[string]any) string {
	if data == nil {
		return ""
	}
	buckets := mcpMapField(data, "delta_buckets")
	totals := mcpMapField(data, "totals")
	if buckets == nil && totals == nil {
		return ""
	}
	patched := intVal(buckets, "patched_on_active_resource")
	retired := intVal(buckets, "closed_resource_replaced_or_retired")
	unverified := intVal(buckets, "closed_scan_stopped_unverified")
	newlyIntro := intVal(buckets, "newly_introduced")
	if buckets == nil && totals != nil {
		patched = intVal(totals, "patched_on_active_count")
		retired = intVal(totals, "closed_replaced_or_retired_count")
		unverified = intVal(totals, "closed_scan_stopped_unverified_count")
		newlyIntro = intVal(totals, "newly_introduced_count")
	}

	summary := fmt.Sprintf(
		"remediation progress — patched: %d, replaced/retired: %d, scan_stopped_unverified: %d, newly_introduced: %d",
		patched,
		retired,
		unverified,
		newlyIntro,
	)
	if warnings := mcpSliceLen(data, "scan_lapse_warnings"); warnings > 0 {
		summary += fmt.Sprintf("; %d scan-lapse warning(s)", warnings)
	}
	if verdicts := mcpSliceLen(data, "ticket_verdicts"); verdicts > 0 {
		summary += fmt.Sprintf("; %d ticket verdict(s)", verdicts)
	}
	if unticketed := mcpSliceLen(data, "unticketed_exposures"); unticketed > 0 {
		summary += fmt.Sprintf("; %d unticketed exposure(s)", unticketed)
	}
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}

// summarizeTrustedAdvisorChecksSummary renders a compact, deterministic summary
// for count_trusted_advisor_checks (GET /api/v0/security/trusted-advisor/checks/summary).
func summarizeTrustedAdvisorChecksSummary(data map[string]any) string {
	if data == nil {
		return ""
	}
	sumMap := mcpMapField(data, "summary")
	_, hasGroups := data["groups"]
	if sumMap == nil && !hasGroups {
		return ""
	}
	groupBy := stringVal(data, "group_by")
	groups := mcpSliceLen(data, "groups")

	summary := fmt.Sprintf(
		"%d Trusted Advisor check(s) (error: %d, warning: %d, ok: %d; affected error resources: %d, warning resources: %d)",
		intVal(sumMap, "total_checks"),
		intVal(sumMap, "error_checks"),
		intVal(sumMap, "warning_checks"),
		intVal(sumMap, "ok_checks"),
		intVal(sumMap, "total_error_resources"),
		intVal(sumMap, "total_warning_resources"),
	)
	if groupBy != "" {
		summary += fmt.Sprintf(" across %d %s group(s)", groups, clampField(groupBy))
	} else if groups > 0 {
		summary += fmt.Sprintf(" across %d group(s)", groups)
	}
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}

// summarizeTrustedAdvisorChecksList renders a compact summary for
// list_trusted_advisor_checks (GET /api/v0/security/trusted-advisor/checks),
// preserving canonical pagination text whenever pagination metadata is present.
func summarizeTrustedAdvisorChecksList(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, hasPag := data["pagination"].(map[string]any); hasPag {
		if pag := summarizePagination(data); pag != "" {
			return pag
		}
	}
	if _, ok := data["checks"]; !ok {
		return ""
	}
	return summarizeFleetList(data, "checks", "Trusted Advisor check(s)", "name")
}

// summarizeTrustedAdvisorResourcesList renders a compact summary for
// list_trusted_advisor_resources (GET /api/v0/security/trusted-advisor/resources),
// preserving canonical pagination text whenever pagination metadata is present.
func summarizeTrustedAdvisorResourcesList(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, hasPag := data["pagination"].(map[string]any); hasPag {
		if pag := summarizePagination(data); pag != "" {
			return pag
		}
	}
	if _, ok := data["resources"]; !ok {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "resources")
	}
	summary := fmt.Sprintf("Returned %d Trusted Advisor flagged resource(s)", count)
	first := mcpFirstStringInSlice(data, "resources", "target_resource_id")
	if first == "" {
		first = mcpFirstStringInSlice(data, "resources", "resource_id")
	}
	if first != "" {
		summary += fmt.Sprintf(" (first: %s)", clampField(first))
	}
	if boolVal(data, "truncated") {
		summary += "; truncated"
	}
	return summary + "."
}

// summarizeSSMHostInventorySummary renders a compact, deterministic summary for
// count_ssm_host_inventory (GET /api/v0/cloud/ssm-host-inventory/summary).
func summarizeSSMHostInventorySummary(data map[string]any) string {
	if data == nil {
		return ""
	}
	_, hasTotal := data["total_hosts"]
	_, hasGroups := data["groups"]
	if !hasTotal && !hasGroups {
		return ""
	}
	groupBy := stringVal(data, "group_by")
	groups := mcpSliceLen(data, "groups")

	summary := fmt.Sprintf(
		"%d SSM managed host(s) (eol: %d, support_ending: %d, supported: %d, unknown_eol: %d)",
		intVal(data, "total_hosts"),
		intVal(data, "eol_hosts"),
		intVal(data, "support_ending_hosts"),
		intVal(data, "supported_hosts"),
		intVal(data, "unknown_eol_hosts"),
	)
	if groupBy != "" {
		summary += fmt.Sprintf(" across %d %s group(s)", groups, clampField(groupBy))
	} else if groups > 0 {
		summary += fmt.Sprintf(" across %d group(s)", groups)
	}
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}
