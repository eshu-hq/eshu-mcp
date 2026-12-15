// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/fields"
)

// largePaginationPageThreshold is the inclusive page-count boundary separating
// bounded pagination guidance ("Pass next_args for page N") from rollup
// steering ("Narrow filters or call <rollup_tool> instead of paginating").
const largePaginationPageThreshold = 10

type paginationSummarySpec struct {
	returned            int
	totalCount          int
	hasTotalCount       bool
	accuracy            string
	totalPages          int
	currentPage         int
	hasMore             bool
	hasContinuation     bool
	budgetTrimmed       bool
	suggestedRollupTool string
	continuationArgName string
}

// summarizePagination renders a bounded, deterministic summary line when data
// carries a canonical pagination block or legacy pagination signals
// (truncated, next_offset, next_cursor, total_findings_count). It returns ""
// when no pagination metadata is present so non-paginated responses keep their
// legacy count summary.
func summarizePagination(data map[string]any) string {
	if data == nil {
		return ""
	}
	if rawPag, ok := data["pagination"].(map[string]any); ok {
		spec := parseCanonicalPagination(rawPag, data)
		return formatPaginationSummary(spec)
	}
	spec, ok := parseLegacyPagination(data)
	if !ok {
		return ""
	}
	return formatPaginationSummary(spec)
}

func parseCanonicalPagination(pag, data map[string]any) paginationSummarySpec {
	returned, hasReturned := optionalIntVal(pag, "returned")
	if !hasReturned {
		returned = legacyReturnedCount(data)
	}
	totalCount, hasTotal := optionalIntVal(pag, "total_count")
	accuracy := strings.TrimSpace(stringVal(pag, "total_count_accuracy"))
	totalPages := intVal(pag, "total_pages")
	currentPage := intVal(pag, "current_page")
	limit := intVal(pag, "limit")
	hasMore := boolVal(pag, "has_more")

	if totalPages <= 0 && hasTotal && totalCount > 0 && accuracy != "lower_bound" {
		pageSize := limit
		if pageSize <= 0 {
			pageSize = returned
		}
		if pageSize > 0 {
			totalPages = ceilDiv(totalCount, pageSize)
		}
	}

	nextArgs, hasNextArgsMap := pag["next_args"].(map[string]any)
	hasContinuation := hasNextArgsMap && len(nextArgs) > 0

	return paginationSummarySpec{
		returned:            max(0, returned),
		totalCount:          max(0, totalCount),
		hasTotalCount:       hasTotal,
		accuracy:            accuracy,
		totalPages:          max(0, totalPages),
		currentPage:         max(0, currentPage),
		hasMore:             hasMore,
		hasContinuation:     hasContinuation,
		budgetTrimmed:       boolVal(pag, "budget_trimmed"),
		suggestedRollupTool: strings.TrimSpace(stringVal(pag, "suggested_rollup_tool")),
		continuationArgName: "next_args",
	}
}

func parseLegacyPagination(data map[string]any) (paginationSummarySpec, bool) {
	truncatedRaw, hasTruncatedKey := data["truncated"]
	truncated, truncatedIsBool := truncatedRaw.(bool)
	hasTruncated := hasTruncatedKey && truncatedIsBool
	_, hasNextOffset := optionalIntVal(data, "next_offset")
	hasNextCursor := hasLegacyNextCursor(data)
	explicitTotal, hasExplicitTotal := legacyExplicitTotal(data)

	if !hasTruncated && !hasNextOffset && !hasNextCursor && !hasExplicitTotal {
		return paginationSummarySpec{}, false
	}

	limit, hasLimit := optionalIntVal(data, "limit")
	rows, hasRows := legacyPrimaryRowSlice(data)
	hasRecognizedListCount := hasLegacyListCountKey(data) || hasExplicitTotal
	hasListPagingShape := hasRows && (hasNextOffset || hasNextCursor || (hasLimit && limit > 0))
	if !hasRecognizedListCount && !hasListPagingShape {
		return paginationSummarySpec{}, false
	}

	returned := max(0, legacyReturnedCountWithRows(data, rows, hasRows))
	offset, hasOffset := optionalIntVal(data, "offset")
	if !hasOffset || offset < 0 {
		offset = 0
		hasOffset = false
	}
	hasMore := (hasTruncated && truncated) || hasNextOffset || hasNextCursor
	hasContinuation := hasNextOffset || hasNextCursor

	spec := paginationSummarySpec{
		returned:            returned,
		hasMore:             hasMore,
		hasContinuation:     hasContinuation,
		continuationArgName: legacyContinuationName(hasNextCursor, hasNextOffset),
	}

	switch {
	case hasExplicitTotal:
		spec.totalCount = max(0, explicitTotal)
		spec.hasTotalCount = true
		spec.accuracy = "exact"
		if limit > 0 && spec.totalCount > 0 {
			spec.totalPages = ceilDiv(spec.totalCount, limit)
			if hasOffset {
				spec.currentPage = (offset / limit) + 1
			}
		}
	case hasMore:
		spec.totalCount = max(returned, offset+returned)
		spec.hasTotalCount = true
		spec.accuracy = "lower_bound"
	case hasOffset && (offset == 0 || returned > 0):
		spec.totalCount = max(returned, offset+returned)
		spec.hasTotalCount = true
		spec.accuracy = "exact"
	}

	return spec, true
}

func legacyExplicitCount(data map[string]any) (int, bool) {
	if n, ok := optionalIntVal(data, "count"); ok {
		return n, true
	}
	if n, ok := optionalIntVal(data, "findings_count"); ok {
		return n, true
	}
	return 0, false
}

func legacyReturnedCount(data map[string]any) int {
	if n, ok := legacyExplicitCount(data); ok {
		return n
	}
	rows, hasRows := legacyPrimaryRowSlice(data)
	return legacyReturnedCountWithRows(data, rows, hasRows)
}

func legacyReturnedCountWithRows(data map[string]any, rows []any, hasRows bool) int {
	if n, ok := legacyExplicitCount(data); ok {
		return n
	}
	if hasRows {
		return len(rows)
	}
	if n, ok := optionalIntVal(data, "repository_count"); ok {
		return n
	}
	if n, ok := optionalIntVal(data, "endpoint_count"); ok {
		return n
	}
	return 0
}

func hasLegacyListCountKey(data map[string]any) bool {
	for _, key := range []string{"count", "findings_count", "repository_count", "endpoint_count"} {
		if _, ok := optionalIntVal(data, key); ok {
			return true
		}
	}
	return false
}

func legacyExplicitTotal(data map[string]any) (int, bool) {
	if data == nil {
		return 0, false
	}
	if n, ok := optionalIntVal(data, "total_findings_count"); ok && n >= 0 {
		return n, true
	}
	if data["group_by"] != nil || data["groups"] != nil {
		return 0, false
	}
	if n, ok := optionalIntVal(data, "total"); ok && n >= 0 {
		return n, true
	}
	return 0, false
}

func hasLegacyNextCursor(data map[string]any) bool {
	raw, ok := data["next_cursor"]
	if !ok || raw == nil {
		return false
	}
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case map[string]any:
		return len(v) > 0
	default:
		return false
	}
}

// candidateListArrayKeys lists primary ordered row-slice keys across Eshu list
// endpoints in priority order for legacy pagination summaries.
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

func legacyPrimaryRowSlice(data map[string]any) ([]any, bool) {
	if data == nil {
		return nil, false
	}
	seen := make(map[string]bool, len(candidateListArrayKeys))
	var emptyFallback []any
	hasEmptyFallback := false
	checkKey := func(key string) ([]any, bool) {
		rows, ok := data[key].([]any)
		if !ok || !allMapRows(rows) {
			return nil, false
		}
		if len(rows) > 0 {
			return rows, true
		}
		if !hasEmptyFallback {
			emptyFallback = rows
			hasEmptyFallback = true
		}
		return nil, false
	}
	for _, key := range candidateListArrayKeys {
		seen[key] = true
		if rows, ok := checkKey(key); ok {
			return rows, true
		}
	}
	extraKeys := make([]string, 0, len(data))
	for key := range data {
		if !seen[key] && fields.IsCollectionKey(key) {
			extraKeys = append(extraKeys, key)
		}
	}
	sort.Strings(extraKeys)
	for _, key := range extraKeys {
		if rows, ok := checkKey(key); ok {
			return rows, true
		}
	}
	if hasEmptyFallback {
		return emptyFallback, true
	}
	return nil, false
}

func allMapRows(rows []any) bool {
	for _, row := range rows {
		if _, ok := row.(map[string]any); !ok {
			return false
		}
	}
	return true
}

func legacyContinuationName(hasNextCursor, hasNextOffset bool) string {
	if hasNextCursor {
		return "next_cursor"
	}
	if hasNextOffset {
		return "next_offset"
	}
	return "next_args"
}

func formatPaginationSummary(spec paginationSummarySpec) string {
	returnedStr := formatIntWithCommas(spec.returned)

	if !spec.hasMore {
		if spec.hasTotalCount && spec.accuracy != "lower_bound" && spec.totalCount >= spec.returned {
			totalStr := formatCountWithAccuracy(spec.totalCount, spec.accuracy)
			return fmt.Sprintf("Returned %s of %s result(s) (complete).", returnedStr, totalStr)
		}
		return fmt.Sprintf("Returned %s result(s) (complete).", returnedStr)
	}

	statusTokens := make([]string, 0, 2)
	if spec.budgetTrimmed {
		statusTokens = append(statusTokens, "budget-trimmed")
	}
	statusTokens = append(statusTokens, "truncated")
	statusSuffix := strings.Join(statusTokens, ", ")
	argName := spec.continuationArgName
	if argName == "" {
		argName = "next_args"
	}

	// Lower-bound or unknown total pages: never claim an exact total or print
	// "page 0 of 0" / "page 1 of 0".
	if spec.accuracy == "lower_bound" || spec.totalPages <= 0 || !spec.hasTotalCount {
		lowerBound := max(spec.totalCount, spec.returned)
		var lead string
		if lowerBound > 0 {
			lead = fmt.Sprintf("Returned %s of %s+ result(s) (%s).", returnedStr, formatIntWithCommas(lowerBound), statusSuffix)
		} else {
			lead = fmt.Sprintf("Returned %s result(s) (%s).", returnedStr, statusSuffix)
		}
		if !spec.hasContinuation {
			return formatNoContinuationGuidance(lead, spec.suggestedRollupTool)
		}
		if spec.suggestedRollupTool != "" {
			return fmt.Sprintf("%s Pass %s for the next page, or call %s for a rollup.", lead, argName, spec.suggestedRollupTool)
		}
		return fmt.Sprintf("%s Pass %s for the next page.", lead, argName)
	}

	totalStr := formatCountWithAccuracy(spec.totalCount, spec.accuracy)
	totalPagesStr := formatCountWithAccuracy(spec.totalPages, spec.accuracy)
	var pageDetail string
	if spec.currentPage > 0 {
		pageDetail = fmt.Sprintf("page %s of %s, %s", formatIntWithCommas(spec.currentPage), totalPagesStr, statusSuffix)
	} else {
		pageDetail = fmt.Sprintf("%s pages, %s", totalPagesStr, statusSuffix)
	}
	lead := fmt.Sprintf("Returned %s of %s result(s) (%s).", returnedStr, totalStr, pageDetail)

	if spec.totalPages > largePaginationPageThreshold {
		if spec.suggestedRollupTool != "" {
			return fmt.Sprintf("%s Narrow filters or call %s instead of paginating.", lead, spec.suggestedRollupTool)
		}
		return fmt.Sprintf("%s Narrow filters or call a count/summary rollup tool instead of paginating.", lead)
	}

	if !spec.hasContinuation {
		return formatNoContinuationGuidance(lead, spec.suggestedRollupTool)
	}
	if spec.currentPage > 0 && spec.currentPage < spec.totalPages {
		return fmt.Sprintf("%s Pass %s for page %s.", lead, argName, formatIntWithCommas(spec.currentPage+1))
	}
	return fmt.Sprintf("%s Pass %s for the next page.", lead, argName)
}

func formatNoContinuationGuidance(lead, suggestedRollupTool string) string {
	if suggestedRollupTool != "" {
		return fmt.Sprintf("%s Narrow filters, lower limit, or call %s for a rollup.", lead, suggestedRollupTool)
	}
	return fmt.Sprintf("%s Narrow filters or lower limit to inspect further results.", lead)
}

func formatCountWithAccuracy(n int, accuracy string) string {
	formatted := formatIntWithCommas(n)
	if accuracy == "estimate" {
		return "~" + formatted
	}
	return formatted
}

// formatIntWithCommas renders n with US-style thousands separators (e.g. 31,643).
func formatIntWithCommas(n int) string {
	neg := n < 0
	s := strconv.Itoa(n)
	if neg {
		s = s[1:]
	}
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + (len(s)-1)/3 + 1)
	if neg {
		b.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func ceilDiv(total, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}

func optionalIntVal(m map[string]any, key string) (int, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}
