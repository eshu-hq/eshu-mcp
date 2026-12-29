// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// WithTelemetry attaches OpenTelemetry metrics, tracer provider, and meter
// provider to the MCP server, wiring live session gauges, bounded tool/auth
// counters, router spans, and otelhttp HTTP handler instrumentation.
func WithTelemetry(m *telemetry.Metrics, tp trace.TracerProvider, mp metric.MeterProvider) ServerOption {
	return func(s *Server) {
		s.metrics = m
		s.tracerProvider = tp
		s.meterProvider = mp
		s.streamableSessions.metrics = m
		s.router.TracerProvider = tp
		if m != nil {
			reg, err := m.RegisterSessionGauges(
				func() int { return s.SSEStats().Active },
				s.StreamableSessionsActive,
			)
			if err != nil {
				s.logger.Warn("register mcp session gauges failed", "error", err)
			} else {
				s.gaugeReg = reg
			}
		}
	}
}

// CloseTelemetry unregisters any OpenTelemetry observable gauge callbacks
// registered by WithTelemetry. Safe to call multiple times or on a server
// without telemetry.
func (s *Server) CloseTelemetry() error {
	if s == nil {
		return nil
	}
	s.sessMu.Lock()
	reg := s.gaugeReg
	s.gaugeReg = nil
	s.sessMu.Unlock()
	if reg == nil {
		return nil
	}
	return reg.Unregister()
}

// wrapHTTPMux instruments mux with eshu-sdk/otel HTTP tracing and metrics,
// excluding /health, /healthz, /readyz, and /metrics and preserving
// http.Flusher for SSE and Streamable HTTP progress responses.
func (s *Server) wrapHTTPMux(mux *http.ServeMux) http.Handler {
	return telemetry.WrapHTTPHandler(mux, s.tracerProvider, s.meterProvider)
}

func authDenyReason(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "unauthenticated"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusServiceUnavailable:
		return "unavailable"
	default:
		return "other"
	}
}

// recordNonDispatchedToolCall records bounded metrics for router tools
// (find_tool, batch_call_tools) and pre-dispatch refusals that never reach
// dispatch.Dispatch, avoiding any double-counting with dispatched calls.
func (s *Server) recordNonDispatchedToolCall(ctx context.Context, toolName string, result any, started time.Time) {
	if s.metrics == nil {
		return
	}
	outcome := classifyRouterOutcome(result)
	s.metrics.RecordToolCall(ctx, toolName, outcome, time.Since(started))
	if outcome == "over_budget" {
		s.metrics.RecordResponseOverBudget(ctx, toolName)
	}
}

func classifyRouterOutcome(result any) string {
	var isError bool
	var structured any
	switch v := result.(type) {
	case router.ToolResult:
		isError = v.IsError
		structured = v.StructuredContent
	case *router.ToolResult:
		if v != nil {
			isError = v.IsError
			structured = v.StructuredContent
		}
	case dispatch.ToolResult:
		isError = v.IsError
		structured = v.StructuredContent
	default:
		return "ok"
	}
	if !isError {
		return "ok"
	}
	code := extractEnvelopeErrorCode(structured)
	switch code {
	case "mcp_response_over_budget":
		return "over_budget"
	case "mcp_router_unknown_tool":
		return "unknown_tool"
	case "mcp_router_invalid_arguments", "mcp_router_refused":
		return "invalid_request"
	default:
		return "error"
	}
}

func extractEnvelopeErrorCode(structured any) string {
	obj, ok := structured.(map[string]any)
	if !ok {
		return ""
	}
	errObj, ok := obj["error"].(map[string]any)
	if !ok {
		return ""
	}
	code, ok := errObj["code"].(string)
	if !ok {
		return ""
	}
	return code
}
