// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"testing"
)

// TestDeploymentConfigInventoryCoversRouteReadKeys pins the audited 9 schema
// properties, empty required list, additionalProperties: false, config_kind
// enum, integer limit bounds (1..200, default 50), absence of top-level anyOf,
// and exact core descriptions for list_deployment_config_inventory
// (eshu-hq/eshu#12308); live dispatcher-to-schema parity is enforced by
// internal/dispatch.TestDeploymentConfigInventoryRouteForwardedKeysDeclaredInSchema.
func TestDeploymentConfigInventoryCoversRouteReadKeys(t *testing.T) {
	t.Parallel()

	const name = "list_deployment_config_inventory"
	keys := []string{
		"repo_id",
		"service_id",
		"service_name",
		"config_kind",
		"provider",
		"jndi_name",
		"host",
		"limit",
		"cursor",
	}

	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); len(req) != 0 {
		t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
	}

	wantDesc := "List non-secret structural metadata extracted from Java deployment XML (WEB-INF/web.xml, context.xml, server.xml, components.xml, pages.xml), Java .properties, and Jinja2 XML/.properties server templates: datasources, JNDI resources, servlet/framework declarations, and secret references. Scope optionally with repo_id, service_id, or service_name; filter by config_kind, provider, jndi_name, or host. Rows are ordered deterministically by (repo_id, relative_path, start_line, entity_id); pass next_cursor as cursor when truncated is true. Literal secret values and source_cache bodies are unconditionally withheld."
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
		"repo_id":      "Repository id or selector (resolved within caller grants).",
		"service_id":   "Workload or service node id resolved via Neo4j to owning repositories.",
		"service_name": "Workload or service name resolved via Neo4j to owning repositories.",
		"config_kind":  "Optional deployment configuration entity kind.",
		"provider":     "Optional secret reference provider filter (vault, ansible_vault, ssm, env, jasypt, placeholder, properties_placeholder, or future providers).",
		"jndi_name":    "Optional exact JNDI name filter.",
		"host":         "Optional exact datasource or resource hostname filter.",
		"limit":        "Maximum entities to return (default 50, max 200).",
		"cursor":       "Opaque next_cursor from a prior truncated page.",
	}
	for key, wantPropDesc := range wantPropDescs {
		propMap, ok := props[key].(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s) %s property is %T, want map[string]any", name, key, props[key])
		}
		if propMap["description"] != wantPropDesc {
			t.Errorf("Definition(%s).%s description = %q, want %q", name, key, propMap["description"], wantPropDesc)
		}
	}

	kindProp, ok := props["config_kind"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) config_kind property is %T, want map[string]any", name, props["config_kind"])
	}
	wantKinds := []any{"datasource", "jndi_resource", "servlet_declaration", "secret_reference"}
	if kindProp["type"] != "string" || !reflect.DeepEqual(kindProp["enum"], wantKinds) {
		t.Errorf("Definition(%s) config_kind schema = %#v, want string enum %v", name, kindProp, wantKinds)
	}

	limitProp, ok := props["limit"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) limit property is %T, want map[string]any", name, props["limit"])
	}
	if limitProp["type"] != "integer" || limitProp["default"] != float64(50) || limitProp["minimum"] != float64(1) || limitProp["maximum"] != float64(200) {
		t.Errorf("Definition(%s) limit schema = %#v, want integer default=50 minimum=1 maximum=200", name, limitProp)
	}
}
