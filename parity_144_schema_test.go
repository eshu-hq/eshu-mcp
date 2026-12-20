// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"strings"
	"testing"
)

// TestCloudSecurityParity144Schemas pins the eshu-mcp#144 served schemas
// against core 2d6bff996b: the count_cloud_resources service_kind grouping
// and include_catalog flag (eshu#13059), and the three new closed-world
// read-only tools list_cloud_resource_types (eshu#13059),
// list_cloud_resource_relationships (eshu#13062), and
// list_security_group_rules (eshu#13061).
func TestCloudSecurityParity144Schemas(t *testing.T) {
	t.Parallel()

	t.Run("count_cloud_resources", func(t *testing.T) {
		t.Parallel()
		const name = "count_cloud_resources"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		props := schemaProperties(t, tool)
		assertEnumProp(t, name, props, "group_by", "resource_type", []any{
			"resource_type", "provider", "service_kind", "account_id", "region", "management_origin",
		})
		inc, ok := props["include_catalog"].(map[string]any)
		if !ok || inc["type"] != "boolean" || inc["default"] != false {
			t.Errorf("%s.include_catalog = %#v, want boolean default=false", name, props["include_catalog"])
		}
		for _, want := range []string{"service_kind, account_id, region, management_origin}", "With include_catalog=true"} {
			if !strings.Contains(tool.Description, want) {
				t.Errorf("%s description missing %q: %q", name, want, tool.Description)
			}
		}
	})

	cases := []struct {
		name     string
		title    string
		keys     []string
		required []string
		check    func(t *testing.T, props map[string]any)
	}{
		{
			name:  "list_cloud_resource_types",
			title: "List Cloud Resource Types",
			keys: []string{
				"provider", "service_kind", "region", "account_id", "project_id", "subscription_id",
				"management_origin", "include_catalog", "limit", "after_provider", "after_service_kind",
				"after_resource_type",
			},
			check: func(t *testing.T, props map[string]any) {
				t.Helper()
				const name = "list_cloud_resource_types"
				assertEnumProp(t, name, props, "management_origin", nil, []any{"declared", "applied", "observed"})
				assertIntBounds(t, name, props, "limit", float64(100), 1, 500)
				if inc, ok := props["include_catalog"].(map[string]any); !ok || inc["type"] != "boolean" || inc["default"] != true {
					t.Errorf("%s.include_catalog = %#v, want boolean default=true", name, props["include_catalog"])
				}
			},
		},
		{
			name:  "list_cloud_resource_relationships",
			title: "List Cloud Resource Relationships",
			keys: []string{
				"id", "direction", "relationship_type", "target_type", "account_id", "limit", "cursor",
			},
			required: []string{"id"},
			check: func(t *testing.T, props map[string]any) {
				t.Helper()
				const name = "list_cloud_resource_relationships"
				assertEnumProp(t, name, props, "direction", "both", []any{"inbound", "outbound", "both"})
				assertIntBounds(t, name, props, "limit", float64(50), 1, 200)
			},
		},
		{
			name:  "list_security_group_rules",
			title: "List Security Group Rules",
			keys: []string{
				"account_id", "region", "vpc_id", "security_group_id", "security_group_name",
				"direction", "protocol", "port", "peer_kind", "public_only", "is_public",
				"exposure_class", "cidr_scope", "limit", "cursor",
			},
			check: func(t *testing.T, props map[string]any) {
				t.Helper()
				const name = "list_security_group_rules"
				exposure := []any{"public_any", "public_specific", "rfc1918", "link_local", "private_other", "unknown"}
				assertEnumProp(t, name, props, "exposure_class", nil, exposure)
				assertEnumProp(t, name, props, "cidr_scope", nil, exposure)
				assertEnumProp(t, name, props, "direction", nil, []any{"ingress", "egress"})
				assertEnumProp(t, name, props, "peer_kind", nil, []any{"cidr", "security_group", "prefix_list"})
				assertIntBounds(t, name, props, "limit", float64(50), 1, 200)
				port, ok := props["port"].(map[string]any)
				if !ok || port["type"] != "integer" || port["minimum"] != float64(0) || port["maximum"] != float64(65535) {
					t.Errorf("%s.port = %#v, want integer 0..65535", name, props["port"])
				}
				for _, key := range []string{"public_only", "is_public"} {
					if pm, ok := props[key].(map[string]any); !ok || pm["type"] != "boolean" {
						t.Errorf("%s.%s = %#v, want boolean", name, key, props[key])
					}
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tool, ok := Definition(tc.name)
			if !ok {
				t.Fatalf("Definition(%s) missing", tc.name)
			}
			assertNoAnyOf(t, tool)
			assertReadOnlyAnnotationsWire(t, tc.name, tool)
			if tool.Title != tc.title {
				t.Errorf("%s.Title = %q, want %q", tc.name, tool.Title, tc.title)
			}
			req := RequiredArguments(tc.name)
			if len(req) != len(tc.required) || (len(req) > 0 && !reflect.DeepEqual(req, tc.required)) {
				t.Errorf("RequiredArguments(%s) = %v, want %v", tc.name, req, tc.required)
			}
			schema := mustObjectSchema(t, tc.name, tool)
			if extra, has := schema["additionalProperties"]; !has || extra != false {
				t.Errorf("%s additionalProperties = %#v, want false (closed world)", tc.name, extra)
			}
			props := schemaProperties(t, tool)
			if len(props) != len(tc.keys)+1 {
				t.Errorf("%s declares %d properties, want %d (route keys + fields)", tc.name, len(props), len(tc.keys)+1)
			}
			if _, has := props["fields"]; !has {
				t.Errorf("%s missing universal fields property", tc.name)
			}
			for _, key := range tc.keys {
				raw, exists := props[key]
				if !exists {
					t.Errorf("%s missing property %q", tc.name, key)
					continue
				}
				if pm, ok := raw.(map[string]any); ok {
					if _, hasMax := pm["maxLength"]; hasMax {
						t.Errorf("%s.%s must not declare maxLength", tc.name, key)
					}
				}
			}
			tc.check(t, props)
		})
	}
}
