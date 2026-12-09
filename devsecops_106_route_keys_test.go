// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"testing"
)

// TestDevSecOps106NewToolsCoverRouteReadKeys pins the four #106 DevSecOps
// tools' schemas, closed-world markers, bounds, enums, required lists, absence
// of top-level anyOf/oneOf and maxLength, and read-only annotations.
func TestDevSecOps106NewToolsCoverRouteReadKeys(t *testing.T) {
	t.Parallel()

	t.Run("count_security_findings", func(t *testing.T) {
		t.Parallel()
		const name = "count_security_findings"
		keys := []string{
			"group_by", "account_id", "region", "source_service", "category",
			"severity", "status", "exploit_available", "fix_available", "deduped_only",
		}
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		if req := RequiredArguments(name); len(req) != 0 {
			t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, ok := schema["additionalProperties"]; !ok || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		if len(props) != len(keys) {
			t.Errorf("%s declares %d properties, want %d", name, len(props), len(keys))
		}
		for _, k := range keys {
			raw, exists := props[k]
			if !exists {
				t.Errorf("%s missing property %q", name, k)
				continue
			}
			if pm, ok := raw.(map[string]any); ok {
				if _, hasMax := pm["maxLength"]; hasMax {
					t.Errorf("%s.%s must not declare unsupported maxLength", name, k)
				}
			}
		}
		assertEnumProp(t, name, props, "group_by", "account_id", []any{
			"account_id", "source_service", "severity", "finding_type", "resource_type", "category",
		})
		assertEnumProp(t, name, props, "severity", nil, []any{
			"CRITICAL", "HIGH", "MEDIUM", "LOW", "INFORMATIONAL",
		})
		assertEnumProp(t, name, props, "status", "ACTIVE", []any{"ACTIVE", "ARCHIVED", "ALL"})
		for _, bk := range []string{"exploit_available", "fix_available", "deduped_only"} {
			if pm, ok := props[bk].(map[string]any); !ok || pm["type"] != "boolean" {
				t.Errorf("%s.%s = %#v, want boolean", name, bk, props[bk])
			}
		}
	})

	t.Run("correlate_cve_end_to_end", func(t *testing.T) {
		t.Parallel()
		const name = "correlate_cve_end_to_end"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		assertRequired(t, name, []string{"cve_id"})
		schema := mustObjectSchema(t, name, tool)
		if extra, ok := schema["additionalProperties"]; !ok || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		if len(props) != 1 {
			t.Errorf("%s declares %d properties, want 1", name, len(props))
		}
		cveProp, ok := props["cve_id"].(map[string]any)
		if !ok || cveProp["type"] != "string" || cveProp["pattern"] != "^[Cc][Vv][Ee]-[0-9]{4}-[0-9]{4,}$" {
			t.Errorf("%s.cve_id = %#v, want string with CVE pattern", name, props["cve_id"])
		}
	})

	t.Run("get_devsecops_posture", func(t *testing.T) {
		t.Parallel()
		const name = "get_devsecops_posture"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		if req := RequiredArguments(name); len(req) != 0 {
			t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, ok := schema["additionalProperties"]; !ok || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		if len(props) != 2 {
			t.Errorf("%s declares %d properties, want 2", name, len(props))
		}
		for _, k := range []string{"account_id", "environment"} {
			if pm, ok := props[k].(map[string]any); !ok || pm["type"] != "string" {
				t.Errorf("%s.%s = %#v, want string", name, k, props[k])
			}
		}
	})

	t.Run("rank_remediation_actions", func(t *testing.T) {
		t.Parallel()
		const name = "rank_remediation_actions"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		if req := RequiredArguments(name); len(req) != 0 {
			t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, ok := schema["additionalProperties"]; !ok || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		if len(props) != 3 {
			t.Errorf("%s declares %d properties, want 3", name, len(props))
		}
		assertIntBounds(t, name, props, "limit", float64(10), 1, 50)
		for _, k := range []string{"account_id", "environment"} {
			if pm, ok := props[k].(map[string]any); !ok || pm["type"] != "string" {
				t.Errorf("%s.%s = %#v, want string", name, k, props[k])
			}
		}
	})
}

// TestDevSecOps106ExistingToolFilterParity pins the #12350/#12419/Wave 0-1
// schema additions on existing supply-chain impact and cloud summary tools.
func TestDevSecOps106ExistingToolFilterParity(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"list_supply_chain_impact_findings",
		"count_supply_chain_impact_findings",
		"get_supply_chain_impact_inventory",
	} {
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		props := schemaProperties(t, tool)
		if pm, ok := props["kev"].(map[string]any); !ok || pm["type"] != "boolean" {
			t.Errorf("%s.kev = %#v, want boolean", name, props["kev"])
		}
		assertEnumProp(t, name, props, "reachability", nil, []any{"reachable", "unreachable", "unknown"})
	}

	listTool, _ := Definition("list_supply_chain_impact_findings")
	assertEnumProp(t, "list_supply_chain_impact_findings", schemaProperties(t, listTool), "detail", "full", []any{
		"handles", "summary", "full",
	})

	invTool, _ := Definition("get_supply_chain_impact_inventory")
	assertEnumProp(t, "get_supply_chain_impact_inventory", schemaProperties(t, invTool), "group_by", "impact_status", []any{
		"impact_status", "priority_bucket", "severity", "repository_id", "ecosystem",
		"cve_id", "package_id", "service_id", "workload_id", "environment",
	})

	cloudTool, _ := Definition("count_cloud_resources")
	assertEnumProp(t, "count_cloud_resources", schemaProperties(t, cloudTool), "group_by", "resource_type", []any{
		"resource_type", "provider", "account_id", "region", "management_origin",
	})
}

func mustObjectSchema(t *testing.T, name string, tool ToolDefinition) map[string]any {
	t.Helper()
	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", name, tool.InputSchema)
	}
	return schema
}

func assertEnumProp(t *testing.T, toolName string, props map[string]any, key string, wantDefault any, wantEnum []any) {
	t.Helper()
	pm, ok := props[key].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).%s = %T, want map[string]any", toolName, key, props[key])
	}
	if pm["type"] != "string" || !reflect.DeepEqual(pm["enum"], wantEnum) {
		t.Errorf("Definition(%s).%s = %#v, want string enum %v", toolName, key, pm, wantEnum)
	}
	if wantDefault != nil && pm["default"] != wantDefault {
		t.Errorf("Definition(%s).%s default = %#v, want %#v", toolName, key, pm["default"], wantDefault)
	}
}
