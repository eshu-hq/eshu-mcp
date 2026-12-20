// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"sort"
	"testing"
)

// knowledgeVault12264Schemas pins the upstream eshu#12264 (dabf57564bb7)
// censusToolSchemaSnapshot property sets and required lists (excluding the
// uniform core-side fields projection property) for the four new tools and
// seven filter-upgraded tools. eshu-mcp#141 adds the eshu#12976
// attributes/attribute_prefix filters and count_cloud_resources.offset;
// eshu-mcp#144 adds the eshu#13059 count_cloud_resources.include_catalog.
var knowledgeVault12264Schemas = []struct {
	name       string
	properties []string
	required   []string
}{
	{
		"list_vault_inventory",
		[]string{
			"capability", "cursor", "entity_kind", "kv_path", "limit",
			"mount_path", "namespace", "policy_name", "role_name",
			"scope_id", "vault_cluster_id",
		},
		nil,
	},
	{
		"list_work_items",
		[]string{
			"component", "cursor", "epic_key", "issue_type", "label",
			"limit", "linked_repository_id", "priority", "project_key",
			"provider", "q", "scope_id", "sprint_name", "sprint_state", "status",
		},
		nil,
	},
	{
		"get_work_item_detail",
		[]string{"provider", "scope_id", "work_item_key"},
		[]string{"work_item_key"},
	},
	{
		"search_documentation",
		[]string{
			"cursor", "document_class", "document_id", "fact_kind",
			"generation_id", "limit", "q", "repo", "scope_id", "section_id",
			"service_id", "source_id", "source_system", "space_key",
			"target_id", "target_kind", "updated_since",
		},
		nil,
	},
	{
		"list_secrets_iam_identity_trust_chains",
		[]string{
			"after_chain_id", "capability", "chain_id", "iam_role_fingerprint",
			"kv_path", "limit", "scope_id", "service_account_join_key",
			"state", "vault_mount", "vault_policy", "vault_role",
			"workload_object_id",
		},
		nil,
	},
	{
		"list_secrets_iam_secret_access_paths",
		[]string{
			"after_path_id", "capability", "chain_id", "kv_path", "limit",
			"path_id", "scope_id", "state", "vault_mount",
			"vault_mount_join_key", "vault_policy", "vault_role",
		},
		nil,
	},
	{
		"list_cloud_resource_inventory",
		[]string{
			"account_id", "cursor", "limit", "management_origin", "project_id",
			"provider", "q", "region", "resource_type", "scope_id",
			"subscription_id",
		},
		nil,
	},
	{
		"list_cloud_resources",
		[]string{
			"account_id", "after_id", "after_resource_type", "attribute_prefix",
			"attributes", "limit", "management_origin", "owning_repo_id",
			"project_id", "provider", "q", "region", "resource_type",
			"service_kind", "state", "subscription_id",
		},
		nil,
	},
	{
		"count_cloud_resources",
		[]string{
			"account_id", "attribute_prefix", "attributes", "group_by",
			"include_catalog", "limit", "management_origin", "offset",
			"owning_repo_id", "project_id", "provider", "q", "region",
			"resource_type", "service_kind", "state", "subscription_id",
		},
		nil,
	},
	{
		"list_documentation_facts",
		[]string{
			"cursor", "document_class", "document_id", "fact_kind",
			"generation_id", "limit", "q", "repo", "scope_id", "section_id",
			"service_id", "source_id", "source_system", "space_key",
			"target_id", "target_kind", "updated_since",
		},
		nil,
	},
	{
		"list_documentation_findings",
		[]string{
			"cursor", "document_class", "document_id", "finding_type",
			"freshness_state", "generation_id", "limit", "repo", "scope_id",
			"service_id", "source_id", "source_system", "space_key", "status",
			"target_id", "target_kind", "truth_level", "updated_since",
		},
		nil,
	},
}

// TestKnowledgeVault12264SchemasMatchUpstreamCensus pins the served schemas of
// the four new and seven filter-upgraded eshu-hq/eshu#12264 tools against
// upstream dabf57564bb7, with no top-level anyOf/oneOf.
func TestKnowledgeVault12264SchemasMatchUpstreamCensus(t *testing.T) {
	t.Parallel()

	for _, want := range knowledgeVault12264Schemas {
		tool, ok := Definition(want.name)
		if !ok {
			t.Fatalf("Definition(%s) missing", want.name)
		}
		assertNoAnyOf(t, tool)
		props := schemaProperties(t, tool)
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("Definition(%s) missing universal fields property", want.name)
		}
		got := make([]string, 0, len(props))
		for key := range props {
			if key == "fields" {
				continue
			}
			got = append(got, key)
		}
		sort.Strings(got)
		if !reflect.DeepEqual(got, want.properties) {
			t.Errorf("Definition(%s) properties (excluding fields) = %v, want upstream census %v", want.name, got, want.properties)
		}
		if req := RequiredArguments(want.name); len(req) != len(want.required) || (len(req) > 0 && !reflect.DeepEqual(req, want.required)) {
			t.Errorf("RequiredArguments(%s) = %v, want %v", want.name, req, want.required)
		}
	}
}

// TestKnowledgeVault12264EnumAndLimitBounds pins the closed entity_kind enum
// on list_vault_inventory and the 1..200 (default 50) limit bounds on the
// three new list/search tools.
func TestKnowledgeVault12264EnumAndLimitBounds(t *testing.T) {
	t.Parallel()

	vaultDef, ok := Definition("list_vault_inventory")
	if !ok {
		t.Fatal("Definition(list_vault_inventory) missing")
	}
	entityKind, ok := schemaProperties(t, vaultDef)["entity_kind"].(map[string]any)
	if !ok {
		t.Fatal("list_vault_inventory.entity_kind missing")
	}
	wantKinds := []any{
		"auth_mount", "auth_role", "acl_policy", "secret_engine_mount",
		"kv_metadata", "identity_entity", "identity_alias", "identity_group",
	}
	if !reflect.DeepEqual(entityKind["enum"], wantKinds) {
		t.Errorf("list_vault_inventory.entity_kind enum = %#v, want %#v", entityKind["enum"], wantKinds)
	}

	for _, name := range []string{"list_vault_inventory", "list_work_items", "search_documentation"} {
		def, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		limitProp, ok := schemaProperties(t, def)["limit"].(map[string]any)
		if !ok {
			t.Fatalf("%s.limit missing", name)
		}
		if limitProp["type"] != "integer" || limitProp["default"] != float64(50) || limitProp["minimum"] != float64(1) || limitProp["maximum"] != float64(200) {
			t.Errorf("%s.limit = %#v, want integer default=50 minimum=1 maximum=200", name, limitProp)
		}
	}
}
