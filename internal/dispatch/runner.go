// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

// Dispatch over HTTP read contracts, replacing the in-tree runner half of
// go/internal/mcp/dispatch.go at 9922b49 (dispatchTool,
// dispatchToolWithOptions, runDispatch). Resolution is verbatim (resolve.go);
// execution calls core over the network through readcontract instead of an
// in-process handler. Every verdict — envelope pass-through, plain payload,
// timeout/cancelled typing, deadline-partial, 3xx warning, over-budget
// replacement — matches the source decision for decision. See docs/internal/parity.md.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/fields"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Options tunes one dispatch.
type Options struct {
	// Timeout bounds the call; zero or negative selects the pinned default.
	Timeout time.Duration
	// ResponseByteBudget caps the rendered result; zero or negative disables
	// the guard. Tests override it to exercise the boundary.
	ResponseByteBudget int
	// Metrics records closed-vocabulary OTEL/Prometheus tool call, response
	// byte, over-budget, and duration metrics when non-nil.
	Metrics *telemetry.Metrics
	// TracerProvider supplies the tracer for mcp.tool.dispatch spans. Nil uses
	// the global OpenTelemetry TracerProvider.
	TracerProvider trace.TracerProvider
}

// DefaultOptions seeds a dispatch with the pinned census bounds: the 30s
// timeout and the 64 KiB response budget (overridable via
// ESHU_MCP_RESPONSE_BYTE_BUDGET).
func DefaultOptions() Options {
	return Options{
		Timeout:            defaultToolDispatchTimeout,
		ResponseByteBudget: ResponseByteBudgetFromEnv(os.Getenv(ResponseByteBudgetEnv), nil),
	}
}

// Outcome labels for one dispatch. Each names how the dispatch ended; the
// set is closed. The destination logs the label instead of counting it:
// without a telemetry bootstrap there is no counter to write.
const (
	outcomeOK             = "ok"
	outcomeError          = "error"
	outcomeOverBudget     = "over_budget"
	outcomeUnknownTool    = "unknown_tool"
	outcomeInvalidRequest = "invalid_request"
	outcomeTimeout        = "timeout"
	outcomePartialTimeout = "partial_timeout"
	outcomeCanceled       = "canceled"
)

// Dispatch runs one MCP tool call against core over HTTP read contracts. It
// resolves the tool to its versioned route, forwards the caller's credential
// verbatim, and returns the parsed result, or the typed error the transport
// renders.
func Dispatch(ctx context.Context, client *readcontract.Client, toolName string, args map[string]any, authHeader string, logger *slog.Logger, options Options) (*Result, error) {
	started := time.Now()
	boundedTool := boundedToolLabel(toolName)
	ctx, span := telemetry.Tracer(options.TracerProvider).Start(ctx, telemetry.SpanMCPToolDispatch,
		trace.WithAttributes(attribute.String("mcp.tool.name", boundedTool)),
	)
	defer span.End()

	result, err := runDispatch(ctx, client, toolName, args, authHeader, logger, options)
	outcome := classifyOutcome(toolName, result, err)
	span.SetAttributes(attribute.String("mcp.tool.outcome", outcome))
	if outcome != outcomeOK && outcome != outcomePartialTimeout {
		span.SetStatus(codes.Error, outcome)
	}
	options.Metrics.RecordToolCall(ctx, boundedTool, outcome, time.Since(started))
	if errors.Is(err, readcontract.ErrOverBudget) {
		options.Metrics.RecordResponseOverBudget(ctx, boundedTool)
		var over *readcontract.OverBudgetError
		if errors.As(err, &over) && over.Budget > 0 {
			options.Metrics.RecordResponseBytes(ctx, boundedTool, over.Budget+1)
		}
	}
	if logger != nil {
		logger.DebugContext(ctx, "mcp tool dispatch ended", "tool", boundedTool, "outcome", outcome)
	}
	return result, err
}

// classifyOutcome names how a dispatch ended for the operator log.
func classifyOutcome(toolName string, result *Result, err error) string {
	if err != nil {
		if errors.Is(err, errUnknownTool) {
			return outcomeUnknownTool
		}
		if routeErr := (*routeRefusedError)(nil); errors.As(err, &routeErr) {
			return outcomeInvalidRequest
		}
		var ctxErr *dispatchContextErr
		if errors.As(err, &ctxErr) {
			if errors.Is(ctxErr.err, context.DeadlineExceeded) {
				return outcomeTimeout
			}
			return outcomeCanceled
		}
		// A body over the raw read cap keeps its error shape (the envelope
		// is rendered at the transport boundary), so the outcome names it
		// here and the operator log shows how often the wire cap fires.
		if errors.Is(err, readcontract.ErrOverBudget) {
			return outcomeOverBudget
		}
		return outcomeError
	}
	if result != nil && result.IsError && isOverBudget(result) {
		return outcomeOverBudget
	}
	if result != nil && isPartialTimeout(toolName, result) {
		return outcomePartialTimeout
	}
	if result != nil && result.IsError {
		return outcomeError
	}
	return outcomeOK
}

func isPartialTimeout(toolName string, result *Result) bool {
	if toolName != partialCapableToolName || result == nil || result.Envelope == nil {
		return false
	}
	data, ok := result.Envelope.Data.(map[string]any)
	if !ok {
		return false
	}
	marked, ok := data["deadline_truncated"].(bool)
	return ok && marked
}

// routeRefusedError marks a route-builder refusal (anything ResolveRoute
// reports that is not errUnknownTool). It exists only to type the outcome;
// the error text itself is the refusal.
type routeRefusedError struct{ err error }

func (e *routeRefusedError) Error() string { return e.err.Error() }
func (e *routeRefusedError) Unwrap() error { return e.err }

// isOverBudget reports whether result is the over-budget replacement envelope.
func isOverBudget(result *Result) bool {
	env := result.Envelope
	return env != nil && env.Error != nil && env.Error.Code == errorCodeResponseOverBudget
}

func runDispatch(
	ctx context.Context,
	client *readcontract.Client,
	toolName string,
	args map[string]any,
	authHeader string,
	logger *slog.Logger,
	options Options,
) (*Result, error) {
	mode, _ := resultshape.FromContext(ctx)
	mode = resultshape.OrDual(mode)

	// fields is split off before routing: no HTTP route receives it.
	routeArgs, fieldSet, err := fields.Split(args)
	if err != nil {
		return InvalidFieldsResult(mode, toolName, err, logger, options.ResponseByteBudget), nil
	}
	shaping := callShaping{Fields: fieldSet, Args: args, RouteArgs: routeArgs}

	route, err := ResolveRoute(toolName, routeArgs)
	if err != nil {
		if errors.Is(err, errUnknownTool) {
			return nil, err
		}
		return nil, &routeRefusedError{err: err}
	}

	timeout := options.Timeout
	if timeout <= 0 {
		timeout = defaultToolDispatchTimeout
	}
	dispatchCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	bindResult := func(result *Result, deferOverBudget bool) (*Result, func()) {
		result.Shape = mode
		result.callShaping = shaping
		return applyResponseBudgetDeferred(dispatchCtx, result, toolName, options.ResponseByteBudget, logger, options.Metrics, deferOverBudget)
	}
	canCursorRetry := func(info rawBudgetRetryInfo) bool {
		if options.ResponseByteBudget <= 0 || !cursorBudgetRetryTools[toolName] || info.attempts >= maxRawBudgetLimitRetries {
			return false
		}
		if info.attempts > 0 {
			return info.effectiveLimit > 1
		}
		startLimit, ok := rawBudgetRetryStartLimit(toolName, routeArgs)
		return ok && startLimit > 1
	}

	if logger != nil {
		logger.DebugContext(dispatchCtx, "dispatch tool", "tool", boundedToolLabel(toolName), "method", route.Method, "path", route.Path)
	}

	if err := dispatchCtx.Err(); err != nil {
		return nil, dispatchContextError(toolName, timeout, err, logger)
	}
	status, raw, err := client.DoRaw(dispatchCtx, readcontract.RawRequest{
		Method: route.Method,
		Path:   route.Path,
		Query:  route.Query,
		Body:   route.Body,
	}, authHeader)
	var retryInfo rawBudgetRetryInfo
	if err != nil && dispatchCtx.Err() == nil && errors.Is(err, readcontract.ErrOverBudget) {
		status, raw, retryInfo, err = retryRawOverBudget(dispatchCtx, client, toolName, routeArgs, authHeader, err)
	}
	if err != nil {
		if ctxErr := dispatchCtx.Err(); ctxErr != nil {
			if partial, ok := deadlinePartialResult(status, raw, toolName, mode, options.ResponseByteBudget, logger, shaping); ok {
				return partial, nil
			}
			return nil, dispatchContextError(toolName, timeout, ctxErr, logger)
		}
		if errors.Is(err, readcontract.ErrOverBudget) {
			return nil, &dispatchOverBudgetErr{err: err, args: routeArgs}
		}
		return nil, err
	}
	if err := dispatchCtx.Err(); err != nil {
		// A core handler that answered its own deadline with a bounded
		// partial envelope already wrote the useful truth into the answer;
		// surface it instead of the data-nil timeout error. Anything else
		// keeps the error-only verdict.
		if errors.Is(err, context.DeadlineExceeded) {
			if partial, ok := deadlinePartialResult(status, raw, toolName, mode, options.ResponseByteBudget, logger, shaping); ok {
				return partial, nil
			}
		}
		return nil, dispatchContextError(toolName, timeout, err, logger)
	}

	if status >= 300 && status < 400 {
		// No MCP-reachable route redirects on purpose, so a 3xx means the
		// request never reached its handler. Warn before the body is parsed
		// so an envelope-shaped redirect body logs too, and an operator
		// can find the route builder that produced it.
		if logger != nil {
			logger.WarnContext(dispatchCtx, "mcp tool dispatch got a redirect, not a handler answer",
				"tool", boundedToolLabel(toolName), "status", status, "path", route.Path)
		}
	}

	finalRes, emitOverBudget := finalizeDispatchResult(dispatchCtx, toolName, route.Path, status, raw, routeArgs, retryInfo, mode, logger, func(r *Result) (*Result, func()) {
		return bindResult(r, canCursorRetry(retryInfo))
	})
	if finalRes == nil {
		return nil, fmt.Errorf("HTTP %d: %s", status, string(raw))
	}
	if !canCursorRetry(retryInfo) || !isOverBudget(finalRes) {
		if emitOverBudget != nil {
			emitOverBudget()
		}
		return finalRes, nil
	}
	return retryCursorPostReadOverBudget(dispatchCtx, client, toolName, route.Path, routeArgs, authHeader, retryInfo, mode, timeout, logger, bindResult, finalRes, emitOverBudget)
}

func finalizeDispatchResult(
	ctx context.Context,
	toolName string,
	routePath string,
	status int,
	raw []byte,
	routeArgs map[string]any,
	retryInfo rawBudgetRetryInfo,
	mode resultshape.Mode,
	logger *slog.Logger,
	bound func(*Result) (*Result, func()),
) (*Result, func()) {
	bindAndLogRetry := func(r *Result, shouldLogRetry bool) (*Result, func()) {
		res, emit := bound(r)
		if shouldLogRetry && logger != nil && !isOverBudget(res) {
			logger.InfoContext(ctx, "mcp tool response raw-budget limit retry",
				"tool", boundedToolLabel(toolName),
				"path", routePath,
				"requested_limit", retryInfo.requestedLimit,
				"effective_limit", retryInfo.effectiveLimit,
				"attempts", retryInfo.attempts,
			)
		}
		return res, emit
	}
	if envelope, ok := parseCanonicalEnvelope(raw); ok {
		isErr := !dispatchStatusSucceeded(status)
		shouldLogRetry := false
		if !isErr {
			if envelope.Error == nil && retryInfo.attempts > 0 {
				envelope = annotateRawBudgetRetryEnvelope(toolName, envelope, retryInfo)
				shouldLogRetry = true
			}
			attachObservedValuesHints(toolName, routeArgs, envelope)
		}
		return bindAndLogRetry(&Result{
			Value:         envelope,
			Envelope:      envelope,
			IsError:       isErr,
			RequestOffset: requestOffsetFromArgs(routeArgs),
		}, shouldLogRetry)
	}

	if !dispatchStatusSucceeded(status) {
		if status == http.StatusBadRequest {
			if logger != nil {
				logger.DebugContext(ctx, "mcp tool dispatch wrapped non-canonical HTTP 400 body",
					"tool", boundedToolLabel(toolName), "path", routePath)
			}
			envelope := synthesizeBadRequestEnvelope(toolName, raw)
			return bound(&Result{
				Value:    envelope,
				Envelope: envelope,
				IsError:  true,
			})
		}
		return nil, nil
	}

	// The structured MCP field is an object. Preserve non-object JSON as raw
	// bytes so integers and exponent forms survive the HTTP-to-MCP boundary.
	// Dual retains its historical decoding and wire layout.
	if mode == resultshape.Structured {
		body := bytes.TrimSpace(raw)
		// Object-shaped answers take the existing single unmarshal below.
		// Validate only non-object candidates before retaining raw JSON.
		if len(body) == 0 || body[0] != '{' {
			if !json.Valid(body) {
				return bound(&Result{Value: string(raw), NonObjectEncoding: "text"})
			}
			return bound(&Result{Value: json.RawMessage(bytes.Clone(body)), NonObjectEncoding: "json"})
		}
	}

	var result any
	if err := json.Unmarshal(raw, &result); err != nil {
		encoding := ""
		if mode == resultshape.Structured {
			encoding = "text"
		}
		return bound(&Result{Value: string(raw), NonObjectEncoding: encoding})
	}
	if obj, ok := result.(map[string]any); ok {
		envelope := &ResponseEnvelope{Data: obj, Truth: nil, Error: nil}
		shouldLogRetry := retryInfo.attempts > 0
		if shouldLogRetry {
			envelope = annotateRawBudgetRetryEnvelope(toolName, envelope, retryInfo)
		}
		return bindAndLogRetry(&Result{
			Value:         envelope,
			Envelope:      envelope,
			RequestOffset: requestOffsetFromArgs(routeArgs),
		}, shouldLogRetry)
	}
	return bound(&Result{Value: result})
}

func retryCursorPostReadOverBudget(
	ctx context.Context,
	client *readcontract.Client,
	toolName string,
	routePath string,
	routeArgs map[string]any,
	authHeader string,
	retryInfo rawBudgetRetryInfo,
	mode resultshape.Mode,
	timeout time.Duration,
	logger *slog.Logger,
	bindResult func(*Result, bool) (*Result, func()),
	initial *Result,
	initialEmit func(),
) (*Result, error) {
	curLimit := retryInfo.effectiveLimit
	reqLimit := retryInfo.requestedLimit
	attempts := retryInfo.attempts
	if attempts == 0 {
		startLimit, ok := rawBudgetRetryStartLimit(toolName, routeArgs)
		if !ok {
			if initialEmit != nil {
				initialEmit()
			}
			return initial, nil
		}
		curLimit, reqLimit = startLimit, startLimit
	}
	lastRes, lastEmit := initial, initialEmit
	for attempts < maxRawBudgetLimitRetries && curLimit > 1 {
		if ctx.Err() != nil {
			return nil, dispatchContextError(toolName, timeout, ctx.Err(), logger)
		}
		status, raw, nextLimit, err := retryCursorToolLimitOnce(ctx, client, toolName, routeArgs, authHeader, curLimit)
		attempts++
		curLimit = nextLimit
		if err != nil {
			if ctx.Err() != nil {
				return nil, dispatchContextError(toolName, timeout, ctx.Err(), logger)
			}
			if errors.Is(err, readcontract.ErrOverBudget) {
				if curLimit > 1 {
					continue
				}
				return nil, &dispatchOverBudgetErr{err: err, args: routeArgs}
			}
			return nil, err
		}
		nextInfo := rawBudgetRetryInfo{
			requestedLimit: reqLimit,
			effectiveLimit: curLimit,
			attempts:       attempts,
			postRead:       true,
		}
		deferSignal := attempts < maxRawBudgetLimitRetries && curLimit > 1
		res, emit := finalizeDispatchResult(ctx, toolName, routePath, status, raw, routeArgs, nextInfo, mode, logger, func(r *Result) (*Result, func()) {
			return bindResult(r, deferSignal)
		})
		if res == nil {
			return nil, fmt.Errorf("HTTP %d: %s", status, string(raw))
		}
		if !isOverBudget(res) {
			return res, nil
		}
		lastRes, lastEmit = res, emit
	}
	if lastEmit != nil {
		lastEmit()
	}
	return lastRes, nil
}
