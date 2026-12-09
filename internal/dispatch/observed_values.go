// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// trackedLowCardinalityFields lists the closed set of low-cardinality filter
// arguments eligible for static observed_values hints on zero-row responses.
var trackedLowCardinalityFields = []string{"provider", "source_service", "ecosystem"}

var (
	canonicalEcosystems = []string{
		"npm", "pypi", "go", "maven", "cargo", "rubygems", "nuget", "composer", "hex", "swift", "rpm",
	}
	canonicalSecuritySourceServices = []string{
		"guardduty", "inspector2", "securityhub", "config",
	}
	canonicalSecurityAlertProviders = []string{
		"github_dependabot", "github_security_advisories", "github_code_scanning", "snyk",
	}
	canonicalCICDProviders = []string{
		"github_actions", "gitlab", "gitlab_ci", "circleci", "jenkins", "buildkite",
	}
	canonicalServiceCatalogProviders = []string{
		"backstage", "opslevel", "cortex",
	}
	canonicalObservabilityProviders = []string{
		"aws", "datadog", "prometheus", "grafana", "newrelic",
	}
	canonicalIncidentProviders = []string{
		"pagerduty", "opsgenie",
	}
	canonicalDeploymentConfigProviders = []string{
		"vault", "ansible_vault", "ssm", "env", "jasypt", "placeholder", "properties_placeholder",
	}
	canonicalInfraProviders = []string{
		"aws", "gcp", "azure", "cloudflare", "kubernetes", "terraform",
	}
	canonicalCloudProviders = []string{
		"aws", "gcp", "azure", "cloudflare",
	}
	canonicalCloudDriftProviders = []string{
		"aws", "gcp", "azure",
	}
)

// knownLowCardinalityValues returns the curated, static, non-sensitive closed
// set of canonical filter values for toolName+field, or nil when no static set
// applies. It never reads tenant, account, cluster, or repository data.
func knownLowCardinalityValues(toolName, field string) []string {
	switch field {
	case "ecosystem":
		return canonicalEcosystems
	case "source_service":
		if toolName == "list_security_findings" || toolName == "count_security_findings" {
			return canonicalSecuritySourceServices
		}
		return nil
	case "provider":
		switch toolName {
		case "list_security_alert_reconciliations",
			"count_security_alert_reconciliations",
			"get_security_alert_reconciliation_inventory":
			return canonicalSecurityAlertProviders
		case "list_ci_cd_run_correlations",
			"count_ci_cd_run_correlations",
			"get_ci_cd_run_correlation_inventory":
			return canonicalCICDProviders
		case "list_service_catalog_correlations":
			return canonicalServiceCatalogProviders
		case "list_observability_coverage_correlations":
			return canonicalObservabilityProviders
		case "get_incident_context":
			return canonicalIncidentProviders
		case "list_deployment_config_inventory":
			return canonicalDeploymentConfigProviders
		case "find_infra_resources",
			"count_infra_resources",
			"get_infra_resource_inventory",
			"list_iac_resources":
			return canonicalInfraProviders
		case "list_cloud_runtime_drift_findings",
			"export_cloud_runtime_drift_packet":
			return canonicalCloudDriftProviders
		case "list_cloud_resource_inventory",
			"list_dns_records",
			"list_cloud_resources",
			"count_cloud_resources",
			"trace_repo_to_infrastructure":
			return canonicalCloudProviders
		}
	}
	return nil
}

// attachObservedValuesHints attaches bounded, curated observed_values hints to
// an empty filtered response envelope when the caller supplied a non-canonical
// value for provider, source_service, or ecosystem.
func attachObservedValuesHints(toolName string, args map[string]any, envelope *ResponseEnvelope) {
	if envelope == nil || envelope.Error != nil || len(args) == 0 {
		return
	}
	data, ok := envelope.Data.(map[string]any)
	if !ok || data == nil {
		return
	}
	if _, alreadySet := data["observed_values"]; alreadySet {
		return
	}
	if !isEmptyFilteredData(data) {
		return
	}
	hints := make(map[string][]string)
	for _, field := range trackedLowCardinalityFields {
		raw, exists := args[field]
		if !exists {
			continue
		}
		supplied, ok := raw.(string)
		if !ok {
			continue
		}
		supplied = strings.TrimSpace(supplied)
		if supplied == "" {
			continue
		}
		canonical := knownLowCardinalityValues(toolName, field)
		if len(canonical) == 0 || slices.Contains(canonical, supplied) {
			continue
		}
		hints[field] = append([]string(nil), canonical...)
	}
	if len(hints) > 0 {
		data["observed_values"] = hints
	}
}

var emptyCheckCountKeys = []string{
	"count",
	"total",
	"total_count",
	"total_findings",
	"total_reconciliations",
	"total_correlations",
	"total_identities",
	"total_attachments",
	"total_packages",
	"total_resources",
	"total_records",
}

// isEmptyFilteredData reports whether a response envelope's data map indicates
// a zero-row result (at least one zero count or empty list slice, and no
// positive count or non-empty list slice).
func isEmptyFilteredData(data map[string]any) bool {
	sawEmptySignal := false
	for _, key := range emptyCheckCountKeys {
		raw, ok := data[key]
		if !ok || raw == nil {
			continue
		}
		if n, isNum := numericValue(raw); isNum {
			if n > 0 {
				return false
			}
			if n == 0 {
				sawEmptySignal = true
			}
		}
	}
	for key, raw := range data {
		if key == "filters" || key == "warning_flags" || key == "omissions" {
			continue
		}
		switch s := raw.(type) {
		case []any:
			if len(s) > 0 {
				return false
			}
			sawEmptySignal = true
		case []map[string]any:
			if len(s) > 0 {
				return false
			}
			sawEmptySignal = true
		}
	}
	return sawEmptySignal
}

func numericValue(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

// summarizeObservedValues formats any attached observed_values map into a
// deterministic, bounded summary fragment for text-only clients.
func summarizeObservedValues(data map[string]any) string {
	if data == nil {
		return ""
	}
	raw, ok := data["observed_values"]
	if !ok || raw == nil {
		return ""
	}
	var pairs []string
	switch typed := raw.(type) {
	case map[string][]string:
		keys := make([]string, 0, len(typed))
		for k := range typed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if len(typed[k]) > 0 {
				pairs = append(pairs, fmt.Sprintf("%s=[%s]", k, strings.Join(typed[k], ", ")))
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for k := range typed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if slice, ok := typed[k].([]any); ok && len(slice) > 0 {
				vals := make([]string, 0, len(slice))
				for _, item := range slice {
					if s, ok := item.(string); ok {
						vals = append(vals, s)
					}
				}
				if len(vals) > 0 {
					pairs = append(pairs, fmt.Sprintf("%s=[%s]", k, strings.Join(vals, ", ")))
				}
			}
		}
	}
	if len(pairs) == 0 {
		return ""
	}
	return "; observed_values: " + strings.Join(pairs, "; ")
}
