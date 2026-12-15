// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"sort"
	"testing"
)

// supplyChain12259Schemas is the upstream eshu#12259 censusToolSchemaSnapshot
// (go/internal/mcp/tool_registry_schema_census_test.go at e1135c5fca) for the
// eleven supply-chain parity tools: exact property sets and required lists.
var supplyChain12259Schemas = []struct {
	name       string
	properties []string
	required   []string
}{
	{"list_container_images", []string{"digest", "limit", "offset", "repository_id", "tag"}, nil},
	{"list_package_dependency_chains", []string{"after_correlation_id", "limit", "repository_id"}, []string{"repository_id"}},
	{"list_dependencies", []string{"after_edge", "after_name", "direction", "ecosystem", "limit", "package"}, nil},
	{"list_repository_manifest_dependencies", []string{"after_fact_id", "after_observed_at", "include_dev_dependencies", "limit", "repository_id"}, []string{"repository_id"}},
	{"list_advisories", []string{"after_advisory_key", "after_cvss", "ecosystem", "kev", "limit", "q", "severity"}, nil},
	{"get_vulnerability_detail", []string{"advisory_id"}, []string{"advisory_id"}},
	{"list_sbom_components", []string{"cursor", "ecosystem", "license", "limit", "package_name", "purl", "repository_id", "scope_id", "subject_digest", "version", "workload_id"}, nil},
	{"list_code_scanning_alerts", []string{"cursor", "limit", "provider", "repository_id", "rule_id", "scope_id", "severity", "state"}, nil},
	{"list_secret_scanning_alerts", []string{"cursor", "limit", "provider", "repository_id", "resolution", "scope_id", "secret_type", "state", "validity"}, nil},
	{"list_ci_cd_runs", []string{"branch", "commit_sha", "cursor", "environment", "limit", "provider", "repository_id", "scope_id", "status", "workflow_name"}, nil},
	{"list_ci_cd_deployments", []string{"branch", "commit_sha", "cursor", "environment", "limit", "provider", "repository_id", "scope_id", "status"}, nil},
}

// TestSupplyChain12259SchemasMatchUpstreamCensus pins the served schemas of
// the eshu-hq/eshu#12259 tools to the upstream schema census, with no
// top-level anyOf/oneOf.
func TestSupplyChain12259SchemasMatchUpstreamCensus(t *testing.T) {
	t.Parallel()

	for _, want := range supplyChain12259Schemas {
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

// TestSupplyChain12259TypedFilters pins the typed filters whose wire encoding
// depends on the JSON type: kev and include_dev_dependencies are booleans,
// after_cvss is a number, and direction is the closed forward|reverse enum.
func TestSupplyChain12259TypedFilters(t *testing.T) {
	t.Parallel()

	propOf := func(tool, key string) map[string]any {
		t.Helper()
		def, ok := Definition(tool)
		if !ok {
			t.Fatalf("Definition(%s) missing", tool)
		}
		prop, ok := schemaProperties(t, def)[key].(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s).%s missing", tool, key)
		}
		return prop
	}
	for _, tc := range []struct{ tool, key, typ string }{
		{"list_advisories", "kev", "boolean"},
		{"list_advisories", "after_cvss", "number"},
		{"list_repository_manifest_dependencies", "include_dev_dependencies", "boolean"},
		{"list_supply_chain_impact_findings", "kev", "boolean"},
		{"count_supply_chain_impact_findings", "kev", "boolean"},
		{"get_supply_chain_impact_inventory", "kev", "boolean"},
	} {
		if got := propOf(tc.tool, tc.key)["type"]; got != tc.typ {
			t.Errorf("Definition(%s).%s type = %#v, want %s", tc.tool, tc.key, got, tc.typ)
		}
	}
	for _, tool := range []string{"list_supply_chain_impact_findings", "count_supply_chain_impact_findings", "get_supply_chain_impact_inventory"} {
		if got := propOf(tool, "reachability")["enum"]; !reflect.DeepEqual(got, []any{"reachable", "unreachable", "unknown"}) {
			t.Errorf("Definition(%s).reachability enum = %#v, want [reachable unreachable unknown]", tool, got)
		}
	}
	if got := propOf("list_dependencies", "direction")["enum"]; !reflect.DeepEqual(got, []any{"forward", "reverse"}) {
		t.Errorf("Definition(list_dependencies).direction enum = %#v, want [forward reverse]", got)
	}
}
