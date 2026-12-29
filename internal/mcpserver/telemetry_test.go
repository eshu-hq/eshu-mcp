// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	"github.com/golang-jwt/jwt/v5"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// TestSSEAndStreamableStreamingFlushesThroughOTELHTTP proves that wrapping the
// MCP HTTP handler in eshu-sdk/otel.WrapHTTPHandler preserves http.Flusher on
// a real TCP HTTP server for both legacy GET /sse and Streamable POST /mcp
// progress streaming.
func TestSSEAndStreamableStreamingFlushesThroughOTELHTTP(t *testing.T) {
	t.Parallel()

	spanRec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRec))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("tp.Shutdown: %v", err)
		}
	}()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	slowDispatch := func(ctx context.Context, name string, _ map[string]any, _ string) (any, error) {
		select {
		case <-time.After(60 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return dispatch.ToolResult{
			StructuredContent: map[string]any{"ok": true},
		}, nil
	}
	srv := NewServer(
		registry.Definitions(),
		slowDispatch,
		quiet,
		"eshu-mcp-test",
		"test",
		WithTransportAuth(EdgeAuthMiddleware("deploy-key", quiet)),
		WithProgressInterval(15*time.Millisecond),
		WithTelemetry(nil, tp, nil),
	)
	ts := httptest.NewServer(srv.Handler(nil))
	defer ts.Close()

	// 1. Real TCP legacy GET /sse flushes endpoint event and message event live.
	sseCtx, cancelSSE := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelSSE()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/sse", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	sseReq.Header.Set("Authorization", "Bearer deploy-key")
	sseResp, err := ts.Client().Do(sseReq)
	if err != nil {
		t.Fatalf("GET /sse: %v", err)
	}
	defer func() {
		if err := sseResp.Body.Close(); err != nil {
			t.Errorf("sseResp.Body.Close: %v", err)
		}
	}()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /sse status = %d, want 200", sseResp.StatusCode)
	}

	reader := bufio.NewReader(sseResp.Body)
	var endpointPath string
	for range 5 {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatalf("read SSE endpoint: %v", readErr)
		}
		if after, ok := strings.CutPrefix(strings.TrimSpace(line), "data: "); ok {
			endpointPath = after
			break
		}
	}
	if !strings.HasPrefix(endpointPath, "/mcp/message?sessionId=") {
		t.Fatalf("SSE endpoint event = %q, want /mcp/message?sessionId=...", endpointPath)
	}

	// Send a ping over the SSE-linked POST endpoint and verify event: message flushes live.
	postReq, err := http.NewRequest(http.MethodPost, ts.URL+endpointPath, strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"ping"}`))
	if err != nil {
		t.Fatalf("NewRequest POST: %v", err)
	}
	postReq.Header.Set("Authorization", "Bearer deploy-key")
	postResp, err := ts.Client().Do(postReq)
	if err != nil {
		t.Fatalf("POST /mcp/message: %v", err)
	}
	if err := postResp.Body.Close(); err != nil {
		t.Fatalf("postResp.Body.Close: %v", err)
	}
	if postResp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /mcp/message status = %d, want 202", postResp.StatusCode)
	}

	gotMessage := false
	for range 10 {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			t.Fatalf("read SSE message: %v", readErr)
		}
		if strings.Contains(line, `"id":7`) {
			gotMessage = true
			break
		}
	}
	if !gotMessage {
		t.Fatal("SSE stream did not flush event: message through otelhttp")
	}
	cancelSSE()

	// 2. Real TCP Streamable POST /mcp with _meta.progressToken upgrades to SSE and flushes progress frames.
	streamBody := `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"get_index_status","arguments":{},"_meta":{"progressToken":"tok-1"}}}`
	streamReq, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(streamBody))
	if err != nil {
		t.Fatalf("NewRequest streamable: %v", err)
	}
	streamReq.Header.Set("Authorization", "Bearer deploy-key")
	streamReq.Header.Set("Accept", "application/json, text/event-stream")
	streamResp, err := ts.Client().Do(streamReq)
	if err != nil {
		t.Fatalf("POST /mcp streaming: %v", err)
	}
	rawStream, err := io.ReadAll(streamResp.Body)
	if err := streamResp.Body.Close(); err != nil {
		t.Fatalf("streamResp.Body.Close: %v", err)
	}
	if err != nil {
		t.Fatalf("read streamable body: %v", err)
	}
	if !strings.Contains(streamResp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("streamable Content-Type = %q, want text/event-stream", streamResp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(rawStream), `"notifications/progress"`) || !strings.Contains(string(rawStream), `"id":8`) {
		t.Fatalf("streamable SSE body missing progress or final result:\n%s", string(rawStream))
	}
}

// TestOIDCJWKSFetchDoesNotLeakTraceHeaders proves that external OIDC discovery
// and JWKS fetches never carry internal W3C traceparent, tracestate, or baggage
// headers even when the triggering MCP HTTP request is traced.
func TestOIDCJWKSFetchDoesNotLeakTraceHeaders(t *testing.T) {
	t.Parallel()

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	nB64 := base64.RawURLEncoding.EncodeToString(privKey.N.Bytes())
	eB64 := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(privKey.E)).Bytes())

	var (
		mu          sync.Mutex
		leaked      []string
		idpRequests int
	)
	var idpURL string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		idpRequests++
		for _, hdr := range []string{"Traceparent", "Tracestate", "Baggage"} {
			if v := r.Header.Get(hdr); v != "" {
				leaked = append(leaked, r.URL.Path+":"+hdr+"="+v)
			}
		}
		urlCopy := idpURL
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			if err := json.NewEncoder(w).Encode(map[string]string{"jwks_uri": urlCopy + "/jwks"}); err != nil {
				return
			}
		case "/jwks":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"keys": []map[string]string{
					{"kty": "RSA", "alg": "RS256", "kid": "k1", "n": nB64, "e": eB64},
				},
			}); err != nil {
				return
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer idp.Close()
	mu.Lock()
	idpURL = idp.URL
	mu.Unlock()

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": idp.URL,
		"aud": "http://127.0.0.1:8081",
		"sub": "user-1",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	tok.Header["kid"] = "k1"
	signed, err := tok.SignedString(privKey)
	if err != nil {
		t.Fatalf("SignedString: %v", err)
	}

	spanRec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRec))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("tp.Shutdown: %v", err)
		}
	}()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	discovery := DiscoveryConfig{
		Resource: "http://127.0.0.1:8081",
		Issuers:  []string{idp.URL},
	}
	verifier := NewTokenVerifier(discovery.Resource, discovery.Issuers, "")
	srv := NewServer(
		registry.Definitions(),
		func(context.Context, string, map[string]any, string) (any, error) { return nil, nil },
		quiet,
		"eshu-mcp-test",
		"test",
		WithTransportAuth(EdgeAuthMiddlewareWithVerifier("", discovery, verifier, quiet)),
		WithTelemetry(nil, tp, nil),
	)
	handler := srv.Handler(nil)

	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Authorization", "Bearer "+signed)
	req.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	req.Header.Set("Tracestate", "internal=secret")
	req.Header.Set("Baggage", "tenant=internal")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /mcp with valid OIDC JWT = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if idpRequests < 2 {
		t.Fatalf("expected OIDC discovery + JWKS fetch (>=2 requests), got %d", idpRequests)
	}
	if len(leaked) > 0 {
		t.Fatalf("OIDC JWKS fetch leaked internal trace headers: %v", leaked)
	}
}

func TestTelemetryHelpersClassifyOutcomesAndEvictions(t *testing.T) {
	t.Parallel()

	if got := authDenyReason(http.StatusUnauthorized); got != "unauthenticated" {
		t.Errorf("401 -> %q", got)
	}
	if got := authDenyReason(http.StatusForbidden); got != "forbidden" {
		t.Errorf("403 -> %q", got)
	}
	if got := authDenyReason(http.StatusServiceUnavailable); got != "unavailable" {
		t.Errorf("503 -> %q", got)
	}
	if got := authDenyReason(http.StatusTeapot); got != "other" {
		t.Errorf("418 -> %q", got)
	}

	cases := []struct {
		name string
		in   any
		want string
	}{
		{"plain", map[string]any{"x": 1}, "ok"},
		{"router ok", router.ToolResult{IsError: false}, "ok"},
		{"router ptr over_budget", &router.ToolResult{IsError: true, StructuredContent: map[string]any{"error": map[string]any{"code": "mcp_response_over_budget"}}}, "over_budget"},
		{"dispatch unknown", dispatch.ToolResult{IsError: true, StructuredContent: map[string]any{"error": map[string]any{"code": "mcp_router_unknown_tool"}}}, "unknown_tool"},
		{"dispatch invalid", dispatch.ToolResult{IsError: true, StructuredContent: map[string]any{"error": map[string]any{"code": "mcp_router_invalid_arguments"}}}, "invalid_request"},
		{"dispatch error", dispatch.ToolResult{IsError: true, StructuredContent: map[string]any{"error": map[string]any{"code": "other_err"}}}, "error"},
		{"non-map structured", dispatch.ToolResult{IsError: true, StructuredContent: "text"}, "error"},
		{"missing error map", dispatch.ToolResult{IsError: true, StructuredContent: map[string]any{"data": nil}}, "error"},
		{"non-string code", dispatch.ToolResult{IsError: true, StructuredContent: map[string]any{"error": map[string]any{"code": 123}}}, "error"},
	}
	for _, tc := range cases {
		if got := classifyRouterOutcome(tc.in); got != tc.want {
			t.Errorf("%s: classifyRouterOutcome = %q, want %q", tc.name, got, tc.want)
		}
	}

	// Verify WithTelemetry registers live session gauges and records non-dispatched router calls.
	var buf bytes.Buffer
	logger := telemetry.NewLogger(&buf)
	m, err := telemetry.NewMetrics(nil)
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}
	srv := NewServer(
		registry.Definitions(),
		func(context.Context, string, map[string]any, string) (any, error) { return nil, nil },
		logger,
		"eshu-mcp-test",
		"test",
		WithTelemetry(m, nil, nil),
	)
	srv.recordNonDispatchedToolCall(context.Background(), "find_tool",
		&router.ToolResult{IsError: true, StructuredContent: map[string]any{"error": map[string]any{"code": "mcp_response_over_budget"}}},
		time.Now(),
	)
	if err := srv.CloseTelemetry(); err != nil {
		t.Errorf("CloseTelemetry() = %v, want nil", err)
	}
	if err := srv.CloseTelemetry(); err != nil {
		t.Errorf("second CloseTelemetry() = %v, want nil", err)
	}
	var nilSrv *Server
	if err := nilSrv.CloseTelemetry(); err != nil {
		t.Errorf("nil CloseTelemetry() = %v, want nil", err)
	}

	// Verify streamable session eviction metrics are recorded cleanly.
	st := newStreamableSessionStore(logger)
	st.metrics = m
	st.maxPerPrincipal = 1
	st.maxSessions = 1
	st.create(streamableSession{id: "s1", principal: "p1"})
	st.create(streamableSession{id: "s2", principal: "p1"})
	st.create(streamableSession{id: "s3", principal: "p2"})
	if st.activeCount() != 1 {
		t.Errorf("activeCount = %d, want 1", st.activeCount())
	}
}
