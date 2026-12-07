// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import "testing"

// TestResolveEntityDeclaresNameFallback pins the eshu-hq/eshu-mcp#76
// declare decision: resolve_entity declares optional string property name
// (deprecated override for query), while required stays ["query"] and no
// top-level anyOf is introduced.
func TestResolveEntityDeclaresNameFallback(t *testing.T) {
	t.Parallel()

	tool, ok := Definition("resolve_entity")
	if !ok {
		t.Fatal("Definition(resolve_entity) missing")
	}
	assertDeclaresOptionalString(t, tool, "name")
	assertRequired(t, "resolve_entity", []string{"query"})
	assertNoAnyOf(t, tool)
}

// TestAnalyzeCodeRelationshipsDeclaresExcludeDecoratedWith pins the
// eshu-hq/eshu-mcp#78 declare decision: analyze_code_relationships declares
// optional string-array property exclude_decorated_with used by dead_code,
// while required stays ["query_type"].
func TestAnalyzeCodeRelationshipsDeclaresExcludeDecoratedWith(t *testing.T) {
	t.Parallel()

	tool, ok := Definition("analyze_code_relationships")
	if !ok {
		t.Fatal("Definition(analyze_code_relationships) missing")
	}
	assertDeclaresOptionalStringArray(t, tool, "exclude_decorated_with")
	assertRequired(t, "analyze_code_relationships", []string{"query_type"})
}

// TestContentSearchDeclaresQueryAndRepoID pins the eshu-hq/eshu-mcp#79
// declare/omit decisions: search_file_content and search_entity_content
// declare optional string properties query and repo_id while keeping required
// ["pattern"] (no anyOf); search_file_content intentionally omits rank_cursor
// (it is an unsupported 400 refusal path), while search_entity_content keeps
// rank_cursor declared.
func TestContentSearchDeclaresQueryAndRepoID(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"search_file_content", "search_entity_content"} {
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertDeclaresOptionalString(t, tool, "query")
		assertDeclaresOptionalString(t, tool, "repo_id")
		assertRequired(t, name, []string{"pattern"})
		assertNoAnyOf(t, tool)

		props := schemaProperties(t, tool)
		_, hasRankCursor := props["rank_cursor"]
		if name == "search_file_content" && hasRankCursor {
			t.Errorf("Definition(search_file_content) declares rank_cursor, want omitted (400 rank_cursor_unsupported path)")
		}
		if name == "search_entity_content" && !hasRankCursor {
			t.Errorf("Definition(search_entity_content) omits rank_cursor, want declared")
		}
	}
}

// TestCloudAndIaCResourceToolsCoverRouteReadKeys pins the audited 33 schema
// properties, empty required lists, and absence of top-level anyOf for
// list_cloud_resources, count_cloud_resources, and list_iac_resources;
// live dispatcher-to-schema parity is enforced by
// internal/dispatch.TestCloudAndIaCResourceRouteForwardedKeysDeclaredInSchema.
func TestCloudAndIaCResourceToolsCoverRouteReadKeys(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"list_cloud_resources": {
			"provider", "resource_type", "region", "account_id", "service_kind",
			"state", "management_origin", "owning_repo_id", "q",
			"after_resource_type", "after_id", "limit",
		},
		"count_cloud_resources": {
			"group_by", "provider", "resource_type", "region", "account_id",
			"service_kind", "state", "management_origin", "owning_repo_id",
			"q", "limit",
		},
		"list_iac_resources": {
			"kind", "q", "type", "provider", "module", "repository",
			"include_facets", "after_name", "after_id", "limit",
		},
	}
	for name, keys := range cases {
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		if req := RequiredArguments(name); len(req) != 0 {
			t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
		}
		props := schemaProperties(t, tool)
		if len(props) != len(keys) {
			t.Errorf("Definition(%s) declares %d properties, want %d matching route reads", name, len(props), len(keys))
		}
		for _, key := range keys {
			if _, ok := props[key]; !ok {
				t.Errorf("Definition(%s) omits route-read key %q", name, key)
			}
		}
	}
}

// TestDNSAndTerraformCatalogToolsCoverRouteReadKeys pins the audited 25 schema
// properties, empty required lists, enum/limit bounds, and absence of top-level
// anyOf for list_dns_records, list_terraform_providers, and
// list_terraform_modules; live dispatcher-to-schema parity is enforced by
// internal/dispatch.TestDNSAndTerraformCatalogRouteForwardedKeysDeclaredInSchema.
func TestDNSAndTerraformCatalogToolsCoverRouteReadKeys(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"list_dns_records": {
			"provider", "account_id", "hosted_zone_id", "hosted_zone_name",
			"record_name", "record_type", "target", "owning_repo_id",
			"limit", "cursor",
		},
		"list_terraform_providers": {
			"provider_source", "repo_id", "source_kind", "version_below",
			"major_below", "group_by", "limit", "cursor",
		},
		"list_terraform_modules": {
			"source", "source_kind", "version_below", "repo_id",
			"group_by", "limit", "cursor",
		},
	}
	for name, keys := range cases {
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		if req := RequiredArguments(name); len(req) != 0 {
			t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
		}
		props := schemaProperties(t, tool)
		if len(props) != len(keys) {
			t.Errorf("Definition(%s) declares %d properties, want %d matching route reads", name, len(props), len(keys))
		}
		for _, key := range keys {
			if _, ok := props[key]; !ok {
				t.Errorf("Definition(%s) omits route-read key %q", name, key)
			}
		}
		limitProp, ok := props["limit"].(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s) limit property is %T, want map[string]any", name, props["limit"])
		}
		if limitProp["type"] != "integer" || limitProp["default"] != float64(50) || limitProp["minimum"] != float64(1) || limitProp["maximum"] != float64(200) {
			t.Errorf("Definition(%s) limit schema = %#v, want integer default=50 minimum=1 maximum=200", name, limitProp)
		}
	}
}

// TestTraceRepoToInfrastructureCoversRouteReadKeys pins the audited 9 schema
// properties, required ["repo_id"], additionalProperties: false, boolean
// include_dns default=true, integer limit bounds (1..200, default 50), and
// absence of top-level anyOf for trace_repo_to_infrastructure; live
// dispatcher-to-schema parity is enforced by
// internal/dispatch.TestTraceRepoToInfrastructureRouteForwardedKeysDeclaredInSchema.
func TestTraceRepoToInfrastructureCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	const name = "trace_repo_to_infrastructure"
	keys := []string{
		"repo_id",
		"provider",
		"account_id",
		"region",
		"resource_type",
		"environment",
		"include_dns",
		"limit",
		"cursor",
	}

	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	assertRequired(t, name, []string{"repo_id"})

	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", name, tool.InputSchema)
	}
	if extra, hasExtra := schema["additionalProperties"]; !hasExtra || extra != false {
		t.Errorf("Definition(%s) additionalProperties = %#v (present=%v), want false", name, extra, hasExtra)
	}

	props := schemaProperties(t, tool)
	if len(props) != len(keys) {
		t.Errorf("Definition(%s) declares %d properties, want %d matching route reads", name, len(props), len(keys))
	}
	for _, key := range keys {
		if _, ok := props[key]; !ok {
			t.Errorf("Definition(%s) omits route-read key %q", name, key)
		}
	}

	dnsProp, ok := props["include_dns"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) include_dns property is %T, want map[string]any", name, props["include_dns"])
	}
	if dnsProp["type"] != "boolean" || dnsProp["default"] != true {
		t.Errorf("Definition(%s) include_dns schema = %#v, want boolean default=true", name, dnsProp)
	}

	limitProp, ok := props["limit"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) limit property is %T, want map[string]any", name, props["limit"])
	}
	if limitProp["type"] != "integer" || limitProp["default"] != float64(50) || limitProp["minimum"] != float64(1) || limitProp["maximum"] != float64(200) {
		t.Errorf("Definition(%s) limit schema = %#v, want integer default=50 minimum=1 maximum=200", name, limitProp)
	}
}

func schemaProperties(t *testing.T, tool ToolDefinition) map[string]any {
	t.Helper()

	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", tool.Name, tool.InputSchema)
	}
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) properties is %T, want map[string]any", tool.Name, schema["properties"])
	}
	return properties
}

func assertDeclaresOptionalString(t *testing.T, tool ToolDefinition, property string) {
	t.Helper()

	assertDeclaresOptional(t, tool, property)
	props := schemaProperties(t, tool)
	prop, ok := props[property].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) property %q is %T, want map[string]any", tool.Name, property, props[property])
	}
	if got := prop["type"]; got != "string" {
		t.Errorf("Definition(%s).%s type = %#v, want \"string\"", tool.Name, property, got)
	}
	if desc, ok := prop["description"].(string); !ok || desc == "" {
		t.Errorf("Definition(%s).%s description = %#v, want non-empty string", tool.Name, property, prop["description"])
	}
}

func assertDeclaresOptionalStringArray(t *testing.T, tool ToolDefinition, property string) {
	t.Helper()

	assertDeclaresOptional(t, tool, property)
	props := schemaProperties(t, tool)
	prop, ok := props[property].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) property %q is %T, want map[string]any", tool.Name, property, props[property])
	}
	if got := prop["type"]; got != "array" {
		t.Errorf("Definition(%s).%s type = %#v, want \"array\"", tool.Name, property, got)
	}
	items, ok := prop["items"].(map[string]any)
	if !ok || items["type"] != "string" {
		t.Errorf("Definition(%s).%s items = %#v, want {\"type\":\"string\"}", tool.Name, property, prop["items"])
	}
	if desc, ok := prop["description"].(string); !ok || desc == "" {
		t.Errorf("Definition(%s).%s description = %#v, want non-empty string", tool.Name, property, prop["description"])
	}
}

func assertNoAnyOf(t *testing.T, tool ToolDefinition) {
	t.Helper()

	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", tool.Name, tool.InputSchema)
	}
	if _, hasAnyOf := schema["anyOf"]; hasAnyOf {
		t.Errorf("Definition(%s) declares top-level anyOf, want none", tool.Name)
	}
}
