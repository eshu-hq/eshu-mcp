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

func TestWorkingContext12645SchemaTitleReadinessAndRanking(t *testing.T) {
	t.Parallel()

	const tool = "get_repo_working_context"
	def, ok := registry.Definition(tool)
	if !ok {
		t.Fatalf("Definition(%s) missing", tool)
	}
	if def.Title != "Get Repo Working Context" {
		t.Errorf("%s title = %q, want %q", tool, def.Title, "Get Repo Working Context")
	}

	// Required repo_id accepted with and without optional environment.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{"repo_id": "acme/orders-api"}); len(errs) != 0 {
		t.Errorf("ValidateArguments(repo_id only) = %v, want valid", errs)
	}
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"repo_id":     "acme/orders-api",
		"environment": "prod",
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(repo_id + environment) = %v, want valid", errs)
	}

	// Missing required repo_id rejected.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{}); len(errs) == 0 {
		t.Error("ValidateArguments({}) succeeded, want missing required repo_id error")
	}

	// Closed-world schema rejects undeclared keys.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"repo_id":        "acme/orders-api",
		"unexpected_key": "x",
	}); len(errs) == 0 {
		t.Error("ValidateArguments(unexpected_key) succeeded, want additionalProperties refusal")
	}

	// Non-string environment rejected.
	if errs := router.ValidateArguments(def.InputSchema, map[string]any{
		"repo_id":     "acme/orders-api",
		"environment": 42,
	}); len(errs) == 0 {
		t.Error("ValidateArguments(non-string environment) succeeded, want type error")
	}

	// Collector readiness maps to git (same family as get_repo_story / get_repo_context).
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

	// Seeded ranker surfaces get_repo_working_context at #1 for working-context intents.
	tools := registry.Definitions()
	ranker := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }
	for _, intent := range []string{
		"repository working context",
		"bounded repo context for hub repository",
	} {
		candidates, err := ranker.Rank(
			context.Background(),
			router.Query{Intent: intent, Anchors: router.Anchors{RepoID: "repo-hub"}, Limit: 5},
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
