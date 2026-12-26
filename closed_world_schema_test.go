// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp

import (
	"testing"
)

// Closed-world schema markers (eshu-hq/eshu-mcp#86, #80): the router pair
// declares additionalProperties: false so a call_tool/find_tool request with
// an undeclared key is refused by the validator naming the key. The three
// whole-map pass-through tools (#80) declare top-level additionalProperties:
// true so they stay open when the remaining target tools close. Target tools
// keep open-world tolerance until the follow-up closure lands.
func TestRouterPairDeclaresClosedWorld(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"find_tool", "call_tool", "batch_call_tools"} {
		var found bool
		for _, tool := range RouterTools() {
			if tool.Name != name {
				continue
			}
			found = true
			schema, ok := tool.InputSchema.(map[string]any)
			if !ok {
				t.Fatalf("RouterTools(%s) schema = %T, want object map", name, tool.InputSchema)
			}
			extra, ok := schema["additionalProperties"]
			if !ok {
				t.Errorf("RouterTools(%s) omits additionalProperties, want false", name)
				continue
			}
			if extra != false {
				t.Errorf("RouterTools(%s) additionalProperties = %#v, want false", name, extra)
			}
		}
		if !found {
			t.Errorf("RouterTools(%s) missing", name)
		}
	}
}

// TestRouterPairCoversRouteReadKeys proves the router pair's closed schemas
// declare every key their handlers read, so closed-world rejection cannot
// refuse a key the route needs. call_tool reads name and arguments; find_tool
// reads intent, name, anchors, and limit.
func TestRouterPairCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"find_tool":        {"intent", "name", "anchors", "limit"},
		"call_tool":        {"name", "arguments"},
		"batch_call_tools": {"calls"},
	}
	for _, tool := range RouterTools() {
		want, ok := cases[tool.Name]
		if !ok {
			continue
		}
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("RouterTools(%s) schema = %T, want object map", tool.Name, tool.InputSchema)
		}
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("RouterTools(%s) properties = %T, want object map", tool.Name, schema["properties"])
		}
		for _, key := range want {
			if _, ok := properties[key]; !ok {
				t.Errorf("RouterTools(%s) does not declare route-read key %q", tool.Name, key)
			}
		}
	}
}

// TestPassThroughToolsDeclareOpenWorld pins eshu-hq/eshu-mcp#80: the three
// whole-map pass-through tools (explain_dependency_path, get_file_lines,
// list_runtime_version_declarations) carry explicit top-level
// additionalProperties: true, keeping them open when target schemas close.
func TestPassThroughToolsDeclareOpenWorld(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"explain_dependency_path",
		"get_file_lines",
		"list_runtime_version_declarations",
	} {
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s) schema = %T, want object map", name, tool.InputSchema)
		}
		extra, ok := schema["additionalProperties"]
		if !ok {
			t.Errorf("Definition(%s) omits additionalProperties, want true", name)
			continue
		}
		if extra != true {
			t.Errorf("Definition(%s) additionalProperties = %#v, want true", name, extra)
		}
	}
}
