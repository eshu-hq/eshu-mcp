// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestUniversalFieldsSchemaOnEveryTool pins eshu-hq/eshu#12758 / eshu-mcp#135:
// every registered tool and router tool declares the optional universal fields
// string-array projection parameter (maxItems 64).
func TestUniversalFieldsSchemaOnEveryTool(t *testing.T) {
	t.Parallel()

	check := func(kind string, defs []ToolDefinition) {
		t.Helper()
		for _, tool := range defs {
			props := schemaProperties(t, tool)
			raw, ok := props["fields"]
			if !ok {
				t.Errorf("%s tool %s missing universal fields property", kind, tool.Name)
				continue
			}
			prop, ok := raw.(map[string]any)
			if !ok {
				t.Errorf("%s tool %s fields property is %T, want map[string]any", kind, tool.Name, raw)
				continue
			}
			if prop["type"] != "array" {
				t.Errorf("%s tool %s fields.type = %#v, want array", kind, tool.Name, prop["type"])
			}
			if prop["maxItems"] != float64(64) {
				t.Errorf("%s tool %s fields.maxItems = %#v, want 64", kind, tool.Name, prop["maxItems"])
			}
			items, ok := prop["items"].(map[string]any)
			if !ok || items["type"] != "string" {
				t.Errorf("%s tool %s fields.items = %#v, want {type: string}", kind, tool.Name, prop["items"])
			}
			desc, ok := prop["description"].(string)
			if !ok || desc == "" {
				t.Errorf("%s tool %s fields.description missing", kind, tool.Name)
			}
		}
	}

	check("registry", Definitions())
	check("router", RouterTools())
}

// TestListCollectorsSchemaParity135 pins eshu-hq/eshu#12760 & #12786 parity on
// list_collectors: optional limit (1..500, default 100), offset (>= 0, default
// 0), and universal fields, with empty required list and no anyOf/oneOf.
func TestListCollectorsSchemaParity135(t *testing.T) {
	t.Parallel()

	const name = "list_collectors"
	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); len(req) != 0 {
		t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
	}
	props := schemaProperties(t, tool)
	if len(props) != 3 {
		t.Errorf("Definition(%s) declares %d properties, want 3 (limit, offset, fields)", name, len(props))
	}
	assertIntBounds(t, name, props, "limit", float64(100), 1, 500)
	offsetProp, ok := props["offset"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).offset = %T, want map[string]any", name, props["offset"])
	}
	if offsetProp["type"] != "integer" || offsetProp["default"] != float64(0) || offsetProp["minimum"] != float64(0) {
		t.Errorf("Definition(%s).offset = %#v, want integer default=0 minimum=0", name, offsetProp)
	}
	if _, hasFields := props["fields"]; !hasFields {
		t.Errorf("Definition(%s) missing universal fields property", name)
	}
}

// TestSecurityFindingsAndBudgetParity135 pins the #12758 64 KiB dispatch bound
// plus the #12505 and #12756 schema additions on list_security_findings and
// count_security_findings.
func TestSecurityFindingsAndBudgetParity135(t *testing.T) {
	t.Parallel()

	var doc struct {
		DispatchBounds struct {
			DefaultResponseByteBudget int `json:"default_response_byte_budget"`
		} `json:"dispatch_bounds"`
	}
	if err := json.Unmarshal(toolsJSON, &doc); err != nil {
		t.Fatalf("unmarshal toolsJSON: %v", err)
	}
	if got := doc.DispatchBounds.DefaultResponseByteBudget; got != 65536 {
		t.Errorf("tools.json dispatch_bounds.default_response_byte_budget = %d, want 65536 (64 KiB)", got)
	}

	listTool, ok := Definition("list_security_findings")
	if !ok {
		t.Fatal("Definition(list_security_findings) missing")
	}
	listProps := schemaProperties(t, listTool)
	assertEnumProp(t, "list_security_findings", listProps, "sort", "severity", []any{
		"severity", "last_seen_desc", "event_count_desc",
	})
	for _, strKey := range []string{"finding_type", "since", "q"} {
		pm, ok := listProps[strKey].(map[string]any)
		if !ok || pm["type"] != "string" {
			t.Errorf("list_security_findings.%s = %#v, want string", strKey, listProps[strKey])
		}
	}
	if since, ok := listProps["since"].(map[string]any); !ok || since["format"] != "date-time" {
		t.Errorf("list_security_findings.since = %#v, want format date-time", listProps["since"])
	}

	countTool, ok := Definition("count_security_findings")
	if !ok {
		t.Fatal("Definition(count_security_findings) missing")
	}
	countProps := schemaProperties(t, countTool)
	assertIntBounds(t, "count_security_findings", countProps, "limit", float64(50), 1, 200)
	assertIntBounds(t, "count_security_findings", countProps, "offset", float64(0), 0, 10000)
	for _, strKey := range []string{"finding_type", "since"} {
		pm, ok := countProps[strKey].(map[string]any)
		if !ok || pm["type"] != "string" {
			t.Errorf("count_security_findings.%s = %#v, want string", strKey, countProps[strKey])
		}
	}
	if since, ok := countProps["since"].(map[string]any); !ok || since["format"] != "date-time" {
		t.Errorf("count_security_findings.since = %#v, want format date-time", countProps["since"])
	}
	groupBy, ok := countProps["group_by"].(map[string]any)
	if !ok {
		t.Fatalf("count_security_findings.group_by = %T, want map[string]any", countProps["group_by"])
	}
	if got := groupBy["enum"]; !reflect.DeepEqual(got, []any{
		"account_id", "source_service", "severity", "finding_type", "resource_type", "category",
	}) {
		t.Errorf("count_security_findings.group_by enum = %#v", got)
	}
}
