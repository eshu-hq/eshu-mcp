// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"testing"
)

// TestEcosystemDependencyGraphCoversRouteReadKeys pins the eshu-hq/eshu#12675
// closed-world schema contract for get_ecosystem_dependency_graph: empty
// required list, optional enum string "scope" (platform|connected|all, default
// connected), optional string array "match" (maxItems 32), optional boolean
// "include_summaries" (default true), additionalProperties: false, no
// top-level anyOf/oneOf, and no unsupported maxLength keyword.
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
	assertDeclaresOptionalStringArray(t, tool, "match")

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
	if len(props) != 3 {
		t.Errorf("Definition(%s) declares %d properties, want 3 (scope, match, include_summaries)", name, len(props))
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
