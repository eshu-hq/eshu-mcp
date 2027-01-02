// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestRulePackToolSchemas pins the list_rule_packs and describe_rule_pack
// registrations (eshu-hq/eshu#13812): closed-world input schemas, paging
// bounds, read-only annotations, examples, and catalog rows.
func TestRulePackToolSchemas(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, title, route string
		required, inputs   []string
		example            map[string]any
	}{
		{
			name: "list_rule_packs", title: "List Rule Packs", route: "GET /api/v0/rule-packs",
			inputs:  []string{"domain", "fields", "limit", "offset", "source", "status"},
			example: map[string]any{"limit": float64(100)},
		},
		{
			name: "describe_rule_pack", title: "Describe Rule Pack", route: "GET /api/v0/rule-packs/{name}",
			required: []string{"name"},
			inputs:   []string{"fields", "name"},
			example:  map[string]any{"name": "<rule_pack_name>"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tool, ok := Definition(tc.name)
			if !ok {
				t.Fatalf("Definition(%s) missing", tc.name)
			}
			assertNoAnyOf(t, tool)
			assertReadOnlyAnnotationsWire(t, tc.name, tool)
			if tool.Title != tc.title {
				t.Errorf("Title = %q, want %q", tool.Title, tc.title)
			}
			if !strings.Contains(tool.Description, tc.route) {
				t.Errorf("description missing route %q: %q", tc.route, tool.Description)
			}
			if got := RequiredArguments(tc.name); !slices.Equal(got, tc.required) {
				t.Errorf("RequiredArguments() = %v, want %v", got, tc.required)
			}
			if extra := mustObjectSchema(t, tc.name, tool)["additionalProperties"]; extra != false {
				t.Errorf("additionalProperties = %#v, want false", extra)
			}
			if got := slices.Sorted(maps.Keys(schemaProperties(t, tool))); !slices.Equal(got, tc.inputs) {
				t.Errorf("input properties = %v, want %v", got, tc.inputs)
			}
			if got, _ := Example(tc.name); !reflect.DeepEqual(got, tc.example) {
				t.Errorf("Example() = %#v, want %#v", got, tc.example)
			}
			row, ok := RouterCatalog()[tc.name]
			if !ok || row.Cost != "low" || len(row.Intents) < 3 || len(row.Intents) > 5 {
				t.Errorf("RouterCatalog() row = (%+v, %v), want cost low and 3-5 intents", row, ok)
			}
		})
	}

	list, _ := Definition("list_rule_packs")
	props := schemaProperties(t, list)
	assertIntBounds(t, list.Name, props, "limit", float64(100), 1, 500)
	offset, ok := props["offset"].(map[string]any)
	if !ok || offset["type"] != "integer" || offset["default"] != float64(0) || offset["minimum"] != float64(0) {
		t.Errorf("offset schema = %#v, want integer default=0 minimum=0", props["offset"])
	}
	source, ok := props["source"].(map[string]any)
	if !ok {
		t.Fatalf("source schema = %#v, want an object", props["source"])
	}
	status, ok := props["status"].(map[string]any)
	if !ok {
		t.Fatalf("status schema = %#v, want an object", props["status"])
	}
	sourceDesc, ok := source["description"].(string)
	if !ok || !strings.Contains(sourceDesc, "embedded") || !strings.Contains(sourceDesc, "bundled") || !strings.Contains(sourceDesc, "external") {
		t.Errorf("source description = %q, want the canonical embedded, bundled, and external values", sourceDesc)
	}
	statusDesc, ok := status["description"].(string)
	if !ok || !strings.Contains(statusDesc, "active") || !strings.Contains(statusDesc, "retired") || !strings.Contains(statusDesc, "decommissioned") {
		t.Errorf("status description = %q, want the canonical active, retired, and decommissioned values", statusDesc)
	}
}

// TestRulePackOutputSchemas pins the declared output schemas: the full
// {data, truth, error} envelope, the locked data keys, and no required data
// key, because error envelopes carry null data and fields projection drops
// keys while clients validate structuredContent against this schema.
func TestRulePackOutputSchemas(t *testing.T) {
	t.Parallel()

	summary := []string{
		"description", "domain", "evidence_source", "granted_outputs", "name", "pack_digest",
		"provenance_prefix", "registered_at", "retired_at", "source", "status", "updated_at",
		"version", "worker_lane",
	}
	detail := slices.Sorted(slices.Values(append(slices.Clone(summary),
		"created_at", "decision_counts", "grants", "inputs", "readiness_phase", "rule_count", "rules")))

	listData := outputDataSchema(t, "list_rule_packs")
	listProps := outputProperties(t, listData)
	wantList := []string{"count", "limit", "next_offset", "offset", "pagination", "rule_packs", "total_count", "truncated"}
	if got := slices.Sorted(maps.Keys(listProps)); !slices.Equal(got, wantList) {
		t.Errorf("list data keys = %v, want %v", got, wantList)
	}
	rows, ok := listProps["rule_packs"].(map[string]any)
	if !ok || rows["type"] != "array" {
		t.Fatalf("rule_packs = %#v, want an array schema", listProps["rule_packs"])
	}
	if got := slices.Sorted(maps.Keys(outputProperties(t, rows["items"]))); !slices.Equal(got, summary) {
		t.Errorf("rule_packs item keys = %v, want %v", got, summary)
	}
	detailData := outputDataSchema(t, "describe_rule_pack")
	if got := slices.Sorted(maps.Keys(outputProperties(t, detailData))); !slices.Equal(got, detail) {
		t.Errorf("detail data keys = %v, want %v", got, detail)
	}
}

// outputDataSchema checks the envelope of a tool's output schema and returns
// its data member.
func outputDataSchema(t *testing.T, name string) map[string]any {
	t.Helper()

	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	if !reflect.DeepEqual(tool.OutputSchema["required"], []any{"data", "truth", "error"}) {
		t.Errorf("%s outputSchema.required = %#v, want the envelope members", name, tool.OutputSchema["required"])
	}
	data, ok := outputProperties(t, tool.OutputSchema)["data"].(map[string]any)
	if !ok {
		t.Fatalf("%s outputSchema has no data object", name)
	}
	if !reflect.DeepEqual(data["type"], []any{"object", "null"}) {
		t.Errorf("%s data type = %#v, want nullable object", name, data["type"])
	}
	if required, has := data["required"]; has {
		t.Errorf("%s data.required = %#v, want none", name, required)
	}
	return data
}

func outputProperties(t *testing.T, raw any) map[string]any {
	t.Helper()

	schema, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("schema = %T, want map[string]any", raw)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties = %T, want map[string]any", schema["properties"])
	}
	return props
}
