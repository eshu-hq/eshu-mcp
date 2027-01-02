// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkotel "github.com/eshu-hq/eshu-sdk/otel"
	"github.com/prometheus/client_golang/prometheus"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestMetricsPrometheusNamesAndClosedVocabulary(t *testing.T) {
	t.Parallel()

	rt, err := BootstrapHTTP(context.Background(), "0.1.0-test", &bytes.Buffer{}, func(cfg *sdkotel.ServiceConfig) {
		cfg.DisableGlobalProviders = true
		cfg.DisableRuntimeCollectors = true
	})
	if err != nil {
		t.Fatalf("BootstrapHTTP: %v", err)
	}
	defer func() {
		if err := rt.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	}()

	m, err := NewMetrics(rt.MeterProvider)
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}
	reg, err := m.RegisterSessionGauges(func() int { return 3 }, func() int { return 5 })
	if err != nil {
		t.Fatalf("RegisterSessionGauges: %v", err)
	}
	defer func() {
		if err := reg.Unregister(); err != nil {
			t.Errorf("Unregister: %v", err)
		}
	}()

	ctx := context.Background()
	m.RecordToolCall(ctx, "find_code", "ok", 42*time.Millisecond)
	m.RecordToolCall(ctx, "unregistered_user_input_xyz", "weird_outcome", -1)
	m.RecordResponseBytes(ctx, "find_code", 2048)
	m.RecordResponseOverBudget(ctx, "find_code")
	m.RecordSSESessionRejected(ctx, "principal_cap")
	m.RecordSSESessionRejected(ctx, "unexpected_reason")
	m.RecordStreamableSessionsEvicted(ctx, "global_cap", 2)
	m.RecordStreamableSessionsEvicted(ctx, "unexpected_reason", 1)
	m.RecordAdmissionDecision(ctx, "admitted")
	m.RecordAdmissionDecision(ctx, "denied")
	m.RecordAdmissionDecision(ctx, "unavailable")
	m.RecordAdmissionDecision(ctx, "cache_hit")
	m.RecordAdmissionDecision(ctx, "bogus")
	m.RecordTransportAuthDenied(ctx, "tools/call", "unauthenticated")
	m.RecordTransportAuthDenied(ctx, "attacker_raw_method", "weird")

	rec := httptest.NewRecorder()
	rt.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	// Exact Prometheus metric family names (no double _total_total, _seconds_seconds, _bytes_bytes, or _ratio).
	for _, want := range []string{
		`eshu_dp_mcp_tool_calls_total{`,
		`tool="find_code"`,
		`tool="unknown"`,
		`outcome="ok"`,
		`eshu_dp_mcp_response_bytes_bucket{`,
		`eshu_dp_mcp_response_over_budget_total{`,
		`eshu_dp_mcp_tool_call_duration_seconds_bucket{`,
		`eshu_dp_mcp_sse_sessions_active{`,
		`eshu_dp_mcp_sse_sessions_rejected_total{`,
		`eshu_dp_mcp_streamable_sessions_active{`,
		`eshu_dp_mcp_streamable_sessions_evicted_total{`,
		`eshu_dp_mcp_admission_decisions_total{`,
		`eshu_dp_mcp_transport_auth_denied_total{`,
		sdkotel.DefaultGoMemLimitMetricName + `{`,
		sdkotel.DefaultGatherErrorMetricName + `{`,
		`service_name="mcp-server"`,
		`service_namespace="eshu"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics missing %q:\n%s", want, body)
		}
	}

	// Unbounded inputs and doubled suffixes must never appear.
	for _, forbidden := range []string{
		"unregistered_user_input_xyz",
		"weird_outcome",
		"attacker_raw_method",
		"_total_total",
		"_seconds_seconds",
		"_bytes_bytes",
		"eshu_dp_mcp_sse_sessions_active_ratio",
		"eshu_dp_mcp_streamable_sessions_active_ratio",
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("/metrics unexpectedly contains %q:\n%s", forbidden, body)
		}
	}
}

func TestCanonicalLoggerFieldsAndTraceCorrelation(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := NewLogger(&buf)

	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("tp.Shutdown: %v", err)
		}
	}()

	ctx, span := Tracer(tp).Start(context.Background(), SpanMCPToolDispatch)
	logger.InfoContext(ctx, "dispatched tool", "tool", "find_code")
	span.End()

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal log: %v\nraw: %s", err, buf.String())
	}
	for k, want := range map[string]any{
		"severity_text":     "INFO",
		"message":           "dispatched tool",
		"service_name":      "mcp-server",
		"service_namespace": "eshu",
		"component":         "mcp",
		"runtime_role":      "mcp",
		"trace_id":          span.SpanContext().TraceID().String(),
		"span_id":           span.SpanContext().SpanID().String(),
	} {
		if entry[k] != want {
			t.Errorf("log[%q] = %v, want %v", k, entry[k], want)
		}
	}
	if _, ok := entry["timestamp"].(string); !ok {
		t.Errorf("log missing RFC3339 timestamp: %+v", entry)
	}
}

func TestWrapHTTPHandlerFilterAndFlusherPreservation(t *testing.T) {
	t.Parallel()

	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("tp.Shutdown: %v", err)
		}
	}()

	flushed := false
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sse", func(w http.ResponseWriter, _ *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no flusher", http.StatusInternalServerError)
			return
		}
		if _, err := w.Write([]byte("event: endpoint\ndata: /mcp/message\n\n")); err != nil {
			return
		}
		f.Flush()
		flushed = true
	})
	for _, p := range []string{"/health", "/healthz", "/readyz", "/metrics"} {
		mux.HandleFunc("GET "+p, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("HEAD "+p, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	}
	mux.HandleFunc("POST /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	wrapped := WrapHTTPHandler(mux, tp, nil)

	for _, tc := range []struct {
		method   string
		path     string
		wantCode int
	}{
		{http.MethodGet, "/health", http.StatusOK},
		{http.MethodHead, "/health", http.StatusOK},
		{http.MethodGet, "/healthz", http.StatusOK},
		{http.MethodHead, "/healthz", http.StatusOK},
		{http.MethodGet, "/readyz", http.StatusOK},
		{http.MethodHead, "/readyz", http.StatusOK},
		{http.MethodGet, "/metrics", http.StatusOK},
		{http.MethodHead, "/metrics", http.StatusOK},
		{http.MethodGet, "http://example.com//health", http.StatusTemporaryRedirect},
		{http.MethodGet, "http://example.com/readyz/", http.StatusNotFound},
	} {
		rr := httptest.NewRecorder()
		wrapped.ServeHTTP(rr, httptest.NewRequest(tc.method, tc.path, nil))
		if rr.Code != tc.wantCode {
			t.Fatalf("%s %s = %d, want %d", tc.method, tc.path, rr.Code, tc.wantCode)
		}
	}
	if got := len(rec.Ended()); got != 0 {
		t.Fatalf("excluded probe/scrape requests produced %d spans, want 0", got)
	}

	sseRec := httptest.NewRecorder()
	wrapped.ServeHTTP(sseRec, httptest.NewRequest(http.MethodGet, "/sse", nil))
	if sseRec.Code != http.StatusOK || !flushed || !sseRec.Flushed {
		t.Fatalf("GET /sse failed flusher check: code=%d flushed=%v rec.Flushed=%v", sseRec.Code, flushed, sseRec.Flushed)
	}
	postHealthRec := httptest.NewRecorder()
	wrapped.ServeHTTP(postHealthRec, httptest.NewRequest(http.MethodPost, "/health", nil))
	if postHealthRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /health = %d, want 405", postHealthRec.Code)
	}

	ended := rec.Ended()
	if got := len(ended); got != 2 {
		t.Fatalf("traced requests produced %d spans, want 2", got)
	}
	if name := ended[0].Name(); name != "GET /sse" {
		t.Errorf("span[0] name = %q, want %q", name, "GET /sse")
	}
	if name := ended[1].Name(); name != "POST other" {
		t.Errorf("span[1] name = %q, want %q", name, "POST other")
	}
}

func TestWrapHTTPHandlerBoundsCustomHTTPMethodInSpanName(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		method string
		want   string
	}{
		{http.MethodGet, http.MethodGet},
		{http.MethodHead, http.MethodHead},
		{http.MethodPost, http.MethodPost},
		{http.MethodDelete, http.MethodDelete},
		{"CUSTOMMETHOD", "OTHER"},
		{"", "OTHER"},
	} {
		if got := BoundedHTTPMethod(tc.method); got != tc.want {
			t.Errorf("BoundedHTTPMethod(%q) = %q, want %q", tc.method, got, tc.want)
		}
	}

	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("tp.Shutdown: %v", err)
		}
	}()

	wrapped := WrapHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	}), tp, nil)

	for _, tc := range []struct {
		path     string
		wantSpan string
	}{
		{"/mcp", "OTHER /mcp"},
		{"/attacker/unbounded/path", "OTHER other"},
	} {
		rr := httptest.NewRecorder()
		wrapped.ServeHTTP(rr, httptest.NewRequest("CUSTOMMETHOD", tc.path, nil))
		if rr.Code != http.StatusMethodNotAllowed {
			t.Fatalf("CUSTOMMETHOD %s = %d, want 405", tc.path, rr.Code)
		}
	}

	ended := rec.Ended()
	if len(ended) != 2 {
		t.Fatalf("CUSTOMMETHOD requests produced %d spans, want 2", len(ended))
	}
	wantNames := []string{"OTHER /mcp", "OTHER other"}
	for i, want := range wantNames {
		got := ended[i].Name()
		if got != want {
			t.Errorf("span[%d].Name() = %q, want %q", i, got, want)
		}
		if strings.Contains(got, "CUSTOMMETHOD") {
			t.Errorf("span[%d].Name() leaked raw method token: %q", i, got)
		}
	}
}

func nilContext() context.Context { return nil }

func TestNilMetricsSafeNoOp(t *testing.T) {
	t.Parallel()

	var m *Metrics
	m.RecordToolCall(context.Background(), "find_code", "ok", time.Millisecond)
	m.RecordResponseBytes(context.Background(), "find_code", 10)
	m.RecordResponseOverBudget(context.Background(), "find_code")
	m.RecordSSESessionRejected(context.Background(), "principal_cap")
	m.RecordStreamableSessionsEvicted(context.Background(), "global_cap", 1)
	m.RecordAdmissionDecision(context.Background(), "admitted")
	m.RecordTransportAuthDenied(context.Background(), "ping", "unauthenticated")
	if reg, err := m.RegisterSessionGauges(nil, nil); reg != nil || err != nil {
		t.Errorf("nil RegisterSessionGauges = (%v, %v), want (nil, nil)", reg, err)
	}
	if _, err := NewMetrics(nil); err != nil {
		t.Errorf("NewMetrics(nil) = %v, want nil", err)
	}
	if BoundedHTTPPath("/arbitrary/user/path") != "other" {
		t.Errorf("BoundedHTTPPath arbitrary = %q, want other", BoundedHTTPPath("/arbitrary/user/path"))
	}
	if BoundedHTTPPath("/mcp") != "/mcp" {
		t.Errorf("BoundedHTTPPath /mcp = %q, want /mcp", BoundedHTTPPath("/mcp"))
	}
	if formatHTTPSpanName("op", nil) != "eshu-mcp" {
		t.Errorf("formatHTTPSpanName(nil) = %q, want eshu-mcp", formatHTTPSpanName("op", nil))
	}
	if Tracer(nil) == nil {
		t.Error("Tracer(nil) = nil, want global tracer")
	}
	if NewLogger(nil) == nil {
		t.Error("NewLogger(nil) = nil, want stderr logger")
	}

	// Cover nil context guards on non-nil Metrics and nil logWriter / MeterProvider paths.
	noopMetrics, err := NewMetrics(nil)
	if err != nil {
		t.Fatalf("NewMetrics(nil): %v", err)
	}
	noopMetrics.RecordToolCall(nilContext(), "find_code", "ok", time.Millisecond)
	noopMetrics.RecordResponseBytes(nilContext(), "find_code", 128)
	noopMetrics.RecordResponseOverBudget(nilContext(), "find_code")
	noopMetrics.RecordSSESessionRejected(nilContext(), "principal_cap")
	noopMetrics.RecordStreamableSessionsEvicted(nilContext(), "global_cap", 1)
	noopMetrics.RecordAdmissionDecision(nilContext(), "admitted")
	noopMetrics.RecordTransportAuthDenied(nilContext(), "ping", "unauthenticated")

	rt, err := BootstrapHTTP(context.Background(), "dev", nil, func(cfg *sdkotel.ServiceConfig) {
		cfg.DisableGlobalProviders = true
		cfg.DisableRuntimeCollectors = true
	})
	if err != nil {
		t.Fatalf("BootstrapHTTP(nil writer): %v", err)
	}
	defer func() {
		if err := rt.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	}()
	h := WrapHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), rt.TracerProvider, rt.MeterProvider)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if rr.Code != http.StatusOK {
		t.Errorf("WrapHTTPHandler POST /mcp = %d, want 200", rr.Code)
	}
}

type failingGatherCollector struct {
	err error
}

func (c failingGatherCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- prometheus.NewDesc("test_mcp_failing_collector", "synthetic failing collector", nil, nil)
}

func (c failingGatherCollector) Collect(ch chan<- prometheus.Metric) {
	ch <- prometheus.NewInvalidMetric(
		prometheus.NewDesc("test_mcp_failing_collector", "synthetic failing collector", nil, nil),
		c.err,
	)
}

func TestBootstrapHTTPGoMemLimitAndContinueOnErrorPartialScrape(t *testing.T) {
	t.Parallel()

	var logBuf bytes.Buffer
	rt, err := BootstrapHTTP(context.Background(), "0.2.0-test", &logBuf, func(cfg *sdkotel.ServiceConfig) {
		cfg.DisableGlobalProviders = true
		cfg.DisableRuntimeCollectors = true
		cfg.OTLPEndpoint = ""
	})
	if err != nil {
		t.Fatalf("BootstrapHTTP: %v", err)
	}
	defer func() {
		if err := rt.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	}()

	m, err := NewMetrics(rt.MeterProvider)
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}
	m.RecordToolCall(context.Background(), "find_code", "ok", 10*time.Millisecond)

	// Baseline scrape exposes eshu_dp_gomemlimit_bytes and zero-initialized gather error counter.
	baseRec := httptest.NewRecorder()
	rt.MetricsHandler().ServeHTTP(baseRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if baseRec.Code != http.StatusOK {
		t.Fatalf("baseline GET /metrics = %d, want 200", baseRec.Code)
	}
	baseBody := baseRec.Body.String()
	for _, want := range []string{
		sdkotel.DefaultGoMemLimitMetricName + `{`,
		sdkotel.DefaultGatherErrorMetricName + `{`,
		`eshu_dp_mcp_tool_calls_total{`,
		`service_name="mcp-server"`,
		`service_namespace="eshu"`,
	} {
		if !strings.Contains(baseBody, want) {
			t.Fatalf("baseline /metrics missing %q:\n%s", want, baseBody)
		}
	}

	// Register a failing Prometheus collector and verify ContinueOnError serves surviving series.
	if err := rt.Registry.Register(failingGatherCollector{err: errors.New("synthetic gather failure")}); err != nil {
		t.Fatalf("Registry.Register: %v", err)
	}

	partialRec := httptest.NewRecorder()
	rt.MetricsHandler().ServeHTTP(partialRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if partialRec.Code != http.StatusOK {
		t.Fatalf("partial GET /metrics = %d, want 200 (ContinueOnError)", partialRec.Code)
	}
	partialBody := partialRec.Body.String()
	for _, want := range []string{
		sdkotel.DefaultGoMemLimitMetricName + `{`,
		`eshu_dp_mcp_tool_calls_total{`,
	} {
		if !strings.Contains(partialBody, want) {
			t.Fatalf("partial /metrics dropped surviving series %q:\n%s", want, partialBody)
		}
	}

	var logEntry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logBuf.Bytes()), &logEntry); err != nil {
		t.Fatalf("unmarshal gather error log: %v\nraw: %s", err, logBuf.String())
	}
	if logEntry["event_name"] != sdkotel.EventMetricsGatherFailed {
		t.Errorf("log event_name = %v, want %q", logEntry["event_name"], sdkotel.EventMetricsGatherFailed)
	}
	errText, ok := logEntry["error"].(string)
	if !ok || !strings.Contains(errText, "synthetic gather failure") {
		t.Errorf("log error = %v, want synthetic gather failure", logEntry["error"])
	}

	// Second scrape observes the incremented gather error counter.
	nextRec := httptest.NewRecorder()
	rt.MetricsHandler().ServeHTTP(nextRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if nextRec.Code != http.StatusOK {
		t.Fatalf("second partial GET /metrics = %d, want 200", nextRec.Code)
	}
	if !hasMetricSeriesWithValue(nextRec.Body.String(), sdkotel.DefaultGatherErrorMetricName+"{", "} 1") {
		t.Fatalf("second scrape missing incremented %s = 1:\n%s", sdkotel.DefaultGatherErrorMetricName, nextRec.Body.String())
	}
}

func hasMetricSeriesWithValue(body, prefix, suffix string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, prefix) && strings.HasSuffix(line, suffix) {
			return true
		}
	}
	return false
}
