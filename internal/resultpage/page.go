// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package resultpage

import (
	"maps"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/rankwalk"
)

// Reason is the reason string a budget page reports in data.budget_page.reason
// and in the truth.omissions detail.
const Reason = "response_byte_budget"

// pagePositionKey is the row field a re-ranked page carries with each row's
// place in the page's offset order.
const pagePositionKey = "page_position"

// Input describes one over-budget response data map.
type Input struct {
	// Tool is the MCP tool name, echoed in the recommended next call.
	Tool string
	// Args are the caller's arguments, echoed in the recommended next call.
	Args map[string]any
	// Data is the decoded success envelope data object.
	Data map[string]any
	// Collection is the data key holding the rows to cut.
	Collection string
	// MaxOffset is the largest offset the tool accepts, or 0 for no bound. A
	// next offset past it is not emitted because the tool would reject it.
	MaxOffset int
	// RequestOffset is an optional caller-supplied offset fallback when Data
	// omits offset.
	RequestOffset int
	// Budget is the response byte budget.
	Budget int
	// Size returns the serialized size of the response built from a candidate
	// data map, or 0 when it cannot be measured.
	Size func(data map[string]any, available int) int
	// KeysetCursor, when non-nil, enables keyset-paged trimming instead of
	// offset trimming: given the last retained row and its 0-based index, it
	// returns the continuation cursor fields to emit in next_cursor,
	// pagination.next_args, and response_hints.recommended_next_calls.
	KeysetCursor func(lastRow map[string]any, lastIndex int) (map[string]any, bool)
}

// Output is a page that fits the budget.
type Output struct {
	Data      map[string]any
	Returned  int
	Available int
}

// Trim cuts in.Data to the largest page of whole rows whose Size fits
// in.Budget. It reports false when the response is not a row list of at least
// two rows or even the first row alone is over budget.
func Trim(in Input) (Output, bool) {
	if in.Data == nil || in.Size == nil {
		return Output{}, false
	}
	rows, ok := in.Data[in.Collection].([]any)
	if !ok || len(rows) < 2 {
		return Output{}, false
	}
	if in.KeysetCursor != nil {
		return trimKeyset(in, in.Data, rows)
	}
	positions, ok := rowPagePositions(rows)
	if !ok {
		return Output{}, false
	}
	_, rankWalk := in.Data[rankwalk.BlockKey]
	cutFailed := false
	candidate := func(keep int) map[string]any {
		if !rankWalk {
			return dataFor(in, offsetPrefix(rows, positions, keep), len(rows), false, nil)
		}
		walk, ok := rankwalk.TrimWalk(in.Data[rankwalk.BlockKey], rows[:keep])
		cutFailed = cutFailed || !ok
		return dataFor(in, rows[:keep], len(rows), true, walk)
	}
	fits := func(keep int) bool {
		cand := candidate(keep)
		if cutFailed {
			return false
		}
		size := in.Size(cand, len(rows))
		return size > 0 && size <= in.Budget
	}
	if !fits(1) {
		return Output{}, false
	}
	// The full row set is known to be over budget, so the answer lies in
	// [1, len(rows)-1]; keep is the largest count known to fit.
	keep, over := 1, len(rows)
	for over-keep > 1 {
		middle := keep + (over-keep)/2
		if fits(middle) {
			keep = middle
		} else {
			over = middle
		}
	}
	out := candidate(keep)
	if cutFailed {
		return Output{}, false
	}
	return Output{Data: out, Returned: keep, Available: len(rows)}, true
}

// dataFor returns a copy of in.Data that carries only kept. The original data
// map and nested pagination/coverage maps are left untouched.
func dataFor(in Input, kept []any, available int, rankWalk bool, walk any) map[string]any {
	keep := len(kept)
	out := maps.Clone(in.Data)
	out[in.Collection] = kept

	_, hasFindingsCount := in.Data["findings_count"]
	_, hasRepoCount := in.Data["repository_count"]
	_, hasCount := in.Data["count"]
	if hasFindingsCount {
		out["findings_count"] = keep
	}
	if hasRepoCount {
		out["repository_count"] = keep
	}
	if hasCount || (!hasFindingsCount && !hasRepoCount) {
		out["count"] = keep
	}
	if cov, ok := in.Data["coverage"].(map[string]any); ok {
		if _, hasRet := cov["returned_count"]; hasRet {
			covCopy := maps.Clone(cov)
			covCopy["returned_count"] = keep
			if _, hasTrunc := covCopy["truncated"]; hasTrunc {
				covCopy["truncated"] = true
			}
			out["coverage"] = covCopy
		}
	}

	out["truncated"] = true
	offset := startOffset(in.Data, in.Args, in.RequestOffset, available)
	next := offset + keep
	continues := !rankWalk && (in.MaxOffset <= 0 || next <= in.MaxOffset)

	// The handler's own continuation points past the rows dropped here.
	delete(out, "next_offset")
	if continues {
		out["next_offset"] = next
	}
	if rankWalk {
		out[rankwalk.BlockKey] = walk
	} else if _, ok := out["next_cursor"].(map[string]any); ok {
		delete(out, "next_cursor")
		if continues {
			out["next_cursor"] = map[string]any{"offset": next}
		}
	}

	var nextArgs map[string]any
	if continues {
		nextArgs = map[string]any{"offset": next}
	} else if rankWalk {
		if walkMap, ok := walk.(map[string]any); ok {
			if nextCursor, ok := walkMap["next_cursor"].(string); ok && strings.TrimSpace(nextCursor) != "" {
				nextArgs = map[string]any{"rank_cursor": strings.TrimSpace(nextCursor)}
			}
		}
	}
	if pag, hasPag := buildPagination(in.Data, rankWalk, available, keep, offset, nextArgs); hasPag {
		out["pagination"] = pag
	}

	out["budget_page"] = map[string]any{
		"reason":         Reason,
		"budget_bytes":   in.Budget,
		"rows_returned":  keep,
		"rows_available": available,
	}
	advice := hints(in.Data)
	if continues {
		if call, ok := nextCall(in.Tool, in.Args, next); ok {
			advice["recommended_next_calls"] = []any{call}
		}
	}
	out[HintsKey] = advice
	recountClipped(out, "source_cache_clipped_rows", "source_cache_clipped", kept)
	recountClipped(out, "docstring_clipped_rows", "docstring_clipped", kept)
	return out
}

func buildPagination(data map[string]any, rankWalk bool, available, keep, offset int, nextArgs map[string]any) (map[string]any, bool) {
	existing, hasExisting := data["pagination"].(map[string]any)
	legacyTotal, hasLegacyTotal := numberInt(data["total_findings_count"])
	if !hasExisting && !hasLegacyTotal {
		return nil, false
	}
	block := map[string]any{}
	if hasExisting {
		block = maps.Clone(existing)
	} else {
		block["mode"] = "offset"
		if limit, ok := numberInt(data["limit"]); ok && limit > 0 {
			block["limit"] = limit
			block["total_pages"] = ceilDiv(legacyTotal, limit)
			block["current_page"] = (offset / limit) + 1
		}
		block["total_count"] = legacyTotal
		block["total_count_accuracy"] = "exact"
	}
	if rankWalk {
		block["mode"] = "cursor"
	}
	block["returned"] = keep
	block["has_more"] = true
	block["budget_trimmed"] = true
	delete(block, "next_args")
	if len(nextArgs) > 0 {
		merged := map[string]any{}
		if prev, ok := existing["next_args"].(map[string]any); ok {
			maps.Copy(merged, prev)
		}
		maps.Copy(merged, nextArgs)
		block["next_args"] = merged
	}
	return block, true
}

// startOffset reads the page's start offset from the response, then from the
// request arguments / RequestOffset, or falls back to pagination metadata.
func startOffset(data, args map[string]any, requestOffset, rowCount int) int {
	if n, ok := numberInt(data["offset"]); ok && n >= 0 {
		return n
	}
	if n, ok := numberInt(args["offset"]); ok && n >= 0 {
		return n
	}
	if requestOffset > 0 {
		return requestOffset
	}
	if pag, ok := data["pagination"].(map[string]any); ok {
		if nextArgs, ok := pag["next_args"].(map[string]any); ok {
			if nextOff, has := numberInt(nextArgs["offset"]); has && nextOff >= rowCount {
				return nextOff - rowCount
			}
		}
		curPage, hasCur := numberInt(pag["current_page"])
		limit, hasLimit := numberInt(pag["limit"])
		if hasCur && hasLimit && curPage > 1 && limit > 0 {
			return (curPage - 1) * limit
		}
	}
	if nextOff, ok := numberInt(data["next_offset"]); ok && nextOff >= rowCount {
		return nextOff - rowCount
	}
	return 0
}

func ceilDiv(total, pageSize int) int {
	if total <= 0 || pageSize <= 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}

func rowPagePositions(rows []any) ([]int, bool) {
	positions := make([]int, len(rows))
	seen := make([]bool, len(rows))
	keyed := 0
	for index, row := range rows {
		rowFields, ok := row.(map[string]any)
		if !ok {
			return nil, false
		}
		raw, present := rowFields[pagePositionKey]
		if !present {
			positions[index] = index
			continue
		}
		keyed++
		number, isNumber := raw.(float64)
		position := int(number)
		if !isNumber || float64(position) != number || position < 0 || position >= len(rows) || seen[position] {
			return nil, false
		}
		seen[position] = true
		positions[index] = position
	}
	return positions, keyed == 0 || keyed == len(rows)
}

func offsetPrefix(rows []any, positions []int, keep int) []any {
	kept := make([]any, 0, keep)
	for index, row := range rows {
		if positions[index] < keep {
			kept = append(kept, row)
		}
	}
	return kept
}

func recountClipped(data map[string]any, countKey, rowKey string, rows []any) {
	if _, present := data[countKey]; !present {
		return
	}
	clipped := 0
	for _, row := range rows {
		if rowFields, ok := row.(map[string]any); ok && rowFields[rowKey] == true {
			clipped++
		}
	}
	data[countKey] = clipped
}
