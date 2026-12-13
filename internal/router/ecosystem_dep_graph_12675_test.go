// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"slices"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

func TestEcosystemDependencyGraph12675SchemaTitleReadinessAndRanking(t *testing.T) {
	t.Parallel()

	const tool = "get_ecosystem_dependency_graph"
	def, ok := registry.Definition(tool)
	if !ok {
		t.Fatalf("Definition(%s) missing", tool)
	}
	if def.Title != "Get Ecosystem Dependency Graph" {
		t.Errorf("%s title = %q, want %q", tool, def.Title, "Get Ecosystem Dependency Graph")
	}

	// Empty arguments and all valid optional combinations accepted.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{}); len(errs) != 0 {
		t.Errorf("ValidateArguments({}) = %v, want valid", errs)
	}
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"scope":             "platform",
		"match":             []any{"terraform-stack-*", "api-node-*"},
		"include_summaries": false,
		"include_edges":     false,
		"limit":             500,
		"cursor":            "eyJuYW1lIjoib3JkZXJzLWFwaSIsImlkIjoicmVwby0xIn0",
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(full valid args) = %v, want valid", errs)
	}
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"limit":         1,
		"include_edges": true,
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(limit=1, include_edges=true) = %v, want valid", errs)
	}

	// Out-of-range and wrong-typed limit rejected.
	for _, badLimit := range []any{0, -1, 501, 1000, "200", 12.5} {
		if errs := router.ValidateArguments(def.InputSchema, map[string]any{
			"limit": badLimit,
		}); len(errs) == 0 {
			t.Errorf("ValidateArguments(limit=%#v) succeeded, want range/type error", badLimit)
		}
	}

	// Non-string cursor rejected.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"cursor": 123,
	}); len(errs) == 0 {
		t.Error("ValidateArguments(int cursor) succeeded, want type error")
	}

	// Non-boolean include_edges rejected.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"include_edges": "false",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(string include_edges) succeeded, want type error")
	}

	// Invalid scope enum rejected.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"scope": "invalid",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(invalid scope) succeeded, want enum error")
	}

	// Non-string match elements rejected.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"match": []any{"svc-*", 42},
	}); len(errs) == 0 {
		t.Error("ValidateArguments(non-string match element) succeeded, want type error")
	}

	// Over-limit match patterns (>32) rejected via maxItems.
	tooMany := make([]any, 33)
	for i := range tooMany {
		tooMany[i] = "repo-*"
	}
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"match": tooMany,
	}); len(errs) == 0 {
		t.Error("ValidateArguments(33 match patterns) succeeded, want maxItems error")
	}

	// Non-boolean include_summaries rejected.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"include_summaries": "true",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(string include_summaries) succeeded, want type error")
	}

	// Closed-world schema rejects undeclared keys.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"unexpected_key": "x",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(unexpected_key) succeeded, want additionalProperties refusal")
	}

	// Collector readiness maps to git (same family as repository graph reads).
	kinds := router.ToolCollectorKinds(tool)
	if !slices.Equal(kinds, []string{"git"}) {
		t.Errorf("ToolCollectorKinds(%s) = %v, want [git]", tool, kinds)
	}
	if got := router.ResolveToolReadiness(tool, router.ReadinessSnapshot{"git": router.ReadinessLive}); got != router.ReadinessLive {
		t.Errorf("ResolveToolReadiness(git=live) = %q, want live", got)
	}
	if got := router.ResolveToolReadiness(tool, router.ReadinessSnapshot{"git": router.ReadinessDisabled}); got != router.ReadinessDisabled {
		t.Errorf("ResolveToolReadiness(git=disabled) = %q, want disabled", got)
	}

	// Seeded ranker surfaces get_ecosystem_dependency_graph at #1 for discovery intents.
	tools := registry.Definitions()
	ranker := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }
	for _, intent := range []string{
		"ecosystem dependency graph",
		"offline sync ecosystem dependency graph",
		"cross-repo dependency graph",
	} {
		candidates, err := ranker.Rank(
			context.Background(),
			router.Query{Intent: intent, Limit: 5},
			tools,
			allow,
		)
		if err != nil {
			t.Fatalf("Rank(%q) error = %v", intent, err)
		}
		if len(candidates) == 0 || candidates[0].Name != tool {
			var names []string
			for _, c := range candidates {
				names = append(names, c.Name)
			}
			t.Errorf("Rank(%q) top-5 = %v, want %q at rank #1", intent, names, tool)
		}
	}
}
