// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
)

func postStreamable(t *testing.T, mux http.Handler, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestStreamableHTTPInitializeAndSessionLifecycle(t *testing.T) {
	t.Parallel()

	core := &stubCore{t: t, status: 200, body: `{"data":{"count":4},"truth":null,"error":null}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	// Headerless requests to /mcp are refused with 401.
	for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodGet} {
		req := httptest.NewRequest(method, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s /mcp without auth = %d, want 401", method, rec.Code)
		}
	}

	// Initialize over POST /mcp with 2025-06-18 and known structured client (claude-code).
	initRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"claude-code","version":"2.0.0"}}}`,
		map[string]string{
			"Authorization": "Bearer principal-a",
			"Accept":        "application/json, text/event-stream",
		})
	if initRec.Code != http.StatusOK {
		t.Fatalf("POST /mcp initialize = %d, want 200: %s", initRec.Code, initRec.Body.String())
	}
	sessionID := initRec.Header().Get("Mcp-Session-Id")
	if !strings.HasPrefix(sessionID, "sess_") {
		t.Fatalf("Mcp-Session-Id = %q, want sess_* header", sessionID)
	}
	if gotVer := initRec.Header().Get("MCP-Protocol-Version"); gotVer != "2025-06-18" {
		t.Errorf("response MCP-Protocol-Version = %q, want 2025-06-18", gotVer)
	}
	var initBody map[string]any
	if err := json.Unmarshal(initRec.Body.Bytes(), &initBody); err != nil {
		t.Fatalf("decode initialize: %v", err)
	}
	initResult := mustMap(t, initBody["result"])
	if initResult["protocolVersion"] != "2025-06-18" {
		t.Errorf("negotiated protocolVersion = %v, want 2025-06-18", initResult["protocolVersion"])
	}

	// notifications/initialized returns 202 Accepted with empty body per MCP 2025-06-18.
	notifRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		map[string]string{
			"Authorization":        "Bearer principal-a",
			"Mcp-Session-Id":       sessionID,
			"MCP-Protocol-Version": "2025-06-18",
		})
	if notifRec.Code != http.StatusAccepted {
		t.Errorf("POST /mcp notification = %d, want 202", notifRec.Code)
	}
	if notifRec.Body.Len() != 0 {
		t.Errorf("POST /mcp notification body = %q, want empty", notifRec.Body.String())
	}

	// Subsequent tools/call with Mcp-Session-Id uses negotiated Structured shape (1 content block)
	// even without an SSE connection.
	callRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`,
		map[string]string{
			"Authorization":        "Bearer principal-a",
			"Mcp-Session-Id":       sessionID,
			"MCP-Protocol-Version": "2025-06-18",
		})
	if callRec.Code != http.StatusOK {
		t.Fatalf("POST /mcp tools/call = %d, want 200: %s", callRec.Code, callRec.Body.String())
	}
	var callBody map[string]any
	if err := json.Unmarshal(callRec.Body.Bytes(), &callBody); err != nil {
		t.Fatalf("decode tools/call: %v", err)
	}
	callResult := mustMap(t, callBody["result"])
	content := mustSlice(t, callResult["content"])
	if len(content) != 1 {
		t.Errorf("streamable negotiated shape content blocks = %d, want 1 (structured)", len(content))
	}
	if _, ok := callResult["structuredContent"]; !ok {
		t.Error("streamable tools/call missing structuredContent")
	}

	// Principal B cannot hijack or delete principal A's session.
	hijackPost := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
		map[string]string{
			"Authorization":        "Bearer principal-b",
			"Mcp-Session-Id":       sessionID,
			"MCP-Protocol-Version": "2025-06-18",
		})
	if hijackPost.Code != http.StatusForbidden {
		t.Errorf("cross-principal POST /mcp = %d, want 403", hijackPost.Code)
	}

	hijackDelReq := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	hijackDelReq.Header.Set("Authorization", "Bearer principal-b")
	hijackDelReq.Header.Set("Mcp-Session-Id", sessionID)
	hijackDelReq.Header.Set("MCP-Protocol-Version", "2025-06-18")
	hijackDelRec := httptest.NewRecorder()
	mux.ServeHTTP(hijackDelRec, hijackDelReq)
	if hijackDelRec.Code != http.StatusForbidden {
		t.Errorf("cross-principal DELETE /mcp = %d, want 403", hijackDelRec.Code)
	}

	// Principal A's session is still alive after principal B's failed delete.
	pingRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":4,"method":"ping"}`,
		map[string]string{
			"Authorization":  "Bearer principal-a",
			"Mcp-Session-Id": sessionID,
		})
	if pingRec.Code != http.StatusOK {
		t.Fatalf("owner ping after failed hijack delete = %d, want 200", pingRec.Code)
	}

	// GET /mcp returns 405 Method Not Allowed with Allow: POST, DELETE.
	getReq := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	getReq.Header.Set("Authorization", "Bearer principal-a")
	getReq.Header.Set("Mcp-Session-Id", sessionID)
	getReq.Header.Set("MCP-Protocol-Version", "2025-06-18")
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp = %d, want 405", getRec.Code)
	}
	if allow := getRec.Header().Get("Allow"); !strings.Contains(allow, "POST") || !strings.Contains(allow, "DELETE") {
		t.Errorf("GET /mcp Allow = %q, want POST and DELETE", allow)
	}

	// Owner DELETE /mcp terminates the session; subsequent use returns 404.
	delReq := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	delReq.Header.Set("Authorization", "Bearer principal-a")
	delReq.Header.Set("Mcp-Session-Id", sessionID)
	delReq.Header.Set("MCP-Protocol-Version", "2025-06-18")
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("owner DELETE /mcp = %d, want 204", delRec.Code)
	}

	afterDel := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
		map[string]string{
			"Authorization":        "Bearer principal-a",
			"Mcp-Session-Id":       sessionID,
			"MCP-Protocol-Version": "2025-06-18",
		})
	if afterDel.Code != http.StatusNotFound {
		t.Errorf("POST /mcp with terminated session = %d, want 404", afterDel.Code)
	}
}

func TestStreamableHTTPStatelessAndVPNReconnectResilience(t *testing.T) {
	t.Parallel()

	core := &stubCore{t: t, status: 200, body: `{"data":{"count":9},"truth":null,"error":null}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	// Stateless POST /mcp without Mcp-Session-Id (e.g. after VPN drop or stateless client)
	// succeeds directly with MCP-Protocol-Version: 2025-06-18.
	rec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`,
		map[string]string{
			"Authorization":        "Bearer caller",
			"MCP-Protocol-Version": "2025-06-18",
		})
	if rec.Code != http.StatusOK {
		t.Fatalf("stateless POST /mcp = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var decoded map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode stateless response: %v", err)
	}
	result := mustMap(t, decoded["result"])
	if result["isError"] == true {
		t.Fatalf("stateless tools/call isError=true: %v", result)
	}

	// Unknown explicit Mcp-Session-Id returns 404 signaling client to re-initialize,
	// and a fresh initialize succeeds cleanly.
	stale := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		map[string]string{
			"Authorization":        "Bearer caller",
			"Mcp-Session-Id":       "sess_expired_or_unknown",
			"MCP-Protocol-Version": "2025-06-18",
		})
	if stale.Code != http.StatusNotFound {
		t.Errorf("unknown Mcp-Session-Id status = %d, want 404", stale.Code)
	}

	reinit := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":3,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		map[string]string{
			"Authorization": "Bearer caller",
		})
	if reinit.Code != http.StatusOK || reinit.Header().Get("Mcp-Session-Id") == "" {
		t.Fatalf("re-initialize after 404 = %d sid=%q, want 200 with fresh session id", reinit.Code, reinit.Header().Get("Mcp-Session-Id"))
	}
}

func TestProtocolVersionHeaderValidation(t *testing.T) {
	t.Parallel()

	logBuf := &lockedBuffer{}
	logger := slog.New(slog.NewJSONHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	mcp := NewServer(registry.Definitions(), func(context.Context, string, map[string]any, string) (any, error) {
		return nil, nil
	}, logger, "eshu-mcp-test", "test", WithTransportAuth(EdgeAuthMiddleware("", logger)))
	mux := mcp.Handler(nil)

	// Missing header defaults to 2024-11-05 on both /mcp and /mcp/message.
	for _, path := range []string{"/mcp", "/mcp/message"} {
		rec := postStreamable(t, mux, path, `{"jsonrpc":"2.0","id":1,"method":"ping"}`,
			map[string]string{"Authorization": "Bearer secret-cred-do-not-log"})
		if rec.Code != http.StatusOK {
			t.Errorf("POST %s missing version header = %d, want 200", path, rec.Code)
		}
	}

	// Both supported versions are accepted.
	for _, ver := range []string{"2024-11-05", "2025-06-18"} {
		rec := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"ping"}`,
			map[string]string{
				"Authorization":        "Bearer secret-cred-do-not-log",
				"MCP-Protocol-Version": ver,
			})
		if rec.Code != http.StatusOK {
			t.Errorf("POST /mcp version %q = %d, want 200", ver, rec.Code)
		}
		if got := rec.Header().Get("MCP-Protocol-Version"); got != ver {
			t.Errorf("POST /mcp response MCP-Protocol-Version = %q, want %q", got, ver)
		}
	}

	// Unsupported versions are rejected with 400 Bad Request, structured error body,
	// and a sanitized WARN log without leaking credentials.
	for _, tc := range []struct {
		method string
		path   string
		header string
	}{
		{http.MethodPost, "/mcp", "2025-03-26"},
		{http.MethodPost, "/mcp/message", "1999-01-01"},
		{http.MethodDelete, "/mcp", "bogus\r\ninjected"},
		{http.MethodGet, "/mcp", "   "},
		{http.MethodGet, "/sse", "2099-01-01"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Authorization", "Bearer super-secret-token-xyz")
		req.Header.Set("MCP-Protocol-Version", tc.header)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s with MCP-Protocol-Version=%q: status = %d, want 400", tc.method, tc.path, tc.header, rec.Code)
		}
		var errBody map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("%s %s decode 400 body: %v (raw=%q)", tc.method, tc.path, err, rec.Body.String())
		}
		errObj := mustMap(t, errBody["error"])
		if errObj["code"] != float64(-32600) {
			t.Errorf("%s %s 400 error code = %v, want -32600", tc.method, tc.path, errObj["code"])
		}
	}

	logged := logBuf.String()
	if strings.Contains(logged, "super-secret-token-xyz") {
		t.Fatalf("credential leaked into protocol-version rejection log: %s", logged)
	}
	if strings.Contains(logged, `\r`) {
		t.Errorf("raw control char leaked into log: %s", logged)
	}
	warn := findLogEntry(t, logged, "unsupported MCP-Protocol-Version header")
	if warn["level"] != "WARN" {
		t.Errorf("protocol-version rejection log level = %v, want WARN", warn["level"])
	}
}

func TestStreamableHTTPSessionTTLAndCapacityBounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	core := &stubCore{t: t, status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions(),
		WithStreamableSessionTTL(10*time.Second),
		WithMaxStreamableSessions(2),
	)
	defer cleanup()
	mcp.streamableSessions.now = func() time.Time { return now }
	mux := mcp.Handler(nil)

	initSession := func() string {
		rec := postStreamable(t, mux, "/mcp",
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
			map[string]string{"Authorization": "Bearer k"})
		if rec.Code != http.StatusOK {
			t.Fatalf("initialize = %d, want 200", rec.Code)
		}
		return rec.Header().Get("Mcp-Session-Id")
	}

	s1 := initSession()
	now = now.Add(1 * time.Second)
	s2 := initSession()
	if got := mcp.StreamableSessionsActive(); got != 2 {
		t.Fatalf("active sessions = %d, want 2", got)
	}

	// Creating a 3rd session evicts oldest (s1) to enforce max capacity bound.
	now = now.Add(1 * time.Second)
	s3 := initSession()
	if got := mcp.StreamableSessionsActive(); got != 2 {
		t.Fatalf("active sessions after cap eviction = %d, want 2", got)
	}
	if rec := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		map[string]string{"Authorization": "Bearer k", "Mcp-Session-Id": s1}); rec.Code != http.StatusNotFound {
		t.Errorf("evicted session s1 status = %d, want 404", rec.Code)
	}
	if rec := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":3,"method":"ping"}`,
		map[string]string{"Authorization": "Bearer k", "Mcp-Session-Id": s2}); rec.Code != http.StatusOK {
		t.Errorf("live session s2 status = %d, want 200", rec.Code)
	}

	// Advancing past TTL expires remaining sessions.
	now = now.Add(15 * time.Second)
	if rec := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":4,"method":"ping"}`,
		map[string]string{"Authorization": "Bearer k", "Mcp-Session-Id": s3}); rec.Code != http.StatusNotFound {
		t.Errorf("expired session s3 status = %d, want 404", rec.Code)
	}
}

func TestToolsListOutputSchemaByProtocolVersion(t *testing.T) {
	t.Parallel()

	customSchema := map[string]any{
		"type":       "object",
		"properties": map[string]any{"custom_field": map[string]any{"type": "string"}},
	}
	customTools := []registry.ToolDefinition{
		{
			Name:        "regular_tool",
			Description: "Standard envelope tool",
			InputSchema: map[string]any{"type": "object"},
		},
		{
			Name:         "custom_output_tool",
			Description:  "Tool with explicit outputSchema",
			InputSchema:  map[string]any{"type": "object"},
			OutputSchema: customSchema,
		},
	}

	core := &stubCore{t: t, status: 200, body: `{}`}
	mcp, cleanup := testServer(core, customTools)
	defer cleanup()
	mux := mcp.Handler(nil)

	// 2024-11-05 (default / explicit) MUST NEVER emit outputSchema.
	rec2024 := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2024-11-05"})
	if rec2024.Code != http.StatusOK {
		t.Fatalf("2024-11-05 tools/list = %d, want 200", rec2024.Code)
	}
	if strings.Contains(rec2024.Body.String(), `"outputSchema"`) {
		t.Fatalf("2024-11-05 tools/list unexpectedly emitted outputSchema: %s", rec2024.Body.String())
	}

	// 2025-06-18 via session negotiation emits outputSchema for every tool without mutating caller slice.
	initRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		map[string]string{"Authorization": "Bearer k"})
	sid := initRec.Header().Get("Mcp-Session-Id")

	rec2025 := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		map[string]string{"Authorization": "Bearer k", "Mcp-Session-Id": sid})
	if rec2025.Code != http.StatusOK {
		t.Fatalf("2025-06-18 tools/list = %d, want 200", rec2025.Code)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rec2025.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode 2025-06-18 tools/list: %v", err)
	}
	tools := mustSlice(t, mustMap(t, decoded["result"])["tools"])
	if len(tools) != 2 {
		t.Fatalf("len(tools) = %d, want 2", len(tools))
	}

	regular := mustMap(t, tools[0])
	regSchema := mustMap(t, regular["outputSchema"])
	if regSchema["type"] != "object" {
		t.Errorf("regular_tool outputSchema.type = %v, want object", regSchema["type"])
	}
	regProps := mustMap(t, regSchema["properties"])
	for _, field := range []string{"data", "truth", "error"} {
		if _, ok := regProps[field]; !ok {
			t.Errorf("regular_tool outputSchema.properties missing %q: %v", field, regProps)
		}
	}

	custom := mustMap(t, tools[1])
	customOut := mustMap(t, custom["outputSchema"])
	customProps := mustMap(t, customOut["properties"])
	if _, ok := customProps["custom_field"]; !ok {
		t.Errorf("custom_output_tool lost declared outputSchema: %v", customOut)
	}
	if customTools[0].OutputSchema != nil {
		t.Fatal("tools/list mutated caller's ToolDefinition slice")
	}

	// Router surface on 2025-06-18 gives find_tool its candidates schema and call_tool the envelope schema.
	fullServer, fullCleanup := testServer(core, registry.Definitions(), WithToolSurface(router.SurfaceRouter))
	defer fullCleanup()
	routerRec := postStreamable(t, fullServer.Handler(nil), "/mcp",
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2025-06-18"})
	if routerRec.Code != http.StatusOK {
		t.Fatalf("router 2025-06-18 tools/list = %d, want 200", routerRec.Code)
	}
	var routerDecoded map[string]any
	if err := json.Unmarshal(routerRec.Body.Bytes(), &routerDecoded); err != nil {
		t.Fatalf("decode router tools/list: %v", err)
	}
	routerTools := mustSlice(t, mustMap(t, routerDecoded["result"])["tools"])
	findMap := mustMap(t, routerTools[0])
	findProps := mustMap(t, mustMap(t, findMap["outputSchema"])["properties"])
	if _, ok := findProps["candidates"]; !ok {
		t.Errorf("find_tool outputSchema missing candidates: %v", findProps)
	}
	callMap := mustMap(t, routerTools[1])
	callProps := mustMap(t, mustMap(t, callMap["outputSchema"])["properties"])
	if _, ok := callProps["data"]; !ok {
		t.Errorf("call_tool outputSchema missing envelope data: %v", callProps)
	}
	batchMap := mustMap(t, routerTools[2])
	batchProps := mustMap(t, mustMap(t, batchMap["outputSchema"])["properties"])
	if _, ok := batchProps["results"]; !ok {
		t.Errorf("batch_call_tools outputSchema missing results: %v", batchProps)
	}
}

func TestStreamableHTTPBodyCapReturns413(t *testing.T) {
	t.Parallel()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	mcp := NewServer(registry.Definitions(), func(context.Context, string, map[string]any, string) (any, error) {
		return nil, nil
	}, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithMaxMessageBytes(200))

	oversize := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_code","arguments":{"query":"` + strings.Repeat("x", 400) + `"}}}`
	rec := postStreamable(t, mcp.Handler(nil), "/mcp", oversize, map[string]string{
		"Authorization":        "Bearer k",
		"MCP-Protocol-Version": "2025-06-18",
	})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize POST /mcp status = %d, want 413", rec.Code)
	}
}
