// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestWireServerServesLiveEstateContextAndPromptsWithAuth(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	seenPaths := map[string]string{}
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenPaths[r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v0/index-status":
			if _, err := io.WriteString(w, `{"data":{"repository_count":11},"truth":null,"error":null}`); err != nil {
				t.Errorf("write index-status: %v", err)
			}
		case "/api/v0/status/collector-readiness":
			if _, err := io.WriteString(w, `{"data":{"readiness":[{"collector_kind":"git","promotion_state":"implemented","observation_count":2}]},"truth":null,"error":null}`); err != nil {
				t.Errorf("write collector-readiness: %v", err)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer coreSrv.Close()

	getenv := e2eEnvGetter(map[string]string{
		"ESHU_API_KEY": "wired-shared-key",
	})
	_, server, extra, cleanup, err := wireServer([]string{"--core-base-url", coreSrv.URL}, getenv, quietLogger())
	if err != nil {
		t.Fatalf("wireServer() error = %v", err)
	}
	t.Cleanup(cleanup)
	mux := server.Handler(extra)

	// Headerless resources/read and prompts/get are refused with 401.
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"prompts/get","params":{"name":"devsecops-posture"}}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/mcp/message", strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("headerless %s status = %d, want 401", body, rec.Code)
		}
	}

	// Authenticated resources/read reaches core with the caller credential.
	req := httptest.NewRequest(http.MethodPost, "/mcp/message",
		strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`))
	req.Header.Set("Authorization", "Bearer wired-shared-key")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated resources/read status = %d, want 200", rec.Code)
	}
	var rpcResp struct {
		Result struct {
			Contents []struct {
				Text string `json:"text"`
			} `json:"contents"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rpcResp); err != nil {
		t.Fatalf("decode resources/read: %v", err)
	}
	if len(rpcResp.Result.Contents) != 1 {
		t.Fatalf("contents len = %d, want 1", len(rpcResp.Result.Contents))
	}
	var snap map[string]any
	if err := json.Unmarshal([]byte(rpcResp.Result.Contents[0].Text), &snap); err != nil {
		t.Fatalf("decode estate snapshot: %v", err)
	}
	if snap["indexed_repositories"] != float64(11) || snap["capability_readiness"] != "ready" {
		t.Fatalf("estate snapshot = %#v, want indexed_repositories=11 ready", snap)
	}

	mu.Lock()
	defer mu.Unlock()
	if seenPaths["/api/v0/index-status"] != "Bearer wired-shared-key" {
		t.Errorf("index-status auth = %q, want Bearer wired-shared-key", seenPaths["/api/v0/index-status"])
	}
	if seenPaths["/api/v0/status/collector-readiness"] != "Bearer wired-shared-key" {
		t.Errorf("collector-readiness auth = %q, want Bearer wired-shared-key", seenPaths["/api/v0/status/collector-readiness"])
	}
}
