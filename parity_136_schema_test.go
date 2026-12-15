// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"strings"
	"testing"
)

// TestSecurityTriageParity136Schemas pins the eshu-mcp#136 schema additions on
// list_security_findings, count_security_findings, get_incident_context, and
// the two new closed-world read-only tools (get_security_findings_coverage and
// get_security_cloudtrail_activity).
func TestSecurityTriageParity136Schemas(t *testing.T) {
	t.Parallel()

	t.Run("list_security_findings", func(t *testing.T) {
		t.Parallel()
		const name = "list_security_findings"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		props := schemaProperties(t, tool)

		for _, tsKey := range []string{"until", "first_seen_since", "first_seen_until"} {
			pm, ok := props[tsKey].(map[string]any)
			if !ok || pm["type"] != "string" || pm["format"] != "date-time" {
				t.Errorf("%s.%s = %#v, want string date-time", name, tsKey, props[tsKey])
			}
		}
		for _, strKey := range []string{"remote_ip", "principal_arn", "access_key_id", "role_session_name"} {
			pm, ok := props[strKey].(map[string]any)
			if !ok || pm["type"] != "string" {
				t.Errorf("%s.%s = %#v, want string", name, strKey, props[strKey])
			}
			if _, hasMaxLen := pm["maxLength"]; hasMaxLen {
				t.Errorf("%s.%s must not declare unsupported maxLength", name, strKey)
			}
		}
		incProp, ok := props["include_samples"].(map[string]any)
		if !ok || incProp["type"] != "boolean" || incProp["default"] != false {
			t.Errorf("%s.include_samples = %#v, want boolean default=false", name, props["include_samples"])
		}
		pagedProp, ok := props["paged"].(map[string]any)
		if !ok || pagedProp["type"] != "boolean" {
			t.Errorf("%s.paged = %#v, want boolean", name, props["paged"])
		}
		assertEnumProp(t, name, props, "view", "full", []any{"compact", "full"})
	})

	t.Run("count_security_findings", func(t *testing.T) {
		t.Parallel()
		const name = "count_security_findings"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		props := schemaProperties(t, tool)

		for _, tsKey := range []string{"until", "first_seen_since", "first_seen_until"} {
			pm, ok := props[tsKey].(map[string]any)
			if !ok || pm["type"] != "string" || pm["format"] != "date-time" {
				t.Errorf("%s.%s = %#v, want string date-time", name, tsKey, props[tsKey])
			}
		}
		for _, strKey := range []string{"remote_ip", "principal_arn", "access_key_id", "role_session_name"} {
			pm, ok := props[strKey].(map[string]any)
			if !ok || pm["type"] != "string" {
				t.Errorf("%s.%s = %#v, want string", name, strKey, props[strKey])
			}
		}
		incProp, ok := props["include_samples"].(map[string]any)
		if !ok || incProp["type"] != "boolean" || incProp["default"] != false {
			t.Errorf("%s.include_samples = %#v, want boolean default=false", name, props["include_samples"])
		}
		assertEnumProp(t, name, props, "sort", "count_desc", []any{"count_desc", "critical_desc", "key_asc"})
	})

	t.Run("get_security_findings_coverage", func(t *testing.T) {
		t.Parallel()
		const name = "get_security_findings_coverage"
		keys := []string{"account_id", "region", "source_service", "status", "limit", "offset"}

		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		if tool.Title != "Get Security Findings Coverage" {
			t.Errorf("%s.Title = %q, want Get Security Findings Coverage", name, tool.Title)
		}
		if req := RequiredArguments(name); len(req) != 0 {
			t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, hasExtra := schema["additionalProperties"]; !hasExtra || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		if len(props) != len(keys)+1 {
			t.Errorf("%s declares %d properties, want %d (route keys + fields)", name, len(props), len(keys)+1)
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
					t.Errorf("%s.%s must not declare maxLength", name, k)
				}
			}
		}
		assertEnumProp(t, name, props, "source_service", nil, []any{"guardduty", "securityhub", "inspector2", "config"})
		assertEnumProp(t, name, props, "status", nil, []any{"covered", "unread", "capped", "not_subscribed", "failed"})
		assertIntBounds(t, name, props, "limit", float64(50), 1, 200)
		assertIntBounds(t, name, props, "offset", float64(0), 0, 10000)
	})

	t.Run("get_security_cloudtrail_activity", func(t *testing.T) {
		t.Parallel()
		const name = "get_security_cloudtrail_activity"
		keys := []string{"finding_uid", "account_id", "region", "anchor_kind", "anchor_value", "limit", "offset"}

		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		if tool.Title != "Get Security CloudTrail Activity" {
			t.Errorf("%s.Title = %q, want Get Security CloudTrail Activity", name, tool.Title)
		}
		if !strings.Contains(tool.Description, "never executes live AWS API calls") {
			t.Errorf("%s description must document read-only stored query with no live AWS calls: %q", name, tool.Description)
		}
		if req := RequiredArguments(name); len(req) != 0 {
			t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, hasExtra := schema["additionalProperties"]; !hasExtra || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		if len(props) != len(keys)+1 {
			t.Errorf("%s declares %d properties, want %d (route keys + fields)", name, len(props), len(keys)+1)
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
					t.Errorf("%s.%s must not declare maxLength", name, k)
				}
			}
		}
		assertEnumProp(t, name, props, "anchor_kind", nil, []any{"access_key_id", "principal_arn"})
		assertIntBounds(t, name, props, "limit", float64(25), 1, 100)
		assertIntBounds(t, name, props, "offset", float64(0), 0, 10000)
	})

	t.Run("get_incident_context_documents_linked_security_findings", func(t *testing.T) {
		t.Parallel()
		tool, ok := Definition("get_incident_context")
		if !ok {
			t.Fatal("Definition(get_incident_context) missing")
		}
		if !strings.Contains(tool.Description, "linked_security_findings") {
			t.Errorf("get_incident_context description missing linked_security_findings: %q", tool.Description)
		}
	})
}
