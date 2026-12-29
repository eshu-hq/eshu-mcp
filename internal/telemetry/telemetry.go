// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package telemetry

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"

	registry "github.com/eshu-hq/eshu-mcp"
	sdkotel "github.com/eshu-hq/eshu-sdk/otel"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/telemetrycontract"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

const (
	// ServiceName is the canonical OpenTelemetry service.name for eshu-mcp.
	ServiceName = "mcp-server"
	// ServiceNamespace is the canonical OpenTelemetry service.namespace.
	ServiceNamespace = telemetrycontract.DefaultServiceNamespace
	// Component is the structured log component for eshu-mcp.
	Component = "mcp"
	// RuntimeRole is the structured log runtime_role for eshu-mcp.
	RuntimeRole = "mcp"
	// ScopeName is the instrumentation scope name for eshu-mcp tracers and meters.
	ScopeName = "github.com/eshu-hq/eshu-mcp"

	// SpanMCPRouterFind wraps one MCP find_tool request.
	SpanMCPRouterFind = telemetrycontract.SpanMCPRouterFind
	// SpanMCPRouterCall wraps one MCP call_tool request.
	SpanMCPRouterCall = telemetrycontract.SpanMCPRouterCall
	// SpanMCPRouterBatch wraps one MCP batch_call_tools request.
	SpanMCPRouterBatch = "mcp.router.batch_call"
	// SpanMCPToolDispatch wraps one dispatched MCP tool read against core.
	SpanMCPToolDispatch = "mcp.tool.dispatch"
)

var canonicalBootstrap = telemetrycontract.Bootstrap{
	ServiceName:      ServiceName,
	ServiceNamespace: ServiceNamespace,
	MeterName:        telemetrycontract.DefaultSignalName,
	TracerName:       telemetrycontract.DefaultSignalName,
	LoggerName:       telemetrycontract.DefaultSignalName,
}

// NewLogger constructs a canonical Eshu JSON logger writing to writer (or
// os.Stderr when writer is nil). Records carry timestamp, severity_text,
// message, service_name="mcp-server", service_namespace="eshu",
// component="mcp", runtime_role="mcp", and top-level trace_id/span_id when
// logged with an active OTEL span context.
func NewLogger(writer io.Writer) *slog.Logger {
	if writer == nil {
		writer = os.Stderr
	}
	return telemetrycontract.NewLoggerWithWriter(canonicalBootstrap, Component, RuntimeRole, writer)
}

// BootstrapHTTP initializes OpenTelemetry trace and metric providers, a
// private Prometheus /metrics registry, global W3C TraceContext + Baggage
// propagation, and a canonical JSON logger for HTTP serving mode.
func BootstrapHTTP(
	ctx context.Context,
	version string,
	logWriter io.Writer,
	overrides ...func(*sdkotel.ServiceConfig),
) (*sdkotel.ServiceRuntime, error) {
	if logWriter == nil {
		logWriter = os.Stdout
	}
	cfg := sdkotel.ServiceConfig{
		ServiceName:      ServiceName,
		ServiceNamespace: ServiceNamespace,
		ServiceVersion:   version,
		Component:        Component,
		RuntimeRole:      RuntimeRole,
		LogWriter:        logWriter,
	}
	for _, fn := range overrides {
		if fn != nil {
			fn(&cfg)
		}
	}
	return sdkotel.BootstrapService(ctx, cfg)
}

// Tracer returns the eshu-mcp tracer from tp, or from the global
// TracerProvider when tp is nil.
func Tracer(tp trace.TracerProvider) trace.Tracer {
	if tp == nil {
		tp = otel.GetTracerProvider()
	}
	return tp.Tracer(ScopeName)
}

// ShouldTraceHTTPRequest excludes health, readiness, and metrics endpoints
// from otelhttp server spans and metrics.
func ShouldTraceHTTPRequest(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	switch r.URL.Path {
	case "/health", "/healthz", "/readyz", "/metrics":
		return false
	default:
		return true
	}
}

// BoundedHTTPPath maps an HTTP request path to a closed-set span label so
// arbitrary client URLs cannot cause unbounded span name cardinality.
func BoundedHTTPPath(path string) string {
	switch path {
	case "/mcp", "/mcp/message", "/sse",
		"/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-protected-resource/sse":
		return path
	default:
		return "other"
	}
}

// BoundedHTTPMethod maps an HTTP request method to a closed-set span label so
// arbitrary client methods cannot cause unbounded span name cardinality.
func BoundedHTTPMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodDelete:
		return method
	default:
		return "OTHER"
	}
}

func formatHTTPSpanName(_ string, r *http.Request) string {
	if r == nil || r.URL == nil {
		return "eshu-mcp"
	}
	return BoundedHTTPMethod(r.Method) + " " + BoundedHTTPPath(r.URL.Path)
}

// WrapHTTPHandler wraps handler with eshu-sdk/otel HTTP instrumentation,
// excluding /health, /healthz, /readyz, and /metrics via otelhttp.WithFilter
// and preserving http.Flusher for SSE and streamable HTTP responses.
func WrapHTTPHandler(handler http.Handler, tp trace.TracerProvider, mp metric.MeterProvider) http.Handler {
	opts := []otelhttp.Option{
		otelhttp.WithFilter(ShouldTraceHTTPRequest),
		otelhttp.WithSpanNameFormatter(formatHTTPSpanName),
	}
	if tp != nil {
		opts = append(opts, otelhttp.WithTracerProvider(tp))
	}
	if mp != nil {
		opts = append(opts, otelhttp.WithMeterProvider(mp))
	}
	return sdkotel.WrapHTTPHandler(handler, "eshu-mcp", opts...)
}

var boundedToolLabels = sync.OnceValue(func() map[string]bool {
	labels := map[string]bool{
		"unknown":          true,
		"find_tool":        true,
		"call_tool":        true,
		"batch_call_tools": true,
	}
	for _, name := range registry.ToolNames() {
		labels[name] = true
	}
	return labels
})

// BoundedToolLabel returns a registered or router tool name or "unknown",
// guaranteeing strictly bounded metric and span label cardinality.
func BoundedToolLabel(requested string) string {
	if boundedToolLabels()[requested] {
		return requested
	}
	return "unknown"
}
