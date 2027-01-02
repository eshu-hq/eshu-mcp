// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

// Result rendering, ported from go/internal/mcp/dispatch_envelope.go at
// 9922b49 (renderToolResult, mcpToolErrorResult, mcpToolErrorResultForCall).
// The MCP tool-result wire types live here because they are dispatch's
// output contract; the transport serves them without re-shaping. Telemetry
// record calls are dropped; the source keeps no log lines in these paths.
// See docs/internal/parity.md.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// ToolContent is one MCP content block.
type ToolContent struct {
	Type     string        `json:"type"`
	Text     string        `json:"text,omitempty"`
	Resource *ToolResource `json:"resource,omitempty"`
}

// ToolResource is one MCP embedded-resource block.
type ToolResource struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
}

// ToolResult is the MCP tools/call result the transport serves.
type ToolResult struct {
	Content           []ToolContent     `json:"content"`
	StructuredContent any               `json:"structuredContent,omitempty"`
	IsError           bool              `json:"isError,omitempty"`
	Meta              map[string]string `json:"_meta,omitempty"`
}

// renderToolResult keeps MCP response construction shared by the byte guard
// and the transport, so the measured shape is the one sent to clients. The
// dual shape sends a text summary, the payload as an embedded resource, and
// structuredContent (omitted when ResourceOnly). The structured shape sends
// the text summary and structuredContent only.
func RenderToolResult(toolName string, result *Result) ToolResult {
	if result.Prebuilt != nil {
		return renderPrebuilt(toolName, result)
	}
	structuredShape := resultshape.OrDual(result.Shape) == resultshape.Structured
	var structuredContent any
	if result.Envelope != nil {
		summaryText := "MCP dispatch failed; details in structuredContent.error"
		if !structuredShape || !result.GenericDispatchError {
			summaryText = summarizeToolText(toolName, result.Envelope)
		}
		summary := ToolContent{Type: "text", Text: summaryText}
		if structuredShape {
			return ToolResult{Content: []ToolContent{summary}, StructuredContent: result.Envelope, IsError: result.IsError}
		}
		resourceText, marshalErr := json.Marshal(result.Envelope)
		if marshalErr != nil {
			resourceText = nil
		}
		if !result.ResourceOnly {
			structuredContent = result.Envelope
		}
		return ToolResult{
			Content: []ToolContent{
				summary,
				{Type: "resource", Resource: &ToolResource{
					URI:      "eshu://tool-result/envelope",
					MimeType: "application/eshu.envelope+json",
					Text:     string(resourceText),
				}},
			},
			StructuredContent: structuredContent,
			IsError:           result.IsError,
		}
	}
	if structuredShape && result.NonObjectEncoding != "" {
		return ToolResult{
			Content:           []ToolContent{{Type: "text", Text: fmt.Sprintf("%s result is in structuredContent.value", toolName)}},
			StructuredContent: map[string]any{"value": result.Value},
			Meta:              map[string]string{"eshu/nonObjectEncoding": result.NonObjectEncoding},
			IsError:           result.IsError,
		}
	}
	summary := ToolContent{Type: "text", Text: summarizePlainToolText(toolName, result.Value)}
	if structuredShape {
		return ToolResult{Content: []ToolContent{summary}, StructuredContent: result.Value, IsError: result.IsError}
	}
	resourceText, marshalErr := json.Marshal(result.Value)
	if marshalErr != nil {
		resourceText = nil
	}
	if !result.ResourceOnly {
		structuredContent = result.Value
	}
	return ToolResult{
		Content: []ToolContent{
			summary,
			{Type: "resource", Resource: &ToolResource{
				URI:      "eshu://tool-result/payload",
				MimeType: "application/json",
				Text:     string(resourceText),
			}},
		},
		StructuredContent: structuredContent,
		IsError:           result.IsError,
	}
}

// renderPrebuilt returns a prebuilt result, dropping the duplicate copy when
// the guard asked for a single one: the text under structured, the structured
// content otherwise (the text or resource block carries the same JSON).
func renderPrebuilt(toolName string, result *Result) ToolResult {
	out := *result.Prebuilt
	if !result.ResourceOnly {
		return out
	}
	if resultshape.OrDual(result.Shape) == resultshape.Structured && out.StructuredContent != nil {
		out.Content = []ToolContent{{Type: "text", Text: toolName + " result is in structuredContent"}}
		return out
	}
	out.StructuredContent = nil
	return out
}

// ToolErrorResult renders a dispatch failure without a transport budget.
// Callers that can send a tools/call result use ToolErrorResultForCall, so
// generic structured errors pass through the exact wire-size guard.
func ToolErrorResult(mode resultshape.Mode, err error) ToolResult {
	return ToolErrorResultForCall(mode, "", err, nil, 0)
}

// ToolErrorResultForCall renders typed timeout/cancellation detail as
// before. A generic failure under structured gets an evidence-neutral error
// envelope, measured by the same renderer that sends it. Dual keeps its
// original bytes.
func ToolErrorResultForCall(mode resultshape.Mode, toolName string, err error, logger *slog.Logger, budget int) ToolResult {
	// A body over the raw read cap renders the same over-budget envelope
	// as the render budget: the wire read stops at cap+1, so the true
	// size is unknown beyond it and is reported as at least cap+1. The
	// core body itself is never echoed. The envelope then passes through
	// the render guard like any other result, so a disabled guard (budget
	// <= 0) leaves it untouched.
	if fired, ok := overBudgetCap(err); ok {
		if fired <= 0 {
			fired = readcontract.DefaultResponseByteBudget
		}
		var args map[string]any
		var wrapped *dispatchOverBudgetErr
		if errors.As(err, &wrapped) {
			args = wrapped.args
		}
		over := overBudgetResultWithArgs(toolName, fired+1, fired, args, true)
		over.Shape = resultshape.OrDual(mode)
		return RenderToolResult(toolName, applyResponseBudget(over, toolName, budget, logger))
	}
	structured, ok := dispatchErrorStructuredContent(err)
	if !ok && resultshape.OrDual(mode) == resultshape.Structured {
		envelope := &ResponseEnvelope{Error: &ErrorEnvelope{
			Code: "mcp_dispatch_error", Message: err.Error(), Capability: "mcp.dispatch",
		}}
		result := applyResponseBudget(&Result{
			Value: envelope, Envelope: envelope, IsError: true,
			Shape: resultshape.Structured, GenericDispatchError: true,
		}, toolName, budget, logger)
		return RenderToolResult(toolName, result)
	}
	result := ToolResult{
		Content: []ToolContent{{Type: "text", Text: err.Error()}},
		IsError: true,
	}
	if !ok {
		return BudgetPrebuilt(mode, toolName, result, logger, budget)
	}
	result.StructuredContent = structured
	if resultshape.OrDual(mode) == resultshape.Structured {
		return BudgetPrebuilt(mode, toolName, result, logger, budget)
	}
	structuredJSON, marshalErr := json.Marshal(structured)
	if marshalErr != nil {
		structuredJSON = nil
	}
	result.Content = append(result.Content, ToolContent{
		Type: "resource",
		Resource: &ToolResource{
			URI:      "eshu://tool-error/dispatch",
			MimeType: "application/json",
			Text:     string(structuredJSON),
		},
	})
	return BudgetPrebuilt(mode, toolName, result, logger, budget)
}

// overBudgetCap reports the raw read cap that fired when err is a
// read-contract over-budget refusal. Anything else reports false and keeps
// the caller's rendering.
func overBudgetCap(err error) (int, bool) {
	var over *readcontract.OverBudgetError
	if !errors.As(err, &over) {
		return 0, false
	}
	return over.Budget, true
}
