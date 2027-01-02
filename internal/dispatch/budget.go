// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

// Response-budget guard, ported from go/internal/mcp/dispatch_budget.go:
// enforces the 64 KiB default MCP wire byte budget (overridable via
// ESHU_MCP_RESPONSE_BYTE_BUDGET), applies universal fields projection and
// truncation response_hints before sizing, and auto-pages any provably
// offset-paged (or, for list_cloud_resources, keyset-paged) list response to
// whole rows via internal/resultpage. Operator signals are recorded through
// internal/telemetry metrics and structured slog lines. See
// docs/internal/parity.md.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/fields"
	"github.com/eshu-hq/eshu-mcp/internal/resultpage"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// defaultToolResponseByteBudget caps the serialized ToolResult, excluding the
// enclosing JSON-RPC response and transport newline. 64 KiB matches core
// (roughly 16k tokens at the repo's ~4-bytes-per-token heuristic) and
// is overridable via ESHU_MCP_RESPONSE_BYTE_BUDGET.
const defaultToolResponseByteBudget = 64 * 1024

// ResponseByteBudgetEnv overrides defaultToolResponseByteBudget for a server
// or direct dispatch call.
const ResponseByteBudgetEnv = "ESHU_MCP_RESPONSE_BYTE_BUDGET"

// errorCodeResponseOverBudget is the canonical error code returned when a
// tool response exceeds the dispatch response-size budget.
const errorCodeResponseOverBudget ErrorCode = "mcp_response_over_budget"

// budgetPageReason is the reason string a budget page reports in
// data.budget_page.reason and in the truth.omissions detail.
const budgetPageReason = resultpage.Reason

// ResponseByteBudgetFromEnv parses the environment override. An unset value
// selects the 64 KiB default; anything that is not a positive integer logs an
// error and also selects the default.
func ResponseByteBudgetFromEnv(raw string, logger *slog.Logger) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultToolResponseByteBudget
	}
	budget, err := strconv.Atoi(raw)
	if err != nil || budget <= 0 {
		if logger != nil {
			logger.Error("invalid mcp response byte budget, using the default",
				"variable", ResponseByteBudgetEnv,
				"value", truncateForLog(raw),
				"budget_bytes", defaultToolResponseByteBudget,
			)
		}
		return defaultToolResponseByteBudget
	}
	return budget
}

func truncateForLog(value string) string {
	const limit = 64
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}

// budgetPage is the outcome of trimming an over-budget success envelope to
// a page of whole rows.
type budgetPage struct {
	result          *Result
	rowsReturned    int
	rowsAvail       int
	sectionsTrimmed int
	bytes           int
}

// boundedToolLabel returns a registered or router tool name or the one unknown
// bucket, so an unregistered name cannot grow an operator log or metric label
// without bound.
func boundedToolLabel(requested string) string {
	return telemetry.BoundedToolLabel(requested)
}

// applyResponseBudget applies the call's fields projection and truncation
// hints, then enforces a serialized response-size budget on a dispatch result.
// When budget <= 0 the guard is disabled and the shaped result is returned.
// Under the dual shape (or a prebuilt two-copy result), if both copies exceed
// the budget but a single copy fits, the duplicate copy is omitted. If the
// result still exceeds the budget and pagingPlan proves the response is safely
// offset-pageable, trimToBudgetPage trims it to the largest page of whole rows
// that fits. Otherwise a bounded mcp_response_over_budget error envelope
// replaces the result.
func applyResponseBudget(result *Result, toolName string, budget int, logger *slog.Logger) *Result {
	return applyResponseBudgetWithMetrics(context.Background(), result, toolName, budget, logger, nil)
}

func applyResponseBudgetWithMetrics(ctx context.Context, result *Result, toolName string, budget int, logger *slog.Logger, metrics *telemetry.Metrics) *Result {
	out, _ := applyResponseBudgetDeferred(ctx, result, toolName, budget, logger, metrics, false)
	return out
}

func applyResponseBudgetDeferred(ctx context.Context, result *Result, toolName string, budget int, logger *slog.Logger, metrics *telemetry.Metrics, deferOverBudget bool) (*Result, func()) {
	if result == nil {
		return result, nil
	}
	result.ToolName = toolName
	result.Shape = resultshape.OrDual(result.Shape)
	mode := result.Shape
	// Snapshot keyset cursors before fields projection can strip id or
	// resource_type from list_cloud_resources rows.
	var cloudCursors []resultpage.CloudResourceCursor
	if toolName == "list_cloud_resources" && result.Envelope != nil {
		cloudCursors = resultpage.SnapshotCloudResourceCursors(result.Envelope.Data)
	}
	shapeResultData(result)
	label := boundedToolLabel(toolName)
	if budget <= 0 {
		if metrics != nil {
			metrics.RecordResponseBytes(ctx, label, estimateResponseBytes(result))
		}
		return result, nil
	}
	size := estimateResponseBytes(result)
	if size <= budget {
		metrics.RecordResponseBytes(ctx, label, size)
		return result, nil
	}
	// The resource fallback exists because the dual shape sends the payload
	// twice. The structured shape sends it once, so size is already the
	// emitted size and goes straight to a page or the error envelope. A
	// prebuilt result (router answer or dispatch error) may carry two copies
	// whatever the shape.
	singleCopy := mode == resultshape.Structured && result.Prebuilt == nil
	emittedSize := size
	if !singleCopy {
		result.ResourceOnly = true
		emittedSize = estimateResponseBytes(result)
	}
	if !singleCopy && emittedSize > 0 && emittedSize <= budget {
		metrics.RecordResponseBytes(ctx, label, emittedSize)
		if logger != nil {
			logger.InfoContext(ctx, "mcp tool response resource fallback",
				"tool", label,
				"shape", string(mode),
				"response_bytes", size,
				"emitted_bytes", emittedSize,
				"budget_bytes", budget,
			)
		}
		return result, nil
	}
	if page, ok := trimToBudgetPageWithCursors(result, toolName, budget, cloudCursors); ok {
		metrics.RecordResponseBytes(ctx, label, page.bytes)
		if logger != nil {
			logger.InfoContext(ctx, "mcp tool response budget page",
				"tool", label,
				"shape", string(mode),
				"response_bytes", size,
				"emitted_bytes", page.bytes,
				"budget_bytes", budget,
				"rows_returned", page.rowsReturned,
				"rows_available", page.rowsAvail,
			)
		}
		return page.result, nil
	}
	if page, ok := trimDossierToBudget(result, toolName, budget); ok {
		metrics.RecordResponseBytes(ctx, label, page.bytes)
		if logger != nil {
			logger.InfoContext(ctx, "mcp tool response dossier budget trim",
				"tool", label,
				"shape", string(mode),
				"response_bytes", size,
				"emitted_bytes", page.bytes,
				"budget_bytes", budget,
				"sections_trimmed", page.sectionsTrimmed,
				"rows_returned", page.rowsReturned,
				"rows_available", page.rowsAvail,
			)
		}
		return page.result, nil
	}
	emit := func() {
		metrics.RecordResponseBytes(ctx, label, size)
		metrics.RecordResponseOverBudget(ctx, label)
		if logger != nil {
			attrs := []any{
				"tool", label,
				"shape", string(mode),
				"response_bytes", size,
			}
			if !singleCopy {
				attrs = append(attrs, "resource_bytes", emittedSize)
			}
			attrs = append(attrs, "budget_bytes", budget)
			logger.WarnContext(ctx, "mcp tool response over budget", attrs...)
		}
	}
	overBudget := overBudgetResultWithArgs(label, size, budget, result.Args, false)
	overBudget.Shape = mode
	if deferOverBudget {
		return overBudget, emit
	}
	emit()
	return overBudget, nil
}

// estimateResponseBytes returns the exact serialized size of ToolResult,
// excluding the JSON-RPC wrapper and transport newline.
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

// shapeResultData applies the call's fields projection to a success payload
// and annotates a truncated one with narrowing hints, before it is sized.
func shapeResultData(result *Result) {
	if result.IsError || result.Prebuilt != nil {
		return
	}
	if result.Envelope == nil {
		result.Value = projectValue(result.Fields, result.Value)
		return
	}
	if result.Envelope.Error != nil {
		return
	}
	data := result.Fields.Project(result.Envelope.Data)
	annotated := false
	if object, ok := data.(map[string]any); ok {
		if hinted, added := resultpage.Annotate(object); added {
			data, annotated = hinted, true
		}
	}
	if result.Fields.Empty() && !annotated {
		return
	}
	envelope := *result.Envelope
	envelope.Data = data
	result.Envelope = &envelope
	result.Value = &envelope
}

// projectValue projects a non-envelope payload, including raw JSON, keeping
// JSON numbers exact.
func projectValue(set fields.Set, value any) any {
	raw, ok := value.(json.RawMessage)
	if !ok || set.Empty() {
		return set.Project(value)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return value
	}
	encoded, err := json.Marshal(set.Project(decoded))
	if err != nil {
		return value
	}
	return json.RawMessage(encoded)
}
