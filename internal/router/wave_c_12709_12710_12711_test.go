// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
)

// TestWaveCQueryParityValidation pins edge validation for the Wave C query
// parity arguments (eshu-hq/eshu#12709, #12710, #12711; Part of
// eshu-hq/eshu#12639): cursor/org/include_stubs accept their declared shapes,
// verbs enforces its closed 7-verb enum with maxItems 16, exclude_tools
// enforces string elements with maxItems 32, and the closed ecosystem schema
// rejects undeclared keys.
func TestWaveCQueryParityValidation(t *testing.T) {
	t.Parallel()

	schemaOf := func(tool string) any {
		t.Helper()
		def, ok := registry.Definition(tool)
		if !ok {
			t.Fatalf("Definition(%s) missing", tool)
		}
		return def.InputSchema
	}

	edgesSchema := schemaOf("list_relationship_edges")
	if errs := router.ValidateArguments(edgesSchema, map[string]any{
		"verb": "DEPENDS_ON", "limit": 50, "cursor": "eyJ2IjoxfQ",
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(edges cursor) = %v, want valid", errs)
	}
	if errs := router.ValidateArguments(edgesSchema, map[string]any{
		"verb": "DEPENDS_ON", "cursor": 123,
	}); len(errs) == 0 {
		t.Error("ValidateArguments(edges int cursor) succeeded, want type error")
	}
	if errs := router.ValidateArguments(edgesSchema, map[string]any{
		"cursor": "eyJ2IjoxfQ",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(edges without verb) succeeded, want required error")
	}

	reposSchema := schemaOf("list_indexed_repositories")
	if errs := router.ValidateArguments(reposSchema, map[string]any{
		"limit": 50, "name": "api", "org": "eshu-hq", "include_stubs": true,
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(repos org+stubs) = %v, want valid", errs)
	}
	if errs := router.ValidateArguments(reposSchema, map[string]any{
		"org": 42,
	}); len(errs) == 0 {
		t.Error("ValidateArguments(repos int org) succeeded, want type error")
	}
	if errs := router.ValidateArguments(reposSchema, map[string]any{
		"include_stubs": "true",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(repos string include_stubs) succeeded, want type error")
	}

	graphSchema := schemaOf("get_ecosystem_dependency_graph")
	if errs := router.ValidateArguments(graphSchema, map[string]any{
		"scope":         "connected",
		"org":           "eshu-hq",
		"include_stubs": false,
		"verbs":         []any{"DEPENDS_ON", "SATISFIED_BY", "USES_MODULE"},
		"exclude_tools": []any{"kustomize", "helm"},
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(graph wave-c filters) = %v, want valid", errs)
	}
	if errs := router.ValidateArguments(graphSchema, map[string]any{
		"verbs": []any{"DEPENDS_ON", "RUNS_ON"},
	}); len(errs) == 0 {
		t.Error("ValidateArguments(graph unknown verb) succeeded, want enum error")
	}
	tooManyVerbs := make([]any, 17)
	for i := range tooManyVerbs {
		tooManyVerbs[i] = "DEPENDS_ON"
	}
	if errs := router.ValidateArguments(graphSchema, map[string]any{
		"verbs": tooManyVerbs,
	}); len(errs) == 0 {
		t.Error("ValidateArguments(graph 17 verbs) succeeded, want maxItems error")
	}
	if errs := router.ValidateArguments(graphSchema, map[string]any{
		"verbs": []any{"DEPENDS_ON", 42},
	}); len(errs) == 0 {
		t.Error("ValidateArguments(graph non-string verb) succeeded, want type error")
	}
	tooManyTools := make([]any, 33)
	for i := range tooManyTools {
		tooManyTools[i] = "helm"
	}
	if errs := router.ValidateArguments(graphSchema, map[string]any{
		"exclude_tools": tooManyTools,
	}); len(errs) == 0 {
		t.Error("ValidateArguments(graph 33 exclude_tools) succeeded, want maxItems error")
	}
	if errs := router.ValidateArguments(graphSchema, map[string]any{
		"include_stubs": "false",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(graph string include_stubs) succeeded, want type error")
	}
	if errs := router.ValidateArguments(graphSchema, map[string]any{
		"verb": "DEPENDS_ON",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(graph undeclared key) succeeded, want additionalProperties error")
	}
}
