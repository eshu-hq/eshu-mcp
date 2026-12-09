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
		fmt.Sprintf("code impact: %d finding(s)", intVal(code, "total_findings")),
		fmt.Sprintf("cloud findings: %d", intVal(cloud, "total_findings")),
		fmt.Sprintf("toxic hosts: %d", intVal(toxic, "unique_hosts")),
		fmt.Sprintf("secret candidates: %d", intVal(secrets, "candidate_count")),
		fmt.Sprintf("collectors: %d/%d live", intVal(collectors, "live"), intVal(collectors, "total")),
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
