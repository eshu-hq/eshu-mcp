// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestHostedCodeGraphSchemas pins the hosted detect_changes and get_repo_map
// registrations (eshu-hq/eshu-api#914, eshu-hq/eshu#13400): closed-world
// schemas matching wirecontract/codegraph and eshu-api OpenAPI bounds,
// required repo_id, universal fields projection, read-only annotations,
// core_router inclusion, and curated router_catalog entries.
func TestHostedCodeGraphSchemas(t *testing.T) {
	t.Parallel()

	coreNames := CoreRouterNames()
	for _, wantCore := range []string{"detect_changes", "get_repo_map"} {
		if !slices.Contains(coreNames, wantCore) {
			t.Errorf("CoreRouterNames() = %v, want %q included", coreNames, wantCore)
		}
	}

	catalog := RouterCatalog()

	t.Run("detect_changes", func(t *testing.T) {
		t.Parallel()
		const name = "detect_changes"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		if tool.Title != "Detect Changes" {
			t.Errorf("%s.Title = %q, want %q", name, tool.Title, "Detect Changes")
		}
		if !strings.Contains(tool.Description, "POST /api/v0/code/detect-changes") {
			t.Errorf("%s description missing route reference: %q", name, tool.Description)
		}
		if req := RequiredArguments(name); !reflect.DeepEqual(req, []string{"repo_id"}) {
			t.Errorf("RequiredArguments(%s) = %v, want [repo_id]", name, req)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, has := schema["additionalProperties"]; !has || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		wantKeys := []string{
			"repo_id",
			"base_ref",
			"commit_range",
			"changed_files",
			"staged",
			"include_untracked",
			"max_depth",
			"max_callers_per_symbol",
			"limit",
			"offset",
			"fields",
		}
		if len(props) != len(wantKeys) {
			t.Errorf("%s declares %d properties, want %d", name, len(props), len(wantKeys))
		}
		for _, k := range wantKeys {
			if _, exists := props[k]; !exists {
				t.Errorf("%s missing property %q", name, k)
			}
		}
		assertIntBounds(t, name, props, "max_depth", float64(3), 1, 6)
		assertIntBounds(t, name, props, "max_callers_per_symbol", float64(15), 1, 50)
		assertIntBounds(t, name, props, "limit", float64(50), 1, 200)
		assertIntBounds(t, name, props, "offset", float64(0), 0, 10000)

		for _, boolKey := range []string{"staged", "include_untracked"} {
			pm, ok := props[boolKey].(map[string]any)
			if !ok || pm["type"] != "boolean" || pm["default"] != false {
				t.Errorf("%s.%s = %#v, want boolean default=false", name, boolKey, props[boolKey])
			}
		}

		// Verify nested changed_files schema matches wirecontract/codegraph.
		cf, ok := props["changed_files"].(map[string]any)
		if !ok || cf["type"] != "array" {
			t.Fatalf("%s.changed_files = %#v, want array", name, props["changed_files"])
		}
		cfItem, ok := cf["items"].(map[string]any)
		if !ok || cfItem["type"] != "object" || cfItem["additionalProperties"] != false {
			t.Fatalf("%s.changed_files.items = %#v, want closed object", name, cf["items"])
		}
		cfProps, ok := cfItem["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s.changed_files.items.properties missing", name)
		}
		assertEnumProp(t, name+".changed_files", cfProps, "status", nil, []any{
			"added", "modified", "deleted", "renamed", "untracked",
		})
		rangesProp, ok := cfProps["ranges"].(map[string]any)
		if !ok || rangesProp["type"] != "array" {
			t.Fatalf("%s.changed_files.ranges = %#v, want array", name, cfProps["ranges"])
		}
		rangeItem, ok := rangesProp["items"].(map[string]any)
		if !ok || rangeItem["type"] != "object" || rangeItem["additionalProperties"] != false {
			t.Fatalf("%s.changed_files.ranges.items = %#v, want closed object", name, rangesProp["items"])
		}

		ex, ok := Example(name)
		if !ok || ex["repo_id"] == "" {
			t.Errorf("Example(%s) = (%#v, %v), want repo_id example", name, ex, ok)
		}
		row, ok := catalog[name]
		if !ok || len(row.Intents) == 0 {
			t.Errorf("RouterCatalog()[%s] = (%+v, %v), want non-empty intents", name, row, ok)
		}
	})

	t.Run("get_repo_map", func(t *testing.T) {
		t.Parallel()
		const name = "get_repo_map"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertReadOnlyAnnotationsWire(t, name, tool)
		if tool.Title != "Get Repo Map" {
			t.Errorf("%s.Title = %q, want %q", name, tool.Title, "Get Repo Map")
		}
		if !strings.Contains(tool.Description, "POST /api/v0/code/repo-map") {
			t.Errorf("%s description missing route reference: %q", name, tool.Description)
		}
		if req := RequiredArguments(name); !reflect.DeepEqual(req, []string{"repo_id"}) {
			t.Errorf("RequiredArguments(%s) = %v, want [repo_id]", name, req)
		}
		schema := mustObjectSchema(t, name, tool)
		if extra, has := schema["additionalProperties"]; !has || extra != false {
			t.Errorf("%s additionalProperties = %#v, want false", name, extra)
		}
		props := schemaProperties(t, tool)
		wantKeys := []string{"repo_id", "max_hubs", "max_clusters", "max_bytes", "fields"}
		if len(props) != len(wantKeys) {
			t.Errorf("%s declares %d properties, want %d", name, len(props), len(wantKeys))
		}
		for _, k := range wantKeys {
			if _, exists := props[k]; !exists {
				t.Errorf("%s missing property %q", name, k)
			}
		}
		assertIntBounds(t, name, props, "max_hubs", float64(20), 1, 100)
		assertIntBounds(t, name, props, "max_clusters", float64(15), 1, 100)
		assertIntBounds(t, name, props, "max_bytes", float64(6000), 512, 6000)

		ex, ok := Example(name)
		if !ok || ex["repo_id"] == "" {
			t.Errorf("Example(%s) = (%#v, %v), want repo_id example", name, ex, ok)
		}
		row, ok := catalog[name]
		if !ok || len(row.Intents) == 0 {
			t.Errorf("RouterCatalog()[%s] = (%+v, %v), want non-empty intents", name, row, ok)
		}
	})
}
