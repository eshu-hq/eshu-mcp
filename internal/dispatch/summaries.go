// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Ported from go/internal/mcp/summaries.go and summaries_families.go at 9922b49.
// query.* value helpers are local ports (see values.go); the map-only
// answer-metadata branch is kept because dispatch only ever sees JSON-decoded
// maps. See docs/internal/parity.md.

package dispatch

import (
	"fmt"
	"strings"
)

// Text summaries are a convenience layer for human readers only. The structured
// content and the embedded resource block remain the canonical source of truth.
// Every summary built here MUST be deterministic given its input and MUST stay
// within maxSummaryLength so that a rich result never expands into an unbounded
// string.

// maxSummaryLength caps every generated text summary. Summaries are a human
// convenience, not a transport, so they are clamped rather than allowed to grow
// with the result payload.
const maxSummaryLength = 600

// maxLimitationLength caps a single embedded limitation/reason fragment so one
// oversized field cannot dominate or blow the summary budget.
const maxLimitationLength = 120

// summarizeToolText returns a deterministic, bounded, human-readable summary for
// an envelope-backed tool response. It reads only from the already-parsed
// envelope (no new queries) and never mutates the structured content. Tools
// without a specific summarizer fall back to the generic envelope summary.
func summarizeToolText(toolName string, envelope *ResponseEnvelope) string {
	if envelope == nil {
		return "Eshu query completed."
	}
	if envelope.Error != nil {
		return clampSummary(summarizeEnvelopeError(envelope.Error))
	}

	data, ok := envelope.Data.(map[string]any)
	if !ok {
		data = nil
	}

	var body string
	switch toolName {
	case "get_service_story", "get_workload_story", "get_repo_story":
		body = summarizeServiceStory(data)
	case "get_repo_working_context":
		body = summarizeRepoWorkingContext(data)
	case "get_ecosystem_dependency_graph":
		body = summarizeEcosystemDependencyGraph(data)
	case "list_relationship_edges":
		body = summarizeRelationshipEdges(data)
	case "investigate_service":
		body = summarizeServiceInvestigation(data)
	case "get_incident_context":
		body = summarizeIncidentContext(data)
	case "build_evidence_citation_packet":
		body = summarizeCitationPacket(data)
	case "derive_visualization_packet":
		body = summarizeVisualizationPacket(data)
	case "analyze_code_relationships":
		body = summarizeCodeRelationships(data)
	case "count_security_findings":
		body = summarizeSecurityFindingsSummary(data)
	case "get_security_findings_coverage":
		body = summarizeSecurityFindingsCoverage(data)
	case "get_security_cloudtrail_activity":
		body = summarizeSecurityCloudTrailActivity(data)
	case "correlate_cve_end_to_end":
		body = summarizeCVECorrelation(data)
	case "get_devsecops_posture":
		body = summarizeDevSecOpsPosture(data)
	case "rank_remediation_actions":
		body = summarizeRemediationActions(data)
	case "list_observability_dashboards":
		body = summarizeFleetList(data, "dashboards", "observability dashboard(s)", "title")
	case "list_observability_rules":
		body = summarizeFleetList(data, "rules", "observability rule(s)", "title")
	case "list_observability_signals":
		body = summarizeFleetList(data, "signals", "observability signal(s)", "title")
	case "list_incidents":
		body = summarizeFleetList(data, "incidents", "incident(s)", "title")
	case "list_pagerduty_services":
		body = summarizeFleetList(data, "services", "PagerDuty service(s)", "name")
	case "list_escalation_policies":
		body = summarizeFleetList(data, "escalation_policies", "escalation policy(s)", "name")
	case "get_oncall_schedule":
		body = summarizeOnCallScheduleList(data)
	case "list_container_images":
		body = summarizeFleetList(data, "images", "container image(s)", "digest")
	case "list_package_dependency_chains":
		body = summarizeFleetList(data, "chains", "package dependency chain(s)", "package_name")
	case "list_dependencies":
		body = summarizeFleetList(data, "dependencies", "package dependency edge(s)", "related_package")
	case "list_repository_manifest_dependencies":
		body = summarizeFleetList(data, "dependencies", "declared manifest dependency(s)", "package_name")
	case "list_advisories":
		body = summarizeFleetList(data, "advisories", "advisory(s)", "advisory_key")
	case "get_vulnerability_detail":
		body = summarizeVulnerabilityDetail(data)
	case "list_sbom_components":
		body = summarizeFleetList(data, "components", "SBOM component(s)", "purl")
	case "list_code_scanning_alerts":
		body = summarizeFleetList(data, "alerts", "code scanning alert(s)", "rule_id")
	case "list_secret_scanning_alerts":
		// secret_type is the detector pattern id, never a secret value; no
		// other alert field (location, commit, URL) reaches the summary.
		body = summarizeFleetList(data, "alerts", "metadata-only secret scanning alert(s)", "secret_type")
	case "list_ci_cd_runs":
		body = summarizeFleetList(data, "runs", "CI/CD run(s)", "workflow_name")
	case "list_ci_cd_deployments":
		body = summarizeFleetList(data, "deployments", "CI/CD deployment(s)", "environment")
	case "list_vault_inventory":
		// entity_key is a structural Vault object identifier, never a secret
		// value, token, lease, credential, raw IAM ARN, or ServiceAccount name.
		body = summarizeFleetList(data, "items", "Vault inventory object(s)", "entity_key")
	case "list_work_items":
		body = summarizeFleetList(data, "items", "work item(s)", "work_item_key")
	case "get_work_item_detail":
		body = summarizeWorkItemDetail(data)
	case "search_documentation":
		body = summarizeDocumentationSearch(data)
	case "resolve_resource_owners":
		body = summarizeOwnershipResolve(data)
	case "count_compute_posture":
		body = summarizeComputePostureSummary(data)
	case "list_compute_posture":
		body = summarizeComputePostureList(data)
	case "get_security_remediation_progress":
		body = summarizeSecurityRemediationProgress(data)
	case "count_trusted_advisor_checks":
		body = summarizeTrustedAdvisorChecksSummary(data)
	case "list_trusted_advisor_checks":
		body = summarizeTrustedAdvisorChecksList(data)
	case "list_trusted_advisor_resources":
		body = summarizeTrustedAdvisorResourcesList(data)
	case "count_ssm_host_inventory":
		body = summarizeSSMHostInventorySummary(data)
	case "list_cloud_resource_types":
		body = summarizeCloudResourceTypes(data)
	case "list_cloud_resource_relationships":
		body = summarizeCloudResourceRelationships(data)
	case "list_security_group_rules":
		body = summarizeSecurityGroupRules(data)
	case "detect_changes":
		body = summarizeDetectChanges(data)
	case "get_repo_map":
		body = summarizeRepoMap(data)
	case "list_rule_packs":
		body = summarizeRulePacksList(data)
	case "describe_rule_pack":
		body = summarizeRulePackDetail(data)
	default:
		body = ""
	}

	if body == "" {
		body = summarizeStatusOrRulePackBody(toolName, data)
	}
	prefix := summarizeTruthPrefix(envelope.Truth)
	obsHint := summarizeObservedValues(data)
	if body == "" {
		// No tool-specific summarizer matched. Preserve the generic envelope
		// summary so unhandled tools still get a reasonable, bounded message,
		// while still surfacing truth + freshness when present.
		generic := summarizeEnvelope(envelope)
		if toolName == "get_code_relationship_story" {
			generic = appendRulePackProvenance(generic, data, mcpMetadataRows(data, "relationships"))
		}
		return clampSummary(joinSummary(prefix, generic) + obsHint)
	}
	return clampSummary(joinSummary(prefix, body) + obsHint)
}

// summarizePlainToolText returns a deterministic, bounded summary for a tool
// whose response is a plain JSON payload rather than a canonical envelope (for
// example the status/readiness endpoints). Unhandled tools fall back to the
// generic plain-payload summary.
func summarizePlainToolText(toolName string, value any) string {
	data, ok := value.(map[string]any)
	if !ok {
		data = nil
	}

	body := summarizeStatusOrRulePackBody(toolName, data)
	if body == "" {
		return clampSummary(summarizePlainPayload(value))
	}
	return clampSummary(body)
}

func summarizeStatusOrRulePackBody(toolName string, data map[string]any) string {
	switch toolName {
	case "get_index_status":
		return summarizeIndexStatus(data)
	case "get_hosted_readiness":
		return summarizeHostedReadiness(data)
	case "get_ingester_status":
		return summarizeIngesterStatus(data)
	case "list_ingesters":
		return summarizeIngesterList(data)
	case "list_collectors":
		return summarizeCollectorList(data)
	case "list_rule_packs":
		return summarizeRulePacksList(data)
	case "describe_rule_pack":
		return summarizeRulePackDetail(data)
	default:
		return ""
	}
}

// summarizeEnvelopeError renders an error envelope as truth, surfacing the
// machine-readable code alongside the human message so partial/failed responses
// never collapse into generic success text. An ambiguous-service error whose
// details carry candidates appends each candidate's service_id (and repo_name
// when present) so a text-only client can retry with a specific service_id
// without reading the structured envelope. Only ids the envelope carries are
// rendered, so a grant-scoped caller never sees more than the envelope allows.
func summarizeEnvelopeError(errEnv *ErrorEnvelope) string {
	message := strings.TrimSpace(errEnv.Message)
	code := strings.TrimSpace(string(errEnv.Code))
	var base string
	switch {
	case code != "" && message != "":
		base = fmt.Sprintf("error %s: %s", code, message)
	case code != "":
		base = fmt.Sprintf("error %s", code)
	case message != "":
		base = message
	default:
		base = "Eshu query returned an error."
	}
	if list := summarizeAmbiguousCandidates(errEnv.Details, maxSummaryLength-len(base)); list != "" {
		return base + list
	}
	if errEnv.Code == errorCodeResponseOverBudget {
		if hint := summarizeOverBudgetRecovery(errEnv.Details); hint != "" {
			return base + "; " + hint
		}
	}
	return base
}

func summarizeOverBudgetRecovery(details map[string]any) string {
	if details == nil {
		return ""
	}
	if hint, ok := details["recovery_hint"].(map[string]any); ok {
		if summary, ok := hint["summary"].(string); ok && strings.TrimSpace(summary) != "" {
			return strings.TrimSpace(summary)
		}
	}
	if guidance, ok := details["guidance"].(string); ok && strings.TrimSpace(guidance) != "" {
		return strings.TrimSpace(guidance)
	}
	return ""
}

// ambiguousCandidatePrefix introduces the candidate list in an ambiguity
// summary.
const ambiguousCandidatePrefix = "; candidates: "

// ambiguousCandidateSeparator joins adjacent candidate fragments.
const ambiguousCandidateSeparator = ", "

// summarizeAmbiguousCandidates renders the details.candidates list for an
// ambiguous-service error: each candidate's service_id and, when present, its
// repo_name, in envelope order, cut to the remaining summary budget with a
// "(+N more)" marker when candidates are omitted. It returns "" when details
// carry no candidates or no candidate has a service_id.
func summarizeAmbiguousCandidates(details map[string]any, budget int) string {
	parts := ambiguousCandidateParts(details)
	if len(parts) == 0 {
		return ""
	}
	full := ambiguousCandidatePrefix + strings.Join(parts, ambiguousCandidateSeparator)
	if len(full) <= budget {
		return full
	}
	if budget <= len(ambiguousCandidatePrefix) {
		return ""
	}

	chosen := make([]string, 0, len(parts))
	used := len(ambiguousCandidatePrefix)
	for _, part := range parts {
		cost := len(part)
		if len(chosen) > 0 {
			cost += len(ambiguousCandidateSeparator)
		}
		// Reserve room for the omission marker unless this is the final part,
		// so the marker itself never pushes the summary past the budget.
		if omitted := len(parts) - len(chosen) - 1; omitted > 0 && used+cost+len(ambiguityOmittedMarker(omitted)) > budget {
			break
		}
		if used+cost > budget {
			break
		}
		chosen = append(chosen, part)
		used += cost
	}
	if len(chosen) == 0 {
		return ""
	}
	list := strings.Join(chosen, ambiguousCandidateSeparator)
	if omitted := len(parts) - len(chosen); omitted > 0 {
		list += ambiguityOmittedMarker(omitted)
	}
	return ambiguousCandidatePrefix + list
}

// ambiguityOmittedMarker renders the count of candidates the summary omitted
// and points text-only clients at the canonical full list.
func ambiguityOmittedMarker(omitted int) string {
	return fmt.Sprintf(" (+%d more; full list in structuredContent)", omitted)
}

// ambiguousCandidateParts renders each candidate's service_id (and repo_name
// when present) as a compact fragment, skipping rows that carry no service_id.
func ambiguousCandidateParts(details map[string]any) []string {
	rows := ambiguousCandidateRows(details)
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		id := strings.TrimSpace(stringVal(row, "service_id"))
		if id == "" {
			continue
		}
		part := id
		if repo := strings.TrimSpace(stringVal(row, "repo_name")); repo != "" {
			part += " (" + repo + ")"
		}
		parts = append(parts, part)
	}
	return parts
}

// ambiguousCandidateRows extracts the details.candidates slice, tolerating both
// the []map[string]any and []any shapes a JSON-decoded envelope can carry.
func ambiguousCandidateRows(details map[string]any) []map[string]any {
	if details == nil {
		return nil
	}
	switch typed := details["candidates"].(type) {
	case []map[string]any:
		return typed
	case []any:
		rows := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if row, ok := item.(map[string]any); ok {
				rows = append(rows, row)
			}
		}
		return rows
	default:
		return nil
	}
}

// summarizeTruthPrefix renders the truth level and freshness state (plus a
// bounded freshness cause or detail when the state is not fresh) so every
// summary leads with how much to trust the result and WHY it lags. Returns ""
// when no truth is present. The cause and detail are convenience text only; the
// structured envelope freshness object remains canonical.
func summarizeTruthPrefix(truth *TruthEnvelope) string {
	if truth == nil {
		return ""
	}
	level := strings.TrimSpace(string(truth.Level))
	state := strings.TrimSpace(string(truth.Freshness.State))
	switch {
	case level != "" && state != "":
		prefix := fmt.Sprintf("%s/%s", level, state)
		if state != string(freshnessFresh) {
			if note := freshnessNote(truth.Freshness); note != "" {
				prefix += " (" + clampField(note) + ")"
			}
		}
		return prefix
	case level != "":
		return level
	case state != "":
		return state
	default:
		return ""
	}
}

// freshnessNote renders the convenience explanation for a non-fresh freshness:
// the proven cause when present (it is the most actionable signal), otherwise
// the bounded detail. It reads only the already-parsed freshness and never
// mutates structured content.
func freshnessNote(freshness TruthFreshness) string {
	cause := strings.TrimSpace(string(freshness.Cause))
	detail := strings.TrimSpace(freshness.Detail)
	switch {
	case cause != "" && detail != "":
		return "cause: " + cause + "; " + detail
	case cause != "":
		return "cause: " + cause
	default:
		return detail
	}
}

// joinSummary combines a truth prefix and a body with a deterministic separator,
// tolerating an empty prefix or body.
func joinSummary(prefix, body string) string {
	prefix = strings.TrimSpace(prefix)
	body = strings.TrimSpace(body)
	switch {
	case prefix == "" && body == "":
		return "Eshu query completed."
	case prefix == "":
		return body
	case body == "":
		return prefix
	default:
		return prefix + " — " + body
	}
}

// clampSummary bounds a full summary to maxSummaryLength, appending an ellipsis
// marker when truncation occurs so the reader knows the text was clipped.
func clampSummary(s string) string {
	if len(s) <= maxSummaryLength {
		return s
	}
	if maxSummaryLength <= 3 {
		return s[:maxSummaryLength]
	}
	return s[:maxSummaryLength-3] + "..."
}

// clampField bounds a single embedded fragment (a limitation, reason, or title)
// so one oversized field cannot dominate the summary.
func clampField(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= maxLimitationLength {
		return s
	}
	if maxLimitationLength <= 3 {
		return s[:maxLimitationLength]
	}
	return s[:maxLimitationLength-3] + "..."
}

// summarizeEnvelope is the generic, tool-agnostic envelope fallback used when no
// tool-specific summarizer matches. It surfaces an error message or a result
// count, defaulting to a neutral completion message.
func summarizeEnvelope(envelope *ResponseEnvelope) string {
	if envelope == nil {
		return "Eshu query completed."
	}
	if envelope.Error != nil {
		return summarizeEnvelopeError(envelope.Error)
	}
	if dataMap, ok := envelope.Data.(map[string]any); ok {
		if summary := summarizePagination(dataMap); summary != "" {
			return summary
		}
		if count, ok := dataMap["count"]; ok {
			return fmt.Sprintf("Returned %v result(s).", count)
		}
		if count, ok := dataMap["affected_count"]; ok {
			return fmt.Sprintf("Found %v affected result(s).", count)
		}
	}
	return "Eshu query completed."
}

// summarizePlainPayload is the generic, tool-agnostic fallback for plain JSON
// payloads. It reports an array length or a count-like field, defaulting to a
// neutral completion message.
func summarizePlainPayload(value any) string {
	switch typed := value.(type) {
	case []any:
		return fmt.Sprintf("Returned %d result(s).", len(typed))
	case map[string]any:
		for _, key := range []string{"count", "total", "total_findings", "total_reconciliations", "total_correlations", "total_identities", "total_attachments"} {
			if count, ok := typed[key]; ok {
				return fmt.Sprintf("Returned %v result(s).", count)
			}
		}
	}
	return "Eshu query completed."
}
