// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"maps"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/rankwalk"
)

// requestOffsetFromArgs extracts a non-negative integer offset from tool args.
func requestOffsetFromArgs(args map[string]any) int {
	if n, ok := optionalIntVal(args, "offset"); ok && n > 0 {
		return n
	}
	return 0
}

// resolveRequestOffset determines the starting offset of the current page from
// data["offset"], the dispatched request offset, pre-trim next_args/next_offset,
// or current_page/limit.
func resolveRequestOffset(data map[string]any, requestOffset, rowCount int) int {
	if n, ok := optionalIntVal(data, "offset"); ok && n >= 0 {
		return n
	}
	if requestOffset > 0 {
		return requestOffset
	}
	if pag, ok := data["pagination"].(map[string]any); ok {
		if nextArgs, ok := pag["next_args"].(map[string]any); ok {
			if nextOff, has := optionalIntVal(nextArgs, "offset"); has && nextOff >= rowCount {
				return nextOff - rowCount
			}
		}
		curPage := intVal(pag, "current_page")
		limit := intVal(pag, "limit")
		if curPage > 1 && limit > 0 {
			return (curPage - 1) * limit
		}
	}
	if nextOff, ok := optionalIntVal(data, "next_offset"); ok && nextOff >= rowCount {
		return nextOff - rowCount
	}
	return 0
}

// buildBudgetPagedEnvelope returns a copy-on-write envelope carrying only kept
// rows, synchronized legacy fields, and an updated canonical pagination block.
func buildBudgetPagedEnvelope(
	envelope *ResponseEnvelope,
	data map[string]any,
	spec listPagingSpec,
	kept []any,
	available, keep, offset, budget int,
	cursor map[string]any,
	walk any,
) *ResponseEnvelope {
	page := make(map[string]any, len(data)+3)
	maps.Copy(page, data)

	page[spec.arrayKey] = kept
	if spec.countKey != "" {
		if _, present := data[spec.countKey]; present {
			page[spec.countKey] = keep
		}
	}
	if _, hasCount := data["count"]; hasCount {
		page["count"] = keep
	}
	if _, hasFindingsCount := data["findings_count"]; hasFindingsCount {
		page["findings_count"] = keep
	}
	if cov, ok := data["coverage"].(map[string]any); ok {
		if _, hasRet := cov["returned_count"]; hasRet {
			covCopy := make(map[string]any, len(cov))
			maps.Copy(covCopy, cov)
			covCopy["returned_count"] = keep
			if _, hasTrunc := covCopy["truncated"]; hasTrunc {
				covCopy["truncated"] = true
			}
			page["coverage"] = covCopy
		}
	}

	page["truncated"] = true
	page["budget_page"] = map[string]any{
		"reason":         budgetPageReason,
		"budget_bytes":   budget,
		"rows_returned":  keep,
		"rows_available": available,
	}

	var nextArgs map[string]any
	switch spec.mode {
	case pagingModeOffset:
		delete(page, "next_cursor")
		if spec.maxOffset == 0 || offset+keep <= spec.maxOffset {
			nextOffset := offset + keep
			page["next_offset"] = nextOffset
			nextArgs = map[string]any{"offset": nextOffset}
		} else {
			delete(page, "next_offset")
		}
	case pagingModeCursor:
		delete(page, "next_offset")
		cursorCopy := make(map[string]any, len(cursor))
		maps.Copy(cursorCopy, cursor)
		page["next_cursor"] = cursorCopy
		nextArgs = make(map[string]any, len(cursor))
		maps.Copy(nextArgs, cursor)
	case pagingModeRankWalk:
		delete(page, "next_offset")
		page[rankwalk.BlockKey] = walk
		if walkMap, ok := walk.(map[string]any); ok {
			if nextCursor := strings.TrimSpace(stringVal(walkMap, "next_cursor")); nextCursor != "" {
				nextArgs = map[string]any{"rank_cursor": nextCursor}
			}
		}
	}

	page["pagination"] = buildTrimmedPagination(data, spec, available, keep, offset, nextArgs)
	recountClipped(page, "source_cache_clipped_rows", "source_cache_clipped", kept)
	recountClipped(page, "docstring_clipped_rows", "docstring_clipped", kept)

	var truth *TruthEnvelope
	if envelope.Truth != nil {
		copied := *envelope.Truth
		copied.Truncated = true
		copied.Omissions = append(append([]TruthOmission(nil), copied.Omissions...), TruthOmission{
			Section: spec.arrayKey,
			Detail:  budgetPageReason,
			Total:   available,
		})
		truth = &copied
	}
	return &ResponseEnvelope{Data: page, Truth: truth, Error: envelope.Error}
}

func buildTrimmedPagination(
	data map[string]any,
	spec listPagingSpec,
	available, keep, offset int,
	nextArgs map[string]any,
) map[string]any {
	pag := make(map[string]any, 11)
	if existing, ok := data["pagination"].(map[string]any); ok {
		maps.Copy(pag, existing)
	}

	modeName := "offset"
	if spec.mode == pagingModeCursor || spec.mode == pagingModeRankWalk {
		modeName = "cursor"
	}
	pag["mode"] = modeName
	pag["returned"] = keep
	pag["has_more"] = true
	pag["budget_trimmed"] = true

	pageLimit, hasLimit := optionalIntVal(pag, "limit")
	if !hasLimit || pageLimit <= 0 {
		if limit, ok := optionalIntVal(data, "limit"); ok && limit > 0 {
			pag["limit"] = limit
			pageLimit = limit
			hasLimit = true
		}
	}

	accuracy := strings.TrimSpace(stringVal(pag, "total_count_accuracy"))
	totalCount, hasTotal := optionalIntVal(pag, "total_count")
	if !hasTotal {
		if legacyTotal, ok := optionalIntVal(data, "total_findings_count"); ok {
			totalCount = legacyTotal
			hasTotal = true
			accuracy = "exact"
		}
	}

	if hasTotal && totalCount > 0 && accuracy != "lower_bound" {
		pag["total_count"] = totalCount
		if accuracy == "" {
			accuracy = "exact"
		}
		pag["total_count_accuracy"] = accuracy
		pageSize := pageLimit
		if !hasLimit || pageSize <= 0 {
			pageSize = keep
		}
		pag["total_pages"] = ceilDiv(totalCount, pageSize)
		if spec.mode == pagingModeOffset {
			if existingPage, ok := optionalIntVal(pag, "current_page"); ok && existingPage > 0 {
				pag["current_page"] = existingPage
			} else if pageSize > 0 {
				pag["current_page"] = (offset / pageSize) + 1
			}
		} else if spec.mode == pagingModeCursor && intVal(pag, "current_page") == 1 {
			pag["current_page"] = 1
		} else {
			delete(pag, "current_page")
		}
	} else {
		minTotal := max(totalCount, available)
		if spec.mode == pagingModeOffset {
			minTotal = max(minTotal, offset+available)
		}
		pag["total_count"] = minTotal
		pag["total_count_accuracy"] = "lower_bound"
		delete(pag, "total_pages")
		delete(pag, "current_page")
	}

	if len(nextArgs) > 0 {
		pag["next_args"] = nextArgs
	} else {
		delete(pag, "next_args")
	}
	return pag
}
