// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"reflect"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestFindToolDiscoversKnowledgeVault12264Tools proves the seeded
// router_catalog ranks each eshu-hq/eshu#12264 tool into the top 5 for its
// upstream intent phrases, and verifies readiness collector-kind mapping.
func TestFindToolDiscoversKnowledgeVault12264Tools(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []struct {
		intent   string
		wantTool string
	}{
		{"vault inventory", "list_vault_inventory"},
		{"vault auth roles and policies", "list_vault_inventory"},
		{"list jira work items", "list_work_items"},
		{"get jira work item detail", "get_work_item_detail"},
		{"search documentation", "search_documentation"},
		{"find confluence runbook", "search_documentation"},
	}
	for _, tc := range cases {
		got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Limit: 5}, tools, allow)
		if err != nil {
			t.Fatalf("Rank(%q) error = %v", tc.intent, err)
		}
		found := false
		names := make([]string, 0, len(got))
		for _, cand := range got {
			names = append(names, cand.Name)
			if cand.Name == tc.wantTool {
				found = true
			}
		}
		if !found {
			t.Errorf("Rank(%q) top-5 = %v, want %q included", tc.intent, names, tc.wantTool)
		}
	}

	readinessCases := map[string][]string{
		"list_vault_inventory": {"vault_live"},
		"list_work_items":      {"jira"},
		"get_work_item_detail": {"jira"},
		"search_documentation": {"documentation"},
	}
	for toolName, wantKinds := range readinessCases {
		if got := router.ToolCollectorKinds(toolName); !reflect.DeepEqual(got, wantKinds) {
			t.Errorf("ToolCollectorKinds(%s) = %v, want %v", toolName, got, wantKinds)
		}
	}
}
