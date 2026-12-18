// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"strings"
	"testing"
)

// TestWave12Parity141Schemas pins eshu#12974/#12975/#12976 schema parity as
// synced by eshu-mcp#141 on search_file_content, search_entity_content,
// list_cloud_resources, count_cloud_resources, and list_ci_cd_deployments.
func TestWave12Parity141Schemas(t *testing.T) {
	t.Parallel()

	t.Run("search_file_content", func(t *testing.T) {
		t.Parallel()

		const name = "search_file_content"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertRequired(t, name, []string{"pattern"})
		props := schemaProperties(t, tool)

		lockProp, ok := props["include_lockfiles"].(map[string]any)
		if !ok || lockProp["type"] != "boolean" || lockProp["default"] != false {
			t.Errorf("%s.include_lockfiles = %#v, want boolean default=false", name, props["include_lockfiles"])
		}
		if desc, hasDesc := lockProp["description"].(string); !hasDesc || !strings.Contains(desc, "262144") {
			t.Errorf("%s.include_lockfiles description missing 262144 bound: %q", name, desc)
		}
		for _, key := range []string{"language", "path_prefix"} {
			pm, ok := props[key].(map[string]any)
			if !ok || pm["type"] != "string" {
				t.Errorf("%s.%s = %#v, want string", name, key, props[key])
			}
		}
		assertEnumProp(t, name, props, "order", "ordered", []any{"ordered", "unordered"})
		assertIntBounds(t, name, props, "budget_ms", nil, 100, 10000)
		if !strings.Contains(tool.Description, "pass include_lockfiles=true to search them") {
			t.Errorf("%s description missing include_lockfiles guidance", name)
		}
		if !strings.Contains(tool.Description, "language or path_prefix to narrow unscoped or grouped calls") {
			t.Errorf("%s description missing language/path_prefix guidance", name)
		}
	})

	t.Run("search_entity_content", func(t *testing.T) {
		t.Parallel()

		const name = "search_entity_content"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		assertRequired(t, name, []string{"pattern"})
		props := schemaProperties(t, tool)

		lockProp, ok := props["include_lockfiles"].(map[string]any)
		if !ok || lockProp["type"] != "boolean" || lockProp["default"] != false {
			t.Errorf("%s.include_lockfiles = %#v, want boolean default=false", name, props["include_lockfiles"])
		}
		assertEnumProp(t, name, props, "order", "ordered", []any{"ordered", "unordered"})
		assertIntBounds(t, name, props, "budget_ms", nil, 100, 10000)
		if !strings.Contains(tool.Description, "65,536 bytes (64 KiB) by default") {
			t.Errorf("%s description missing 64 KiB default cap: %q", name, tool.Description)
		}
		limitProp, ok := props["limit"].(map[string]any)
		if !ok {
			t.Fatalf("%s.limit = %#v, want object", name, props["limit"])
		}
		if desc, hasDesc := limitProp["description"].(string); !hasDesc || !strings.Contains(desc, "65,536-byte") || strings.Contains(desc, "262,144-byte") {
			t.Errorf("%s.limit description = %q, want 65,536-byte cap", name, desc)
		}
	})

	t.Run("list_cloud_resources", func(t *testing.T) {
		t.Parallel()

		const name = "list_cloud_resources"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		props := schemaProperties(t, tool)
		for _, key := range []string{"attributes", "attribute_prefix"} {
			pm, ok := props[key].(map[string]any)
			if !ok || pm["type"] != "object" {
				t.Errorf("%s.%s = %#v, want object", name, key, props[key])
			}
		}
		qProp, ok := props["q"].(map[string]any)
		if !ok {
			t.Fatalf("%s.q = %#v, want object", name, props["q"])
		}
		if qProp["minLength"] != float64(3) {
			t.Errorf("%s.q.minLength = %#v, want 3", name, qProp["minLength"])
		}
		if desc, hasDesc := qProp["description"].(string); !hasDesc || !strings.Contains(desc, "allowlisted attribute values") {
			t.Errorf("%s.q description missing attribute values: %q", name, desc)
		}
		if !strings.Contains(tool.Description, "attributes (exact non-secret allowlisted attribute containment") {
			t.Errorf("%s description missing attributes filter: %q", name, tool.Description)
		}
		if !strings.Contains(tool.Description, "attribute_prefix (case-insensitive prefix match on allowlisted attributes") {
			t.Errorf("%s description missing attribute_prefix filter: %q", name, tool.Description)
		}
		if !strings.Contains(tool.Description, "matches scalar fields and allowlisted attribute values") {
			t.Errorf("%s description missing expanded q coverage: %q", name, tool.Description)
		}
	})

	t.Run("count_cloud_resources", func(t *testing.T) {
		t.Parallel()

		const name = "count_cloud_resources"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		props := schemaProperties(t, tool)
		for _, key := range []string{"attributes", "attribute_prefix"} {
			pm, ok := props[key].(map[string]any)
			if !ok || pm["type"] != "object" {
				t.Errorf("%s.%s = %#v, want object", name, key, props[key])
			}
		}
		assertIntBounds(t, name, props, "offset", float64(0), 0, 10000)
		if !strings.Contains(tool.Description, "owning_repo_id, attributes, attribute_prefix, and q") {
			t.Errorf("%s description missing attributes filters: %q", name, tool.Description)
		}
	})

	t.Run("list_ci_cd_deployments", func(t *testing.T) {
		t.Parallel()

		const name = "list_ci_cd_deployments"
		tool, ok := Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		assertNoAnyOf(t, tool)
		props := schemaProperties(t, tool)
		providerProp, ok := props["provider"].(map[string]any)
		if !ok {
			t.Fatalf("%s.provider = %#v, want object", name, props["provider"])
		}
		if desc, hasDesc := providerProp["description"].(string); !hasDesc || !strings.Contains(desc, "github_actions") {
			t.Errorf("%s.provider description missing github_actions: %q", name, desc)
		}
		if !strings.Contains(tool.Description, "collector_readiness") {
			t.Errorf("%s description missing collector_readiness: %q", name, tool.Description)
		}
		if !strings.Contains(tool.Description, "deployment_coverage") {
			t.Errorf("%s description missing deployment_coverage: %q", name, tool.Description)
		}
		if !strings.Contains(tool.Description, "list_ci_cd_runs") {
			t.Errorf("%s description missing list_ci_cd_runs hints: %q", name, tool.Description)
		}
	})
}
