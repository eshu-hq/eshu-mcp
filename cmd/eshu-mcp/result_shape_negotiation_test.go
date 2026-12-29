// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func openWiredSSESession(t *testing.T, mux http.Handler, sseURL, auth string) (string, *lockedRecorder, func()) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, sseURL, nil).WithContext(ctx)
	req.Header.Set("Authorization", auth)
	rec := &lockedRecorder{ResponseRecorder: httptest.NewRecorder()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		mux.ServeHTTP(rec, req)
	}()

	cleanup := func() {
		cancel()
		<-done
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, body := rec.snapshot()
		for _, line := range strings.Split(body, "\n") {
			if endpoint, ok := strings.CutPrefix(line, "data: "); ok {
				return endpoint, rec, cleanup
			}
		}
		time.Sleep(time.Millisecond)
	}
	cleanup()
	t.Fatalf("timed out waiting for SSE endpoint event")
	return "", nil, nil
}

func waitForWiredSSEMessage(t *testing.T, rec *lockedRecorder, wantID float64) map[string]any {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, body := rec.snapshot()
		for _, line := range strings.Split(body, "\n") {
			raw, ok := strings.CutPrefix(line, "data: ")
			if !ok || !strings.HasPrefix(raw, "{") {
				continue
			}
			var decoded map[string]any
			if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
				continue
			}
			if decoded["id"] == wantID {
				return decoded
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for SSE JSON-RPC response id=%v", wantID)
	return nil
}

// TestWireServerResultShapeNegotiationFromEnv exercises the full wireServer
// boot path to prove ESHU_MCP_RESULT_SHAPE unset preserves clientInfo
// negotiation (claude-code negotiates Structured single-copy rendering on SSE)
// while an explicit ESHU_MCP_RESULT_SHAPE=dual keeps Dual two-copy rendering.
func TestWireServerResultShapeNegotiationFromEnv(t *testing.T) {
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"data":{"count":7},"truth":null,"error":null}`); err != nil {
			t.Errorf("write core stub response: %v", err)
		}
	}))
	defer coreSrv.Close()

	cases := []struct {
		name       string
		envShape   string
		wantBlocks int
	}{
		{
			name:       "unset_env_negotiates_structured_for_claude_code",
			envShape:   "",
			wantBlocks: 1,
		},
		{
			name:       "explicit_dual_overrides_claude_code_negotiation",
			envShape:   "dual",
			wantBlocks: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			getenv := e2eEnvGetter(map[string]string{
				"ESHU_API_KEY":          "deploy-key",
				"ESHU_MCP_RESULT_SHAPE": tc.envShape,
			})
			_, server, extra, cleanup, err := wireServer([]string{"--core-base-url", coreSrv.URL}, getenv, quietLogger())
			if err != nil {
				t.Fatalf("wireServer() error = %v", err)
			}
			t.Cleanup(cleanup)
			mux := server.Handler(extra)

			endpoint, rec, cleanup := openWiredSSESession(t, mux, "/sse", "Bearer deploy-key")
			defer cleanup()

			initReq := httptest.NewRequest(http.MethodPost, endpoint,
				strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"claude-code","version":"1.2.0"}}}`))
			initReq.Header.Set("Authorization", "Bearer deploy-key")
			initRec := httptest.NewRecorder()
			mux.ServeHTTP(initRec, initReq)
			if initRec.Code != http.StatusAccepted {
				t.Fatalf("initialize POST status = %d, want 202: %s", initRec.Code, initRec.Body.String())
			}
			_ = waitForWiredSSEMessage(t, rec, 1)

			callReq := httptest.NewRequest(http.MethodPost, endpoint,
				strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`))
			callReq.Header.Set("Authorization", "Bearer deploy-key")
			callRec := httptest.NewRecorder()
			mux.ServeHTTP(callRec, callReq)
			if callRec.Code != http.StatusAccepted {
				t.Fatalf("tools/call POST status = %d, want 202: %s", callRec.Code, callRec.Body.String())
			}

			msg := waitForWiredSSEMessage(t, rec, 2)
			result, ok := msg["result"].(map[string]any)
			if !ok {
				t.Fatalf("tools/call result = %T, want object: %v", msg["result"], msg)
			}
			content, ok := result["content"].([]any)
			if !ok {
				t.Fatalf("tools/call content = %T, want array: %v", result["content"], result)
			}
			if len(content) != tc.wantBlocks {
				t.Fatalf("ESHU_MCP_RESULT_SHAPE=%q content blocks = %d, want %d: %v", tc.envShape, len(content), tc.wantBlocks, content)
			}
			if _, hasStructured := result["structuredContent"]; !hasStructured {
				t.Fatalf("ESHU_MCP_RESULT_SHAPE=%q result missing structuredContent: %v", tc.envShape, result)
			}
		})
	}
}
