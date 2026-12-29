// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package telemetry

import (
	"context"
	"fmt"
	"time"

	"github.com/eshu-hq/eshu-sdk/runtimecontract/telemetrycontract"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
)

const (
	// MetricToolCallsTotal counts MCP tool calls by bounded tool and outcome.
	MetricToolCallsTotal = "eshu_dp_mcp_tool_calls_total"
	// MetricResponseBytes records serialized MCP tool response size in bytes.
	MetricResponseBytes = "eshu_dp_mcp_response_bytes"
	// MetricResponseOverBudgetTotal counts responses exceeding the byte budget.
	MetricResponseOverBudgetTotal = "eshu_dp_mcp_response_over_budget_total"
	// MetricToolCallDurationSeconds records MCP tool call duration in seconds.
	MetricToolCallDurationSeconds = "eshu_dp_mcp_tool_call_duration_seconds"
	// MetricSSESessionsActive reports currently open legacy SSE sessions.
	MetricSSESessionsActive = "eshu_dp_mcp_sse_sessions_active"
	// MetricSSESessionsRejectedTotal counts rejected SSE session mints by reason.
	MetricSSESessionsRejectedTotal = "eshu_dp_mcp_sse_sessions_rejected_total"
	// MetricStreamableSessionsActive reports currently tracked Streamable HTTP sessions.
	MetricStreamableSessionsActive = "eshu_dp_mcp_streamable_sessions_active"
	// MetricStreamableSessionsEvictedTotal counts evicted Streamable HTTP sessions by reason.
	MetricStreamableSessionsEvictedTotal = "eshu_dp_mcp_streamable_sessions_evicted_total"
	// MetricAdmissionDecisionsTotal counts edge admission probe outcomes.
	MetricAdmissionDecisionsTotal = "eshu_dp_mcp_admission_decisions_total"
	// MetricTransportAuthDeniedTotal counts denied MCP HTTP transport requests.
	MetricTransportAuthDeniedTotal = "eshu_dp_mcp_transport_auth_denied_total"
)

var (
	responseByteBuckets = []float64{
		256, 1024, 4096, 8192, 16384, 32768, 65536, 131072, 262144, 524288,
	}
	toolCallDurationBuckets = []float64{
		0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30,
	}
)

var allowedOutcomes = map[string]bool{
	"ok":              true,
	"error":           true,
	"over_budget":     true,
	"unknown_tool":    true,
	"invalid_request": true,
	"timeout":         true,
	"partial_timeout": true,
	"canceled":        true,
}

var allowedSSERejectReasons = map[string]bool{
	"principal_cap":   true,
	"process_ceiling": true,
}

var allowedStreamableEvictReasons = map[string]bool{
	"principal_cap": true,
	"global_cap":    true,
}

var allowedAdmissionOutcomes = map[string]bool{
	"admitted":    true,
	"denied":      true,
	"unavailable": true,
	"cache_hit":   true,
}

var allowedMCPMethods = map[string]bool{
	"initialize":                true,
	"notifications/initialized": true,
	"notifications/cancelled":   true,
	"tools/list":                true,
	"tools/call":                true,
	"resources/list":            true,
	"resources/read":            true,
	"prompts/list":              true,
	"prompts/get":               true,
	"ping":                      true,
	"sse":                       true,
	"session_delete":            true,
	"mcp_get":                   true,
	"other":                     true,
	"unknown":                   true,
}

var allowedAuthDenyReasons = map[string]bool{
	"unauthenticated": true,
	"forbidden":       true,
	"unavailable":     true,
	"other":           true,
}

// Metrics holds the closed-vocabulary OpenTelemetry metric instruments for
// eshu-mcp. A nil *Metrics is safe to use and acts as a no-op.
type Metrics struct {
	meter              metric.Meter
	toolCalls          metric.Int64Counter
	responseBytes      metric.Int64Histogram
	responseOverBudget metric.Int64Counter
	toolCallDuration   metric.Float64Histogram
	sseRejected        metric.Int64Counter
	streamableEvicted  metric.Int64Counter
	admissionDecisions metric.Int64Counter
	authDenied         metric.Int64Counter
}

// NewMetrics registers all eshu_dp_mcp_* synchronous instruments on mp. When
// mp is nil, a no-op provider is used so callers can safely omit metrics in
// isolated unit tests.
func NewMetrics(mp metric.MeterProvider) (*Metrics, error) {
	if mp == nil {
		mp = noop.NewMeterProvider()
	}
	meter := mp.Meter(ScopeName)
	var firstErr error
	capture := func(name string, err error) {
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("create %s: %w", name, err)
		}
	}

	toolCalls, err := meter.Int64Counter(
		MetricToolCallsTotal,
		metric.WithDescription("Total MCP tool calls by bounded tool name and closed-set outcome."),
	)
	capture(MetricToolCallsTotal, err)
	responseBytes, err := meter.Int64Histogram(
		MetricResponseBytes,
		metric.WithDescription("Serialized MCP tool response size in bytes."),
		metric.WithUnit("By"),
		metric.WithExplicitBucketBoundaries(responseByteBuckets...),
	)
	capture(MetricResponseBytes, err)
	responseOverBudget, err := meter.Int64Counter(
		MetricResponseOverBudgetTotal,
		metric.WithDescription("Total MCP tool responses rejected for exceeding the byte budget."),
	)
	capture(MetricResponseOverBudgetTotal, err)
	toolCallDuration, err := meter.Float64Histogram(
		MetricToolCallDurationSeconds,
		metric.WithDescription("Duration of MCP tool calls in seconds."),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(toolCallDurationBuckets...),
	)
	capture(MetricToolCallDurationSeconds, err)
	sseRejected, err := meter.Int64Counter(
		MetricSSESessionsRejectedTotal,
		metric.WithDescription("Total legacy SSE session requests rejected by cap reason."),
	)
	capture(MetricSSESessionsRejectedTotal, err)
	streamableEvicted, err := meter.Int64Counter(
		MetricStreamableSessionsEvictedTotal,
		metric.WithDescription("Total Streamable HTTP sessions evicted by cap reason."),
	)
	capture(MetricStreamableSessionsEvictedTotal, err)
	admissionDecisions, err := meter.Int64Counter(
		MetricAdmissionDecisionsTotal,
		metric.WithDescription("Total edge credential admission decisions by closed-set outcome."),
	)
	capture(MetricAdmissionDecisionsTotal, err)
	authDenied, err := meter.Int64Counter(
		MetricTransportAuthDeniedTotal,
		metric.WithDescription("Total denied MCP HTTP transport requests by bounded method and reason."),
	)
	capture(MetricTransportAuthDeniedTotal, err)
	if firstErr != nil {
		return nil, firstErr
	}

	return &Metrics{
		meter:              meter,
		toolCalls:          toolCalls,
		responseBytes:      responseBytes,
		responseOverBudget: responseOverBudget,
		toolCallDuration:   toolCallDuration,
		sseRejected:        sseRejected,
		streamableEvicted:  streamableEvicted,
		admissionDecisions: admissionDecisions,
		authDenied:         authDenied,
	}, nil
}

// RegisterSessionGauges binds live observable gauges for SSE and Streamable
// HTTP active session counts directly to the server's authoritative counters.
func (m *Metrics) RegisterSessionGauges(sseActiveFn func() int, streamableActiveFn func() int) (metric.Registration, error) {
	if m == nil {
		return nil, nil
	}
	sseGauge, err := m.meter.Int64ObservableGauge(
		MetricSSESessionsActive,
		metric.WithDescription("Current number of active legacy SSE sessions."),
	)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", MetricSSESessionsActive, err)
	}
	streamableGauge, err := m.meter.Int64ObservableGauge(
		MetricStreamableSessionsActive,
		metric.WithDescription("Current number of active Streamable HTTP sessions."),
	)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", MetricStreamableSessionsActive, err)
	}
	return m.meter.RegisterCallback(func(_ context.Context, obs metric.Observer) error {
		if sseActiveFn != nil {
			obs.ObserveInt64(sseGauge, int64(sseActiveFn()))
		}
		if streamableActiveFn != nil {
			obs.ObserveInt64(streamableGauge, int64(streamableActiveFn()))
		}
		return nil
	}, sseGauge, streamableGauge)
}

// RecordToolCall records one MCP tool call count and duration under closed-set
// tool and outcome labels.
func (m *Metrics) RecordToolCall(ctx context.Context, tool, outcome string, duration time.Duration) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	attrs := metric.WithAttributes(
		attribute.String("tool", BoundedToolLabel(tool)),
		attribute.String(telemetrycontract.MetricDimensionOutcome, boundedOutcome(outcome)),
	)
	m.toolCalls.Add(ctx, 1, attrs)
	secs := duration.Seconds()
	if secs < 0 {
		secs = 0
	}
	m.toolCallDuration.Record(ctx, secs, attrs)
}

// RecordResponseBytes records the serialized wire byte size of a tool response.
func (m *Metrics) RecordResponseBytes(ctx context.Context, tool string, size int) {
	if m == nil || size < 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.responseBytes.Record(ctx, int64(size), metric.WithAttributes(
		attribute.String("tool", BoundedToolLabel(tool)),
	))
}

// RecordResponseOverBudget increments the over-budget counter for a bounded tool.
func (m *Metrics) RecordResponseOverBudget(ctx context.Context, tool string) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.responseOverBudget.Add(ctx, 1, metric.WithAttributes(
		attribute.String("tool", BoundedToolLabel(tool)),
	))
}

// RecordSSESessionRejected increments the SSE session rejection counter.
func (m *Metrics) RecordSSESessionRejected(ctx context.Context, reason string) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !allowedSSERejectReasons[reason] {
		reason = "other"
	}
	m.sseRejected.Add(ctx, 1, metric.WithAttributes(
		attribute.String(telemetrycontract.MetricDimensionReason, reason),
	))
}

// RecordStreamableSessionsEvicted increments the Streamable HTTP eviction counter.
func (m *Metrics) RecordStreamableSessionsEvicted(ctx context.Context, reason string, count int) {
	if m == nil || count <= 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !allowedStreamableEvictReasons[reason] {
		reason = "other"
	}
	m.streamableEvicted.Add(ctx, int64(count), metric.WithAttributes(
		attribute.String(telemetrycontract.MetricDimensionReason, reason),
	))
}

// RecordAdmissionDecision increments the edge admission decision counter.
func (m *Metrics) RecordAdmissionDecision(ctx context.Context, outcome string) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !allowedAdmissionOutcomes[outcome] {
		outcome = "unavailable"
	}
	m.admissionDecisions.Add(ctx, 1, metric.WithAttributes(
		attribute.String(telemetrycontract.MetricDimensionOutcome, outcome),
	))
}

// RecordTransportAuthDenied increments the denied transport request counter.
func (m *Metrics) RecordTransportAuthDenied(ctx context.Context, mcpMethod, reason string) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !allowedMCPMethods[mcpMethod] {
		mcpMethod = "unknown"
	}
	if !allowedAuthDenyReasons[reason] {
		reason = "other"
	}
	m.authDenied.Add(ctx, 1, metric.WithAttributes(
		attribute.String(telemetrycontract.MetricDimensionMCPMethod, mcpMethod),
		attribute.String(telemetrycontract.MetricDimensionMCPTransportAuthDenyReason, reason),
	))
}

func boundedOutcome(outcome string) string {
	if allowedOutcomes[outcome] {
		return outcome
	}
	return "error"
}
