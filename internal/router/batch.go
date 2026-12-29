// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	// DefaultBatchCallTimeout bounds each individual tool call in batch_call_tools.
	DefaultBatchCallTimeout = readcontract.DefaultTimeout
	// DefaultBatchResponseByteBudget caps the aggregate serialized wire bytes of a
	// batch_call_tools response, matching the canonical 64 KiB MCP response budget.
	DefaultBatchResponseByteBudget = 64 * 1024
)

type batchCallItem struct {
	name      string
	arguments map[string]any
}

type batchItemResult struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	IsError bool   `json:"isError"`
	Result  any    `json:"result"`
}

type batchResponse struct {
	Results   []batchItemResult `json:"results"`
	Truncated bool              `json:"truncated,omitempty"`
}

// BatchCall serves batch_call_tools: validates the request and explicit 1..5
// call bounds, executes the calls concurrently with bounded concurrency
// (<= MaxBatchCalls) forwarding the caller's auth/session context per call,
// preserves original input order with partial failure isolation, and enforces
// per-call and aggregate response byte budgets (64 KiB by default).
func (e *Engine) BatchCall(ctx context.Context, req Request, args map[string]any) ToolResult {
	ctx, span := telemetry.Tracer(e.tracerProvider).Start(ctx, telemetry.SpanMCPRouterBatch)
	defer span.End()

	if errs, truncated := ValidateArgumentsDetail(toolSchema(BatchCallToolName), args); len(errs) != 0 {
		span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
		return invalidArgumentsResult(BatchCallToolName, errs, truncated)
	}
	rawCalls, ok := asSlice(args["calls"])
	if !ok || len(rawCalls) < 1 {
		span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
		return invalidArgumentsResult(BatchCallToolName, []FieldError{{
			Path:    "calls",
			Keyword: "minItems",
			Message: "must have at least 1 item",
		}}, false)
	}
	if len(rawCalls) > MaxBatchCalls {
		span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
		return invalidArgumentsResult(BatchCallToolName, []FieldError{{
			Path:    "calls",
			Keyword: "maxItems",
			Message: fmt.Sprintf("must have at most %d items", MaxBatchCalls),
		}}, false)
	}

	items := make([]batchCallItem, len(rawCalls))
	for i, raw := range rawCalls {
		obj, isObj := asObject(raw)
		if !isObj {
			span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
			return invalidArgumentsResult(BatchCallToolName, []FieldError{{
				Path:    fmt.Sprintf("calls[%d]", i),
				Keyword: "type",
				Message: "must be an object",
			}}, false)
		}
		name, isStr := obj["name"].(string)
		if !isStr {
			span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
			return invalidArgumentsResult(BatchCallToolName, []FieldError{{
				Path:    fmt.Sprintf("calls[%d].name", i),
				Keyword: "type",
				Message: "must be a string",
			}}, false)
		}
		callArgs := map[string]any{}
		if rawArgs, present := obj["arguments"]; present && rawArgs != nil {
			if decoded, isMap := rawArgs.(map[string]any); isMap {
				callArgs = decoded
			} else if converted, okObj := asObject(rawArgs); okObj {
				callArgs = converted
			}
		}
		items[i] = batchCallItem{name: name, arguments: callArgs}
	}

	span.SetAttributes(attribute.Int("mcp.router.batch_size", len(items)))
	results := make([]batchItemResult, len(items))
	sem := make(chan struct{}, MaxBatchCalls)
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, it batchCallItem) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = e.executeBatchItem(ctx, req, idx, it)
		}(i, item)
	}
	wg.Wait()

	return e.finalizeBatchResponse(ctx, span, batchResponse{Results: results})
}

func (e *Engine) executeBatchItem(ctx context.Context, req Request, idx int, item batchCallItem) batchItemResult {
	callCtx, cancel := context.WithTimeout(ctx, e.batchCallTimeout)
	defer cancel()

	out := e.Call(callCtx, req, map[string]any{
		"name":      item.name,
		"arguments": item.arguments,
	})

	var payload any
	var isError bool
	switch {
	case !out.Dispatched:
		payload = out.Result.StructuredContent
		isError = true
	case out.Err != nil:
		payload = batchErrorEnvelope("mcp_router_dispatch_failed", out.Err.Error(), map[string]any{"tool": out.Target})
		isError = true
	default:
		payload, isError = unwrapDispatchedValue(out.Value)
	}

	if e.batchPerCallByteBudget > 0 {
		if size := marshaledJSONSize(payload); size > e.batchPerCallByteBudget {
			isError = true
			payload = batchErrorEnvelope(
				"mcp_response_over_budget",
				fmt.Sprintf("batch item %d (%s) response exceeds %d byte per-call budget", idx, item.name, e.batchPerCallByteBudget),
				map[string]any{
					"tool":           item.name,
					"index":          idx,
					"response_bytes": size,
					"budget_bytes":   e.batchPerCallByteBudget,
				},
			)
		}
	}

	return batchItemResult{
		Index:   idx,
		Name:    item.name,
		IsError: isError,
		Result:  payload,
	}
}

func (e *Engine) finalizeBatchResponse(ctx context.Context, span trace.Span, resp batchResponse) ToolResult {
	budget := e.batchResponseByteBudget
	res := jsonResult(resp, false)
	if budget <= 0 {
		span.SetAttributes(attribute.String("mcp.router.outcome", "ok"))
		return res
	}
	totalBytes := marshaledJSONSize(res)
	if totalBytes <= budget {
		span.SetAttributes(attribute.String("mcp.router.outcome", "ok"))
		return res
	}

	evicted := make([]bool, len(resp.Results))
	evictedCount := 0
	for totalBytes > budget {
		victim := -1
		maxSize := -1
		for i, item := range resp.Results {
			if evicted[i] {
				continue
			}
			size := marshaledJSONSize(item.Result)
			if size > maxSize || (size == maxSize && i > victim) {
				maxSize = size
				victim = i
			}
		}
		if victim < 0 {
			break
		}
		evicted[victim] = true
		evictedCount++
		resp.Truncated = true
		resp.Results[victim].IsError = true
		resp.Results[victim].Result = batchErrorEnvelope(
			"mcp_response_over_budget",
			fmt.Sprintf("batch item %d (%s) omitted to fit %d byte aggregate response budget", victim, resp.Results[victim].Name, budget),
			map[string]any{
				"tool":         resp.Results[victim].Name,
				"index":        victim,
				"budget_bytes": budget,
			},
		)
		res = jsonResult(resp, false)
		totalBytes = marshaledJSONSize(res)
	}

	if totalBytes <= budget && evictedCount < len(resp.Results) {
		span.SetAttributes(attribute.String("mcp.router.outcome", "truncated"))
		e.logger.InfoContext(ctx, "mcp router: batch_call_tools response truncated to fit budget",
			"calls", len(resp.Results),
			"evicted_calls", evictedCount,
			"emitted_bytes", totalBytes,
			"budget_bytes", budget,
		)
		return res
	}

	span.SetAttributes(attribute.String("mcp.router.outcome", "over_budget"))
	span.SetStatus(codes.Error, "over_budget")
	e.logger.WarnContext(ctx, "mcp router: batch_call_tools response over aggregate budget",
		"calls", len(resp.Results),
		"budget_bytes", budget,
	)
	return errorResult(
		"mcp_response_over_budget",
		fmt.Sprintf("batch_call_tools response exceeds %d byte aggregate budget", budget),
		map[string]any{
			"tool":         BatchCallToolName,
			"calls":        len(resp.Results),
			"budget_bytes": budget,
		},
	)
}

func batchErrorEnvelope(code, message string, details map[string]any) map[string]any {
	return map[string]any{
		"data":  nil,
		"truth": nil,
		"error": map[string]any{
			"code":       code,
			"message":    message,
			"capability": "mcp.router",
			"details":    details,
		},
	}
}

func marshaledJSONSize(value any) int {
	raw, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	return len(raw)
}

// unwrapDispatchedValue extracts the machine-readable payload and isError flag
// from a Dispatcher result (router.ToolResult, dispatch.ToolResult, or plain
// value) without coupling internal/router to internal/dispatch.
func unwrapDispatchedValue(value any) (any, bool) {
	switch v := value.(type) {
	case ToolResult:
		return extractRouterToolResult(v), v.IsError
	case *ToolResult:
		if v == nil {
			return nil, false
		}
		return extractRouterToolResult(*v), v.IsError
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return value, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return value, false
	}
	if !isMCPToolResultObject(obj) {
		return value, false
	}

	var wire struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Resource *struct {
				Text string `json:"text"`
			} `json:"resource"`
		} `json:"content"`
		StructuredContent any  `json:"structuredContent"`
		IsError           bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return value, false
	}
	if wire.StructuredContent != nil {
		return wire.StructuredContent, wire.IsError
	}
	for _, block := range wire.Content {
		if block.Resource != nil && block.Resource.Text != "" {
			var decoded any
			if err := json.Unmarshal([]byte(block.Resource.Text), &decoded); err == nil {
				return decoded, wire.IsError
			}
			return block.Resource.Text, wire.IsError
		}
	}
	for _, block := range wire.Content {
		if block.Text != "" {
			var decoded any
			if err := json.Unmarshal([]byte(block.Text), &decoded); err == nil {
				return decoded, wire.IsError
			}
			return block.Text, wire.IsError
		}
	}
	return nil, wire.IsError
}

func extractRouterToolResult(res ToolResult) any {
	if res.StructuredContent != nil {
		return res.StructuredContent
	}
	if len(res.Content) > 0 {
		return res.Content[0].Text
	}
	return nil
}

func isMCPToolResultObject(obj map[string]json.RawMessage) bool {
	contentRaw, hasContent := obj["content"]
	if !hasContent {
		return false
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(contentRaw, &arr); err != nil {
		return false
	}
	for key := range obj {
		switch key {
		case "content", "structuredContent", "isError", "_meta":
		default:
			return false
		}
	}
	return true
}
