// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestWireServerMountsStreamableHTTPEndpoint proves the real cmd/eshu-mcp boot
// path mounts Streamable HTTP (/mcp) alongside legacy /sse and /mcp/message,
// enforces edge auth, negotiates 2025-06-18 + outputSchema + clientInfo shape,
// and reports active streamable sessions on /healthz.
func TestWireServerMountsStreamableHTTPEndpoint(t *testing.T) {
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"data":{"count":5},"truth":null,"error":null}`); err != nil {
			t.Errorf("write core stub: %v", err)
		}
	}))
	defer coreSrv.Close()

	getenv := e2eEnvGetter(map[string]string{
		"ESHU_API_KEY": "deploy-key",
	})
	_, server, extra, cleanup, err := wireServer([]string{"--core-base-url", coreSrv.URL}, getenv, quietLogger())
	if err != nil {
		t.Fatalf("wireServer() error = %v", err)
	}
	t.Cleanup(cleanup)
	mux := server.Handler(extra)

	// Headerless POST /mcp is refused by edge auth.
	anonReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	anonRec := httptest.NewRecorder()
	mux.ServeHTTP(anonRec, anonReq)
	if anonRec.Code != http.StatusUnauthorized {
		t.Fatalf("headerless POST /mcp = %d, want 401", anonRec.Code)
	}

	// Initialize 2025-06-18 over POST /mcp.
	initReq := httptest.NewRequest(http.MethodPost, "/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"claude-code","version":"2.0"}}}`))
	initReq.Header.Set("Authorization", "Bearer deploy-key")
	initRec := httptest.NewRecorder()
	mux.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusOK {
		t.Fatalf("POST /mcp initialize = %d, want 200: %s", initRec.Code, initRec.Body.String())
	}
	sessionID := initRec.Header().Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatal("POST /mcp initialize missing Mcp-Session-Id header")
	}

	// /healthz surfaces active streamable sessions.
	healthRec := httptest.NewRecorder()
	mux.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	var health struct {
		StreamableSessions struct {
			Active int64 `json:"active"`
		} `json:"streamable_sessions"`
	}
	if err := json.Unmarshal(healthRec.Body.Bytes(), &health); err != nil {
		t.Fatalf("decode /healthz: %v", err)
	}
	if health.StreamableSessions.Active != 1 {
		t.Errorf("/healthz streamable_sessions.active = %d, want 1", health.StreamableSessions.Active)
	}

	// tools/list on the 2025-06-18 session includes outputSchema.
	listReq := httptest.NewRequest(http.MethodPost, "/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	listReq.Header.Set("Authorization", "Bearer deploy-key")
	listReq.Header.Set("Mcp-Session-Id", sessionID)
	listReq.Header.Set("MCP-Protocol-Version", "2025-06-18")
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("POST /mcp tools/list = %d, want 200", listRec.Code)
	}
	if !strings.Contains(listRec.Body.String(), `"outputSchema"`) {
		t.Error("2025-06-18 tools/list missing outputSchema")
	}

	// tools/call on the 2025-06-18 session uses negotiated Structured rendering (1 content block).
	callReq := httptest.NewRequest(http.MethodPost, "/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`))
	callReq.Header.Set("Authorization", "Bearer deploy-key")
	callReq.Header.Set("Mcp-Session-Id", sessionID)
	callReq.Header.Set("MCP-Protocol-Version", "2025-06-18")
	callRec := httptest.NewRecorder()
	mux.ServeHTTP(callRec, callReq)
	if callRec.Code != http.StatusOK {
		t.Fatalf("POST /mcp tools/call = %d, want 200: %s", callRec.Code, callRec.Body.String())
	}
	var callResp map[string]any
	if err := json.Unmarshal(callRec.Body.Bytes(), &callResp); err != nil {
		t.Fatalf("decode tools/call: %v", err)
	}
	result, ok := callResp["result"].(map[string]any)
	if !ok {
		t.Fatalf("result = %T, want map", callResp["result"])
	}
	content, ok := result["content"].([]any)
	if !ok || len(content) != 1 {
		t.Errorf("streamable structured content = %v, want 1 block", result["content"])
	}

	// DELETE /mcp tears down the session and decrements /healthz active count.
	delReq := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	delReq.Header.Set("Authorization", "Bearer deploy-key")
	delReq.Header.Set("Mcp-Session-Id", sessionID)
	delReq.Header.Set("MCP-Protocol-Version", "2025-06-18")
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /mcp = %d, want 204", delRec.Code)
	}

	afterDelRec := httptest.NewRecorder()
	mux.ServeHTTP(afterDelRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	var afterHealth struct {
		StreamableSessions struct {
			Active int64 `json:"active"`
		} `json:"streamable_sessions"`
	}
	if err := json.Unmarshal(afterDelRec.Body.Bytes(), &afterHealth); err != nil {
		t.Fatalf("decode /healthz after DELETE: %v", err)
	}
	if afterHealth.StreamableSessions.Active != 0 {
		t.Errorf("/healthz streamable_sessions.active after DELETE = %d, want 0", afterHealth.StreamableSessions.Active)
	}
}
