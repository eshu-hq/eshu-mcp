// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"testing"
)

// TestEcosystemDependencyGraphCoversRouteReadKeys pins the eshu-hq/eshu#12675,
// #12697, and #12711 closed-world schema contract for
// get_ecosystem_dependency_graph: empty required list, optional enum string
// "scope" (platform|connected|all, default connected), optional string array
// "match" (maxItems 32), optional boolean "include_summaries" (default true),
// optional boolean "include_edges" (default true), optional integer "limit"
// (1..500, default 200), optional string "cursor", optional string "org",
// optional boolean "include_stubs" (default false), optional string array
// "verbs" (closed verb enum, maxItems 16), optional string array
// "exclude_tools" (maxItems 32), additionalProperties: false, no top-level
// anyOf/oneOf, and no unsupported maxLength keyword.
func TestEcosystemDependencyGraphCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	const name = "get_ecosystem_dependency_graph"
	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); len(req) != 0 {
		t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
	}
	assertDeclaresOptionalString(t, tool, "scope")
	assertDeclaresOptionalString(t, tool, "cursor")
	assertDeclaresOptionalString(t, tool, "org")
	assertDeclaresOptionalStringArray(t, tool, "match")
	assertDeclaresOptionalStringArray(t, tool, "verbs")
	assertDeclaresOptionalStringArray(t, tool, "exclude_tools")

	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", name, tool.InputSchema)
	}
	if _, hasOneOf := schema["oneOf"]; hasOneOf {
		t.Errorf("Definition(%s) declares top-level oneOf, want none", name)
	}
	if extra, hasExtra := schema["additionalProperties"]; !hasExtra || extra != false {
		t.Errorf("Definition(%s) additionalProperties = %#v (present=%v), want false", name, extra, hasExtra)
	}
	props := schemaProperties(t, tool)
	if len(props) != 11 {
		t.Errorf("Definition(%s) declares %d properties, want 11 (scope, match, include_summaries, include_edges, limit, cursor, org, include_stubs, verbs, exclude_tools, fields)", name, len(props))
	}
	if _, hasFields := props["fields"]; !hasFields {
		t.Errorf("Definition(%s) missing universal fields property", name)
	}

	scopeProp, ok := props["scope"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).scope = %T, want map[string]any", name, props["scope"])
	}
	if scopeProp["default"] != "connected" {
		t.Errorf("Definition(%s).scope default = %#v, want connected", name, scopeProp["default"])
	}
	if !reflect.DeepEqual(scopeProp["enum"], []any{"platform", "connected", "all"}) {
		t.Errorf("Definition(%s).scope enum = %#v, want [platform connected all]", name, scopeProp["enum"])
	}

	matchProp, ok := props["match"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).match = %T, want map[string]any", name, props["match"])
	}
	if matchProp["maxItems"] != float64(32) {
		t.Errorf("Definition(%s).match maxItems = %#v, want 32", name, matchProp["maxItems"])
	}

	incProp, ok := props["include_summaries"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).include_summaries = %T, want map[string]any", name, props["include_summaries"])
	}
	if incProp["type"] != "boolean" || incProp["default"] != true {
		t.Errorf("Definition(%s).include_summaries = %#v, want boolean default=true", name, incProp)
	}

	edgesProp, ok := props["include_edges"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).include_edges = %T, want map[string]any", name, props["include_edges"])
	}
	if edgesProp["type"] != "boolean" || edgesProp["default"] != true {
		t.Errorf("Definition(%s).include_edges = %#v, want boolean default=true", name, edgesProp)
	}

	limitProp, ok := props["limit"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).limit = %T, want map[string]any", name, props["limit"])
	}
	if limitProp["type"] != "integer" || limitProp["minimum"] != float64(1) || limitProp["maximum"] != float64(500) || limitProp["default"] != float64(200) {
		t.Errorf("Definition(%s).limit = %#v, want integer minimum=1 maximum=500 default=200", name, limitProp)
	}

	stubsProp, ok := props["include_stubs"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).include_stubs = %T, want map[string]any", name, props["include_stubs"])
	}
	if stubsProp["type"] != "boolean" || stubsProp["default"] != false {
		t.Errorf("Definition(%s).include_stubs = %#v, want boolean default=false", name, stubsProp)
	}

	verbsProp, ok := props["verbs"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).verbs = %T, want map[string]any", name, props["verbs"])
	}
	if verbsProp["maxItems"] != float64(16) {
		t.Errorf("Definition(%s).verbs maxItems = %#v, want 16", name, verbsProp["maxItems"])
	}
	verbsItems, ok := verbsProp["items"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).verbs items = %T, want map[string]any", name, verbsProp["items"])
	}
	if !reflect.DeepEqual(verbsItems["enum"], []any{"DEPENDS_ON", "DEPLOYS_FROM", "DISCOVERS_CONFIG_IN", "PROVISIONS_DEPENDENCY_FOR", "READS_CONFIG_FROM", "SATISFIED_BY", "USES_MODULE"}) {
		t.Errorf("Definition(%s).verbs items enum = %#v, want the 7-verb closed vocabulary", name, verbsItems["enum"])
	}

	excludeProp, ok := props["exclude_tools"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).exclude_tools = %T, want map[string]any", name, props["exclude_tools"])
	}
	if excludeProp["maxItems"] != float64(32) {
		t.Errorf("Definition(%s).exclude_tools maxItems = %#v, want 32", name, excludeProp["maxItems"])
	}

	for key, rawProp := range props {
		propMap, ok := rawProp.(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s).%s = %T, want map[string]any", name, key, rawProp)
		}
		if _, hasMaxLen := propMap["maxLength"]; hasMaxLen {
			t.Errorf("Definition(%s).%s must not declare unsupported maxLength keyword", name, key)
		}
	}
}
