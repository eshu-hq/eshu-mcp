// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallKnowledgeVault12264ValidAndInvalid proves routed call_tool dispatches
// valid shapes for the four new and seven filter-upgraded eshu-hq/eshu#12264
// tools, and refuses out-of-enum entity_kind, out-of-bound limit, wrong-typed
// filters, and missing work_item_key with mcp_router_invalid_arguments before
// dispatch.
func TestCallKnowledgeVault12264ValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	valid := []struct {
		tool string
		args map[string]any
	}{
		{"list_vault_inventory", map[string]any{"scope_id": "scope:vault:1", "entity_kind": "acl_policy", "policy_name": "payments-read", "limit": 50}},
		{"list_work_items", map[string]any{"project_key": "PLAT", "status": "In Progress", "epic_key": "PLAT-1", "q": "vault", "limit": 25}},
		{"get_work_item_detail", map[string]any{"work_item_key": "PLAT-42", "scope_id": "scope:jira:1", "provider": "jira"}},
		{"search_documentation", map[string]any{"q": "runbook", "source_system": "confluence", "space_key": "OPS", "document_class": "runbook", "limit": 20}},
		{"list_secrets_iam_identity_trust_chains", map[string]any{"scope_id": "scope:1", "vault_role": "payments-api", "vault_mount": "auth/kubernetes", "vault_policy": "payments-read", "kv_path": "payments/db", "capability": "read"}},
		{"list_secrets_iam_secret_access_paths", map[string]any{"scope_id": "scope:1", "vault_role": "payments-api", "vault_mount": "secret/", "vault_policy": "payments-read", "kv_path": "payments/db", "capability": "read"}},
		{"list_cloud_resource_inventory", map[string]any{"provider": "gcp", "project_id": "proj-1", "resource_type": "gcp_cloud_run_service", "region": "us-central1", "q": "payments"}},
		{"list_cloud_resources", map[string]any{"provider": "gcp", "project_id": "proj-1", "subscription_id": "sub-1"}},
		{"count_cloud_resources", map[string]any{"provider": "azure", "subscription_id": "sub-1", "group_by": "resource_type"}},
		{"list_documentation_facts", map[string]any{"source_system": "confluence", "space_key": "OPS", "document_class": "runbook"}},
		{"list_documentation_findings", map[string]any{"source_system": "git", "space_key": "PLAT", "document_class": "adr"}},
	}
	for _, tc := range valid {
		out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
			map[string]any{"name": tc.tool, "arguments": tc.args})
		if !out.Dispatched {
			body, err := json.Marshal(out.Result.StructuredContent)
			if err != nil {
				t.Fatalf("marshal structured content: %v", err)
			}
			t.Fatalf("Call(%s, %#v) Dispatched = false: %s", tc.tool, tc.args, body)
		}
	}

	invalid := []struct {
		tool      string
		args      map[string]any
		wantField string
	}{
		{"list_vault_inventory", map[string]any{"entity_kind": "secret_value"}, "entity_kind"},
		{"list_vault_inventory", map[string]any{"limit": 0}, "limit"},
		{"list_vault_inventory", map[string]any{"limit": 201}, "limit"},
		{"list_work_items", map[string]any{"limit": 0}, "limit"},
		{"list_work_items", map[string]any{"limit": 201}, "limit"},
		{"get_work_item_detail", map[string]any{}, "work_item_key"},
		{"search_documentation", map[string]any{"limit": 0}, "limit"},
		{"search_documentation", map[string]any{"limit": 201}, "limit"},
		{"search_documentation", map[string]any{"space_key": 42}, "space_key"},
		{"list_secrets_iam_identity_trust_chains", map[string]any{"vault_role": 123}, "vault_role"},
		{"list_cloud_resource_inventory", map[string]any{"q": 99}, "q"},
		{"list_cloud_resources", map[string]any{"project_id": true}, "project_id"},
	}
	for _, tc := range invalid {
		text := invalidArgumentsBody(t, callMissingArgs(t, engine, tc.tool, tc.args))
		if !strings.Contains(text, tc.wantField) {
			t.Errorf("Call(%s, %#v) field errors lack %q: %s", tc.tool, tc.args, tc.wantField, text)
		}
	}
}
