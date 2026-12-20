// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"strings"
	"testing"
)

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

// TestCloudAndIaCResourceToolsCoverRouteReadKeys pins the audited 38 schema
// properties, empty required lists, and absence of top-level anyOf for
// list_cloud_resources, count_cloud_resources, and list_iac_resources;
// live dispatcher-to-schema parity is enforced by
// internal/dispatch.TestCloudAndIaCResourceRouteForwardedKeysDeclaredInSchema.
func TestCloudAndIaCResourceToolsCoverRouteReadKeys(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"list_cloud_resources": {
			"provider", "resource_type", "region", "account_id", "project_id",
			"subscription_id", "service_kind", "state", "management_origin",
			"owning_repo_id", "attributes", "attribute_prefix", "q", "after_resource_type", "after_id", "limit",
		},
		"count_cloud_resources": {
			"group_by", "provider", "resource_type", "region", "account_id",
			"project_id", "subscription_id", "service_kind", "state",
			"management_origin", "owning_repo_id", "attributes", "attribute_prefix",
			"q", "limit", "offset", "include_catalog",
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
		if len(props) != len(keys)+1 {
			t.Errorf("Definition(%s) declares %d properties, want %d matching route reads plus universal fields", name, len(props), len(keys)+1)
		}
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("Definition(%s) omits universal fields property", name)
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
		if len(props) != len(keys)+1 {
			t.Errorf("Definition(%s) declares %d properties, want %d matching route reads plus universal fields", name, len(props), len(keys)+1)
		}
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("Definition(%s) omits universal fields property", name)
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
		"include_security_findings",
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
	if len(props) != len(keys)+1 {
		t.Errorf("Definition(%s) declares %d properties, want %d matching route reads plus universal fields", name, len(props), len(keys)+1)
	}
	if _, hasFields := props["fields"]; !hasFields {
		t.Errorf("Definition(%s) omits universal fields property", name)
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

	secProp, ok := props["include_security_findings"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) include_security_findings property is %T, want map[string]any", name, props["include_security_findings"])
	}
	if secProp["type"] != "boolean" || secProp["default"] != false {
		t.Errorf("Definition(%s) include_security_findings schema = %#v, want boolean default=false", name, secProp)
	}

	limitProp, ok := props["limit"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) limit property is %T, want map[string]any", name, props["limit"])
	}
	if limitProp["type"] != "integer" || limitProp["default"] != float64(50) || limitProp["minimum"] != float64(1) || limitProp["maximum"] != float64(200) {
		t.Errorf("Definition(%s) limit schema = %#v, want integer default=50 minimum=1 maximum=200", name, limitProp)
	}
}

// TestCloudflareProviderEnumContract pins eshu-hq/eshu#12303 parity for
// list_cloud_resource_inventory and list_dns_records: both accept cloudflare in
// provider.enum and carry the exact core tool and parameter descriptions.
func TestCloudflareProviderEnumContract(t *testing.T) {
	t.Parallel()

	wantEnum := []any{"aws", "gcp", "azure", "cloudflare"}

	inv, ok := Definition("list_cloud_resource_inventory")
	if !ok {
		t.Fatal("Definition(list_cloud_resource_inventory) missing")
	}
	wantInvDesc := "List canonical multi-cloud resource identities (reducer_cloud_resource_identity) by bounded provider, scope, and management_origin filters. Returns provider, normalized identity, management_origin, per-layer evidence flags, provider-neutral source state, optional keyed tag fingerprints, optional bounded identity-policy evidence, and optional sanitized freshness evidence. Unsupported on lightweight local runtime. account_id/project_id/subscription_id are provider-SPECIFIC aliases (account_id->aws or cloudflare, project_id->gcp, subscription_id->azure): all three resolve against one shared canonical key with no per-provider disambiguation, so a numeric value could otherwise match the wrong provider's resource. Each alias REQUIRES its matching provider; omitting provider, or supplying a mismatched provider (e.g. provider=gcp with account_id), is rejected as invalid_argument. When an account_id/project_id/subscription_id-filtered call returns zero resources, check the response's warning_flags array before concluding the account does not exist."
	if inv.Description != wantInvDesc {
		t.Errorf("list_cloud_resource_inventory description mismatch:\n got: %q\nwant: %q", inv.Description, wantInvDesc)
	}
	invProps := schemaProperties(t, inv)
	invProvider, ok := invProps["provider"].(map[string]any)
	if !ok {
		t.Fatalf("list_cloud_resource_inventory provider property = %T, want map[string]any", invProps["provider"])
	}
	if !reflect.DeepEqual(invProvider["enum"], wantEnum) {
		t.Errorf("list_cloud_resource_inventory provider.enum = %#v, want %#v", invProvider["enum"], wantEnum)
	}
	wantInvProviderDesc := "Cloud provider filter: aws, gcp, azure, or cloudflare. REQUIRED alongside account_id/project_id/subscription_id, and must match the alias used (account_id->aws or cloudflare, project_id->gcp, subscription_id->azure)."
	if invProvider["description"] != wantInvProviderDesc {
		t.Errorf("list_cloud_resource_inventory provider.description = %q, want %q", invProvider["description"], wantInvProviderDesc)
	}
	invAccount, ok := invProps["account_id"].(map[string]any)
	if !ok {
		t.Fatalf("list_cloud_resource_inventory account_id property = %T, want map[string]any", invProps["account_id"])
	}
	wantInvAccountDesc := "Raw AWS or Cloudflare account identifier. Requires provider=aws or provider=cloudflare (rejected with any other provider value). Matches every canonical resource whose admitting source fact carried this account_id."
	if invAccount["description"] != wantInvAccountDesc {
		t.Errorf("list_cloud_resource_inventory account_id.description = %q, want %q", invAccount["description"], wantInvAccountDesc)
	}

	dns, ok := Definition("list_dns_records")
	if !ok {
		t.Fatal("Definition(list_dns_records) missing")
	}
	wantDNSDesc := "List materialized active-generation multi-cloud DNS records across AWS Route53 (raw), GCP Cloud DNS (fingerprinted), Azure DNS (fingerprinted), and Cloudflare DNS (raw or redacted) from dns_records_current. Filterable by provider (aws, gcp, azure, cloudflare), account_id, hosted_zone_id, hosted_zone_name, record_name, record_type, target, or owning_repo_id. Results are deterministically ordered by normalized_record_name, record_type, hosted_zone_id, record_uid with bounded keyset pagination (default limit 50, max 200; pass next_cursor as cursor). Includes zone_cloud_resource_uid and exact unique target_cloud_resource_uid when uniquely resolved (omitted when unresolved or ambiguous). Use for DNS-to-cloud routing discovery rather than raw zone-wide dumps when filters are known."
	if dns.Description != wantDNSDesc {
		t.Errorf("list_dns_records description mismatch:\n got: %q\nwant: %q", dns.Description, wantDNSDesc)
	}
	dnsProps := schemaProperties(t, dns)
	dnsProvider, ok := dnsProps["provider"].(map[string]any)
	if !ok {
		t.Fatalf("list_dns_records provider property = %T, want map[string]any", dnsProps["provider"])
	}
	if !reflect.DeepEqual(dnsProvider["enum"], wantEnum) {
		t.Errorf("list_dns_records provider.enum = %#v, want %#v", dnsProvider["enum"], wantEnum)
	}
	wantDNSProviderDesc := "Filter by cloud provider: aws, gcp, azure, or cloudflare."
	if dnsProvider["description"] != wantDNSProviderDesc {
		t.Errorf("list_dns_records provider.description = %q, want %q", dnsProvider["description"], wantDNSProviderDesc)
	}
	dnsAccount, ok := dnsProps["account_id"].(map[string]any)
	if !ok {
		t.Fatalf("list_dns_records account_id property = %T, want map[string]any", dnsProps["account_id"])
	}
	wantDNSAccountDesc := "Filter by AWS or Cloudflare account id, GCP project id, or Azure subscription id."
	if dnsAccount["description"] != wantDNSAccountDesc {
		t.Errorf("list_dns_records account_id.description = %q, want %q", dnsAccount["description"], wantDNSAccountDesc)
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

// TestAdvisoryEvidenceDeclaresDetailAndLimit10 pins eshu-hq/eshu#12312 parity:
// list_advisory_evidence declares optional detail (summary|handles|full,
// default summary) and defaults limit to 10 while keeping the #61 selector
// contract sentence intact.
func TestAdvisoryEvidenceDeclaresDetailAndLimit10(t *testing.T) {
	t.Parallel()

	tool, ok := Definition("list_advisory_evidence")
	if !ok {
		t.Fatal("Definition(list_advisory_evidence) missing")
	}
	assertNoAnyOf(t, tool)
	assertDeclaresOptionalString(t, tool, "detail")

	for _, fragment := range []string{
		"detail=summary",
		"limit=10",
		"detail=handles",
		"detail=full",
		"Provide at least one of cve_id, advisory_id, package_id, repository_id, service_id, or workload_id; calls with none are rejected.",
	} {
		if !strings.Contains(tool.Description, fragment) {
			t.Errorf("list_advisory_evidence description missing %q", fragment)
		}
	}

	props := schemaProperties(t, tool)
	detailProp, ok := props["detail"].(map[string]any)
	if !ok {
		t.Fatalf("detail property is %T, want map[string]any", props["detail"])
	}
	if detailProp["default"] != "summary" {
		t.Errorf("detail.default = %#v, want \"summary\"", detailProp["default"])
	}
	if !reflect.DeepEqual(detailProp["enum"], []any{"summary", "handles", "full"}) {
		t.Errorf("detail.enum = %#v, want [summary handles full]", detailProp["enum"])
	}

	limitProp, ok := props["limit"].(map[string]any)
	if !ok {
		t.Fatalf("limit property is %T, want map[string]any", props["limit"])
	}
	if limitProp["type"] != "integer" || limitProp["default"] != float64(10) || limitProp["minimum"] != float64(1) || limitProp["maximum"] != float64(200) {
		t.Errorf("limit schema = %#v, want integer default=10 minimum=1 maximum=200", limitProp)
	}
}

// TestSearchFileContentDeclaresGroupByAndOrder pins eshu-hq/eshu#12314 parity:
// search_file_content declares optional group_by ("repo_id") and order
// ("ordered"|"unordered", default "ordered"), keeps required ["pattern"], and
// keeps rank_cursor omitted.
func TestSearchFileContentDeclaresGroupByAndOrder(t *testing.T) {
	t.Parallel()

	tool, ok := Definition("search_file_content")
	if !ok {
		t.Fatal("Definition(search_file_content) missing")
	}
	assertNoAnyOf(t, tool)
	assertRequired(t, "search_file_content", []string{"pattern"})
	assertDeclaresOptionalString(t, tool, "group_by")
	assertDeclaresOptionalString(t, tool, "order")

	for _, fragment := range []string{`group_by="repo_id"`, `order="unordered"`} {
		if !strings.Contains(tool.Description, fragment) {
			t.Errorf("search_file_content description missing %q", fragment)
		}
	}

	props := schemaProperties(t, tool)
	groupByProp, ok := props["group_by"].(map[string]any)
	if !ok {
		t.Fatalf("group_by property is %T, want map[string]any", props["group_by"])
	}
	if !reflect.DeepEqual(groupByProp["enum"], []any{"repo_id"}) {
		t.Errorf("group_by.enum = %#v, want [repo_id]", groupByProp["enum"])
	}

	orderProp, ok := props["order"].(map[string]any)
	if !ok {
		t.Fatalf("order property is %T, want map[string]any", props["order"])
	}
	if orderProp["default"] != "ordered" {
		t.Errorf("order.default = %#v, want \"ordered\"", orderProp["default"])
	}
	if !reflect.DeepEqual(orderProp["enum"], []any{"ordered", "unordered"}) {
		t.Errorf("order.enum = %#v, want [ordered unordered]", orderProp["enum"])
	}
}

// TestResolveEntitySchemaDocumentsCloudResource pins eshu-hq/eshu#12315
// parity: resolve_entity documents cloud_resource in both the tool description
// and the type property description while keeping required ["query"].
func TestResolveEntitySchemaDocumentsCloudResource(t *testing.T) {
	t.Parallel()

	tool, ok := Definition("resolve_entity")
	if !ok {
		t.Fatal("Definition(resolve_entity) missing")
	}
	assertNoAnyOf(t, tool)
	assertRequired(t, "resolve_entity", []string{"query"})

	for _, fragment := range []string{"cloud_resource", "find_infra_resources"} {
		if !strings.Contains(tool.Description, fragment) {
			t.Errorf("resolve_entity description missing %q", fragment)
		}
	}
	props := schemaProperties(t, tool)
	typeProp, ok := props["type"].(map[string]any)
	if !ok {
		t.Fatalf("type property is %T, want map[string]any", props["type"])
	}
	desc, ok := typeProp["description"].(string)
	if !ok || !strings.Contains(desc, "cloud_resource") {
		t.Errorf("resolve_entity type description = %#v, want string documenting cloud_resource", typeProp["description"])
	}
}
