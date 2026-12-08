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
	if len(props) != len(keys) {
		t.Errorf("Definition(%s) declares %d properties, want %d matching route reads", name, len(props), len(keys))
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

	wantDesc := "Investigate a bounded six-domain security blast radius for an EC2 host via POST /api/v0/impact/host-blast-radius. Provide at least one selector (uid, arn, instance_id, or hostname). Covers ingress_edge, host_posture_and_cves (IMDS, SSM, EOL, CVEs, toxic findings), iam_blast_radius, vpc_lateral_reachability, code_and_iac_ownership (authoritative separated from heuristic_tag_candidates), and forensic_log_locations."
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
	if len(props) != len(keys) {
		t.Errorf("Definition(%s) declares %d properties, want %d matching route reads", name, len(props), len(keys))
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
