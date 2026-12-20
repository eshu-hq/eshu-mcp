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
			"group_by", "sort", "account_id", "region", "source_service", "category",
			"finding_type", "since", "until", "first_seen_since", "first_seen_until",
			"remote_ip", "principal_arn", "access_key_id", "role_session_name", "include_samples",
			"severity", "status", "exploit_available", "fix_available", "deduped_only",
			"limit", "offset",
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
		wantDesc := "Summarize materialized cloud security findings grouped by account_id (default), source_service, severity, finding_type, resource_type, or category via GET /api/v0/security/findings/summary without paging individual rows. Supports full filter parity with list_security_findings (account_id, region, source_service, category, finding_type, since, until, first_seen_since, first_seen_until, remote_ip, principal_arn, access_key_id, role_session_name, include_samples, sort (count_desc|critical_desc|key_asc, default count_desc), severity, status, exploit_available, fix_available, deduped_only) with bounded limit (1..200, default 50) and offset (0..10000) group pagination and returns per-group severity breakdowns plus exploit_available, fix_available, and cross_tool_deduped totals with honest truth.omissions. Performs warning-backed active-generation AWS aws_warning coverage inspection for GuardDuty, Security Hub, and Inspector v2 only (not AWS Config), scoped by caller grants and account_id, region, and source_service filters: truth.omissions includes source-service-scoped coverage.unread (active scopes that did not read a finding service, e.g. ClaimBudgetExhausted with empty effect or Load, loader-failed, whole-service service_skipped, *-findings-unavailable, or *-account-status-unavailable; also downgrades truth.freshness.state from fresh to stale with cause missing_collector_completion), coverage.capped (configured finding caps or finding-list pagination caps/cycles: pagination-cap-truncated or pagination-token-cycle, emission-stream-gated for Inspector v2; counts are lower bounds), coverage.not_subscribed (source service not subscribed on active scopes, distinguishing unsubscribed from zero findings even when total_findings is zero), coverage.scopes_truncated and coverage.warnings_truncated (inspection bounds hit), and coverage (non-fatal coverage store error, downgrading fresh to stale). Because coverage omissions are warning-backed, scopes without an active generation or without matching aws_warning facts emit no coverage omission, Inspector v2 DISABLED accounts and zero-detector GuardDuty regions emit no warning and are not reported as coverage.not_subscribed, count-aggregation metadata warnings (ListFindingAggregations) are excluded, and with Security Hub cross-region aggregation enabled, warnings are recorded on the aggregator region scope, so filtering only by a linked region does not surface them."
		if tool.Description != wantDesc {
			t.Errorf("Definition(%s) description mismatch:\n got: %q\nwant: %q", name, tool.Description, wantDesc)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, ok := schema["additionalProperties"]; !ok || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		if len(props) != len(keys)+1 {
			t.Errorf("%s declares %d properties, want %d (route keys plus universal fields)", name, len(props), len(keys)+1)
		}
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("%s missing universal fields property", name)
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
		if len(props) != 2 {
			t.Errorf("%s declares %d properties, want 2 (cve_id, fields)", name, len(props))
		}
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("%s missing universal fields property", name)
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
		if len(props) != 3 {
			t.Errorf("%s declares %d properties, want 3 (account_id, environment, fields)", name, len(props))
		}
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("%s missing universal fields property", name)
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
		if len(props) != 4 {
			t.Errorf("%s declares %d properties, want 4 (account_id, environment, limit, fields)", name, len(props))
		}
		if _, hasFields := props["fields"]; !hasFields {
			t.Errorf("%s missing universal fields property", name)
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
		"resource_type", "provider", "service_kind", "account_id", "region", "management_origin",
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
