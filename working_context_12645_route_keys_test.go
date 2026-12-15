// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import "testing"

// TestRepoWorkingContextCoversRouteReadKeys pins the eshu-hq/eshu#12645
// closed-world schema contract for get_repo_working_context: required
// ["repo_id"], optional string "environment", additionalProperties: false,
// no top-level anyOf/oneOf, and no unsupported maxLength keyword.
func TestRepoWorkingContextCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	const name = "get_repo_working_context"
	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	assertRequired(t, name, []string{"repo_id"})
	assertDeclaresOptionalString(t, tool, "environment")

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
		t.Errorf("Definition(%s) declares %d properties, want 3 (repo_id, environment, fields)", name, len(props))
	}
	if _, hasFields := props["fields"]; !hasFields {
		t.Errorf("Definition(%s) missing universal fields property", name)
	}
	for _, key := range []string{"repo_id", "environment"} {
		propMap, ok := props[key].(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s).%s = %T, want map[string]any", name, key, props[key])
		}
		if propMap["type"] != "string" {
			t.Errorf("Definition(%s).%s type = %#v, want string", name, key, propMap["type"])
		}
		if _, hasMaxLen := propMap["maxLength"]; hasMaxLen {
			t.Errorf("Definition(%s).%s must not declare unsupported maxLength keyword", name, key)
		}
	}
}
