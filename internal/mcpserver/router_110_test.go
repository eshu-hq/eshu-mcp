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

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

func TestBatchCallToolsOverHTTPForwardsAuthAndIsolatesFailures(t *testing.T) {
	t.Parallel()

	var (
		mu       sync.Mutex
		seenAuth = map[string]string{}
	)
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenAuth[r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
		switch r.URL.Path {
		case "/api/v0/index-status":
			w.Header().Set("Content-Type", readcontract.EnvelopeMIME)
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write([]byte(`{"data":{"repository_count":12},"truth":null,"error":null}`)); err != nil {
				return
			}
		case "/api/v0/status/hosted-readiness":
			w.Header().Set("Content-Type", readcontract.EnvelopeMIME)
			w.WriteHeader(http.StatusServiceUnavailable)
			if _, err := w.Write([]byte(`{"data":null,"truth":null,"error":{"code":"backend_unavailable","message":"busy"}}`)); err != nil {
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
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	disp := func(ctx context.Context, name string, args map[string]any, authHeader string) (any, error) {
		res, err := dispatch.Dispatch(ctx, client, name, args, authHeader, quiet, dispatch.DefaultOptions())
		if err != nil {
			return nil, err
		}
		return dispatch.RenderToolResult(name, res), nil
	}

	srv := NewServer(registry.Definitions(), disp, quiet, "eshu-mcp", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithToolSurface(router.SurfaceRouter),
	)
	mux := srv.Handler(nil)

	_, decoded := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"batch_call_tools","arguments":{"calls":[{"name":"get_index_status"},{"name":"get_hosted_readiness"},{"name":"batch_call_tools","arguments":{"calls":[]}}]}}}`,
		"Bearer batch-owner-token")

	result := mustMap(t, decoded["result"])
	if result["isError"] == true {
		t.Fatalf("batch_call_tools returned top-level isError: %v", result)
	}
	structured := mustMap(t, result["structuredContent"])
	results := mustSlice(t, structured["results"])
	if len(results) != 3 {
		t.Fatalf("len(results) = %d, want 3", len(results))
	}

	item0 := mustMap(t, results[0])
	if item0["isError"] == true || item0["name"] != "get_index_status" {
		t.Errorf("item0 = %v, want get_index_status success", item0)
	}
	item0Res := mustMap(t, item0["result"])
	item0Data := mustMap(t, item0Res["data"])
	if item0Data["repository_count"] != float64(12) {
		t.Errorf("item0 repository_count = %v, want 12", item0Data["repository_count"])
	}

	item1 := mustMap(t, results[1])
	if item1["isError"] != true || item1["name"] != "get_hosted_readiness" {
		t.Errorf("item1 = %v, want get_hosted_readiness isolated error", item1)
	}

	item2 := mustMap(t, results[2])
	if item2["isError"] != true || item2["name"] != "batch_call_tools" {
		t.Errorf("item2 = %v, want recursive batch_call_tools refusal", item2)
	}
	raw2, err := json.Marshal(item2["result"])
	if err != nil {
		t.Fatalf("marshal item2: %v", err)
	}
	if !strings.Contains(string(raw2), "recursive_target") {
		t.Errorf("item2 missing recursive_target: %s", raw2)
	}

	mu.Lock()
	defer mu.Unlock()
	if seenAuth["/api/v0/index-status"] != "Bearer batch-owner-token" {
		t.Errorf("index-status auth = %q, want Bearer batch-owner-token", seenAuth["/api/v0/index-status"])
	}
	if seenAuth["/api/v0/status/hosted-readiness"] != "Bearer batch-owner-token" {
		t.Errorf("status/hosted-readiness auth = %q, want Bearer batch-owner-token", seenAuth["/api/v0/status/hosted-readiness"])
	}
}

func TestFindToolReadinessPrincipalIsolationOverHTTP(t *testing.T) {
	t.Parallel()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v0/status/collector-readiness" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", readcontract.EnvelopeMIME)
		switch r.Header.Get("Authorization") {
		case "Bearer admin-tok":
			if _, err := w.Write([]byte(`{"data":{"readiness":[{"collector_kind":"aws","promotion_state":"implemented","observation_count":50},{"collector_kind":"kubernetes_live","promotion_state":"disabled","observation_count":0}]},"truth":null,"error":null}`)); err != nil {
				return
			}
		case "Bearer scoped-tok":
			if _, err := w.Write([]byte(`{"data":{"readiness":[{"collector_kind":"aws","promotion_state":"permission_hidden","observation_count":0},{"collector_kind":"kubernetes_live","promotion_state":"implemented","observation_count":10}]},"truth":null,"error":null}`)); err != nil {
				return
			}
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer coreSrv.Close()

	client, err := readcontract.NewClient(readcontract.DefaultConfig(coreSrv.URL, ""))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	catalog := registry.RouterCatalog()
	srv := NewServer(registry.Definitions(), func(context.Context, string, map[string]any, string) (any, error) {
		return nil, nil
	}, quiet, "eshu-mcp", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithToolSurface(router.SurfaceRouter),
		WithRouterReadiness(router.NewCoreReadinessProvider(client, quiet)),
		WithRouterRanker(func(tools []registry.ToolDefinition) router.Ranker {
			return rank.New(tools, catalog)
		}),
	)
	mux := srv.Handler(nil)

	// Admin caller sees list_security_findings as live and list_kubernetes_resources as disabled.
	_, adminResp := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"find_tool","arguments":{"name":"list_security_findings"}}}`,
		"Bearer admin-tok")
	adminCand := mustMap(t, mustSlice(t, mustMap(t, mustMap(t, adminResp["result"])["structuredContent"])["candidates"])[0])
	if adminCand["collector_readiness"] != "live" {
		t.Errorf("admin list_security_findings readiness = %v, want live", adminCand["collector_readiness"])
	}

	// Scoped caller MUST NOT inherit admin's cached readiness; sees unknown for permission_hidden aws
	// and live for kubernetes_live.
	_, scopedAWS := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"find_tool","arguments":{"name":"list_security_findings"}}}`,
		"Bearer scoped-tok")
	scopedAWSCand := mustMap(t, mustSlice(t, mustMap(t, mustMap(t, scopedAWS["result"])["structuredContent"])["candidates"])[0])
	if scopedAWSCand["collector_readiness"] != "unknown" {
		t.Errorf("scoped list_security_findings readiness = %v, want unknown", scopedAWSCand["collector_readiness"])
	}

	_, scopedK8s := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"find_tool","arguments":{"name":"list_kubernetes_resources"}}}`,
		"Bearer scoped-tok")
	scopedK8sCand := mustMap(t, mustSlice(t, mustMap(t, mustMap(t, scopedK8s["result"])["structuredContent"])["candidates"])[0])
	if scopedK8sCand["collector_readiness"] != "live" {
		t.Errorf("scoped list_kubernetes_resources readiness = %v, want live", scopedK8sCand["collector_readiness"])
	}

	// Degraded upstream (503 for unknown token) falls back cleanly to "unknown" without error.
	_, degraded := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"find_tool","arguments":{"name":"list_security_findings"}}}`,
		"Bearer degraded-tok")
	degradedCand := mustMap(t, mustSlice(t, mustMap(t, mustMap(t, degraded["result"])["structuredContent"])["candidates"])[0])
	if degradedCand["collector_readiness"] != "unknown" {
		t.Errorf("degraded readiness = %v, want unknown", degradedCand["collector_readiness"])
	}
}
