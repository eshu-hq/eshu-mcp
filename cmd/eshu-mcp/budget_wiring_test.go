// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
)

// TestWireServerResponseByteBudgetWiring proves ESHU_MCP_RESPONSE_BYTE_BUDGET
// is wired end-to-end through wireServer into both the MCP server budget guard
// and the readcontract core client ceiling (eshu-hq/eshu-mcp#135).
func TestWireServerResponseByteBudgetWiring(t *testing.T) {
	payload := `{"data":{"items":[{"id":"1","blob":"` + strings.Repeat("a", 80*1024) + `"}]},"truth":{"status":"OBSERVED"}}`
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(payload)); err != nil {
			t.Errorf("core stub write failed: %v", err)
		}
	}))
	defer core.Close()

	call := func(t *testing.T, budgetEnv string) (int, map[string]any) {
		t.Helper()
		env := map[string]string{
			"ESHU_API_KEY":                 "deploy-key",
			"ESHU_MCP_TOOL_SURFACE":        "full",
			dispatch.ResponseByteBudgetEnv: budgetEnv,
		}
		_, server, extra, cleanup, err := wireServer(
			[]string{"--core-base-url", core.URL},
			func(k string) string { return env[k] },
			quietLogger(),
		)
		if err != nil {
			t.Fatalf("wireServer(budget=%q) error = %v", budgetEnv, err)
		}
		t.Cleanup(cleanup)
		mux := server.Handler(extra)
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_capability_catalog","arguments":{}}}`
		req := httptest.NewRequest(http.MethodPost, "/mcp/message", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer deploy-key")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var decoded map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("unmarshal response (status=%d): %v (body=%s)", rec.Code, err, rec.Body.String())
		}
		return rec.Code, decoded
	}

	// Default budget (64 KiB) rejects the ~80 KiB response with mcp_response_over_budget.
	code, resp := call(t, "")
	if code != http.StatusOK {
		t.Fatalf("default budget HTTP status = %d, want 200", code)
	}
	rawDefault, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal default response: %v", err)
	}
	if !strings.Contains(string(rawDefault), "mcp_response_over_budget") {
		t.Fatalf("default budget response did not report mcp_response_over_budget: %s", rawDefault)
	}

	// Explicit override raises both server and readcontract budgets so the ~80 KiB payload succeeds.
	code, resp = call(t, "131072")
	if code != http.StatusOK {
		t.Fatalf("131072 budget HTTP status = %d, want 200", code)
	}
	rawRaised, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal 131072 response: %v", err)
	}
	if strings.Contains(string(rawRaised), "mcp_response_over_budget") {
		t.Fatalf("131072 budget response unexpectedly hit mcp_response_over_budget: %s", rawRaised)
	}
}
