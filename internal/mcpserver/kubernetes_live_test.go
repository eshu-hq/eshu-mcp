// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestKubernetesLiveToolsServe proves direct tools/call and routed call_tool
// serve list_kubernetes_resources, count_kubernetes_resources, and
// get_kubernetes_topology end to end (eshu-hq/eshu#12426, #12232): the stub
// core sees the exact request line (escaped object ID, no empty filter keys),
// envelopes survive, and schema violations stop before dispatch.
func TestKubernetesLiveToolsServe(t *testing.T) {
	t.Parallel()

	call := func(t *testing.T, core *stubCore, opts []ServerOption, name string, args map[string]any) map[string]any {
		t.Helper()
		mcp, cleanup := testServer(core, registry.Definitions(), opts...)
		defer cleanup()
		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": name, "arguments": args},
		})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
		return mustMap(t, decoded["result"])
	}

	t.Run("direct_list_omits_empty_label", func(t *testing.T) {
		t.Parallel()
		core := &stubCore{t: t, status: 200, body: `{"data":{"resources":[{"object_id":"o1","kind":"Pod"}],"count":1,"limit":50,"truncated":false},"truth":{"level":"derived"},"error":null}`}
		result := call(t, core, nil, "list_kubernetes_resources", map[string]any{"kind": "Pod", "label": "", "namespace": "payments"})
		if result["isError"] == true {
			t.Fatalf("isError = true: %v", result)
		}
		if core.calls != 1 || core.seenMethod != http.MethodGet || core.seenPath != "/api/v0/kubernetes/resources" {
			t.Fatalf("core got calls=%d %s %s, want 1 GET /api/v0/kubernetes/resources", core.calls, core.seenMethod, core.seenPath)
		}
		if core.seenQuery != "kind=Pod&limit=50&namespace=payments" {
			t.Errorf("query = %q, want kind=Pod&limit=50&namespace=payments (no label=)", core.seenQuery)
		}
		structured := mustMap(t, result["structuredContent"])
		for _, field := range []string{"data", "truth", "error"} {
			if _, ok := structured[field]; !ok {
				t.Errorf("envelope missing %s: %v", field, structured)
			}
		}
	})

	t.Run("routed_count_and_topology", func(t *testing.T) {
		t.Parallel()
		countCore := &stubCore{t: t, status: 200, body: `{"data":{"buckets":[{"value":"Pod","count":3}],"count":1},"truth":null,"error":null}`}
		result := call(t, countCore, nil, "call_tool", map[string]any{
			"name":      "count_kubernetes_resources",
			"arguments": map[string]any{"group_by": "kind", "cluster_id": "eks-prod"},
		})
		if result["isError"] == true {
			t.Fatalf("count isError = true: %v", result)
		}
		if countCore.seenPath != "/api/v0/kubernetes/resources/summary" || countCore.seenQuery != "cluster_id=eks-prod&group_by=kind&limit=50" {
			t.Errorf("count core saw %s?%s", countCore.seenPath, countCore.seenQuery)
		}

		topoCore := &stubCore{t: t, status: 200, body: `{"data":{"anchor":{"object_id":"apps/v1/Deployment/ns/web"},"sections":{}},"truth":null,"error":null}`}
		result = call(t, topoCore, nil, "call_tool", map[string]any{
			"name":      "get_kubernetes_topology",
			"arguments": map[string]any{"object_id": "apps/v1/Deployment/ns/web"},
		})
		if result["isError"] == true {
			t.Fatalf("topology isError = true: %v", result)
		}
		if topoCore.seenEscapedPath != "/api/v0/kubernetes/topology/apps%2Fv1%2FDeployment%2Fns%2Fweb" || topoCore.seenQuery != "" {
			t.Errorf("topology core saw escaped=%q query=%q, want escaped object ID and no query", topoCore.seenEscapedPath, topoCore.seenQuery)
		}
	})

	t.Run("schema_violations_stop_before_dispatch", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			tool        string
			args        map[string]any
			wantPath    string
			wantKeyword string
		}{
			{tool: "count_kubernetes_resources", args: map[string]any{}, wantPath: "group_by", wantKeyword: "required"},
			{tool: "count_kubernetes_resources", args: map[string]any{"group_by": "pod"}, wantPath: "group_by", wantKeyword: "enum"},
			{tool: "list_kubernetes_resources", args: map[string]any{"limit": 201}, wantPath: "limit", wantKeyword: "maximum"},
			{tool: "get_kubernetes_topology", args: map[string]any{"cluster_id": "c1"}, wantPath: "object_id", wantKeyword: "required"},
		} {
			core := &stubCore{t: t, status: 200, body: `{}`}
			result := call(t, core, nil, tc.tool, tc.args)
			if core.calls != 0 {
				t.Fatalf("%s %v reached core (%d calls)", tc.tool, tc.args, core.calls)
			}
			if result["isError"] != true {
				t.Fatalf("%s %v isError = %v, want true", tc.tool, tc.args, result["isError"])
			}
			failure := mustMap(t, mustMap(t, result["structuredContent"])["error"])
			if failure["code"] != "mcp_router_invalid_arguments" {
				t.Fatalf("%s error.code = %v, want mcp_router_invalid_arguments", tc.tool, failure["code"])
			}
			found := false
			for _, raw := range mustSlice(t, mustMap(t, failure["details"])["field_errors"]) {
				fe := mustMap(t, raw)
				if fe["path"] == tc.wantPath && fe["keyword"] == tc.wantKeyword {
					found = true
				}
			}
			if !found {
				t.Errorf("%s %v field_errors = %v, want path=%q keyword=%q", tc.tool, tc.args, failure["details"], tc.wantPath, tc.wantKeyword)
			}
		}
	})

	t.Run("find_tool_discovers_live_tools", func(t *testing.T) {
		t.Parallel()
		core := &stubCore{t: t, status: 200, body: `{}`}
		opts := []ServerOption{
			WithToolSurface(router.SurfaceRouter),
			WithRouterRanker(func(tools []registry.ToolDefinition) router.Ranker {
				return rank.New(tools, registry.RouterCatalog())
			}),
		}
		for intent, want := range map[string]string{
			"list live kubernetes objects":               "list_kubernetes_resources",
			"how many pods per namespace":                "count_kubernetes_resources",
			"service ingress and secrets for a workload": "get_kubernetes_topology",
		} {
			result := call(t, core, opts, "find_tool", map[string]any{"intent": intent, "limit": 5})
			if result["isError"] == true {
				t.Fatalf("find_tool(%q) isError = true: %v", intent, result)
			}
			found := false
			for _, raw := range mustSlice(t, mustMap(t, result["structuredContent"])["candidates"]) {
				if mustMap(t, raw)["name"] == want {
					found = true
				}
			}
			if !found {
				t.Errorf("find_tool(%q) candidates miss %s", intent, want)
			}
		}
	})
}

// TestKubernetesLiveToolsAdvertiseReadOnlyAndOutputSchema pins that the three
// live Kubernetes tools carry the read-only annotations and, on 2025-06-18
// sessions, the canonical {data, truth, error} outputSchema.
func TestKubernetesLiveToolsAdvertiseReadOnlyAndOutputSchema(t *testing.T) {
	t.Parallel()

	projected := applyProtocolToolProjection(registry.Definitions(), protocolVersion20250618)
	want := map[string]bool{"list_kubernetes_resources": false, "count_kubernetes_resources": false, "get_kubernetes_topology": false}
	for _, tool := range projected {
		if _, ok := want[tool.Name]; !ok {
			continue
		}
		want[tool.Name] = true
		if tool.Annotations == nil || !reflect.DeepEqual(*tool.Annotations, *registry.ReadOnlyAnnotations()) {
			t.Errorf("%s annotations = %+v, want read-only hints", tool.Name, tool.Annotations)
		}
		if !reflect.DeepEqual(tool.OutputSchema, canonicalEnvelopeOutputSchema) {
			t.Errorf("%s outputSchema = %#v, want canonical envelope schema", tool.Name, tool.OutputSchema)
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("projected tools/list missing %s", name)
		}
	}
}

// TestInitializeInstructionsNameKubernetesEntryTools pins the Kubernetes
// domain entry line in the initialize playbook, count-first like the other
// domains, so clients reach the live Kubernetes tools without a find_tool
// round-trip.
func TestInitializeInstructionsNameKubernetesEntryTools(t *testing.T) {
	t.Parallel()

	const want = "- Kubernetes: `count_kubernetes_resources`, `list_kubernetes_resources`, `get_kubernetes_topology`"
	if !strings.Contains(serverInstructions, want) {
		t.Errorf("serverInstructions missing Kubernetes entry line %q", want)
	}
}
