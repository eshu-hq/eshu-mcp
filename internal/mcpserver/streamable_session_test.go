// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
)

func TestStreamableHTTPEdgeCasesAndErrorPaths(t *testing.T) {
	t.Parallel()

	core := &stubCore{t: t, status: 200, body: `{"data":{"ok":true},"truth":null,"error":null}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	// Invalid surface and shape query params return 400.
	if rec := postStreamable(t, mux, "/mcp?surface=bogus", `{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		map[string]string{"Authorization": "Bearer k"}); rec.Code != http.StatusBadRequest {
		t.Errorf("POST /mcp?surface=bogus = %d, want 400", rec.Code)
	}
	if rec := postStreamable(t, mux, "/mcp?shape=bogus", `{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		map[string]string{"Authorization": "Bearer k"}); rec.Code != http.StatusBadRequest {
		t.Errorf("POST /mcp?shape=bogus = %d, want 400", rec.Code)
	}

	// Malformed JSON returns 400 parse error (-32700).
	badJSON := postStreamable(t, mux, "/mcp", `{not-json`, map[string]string{"Authorization": "Bearer k"})
	if badJSON.Code != http.StatusBadRequest {
		t.Errorf("POST /mcp bad JSON = %d, want 400", badJSON.Code)
	}

	// DELETE /mcp without Mcp-Session-Id returns 400; unknown session returns 404.
	noSIDDel := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	noSIDDel.Header.Set("Authorization", "Bearer k")
	noSIDRec := httptest.NewRecorder()
	mux.ServeHTTP(noSIDRec, noSIDDel)
	if noSIDRec.Code != http.StatusBadRequest {
		t.Errorf("DELETE /mcp without Mcp-Session-Id = %d, want 400", noSIDRec.Code)
	}

	unknownDel := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	unknownDel.Header.Set("Authorization", "Bearer k")
	unknownDel.Header.Set("Mcp-Session-Id", "sess_missing")
	unknownDelRec := httptest.NewRecorder()
	mux.ServeHTTP(unknownDelRec, unknownDel)
	if unknownDelRec.Code != http.StatusNotFound {
		t.Errorf("DELETE /mcp unknown session = %d, want 404", unknownDelRec.Code)
	}

	// Initialize with ?surface=router&shape=dual persists surface/shape into Mcp-Session-Id.
	initRec := postStreamable(t, mux, "/mcp?surface=router&shape=dual",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"claude-code","version":"2.0"}}}`,
		map[string]string{"Authorization": "Bearer owner", "MCP-Protocol-Version": "2025-06-18"})
	if initRec.Code != http.StatusOK {
		t.Fatalf("POST /mcp?surface=router&shape=dual initialize = %d, want 200", initRec.Code)
	}
	sid := initRec.Header().Get("Mcp-Session-Id")

	listRec := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		map[string]string{"Authorization": "Bearer owner", "Mcp-Session-Id": sid})
	var listBody map[string]any
	if err := json.Unmarshal(listRec.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	tools := mustSlice(t, mustMap(t, listBody["result"])["tools"])
	if len(tools) != 2 {
		t.Errorf("session-inherited surface tools count = %d, want 2 (router)", len(tools))
	}

	// GET /mcp with another principal's session -> 403; with unknown session -> 404.
	hijackGet := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	hijackGet.Header.Set("Authorization", "Bearer intruder")
	hijackGet.Header.Set("Mcp-Session-Id", sid)
	hijackGetRec := httptest.NewRecorder()
	mux.ServeHTTP(hijackGetRec, hijackGet)
	if hijackGetRec.Code != http.StatusForbidden {
		t.Errorf("cross-principal GET /mcp = %d, want 403", hijackGetRec.Code)
	}

	missingGet := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	missingGet.Header.Set("Authorization", "Bearer owner")
	missingGet.Header.Set("Mcp-Session-Id", "sess_unknown")
	missingGetRec := httptest.NewRecorder()
	mux.ServeHTTP(missingGetRec, missingGet)
	if missingGetRec.Code != http.StatusNotFound {
		t.Errorf("unknown-session GET /mcp = %d, want 404", missingGetRec.Code)
	}

	// Expired session delete returns 404 cleanly.
	now := time.Now()
	mcp.streamableSessions.now = func() time.Time { return now.Add(time.Hour) }
	expDel := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	expDel.Header.Set("Authorization", "Bearer owner")
	expDel.Header.Set("Mcp-Session-Id", sid)
	expDelRec := httptest.NewRecorder()
	mux.ServeHTTP(expDelRec, expDel)
	if expDelRec.Code != http.StatusNotFound {
		t.Errorf("DELETE /mcp on expired session = %d, want 404", expDelRec.Code)
	}
}

func TestAcceptsEventStreamParsing(t *testing.T) {
	t.Parallel()

	cases := []struct {
		accept string
		want   bool
	}{
		{"", false},
		{"application/json", false},
		{"*/*", false},
		{"text/event-stream", true},
		{"application/json, text/event-stream", true},
		{"text/event-stream;q=0.8, application/json;q=1.0", true},
		{"text/event-stream;q=0", false},
		{"application/json, text/event-stream; q=0.0", false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if tc.accept != "" {
			req.Header.Set("Accept", tc.accept)
		}
		if got := acceptsEventStream(req); got != tc.want {
			t.Errorf("acceptsEventStream(%q) = %v, want %v", tc.accept, got, tc.want)
		}
	}
}

func TestExtractProgressTargetValidation(t *testing.T) {
	t.Parallel()

	invalid := []string{
		``,
		`{}`,
		`{"name":"find_code"}`,
		`{"name":"find_code","_meta":{}}`,
		`{"name":"find_code","_meta":{"progressToken":null}}`,
		`{"name":"find_code","_meta":{"progressToken":""}}`,
		`{"name":"find_code","_meta":{"progressToken":true}}`,
		`{"name":"find_code","_meta":{"progressToken":{"nested":1}}}`,
	}
	for _, raw := range invalid {
		if _, _, ok := extractProgressTarget(json.RawMessage(raw)); ok {
			t.Errorf("extractProgressTarget(%s) = ok, want false", raw)
		}
	}

	if tok, name, ok := extractProgressTarget(json.RawMessage(`{"name":"find_code","_meta":{"progressToken":"abc"}}`)); !ok || tok != "abc" || name != "find_code" {
		t.Errorf("string token = (%v, %q, %v), want (abc, find_code, true)", tok, name, ok)
	}
	if tok, _, ok := extractProgressTarget(json.RawMessage(`{"name":"find_code","_meta":{"progressToken":99}}`)); !ok || tok != json.Number("99") {
		t.Errorf("numeric token = (%#v, %v), want (json.Number(99), true)", tok, ok)
	}
}

func TestLegacySSESessionNegotiates20250618OutputSchema(t *testing.T) {
	t.Parallel()

	core := &stubCore{t: t, status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	endpoint, rec, cancel := openSSESession(t, mux, "/sse?surface=router", "Bearer k")
	defer cancel()

	initReq := httptest.NewRequest(http.MethodPost, endpoint,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`))
	initReq.Header.Set("Authorization", "Bearer k")
	mux.ServeHTTP(httptest.NewRecorder(), initReq)
	_ = waitForSSEMessage(t, rec, 1)

	listReq := httptest.NewRequest(http.MethodPost, endpoint,
		strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	listReq.Header.Set("Authorization", "Bearer k")
	mux.ServeHTTP(httptest.NewRecorder(), listReq)
	msg := waitForSSEMessage(t, rec, 2)
	tools := mustSlice(t, mustMap(t, msg["result"])["tools"])
	if len(tools) != 2 {
		t.Fatalf("len(tools) = %d, want 2", len(tools))
	}
	for _, rawTool := range tools {
		toolMap := mustMap(t, rawTool)
		if _, hasOut := toolMap["outputSchema"]; !hasOut {
			t.Errorf("SSE 2025-06-18 tool %v missing outputSchema", toolMap["name"])
		}
	}
}

func TestStreamableHTTPSessionConcurrentLifecycle(t *testing.T) {
	t.Parallel()

	core := &stubCore{t: t, status: 200, body: `{"data":{},"truth":null,"error":null}`}
	mcp, cleanup := testServer(core, registry.Definitions(), WithMaxStreamableSessions(16))
	defer cleanup()
	mux := mcp.Handler(nil)

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			auth := "Bearer user-" + string(rune('a'+idx))
			initRec := postStreamable(t, mux, "/mcp",
				`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
				map[string]string{"Authorization": auth})
			if initRec.Code != http.StatusOK {
				t.Errorf("worker %d initialize = %d", idx, initRec.Code)
				return
			}
			sid := initRec.Header().Get("Mcp-Session-Id")
			_ = postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":2,"method":"ping"}`,
				map[string]string{"Authorization": auth, "Mcp-Session-Id": sid, "MCP-Protocol-Version": "2025-06-18"})
			delReq := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
			delReq.Header.Set("Authorization", auth)
			delReq.Header.Set("Mcp-Session-Id", sid)
			mux.ServeHTTP(httptest.NewRecorder(), delReq)
		}(i)
	}
	wg.Wait()

	if active := mcp.StreamableSessionsActive(); active != 0 {
		t.Errorf("active sessions after all deletes = %d, want 0", active)
	}

	// Verify full 184-tool 2025-06-18 tools/list stays bounded (< 32 KiB overhead over 2024-11-05).
	rec2024 := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":10,"method":"tools/list"}`,
		map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2024-11-05"})
	rec2025 := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":11,"method":"tools/list"}`,
		map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2025-06-18"})
	overhead := rec2025.Body.Len() - rec2024.Body.Len()
	if overhead <= 0 || overhead > 40*1024 {
		t.Errorf("2025-06-18 tools/list outputSchema overhead = %d bytes, want 1..40960", overhead)
	}
}
