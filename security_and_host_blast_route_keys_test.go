// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"testing"
)

// TestToxicCombinationsCoversRouteReadKeys pins the audited 6 schema
// properties, empty required list, additionalProperties: false, severity enum,
// integer min_factors (1..20), limit (1..100, default 25), and offset (>= 0,
// default 0) bounds, absence of top-level anyOf, and exact core descriptions
// for list_toxic_exposure_combinations (eshu-hq/eshu#12306 / #12396).
func TestToxicCombinationsCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	const name = "list_toxic_exposure_combinations"
	keys := []string{
		"account",
		"environment",
		"min_factors",
		"severity",
		"limit",
		"offset",
	}

	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); len(req) != 0 {
		t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
	}

	wantDesc := "List pre-materialized toxic exposure combination findings across EC2 hosts via GET /api/v0/security/toxic-combinations. Supports account, environment, min_factors (1..20), severity (critical|high|medium|low), limit (1..100, default 25), and offset pagination. Returns ranked findings with active factor breakdowns, host identity, and truth.omissions for absent optional collectors (ssm, code_or_iac, wafv2_or_cloudflare)."
	if tool.Description != wantDesc {
		t.Errorf("Definition(%s) description mismatch:\n got: %q\nwant: %q", name, tool.Description, wantDesc)
	}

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

	wantPropDescs := map[string]string{
		"account":     "Optional AWS account ID filter.",
		"environment": "Optional deployment environment filter.",
		"min_factors": "Optional minimum active factor count threshold (1..20).",
		"severity":    "Optional severity filter (critical, high, medium, low).",
		"limit":       "Maximum findings returned per page (1..100, default 25).",
		"offset":      "Zero-based pagination offset.",
	}
	assertPropertyDescriptions(t, name, props, wantPropDescs)

	sevProp, ok := props["severity"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) severity property is %T, want map[string]any", name, props["severity"])
	}
	wantSevs := []any{"critical", "high", "medium", "low"}
	if sevProp["type"] != "string" || !reflect.DeepEqual(sevProp["enum"], wantSevs) {
		t.Errorf("Definition(%s) severity schema = %#v, want string enum %v", name, sevProp, wantSevs)
	}

	assertIntBounds(t, name, props, "min_factors", nil, 1, 20)
	assertIntBounds(t, name, props, "limit", float64(25), 1, 100)
	offsetProp, ok := props["offset"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) offset property is %T, want map[string]any", name, props["offset"])
	}
	if offsetProp["type"] != "integer" || offsetProp["default"] != float64(0) || offsetProp["minimum"] != float64(0) {
		t.Errorf("Definition(%s) offset schema = %#v, want integer default=0 minimum=0", name, offsetProp)
	}
}

// TestHostBlastRadiusCoversRouteReadKeys pins the audited 5 schema properties,
// empty required list, additionalProperties: false, integer limit bounds
// (1..50, default 25), absence of top-level anyOf, and exact core descriptions
// for investigate_host_blast_radius (eshu-hq/eshu#12306 / #12396).
func TestHostBlastRadiusCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	const name = "investigate_host_blast_radius"
	keys := []string{
		"uid",
		"arn",
		"instance_id",
		"hostname",
		"limit",
	}

	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); len(req) != 0 {
		t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
	}

	wantDesc := "Investigate a bounded seven-domain security blast radius for an EC2 host via POST /api/v0/impact/host-blast-radius. Provide at least one selector (uid, arn, instance_id, or hostname). Covers ingress_edge, host_posture_and_cves (IMDS, SSM, EOL, CVEs, toxic findings), iam_blast_radius, vpc_lateral_reachability, code_and_iac_ownership (authoritative separated from heuristic_tag_candidates), forensic_log_locations, and active_security_findings."
	if tool.Description != wantDesc {
		t.Errorf("Definition(%s) description mismatch:\n got: %q\nwant: %q", name, tool.Description, wantDesc)
	}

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

	wantPropDescs := map[string]string{
		"uid":         "Canonical CloudResource host UID (highest selector priority).",
		"arn":         "AWS EC2 host ARN.",
		"instance_id": "EC2 instance ID (CloudResource.resource_id).",
		"hostname":    "Host display name (CloudResource.name).",
		"limit":       "Bounded item limit per triage section (1..50, default 25).",
	}
	assertPropertyDescriptions(t, name, props, wantPropDescs)

	for _, strKey := range []string{"uid", "arn", "instance_id", "hostname"} {
		propMap, ok := props[strKey].(map[string]any)
		if !ok || propMap["type"] != "string" {
			t.Errorf("Definition(%s).%s schema = %#v, want string type", name, strKey, props[strKey])
		}
	}
	assertIntBounds(t, name, props, "limit", float64(25), 1, 50)
}

// TestSecurityFindingsCoversRouteReadKeys pins the audited 12 schema properties,
// empty required list, additionalProperties: false, absence of maxLength or
// undeclared scope_ids/source_services keys, severity and status enums, boolean
// exploit_available/fix_available/deduped_only filters, integer limit (1..200,
// default 50) and offset (>= 0, default 0) bounds, absence of top-level anyOf,
// and exact descriptions (including #12631 coverage omissions) for
// list_security_findings (eshu-hq/eshu#12406 / eshu-hq/eshu-mcp#103 /
// eshu-hq/eshu-mcp#106 / eshu-hq/eshu#12631).
func TestSecurityFindingsCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	const name = "list_security_findings"
	keys := []string{
		"account_id",
		"region",
		"source_service",
		"category",
		"finding_type",
		"since",
		"until",
		"first_seen_since",
		"first_seen_until",
		"remote_ip",
		"principal_arn",
		"access_key_id",
		"role_session_name",
		"include_samples",
		"q",
		"sort",
		"severity",
		"status",
		"exploit_available",
		"fix_available",
		"deduped_only",
		"view",
		"resource",
		"paged",
		"limit",
		"offset",
	}

	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); len(req) != 0 {
		t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
	}

	wantDesc := "List materialized cloud security findings coalesced across GuardDuty, Security Hub, Inspector2, and AWS Config via GET /api/v0/security/findings. Supports optional filters account_id, region, source_service, category (threat|posture|vulnerability|health), finding_type, since, until (RFC 3339 bounds on last_seen_at), first_seen_since, first_seen_until (RFC 3339 bounds on first_seen_at), remote_ip, principal_arn, access_key_id, role_session_name, include_samples (default false), paged, view (compact|full, default full), q, sort (severity|last_seen_desc|event_count_desc, default severity), severity (CRITICAL|HIGH|MEDIUM|LOW|INFORMATIONAL), status (ACTIVE|ARCHIVED|ALL, default ACTIVE), exploit_available, fix_available, deduped_only, resource (linked CloudResource ARN, resource ID, or UID), limit (1..200, default 50), and offset pagination. Returns deterministic findings sorted by severity rank, recency, and UID with actor_summary (principal_id, role_session_name, user_name, access_key_id, remote_ip), is_sample, paged, incident_count, linked_incidents, affected_resources, and truth.omissions for absent or truncated results. Performs warning-backed active-generation AWS aws_warning coverage inspection for GuardDuty, Security Hub, and Inspector v2 only (not AWS Config), scoped by caller grants and account_id, region, and source_service filters: truth.omissions includes source-service-scoped coverage.unread (active scopes that did not read a finding service, e.g. ClaimBudgetExhausted with empty effect or Load, loader-failed, whole-service service_skipped, *-findings-unavailable, or *-account-status-unavailable; also downgrades truth.freshness.state from fresh to stale with cause missing_collector_completion), coverage.capped (configured finding caps or finding-list pagination caps/cycles: pagination-cap-truncated or pagination-token-cycle, emission-stream-gated for Inspector v2; counts are lower bounds), coverage.not_subscribed (source service not subscribed on active scopes, distinguishing unsubscribed from zero findings), coverage.scopes_truncated and coverage.warnings_truncated (inspection bounds hit), and coverage (non-fatal coverage store error, downgrading fresh to stale). Because coverage omissions are warning-backed, scopes without an active generation or without matching aws_warning facts emit no coverage omission, Inspector v2 DISABLED accounts and zero-detector GuardDuty regions emit no warning and are not reported as coverage.not_subscribed, count-aggregation metadata warnings (ListFindingAggregations) are excluded, and with Security Hub cross-region aggregation enabled, warnings are recorded on the aggregator region scope, so filtering only by a linked region does not surface them."
	if tool.Description != wantDesc {
		t.Errorf("Definition(%s) description mismatch:\n got: %q\nwant: %q", name, tool.Description, wantDesc)
	}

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
		propRaw, ok := props[key]
		if !ok {
			t.Errorf("Definition(%s) omits route-read key %q", name, key)
			continue
		}
		if propMap, ok := propRaw.(map[string]any); ok {
			if _, hasMaxLen := propMap["maxLength"]; hasMaxLen {
				t.Errorf("Definition(%s).%s must not declare unsupported maxLength keyword", name, key)
			}
		}
	}
	for _, forbidden := range []string{"scope_ids", "source_services"} {
		if _, exists := props[forbidden]; exists {
			t.Errorf("Definition(%s) must not declare %q", name, forbidden)
		}
	}

	wantPropDescs := map[string]string{
		"account_id":        "Optional AWS account ID filter.",
		"region":            "Optional AWS region filter (e.g. us-east-1).",
		"source_service":    "Optional source service filter (e.g. guardduty, securityhub, inspector2, config), matched against primary and coalesced sources.",
		"category":          "Optional finding category filter (threat, posture, vulnerability, health).",
		"severity":          "Optional uppercase severity filter.",
		"status":            "Optional finding record state filter (defaults to ACTIVE).",
		"exploit_available": "Optional filter matching explicit exploit_available boolean equality (unpopulated findings are excluded).",
		"fix_available":     "Optional filter matching explicit fix_available boolean equality (unpopulated findings are excluded).",
		"deduped_only":      "Optional filter restricting to findings coalesced across multiple security tools (true keeps only cross-tool deduped findings).",
		"resource":          "Optional affected resource filter matching linked CloudResource ARN, resource ID, or UID.",
		"limit":             "Maximum findings returned per page (1..200, default 50).",
		"offset":            "Zero-based pagination offset.",
	}
	assertPropertyDescriptions(t, name, props, wantPropDescs)
	for _, boolKey := range []string{"exploit_available", "fix_available", "deduped_only"} {
		propMap, ok := props[boolKey].(map[string]any)
		if !ok || propMap["type"] != "boolean" {
			t.Errorf("Definition(%s).%s schema = %#v, want boolean type", name, boolKey, props[boolKey])
		}
	}

	sevProp, ok := props["severity"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) severity property is %T, want map[string]any", name, props["severity"])
	}
	wantSevs := []any{"CRITICAL", "HIGH", "MEDIUM", "LOW", "INFORMATIONAL"}
	if sevProp["type"] != "string" || !reflect.DeepEqual(sevProp["enum"], wantSevs) {
		t.Errorf("Definition(%s) severity schema = %#v, want string enum %v", name, sevProp, wantSevs)
	}

	statusProp, ok := props["status"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) status property is %T, want map[string]any", name, props["status"])
	}
	wantStatuses := []any{"ACTIVE", "ARCHIVED", "ALL"}
	if statusProp["type"] != "string" || statusProp["default"] != "ACTIVE" || !reflect.DeepEqual(statusProp["enum"], wantStatuses) {
		t.Errorf("Definition(%s) status schema = %#v, want string default=ACTIVE enum %v", name, statusProp, wantStatuses)
	}

	assertIntBounds(t, name, props, "limit", float64(50), 1, 200)
	offsetProp, ok := props["offset"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) offset property is %T, want map[string]any", name, props["offset"])
	}
	if offsetProp["type"] != "integer" || offsetProp["default"] != float64(0) || offsetProp["minimum"] != float64(0) {
		t.Errorf("Definition(%s) offset schema = %#v, want integer default=0 minimum=0", name, offsetProp)
	}
}

func assertPropertyDescriptions(t *testing.T, toolName string, props map[string]any, want map[string]string) {
	t.Helper()
	for key, wantDesc := range want {
		propMap, ok := props[key].(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s) %s property is %T, want map[string]any", toolName, key, props[key])
		}
		if propMap["description"] != wantDesc {
			t.Errorf("Definition(%s).%s description = %q, want %q", toolName, key, propMap["description"], wantDesc)
		}
	}
}

func assertIntBounds(t *testing.T, toolName string, props map[string]any, key string, wantDefault any, wantMin, wantMax float64) {
	t.Helper()
	propMap, ok := props[key].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) %s property is %T, want map[string]any", toolName, key, props[key])
	}
	if propMap["type"] != "integer" || propMap["minimum"] != wantMin || propMap["maximum"] != wantMax {
		t.Errorf("Definition(%s) %s schema = %#v, want integer minimum=%v maximum=%v", toolName, key, propMap, wantMin, wantMax)
	}
	if wantDefault != nil && propMap["default"] != wantDefault {
		t.Errorf("Definition(%s) %s default = %#v, want %#v", toolName, key, propMap["default"], wantDefault)
	}
}
