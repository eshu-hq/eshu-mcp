// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

// liveK8sOptionalKeys are the optional query keys the live Kubernetes routes
// read. The #12232 R1 invariant: a key the caller omits, nulls, or empties
// never reaches core as key=, because GET /api/v0/kubernetes/resources
// rejects an empty label= with 400.
var liveK8sOptionalKeys = []string{
	"label", "cluster_id", "namespace", "kind", "q", "image_ref",
	"service_account", "node_name", "workload_id", "environment",
	"repo_id", "cursor", "group_by",
}

// TestKubernetesLiveDispatchWireQuery dispatches each live Kubernetes tool
// against a stub core and checks the raw request line: the exact query,
// that every unset optional key is absent (not key=), and that the topology
// object ID stays path-escaped on the wire (eshu-hq/eshu#12426, #12232).
func TestKubernetesLiveDispatchWireQuery(t *testing.T) {
	t.Parallel()

	blankOptional := func(blank any, extra map[string]any) map[string]any {
		args := make(map[string]any, len(liveK8sOptionalKeys)+len(extra))
		for _, key := range liveK8sOptionalKeys {
			args[key] = blank
		}
		for key, value := range extra {
			args[key] = value
		}
		return args
	}

	cases := []struct {
		name        string
		tool        string
		args        map[string]any
		wantPath    string
		wantEscaped string
		wantQuery   string
	}{
		{
			name:        "list_only_kind",
			tool:        "list_kubernetes_resources",
			args:        map[string]any{"kind": "Pod"},
			wantPath:    "/api/v0/kubernetes/resources",
			wantEscaped: "/api/v0/kubernetes/resources",
			wantQuery:   "kind=Pod&limit=50",
		},
		{
			name:        "list_empty_strings_dropped",
			tool:        "list_kubernetes_resources",
			args:        blankOptional("", map[string]any{"limit": 7}),
			wantPath:    "/api/v0/kubernetes/resources",
			wantEscaped: "/api/v0/kubernetes/resources",
			wantQuery:   "limit=7",
		},
		{
			name:        "list_nulls_dropped",
			tool:        "list_kubernetes_resources",
			args:        blankOptional(nil, nil),
			wantPath:    "/api/v0/kubernetes/resources",
			wantEscaped: "/api/v0/kubernetes/resources",
			wantQuery:   "limit=50",
		},
		{
			name:        "list_cursor_and_label_forwarded",
			tool:        "list_kubernetes_resources",
			args:        map[string]any{"label": "app=web", "cursor": "tok/+=", "namespace": "payments"},
			wantPath:    "/api/v0/kubernetes/resources",
			wantEscaped: "/api/v0/kubernetes/resources",
			wantQuery:   "cursor=tok%2F%2B%3D&label=app%3Dweb&limit=50&namespace=payments",
		},
		{
			name:        "count_group_by_only",
			tool:        "count_kubernetes_resources",
			args:        blankOptional("", map[string]any{"group_by": "namespace"}),
			wantPath:    "/api/v0/kubernetes/resources/summary",
			wantEscaped: "/api/v0/kubernetes/resources/summary",
			wantQuery:   "group_by=namespace&limit=50",
		},
		{
			name:        "count_group_by_and_offset",
			tool:        "count_kubernetes_resources",
			args:        map[string]any{"group_by": "kind", "offset": 50},
			wantPath:    "/api/v0/kubernetes/resources/summary",
			wantEscaped: "/api/v0/kubernetes/resources/summary",
			wantQuery:   "group_by=kind&limit=50&offset=50",
		},
		{
			name:        "count_group_by_and_zero_offset",
			tool:        "count_kubernetes_resources",
			args:        map[string]any{"group_by": "kind", "offset": 0},
			wantPath:    "/api/v0/kubernetes/resources/summary",
			wantEscaped: "/api/v0/kubernetes/resources/summary",
			wantQuery:   "group_by=kind&limit=50&offset=0",
		},
		{
			name:        "count_offset_null_dropped",
			tool:        "count_kubernetes_resources",
			args:        map[string]any{"group_by": "kind", "offset": nil},
			wantPath:    "/api/v0/kubernetes/resources/summary",
			wantEscaped: "/api/v0/kubernetes/resources/summary",
			wantQuery:   "group_by=kind&limit=50",
		},
		{
			name:        "topology_escaped_no_cluster",
			tool:        "get_kubernetes_topology",
			args:        map[string]any{"object_id": "apps/v1/Deployment/ns/web", "cluster_id": ""},
			wantPath:    "/api/v0/kubernetes/topology/apps/v1/Deployment/ns/web",
			wantEscaped: "/api/v0/kubernetes/topology/apps%2Fv1%2FDeployment%2Fns%2Fweb",
			wantQuery:   "",
		},
		{
			name:        "topology_with_cluster",
			tool:        "get_kubernetes_topology",
			args:        map[string]any{"object_id": "uid 1?x", "cluster_id": "eks-prod"},
			wantPath:    "/api/v0/kubernetes/topology/uid 1?x",
			wantEscaped: "/api/v0/kubernetes/topology/uid%201%3Fx",
			wantQuery:   "cluster_id=eks-prod",
		},
		{
			name:        "topology_with_cluster_and_limit",
			tool:        "get_kubernetes_topology",
			args:        map[string]any{"object_id": "uid 1?x", "cluster_id": "eks-prod", "limit": 50},
			wantPath:    "/api/v0/kubernetes/topology/uid 1?x",
			wantEscaped: "/api/v0/kubernetes/topology/uid%201%3Fx",
			wantQuery:   "cluster_id=eks-prod&limit=50",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stub := &stubCore{status: 200, body: `{"data":{},"truth":null,"error":null}`}
			result, err := dispatchAgainstStub(t, stub, tc.tool, tc.args, "Bearer k", DefaultOptions())
			if err != nil {
				t.Fatalf("Dispatch(%s) error = %v", tc.tool, err)
			}
			if result.IsError {
				t.Fatalf("Dispatch(%s) IsError = true: %+v", tc.tool, result.Envelope)
			}
			if stub.seenMethod != "GET" || stub.seenPath != tc.wantPath || stub.seenEscapedPath != tc.wantEscaped {
				t.Errorf("core saw %s path=%q escaped=%q, want GET %q escaped=%q",
					stub.seenMethod, stub.seenPath, stub.seenEscapedPath, tc.wantPath, tc.wantEscaped)
			}
			if stub.seenQuery != tc.wantQuery {
				t.Errorf("core raw query = %q, want %q", stub.seenQuery, tc.wantQuery)
			}
			parsed, err := url.ParseQuery(stub.seenQuery)
			if err != nil {
				t.Fatalf("parse core query %q: %v", stub.seenQuery, err)
			}
			for _, key := range liveK8sOptionalKeys {
				values, present := parsed[key]
				if !present {
					continue
				}
				if len(values) != 1 || values[0] == "" {
					t.Errorf("core query carries %s=%q, want the key absent or non-empty", key, values)
				}
				if _, named := tc.args[key].(string); !named {
					t.Errorf("core query carries %s the caller did not name", key)
				}
			}
		})
	}
}

// TestKubernetesLiveRouteKeysDeclaredInSchema binds every query key and path
// argument the live Kubernetes routes emit to the served input schema, and
// every declared property to an emitted key, so no schema key is silently
// dropped and no route key is undeclared.
func TestKubernetesLiveRouteKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"list_kubernetes_resources", "count_kubernetes_resources", "get_kubernetes_topology"} {
		def, ok := registry.Definition(name)
		if !ok {
			t.Fatalf("registry.Definition(%s) missing", name)
		}
		schema, ok := def.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s InputSchema = %T, want map", name, def.InputSchema)
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s properties = %T, want map", name, schema["properties"])
		}
		args := make(map[string]any, len(props))
		for key, raw := range props {
			if prop, isMap := raw.(map[string]any); isMap && prop["type"] == "integer" {
				args[key] = float64(9)
				continue
			}
			args[key] = "probe-" + key
		}
		route, err := ResolveRoute(name, args)
		if err != nil {
			t.Fatalf("ResolveRoute(%s) error = %v", name, err)
		}
		emitted := make(map[string]bool, len(route.Query)+1)
		for key := range route.Query {
			if _, declared := props[key]; !declared {
				t.Errorf("%s emits undeclared query key %q", name, key)
			}
			emitted[key] = true
		}
		if strings.Contains(route.Path, url.PathEscape("probe-object_id")) {
			emitted["object_id"] = true
		}
		for key := range props {
			if key == "fields" {
				continue
			}
			if !emitted[key] {
				t.Errorf("%s declares %q but the route never sends it", name, key)
			}
		}
	}
}

// TestKubernetesLiveTruncatedPageSummaryAndBudget pins pagination handling for
// list_kubernetes_resources: a truncated page with an opaque next_cursor gets
// a continuation summary, and an over-budget page fails closed to
// mcp_response_over_budget instead of trimming rows, because the opaque
// cursor cannot be re-minted from a kept row.
func TestKubernetesLiveTruncatedPageSummaryAndBudget(t *testing.T) {
	t.Parallel()

	rows := make([]any, 0, 6)
	for i := range 6 {
		rows = append(rows, map[string]any{
			"object_id": fmt.Sprintf("obj-%02d", i),
			"kind":      "Pod",
			"labels":    map[string]any{"pad": strings.Repeat("p", 1500)},
		})
	}
	data := map[string]any{
		"resources":   rows,
		"count":       float64(len(rows)),
		"limit":       float64(len(rows)),
		"truncated":   true,
		"next_cursor": "eyJ2IjoxfQ",
	}
	env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
	full := &Result{Value: env, Envelope: env}

	rendered := RenderToolResult("list_kubernetes_resources", full)
	if len(rendered.Content) == 0 {
		t.Fatal("rendered content is empty")
	}
	if text := rendered.Content[0].Text; !strings.Contains(text, "truncated") || !strings.Contains(text, "Pass next_cursor for the next page") {
		t.Errorf("summary = %q, want truncated page with next_cursor continuation", text)
	}

	replaced := applyResponseBudget(full, "list_kubernetes_resources", 4000, nil)
	if !replaced.IsError || !isOverBudget(replaced) {
		t.Fatalf("over-budget list_kubernetes_resources = %+v, want mcp_response_over_budget (opaque cursor cannot be re-minted)", replaced.Envelope)
	}
}

// TestKubernetesTopologyEmptyObjectIDKnownGap pins current behavior mirrored
// from upstream: rejectEmptyPathSegment catches "//", not a trailing empty
// segment, so an explicitly empty object_id resolves to the bare topology
// prefix rather than a selector refusal. An absent object_id is refused
// earlier by the schema's required list (see the mcpserver test). If this
// starts failing because the guard was widened, update docs/internal/parity.md.
func TestKubernetesTopologyEmptyObjectIDKnownGap(t *testing.T) {
	t.Parallel()

	route, err := ResolveRoute("get_kubernetes_topology", map[string]any{"object_id": ""})
	if err != nil {
		t.Fatalf("ResolveRoute(object_id=\"\") error = %v, want the mirrored upstream route", err)
	}
	if route.Path != "/api/v0/kubernetes/topology/" || len(route.Query) != 0 {
		t.Errorf("route = %s %s %v, want GET /api/v0/kubernetes/topology/ with no query", route.Method, route.Path, route.Query)
	}
}

// TestKubernetesLiveDispatchCoreErrorsAndRawBudget pins two dispatch paths a
// real caller hits: a core 400 (for example an invalid label selector) keeps
// its error envelope and message, and a raw response over the 256 KiB budget
// fails closed to mcp_response_over_budget without the adaptive limit-halving
// retry, which only knownListToolSpecs tools get (the opaque cursor cannot be
// re-minted from a kept row, so list_kubernetes_resources is not one).
func TestKubernetesLiveDispatchCoreErrorsAndRawBudget(t *testing.T) {
	t.Parallel()

	t.Run("core_400_envelope", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 400,
			body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"label must be one key=value selector"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "list_kubernetes_resources", map[string]any{"label": "app"}, "Bearer k", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch error = %v, want nil", err)
		}
		if !result.IsError || result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatalf("result = %+v, want error envelope", result)
		}
		if !strings.Contains(result.Envelope.Error.Message, "label must be one key=value selector") {
			t.Errorf("Envelope.Error.Message = %q, want the core 400 message", result.Envelope.Error.Message)
		}
	})

	t.Run("raw_over_budget_no_limit_halving", func(t *testing.T) {
		t.Parallel()
		big := `{"data":{"resources":[{"object_id":"` + strings.Repeat("x", readcontract.DefaultResponseByteBudget+1) + `"}]},"truth":null,"error":null}`
		var calls atomic.Int32
		var mu sync.Mutex
		var queries []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			mu.Lock()
			queries = append(queries, r.URL.RawQuery)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			// The client stops reading at the byte budget and may close the
			// connection, so a write error here is expected, not a failure.
			if _, err := io.WriteString(w, big); err != nil {
				return
			}
		}))
		t.Cleanup(srv.Close)

		result, err := Dispatch(context.Background(), testClient(t, srv.URL), "list_kubernetes_resources", map[string]any{"limit": 200}, "Bearer k", slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultOptions())
		if result != nil || !errors.Is(err, readcontract.ErrOverBudget) {
			t.Fatalf("Dispatch = (%v, %v), want ErrOverBudget", result, err)
		}
		mu.Lock()
		defer mu.Unlock()
		if got := calls.Load(); got != 1 || len(queries) != 1 || queries[0] != "limit=200" {
			t.Errorf("core calls = %d, queries = %q; want one call with limit=200 (no halving retry)", got, queries)
		}
	})
}
