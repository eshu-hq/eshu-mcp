package dispatch

// Response-budget guard, ported from go/internal/mcp/dispatch_budget.go at
// 9922b49. The OTEL instruments (per-tool histogram, over-budget/fallback/
// page counters) stay in core: the destination has no telemetry bootstrap
// yet (NOT_CHECKED under #9498), so the record calls are dropped and the
// operator-visible slog lines are kept. Every sizing, paging, and envelope
// decision is unchanged. See docs/parity.md.

import (
	"encoding/json"
	"log/slog"
	"sync"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/rankwalk"
	"github.com/eshu-hq/eshu-mcp/internal/resultshape"
)

// defaultToolResponseByteBudget caps the serialized mcpToolResult, excluding
// the enclosing JSON-RPC response and transport newline. It matches the
// source census pin: TestToolRegistryCensusDispatchBounds fails the source
// build when this is not 256 KiB, and the dest parity script locks the same
// value from this side.
const defaultToolResponseByteBudget = 256 * 1024

// errorCodeResponseOverBudget is the canonical error code returned when a
// tool response exceeds the dispatch response-size budget.
const errorCodeResponseOverBudget ErrorCode = "mcp_response_over_budget"

// pagePositionKey is the row field a re-ranked page carries with each row's
// place in the page's offset order.
const pagePositionKey = "page_position"

// budgetPageReason is the reason string a budget page reports in
// data.budget_page.reason and in the truth.omissions detail.
const budgetPageReason = "response_byte_budget"

// budgetPage is the outcome of trimming an over-budget success envelope to
// a page of whole rows.
type budgetPage struct {
	result       *Result
	rowsReturned int
	rowsAvail    int
	bytes        int
}

var boundedToolLabels = sync.OnceValue(func() map[string]bool {
	labels := map[string]bool{"unknown": true}
	for _, name := range registry.ToolNames() {
		labels[name] = true
	}
	return labels
})

// boundedToolLabel returns a registered tool name or the one unknown bucket,
// so an unregistered name cannot grow an operator log label without bound.
func boundedToolLabel(requested string) string {
	if boundedToolLabels()[requested] {
		return requested
	}
	return "unknown"
}

// applyResponseBudget enforces a serialized response-size budget on a
// dispatch result. When budget <= 0 the guard is disabled and the result is
// returned unchanged. The budget counts the serialized result as sent in
// result.Shape. Under the dual shape, if both complete copies exceed the
// budget but the full embedded resource fits, the structured copy is
// omitted. The structured shape sends one copy, so it skips that step. If
// the result still exceeds the budget and resolveListPagingSpec classifies
// the response as safely auto-pageable, trimToBudgetPage trims it to the
// largest page of whole rows that fits, marked truncated with synchronized
// continuation metadata (next_offset, next_cursor, rank_walk.next_cursor,
// and pagination.next_args). Otherwise, or when the first row alone is over
// budget, a bounded error envelope replaces the result.
//
// The replacement is itself an error envelope (IsError=true) so MCP clients
// and summarizers treat it as a structured failure, not partial data. A
// structured log event records every budget hit for 3 AM operability.
func applyResponseBudget(result *Result, toolName string, budget int, logger *slog.Logger) *Result {
	if result == nil {
		return result
	}
	result.ToolName = toolName
	result.Shape = resultshape.OrDual(result.Shape)
	mode := result.Shape
	if budget <= 0 {
		return result
	}
	label := boundedToolLabel(toolName)
	size := estimateResponseBytes(result)
	if size <= budget {
		return result
	}
	// The resource fallback exists because the dual shape sends the payload
	// twice. The structured shape sends it once, so size is already the
	// emitted size and goes straight to a page or the error envelope.
	singleCopy := mode == resultshape.Structured
	emittedSize := size
	if !singleCopy {
		result.ResourceOnly = true
		emittedSize = estimateResponseBytes(result)
	}
	if !singleCopy && emittedSize > 0 && emittedSize <= budget {
		if logger != nil {
			logger.Info("mcp tool response resource fallback",
				"tool", label,
				"shape", string(mode),
				"response_bytes", size,
				"emitted_bytes", emittedSize,
				"budget_bytes", budget,
			)
		}
		return result
	}
	if page, ok := trimToBudgetPage(result, toolName, budget); ok {
		if logger != nil {
			logger.Info("mcp tool response budget page",
				"tool", label,
				"shape", string(mode),
				"response_bytes", size,
				"emitted_bytes", page.bytes,
				"budget_bytes", budget,
				"rows_returned", page.rowsReturned,
				"rows_available", page.rowsAvail,
			)
		}
		return page.result
	}
	if logger != nil {
		// resource_bytes is the size of the resource-only copy, so it exists
		// only where that copy was measured. The structured shape has no such
		// copy: response_bytes is already the single emitted size.
		attrs := []any{
			"tool", label,
			"shape", string(mode),
			"response_bytes", size,
		}
		if !singleCopy {
			attrs = append(attrs, "resource_bytes", emittedSize)
		}
		attrs = append(attrs, "budget_bytes", budget)
		logger.Warn("mcp tool response over budget", attrs...)
	}
	overBudget := overBudgetResult(label, size, budget)
	overBudget.Shape = mode
	return overBudget
}

// estimateResponseBytes returns the exact serialized size of mcpToolResult,
// including the summary, embedded resource, and optional structured copy. It
// excludes the JSON-RPC wrapper and transport newline, as the old guard did.
// A marshal failure yields 0 so the guard does not refuse an unsized response.
func estimateResponseBytes(result *Result) int {
	if result == nil {
		return 0
	}
	encoded, err := json.Marshal(RenderToolResult(result.ToolName, result))
	if err != nil {
		return 0
	}
	return len(encoded)
}

// trimToBudgetPage trims an over-budget success envelope to the largest page
// of whole rows that fits budget in its single-copy form. It reports false
// when the tool does not safely page, the response is not an ordered row list,
// a cursor cannot be safely re-minted from the last kept row, or even the
// first row alone is over budget; the caller then keeps the over-budget error
// envelope.
//
// The trim runs on the serialized-size measure the budget itself uses
// (estimateResponseBytes), not on an estimate, so a returned page is within
// budget by construction. Offset tools preserve offset order (or page_position
// order when re-ranked) and advance next_offset / pagination.next_args.offset
// to requestOffset + kept. Keyset-cursor tools re-mint next_cursor and
// pagination.next_args from rows[keep-1]. Rank-walk pages cut in walk order
// and re-mint rank_walk.next_cursor through rankwalk.TrimWalk. The cut is a
// binary search over whole rows; a row is never split.
func trimToBudgetPage(result *Result, toolName string, budget int) (budgetPage, bool) {
	if result == nil || result.IsError {
		return budgetPage{}, false
	}
	// A dual page is a single-copy resource-only result; a structured page
	// is already single-copy, so it never sets ResourceOnly.
	mode := resultshape.OrDual(result.Shape)
	envelope := result.Envelope
	if envelope == nil || envelope.Error != nil {
		return budgetPage{}, false
	}
	data, ok := envelope.Data.(map[string]any)
	if !ok {
		return budgetPage{}, false
	}
	spec, rows, ok := resolveListPagingSpec(toolName, data)
	if !ok || len(rows) < 2 {
		return budgetPage{}, false
	}

	var positions []int
	if spec.mode == pagingModeOffset {
		positions, ok = rowPagePositions(rows)
		if !ok {
			return budgetPage{}, false
		}
	}
	offset := 0
	if spec.mode == pagingModeOffset {
		offset = resolveRequestOffset(data, result.RequestOffset, len(rows))
	}

	candidate := func(keep int) (*Result, bool) {
		var kept []any
		var cursor map[string]any
		var walk any

		switch spec.mode {
		case pagingModeOffset:
			kept = offsetPrefix(rows, positions, keep)
		case pagingModeCursor:
			kept = rows[:keep]
			lastRow, rowOK := kept[len(kept)-1].(map[string]any)
			if !rowOK {
				return nil, false
			}
			var cursorOK bool
			cursor, cursorOK = mintCursorFromRow(lastRow, spec.cursorBindings)
			if !cursorOK {
				return nil, false
			}
		case pagingModeRankWalk:
			kept = rows[:keep]
			var walkOK bool
			walk, walkOK = rankwalk.TrimWalk(data[rankwalk.BlockKey], kept)
			if !walkOK {
				return nil, false
			}
		default:
			return nil, false
		}

		page := buildBudgetPagedEnvelope(envelope, data, spec, kept, len(rows), keep, offset, budget, cursor, walk)
		return &Result{
			Value:        page,
			Envelope:     page,
			ToolName:     toolName,
			Shape:        mode,
			ResourceOnly: mode == resultshape.Dual,
		}, true
	}

	first, firstOK := candidate(1)
	if !firstOK {
		return budgetPage{}, false
	}
	if size := estimateResponseBytes(first); size <= 0 || size > budget {
		return budgetPage{}, false
	}
	// The full row set is known to be over budget in this form, so the answer
	// lies in [1, len(rows)-1]; keep is the largest count known to fit.
	keep, over := 1, len(rows)
	for over-keep > 1 {
		middle := keep + (over-keep)/2
		midResult, midOK := candidate(middle)
		if !midOK {
			return budgetPage{}, false
		}
		if size := estimateResponseBytes(midResult); size > 0 && size <= budget {
			keep = middle
		} else {
			over = middle
		}
	}
	page, ok := candidate(keep)
	if !ok {
		return budgetPage{}, false
	}
	return budgetPage{
		result:       page,
		rowsReturned: keep,
		rowsAvail:    len(rows),
		bytes:        estimateResponseBytes(page),
	}, true
}

// rowPagePositions returns each row's position in the page's offset order. A
// page the handler did not re-rank carries no page_position key, so row i
// sits at position i. A re-ranked page must give every row a distinct
// integer position in [0, len(rows)); anything else reports false, and the
// caller keeps the over-budget error envelope rather than cut at a position
// it cannot prove.
func rowPagePositions(rows []any) ([]int, bool) {
	positions := make([]int, len(rows))
	seen := make([]bool, len(rows))
	keyed := 0
	for index, row := range rows {
		fields, ok := row.(map[string]any)
		if !ok {
			return nil, false
		}
		raw, present := fields[pagePositionKey]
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

// offsetPrefix returns the rows whose offset position is below keep, in the
// order the handler displayed them. For a page that was not re-ranked this
// is rows[:keep].
func offsetPrefix(rows []any, positions []int, keep int) []any {
	kept := make([]any, 0, keep)
	for index, row := range rows {
		if positions[index] < keep {
			kept = append(kept, row)
		}
	}
	return kept
}

// recountClipped rewrites a response-level clipped-row count over the kept
// rows. It does nothing when the response never carried the count.
func recountClipped(page map[string]any, countKey, rowKey string, rows []any) {
	if _, present := page[countKey]; !present {
		return
	}
	clipped := 0
	for _, row := range rows {
		fields, ok := row.(map[string]any)
		if ok && fields[rowKey] == true {
			clipped++
		}
	}
	page[countKey] = clipped
}
