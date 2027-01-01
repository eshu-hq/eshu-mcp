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
	"reflect"
	"slices"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

const (
	rulePackListBody = `{"data":{"rule_packs":[{"name":"s3_logs_to","domain":"rp_s3_logs_to","source":"bundled","version":"1.2.0","pack_digest":"sha256:ab","evidence_source":"reducer/rule-pack/s3_logs_to","worker_lane":"reducer-cloud-infra","provenance_prefix":"","granted_outputs":["LOGS_TO"],"status":"active","updated_at":"2026-12-31T00:00:00Z"}],"count":1,"total_count":1,"limit":100,"offset":0,"truncated":false,"next_offset":null,"pagination":{"returned":1}},"truth":null,"error":null}`

	rulePackDetailBody = `{"data":{"name":"s3_logs_to","domain":"rp_s3_logs_to","source":"bundled","version":"1.2.0","pack_digest":"sha256:ab","granted_outputs":{"edge_types":["LOGS_TO"]},"status":"active","inputs":[{"alias":"left"}],"rules":[{"id":"r1"}],"rule_count":1,"decision_counts":{"admitted":3},"readiness_phase":"canonical_nodes_committed","created_at":"2026-12-30T00:00:00Z","updated_at":null},"truth":null,"error":null}`

	rulePackNotFoundBody = `{"data":null,"truth":null,"error":{"code":"not_found","message":"rule pack not found"}}`
)

// rulePackRouterMux serves the 3-tool router surface over a stub core that
// answers the two rule-pack routes and 404s any other pack name.
func rulePackRouterMux(t *testing.T) http.Handler {
	t.Helper()

	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", readcontract.EnvelopeMIME)
		status, body := http.StatusNotFound, rulePackNotFoundBody
		switch r.URL.Path {
		case "/api/v0/rule-packs":
			status, body = http.StatusOK, rulePackListBody
		case "/api/v0/rule-packs/s3_logs_to":
			status, body = http.StatusOK, rulePackDetailBody
		}
		w.WriteHeader(status)
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write core response: %v", err)
		}
	}))
	t.Cleanup(core.Close)
	client, err := readcontract.NewClient(readcontract.DefaultConfig(core.URL, ""))
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	run := func(ctx context.Context, name string, args map[string]any, auth string) (any, error) {
		result, err := dispatch.Dispatch(ctx, client, name, args, auth, quiet, dispatch.DefaultOptions())
		if err != nil {
			return nil, err
		}
		return dispatch.RenderToolResult(name, result), nil
	}
	server := NewServer(registry.Definitions(), run, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithToolSurface(router.SurfaceRouter),
		WithRouterRanker(func(tools []registry.ToolDefinition) router.Ranker {
			return rank.New(tools, registry.RouterCatalog())
		}))
	return server.Handler(nil)
}

func callRouterTool(t *testing.T, mux http.Handler, name string, args map[string]any) map[string]any {
	t.Helper()

	payload := mustJSON(t, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	_, decoded := postMessage(t, mux, string(payload), "Bearer k")
	return mustMap(t, decoded["result"])
}

// TestRulePackToolsThroughRouterSurface drives both tools through find_tool,
// call_tool, and batch_call_tools, and checks each structuredContent against
// the tool's declared outputSchema.
func TestRulePackToolsThroughRouterSurface(t *testing.T) {
	t.Parallel()

	mux := rulePackRouterMux(t)

	for intent, want := range map[string]string{
		"list correlation rule packs":       "list_rule_packs",
		"rule pack inputs grants and rules": "describe_rule_pack",
	} {
		result := callRouterTool(t, mux, "find_tool", map[string]any{"intent": intent})
		candidates := mustSlice(t, mustMap(t, result["structuredContent"])["candidates"])
		if len(candidates) == 0 || mustMap(t, candidates[0])["name"] != want {
			t.Errorf("find_tool(%q) = %v, want %s first", intent, candidates, want)
		}
	}

	calls := []any{
		map[string]any{"name": "list_rule_packs", "arguments": map[string]any{"status": "active"}},
		map[string]any{"name": "describe_rule_pack", "arguments": map[string]any{"name": "s3_logs_to"}},
		map[string]any{"name": "describe_rule_pack", "arguments": map[string]any{"name": "absent"}},
		map[string]any{"name": "describe_rule_pack", "arguments": map[string]any{}},
	}
	wantText := []string{"Returned 1 of 1 rule pack(s); packs: s3_logs_to@1.2.0 (active).", "Rule pack s3_logs_to@1.2.0;"}
	for i, want := range wantText {
		call := mustMap(t, calls[i])
		result := callRouterTool(t, mux, "call_tool", call)
		if result["isError"] == true {
			t.Fatalf("call_tool(%v) failed: %v", call, result)
		}
		if text := string(mustJSON(t, result["content"])); !strings.Contains(text, want) {
			t.Errorf("call_tool(%v) content = %s, want %q", call["name"], text, want)
		}
		definition, ok := registry.Definition(stringOf(t, call["name"]))
		if !ok {
			t.Fatalf("Definition(%v) missing", call["name"])
		}
		structured := mustMap(t, result["structuredContent"])
		assertMatchesSchema(t, definition.Name, definition.OutputSchema, structured)
		declared := mustMap(t, mustMap(t, mustMap(t, definition.OutputSchema["properties"])["data"])["properties"])
		for key := range mustMap(t, structured["data"]) {
			if _, ok := declared[key]; !ok {
				t.Errorf("%v outputSchema does not declare data.%s", call["name"], key)
			}
		}
	}

	notFound := callRouterTool(t, mux, "call_tool", mustMap(t, calls[2]))
	describe, _ := registry.Definition("describe_rule_pack")
	if notFound["isError"] != true {
		t.Errorf("unknown pack isError = %v, want true", notFound["isError"])
	}
	assertMatchesSchema(t, "describe_rule_pack error", describe.OutputSchema, notFound["structuredContent"])

	batch := callRouterTool(t, mux, "batch_call_tools", map[string]any{"calls": calls})
	results := mustSlice(t, mustMap(t, batch["structuredContent"])["results"])
	if len(results) != len(calls) {
		t.Fatalf("batch returned %d results, want %d", len(results), len(calls))
	}
	for i, wantError := range []bool{false, false, true, true} {
		if item := mustMap(t, results[i]); (item["isError"] == true) != wantError {
			t.Errorf("batch result %d = %v, want isError %v", i, item, wantError)
		}
	}
	if refusal := string(mustJSON(t, results[3])); !strings.Contains(refusal, "mcp_router_invalid_arguments") || !strings.Contains(refusal, "name") {
		t.Errorf("missing-name refusal = %s, want mcp_router_invalid_arguments naming name", refusal)
	}
}

// TestRulePackOutputSchemaByProtocol proves the declared output schemas reach
// 2025-06-18 sessions unchanged and never reach 2024-11-05 sessions.
func TestRulePackOutputSchemaByProtocol(t *testing.T) {
	t.Parallel()

	mcp, cleanup := testServer(&stubCore{t: t, status: 200, body: `{}`}, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	for version, wantSchema := range map[string]bool{"2024-11-05": false, "2025-06-18": true} {
		rec := postStreamable(t, mux, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
			map[string]string{"Authorization": "Bearer k", "MCP-Protocol-Version": version})
		var decoded map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
			t.Fatalf("%s: decode tools/list: %v", version, err)
		}
		seen := 0
		for _, raw := range mustSlice(t, mustMap(t, decoded["result"])["tools"]) {
			tool := mustMap(t, raw)
			name := stringOf(t, tool["name"])
			if name != "list_rule_packs" && name != "describe_rule_pack" {
				continue
			}
			seen++
			got, has := tool["outputSchema"]
			if has != wantSchema {
				t.Errorf("%s: %s outputSchema present = %v, want %v", version, name, has, wantSchema)
			}
			definition, _ := registry.Definition(name)
			if wantSchema && !reflect.DeepEqual(got, any(definition.OutputSchema)) {
				t.Errorf("%s: %s outputSchema = %v, want the declared schema", version, name, got)
			}
		}
		if seen != 2 {
			t.Errorf("%s: tools/list served %d rule-pack tools, want 2", version, seen)
		}
	}
}

func stringOf(t *testing.T, value any) string {
	t.Helper()

	text, ok := value.(string)
	if !ok {
		t.Fatalf("value = %T, want string", value)
	}
	return text
}

// assertMatchesSchema checks value against the type, required, properties, and
// items keywords, the only ones the rule-pack output schemas use. Unlike
// router.ValidateArguments it reads JSON null as a value, as MCP clients do.
func assertMatchesSchema(t *testing.T, path string, rawSchema, value any) {
	t.Helper()

	schema := mustMap(t, rawSchema)
	kind := "unknown"
	switch typed := value.(type) {
	case nil:
		kind = "null"
	case string:
		kind = "string"
	case bool:
		kind = "boolean"
	case float64:
		kind = "number"
		if typed == float64(int64(typed)) {
			kind = "integer"
		}
	case []any:
		kind = "array"
	case map[string]any:
		kind = "object"
	}
	allowed, isUnion := schema["type"].([]any)
	if !isUnion {
		allowed = []any{schema["type"]}
	}
	if !slices.Contains(allowed, any(kind)) {
		t.Errorf("%s is %s, want %v", path, kind, allowed)
		return
	}
	if object, ok := value.(map[string]any); ok {
		if required, ok := schema["required"].([]any); ok {
			for _, key := range required {
				if _, present := object[stringOf(t, key)]; !present {
					t.Errorf("%s lacks required %v", path, key)
				}
			}
		}
		if properties, ok := schema["properties"].(map[string]any); ok {
			for key, member := range object {
				if memberSchema, declared := properties[key]; declared {
					assertMatchesSchema(t, path+"."+key, memberSchema, member)
				}
			}
		}
	}
	if list, ok := value.([]any); ok && schema["items"] != nil {
		for _, item := range list {
			assertMatchesSchema(t, path+"[]", schema["items"], item)
		}
	}
}
