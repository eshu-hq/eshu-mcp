// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"sort"
	"strings"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/rankwalk"
)

type pagingMode uint8

const (
	pagingModeNone pagingMode = iota
	pagingModeOffset
	pagingModeCursor
	pagingModeRankWalk
)

type cursorFieldBinding struct {
	argKey  string
	rowKeys []string
}

type listPagingSpec struct {
	mode           pagingMode
	arrayKey       string
	countKey       string
	maxOffset      int
	useSourceBound bool
	cursorBindings []cursorFieldBinding
}

// candidateListArrayKeys lists primary ordered row-slice keys across Eshu list
// endpoints in priority order for tools discovered via canonical pagination
// metadata.
var candidateListArrayKeys = []string{
	"results",
	"findings",
	"drift_findings",
	"reconciliations",
	"resources",
	"checks",
	"items",
	"matches",
	"correlations",
	"identities",
	"attachments",
	"records",
	"providers",
	"modules",
	"repositories",
	"endpoints",
	"observations",
	"entries",
	"rows",
	"ownership",
	"dependencies",
	"chains",
	"gaps",
	"paths",
	"declarations",
	"consumers",
	"evidence",
	"hosts",
	"workflows",
	"playbooks",
}

var correlationCursorSpec = listPagingSpec{
	mode:           pagingModeCursor,
	arrayKey:       "correlations",
	countKey:       "count",
	cursorBindings: []cursorFieldBinding{{argKey: "after_correlation_id", rowKeys: []string{"correlation_id"}}},
}

// knownListToolSpecs declares deterministic paging contracts for list/search
// tools whose endpoints support safe whole-row trimming and continuation.
// Tools that page with opaque server cursors (for example
// list_kubernetes_resources and get_ecosystem_dependency_graph) are
// intentionally excluded so over-budget responses fail closed to
// mcp_response_over_budget with tool-specific recovery guidance rather than
// fabricating or corrupting opaque cursors.
var knownListToolSpecs = map[string]listPagingSpec{
	"find_code":                                  {mode: pagingModeOffset, arrayKey: "results", countKey: "count"},
	"search_entity_content":                      {mode: pagingModeOffset, arrayKey: "results", countKey: "count", useSourceBound: true},
	"search_file_content":                        {mode: pagingModeOffset, arrayKey: "results", countKey: "count", useSourceBound: true},
	"list_security_findings":                     {mode: pagingModeOffset, arrayKey: "findings", countKey: "count", maxOffset: 100000},
	"list_compute_posture":                       {mode: pagingModeOffset, arrayKey: "items", countKey: "count", maxOffset: 100000},
	"list_trusted_advisor_checks":                {mode: pagingModeOffset, arrayKey: "checks", countKey: "count", maxOffset: 100000},
	"list_trusted_advisor_resources":             {mode: pagingModeOffset, arrayKey: "resources", countKey: "count", maxOffset: 100000},
	"list_toxic_exposure_combinations":           {mode: pagingModeOffset, arrayKey: "findings", countKey: "count", maxOffset: 100000},
	"investigate_hardcoded_secrets":              {mode: pagingModeOffset, arrayKey: "findings", countKey: "count", maxOffset: 10000},
	"find_unmanaged_resources":                   {mode: pagingModeOffset, arrayKey: "findings", countKey: "findings_count"},
	"list_aws_runtime_drift_findings":            {mode: pagingModeOffset, arrayKey: "drift_findings", countKey: "findings_count"},
	"list_cloud_runtime_drift_findings":          {mode: pagingModeOffset, arrayKey: "drift_findings", countKey: "findings_count"},
	"list_indexed_repositories":                  {mode: pagingModeOffset, arrayKey: "repositories", countKey: "count", maxOffset: 10000},
	"list_repositories_by_language":              {mode: pagingModeOffset, arrayKey: "repositories", countKey: "repository_count", maxOffset: 10000},
	"list_service_api_endpoints":                 {mode: pagingModeOffset, arrayKey: "endpoints", countKey: "count"},
	"list_terraform_config_state_drift_findings": {mode: pagingModeOffset, arrayKey: "drift_findings", countKey: "findings_count"},
	"list_supply_chain_impact_findings": {
		mode:           pagingModeCursor,
		arrayKey:       "findings",
		countKey:       "count",
		cursorBindings: []cursorFieldBinding{{argKey: "after_finding_id", rowKeys: []string{"finding_id"}}},
	},
	"list_security_alert_reconciliations": {
		mode:           pagingModeCursor,
		arrayKey:       "reconciliations",
		countKey:       "count",
		cursorBindings: []cursorFieldBinding{{argKey: "after_reconciliation_id", rowKeys: []string{"reconciliation_id"}}},
	},
	"list_cloud_resources": {
		mode:     pagingModeCursor,
		arrayKey: "resources",
		countKey: "count",
		cursorBindings: []cursorFieldBinding{
			{argKey: "after_resource_type", rowKeys: []string{"resource_type"}},
			{argKey: "after_id", rowKeys: []string{"id", "uid"}},
		},
	},
	"list_iac_resources": {
		mode:     pagingModeCursor,
		arrayKey: "resources",
		countKey: "count",
		cursorBindings: []cursorFieldBinding{
			{argKey: "after_name", rowKeys: []string{"name"}},
			{argKey: "after_id", rowKeys: []string{"id"}},
		},
	},
	"list_container_image_identities": {
		mode:           pagingModeCursor,
		arrayKey:       "identities",
		countKey:       "count",
		cursorBindings: []cursorFieldBinding{{argKey: "after_identity_id", rowKeys: []string{"identity_id"}}},
	},
	"list_sbom_attestation_attachments": {
		mode:           pagingModeCursor,
		arrayKey:       "attachments",
		countKey:       "count",
		cursorBindings: []cursorFieldBinding{{argKey: "after_attachment_id", rowKeys: []string{"attachment_id"}}},
	},
	"list_work_item_evidence": {
		mode:           pagingModeCursor,
		arrayKey:       "evidence",
		countKey:       "count",
		cursorBindings: []cursorFieldBinding{{argKey: "after_fact_id", rowKeys: []string{"fact_id"}}},
	},
	"list_ci_cd_run_correlations":              correlationCursorSpec,
	"list_kubernetes_correlations":             correlationCursorSpec,
	"list_observability_coverage_correlations": correlationCursorSpec,
	"list_package_registry_correlations":       correlationCursorSpec,
	"list_service_catalog_correlations":        correlationCursorSpec,
}

func knownListToolSpec(toolName string) (listPagingSpec, bool) {
	spec, ok := knownListToolSpecs[toolName]
	if !ok {
		return listPagingSpec{}, false
	}
	if spec.useSourceBound {
		maxOffset, _, _ := registry.SourceBounds()
		spec.maxOffset = maxOffset
	}
	return spec, true
}

// resolveListPagingSpec determines whether toolName/data can be safely trimmed
// to a whole-row prefix without losing continuation integrity. Unpaged tools
// and opaque cursors that cannot be re-minted from the last kept row fail
// closed (return false) so the caller falls back to mcp_response_over_budget.
func resolveListPagingSpec(toolName string, data map[string]any) (listPagingSpec, []any, bool) {
	if data == nil {
		return listPagingSpec{}, nil, false
	}
	if toolName == "search_file_content" && isUnpageableFileContentSearch(data) {
		return listPagingSpec{}, nil, false
	}
	spec, known := knownListToolSpec(toolName)

	// Rank-walk mode for find_code / search_entity_content takes precedence
	// whenever data carries a rank_walk block.
	if _, hasRankWalk := data[rankwalk.BlockKey]; hasRankWalk && (toolName == "find_code" || toolName == "search_entity_content") {
		rows, ok := data["results"].([]any)
		if !ok || len(rows) < 2 {
			return listPagingSpec{}, nil, false
		}
		return listPagingSpec{
			mode:     pagingModeRankWalk,
			arrayKey: "results",
			countKey: "count",
		}, rows, true
	}
	if toolName == "search_entity_content" && data["partial"] != nil {
		return listPagingSpec{}, nil, false
	}

	if pag, hasPag := data["pagination"].(map[string]any); hasPag {
		switch strings.TrimSpace(stringVal(pag, "mode")) {
		case "offset":
			spec.mode = pagingModeOffset
		case "cursor":
			spec.mode = pagingModeCursor
			if len(spec.cursorBindings) == 0 {
				bindings, ok := deriveCursorBindings(pag, data)
				if !ok {
					return listPagingSpec{}, nil, false
				}
				spec.cursorBindings = bindings
			}
		default:
			return listPagingSpec{}, nil, false
		}
	} else if !known {
		return listPagingSpec{}, nil, false
	}

	if spec.mode == pagingModeNone {
		return listPagingSpec{}, nil, false
	}
	if spec.mode == pagingModeCursor && len(spec.cursorBindings) == 0 {
		return listPagingSpec{}, nil, false
	}

	arrayKey, rows, ok := resolvePrimaryRowSlice(data, spec.arrayKey)
	if !ok || len(rows) < 2 {
		return listPagingSpec{}, nil, false
	}
	spec.arrayKey = arrayKey
	if spec.countKey == "" {
		if _, hasFindingsCount := data["findings_count"]; hasFindingsCount {
			spec.countKey = "findings_count"
		} else if _, hasRepoCount := data["repository_count"]; hasRepoCount {
			spec.countKey = "repository_count"
		} else if _, hasCount := data["count"]; hasCount {
			spec.countKey = "count"
		}
	}
	return spec, rows, true
}

func isUnpageableFileContentSearch(data map[string]any) bool {
	if strings.EqualFold(strings.TrimSpace(stringVal(data, "order")), "unordered") {
		return true
	}
	if data["partial"] != nil {
		return true
	}
	if data["group_by"] != nil {
		return true
	}
	return false
}

func resolvePrimaryRowSlice(data map[string]any, preferredKey string) (string, []any, bool) {
	if preferredKey != "" {
		if rows, ok := data[preferredKey].([]any); ok {
			return preferredKey, rows, true
		}
	}

	expectedCount, hasExpectedCount := 0, false
	if pag, ok := data["pagination"].(map[string]any); ok {
		if n, has := optionalIntVal(pag, "returned"); has && n >= 0 {
			expectedCount, hasExpectedCount = n, true
		}
	}
	if !hasExpectedCount {
		if n, ok := legacyExplicitCount(data); ok && n >= 0 {
			expectedCount, hasExpectedCount = n, true
		}
	}

	var matchedKey, fallbackKey string
	var matchedRows, fallbackRows []any
	matchCount := 0
	candidateCount := 0
	for _, key := range candidateListArrayKeys {
		rows, ok := data[key].([]any)
		if !ok || len(rows) < 2 || !allMapRows(rows) {
			continue
		}
		if expectedCount > 0 && len(rows) == expectedCount {
			matchedKey = key
			matchedRows = rows
			matchCount++
		}
		fallbackKey = key
		fallbackRows = rows
		candidateCount++
	}
	if hasExpectedCount {
		if expectedCount > 0 && matchCount == 1 {
			return matchedKey, matchedRows, true
		}
		return "", nil, false
	}
	if candidateCount == 1 {
		return fallbackKey, fallbackRows, true
	}
	return "", nil, false
}

func allMapRows(rows []any) bool {
	for _, row := range rows {
		if _, ok := row.(map[string]any); !ok {
			return false
		}
	}
	return true
}

// deriveCursorBindings maps every cursor key from pagination.next_args (or
// legacy data.next_cursor) to a row field name. Only explicit after_<field>
// keyset keys can be safely derived from a kept row; opaque server tokens such
// as "cursor" return false so the caller refuses trimming instead of emitting a
// stale token that would skip rows.
func deriveCursorBindings(pag, data map[string]any) ([]cursorFieldBinding, bool) {
	template, ok := pag["next_args"].(map[string]any)
	if !ok || len(template) == 0 {
		template, ok = data["next_cursor"].(map[string]any)
		if !ok || len(template) == 0 {
			return nil, false
		}
	}
	keys := make([]string, 0, len(template))
	for k := range template {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	bindings := make([]cursorFieldBinding, 0, len(keys))
	for _, k := range keys {
		if !strings.HasPrefix(k, "after_") || len(k) <= len("after_") {
			return nil, false
		}
		field := strings.TrimPrefix(k, "after_")
		bindings = append(bindings, cursorFieldBinding{argKey: k, rowKeys: []string{field}})
	}
	return bindings, len(bindings) > 0
}

// mintCursorFromRow derives a keyset cursor map from lastRow for every binding.
// If any required cursor field is missing, empty, or not a scalar string/number,
// it returns false so trimming fails closed.
func mintCursorFromRow(lastRow map[string]any, bindings []cursorFieldBinding) (map[string]any, bool) {
	if lastRow == nil || len(bindings) == 0 {
		return nil, false
	}
	cursor := make(map[string]any, len(bindings))
	for _, binding := range bindings {
		val, ok := lookupCursorField(lastRow, binding.rowKeys)
		if !ok {
			return nil, false
		}
		cursor[binding.argKey] = val
	}
	return cursor, true
}

func lookupCursorField(row map[string]any, keys []string) (any, bool) {
	for _, key := range keys {
		raw, present := row[key]
		if !present || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return v, true
			}
		case int, int64, float64:
			return v, true
		}
	}
	return nil, false
}
