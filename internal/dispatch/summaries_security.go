// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"strings"
)

// summarizeSecurityFindingsSummary renders a compact, deterministic summary for
// count_security_findings (GET /api/v0/security/findings/summary).
func summarizeSecurityFindingsSummary(data map[string]any) string {
	if data == nil {
		return ""
	}
	_, hasTotal := data["total_findings"]
	_, hasGroups := data["groups"]
	if !hasTotal && !hasGroups {
		return ""
	}
	groupBy := stringVal(data, "group_by")
	if groupBy == "" {
		groupBy = "account_id"
	}
	total := intVal(data, "total_findings")
	groups := mcpSliceLen(data, "groups")
	totals := mcpMapField(data, "totals")

	summary := fmt.Sprintf("%d cloud security finding(s) across %d %s group(s)", total, groups, clampField(groupBy))
	if totals != nil {
		summary += fmt.Sprintf(
			" (exploit_available: %d, fix_available: %d, cross_tool_deduped: %d)",
			intVal(totals, "exploit_available"),
			intVal(totals, "fix_available"),
			intVal(totals, "cross_tool_deduped"),
		)
	}
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}

// summarizeCVECorrelation renders a compact, deterministic summary for
// correlate_cve_end_to_end (GET /api/v0/security/cve/{cve_id}/correlation).
func summarizeCVECorrelation(data map[string]any) string {
	if data == nil {
		return ""
	}
	cveID := stringVal(data, "cve_id")
	if cveID == "" {
		cveID = "CVE"
	}
	summaryMap := mcpMapField(data, "summary")
	if summaryMap == nil {
		return ""
	}
	parts := []string{
		fmt.Sprintf(
			"%s — %d code repo(s), %d alert(s), %d image(s), %d cloud finding(s), %d toxic host(s)",
			clampField(cveID),
			intVal(summaryMap, "code_repos_count"),
			intVal(summaryMap, "alerts_count"),
			intVal(summaryMap, "container_images_count"),
			intVal(summaryMap, "cloud_findings_count"),
			intVal(summaryMap, "toxic_hosts_count"),
		),
		fmt.Sprintf("code+cloud overlap: %t", boolVal(summaryMap, "correlates_code_and_cloud")),
	}
	if bridges := mcpSliceLen(data, "missing_bridges"); bridges > 0 {
		parts = append(parts, fmt.Sprintf("%d missing bridge(s)", bridges))
	}
	return strings.Join(parts, "; ")
}

// postureSectionAvailable reports whether a posture domain map is present and
// not explicitly marked unavailable ("available": false).
func postureSectionAvailable(section map[string]any) bool {
	if section == nil {
		return false
	}
	if raw, ok := section["available"]; ok {
		if avail, isBool := raw.(bool); isBool && !avail {
			return false
		}
	}
	return true
}

func formatPostureSection(section map[string]any, unavailable string, render func(map[string]any) string) string {
	if !postureSectionAvailable(section) {
		return unavailable
	}
	return render(section)
}

// summarizeDevSecOpsPosture renders a compact, deterministic summary for
// get_devsecops_posture (GET /api/v0/security/posture).
func summarizeDevSecOpsPosture(data map[string]any) string {
	if data == nil {
		return ""
	}
	code := mcpMapField(data, "code_supply_chain")
	cloud := mcpMapField(data, "cloud_findings")
	toxic := mcpMapField(data, "toxic_hosts")
	secrets := mcpMapField(data, "hardcoded_secrets")
	collectors := mcpMapField(data, "collector_readiness")
	if code == nil && cloud == nil && toxic == nil && secrets == nil && collectors == nil {
		return ""
	}
	parts := []string{
		formatPostureSection(code, "code supply chain: unavailable", func(s map[string]any) string {
			return fmt.Sprintf("code impact: %d finding(s)", intVal(s, "total_findings"))
		}),
		formatPostureSection(cloud, "cloud findings: unavailable", func(s map[string]any) string {
			return fmt.Sprintf("cloud findings: %d", intVal(s, "total_findings"))
		}),
		formatPostureSection(toxic, "toxic hosts: unavailable", func(s map[string]any) string {
			return fmt.Sprintf("toxic hosts: %d", intVal(s, "unique_hosts"))
		}),
		formatPostureSection(secrets, "secret candidates: unavailable", func(s map[string]any) string {
			return fmt.Sprintf("secret candidates: %d", intVal(s, "candidate_count"))
		}),
		formatPostureSection(collectors, "collectors: unavailable", func(s map[string]any) string {
			return fmt.Sprintf("collectors: %d/%d live", intVal(s, "live"), intVal(s, "total"))
		}),
	}
	return "posture — " + strings.Join(parts, ", ")
}

// summarizeRemediationActions renders a compact, deterministic summary for
// rank_remediation_actions (GET /api/v0/security/remediation/top-actions).
func summarizeRemediationActions(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, ok := data["actions"]; !ok {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "actions")
	}
	totalCandidates := intVal(data, "total_candidates")
	summary := fmt.Sprintf("%d ranked remediation action(s) of %d candidate(s)", count, totalCandidates)
	if actions, ok := data["actions"].([]any); ok && len(actions) > 0 {
		if first, ok := actions[0].(map[string]any); ok {
			if title := stringVal(first, "title"); title != "" {
				summary += fmt.Sprintf("; top: %s (score %d)", clampField(title), intVal(first, "score"))
			}
		}
	}
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}

// summarizeSecurityFindingsCoverage renders a compact, deterministic summary
// for get_security_findings_coverage (GET /api/v0/security/findings/coverage).
func summarizeSecurityFindingsCoverage(data map[string]any) string {
	if data == nil {
		return ""
	}
	_, hasRows := data["rows"]
	summaryMap := mcpMapField(data, "summary")
	if !hasRows && summaryMap == nil {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "rows")
	}
	totalCount := intVal(data, "total_count")
	if totalCount < count {
		totalCount = count
	}
	summary := fmt.Sprintf("%d/%d AWS security coverage row(s)", count, totalCount)
	if summaryMap != nil {
		summary += fmt.Sprintf(
			" across %d account(s), %d region(s)",
			intVal(summaryMap, "accounts_observed"),
			intVal(summaryMap, "regions_observed"),
		)
	}
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}

// summarizeSecurityCloudTrailActivity renders a compact, deterministic summary
// for get_security_cloudtrail_activity (GET /api/v0/security/cloudtrail/activity).
func summarizeSecurityCloudTrailActivity(data map[string]any) string {
	if data == nil {
		return ""
	}
	status := stringVal(data, "status")
	_, hasSummaries := data["summaries"]
	if status == "" && !hasSummaries {
		return ""
	}
	if status == "NOT_OBSERVED" {
		reason := stringVal(data, "reason")
		if reason != "" {
			return fmt.Sprintf("CloudTrail activity NOT_OBSERVED (%s)", clampField(reason))
		}
		return "CloudTrail activity NOT_OBSERVED"
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "summaries")
	}
	summary := fmt.Sprintf("%d CloudTrail activity summary(s)", count)
	if boolVal(data, "truncated") {
		summary += " (truncated)"
	}
	return summary
}
