// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	sdkotel "github.com/eshu-hq/eshu-sdk/otel"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestHTTPTelemetryMetricsReadyzTracingAndLogs(t *testing.T) {
	t.Parallel()

	var (
		mu              sync.Mutex
		coreReadyStatus = http.StatusOK
		coreReadyHits   int
		bigIndexStatus  bool
		seenTraceparent string
		seenTracestate  string
	)
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		readyStatus := coreReadyStatus
		wantBig := bigIndexStatus
		mu.Unlock()
		switch r.URL.Path {
		case "/readyz":
			mu.Lock()
			coreReadyHits++
			mu.Unlock()
			w.WriteHeader(readyStatus)
			if readyStatus != http.StatusOK {
				if _, err := w.Write([]byte("secret-db-dsn=postgres://user:pass@db")); err != nil {
					return
				}
			}
		case "/api/v0/capabilities":
			switch r.Header.Get("Authorization") {
			case "Bearer personal-ok":
				w.WriteHeader(http.StatusOK)
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		case "/api/v0/index-status":
			mu.Lock()
			seenTraceparent = r.Header.Get("Traceparent")
			seenTracestate = r.Header.Get("Tracestate")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/eshu.envelope+json")
			if wantBig {
				big := strings.Repeat("x", 4096)
				if _, err := w.Write([]byte(`{"data":{"blob":"` + big + `"},"truth":null,"error":null}`)); err != nil {
					return
				}
				return
			}
			if _, err := w.Write([]byte(`{"data":{"repository_count":7},"truth":null,"error":null}`)); err != nil {
				return
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer coreSrv.Close()

	var logBuf bytes.Buffer
	rt, err := telemetry.BootstrapHTTP(context.Background(), "0.9.0-test", &logBuf, func(cfg *sdkotel.ServiceConfig) {
		cfg.DisableGlobalProviders = true
		cfg.DisableRuntimeCollectors = true
		cfg.OTLPEndpoint = ""
	})
	if err != nil {
		t.Fatalf("BootstrapHTTP: %v", err)
	}
	spanRec := tracetest.NewSpanRecorder()
	rt.TracerProvider.RegisterSpanProcessor(spanRec)
	defer shutdownTelemetry(context.Background(), rt, rt.Logger)

	getenv := e2eEnvGetter(map[string]string{
		"ESHU_API_KEY": "deploy-secret-key",
		"ESHU_MCP_MAX_SSE_SESSIONS_PER_PRINCIPAL": "1",
		"ESHU_MCP_RESPONSE_BYTE_BUDGET":           "512",
		"ESHU_MCP_TOOL_SURFACE":                   "router",
	})
	_, server, extra, cleanup, err := wireServerWithRuntime([]string{"--core-base-url", coreSrv.URL}, getenv, rt.Logger, rt)
	if err != nil {
		t.Fatalf("wireServerWithRuntime: %v", err)
	}
	defer cleanup()
	handler := server.Handler(extra)

	// 1. Excluded operational endpoints produce zero spans and answer cleanly.
	for _, p := range []string{"/health", "/healthz", "/readyz", "/readyz", "/metrics"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200 (body=%s)", p, rec.Code, rec.Body.String())
		}
	}
	headRec := httptest.NewRecorder()
	handler.ServeHTTP(headRec, httptest.NewRequest(http.MethodHead, "/health", nil))
	if headRec.Code != http.StatusOK {
		t.Fatalf("HEAD /health = %d, want 200", headRec.Code)
	}
	mu.Lock()
	gotReadyHits := coreReadyHits
	mu.Unlock()
	if gotReadyHits != 1 {
		t.Fatalf("core /readyz probe hits = %d, want 1 (cached within TTL)", gotReadyHits)
	}
	if got := len(spanRec.Ended()); got != 0 {
		t.Fatalf("health/readyz/metrics produced %d spans, want 0", got)
	}

	// 2. /readyz fails closed with 503 and leaks no secrets when core is unhealthy.
	mu.Lock()
	coreReadyStatus = http.StatusServiceUnavailable
	mu.Unlock()
	_, unreadySrv, unreadyExtra, unreadyCleanup, err := wireServer([]string{"--core-base-url", coreSrv.URL}, getenv, rt.Logger)
	if err != nil {
		t.Fatalf("wireServer(unready): %v", err)
	}
	defer unreadyCleanup()
	unreadyRec := httptest.NewRecorder()
	unreadySrv.Handler(unreadyExtra).ServeHTTP(unreadyRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if unreadyRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz with core 503 = %d, want 503", unreadyRec.Code)
	}
	if strings.Contains(unreadyRec.Body.String(), "secret-db-dsn") || strings.Contains(unreadyRec.Body.String(), "deploy-secret-key") {
		t.Fatalf("/readyz leaked secret: %s", unreadyRec.Body.String())
	}
	mu.Lock()
	coreReadyStatus = http.StatusOK
	mu.Unlock()

	// 3. Denied auth request (no header) + admitted/denied/cache_hit forwarded tokens.
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST /mcp = %d, want 401", unauthRec.Code)
	}
	for _, tc := range []struct {
		auth string
		want int
	}{
		{"Bearer personal-ok", http.StatusOK},
		{"Bearer personal-ok", http.StatusOK}, // cache_hit
		{"Bearer personal-bad", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Authorization", tc.auth)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("POST /mcp auth=%s = %d, want %d", tc.auth, rec.Code, tc.want)
		}
	}

	// 4. Streamable initialize + inbound W3C traceparent -> call_tool -> core propagation.
	const incomingTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	const incomingTraceparent = "00-" + incomingTraceID + "-00f067aa0ba902b7-01"

	initReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`))
	initReq.Header.Set("Authorization", "Bearer deploy-secret-key")
	initReq.Header.Set("Traceparent", incomingTraceparent)
	initRec := httptest.NewRecorder()
	handler.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusOK {
		t.Fatalf("initialize = %d, want 200", initRec.Code)
	}

	callReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"call_tool","arguments":{"name":"get_index_status","arguments":{}}}}`))
	callReq.Header.Set("Authorization", "Bearer deploy-secret-key")
	callReq.Header.Set("Traceparent", incomingTraceparent)
	callReq.Header.Set("Tracestate", "vendor=eshu")
	callRec := httptest.NewRecorder()
	handler.ServeHTTP(callRec, callReq)
	if callRec.Code != http.StatusOK {
		t.Fatalf("call_tool get_index_status = %d, want 200", callRec.Code)
	}

	mu.Lock()
	gotTP, gotTS := seenTraceparent, seenTracestate
	mu.Unlock()
	if !strings.Contains(gotTP, incomingTraceID) {
		t.Errorf("core Traceparent = %q, want incoming trace id %s", gotTP, incomingTraceID)
	}
	if gotTS != "vendor=eshu" {
		t.Errorf("core Tracestate = %q, want vendor=eshu", gotTS)
	}

	// 5. find_tool + over-budget call.
	mu.Lock()
	bigIndexStatus = true
	mu.Unlock()
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"find_tool","arguments":{"name":"get_index_status"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_index_status","arguments":{}}}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer deploy-secret-key")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /mcp (%s) = %d, want 200", body, rec.Code)
		}
	}

	// 6. Open one SSE session (flushes through otelhttp) and reject the second (cap=1).
	sseCtx, cancelSSE := context.WithCancel(context.Background())
	defer cancelSSE()
	sseReq1 := httptest.NewRequest(http.MethodGet, "/sse", nil).WithContext(sseCtx)
	sseReq1.Header.Set("Authorization", "Bearer deploy-secret-key")
	sseRec1 := &lockedRecorder{ResponseRecorder: httptest.NewRecorder()}
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		handler.ServeHTTP(sseRec1, sseReq1)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, b := sseRec1.snapshot(); strings.Contains(b, "event: endpoint") {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, b := sseRec1.snapshot(); !strings.Contains(b, "event: endpoint") {
		t.Fatalf("SSE stream did not flush endpoint through otelhttp: %q", b)
	}

	sseReq2 := httptest.NewRequest(http.MethodGet, "/sse", nil)
	sseReq2.Header.Set("Authorization", "Bearer deploy-secret-key")
	sseRec2 := httptest.NewRecorder()
	handler.ServeHTTP(sseRec2, sseReq2)
	if sseRec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second GET /sse = %d, want 429", sseRec2.Code)
	}

	// 7. Scrape GET /metrics while SSE + Streamable sessions are active.
	metricsRec := httptest.NewRecorder()
	handler.ServeHTTP(metricsRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if metricsRec.Code != http.StatusOK {
		t.Fatalf("GET /metrics = %d, want 200", metricsRec.Code)
	}
	metricsBody := metricsRec.Body.String()
	for _, want := range []string{
		`eshu_dp_mcp_tool_calls_total{`,
		`tool="get_index_status"`,
		`tool="find_tool"`,
		`eshu_dp_mcp_response_bytes_bucket{`,
		`eshu_dp_mcp_response_over_budget_total{`,
		`eshu_dp_mcp_tool_call_duration_seconds_bucket{`,
		`eshu_dp_mcp_sse_sessions_active{`,
		`eshu_dp_mcp_sse_sessions_rejected_total{`,
		`eshu_dp_mcp_streamable_sessions_active{`,
		`eshu_dp_mcp_admission_decisions_total{`,
		`outcome="admitted"`,
		`outcome="denied"`,
		`outcome="cache_hit"`,
		`eshu_dp_mcp_transport_auth_denied_total{`,
		sdkotel.DefaultGoMemLimitMetricName + `{`,
		sdkotel.DefaultGatherErrorMetricName + `{`,
		`service_name="mcp-server"`,
		`service_namespace="eshu"`,
	} {
		if !strings.Contains(metricsBody, want) {
			t.Errorf("/metrics missing %q:\n%s", want, metricsBody)
		}
	}
	if strings.Contains(metricsBody, "deploy-secret-key") || strings.Contains(metricsBody, "personal-ok") {
		t.Fatalf("/metrics leaked a credential!")
	}

	cancelSSE()
	<-sseDone

	// 8. Verify emitted span names include HTTP, router, and dispatch spans.
	spanNames := make(map[string]bool)
	for _, sp := range spanRec.Ended() {
		spanNames[sp.Name()] = true
	}
	for _, wantSpan := range []string{
		"POST /mcp",
		"GET /sse",
		telemetry.SpanMCPRouterFind,
		telemetry.SpanMCPRouterCall,
		telemetry.SpanMCPToolDispatch,
	} {
		if !spanNames[wantSpan] {
			t.Errorf("missing span %q; got %v", wantSpan, spanNames)
		}
	}

	// 9. Verify canonical JSON logs carry service_name, component, runtime_role, and trace_id.
	foundCorrelated := false
	scanner := bufio.NewScanner(&logBuf)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("non-JSON log line: %q (%v)", line, err)
		}
		if entry["service_name"] != "mcp-server" || entry["service_namespace"] != "eshu" ||
			entry["component"] != "mcp" || entry["runtime_role"] != "mcp" {
			t.Errorf("canonical log missing base service fields: %+v", entry)
		}
		if entry["trace_id"] == incomingTraceID {
			foundCorrelated = true
		}
		if strings.Contains(line, "deploy-secret-key") || strings.Contains(line, "personal-ok") {
			t.Errorf("log line leaked credential: %s", line)
		}
	}
	if !foundCorrelated {
		t.Errorf("no canonical log line correlated incoming trace_id %s", incomingTraceID)
	}
}

func TestStdioModeCanonicalStderrLogsAndStdoutPurity(t *testing.T) {
	t.Parallel()

	worktree := t.TempDir()
	in := strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n",
	)
	var out, errOut bytes.Buffer
	err := runWithIO(
		context.Background(),
		[]string{"--transport", "stdio", "--local-sqlite", "--worktree", worktree, "--auto-index=false"},
		e2eEnvGetter(nil),
		in, &out, &errOut, nil,
	)
	if err != nil {
		t.Fatalf("runWithIO(stdio) error = %v", err)
	}

	// stdout MUST contain strictly JSON-RPC 2.0 responses (zero logs, zero metrics).
	outLines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(outLines) != 2 {
		t.Fatalf("stdout line count = %d, want 2; stdout=%q", len(outLines), out.String())
	}
	for i, line := range outLines {
		var rpc map[string]any
		if err := json.Unmarshal([]byte(line), &rpc); err != nil {
			t.Fatalf("stdout line %d invalid JSON: %v (%q)", i, err, line)
		}
		if rpc["jsonrpc"] != "2.0" {
			t.Errorf("stdout line %d jsonrpc = %v, want 2.0", i, rpc["jsonrpc"])
		}
	}

	// stderr MUST contain canonical JSON logs with service_name="mcp-server".
	errLines := strings.Split(strings.TrimSpace(errOut.String()), "\n")
	if len(errLines) == 0 || errLines[0] == "" {
		t.Fatal("stderr has no canonical JSON log lines")
	}
	for i, line := range errLines {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("stderr line %d invalid JSON: %v (%q)", i, err, line)
		}
		for k, want := range map[string]any{
			"service_name":      "mcp-server",
			"service_namespace": "eshu",
			"component":         "mcp",
			"runtime_role":      "mcp",
		} {
			if entry[k] != want {
				t.Errorf("stderr line %d [%q] = %v, want %v", i, k, entry[k], want)
			}
		}
		if _, ok := entry["timestamp"].(string); !ok {
			t.Errorf("stderr line %d missing timestamp", i)
		}
		if _, ok := entry["severity_text"].(string); !ok {
			t.Errorf("stderr line %d missing severity_text", i)
		}
		if _, ok := entry["message"].(string); !ok {
			t.Errorf("stderr line %d missing message", i)
		}
	}
}

func TestRunWithIOHTTPGracefulShutdownAndCanonicalStdoutLogs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut bytes.Buffer

	done := make(chan error, 1)
	go func() {
		done <- runWithIO(
			ctx,
			[]string{"--addr", "127.0.0.1:0", "--core-base-url", "https://core:8443"},
			e2eEnvGetter(map[string]string{"ESHU_API_KEY": "deploy-key"}),
			strings.NewReader(""), &out, &errOut, nil,
		)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runWithIO(http) error = %v, want nil on graceful shutdown", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runWithIO(http) did not shut down cleanly")
	}

	if !strings.Contains(out.String(), `"service_name":"mcp-server"`) {
		t.Errorf("HTTP stdout logs missing canonical service_name: %s", out.String())
	}

	// Cover helper nil-safety and isolated runtime defaults.
	mountTelemetryRoutes(nil, nil, nil, 0)
	shutdownTelemetry(context.Background(), nil, nil)
	isoRT, err := newIsolatedTelemetryRuntime(nil)
	if err != nil {
		t.Fatalf("newIsolatedTelemetryRuntime(nil): %v", err)
	}
	shutdownTelemetry(context.Background(), isoRT, isoRT.Logger)
	if _, _, _, _, err := wireServerWithRuntime([]string{"--help"}, e2eEnvGetter(nil), nil, nil); err == nil {
		t.Error("wireServerWithRuntime(--help) = nil, want flag.ErrHelp")
	}
}
