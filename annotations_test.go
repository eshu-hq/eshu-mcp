// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package registry

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func assertReadOnlyAnnotationsWire(t *testing.T, label string, tool ToolDefinition) {
	t.Helper()
	if tool.Annotations == nil {
		t.Fatalf("%s: Annotations is nil, want read-only hints", label)
	}
	if !tool.Annotations.ReadOnlyHint ||
		tool.Annotations.DestructiveHint ||
		!tool.Annotations.IdempotentHint ||
		tool.Annotations.OpenWorldHint {
		t.Fatalf("%s: Annotations = %+v, want {ReadOnly:true Destructive:false Idempotent:true OpenWorld:false}", label, *tool.Annotations)
	}
	raw, err := json.Marshal(tool)
	if err != nil {
		t.Fatalf("%s: marshal tool: %v", label, err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatalf("%s: unmarshal tool wire JSON: %v", label, err)
	}
	ann, ok := wire["annotations"].(map[string]any)
	if !ok {
		t.Fatalf("%s: wire JSON missing annotations object: %s", label, raw)
	}
	want := map[string]bool{
		"readOnlyHint":    true,
		"destructiveHint": false,
		"idempotentHint":  true,
		"openWorldHint":   false,
	}
	for k, wantVal := range want {
		gotVal, exists := ann[k]
		if !exists {
			t.Errorf("%s: wire annotations missing key %q (must not be omitted): %s", label, k, raw)
			continue
		}
		if gotBool, ok := gotVal.(bool); !ok || gotBool != wantVal {
			t.Errorf("%s: wire annotations[%q] = %#v, want %v", label, k, gotVal, wantVal)
		}
	}
	if !strings.Contains(string(raw), `"destructiveHint":false`) || !strings.Contains(string(raw), `"openWorldHint":false`) {
		t.Errorf("%s: wire JSON omitted false hints: %s", label, raw)
	}
}

func TestToolDefinitionsCarryReadOnlyAnnotations(t *testing.T) {
	t.Parallel()

	defs := Definitions()
	if len(defs) == 0 {
		t.Fatal("Definitions() is empty")
	}
	for _, tool := range defs {
		assertReadOnlyAnnotationsWire(t, "Definitions/"+tool.Name, tool)
	}

	single, ok := Definition(defs[0].Name)
	if !ok {
		t.Fatalf("Definition(%q) missing", defs[0].Name)
	}
	assertReadOnlyAnnotationsWire(t, "Definition/"+single.Name, single)

	routerTools := RouterTools()
	if len(routerTools) != 3 {
		t.Fatalf("len(RouterTools()) = %d, want 3", len(routerTools))
	}
	for _, tool := range routerTools {
		assertReadOnlyAnnotationsWire(t, "RouterTools/"+tool.Name, tool)
	}

	// Mutating returned annotations must never leak back into cached definitions.
	defs[0].Annotations.ReadOnlyHint = false
	defs[0].Annotations.DestructiveHint = true
	if fresh := Definitions()[0]; !fresh.Annotations.ReadOnlyHint || fresh.Annotations.DestructiveHint {
		t.Fatalf("Definitions() shared Annotations pointer across calls: %+v", *fresh.Annotations)
	}
	routerTools[0].Annotations.ReadOnlyHint = false
	routerTools[0].Annotations.OpenWorldHint = true
	if fresh := RouterTools()[0]; !fresh.Annotations.ReadOnlyHint || fresh.Annotations.OpenWorldHint {
		t.Fatalf("RouterTools() shared Annotations pointer across calls: %+v", *fresh.Annotations)
	}

	// cloneAnnotations produces an independent copy for both nil and non-nil inputs.
	orig := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}
	copied := cloneAnnotations(orig)
	copied.ReadOnlyHint = false
	if !orig.ReadOnlyHint {
		t.Fatal("cloneAnnotations returned an aliased pointer")
	}
	if fromNil := cloneAnnotations(nil); fromNil == nil || !fromNil.ReadOnlyHint || fromNil.DestructiveHint {
		t.Fatalf("cloneAnnotations(nil) = %+v, want read-only defaults", fromNil)
	}
}

func TestFindToolSchemaDeclaresSecurityCloudAnchors(t *testing.T) {
	t.Parallel()

	var findTool ToolDefinition
	var found bool
	for _, tool := range RouterTools() {
		if tool.Name == "find_tool" {
			findTool = tool
			found = true
			break
		}
	}
	if !found {
		t.Fatal("find_tool missing from RouterTools()")
	}
	schema, ok := findTool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("find_tool schema = %T, want map[string]any", findTool.InputSchema)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("find_tool properties = %T, want map[string]any", schema["properties"])
	}
	anchorsSchema, ok := props["anchors"].(map[string]any)
	if !ok {
		t.Fatalf("find_tool anchors schema = %T, want map[string]any", props["anchors"])
	}
	anchorProps, ok := anchorsSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("find_tool anchors.properties = %T, want map[string]any", anchorsSchema["properties"])
	}

	wantAnchors := []string{
		"account_id",
		"arn",
		"cve_id",
		"environment",
		"image_digest",
		"instance_id",
		"package_id",
		"repo_id",
		"service_id",
		"workload_id",
	}
	gotAnchors := make([]string, 0, len(anchorProps))
	for name, rawProp := range anchorProps {
		gotAnchors = append(gotAnchors, name)
		propMap, ok := rawProp.(map[string]any)
		if !ok {
			t.Errorf("anchors.properties[%q] = %T, want object", name, rawProp)
			continue
		}
		if propMap["type"] != "string" {
			t.Errorf("anchors.properties[%q].type = %v, want string", name, propMap["type"])
		}
		desc, ok := propMap["description"].(string)
		if !ok || strings.TrimSpace(desc) == "" {
			t.Errorf("anchors.properties[%q] has empty description", name)
		}
	}
	slices.Sort(gotAnchors)
	if !slices.Equal(gotAnchors, wantAnchors) {
		t.Fatalf("find_tool anchors = %v, want %v", gotAnchors, wantAnchors)
	}
}
