// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

// TestFindChangeSurfaceTargetTypeDispatch verifies eshu-mcp#185 end-to-end
// through ResolveRoute and Dispatch: target_type is forwarded on the wire when
// supplied and omitted when absent.
func TestFindChangeSurfaceTargetTypeDispatch(t *testing.T) {
	t.Parallel()

	t.Run("forwards_target_type_on_wire", func(t *testing.T) {
		t.Parallel()

		var captured map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/v0/impact/change-surface" {
				t.Errorf("request = %s %s, want POST /api/v0/impact/change-surface", r.Method, r.URL.Path)
			}
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read request body: %v", err)
			}
			if err := json.Unmarshal(raw, &captured); err != nil {
				t.Errorf("unmarshal request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/eshu.envelope+json")
			if _, err := w.Write([]byte(`{"data":{"target":{"id":"repo:payments","name":"payments"}},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`)); err != nil {
				t.Errorf("write mock response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}
		_, err = Dispatch(context.Background(), client, "find_change_surface", map[string]any{
			"target":      "payments",
			"target_type": "repository",
		}, "", nil, Options{ResponseByteBudget: 1 << 20})
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if captured["target"] != "payments" {
			t.Errorf("wire target = %#v, want %q", captured["target"], "payments")
		}
		if captured["target_type"] != "repository" {
			t.Errorf("wire target_type = %#v, want %q", captured["target_type"], "repository")
		}
	})

	t.Run("omits_target_type_when_absent", func(t *testing.T) {
		t.Parallel()

		var captured map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read request body: %v", err)
			}
			if err := json.Unmarshal(raw, &captured); err != nil {
				t.Errorf("unmarshal request body: %v", err)
			}
			w.Header().Set("Content-Type", "application/eshu.envelope+json")
			if _, err := w.Write([]byte(`{"data":{"target":{"id":"workload:payments","name":"payments"}},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`)); err != nil {
				t.Errorf("write mock response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}
		_, err = Dispatch(context.Background(), client, "find_change_surface", map[string]any{
			"target": "payments",
		}, "", nil, Options{ResponseByteBudget: 1 << 20})
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if captured["target"] != "payments" {
			t.Errorf("wire target = %#v, want %q", captured["target"], "payments")
		}
		if _, exists := captured["target_type"]; exists {
			t.Errorf("wire body unexpectedly contains target_type: %#v", captured)
		}
	})
}
