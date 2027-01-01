// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestRulePackToolsDiscovery proves the seeded catalog ranks each rule-pack
// tool first for its intents, and that neither tool is tied to a collector, so
// a disabled collector never downranks it (eshu-hq/eshu#13812).
func TestRulePackToolsDiscovery(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	catalog := registry.RouterCatalog()
	r := rank.New(tools, catalog)
	allow := func(string) bool { return true }

	intents := map[string][]string{
		"list_rule_packs":    {"show me the active rule packs", "which correlation packs are installed"},
		"describe_rule_pack": {"what does this rule pack do", "which rule pack wrote this edge"},
	}
	for tool, extra := range intents {
		if kinds := router.ToolCollectorKinds(tool); len(kinds) != 0 {
			t.Errorf("ToolCollectorKinds(%s) = %v, want none", tool, kinds)
		}
		seeded := catalog[tool].Intents
		for i, intent := range append(append([]string(nil), seeded...), extra...) {
			got, err := r.Rank(context.Background(), router.Query{Intent: intent, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", intent, err)
			}
			names := make([]string, 0, len(got))
			found := false
			for _, candidate := range got {
				names = append(names, candidate.Name)
				found = found || candidate.Name == tool
			}
			if i < len(seeded) && (len(names) == 0 || names[0] != tool) {
				t.Errorf("Rank(%q) = %v, want %s first", intent, names, tool)
			}
			if !found {
				t.Errorf("Rank(%q) = %v, want %s included", intent, names, tool)
			}
		}
	}
}

func TestRulePackArgumentValidation(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		tool  string
		valid []map[string]any
		bad   map[string]map[string]any
	}{
		{
			tool: "list_rule_packs",
			valid: []map[string]any{
				{},
				{"limit": float64(500), "offset": float64(0), "source": "external", "domain": "d", "status": "active", "fields": []any{"name"}},
			},
			bad: map[string]map[string]any{
				"limit above maximum": {"limit": float64(501)},
				"limit below minimum": {"limit": float64(0)},
				"negative offset":     {"offset": float64(-1)},
				"non-string status":   {"status": true},
				"unknown key":         {"name": "p"},
			},
		},
		{
			tool:  "describe_rule_pack",
			valid: []map[string]any{{"name": "p"}, {"name": "p", "fields": []any{"rules"}}},
			bad: map[string]map[string]any{
				"missing name":    {},
				"non-string name": {"name": float64(1)},
				"unknown key":     {"name": "p", "version": "1"},
			},
		},
	} {
		definition, ok := registry.Definition(tc.tool)
		if !ok {
			t.Fatalf("Definition(%s) missing", tc.tool)
		}
		for _, args := range tc.valid {
			if errs := router.ValidateArguments(definition.InputSchema, args); len(errs) != 0 {
				t.Errorf("ValidateArguments(%s, %v) = %v, want none", tc.tool, args, errs)
			}
		}
		for name, args := range tc.bad {
			if errs := router.ValidateArguments(definition.InputSchema, args); len(errs) == 0 {
				t.Errorf("ValidateArguments(%s, %s) accepted %v", tc.tool, name, args)
			}
		}
	}
}
