// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"reflect"
	"strings"
	"testing"
)

// TestRelationshipEdgesDeclaresCursorAndVerbParity pins the eshu-hq/eshu#12709
// (Part of eshu-hq/eshu#12639) schema contract for list_relationship_edges:
// required stays ["verb"], optional string "cursor" is declared, the tool
// description documents truncated/has_more/next_cursor paging plus
// repository-level DEPENDS_ON parity and the SATISFIED_BY and
// READS_REMOTE_STATE verbs, the verb description names the new verbs, verb
// carries no closed enum, and the schema has no top-level anyOf/oneOf and no
// unsupported maxLength keyword.
func TestRelationshipEdgesDeclaresCursorAndVerbParity(t *testing.T) {
	t.Parallel()

	const name = "list_relationship_edges"
	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); !reflect.DeepEqual(req, []string{"verb"}) {
		t.Errorf("RequiredArguments(%s) = %v, want [verb]", name, req)
	}
	assertDeclaresOptionalString(t, tool, "cursor")

	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", name, tool.InputSchema)
	}
	if _, hasOneOf := schema["oneOf"]; hasOneOf {
		t.Errorf("Definition(%s) declares top-level oneOf, want none", name)
	}
	props := schemaProperties(t, tool)
	if len(props) != 5 {
		t.Errorf("Definition(%s) declares %d properties, want 5 (verb, source_tool, limit, cursor, fields)", name, len(props))
	}
	if _, hasFields := props["fields"]; !hasFields {
		t.Errorf("Definition(%s) missing universal fields property", name)
	}
	for _, fragment := range []string{
		"truncated and has_more are set",
		"pass next_cursor as cursor",
		"repository-level",
		"DEPENDS_ON",
		"SATISFIED_BY",
		"READS_REMOTE_STATE",
	} {
		if !strings.Contains(tool.Description, fragment) {
			t.Errorf("Definition(%s) description = %q, want substring %q", name, tool.Description, fragment)
		}
	}

	verbProp, ok := props["verb"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).verb = %T, want map[string]any", name, props["verb"])
	}
	if _, hasEnum := verbProp["enum"]; hasEnum {
		t.Errorf("Definition(%s).verb declares enum %#v, want none (open catalog verb)", name, verbProp["enum"])
	}
	verbDesc, ok := verbProp["description"].(string)
	if !ok {
		t.Fatalf("Definition(%s).verb description = %T, want string", name, verbProp["description"])
	}
	for _, fragment := range []string{"SATISFIED_BY", "READS_REMOTE_STATE"} {
		if !strings.Contains(verbDesc, fragment) {
			t.Errorf("Definition(%s).verb description = %q, want substring %q", name, verbDesc, fragment)
		}
	}

	for key, rawProp := range props {
		propMap, ok := rawProp.(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s).%s = %T, want map[string]any", name, key, rawProp)
		}
		if _, hasMaxLen := propMap["maxLength"]; hasMaxLen {
			t.Errorf("Definition(%s).%s must not declare unsupported maxLength keyword", name, key)
		}
	}
}

// TestIndexedRepositoriesDeclaresOrgAndIncludeStubs pins the
// eshu-hq/eshu#12710 (Part of eshu-hq/eshu#12639) schema contract for
// list_indexed_repositories: empty required list, optional string "org",
// optional boolean "include_stubs" (default false), a tool description
// documenting default stub exclusion, and no top-level anyOf/oneOf and no
// unsupported maxLength keyword.
func TestIndexedRepositoriesDeclaresOrgAndIncludeStubs(t *testing.T) {
	t.Parallel()

	const name = "list_indexed_repositories"
	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	assertNoAnyOf(t, tool)
	if req := RequiredArguments(name); len(req) != 0 {
		t.Errorf("RequiredArguments(%s) = %v, want empty", name, req)
	}
	assertDeclaresOptionalString(t, tool, "org")

	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", name, tool.InputSchema)
	}
	if _, hasOneOf := schema["oneOf"]; hasOneOf {
		t.Errorf("Definition(%s) declares top-level oneOf, want none", name)
	}
	props := schemaProperties(t, tool)
	if len(props) != 7 {
		t.Errorf("Definition(%s) declares %d properties, want 7 (limit, name, offset, projection, org, include_stubs, fields)", name, len(props))
	}
	if _, hasFields := props["fields"]; !hasFields {
		t.Errorf("Definition(%s) missing universal fields property", name)
	}
	for _, fragment := range []string{
		"Unindexed stub and empty-name placeholder nodes are excluded by default",
		"include_stubs=true",
		"name and org filters",
	} {
		if !strings.Contains(tool.Description, fragment) {
			t.Errorf("Definition(%s) description = %q, want substring %q", name, tool.Description, fragment)
		}
	}

	stubsProp, ok := props["include_stubs"].(map[string]any)
	if !ok {
		t.Fatalf("Definition(%s).include_stubs = %T, want map[string]any", name, props["include_stubs"])
	}
	if stubsProp["type"] != "boolean" || stubsProp["default"] != false {
		t.Errorf("Definition(%s).include_stubs = %#v, want boolean default=false", name, stubsProp)
	}

	for key, rawProp := range props {
		propMap, ok := rawProp.(map[string]any)
		if !ok {
			t.Fatalf("Definition(%s).%s = %T, want map[string]any", name, key, rawProp)
		}
		if _, hasMaxLen := propMap["maxLength"]; hasMaxLen {
			t.Errorf("Definition(%s).%s must not declare unsupported maxLength keyword", name, key)
		}
	}
}

// TestWaveCEcosystemDescriptionDocumentsFilters pins the eshu-hq/eshu#12711
// (Part of eshu-hq/eshu#12639) tool-description contract for
// get_ecosystem_dependency_graph: the description documents the org and
// include_stubs repository filters, the verbs and exclude_tools edge filters,
// and the edges_truncated capped-edge signal. Property shapes are pinned by
// TestEcosystemDependencyGraphCoversRouteReadKeys.
func TestWaveCEcosystemDescriptionDocumentsFilters(t *testing.T) {
	t.Parallel()

	const name = "get_ecosystem_dependency_graph"
	tool, ok := Definition(name)
	if !ok {
		t.Fatalf("Definition(%s) missing", name)
	}
	for _, fragment := range []string{
		"Optional org (organization/owner prefix) and include_stubs filters",
		"verbs restricts returned edges to specific relationship verbs",
		"exclude_tools drops edges stamped by the named source_tool extractors",
		"edges_truncated is present and true only when an edge cap cut this page's edge set",
	} {
		if !strings.Contains(tool.Description, fragment) {
			t.Errorf("Definition(%s) description = %q, want substring %q", name, tool.Description, fragment)
		}
	}
}
