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
	"sync"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

func TestCoreEstateContextProviderReadsIndexStatusAndCollectorReadiness(t *testing.T) {
	t.Parallel()

	var seenAuths []string
	var mu sync.Mutex
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenAuths = append(seenAuths, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v0/index-status":
			if _, err := io.WriteString(w, `{"data":{"repository_count":18,"version":"v1"},"truth":null,"error":null}`); err != nil {
				t.Errorf("write index-status: %v", err)
			}
		case "/api/v0/status/collector-readiness":
			if _, err := io.WriteString(w, `{"data":{"readiness":[
				{"collector_kind":"aws","instance_id":"secret-inst-1","promotion_state":"implemented","observation_count":5},
				{"collector_kind":"aws","instance_id":"secret-inst-2","promotion_state":"disabled","observation_count":0},
				{"collector_kind":"git","promotion_state":"partial","observation_count":3},
				{"collector_kind":"custom_active","promotion_state":"custom","observation_count":1},
				{"collector_kind":"","promotion_state":"implemented","observation_count":1},
				{"collector_kind":"jira","promotion_state":"disabled","observation_count":0},
				{"collector_kind":"pagerduty","promotion_state":"unsupported","observation_count":0}
			],"count":7},"truth":null,"error":null}`); err != nil {
				t.Errorf("write collector-readiness: %v", err)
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
	provider := NewCoreEstateContextProvider(client)
	snap, err := provider.EstateContext(context.Background(), "Bearer caller-jwt-xyz")
	if err != nil {
		t.Fatalf("EstateContext() error = %v", err)
	}
	if snap.IndexedRepositories == nil || *snap.IndexedRepositories != 18 {
		t.Fatalf("IndexedRepositories = %v, want 18", snap.IndexedRepositories)
	}
	if got := strings.Join(snap.ObservedCollectors, ","); got != "aws,custom_active,git" {
		t.Errorf("ObservedCollectors = %q, want aws,custom_active,git", got)
	}
	if got := strings.Join(snap.DisabledCollectors, ","); got != "jira,pagerduty" {
		t.Errorf("DisabledCollectors = %q, want jira,pagerduty", got)
	}
	if snap.CapabilityReadiness != "ready" {
		t.Errorf("CapabilityReadiness = %q, want ready", snap.CapabilityReadiness)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	if strings.Contains(string(raw), "secret-inst") || strings.Contains(string(raw), "caller-jwt-xyz") {
		t.Fatalf("snapshot leaked instance_id or credential: %s", raw)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seenAuths) != 2 || seenAuths[0] != "Bearer caller-jwt-xyz" || seenAuths[1] != "Bearer caller-jwt-xyz" {
		t.Errorf("seenAuths = %v, want caller bearer propagated on both calls", seenAuths)
	}
}

func TestCoreEstateContextProviderPartialAndFailureModes(t *testing.T) {
	t.Parallel()

	t.Run("nil client returns error", func(t *testing.T) {
		t.Parallel()
		var p *CoreEstateContextProvider
		if _, err := p.EstateContext(context.Background(), "Bearer k"); err == nil {
			t.Fatal("expected error for nil provider")
		}
		if _, err := NewCoreEstateContextProvider(nil).EstateContext(context.Background(), "Bearer k"); err == nil {
			t.Fatal("expected error for nil client")
		}
	})

	t.Run("plain JSON with zero observed collectors is partial", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v0/index-status":
				if _, err := io.WriteString(w, `{"repository_count":0}`); err != nil {
					t.Errorf("write index-status: %v", err)
				}
			case "/api/v0/status/collector-readiness":
				if _, err := io.WriteString(w, `{"readiness":[{"collector_kind":"jira","promotion_state":"unsupported","observation_count":0}]}`); err != nil {
					t.Errorf("write readiness: %v", err)
				}
			}
		}))
		defer srv.Close()

		client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		snap, err := NewCoreEstateContextProvider(client).EstateContext(context.Background(), "")
		if err != nil {
			t.Fatalf("EstateContext() error = %v", err)
		}
		if snap.CapabilityReadiness != "partial" || snap.Degraded {
			t.Errorf("snap = %+v, want partial non-degraded", snap)
		}
	})

	t.Run("one endpoint failing degrades partially", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v0/index-status" {
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, `{"data":{"repository_count":4}}`); err != nil {
					t.Errorf("write index-status: %v", err)
				}
				return
			}
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		snap, err := NewCoreEstateContextProvider(client).EstateContext(context.Background(), "Bearer k")
		if err != nil {
			t.Fatalf("EstateContext() error = %v", err)
		}
		if !snap.Degraded || snap.CapabilityReadiness != "partial" || snap.IndexedRepositories == nil || *snap.IndexedRepositories != 4 {
			t.Errorf("partial degraded snap = %+v", snap)
		}
	})

	t.Run("both endpoints failing returns error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if _, err := NewCoreEstateContextProvider(client).EstateContext(context.Background(), "Bearer k"); err == nil {
			t.Fatal("expected error when both status endpoints fail")
		}
	})

	t.Run("invalid JSON payloads return error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, `{not-json`); err != nil {
				t.Errorf("write invalid json: %v", err)
			}
		}))
		defer srv.Close()

		client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if _, err := NewCoreEstateContextProvider(client).EstateContext(context.Background(), "Bearer k"); err == nil {
			t.Fatal("expected error on invalid JSON payloads")
		}
	})
}

func TestEstateContextCacheEvictionAndBoundingHelpers(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	cache := newEstateContextCache()
	cache.now = func() time.Time { return now }
	cache.maxEntries = 2
	cache.ttl = 10 * time.Second

	cache.set("k1", "v1")
	now = now.Add(2 * time.Second)
	cache.set("k2", "v2")
	// Cache is full (2 live entries); adding k3 evicts soonest-expiring k1.
	now = now.Add(2 * time.Second)
	cache.set("k3", "v3")
	if _, ok := cache.get("k1"); ok {
		t.Error("expected k1 to be evicted when cache reached maxEntries")
	}
	if v, ok := cache.get("k3"); !ok || v != "v3" {
		t.Errorf("k3 = %q,%v, want v3,true", v, ok)
	}

	// Advance past k2 expiry so eviction sweeps expired entries first.
	now = now.Add(9 * time.Second)
	cache.set("k4", "v4")
	if _, ok := cache.get("k2"); ok {
		t.Error("expected expired k2 to be swept")
	}

	// Bounding fallback when Note alone exceeds maxResourceBytes.
	fallback := marshalBoundedEstateContext(EstateContextSnapshot{
		ObservedCollectors: []string{"", "git", "git"},
		Note:               strings.Repeat("x", maxResourceBytes+100),
	})
	if len(fallback) >= maxResourceBytes {
		t.Fatalf("fallback length = %d, want < %d", len(fallback), maxResourceBytes)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(fallback), &parsed); err != nil {
		t.Fatalf("fallback invalid JSON: %v", err)
	}
	if parsed["truncated"] != true || parsed["degraded"] != true {
		t.Errorf("fallback = %#v, want degraded+truncated", parsed)
	}
}

func TestResourcesAndPromptsEnforceOIDCAuthIdenticallyToToolsCall(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	issuerSrv := testIssuerServer(t, key, testKid)
	verifier := testVerifier(t, issuerSrv)
	discovery := DiscoveryConfig{
		Resource:    testResource,
		MetadataURL: testResource + "/.well-known/oauth-protected-resource",
		Issuers:     []string{issuerSrv.URL},
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	core := &stubCore{status: 200, body: `{"data":{},"truth":null,"error":null}`}
	mcp, cleanup := testServer(core, registry.Definitions(),
		WithTransportAuth(EdgeAuthMiddlewareWithVerifier("", discovery, verifier, quiet)))
	defer cleanup()
	mux := mcp.Handler(nil)

	methods := []struct {
		name string
		body string
	}{
		{"resources/list", `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`},
		{"resources/read", `{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"eshu://contracts/pagination"}}`},
		{"prompts/list", `{"jsonrpc":"2.0","id":3,"method":"prompts/list"}`},
		{"prompts/get", `{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":{"name":"devsecops-posture"}}`},
	}

	expiredToken := mintToken(t, key, testKid, issuerSrv.URL, testResource, time.Now().Add(-time.Hour))
	validToken := mintToken(t, key, testKid, issuerSrv.URL, testResource, time.Now().Add(time.Hour))

	for _, m := range methods {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()

			status, _ := postMessage(t, mux, m.body, "")
			if status != http.StatusUnauthorized {
				t.Errorf("%s headerless status = %d, want 401", m.name, status)
			}

			status, _ = postMessage(t, mux, m.body, expiredToken)
			if status != http.StatusUnauthorized {
				t.Errorf("%s expired JWT status = %d, want 401", m.name, status)
			}

			status, decoded := postMessage(t, mux, m.body, validToken)
			if status != http.StatusOK {
				t.Fatalf("%s valid JWT status = %d, want 200", m.name, status)
			}
			if decoded["error"] != nil {
				t.Errorf("%s valid JWT returned unexpected error: %#v", m.name, decoded["error"])
			}
		})
	}
}
