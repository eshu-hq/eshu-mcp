// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/mcpserver"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestBuildServerWiresReadinessAndBatchCallTools(t *testing.T) {
	t.Parallel()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", readcontract.EnvelopeMIME)
		switch r.URL.Path {
		case "/api/v0/status/collector-readiness":
			if r.Header.Get("Accept") != readcontract.EnvelopeMIME {
				t.Errorf("collector-readiness Accept = %q, want %q", r.Header.Get("Accept"), readcontract.EnvelopeMIME)
			}
			if r.Header.Get("Authorization") != "Bearer deploy-key" {
				t.Errorf("collector-readiness Authorization = %q, want Bearer deploy-key", r.Header.Get("Authorization"))
			}
			if _, err := w.Write([]byte(`{"data":{"readiness":[{"collector_kind":"git","promotion_state":"implemented","observation_count":15},{"collector_kind":"kubernetes_live","promotion_state":"disabled","observation_count":0}]},"truth":null,"error":null}`)); err != nil {
				return
			}
		case "/api/v0/index-status":
			if _, err := w.Write([]byte(`{"data":{"repository_count":4},"truth":null,"error":null}`)); err != nil {
				return
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer coreSrv.Close()

	client, err := readcontract.NewClient(readcontract.DefaultConfig(coreSrv.URL, ""))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	server, extra, _ := buildServer(quietLogger(), client, coreSrv.URL,
		"deploy-key", mcpserver.DiscoveryConfig{}, true, router.SurfaceCoreRouter, resultshape.Mode(""), "")
	mux := server.Handler(extra)

	// find_tool exact lookup proves live readiness wiring through buildServer.
	findReq := httptest.NewRequest(http.MethodPost, "/mcp/message",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_tool","arguments":{"name":"find_code"}}}`))
	findReq.Header.Set("Authorization", "Bearer deploy-key")
	findRec := httptest.NewRecorder()
	mux.ServeHTTP(findRec, findReq)
	if findRec.Code != http.StatusOK {
		t.Fatalf("find_tool HTTP status = %d, want 200", findRec.Code)
	}
	var findDecoded map[string]any
	if err := json.Unmarshal(findRec.Body.Bytes(), &findDecoded); err != nil {
		t.Fatalf("decode find_tool: %v", err)
	}
	cands := findCandidates(t, findDecoded)
	first, ok := cands[0].(map[string]any)
	if !ok {
		t.Fatalf("candidate[0] = %T, want map", cands[0])
	}
	if first["collector_readiness"] != "live" {
		t.Errorf("find_code collector_readiness = %v, want live", first["collector_readiness"])
	}

	// batch_call_tools runs end-to-end through buildServer.
	batchReq := httptest.NewRequest(http.MethodPost, "/mcp/message",
		strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"batch_call_tools","arguments":{"calls":[{"name":"get_index_status"}]}}}`))
	batchReq.Header.Set("Authorization", "Bearer deploy-key")
	batchRec := httptest.NewRecorder()
	mux.ServeHTTP(batchRec, batchReq)
	if batchRec.Code != http.StatusOK {
		t.Fatalf("batch_call_tools HTTP status = %d, want 200", batchRec.Code)
	}
	var batchDecoded map[string]any
	if err := json.Unmarshal(batchRec.Body.Bytes(), &batchDecoded); err != nil {
		t.Fatalf("decode batch_call_tools: %v", err)
	}
	result, ok := batchDecoded["result"].(map[string]any)
	if !ok || result["isError"] == true {
		t.Fatalf("batch_call_tools result = %v, want success", batchDecoded)
	}
	structured, ok := result["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("structuredContent = %T, want map", result["structuredContent"])
	}
	results, ok := structured["results"].([]any)
	if !ok || len(results) != 1 {
		t.Fatalf("results = %v, want 1 item", structured["results"])
	}
	item0, ok := results[0].(map[string]any)
	if !ok || item0["isError"] == true {
		t.Fatalf("item0 = %v, want success", results[0])
	}
}
