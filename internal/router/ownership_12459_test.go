// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"fmt"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

func TestOwnership12459SchemaBoundsAndExamples(t *testing.T) {
	t.Parallel()

	resolveDef, ok := registry.Definition("resolve_resource_owners")
	if !ok {
		t.Fatal("Definition(resolve_resource_owners) missing")
	}
	if resolveDef.Title != "Resolve Resource Owners" {
		t.Errorf("resolve_resource_owners title = %q, want Resolve Resource Owners", resolveDef.Title)
	}
	resolveSchema, ok := resolveDef.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("resolve_resource_owners schema type = %T, want map[string]any", resolveDef.InputSchema)
	}
	props, ok := resolveSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("resolve_resource_owners properties type = %T, want map[string]any", resolveSchema["properties"])
	}
	resourcesProp, ok := props["resources"].(map[string]any)
	if !ok {
		t.Fatalf("resolve_resource_owners properties.resources type = %T, want map[string]any", props["resources"])
	}
	if _, hasMin := resourcesProp["minItems"]; hasMin {
		t.Error("resolve_resource_owners.resources must omit minItems")
	}

	// Missing required resources fails validation; empty array passes schema
	// validation (core enforces 1..100); >100 items fails maxItems.
	if errs := ValidateArguments(resolveDef.InputSchema, map[string]any{}); len(errs) == 0 {
		t.Error("ValidateArguments(resolve_resource_owners, {}) succeeded, want required error")
	}
	if errs := ValidateArguments(resolveDef.InputSchema, map[string]any{"resources": []any{}}); len(errs) != 0 {
		t.Errorf("ValidateArguments(resolve_resource_owners, empty resources) = %v, want valid (no minItems)", errs)
	}
	overLimit := make([]any, 101)
	for i := range overLimit {
		overLimit[i] = fmt.Sprintf("repo-%d", i)
	}
	if errs := ValidateArguments(resolveDef.InputSchema, map[string]any{"resources": overLimit}); len(errs) == 0 {
		t.Error("ValidateArguments(resolve_resource_owners, 101 items) succeeded, want maxItems error")
	}

	// list_codeowners_ownership allows empty arguments (optional repository_id),
	// omits minItems on repository_ids, and enforces maxItems: 100.
	coDef, ok := registry.Definition("list_codeowners_ownership")
	if !ok {
		t.Fatal("Definition(list_codeowners_ownership) missing")
	}
	if errs := ValidateArguments(coDef.InputSchema, map[string]any{}); len(errs) != 0 {
		t.Errorf("ValidateArguments(list_codeowners_ownership, {}) = %v, want valid for bulk read", errs)
	}
	if errs := ValidateArguments(coDef.InputSchema, map[string]any{
		"repository_ids":      []any{"repo-1", "acme/payments"},
		"owner_ref":           "@acme/platform",
		"after_repository_id": "repo-0",
		"limit":               25,
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(list_codeowners_ownership, bulk args) = %v, want valid", errs)
	}
	if errs := ValidateArguments(coDef.InputSchema, map[string]any{"repository_ids": overLimit}); len(errs) == 0 {
		t.Error("ValidateArguments(list_codeowners_ownership, 101 repository_ids) succeeded, want maxItems error")
	}
}
