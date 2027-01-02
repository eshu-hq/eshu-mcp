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
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

// TestIssue191ServiceStory20250618AlwaysIncludesStructuredContent proves that
// MCP 2025-06-18 callers (which receive canonicalEnvelopeOutputSchema requiring
// structuredContent) always receive structuredContent on get_service_story for
// canonical workload:repository:<repo_id>:<name> payloads whose single copy fits
// in 64 KiB even when two copies exceed 64 KiB, as well as trimmed dossiers.
func TestIssue191ServiceStory20250618AlwaysIncludesStructuredContent(t *testing.T) {
	t.Parallel()

	newMux := func(t *testing.T, body string) http.Handler {
		t.Helper()
		coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, body); err != nil {
				t.Errorf("write payload: %v", err)
			}
		}))
		t.Cleanup(coreSrv.Close)
		client, err := readcontract.NewClient(readcontract.DefaultConfig(coreSrv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
		dispatchFunc := func(ctx context.Context, name string, args map[string]any, authHeader string) (any, error) {
			opts := dispatch.Options{Timeout: 5 * time.Second, ResponseByteBudget: 64 * 1024}
			res, err := dispatch.Dispatch(ctx, client, name, args, authHeader, quiet, opts)
			if err != nil {
				return nil, err
			}
			return dispatch.RenderToolResult(name, res), nil
		}
		srv := NewServer(registry.Definitions(), dispatchFunc, quiet, "eshu-mcp-test", "test",
			WithTransportAuth(EdgeAuthMiddleware("", quiet)))
		return srv.Handler(nil)
	}

	assertCanonicalStructured := func(t *testing.T, result map[string]any) {
		t.Helper()
		sc, ok := result["structuredContent"].(map[string]any)
		if !ok {
			t.Fatalf("result missing structuredContent (keys=%v)", result)
		}
		for _, key := range []string{"data", "truth", "error"} {
			if _, present := sc[key]; !present {
				t.Errorf("structuredContent missing canonical key %q", key)
			}
		}
	}

	// ~40 KiB payload: Dual two-copy (~80 KiB) exceeds 64 KiB, single copy fits.
	mediumPayload := `{"data":{"service_identity":{"service_id":"workload:repository:r1:api","service_name":"api"},"summary":"` +
		strings.Repeat("a", 40*1024) + `"},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`

	// ~90 KiB payload: triggers dossier trimming.
	rows := make([]any, 0, 120)
	for i := range 120 {
		rows = append(rows, map[string]any{"handle_id": "ep", "summary": strings.Repeat("b", 700), "idx": i})
	}
	largeBytes, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"service_identity": map[string]any{"service_id": "workload:repository:r1:api", "service_name": "api"},
			"api_surface":      map[string]any{"endpoints": rows},
		},
		"truth": map[string]any{"level": "derived", "freshness": map[string]any{"state": "fresh"}},
		"error": nil,
	})
	if err != nil {
		t.Fatalf("marshal large payload: %v", err)
	}

	for _, tc := range []struct {
		name    string
		body    string
		initReq string
	}{
		{
			name:    "sessionful_unknown_client_40kib",
			body:    mediumPayload,
			initReq: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"custom-mcp-client","version":"1.0"}}}`,
		},
		{
			name:    "sessionful_unknown_client_trimmed_90kib",
			body:    string(largeBytes),
			initReq: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"custom-mcp-client","version":"1.0"}}}`,
		},
		{
			name:    "sessionful_upgraded_empty_protocol_40kib",
			body:    mediumPayload,
			initReq: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"custom-mcp-client","version":"1.0"}}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, tc.body)
			initRec := postStreamable(t, mux, "/mcp", tc.initReq, map[string]string{"Authorization": "Bearer k"})
			if initRec.Code != http.StatusOK {
				t.Fatalf("initialize status = %d: %s", initRec.Code, initRec.Body.String())
			}
			sid := initRec.Header().Get("Mcp-Session-Id")
			callRec := postStreamable(t, mux, "/mcp",
				`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_service_story","arguments":{"service_id":"workload:repository:r1:api"}}}`,
				map[string]string{"Authorization": "Bearer k", "Mcp-Session-Id": sid, "MCP-Protocol-Version": "2025-06-18"},
			)
			if callRec.Code != http.StatusOK {
				t.Fatalf("tools/call status = %d: %s", callRec.Code, callRec.Body.String())
			}
			var rpcResp map[string]any
			if err := json.Unmarshal(callRec.Body.Bytes(), &rpcResp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			result := mustMap(t, rpcResp["result"])
			assertCanonicalStructured(t, result)
		})
	}

	t.Run("stateless_2025_06_18_40kib", func(t *testing.T) {
		t.Parallel()
		mux := newMux(t, mediumPayload)
		callRec := postStreamable(t, mux, "/mcp",
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_service_story","arguments":{"service_id":"workload:repository:r1:api"}}}`,
			map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2025-06-18"},
		)
		if callRec.Code != http.StatusOK {
			t.Fatalf("stateless tools/call status = %d: %s", callRec.Code, callRec.Body.String())
		}
		var rpcResp map[string]any
		if err := json.Unmarshal(callRec.Body.Bytes(), &rpcResp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		result := mustMap(t, rpcResp["result"])
		assertCanonicalStructured(t, result)
	})

	t.Run("standalone_http_message_2025_06_18_40kib", func(t *testing.T) {
		t.Parallel()
		mux := newMux(t, mediumPayload)
		callRec := postStreamable(t, mux, "/mcp/message",
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_service_story","arguments":{"service_id":"workload:repository:r1:api"}}}`,
			map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2025-06-18"},
		)
		if callRec.Code != http.StatusOK {
			t.Fatalf("standalone /mcp/message tools/call status = %d: %s", callRec.Code, callRec.Body.String())
		}
		var rpcResp map[string]any
		if err := json.Unmarshal(callRec.Body.Bytes(), &rpcResp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		result := mustMap(t, rpcResp["result"])
		assertCanonicalStructured(t, result)
	})

	t.Run("explicit_opt_out_on_2025_06_18_still_honors_dual", func(t *testing.T) {
		t.Parallel()
		parsed := parseInitializeParams(json.RawMessage(`{"protocolVersion":"2025-06-18","clientInfo":{"name":"custom-mcp-client","version":"1.0"},"capabilities":{"experimental":{"structuredContent":false}}}`))
		if got := negotiateResultShape(parsed); got != "dual" {
			t.Errorf("negotiateResultShape(explicit opt-out) = %q, want dual", got)
		}
	})

	smallPayload := `{"data":{"service_identity":{"service_id":"workload:repository:r1:api","service_name":"api"},"summary":"ok"},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`
	init2024Unknown := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"custom-mcp-client","version":"1.0"}}}`
	init2024OptOut := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"custom-mcp-client","version":"1.0"},"capabilities":{"experimental":{"structuredContent":false}}}}`
	callReqBody := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_service_story","arguments":{"service_id":"workload:repository:r1:api"}}}`

	t.Run("session_upgraded_from_2024_11_05_to_2025_06_18_uses_structured", func(t *testing.T) {
		t.Parallel()
		t.Run("streamable", func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, mediumPayload)
			initRec := postStreamable(t, mux, "/mcp", init2024Unknown, map[string]string{"Authorization": "Bearer k"})
			if initRec.Code != http.StatusOK {
				t.Fatalf("initialize status = %d: %s", initRec.Code, initRec.Body.String())
			}
			sid := initRec.Header().Get("Mcp-Session-Id")
			callRec := postStreamable(t, mux, "/mcp", callReqBody,
				map[string]string{"Authorization": "Bearer k", "Mcp-Session-Id": sid, "MCP-Protocol-Version": "2025-06-18"},
			)
			if callRec.Code != http.StatusOK {
				t.Fatalf("tools/call status = %d: %s", callRec.Code, callRec.Body.String())
			}
			var rpcResp map[string]any
			if err := json.Unmarshal(callRec.Body.Bytes(), &rpcResp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			result := mustMap(t, rpcResp["result"])
			assertCanonicalStructured(t, result)
			if got := len(mustSlice(t, result["content"])); got != 1 {
				t.Errorf("content blocks = %d, want 1 (Structured)", got)
			}
		})
		t.Run("sse", func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, mediumPayload)
			endpoint, rec, cancel := openSSESession(t, mux, "/sse", "Bearer k")
			defer cancel()

			initRec := postStreamable(t, mux, endpoint, init2024Unknown, map[string]string{"Authorization": "Bearer k"})
			if initRec.Code != http.StatusAccepted {
				t.Fatalf("initialize status = %d: %s", initRec.Code, initRec.Body.String())
			}
			_ = waitForSSEMessage(t, rec, 1)

			callRec := postStreamable(t, mux, endpoint, callReqBody,
				map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2025-06-18"},
			)
			if callRec.Code != http.StatusAccepted {
				t.Fatalf("tools/call status = %d: %s", callRec.Code, callRec.Body.String())
			}
			msg := waitForSSEMessage(t, rec, 2)
			result := mustMap(t, msg["result"])
			assertCanonicalStructured(t, result)
			if got := len(mustSlice(t, result["content"])); got != 1 {
				t.Errorf("content blocks = %d, want 1 (Structured)", got)
			}
		})
	})

	t.Run("session_upgraded_from_2024_11_05_with_explicit_opt_out_stays_dual", func(t *testing.T) {
		t.Parallel()
		t.Run("streamable", func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, smallPayload)
			initRec := postStreamable(t, mux, "/mcp", init2024OptOut, map[string]string{"Authorization": "Bearer k"})
			if initRec.Code != http.StatusOK {
				t.Fatalf("initialize status = %d: %s", initRec.Code, initRec.Body.String())
			}
			sid := initRec.Header().Get("Mcp-Session-Id")
			callRec := postStreamable(t, mux, "/mcp", callReqBody,
				map[string]string{"Authorization": "Bearer k", "Mcp-Session-Id": sid, "MCP-Protocol-Version": "2025-06-18"},
			)
			if callRec.Code != http.StatusOK {
				t.Fatalf("tools/call status = %d: %s", callRec.Code, callRec.Body.String())
			}
			var rpcResp map[string]any
			if err := json.Unmarshal(callRec.Body.Bytes(), &rpcResp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			result := mustMap(t, rpcResp["result"])
			if got := len(mustSlice(t, result["content"])); got != 2 {
				t.Errorf("content blocks = %d, want 2 (Dual)", got)
			}
		})
		t.Run("sse", func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, smallPayload)
			endpoint, rec, cancel := openSSESession(t, mux, "/sse", "Bearer k")
			defer cancel()

			initRec := postStreamable(t, mux, endpoint, init2024OptOut, map[string]string{"Authorization": "Bearer k"})
			if initRec.Code != http.StatusAccepted {
				t.Fatalf("initialize status = %d: %s", initRec.Code, initRec.Body.String())
			}
			_ = waitForSSEMessage(t, rec, 1)

			callRec := postStreamable(t, mux, endpoint, callReqBody,
				map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": "2025-06-18"},
			)
			if callRec.Code != http.StatusAccepted {
				t.Fatalf("tools/call status = %d: %s", callRec.Code, callRec.Body.String())
			}
			msg := waitForSSEMessage(t, rec, 2)
			result := mustMap(t, msg["result"])
			if got := len(mustSlice(t, result["content"])); got != 2 {
				t.Errorf("content blocks = %d, want 2 (Dual)", got)
			}
		})
	})
}
