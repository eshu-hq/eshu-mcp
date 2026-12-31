// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp

import (
	"reflect"
	"strings"
	"testing"
)

// TestFindChangeSurfaceDeclaresOptionalTargetType pins eshu-mcp#185:
// find_change_surface declares optional target_type matching
// investigate_change_surface's resolver enum while keeping required ["target"]
// and no top-level anyOf/oneOf.
func TestFindChangeSurfaceDeclaresOptionalTargetType(t *testing.T) {
	t.Parallel()

	tool, ok := Definition("find_change_surface")
	if !ok {
		t.Fatal("Definition(find_change_surface) missing")
	}
	investigate, ok := Definition("investigate_change_surface")
	if !ok {
		t.Fatal("Definition(investigate_change_surface) missing")
	}

	assertNoAnyOf(t, tool)
	assertRequired(t, "find_change_surface", []string{"target"})
	assertDeclaresOptionalString(t, tool, "target_type")

	if !strings.Contains(tool.Description, "target is required") {
		t.Errorf("find_change_surface description %q missing %q", tool.Description, "target is required")
	}

	findProps := schemaProperties(t, tool)
	invProps := schemaProperties(t, investigate)
	findTargetType, ok := findProps["target_type"].(map[string]any)
	if !ok {
		t.Fatalf("find_change_surface target_type property = %T, want map[string]any", findProps["target_type"])
	}
	invTargetType, ok := invProps["target_type"].(map[string]any)
	if !ok {
		t.Fatalf("investigate_change_surface target_type property = %T, want map[string]any", invProps["target_type"])
	}

	if !reflect.DeepEqual(findTargetType, invTargetType) {
		t.Errorf("find_change_surface.target_type = %#v, want exact parity with investigate_change_surface.target_type %#v", findTargetType, invTargetType)
	}
}
