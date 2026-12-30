// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// testEngine builds an Engine over the seeded contract.
func testEngine() *Engine {
	return NewEngine(Config{
		Registry: registry.Definitions(),
		Resolve:  nil,
	})
}

func testDispatch(value any) Dispatcher {
	return func(context.Context, string, map[string]any) (any, error) {
		return value, nil
	}
}

// TestCallDispatchesRegisteredTool proves a schema-valid call_tool reaches
// the Dispatcher with the caller's own argument map, untouched.
func TestCallDispatchesRegisteredTool(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	sent := map[string]any{"language": "go"}
	out := engine.Call(context.Background(), Request{Dispatch: testDispatch("rendered")},
		map[string]any{"name": "count_repositories_by_language", "arguments": sent})
	if !out.Dispatched {
		t.Fatalf("Call() dispatched = false, result = %+v", out.Result)
	}
	if out.Value != "rendered" {
		t.Errorf("Call() value = %v, want the Dispatcher value untouched", out.Value)
	}
	if out.Target != "count_repositories_by_language" {
		t.Errorf("Call() target = %q, want the requested tool", out.Target)
	}
}

// TestCallRefusesRouterTargets proves find_tool, call_tool, and ask cannot
// run through call_tool, with the recursive-target reason.
func TestCallRefusesRouterTargets(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	for _, name := range []string{"find_tool", "call_tool", "batch_call_tools", "ask"} {
		out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
			map[string]any{"name": name, "arguments": map[string]any{}})
		if out.Dispatched {
			t.Errorf("Call(%q) dispatched, want the recursive-target refusal", name)
			continue
		}
		if !out.Result.IsError {
			t.Errorf("Call(%q) isError = false, want true", name)
		}
		body, marshalErr := json.Marshal(out.Result.StructuredContent)
		if marshalErr != nil {
			t.Fatalf("marshal structured content: %v", marshalErr)
		}
		if !strings.Contains(string(body), "recursive_target") {
			t.Errorf("Call(%q) result lacks the recursive-target reason: %s", name, body)
		}
	}
}

// TestCallUnknownToolSuggests proves an unknown name answers
// mcp_router_unknown_tool with the closest registered names.
func TestCallUnknownToolSuggests(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
		map[string]any{"name": "find_cod", "arguments": map[string]any{}})
	if out.Dispatched {
		t.Fatal("Call() dispatched an unknown tool, want the unknown-tool error")
	}
	body, marshalErr := json.Marshal(out.Result.StructuredContent)
	if marshalErr != nil {
		t.Fatalf("marshal structured content: %v", marshalErr)
	}
	text := string(body)
	if !strings.Contains(text, "mcp_router_unknown_tool") {
		t.Errorf("Call() result lacks the unknown-tool code: %s", text)
	}
	if !strings.Contains(text, "find_code") {
		t.Errorf("Call() result lacks the find_code suggestion: %s", text)
	}
}

// TestCallValidatesTargetArguments proves a schema-violating target call
// answers mcp_router_invalid_arguments with field errors and the argument
// names, and never reaches the Dispatcher.
func TestCallValidatesTargetArguments(t *testing.T) {
	t.Parallel()

	called := false
	engine := testEngine()
	out := engine.Call(context.Background(), Request{Dispatch: func(context.Context, string, map[string]any) (any, error) {
		called = true
		return nil, nil
	}}, map[string]any{"name": "count_repositories_by_language", "arguments": map[string]any{}})
	if out.Dispatched || called {
		t.Fatal("Call() dispatched schema-invalid arguments, want the invalid-arguments error")
	}
	body, marshalErr := json.Marshal(out.Result.StructuredContent)
	if marshalErr != nil {
		t.Fatalf("marshal structured content: %v", marshalErr)
	}
	text := string(body)
	for _, want := range []string{"mcp_router_invalid_arguments", "field_errors", "argument_names", "schema_hint", "find_tool"} {
		if !strings.Contains(text, want) {
			t.Errorf("Call() result lacks %q: %s", want, text)
		}
	}
}

// TestCallInvalidArgumentsEchoIsCapped proves the bounded inline recovery
// contract (eshu-hq/eshu-mcp#73, #109): a schema-invalid call does not echo
// the full 22-property input_schema; it echoes only the failing field's schema
// definition plus a bounded example, argument names capped at maxArgumentNames,
// and a find_tool pointer, staying well under 4KB.
func TestCallInvalidArgumentsEchoIsCapped(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	// get_supply_chain_impact_inventory declares 22 arguments with typed
	// schemas and descriptions; the full schema echo was >= 4KB.
	out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
		map[string]any{
			"name":      "get_supply_chain_impact_inventory",
			"arguments": map[string]any{"limit": "not-an-integer"},
		})
	if out.Dispatched {
		t.Fatal("Call() dispatched schema-invalid arguments, want the invalid-arguments error")
	}
	body, marshalErr := json.Marshal(out.Result.StructuredContent)
	if marshalErr != nil {
		t.Fatalf("marshal structured content: %v", marshalErr)
	}
	text := string(body)
	// The full input_schema is never echoed; only the failing field's schema
	// travels inline alongside a bounded example and the find_tool pointer.
	if strings.Contains(text, `"input_schema"`) {
		t.Errorf("Call() result still echoes full input_schema: %s", text)
	}
	for _, want := range []string{"failing_field_schemas", "example", "argument_names", "schema_hint", "find_tool"} {
		if !strings.Contains(text, want) {
			t.Errorf("Call() result lacks %q: %s", want, text)
		}
	}
	// The bounded inline recovery payload stays far smaller than the full
	// 22-property schema (>= 4KB for this tool alone).
	if len(body) >= 4096 {
		t.Errorf("Call() result is %d bytes, want the bounded echo under 4KB: %s", len(body), text)
	}
}

// TestSchemaArgumentNamesCapsAndSorts proves the argument-name echo is
// deterministic (alphabetical) and capped at maxArgumentNames, so a tool
// with a long property list never echoes more than the cap.
func TestSchemaArgumentNamesCapsAndSorts(t *testing.T) {
	t.Parallel()

	properties := map[string]any{}
	for i := 0; i < maxArgumentNames+10; i++ {
		properties[fmt.Sprintf("arg_%03d", i)] = map[string]any{"type": "string"}
	}
	names := schemaArgumentNames(map[string]any{"type": "object", "properties": properties})
	if len(names) != maxArgumentNames {
		t.Fatalf("schemaArgumentNames() = %d names, want %d", len(names), maxArgumentNames)
	}
	if names[0] != "arg_000" {
		t.Errorf("schemaArgumentNames()[0] = %q, want arg_000", names[0])
	}
	if names[maxArgumentNames-1] != fmt.Sprintf("arg_%03d", maxArgumentNames-1) {
		t.Errorf("schemaArgumentNames() tail = %q, want the alphabetical cap", names[maxArgumentNames-1])
	}

	if got := schemaArgumentNames(nil); got != nil {
		t.Errorf("schemaArgumentNames(nil) = %v, want nil", got)
	}
	if got := schemaArgumentNames(map[string]any{"type": "object"}); got != nil {
		t.Errorf("schemaArgumentNames(no properties) = %v, want nil", got)
	}
}

// TestCallRejectsLongName proves an over-long tool name is rejected with a
// fixed error that does not echo it.
func TestCallRejectsLongName(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	long := strings.Repeat("x", MaxToolNameBytes+1)
	out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
		map[string]any{"name": long, "arguments": map[string]any{}})
	if out.Dispatched {
		t.Fatal("Call() dispatched an over-long name, want rejection")
	}
	body, marshalErr := json.Marshal(out.Result.StructuredContent)
	if marshalErr != nil {
		t.Fatalf("marshal structured content: %v", marshalErr)
	}
	if strings.Contains(string(body), long) {
		t.Error("Call() result echoes the over-long name, want the fixed error")
	}
}

// TestFindValidatesBeforeRankerGate proves schema, bound, and blank-intent
// failures answer invalid_arguments even though no ranker is configured.
func TestFindValidatesBeforeRankerGate(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	cases := map[string]map[string]any{
		"missing intent": {},
		"blank intent":   {"intent": "   "},
		"oversize":       {"intent": strings.Repeat("x", MaxIntentBytes+1)},
		"bad anchor":     {"intent": "find repos", "anchors": map[string]any{"bogus": "x"}},
	}
	for name, args := range cases {
		result := engine.Find(context.Background(), Request{}, args)
		if !result.IsError {
			t.Errorf("Find(%s) isError = false, want true", name)
			continue
		}
		body, marshalErr := json.Marshal(result.StructuredContent)
		if marshalErr != nil {
			t.Fatalf("marshal structured content: %v", marshalErr)
		}
		if !strings.Contains(string(body), "mcp_router_invalid_arguments") {
			t.Errorf("Find(%s) lacks the invalid-arguments code: %s", name, body)
		}
	}
}

// TestFindWithoutRankerIsUnavailable proves a valid find_tool request on a
// ranker-less server answers the exact ranker-unavailable error.
func TestFindWithoutRankerIsUnavailable(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	result := engine.Find(context.Background(), Request{}, map[string]any{"intent": "find dead code"})
	body, marshalErr := json.Marshal(result.StructuredContent)
	if marshalErr != nil {
		t.Fatalf("marshal structured content: %v", marshalErr)
	}
	if !strings.Contains(string(body), "mcp_router_ranker_unavailable") {
		t.Errorf("Find() result lacks the ranker-unavailable code: %s", body)
	}
}

// TestAdvertiseSurfaces proves every tool surface advertises the pinned set:
// the full registry, the router tools, or the core DevSecOps set plus the
// router tools.
func TestAdvertiseSurfaces(t *testing.T) {
	t.Parallel()

	all := registry.Definitions()
	if got := Advertise(all, SurfaceFull); len(got) != 230 {
		t.Errorf("Advertise(full) = %d tools, want 230", len(got))
	}
	routerTools := Advertise(all, SurfaceRouter)
	if len(routerTools) != 3 || routerTools[0].Name != "find_tool" || routerTools[1].Name != "call_tool" || routerTools[2].Name != "batch_call_tools" {
		t.Errorf("Advertise(router) = %v, want [find_tool call_tool batch_call_tools]", toolNames(routerTools))
	}
	core := Advertise(all, SurfaceCoreRouter)
	coreCount := len(registry.CoreRouterNames())
	if len(core) != coreCount+3 {
		t.Errorf("Advertise(core_router) = %d tools, want %d core + 3 router tools", len(core), coreCount)
	}
	if core[coreCount].Name != "find_tool" || core[coreCount+1].Name != "call_tool" || core[coreCount+2].Name != "batch_call_tools" {
		t.Errorf("Advertise(core_router) tail = %v, want the router tools", toolNames(core[coreCount:]))
	}
	coreSet := make(map[string]bool, coreCount)
	for _, tool := range core[:coreCount] {
		if tool.Name == "find_tool" || tool.Name == "call_tool" || tool.Name == "batch_call_tools" {
			t.Errorf("Advertise(core_router) head contains router tool %q", tool.Name)
		}
		coreSet[tool.Name] = true
	}
	for _, flagship := range []string{
		"find_code",
		"get_index_status",
		"count_supply_chain_impact_findings",
		"count_security_findings",
		"investigate_host_blast_radius",
		"correlate_cve_end_to_end",
		"trace_repo_to_infrastructure",
		"get_devsecops_posture",
	} {
		if !coreSet[flagship] {
			t.Errorf("Advertise(core_router) missing flagship tool %q (got %v)", flagship, toolNames(core[:coreCount]))
		}
	}
}

// TestInterceptsNamesRouterTools proves only the router tools route through
// the Host.
func TestInterceptsNamesRouterTools(t *testing.T) {
	t.Parallel()

	if !Intercepts(FindToolName) || !Intercepts(CallToolName) || !Intercepts(BatchCallToolName) {
		t.Error("Intercepts() misses a router tool, want all three intercepted")
	}
	if Intercepts("find_code") || Intercepts("ask") {
		t.Error("Intercepts() claims a registry tool, want registry tools dispatched directly")
	}
}

func toolNames(tools []registry.ToolDefinition) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	return names
}

// TestCallAnalyzeCodeRelationshipsEntityIDWithoutTarget proves call_tool
// accepts analyze_code_relationships with entity_id and no target, passing
// entity_id through to dispatch verbatim.
func TestCallAnalyzeCodeRelationshipsEntityIDWithoutTarget(t *testing.T) {
	t.Parallel()

	engine := testEngine()
	var gotName string
	var gotArgs map[string]any
	out := engine.Call(t.Context(), Request{
		Dispatch: func(_ context.Context, name string, args map[string]any) (any, error) {
			gotName = name
			gotArgs = args
			return map[string]any{"ok": true}, nil
		},
	}, map[string]any{
		"name": "analyze_code_relationships",
		"arguments": map[string]any{
			"query_type": "find_callers",
			"entity_id":  "content-entity:repo-1:fn:handleOrder",
		},
	})
	if !out.Dispatched || out.Err != nil {
		t.Fatalf("Call() dispatched=%v err=%v result=%+v, want dispatched without error", out.Dispatched, out.Err, out.Result)
	}
	if gotName != "analyze_code_relationships" {
		t.Errorf("dispatched tool = %q, want analyze_code_relationships", gotName)
	}
	if gotArgs["entity_id"] != "content-entity:repo-1:fn:handleOrder" {
		t.Errorf("dispatched entity_id = %#v, want content-entity:repo-1:fn:handleOrder", gotArgs["entity_id"])
	}
	if _, hasTarget := gotArgs["target"]; hasTarget {
		t.Errorf("dispatched args unexpectedly synthesized target: %#v", gotArgs)
	}
}
