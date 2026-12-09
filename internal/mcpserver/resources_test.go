// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
)

func mustString(t *testing.T, value any) string {
	t.Helper()
	typed, ok := value.(string)
	if !ok {
		t.Fatalf("decoded value = %T, want string", value)
	}
	return typed
}

func mustBool(t *testing.T, value any) bool {
	t.Helper()
	typed, ok := value.(bool)
	if !ok {
		t.Fatalf("decoded value = %T, want bool", value)
	}
	return typed
}

func firstResourceText(t *testing.T, decoded map[string]any) (map[string]any, string) {
	t.Helper()
	result := mustMap(t, decoded["result"])
	contents := mustSlice(t, result["contents"])
	if len(contents) != 1 {
		t.Fatalf("len(contents) = %d, want 1", len(contents))
	}
	entry := mustMap(t, contents[0])
	return entry, mustString(t, entry["text"])
}

type stubEstateProvider struct {
	mu       sync.Mutex
	calls    int
	seenAuth []string
	fn       func(ctx context.Context, authHeader string) (EstateContextSnapshot, error)
}

func (p *stubEstateProvider) EstateContext(ctx context.Context, authHeader string) (EstateContextSnapshot, error) {
	p.mu.Lock()
	p.calls++
	p.seenAuth = append(p.seenAuth, authHeader)
	fn := p.fn
	p.mu.Unlock()
	return fn(ctx, authHeader)
}

func (p *stubEstateProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func intPtr(v int) *int { return &v }

func TestInitializeAdvertisesResourcesAndPromptsCapabilities(t *testing.T) {
	t.Parallel()

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()

	status, decoded := postMessage(t, mcp.Handler(nil),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		"Bearer test-token")
	if status != http.StatusOK {
		t.Fatalf("initialize status = %d, want 200", status)
	}
	result := mustMap(t, decoded["result"])
	caps := mustMap(t, result["capabilities"])

	resourcesCap := mustMap(t, caps["resources"])
	if mustBool(t, resourcesCap["subscribe"]) {
		t.Errorf("capabilities.resources.subscribe = true, want false")
	}
	if mustBool(t, resourcesCap["listChanged"]) {
		t.Errorf("capabilities.resources.listChanged = true, want false")
	}

	promptsCap := mustMap(t, caps["prompts"])
	if mustBool(t, promptsCap["listChanged"]) {
		t.Errorf("capabilities.prompts.listChanged = true, want false")
	}
}

func TestResourcesListReturnsBoundedReadOnlyResources(t *testing.T) {
	t.Parallel()

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()

	status, decoded := postMessage(t, mcp.Handler(nil),
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		"Bearer test-token")
	if status != http.StatusOK {
		t.Fatalf("resources/list status = %d, want 200", status)
	}
	result := mustMap(t, decoded["result"])
	resources := mustSlice(t, result["resources"])
	if len(resources) != 2 {
		t.Fatalf("len(resources) = %d, want 2", len(resources))
	}

	byURI := map[string]map[string]any{}
	for _, item := range resources {
		res := mustMap(t, item)
		byURI[mustString(t, res["uri"])] = res
	}
	if got := byURI[EstateContextResourceURI]["mimeType"]; got != "application/json" {
		t.Errorf("estate context mimeType = %#v, want application/json", got)
	}
	if got := byURI[PaginationContractResourceURI]["mimeType"]; got != "text/markdown" {
		t.Errorf("pagination contract mimeType = %#v, want text/markdown", got)
	}
}

func TestResourcesReadPaginationContract(t *testing.T) {
	t.Parallel()

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()

	status, decoded := postMessage(t, mcp.Handler(nil),
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"eshu://contracts/pagination"}}`,
		"Bearer test-token")
	if status != http.StatusOK {
		t.Fatalf("resources/read status = %d, want 200", status)
	}
	entry, text := firstResourceText(t, decoded)
	if entry["uri"] != PaginationContractResourceURI {
		t.Errorf("uri = %#v, want %q", entry["uri"], PaginationContractResourceURI)
	}
	if len(text) == 0 || len(text) >= maxResourceBytes {
		t.Fatalf("pagination contract length = %d bytes, want 1..%d (< 2 KiB)", len(text), maxResourceBytes-1)
	}

	requiredTokens := []string{
		"mode",
		"returned",
		"limit",
		"total_count",
		"total_count_accuracy",
		"total_pages",
		"current_page",
		"has_more",
		"next_args",
		"suggested_rollup_tool",
		"total_pages > 10",
		"truth.level",
		"truth.truncated",
		"truth.omissions",
		"data.missing_evidence",
	}
	for _, token := range requiredTokens {
		if !strings.Contains(text, token) {
			t.Errorf("pagination contract missing %q", token)
		}
	}
	if strings.Contains(text, "truth.missing_evidence") {
		t.Errorf("pagination contract must not reference truth.missing_evidence; missing_evidence lives under data")
	}
}

func TestResourcesReadEstateContextLiveAndCachedTTL(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	provider := &stubEstateProvider{
		fn: func(_ context.Context, _ string) (EstateContextSnapshot, error) {
			return EstateContextSnapshot{
				IndexedRepositories: intPtr(42),
				ObservedCollectors:  []string{"aws", "git", "github"},
				DisabledCollectors:  []string{"jira"},
				CapabilityReadiness: "ready",
			}, nil
		},
	}

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions(), WithEstateContextProvider(provider))
	defer cleanup()
	mcp.estateCache.now = func() time.Time { return now }

	readOnce := func(id int) string {
		status, decoded := postMessage(t, mcp.Handler(nil),
			fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`, id),
			"Bearer secret-token-alpha")
		if status != http.StatusOK {
			t.Fatalf("resources/read status = %d, want 200", status)
		}
		entry, text := firstResourceText(t, decoded)
		if entry["mimeType"] != "application/json" {
			t.Fatalf("mimeType = %#v, want application/json", entry["mimeType"])
		}
		return text
	}

	first := readOnce(1)
	if len(first) >= maxResourceBytes {
		t.Fatalf("estate context length = %d bytes, want < %d", len(first), maxResourceBytes)
	}
	if strings.Contains(first, "secret-token-alpha") {
		t.Fatal("estate context leaked raw bearer token")
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(first), &payload); err != nil {
		t.Fatalf("estate context invalid JSON: %v", err)
	}
	if payload["indexed_repositories"] != float64(42) {
		t.Errorf("indexed_repositories = %#v, want 42", payload["indexed_repositories"])
	}
	if payload["capability_readiness"] != "ready" {
		t.Errorf("capability_readiness = %#v, want ready", payload["capability_readiness"])
	}

	// Second call within 60s TTL hits the cache.
	now = now.Add(30 * time.Second)
	second := readOnce(2)
	if second != first {
		t.Errorf("cached response changed within TTL")
	}
	if got := provider.callCount(); got != 1 {
		t.Fatalf("provider calls within TTL = %d, want 1", got)
	}

	// Call after 60s TTL refreshes from upstream.
	now = now.Add(31 * time.Second)
	_ = readOnce(3)
	if got := provider.callCount(); got != 2 {
		t.Fatalf("provider calls after TTL expiry = %d, want 2", got)
	}
}

func TestResourcesReadEstateContextCrossTenantCacheIsolation(t *testing.T) {
	t.Parallel()

	provider := &stubEstateProvider{
		fn: func(_ context.Context, authHeader string) (EstateContextSnapshot, error) {
			if strings.Contains(authHeader, "tenant-a") {
				return EstateContextSnapshot{
					IndexedRepositories: intPtr(7),
					ObservedCollectors:  []string{"git"},
					DisabledCollectors:  []string{"aws"},
					CapabilityReadiness: "ready",
				}, nil
			}
			return EstateContextSnapshot{
				IndexedRepositories: intPtr(99),
				ObservedCollectors:  []string{"aws", "git"},
				DisabledCollectors:  []string{},
				CapabilityReadiness: "ready",
			}, nil
		},
	}

	for _, tc := range []struct {
		name string
		auth func(http.Handler) http.Handler
	}{
		{"edge_auth", EdgeAuthMiddleware("", slog.New(slog.NewTextHandler(io.Discard, nil)))},
		{"unauthenticated_escape_hatch", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
			srv := NewServer(registry.Definitions(), nil, quiet, "eshu-mcp-test", "test",
				WithTransportAuth(tc.auth),
				WithEstateContextProvider(provider))
			mux := srv.Handler(nil)

			readFor := func(token string) map[string]any {
				status, decoded := postMessage(t, mux,
					`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`,
					token)
				if status != http.StatusOK {
					t.Fatalf("status = %d, want 200", status)
				}
				_, text := firstResourceText(t, decoded)
				var out map[string]any
				if err := json.Unmarshal([]byte(text), &out); err != nil {
					t.Fatalf("unmarshal estate context: %v", err)
				}
				return out
			}

			a := readFor("Bearer tenant-a-token")
			b := readFor("Bearer tenant-b-token")
			if a["indexed_repositories"] != float64(7) {
				t.Errorf("tenant A indexed_repositories = %#v, want 7", a["indexed_repositories"])
			}
			if b["indexed_repositories"] != float64(99) {
				t.Errorf("tenant B indexed_repositories = %#v, want 99 (cross-tenant cache leak!)", b["indexed_repositories"])
			}
		})
	}
}

func TestResourcesReadEstateContextGracefulDegradationAndRecovery(t *testing.T) {
	t.Parallel()

	t.Run("unconfigured provider degrades cleanly", func(t *testing.T) {
		t.Parallel()
		core := &stubCore{status: 200, body: `{}`}
		mcp, cleanup := testServer(core, registry.Definitions())
		defer cleanup()

		status, decoded := postMessage(t, mcp.Handler(nil),
			`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`,
			"Bearer k")
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
		_, text := firstResourceText(t, decoded)
		if len(text) >= maxResourceBytes {
			t.Fatalf("length = %d, want < %d", len(text), maxResourceBytes)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if out["capability_readiness"] != "unconfigured" {
			t.Errorf("capability_readiness = %#v, want unconfigured", out["capability_readiness"])
		}
	})

	t.Run("upstream error degrades without caching and recovers", func(t *testing.T) {
		t.Parallel()
		fail := true
		provider := &stubEstateProvider{
			fn: func(_ context.Context, _ string) (EstateContextSnapshot, error) {
				if fail {
					return EstateContextSnapshot{}, errors.New("upstream timeout")
				}
				return EstateContextSnapshot{
					IndexedRepositories: intPtr(12),
					ObservedCollectors:  []string{"git"},
					CapabilityReadiness: "ready",
				}, nil
			},
		}
		core := &stubCore{status: 200, body: `{}`}
		mcp, cleanup := testServer(core, registry.Definitions(), WithEstateContextProvider(provider))
		defer cleanup()

		_, first := postMessage(t, mcp.Handler(nil),
			`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`,
			"Bearer k")
		_, text := firstResourceText(t, first)
		var degraded map[string]any
		if err := json.Unmarshal([]byte(text), &degraded); err != nil {
			t.Fatalf("unmarshal degraded: %v", err)
		}
		if degraded["degraded"] != true || degraded["capability_readiness"] != "unavailable" {
			t.Errorf("degraded payload = %#v, want degraded=true capability_readiness=unavailable", degraded)
		}

		fail = false
		_, second := postMessage(t, mcp.Handler(nil),
			`{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`,
			"Bearer k")
		_, text2 := firstResourceText(t, second)
		var recovered map[string]any
		if err := json.Unmarshal([]byte(text2), &recovered); err != nil {
			t.Fatalf("unmarshal recovered: %v", err)
		}
		if recovered["indexed_repositories"] != float64(12) || recovered["capability_readiness"] != "ready" {
			t.Errorf("recovered payload = %#v, want indexed_repositories=12 ready", recovered)
		}
	})
}

func TestResourcesReadEstateContextOversizeBoundedUnder2KiB(t *testing.T) {
	t.Parallel()

	many := make([]string, 0, 120)
	for i := range 120 {
		many = append(many, fmt.Sprintf("collector_family_extended_name_%03d", i))
	}
	provider := &stubEstateProvider{
		fn: func(_ context.Context, _ string) (EstateContextSnapshot, error) {
			return EstateContextSnapshot{
				IndexedRepositories: intPtr(500),
				ObservedCollectors:  many[:60],
				DisabledCollectors:  many[60:],
				CapabilityReadiness: "ready",
			}, nil
		},
	}

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions(), WithEstateContextProvider(provider))
	defer cleanup()

	_, decoded := postMessage(t, mcp.Handler(nil),
		`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"eshu://estate/context"}}`,
		"Bearer k")
	_, text := firstResourceText(t, decoded)
	if len(text) >= maxResourceBytes {
		t.Fatalf("estate context length = %d bytes, want < %d", len(text), maxResourceBytes)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("bounded estate context is not valid JSON: %v", err)
	}
	if parsed["truncated"] != true {
		t.Errorf("expected truncated=true when collector lists exceed byte budget: %s", text)
	}
}

func TestResourcesReadUnknownAndInvalidParamsErrors(t *testing.T) {
	t.Parallel()

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	cases := []struct {
		name       string
		body       string
		wantCode   int
		wantSubstr string
	}{
		{
			name:       "unknown uri",
			body:       `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"eshu://does/not/exist"}}`,
			wantCode:   -32002,
			wantSubstr: "resource not found",
		},
		{
			name:       "missing uri",
			body:       `{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{}}`,
			wantCode:   -32602,
			wantSubstr: "uri",
		},
		{
			name:       "malformed params",
			body:       `{"jsonrpc":"2.0","id":3,"method":"resources/read","params":"bad"}`,
			wantCode:   -32602,
			wantSubstr: "invalid params",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			status, decoded := postMessage(t, mux, tc.body, "Bearer k")
			if status != http.StatusOK {
				t.Fatalf("status = %d, want 200", status)
			}
			rpcErr := mustMap(t, decoded["error"])
			if rpcErr["code"] != float64(tc.wantCode) {
				t.Errorf("error.code = %#v, want %d", rpcErr["code"], tc.wantCode)
			}
			msg := mustString(t, rpcErr["message"])
			if !strings.Contains(strings.ToLower(msg), tc.wantSubstr) {
				t.Errorf("error.message = %q, want substring %q", msg, tc.wantSubstr)
			}
			if strings.Contains(msg, "goroutine") || strings.Contains(msg, ".go:") {
				t.Errorf("error.message leaked stack trace: %q", msg)
			}
		})
	}
}
