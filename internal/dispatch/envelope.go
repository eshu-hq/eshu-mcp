// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

// Wire envelope types and result rendering, ported from
// go/internal/mcp/dispatch_envelope.go at 9922b49. The structs mirror
// go/internal/query/querycontract/truth.go at that commit field for field,
// so a passed-through envelope re-marshals byte-identically; Data stays any
// so new payload keys survive without a type change. OTEL record calls are
// replaced by the slog lines the source keeps. See docs/internal/parity.md.

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/eshu-hq/eshu-mcp/internal/fields"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// ErrorCode is a stable machine-readable query error code.
type ErrorCode string

// ErrorEnvelope carries a stable query error.
type ErrorEnvelope struct {
	Code          ErrorCode      `json:"code"`
	Message       string         `json:"message"`
	Capability    string         `json:"capability,omitempty"`
	CorrelationID string         `json:"correlation_id,omitempty"`
	Profiles      *ErrorProfiles `json:"profiles,omitempty"`
	Details       map[string]any `json:"details,omitempty"`
}

// ErrorProfiles names the active and minimum required profiles.
type ErrorProfiles struct {
	Current  string `json:"current,omitempty"`
	Required string `json:"required,omitempty"`
}

// ResponseEnvelope is the canonical {data, truth, error} envelope.
type ResponseEnvelope struct {
	Data  any            `json:"data"`
	Truth *TruthEnvelope `json:"truth"`
	Error *ErrorEnvelope `json:"error"`
}

// TruthEnvelope carries the truth labels of an answer.
type TruthEnvelope struct {
	Level      string          `json:"level"`
	Capability string          `json:"capability,omitempty"`
	Profile    string          `json:"profile,omitempty"`
	Basis      string          `json:"basis,omitempty"`
	Backend    string          `json:"backend,omitempty"`
	Freshness  TruthFreshness  `json:"freshness"`
	Reason     string          `json:"reason,omitempty"`
	Truncated  bool            `json:"truncated,omitempty"`
	Omissions  []TruthOmission `json:"omissions,omitempty"`
}

// FreshnessNextCheck aliases the canonical follow-up call shape from
// wirecontract so dispatch envelopes preserve truth.freshness.next_check
// byte-for-byte.
type FreshnessNextCheck = wirecontract.FreshnessNextCheck

// TruthFreshness carries the freshness state of an answer.
type TruthFreshness struct {
	State      string              `json:"state"`
	ObservedAt string              `json:"observed_at,omitempty"`
	Detail     string              `json:"detail,omitempty"`
	Cause      string              `json:"cause,omitempty"`
	NextCheck  *FreshnessNextCheck `json:"next_check,omitempty"`
}

// TruthOmission names one omitted answer section.
type TruthOmission struct {
	Section string `json:"section"`
	Detail  string `json:"detail"`
	Total   int    `json:"total"`
}

// Result is one dispatch outcome, ready to render.
type Result struct {
	Value any
	// NonObjectEncoding marks a structured-only non-object HTTP success. The
	// renderer wraps Value in an object without mutating it.
	NonObjectEncoding string
	// GenericDispatchError selects the bounded summary for a generic error
	// synthesized at the transport boundary. The diagnostic lives once in
	// Envelope.Error.Message, not again in text content.
	GenericDispatchError bool
	Envelope             *ResponseEnvelope
	IsError              bool
	ToolName             string
	// ResourceOnly drops the structured copy of a dual-shape result whose two
	// copies exceed the response budget. It is never set under the structured
	// shape, which has no second copy to drop.
	ResourceOnly bool
	// Shape is the wire layout the result is rendered and budgeted in. The
	// zero value renders as dual.
	Shape resultshape.Mode
	// RequestOffset carries the caller's offset argument (when supplied) so
	// offset budget paging preserves requestOffset + kept even if the core
	// payload omitted a top-level offset echo.
	RequestOffset int
	// Prebuilt is an already rendered result (a router answer or a dispatch
	// error) that only needs the byte guard.
	Prebuilt *ToolResult
	callShaping
}

// callShaping is what the byte guard needs from the originating call.
type callShaping struct {
	// Fields is the fieldset the caller asked for.
	Fields fields.Set
	// Args are the caller's original arguments (including fields), echoed in
	// recommended_next_calls so follow-up pages preserve the same projection.
	Args map[string]any
	// RouteArgs are the caller's arguments without fields, used when probing
	// ResolveRoute for offset forwarding.
	RouteArgs map[string]any
}

// InvalidFieldsResult builds the structured invalid_argument refusal for a
// malformed fields argument and passes it through the byte guard.
func InvalidFieldsResult(mode resultshape.Mode, toolName string, err error, logger *slog.Logger, budget int) *Result {
	if logger != nil {
		logger.Warn("mcp tool call rejected invalid fields argument",
			"tool", boundedToolLabel(toolName),
			"error", err,
		)
	}
	envelope := &ResponseEnvelope{
		Error: &ErrorEnvelope{
			Code:       "invalid_argument",
			Message:    err.Error(),
			Capability: "mcp.dispatch",
		},
	}
	return applyResponseBudget(&Result{
		Value:    envelope,
		Envelope: envelope,
		IsError:  true,
		Shape:    mode,
	}, toolName, budget, logger)
}

// BudgetPrebuilt passes an already-rendered ToolResult (such as a router
// answer or dispatch error) through the byte guard.
func BudgetPrebuilt(mode resultshape.Mode, toolName string, result ToolResult, logger *slog.Logger, budget int) ToolResult {
	return RenderToolResult(toolName, applyResponseBudget(&Result{
		Prebuilt: &result,
		IsError:  result.IsError,
		Shape:    mode,
	}, toolName, budget, logger))
}

// parseCanonicalEnvelope reports whether body is a canonical {data, truth,
// error} envelope. A non-envelope payload dispatches as a plain value.
func parseCanonicalEnvelope(body []byte) (*ResponseEnvelope, bool) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, false
	}
	if _, ok := top["data"]; !ok {
		return nil, false
	}
	if _, ok := top["truth"]; !ok {
		return nil, false
	}
	if _, ok := top["error"]; !ok {
		return nil, false
	}

	var envelope ResponseEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, false
	}
	return &envelope, true
}

// maxBadRequestMessageBytes bounds the message extracted from a non-canonical
// HTTP 400 validation body so an oversized upstream error never blows the MCP
// response budget.
const maxBadRequestMessageBytes = 1024

// synthesizeBadRequestEnvelope wraps a non-canonical HTTP 400 validation body
// from core (such as {"error":"..."}, {"error":"Bad Request","detail":"..."},
// or plain text) in the canonical {data, truth, error} envelope so every MCP
// validation error carries structuredContent and a machine-readable error code.
func synthesizeBadRequestEnvelope(toolName string, raw []byte) *ResponseEnvelope {
	code, message := extractBadRequestError(raw)
	return &ResponseEnvelope{
		Data:  nil,
		Truth: nil,
		Error: &ErrorEnvelope{
			Code:       code,
			Message:    clampBadRequestMessage(message),
			Capability: "mcp.dispatch",
			Details: map[string]any{
				"tool":        toolName,
				"http_status": http.StatusBadRequest,
			},
		},
	}
}

func extractBadRequestError(raw []byte) (ErrorCode, string) {
	const defaultCode ErrorCode = "invalid_argument"
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return defaultCode, "HTTP 400 Bad Request"
	}

	code := defaultCode
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj != nil {
		if errObj, ok := obj["error"].(map[string]any); ok {
			if rawCode := strings.TrimSpace(str(errObj, "code")); rawCode != "" {
				code = ErrorCode(rawCode)
			}
			if msg := strings.TrimSpace(str(errObj, "message")); msg != "" {
				return code, msg
			}
			if detail := strings.TrimSpace(str(errObj, "detail")); detail != "" {
				return code, detail
			}
		}
		errStr := strings.TrimSpace(str(obj, "error"))
		detailStr := strings.TrimSpace(str(obj, "detail"))
		msgStr := strings.TrimSpace(str(obj, "message"))

		switch {
		case detailStr != "" && (errStr == "" || strings.EqualFold(errStr, "Bad Request")):
			return code, detailStr
		case detailStr != "" && errStr != "":
			return code, errStr + ": " + detailStr
		case msgStr != "":
			return code, msgStr
		case errStr != "":
			return code, errStr
		}
	}
	return code, trimmed
}

func clampBadRequestMessage(message string) string {
	message = strings.ToValidUTF8(message, "\uFFFD")
	if len(message) <= maxBadRequestMessageBytes {
		return message
	}
	cut := maxBadRequestMessageBytes
	for cut > 0 && !utf8.RuneStart(message[cut]) {
		cut--
	}
	return message[:cut] + "..."
}

// dispatchOverBudgetErr wraps a readcontract.OverBudgetError with the caller's
// arguments so ToolErrorResultForCall can emit accurate recovery guidance
// without altering errors.Is / errors.As checks against readcontract.ErrOverBudget.
type dispatchOverBudgetErr struct {
	err  error
	args map[string]any
}

func (e *dispatchOverBudgetErr) Error() string { return e.err.Error() }
func (e *dispatchOverBudgetErr) Unwrap() error { return e.err }

// overBudgetResult builds the bounded canonical envelope returned in place
// of an over-budget tool response.
func overBudgetResult(toolName string, size, budget int) *Result {
	return overBudgetResultWithArgs(toolName, size, budget, nil, false)
}

func overBudgetResultWithArgs(toolName string, size, budget int, args map[string]any, isLowerBound bool) *Result {
	guidance, recoveryHint := overBudgetRecoveryWithArgs(toolName, args)
	msg := fmt.Sprintf("MCP tool %q response of %d bytes exceeds the %d byte response budget", toolName, size, budget)
	details := map[string]any{
		"tool":             toolName,
		"response_bytes":   size,
		"budget_bytes":     budget,
		"estimated_tokens": estimateResponseTokens(size),
		"guidance":         guidance,
		"recovery_hint":    recoveryHint,
	}
	if isLowerBound {
		msg = fmt.Sprintf("MCP tool %q response exceeds the %d byte response budget (at least %d bytes)", toolName, budget, size)
		details["response_bytes_is_lower_bound"] = true
	}
	envelope := &ResponseEnvelope{
		Data: nil,
		Error: &ErrorEnvelope{
			Code:       ErrorCode(errorCodeResponseOverBudget),
			Message:    msg,
			Capability: "mcp.dispatch",
			Details:    details,
		},
	}
	return &Result{
		Value:    envelope,
		Envelope: envelope,
		IsError:  true,
	}
}

// estimateResponseTokens converts a serialized byte size into a conservative
// token estimate using the repo's shared ~4-bytes-per-token heuristic. It is
// a bound, not a billing-grade tokenizer.
func estimateResponseTokens(bytes int) int {
	if bytes <= 0 {
		return 0
	}
	return (bytes + 3) / 4
}

// responseBudgetGuidance returns a deterministic instruction teaching the
// agent how to shrink a tool response that exceeded the dispatch budget.
func responseBudgetGuidance() string {
	return "response exceeded the MCP response budget; lower limit, add repo_id/scope filters, " +
		"use detail=handles or a count/summary rollup tool where supported, " +
		"request a single relationship_type or direction, set a smaller token_budget where supported, " +
		"pass fields to return only the item fields you need, " +
		"then drill in via the returned handles instead of fetching the whole result at once; " +
		"a row with source_cache_clipped=true has a clipped body, so call get_entity_content for its full text"
}
