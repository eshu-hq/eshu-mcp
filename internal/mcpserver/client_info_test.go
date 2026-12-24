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
	"unicode/utf8"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestSanitizeClientInfoValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "claude-code", "claude-code"},
		{"strips control and newlines", "claude\r\n\t\x1b[31mcode\x00", "claude[31mcode"},
		{"trims whitespace", "  cursor  ", "cursor"},
		{"empty", "\r\n\t", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := sanitizeClientInfoValue(tc.in); got != tc.want {
				t.Errorf("sanitizeClientInfoValue(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	// Oversize ASCII and multibyte UTF-8 strings cap to <= maxLoggedClientInfoBytes
	// and preserve valid UTF-8.
	longASCII := strings.Repeat("a", maxLoggedClientInfoBytes+50)
	gotASCII := sanitizeClientInfoValue(longASCII)
	if len(gotASCII) > maxLoggedClientInfoBytes || !strings.HasSuffix(gotASCII, "...") {
		t.Errorf("long ASCII sanitized = len %d (%q), want <= %d with ... suffix", len(gotASCII), gotASCII, maxLoggedClientInfoBytes)
	}

	longUTF8 := strings.Repeat("é", maxLoggedClientInfoBytes)
	gotUTF8 := sanitizeClientInfoValue(longUTF8)
	if len(gotUTF8) > maxLoggedClientInfoBytes || !utf8.ValidString(gotUTF8) {
		t.Errorf("long UTF-8 sanitized = len %d valid=%v, want <= %d valid UTF-8", len(gotUTF8), utf8.ValidString(gotUTF8), maxLoggedClientInfoBytes)
	}
}

func TestParseInitializeAndNegotiateResultShape(t *testing.T) {
	t.Parallel()

	knownClients := []string{
		"claude-code",
		"Claude Code",
		"claude-desktop",
		"cursor",
		"Cursor-VSCode",
		"codex",
		"openai-codex",
		"antigravity",
		"antigravity/1.2.3",
		"muse",
		"muse-cli",
	}
	for _, clientName := range knownClients {
		t.Run("known/"+clientName, func(t *testing.T) {
			t.Parallel()
			raw, err := json.Marshal(map[string]any{
				"protocolVersion": "2024-11-05",
				"clientInfo":      map[string]any{"name": clientName, "version": "1.0.0"},
			})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			parsed := parseInitializeParams(raw)
			if parsed.ClientInfo.Name != clientName {
				t.Errorf("ClientInfo.Name = %q, want %q", parsed.ClientInfo.Name, clientName)
			}
			if got := negotiateResultShape(parsed); got != resultshape.Structured {
				t.Errorf("negotiateResultShape(%q) = %q, want %q", clientName, got, resultshape.Structured)
			}
		})
	}

	unknownClients := []string{"", "legacy-mcp", "custom-script", "curl/8.0"}
	for _, clientName := range unknownClients {
		t.Run("unknown/"+clientName, func(t *testing.T) {
			t.Parallel()
			raw, err := json.Marshal(map[string]any{
				"protocolVersion": "2024-11-05",
				"clientInfo":      map[string]any{"name": clientName, "version": "0.1"},
			})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			parsed := parseInitializeParams(raw)
			if got := negotiateResultShape(parsed); got != resultshape.Dual {
				t.Errorf("negotiateResultShape(%q) = %q, want %q", clientName, got, resultshape.Dual)
			}
		})
	}

	t.Run("explicit_capability_opt_in_for_unknown_client", func(t *testing.T) {
		t.Parallel()
		for _, raw := range []json.RawMessage{
			json.RawMessage(`{"protocolVersion":"2024-11-05","clientInfo":{"name":"custom-harness","version":"2.0"},"capabilities":{"experimental":{"structuredContent":true}}}`),
			json.RawMessage(`{"protocolVersion":"2024-11-05","clientInfo":{"name":"custom-harness","version":"2.0"},"capabilities":{"structuredContent":true}}`),
			json.RawMessage(`{"protocolVersion":"2024-11-05","clientInfo":{"name":"custom-harness","version":"2.0"},"capabilities":{"experimental":{"resultShape":"structured"}}}`),
		} {
			parsed := parseInitializeParams(raw)
			if got := negotiateResultShape(parsed); got != resultshape.Structured {
				t.Errorf("negotiateResultShape(%s) = %q, want %q", raw, got, resultshape.Structured)
			}
		}
	})

	t.Run("explicit_capability_opt_out_for_known_client", func(t *testing.T) {
		t.Parallel()
		raw := json.RawMessage(`{"protocolVersion":"2024-11-05","clientInfo":{"name":"claude-code","version":"1.0"},"capabilities":{"experimental":{"structuredContent":false}}}`)
		parsed := parseInitializeParams(raw)
		if got := negotiateResultShape(parsed); got != resultshape.Dual {
			t.Errorf("negotiateResultShape(opt-out) = %q, want %q", got, resultshape.Dual)
		}
	})

	t.Run("malformed_clientInfo_preserves_protocolVersion_and_defaults_dual", func(t *testing.T) {
		t.Parallel()
		raw := json.RawMessage(`{"protocolVersion":"2024-11-05","clientInfo":{"name":123,"version":["bad"]}}`)
		parsed := parseInitializeParams(raw)
		if parsed.ProtocolVersion != "2024-11-05" {
			t.Errorf("ProtocolVersion = %q, want 2024-11-05", parsed.ProtocolVersion)
		}
		if got := negotiateResultShape(parsed); got != resultshape.Dual {
			t.Errorf("negotiateResultShape(malformed) = %q, want %q", got, resultshape.Dual)
		}
	})
}

func openSSESession(t *testing.T, mux http.Handler, sseURL, auth string) (string, *syncRecorder, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, sseURL, nil).WithContext(ctx)
	req.Header.Set("Authorization", auth)
	rec := &syncRecorder{ResponseRecorder: httptest.NewRecorder()}
	go func() {
		mux.ServeHTTP(rec, req)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec.mu.Lock()
		body := rec.Body.String()
		rec.mu.Unlock()
		for _, line := range strings.Split(body, "\n") {
			if value, ok := strings.CutPrefix(line, "data: "); ok {
				return value, rec, cancel
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	t.Fatalf("timed out waiting for SSE endpoint event")
	return "", nil, nil
}

func waitForSSEMessage(t *testing.T, rec *syncRecorder, wantID float64) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec.mu.Lock()
		body := rec.Body.String()
		rec.mu.Unlock()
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
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for SSE JSON-RPC response id=%v", wantID)
	return nil
}

func TestSSESessionClientInfoShapeNegotiationAndOverrides(t *testing.T) {
	t.Parallel()

	t.Run("known_client_negotiates_structured_single_copy", func(t *testing.T) {
		t.Parallel()
		core := &stubCore{t: t, status: 200, body: `{"data":{"count":7},"truth":null,"error":null}`}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()
		mux := mcp.Handler(nil)

		endpoint, rec, cancel := openSSESession(t, mux, "/sse", "Bearer k")
		defer cancel()

		// Initialize as claude-code.
		initReq := httptest.NewRequest(http.MethodPost, endpoint,
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"claude-code","version":"1.2.0"}}}`))
		initReq.Header.Set("Authorization", "Bearer k")
		initRec := httptest.NewRecorder()
		mux.ServeHTTP(initRec, initReq)
		if initRec.Code != http.StatusAccepted {
			t.Fatalf("initialize status = %d, want 202", initRec.Code)
		}
		_ = waitForSSEMessage(t, rec, 1)

		// Subsequent tools/call on the same session renders Structured (1 text block, no embedded resource).
		callReq := httptest.NewRequest(http.MethodPost, endpoint,
			strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`))
		callReq.Header.Set("Authorization", "Bearer k")
		callRec := httptest.NewRecorder()
		mux.ServeHTTP(callRec, callReq)
		if callRec.Code != http.StatusAccepted {
			t.Fatalf("tools/call status = %d, want 202", callRec.Code)
		}
		msg := waitForSSEMessage(t, rec, 2)
		result := mustMap(t, msg["result"])
		content := mustSlice(t, result["content"])
		if len(content) != 1 {
			t.Fatalf("negotiated structured content blocks = %d, want 1 (text only): %v", len(content), content)
		}
		if _, hasStructured := result["structuredContent"]; !hasStructured {
			t.Fatal("negotiated structured result missing structuredContent")
		}

		// Explicit ?shape=dual query override still wins over negotiated Structured.
		dualReq := httptest.NewRequest(http.MethodPost, endpoint+"&shape=dual",
			strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`))
		dualReq.Header.Set("Authorization", "Bearer k")
		dualRec := httptest.NewRecorder()
		mux.ServeHTTP(dualRec, dualReq)
		dualMsg := waitForSSEMessage(t, rec, 3)
		dualResult := mustMap(t, dualMsg["result"])
		dualContent := mustSlice(t, dualResult["content"])
		if len(dualContent) != 2 {
			t.Fatalf("?shape=dual override content blocks = %d, want 2 (text + resource)", len(dualContent))
		}
	})

	t.Run("explicit_server_WithResultShape_dual_overrides_clientInfo", func(t *testing.T) {
		t.Parallel()
		core := &stubCore{t: t, status: 200, body: `{"data":{"count":3},"truth":null,"error":null}`}
		mcp, cleanup := testServer(core, registry.Definitions(), WithResultShape(resultshape.Dual))
		defer cleanup()
		mux := mcp.Handler(nil)

		endpoint, rec, cancel := openSSESession(t, mux, "/sse", "Bearer k")
		defer cancel()

		initReq := httptest.NewRequest(http.MethodPost, endpoint,
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"cursor","version":"1.0"}}}`))
		initReq.Header.Set("Authorization", "Bearer k")
		mux.ServeHTTP(httptest.NewRecorder(), initReq)
		_ = waitForSSEMessage(t, rec, 1)

		callReq := httptest.NewRequest(http.MethodPost, endpoint,
			strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`))
		callReq.Header.Set("Authorization", "Bearer k")
		mux.ServeHTTP(httptest.NewRecorder(), callReq)
		msg := waitForSSEMessage(t, rec, 2)
		result := mustMap(t, msg["result"])
		content := mustSlice(t, result["content"])
		if len(content) != 2 {
			t.Fatalf("WithResultShape(Dual) content blocks = %d, want 2", len(content))
		}
	})

	t.Run("unknown_client_keeps_dual_and_resource_only_budget_fallback", func(t *testing.T) {
		t.Parallel()
		// Payload whose Dual two-copy size exceeds 1500 bytes while single resource copy fits.
		payload := `{"data":{"summary":"` + strings.Repeat("a", 850) + `"},"truth":null,"error":null}`
		coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, payload); err != nil {
				t.Errorf("write payload: %v", err)
			}
		}))
		defer coreSrv.Close()
		client, err := readcontract.NewClient(readcontract.DefaultConfig(coreSrv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
		dispatchFunc := func(ctx context.Context, name string, args map[string]any, authHeader string) (any, error) {
			opts := dispatch.Options{Timeout: 5 * time.Second, ResponseByteBudget: 1500}
			res, err := dispatch.Dispatch(ctx, client, name, args, authHeader, quiet, opts)
			if err != nil {
				return nil, err
			}
			return dispatch.RenderToolResult(name, res), nil
		}
		mcp := NewServer(registry.Definitions(), dispatchFunc, quiet, "eshu-mcp-test", "test",
			WithTransportAuth(EdgeAuthMiddleware("", quiet)))
		mux := mcp.Handler(nil)

		endpoint, rec, cancel := openSSESession(t, mux, "/sse", "Bearer k")
		defer cancel()

		initReq := httptest.NewRequest(http.MethodPost, endpoint,
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"legacy-client","version":"0.9"}}}`))
		initReq.Header.Set("Authorization", "Bearer k")
		mux.ServeHTTP(httptest.NewRecorder(), initReq)
		_ = waitForSSEMessage(t, rec, 1)

		callReq := httptest.NewRequest(http.MethodPost, endpoint,
			strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`))
		callReq.Header.Set("Authorization", "Bearer k")
		mux.ServeHTTP(httptest.NewRecorder(), callReq)
		msg := waitForSSEMessage(t, rec, 2)
		result := mustMap(t, msg["result"])
		content := mustSlice(t, result["content"])
		if len(content) != 2 {
			t.Fatalf("legacy client ResourceOnly fallback content blocks = %d, want 2 (text + resource)", len(content))
		}
		if _, hasStructured := result["structuredContent"]; hasStructured {
			t.Fatal("legacy client over-budget Dual result should drop structuredContent (ResourceOnly fallback)")
		}
	})
}

func TestInitializeLogsSanitizedClientInfo(t *testing.T) {
	t.Parallel()

	logBuf := &lockedBuffer{}
	logger := slog.New(slog.NewJSONHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	mcp := NewServer(registry.Definitions(), func(context.Context, string, map[string]any, string) (any, error) {
		return nil, nil
	}, logger, "eshu-mcp-test", "test", WithTransportAuth(EdgeAuthMiddleware("", logger)))

	evil := "claude-code\r\nINJECTED\x1b[31m" + strings.Repeat("x", 200)
	reqBody, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"clientInfo": map[string]any{
				"name":    evil,
				"version": "1.0\nforged",
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	status, _ := postMessage(t, mcp.Handler(nil), string(reqBody), "Bearer k")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	logged := logBuf.String()
	if !strings.Contains(logged, `"client_name"`) || !strings.Contains(logged, `"client_version"`) {
		t.Fatalf("expected sanitized client_name/client_version in log: %s", logged)
	}
	if strings.Contains(logged, `\r`) || strings.Contains(logged, `\u001b`) {
		t.Errorf("control characters leaked into log: %s", logged)
	}
	if strings.Contains(logged, strings.Repeat("x", 150)) {
		t.Errorf("oversize clientInfo was not bounded in log: %s", logged)
	}
}

func findLogEntry(t *testing.T, rawLogs, wantMsg string) map[string]any {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(rawLogs), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry["msg"] == wantMsg {
			return entry
		}
	}
	t.Fatalf("log entry with msg=%q not found in:\n%s", wantMsg, rawLogs)
	return nil
}

func TestInitializeLogsEffectiveNegotiatedShape(t *testing.T) {
	t.Parallel()

	const initBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"claude-code","version":"1.2.0"}}}`

	cases := []struct {
		name      string
		sseURL    string
		wantShape string
	}{
		{name: "standalone_post_logs_dual", sseURL: "", wantShape: "dual"},
		{name: "sse_session_logs_structured", sseURL: "/sse", wantShape: "structured"},
		{name: "sse_session_with_shape_dual_logs_dual", sseURL: "/sse?shape=dual", wantShape: "dual"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			logBuf := &lockedBuffer{}
			logger := slog.New(slog.NewJSONHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
			mcp := NewServer(registry.Definitions(), func(context.Context, string, map[string]any, string) (any, error) {
				return nil, nil
			}, logger, "eshu-mcp-test", "test", WithTransportAuth(EdgeAuthMiddleware("", logger)))
			mux := mcp.Handler(nil)

			if tc.sseURL == "" {
				status, _ := postMessage(t, mux, initBody, "Bearer k")
				if status != http.StatusOK {
					t.Fatalf("standalone initialize status = %d, want 200", status)
				}
			} else {
				endpoint, rec, cancel := openSSESession(t, mux, tc.sseURL, "Bearer k")
				defer cancel()
				req := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(initBody))
				req.Header.Set("Authorization", "Bearer k")
				postRec := httptest.NewRecorder()
				mux.ServeHTTP(postRec, req)
				if postRec.Code != http.StatusAccepted {
					t.Fatalf("SSE initialize status = %d, want 202", postRec.Code)
				}
				_ = waitForSSEMessage(t, rec, 1)
			}

			entry := findLogEntry(t, logBuf.String(), "mcp initialize")
			if got := entry["effective_shape"]; got != tc.wantShape {
				t.Errorf("logged effective_shape = %v, want %q (entry=%v)", got, tc.wantShape, entry)
			}
		})
	}
}

func TestPostMessageMaxBytesCapReturns413(t *testing.T) {
	t.Parallel()

	logBuf := &lockedBuffer{}
	logger := slog.New(slog.NewJSONHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	dispatched := 0
	mcp := NewServer(registry.Definitions(), func(context.Context, string, map[string]any, string) (any, error) {
		dispatched++
		return nil, nil
	}, logger, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", logger)),
		WithMaxMessageBytes(256))
	mux := mcp.Handler(nil)

	// Within cap succeeds.
	status, decoded := postMessage(t, mux, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, "Bearer k")
	if status != http.StatusOK || decoded["error"] != nil {
		t.Fatalf("within-cap POST = %d %v, want 200 ok", status, decoded)
	}

	// Over cap returns 413 Request Entity Too Large with JSON-RPC error and warn log.
	oversize := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"find_code","arguments":{"query":"` + strings.Repeat("z", 512) + `"}}}`
	req := httptest.NewRequest(http.MethodPost, "/mcp/message", strings.NewReader(oversize))
	req.Header.Set("Authorization", "Bearer k")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize POST status = %d, want 413: %s", rec.Code, rec.Body.String())
	}
	var errResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode 413 response: %v", err)
	}
	failure := mustMap(t, errResp["error"])
	if failure["code"] != float64(-32600) {
		t.Errorf("413 JSON-RPC error code = %v, want -32600", failure["code"])
	}
	if dispatched != 0 {
		t.Errorf("oversize request reached dispatcher (%d calls)", dispatched)
	}
	warn := findLogEntry(t, logBuf.String(), "mcp message body exceeds maximum size")
	if warn["level"] != "WARN" {
		t.Errorf("413 log level = %v, want WARN", warn["level"])
	}
	if warn["max_bytes"] != float64(256) {
		t.Errorf("413 log max_bytes = %v, want 256", warn["max_bytes"])
	}
}
