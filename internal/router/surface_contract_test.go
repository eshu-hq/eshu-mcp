// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// TestRouterSurfaceMatchesContract pins eshu-mcp#184: the router_surface block
// in contracts/tool-registry/v1/tools.json must match internal/router/tools.go
// constants, Intercepts, and registry.RouterTools() without drift.
func TestRouterSurfaceMatchesContract(t *testing.T) {
	t.Parallel()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed")
	}
	toolsPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "contracts", "tool-registry", "v1", "tools.json")
	raw, err := os.ReadFile(toolsPath)
	if err != nil {
		t.Fatalf("read %s: %v", toolsPath, err)
	}
	var doc struct {
		RouterSurface struct {
			FindTool       string `json:"find_tool"`
			CallTool       string `json:"call_tool"`
			BatchCallTools string `json:"batch_call_tools"`
			DefaultLimit   int    `json:"default_limit"`
			MaxLimit       int    `json:"max_limit"`
			MaxBatchCalls  int    `json:"max_batch_calls"`
			Note           string `json:"note"`
		} `json:"router_surface"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal %s: %v", toolsPath, err)
	}
	rs := doc.RouterSurface

	if rs.FindTool != FindToolName {
		t.Errorf("router_surface.find_tool = %q, want %q", rs.FindTool, FindToolName)
	}
	if rs.CallTool != CallToolName {
		t.Errorf("router_surface.call_tool = %q, want %q", rs.CallTool, CallToolName)
	}
	if rs.BatchCallTools != BatchCallToolName {
		t.Errorf("router_surface.batch_call_tools = %q, want %q", rs.BatchCallTools, BatchCallToolName)
	}
	if rs.DefaultLimit != DefaultLimit {
		t.Errorf("router_surface.default_limit = %d, want %d", rs.DefaultLimit, DefaultLimit)
	}
	if rs.MaxLimit != MaxLimit {
		t.Errorf("router_surface.max_limit = %d, want %d", rs.MaxLimit, MaxLimit)
	}
	if rs.MaxBatchCalls != MaxBatchCalls {
		t.Errorf("router_surface.max_batch_calls = %d, want %d", rs.MaxBatchCalls, MaxBatchCalls)
	}
	if strings.Contains(rs.Note, "TestToolRegistryCensusRouterSurface") {
		t.Errorf("router_surface.note still references stale nonexistent test TestToolRegistryCensusRouterSurface: %q", rs.Note)
	}
	if !strings.Contains(rs.Note, "TestRouterSurfaceMatchesContract") {
		t.Errorf("router_surface.note = %q, want reference to TestRouterSurfaceMatchesContract", rs.Note)
	}

	contractNames := []string{rs.FindTool, rs.CallTool, rs.BatchCallTools}
	routerDefs := registry.RouterTools()
	servedNames := make([]string, 0, len(routerDefs))
	for _, def := range routerDefs {
		servedNames = append(servedNames, def.Name)
		if !Intercepts(def.Name) {
			t.Errorf("Intercepts(%q) = false, want true for every router tool", def.Name)
		}
	}
	if !reflect.DeepEqual(contractNames, servedNames) {
		t.Errorf("router_surface tool names = %v, want registry.RouterTools() names %v", contractNames, servedNames)
	}

	// Verify router tool schemas agree with the pinned limits.
	for _, def := range routerDefs {
		schema, ok := def.InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s inputSchema = %T, want map[string]any", def.Name, def.InputSchema)
		}
		props, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s properties = %T, want map[string]any", def.Name, schema["properties"])
		}
		switch def.Name {
		case FindToolName:
			limitProp, ok := props["limit"].(map[string]any)
			if !ok {
				t.Fatalf("find_tool limit property = %T, want map[string]any", props["limit"])
			}
			if got := limitProp["default"]; got != float64(DefaultLimit) {
				t.Errorf("find_tool limit.default = %#v, want %d", got, DefaultLimit)
			}
			if got := limitProp["maximum"]; got != float64(MaxLimit) {
				t.Errorf("find_tool limit.maximum = %#v, want %d", got, MaxLimit)
			}
		case BatchCallToolName:
			callsProp, ok := props["calls"].(map[string]any)
			if !ok {
				t.Fatalf("batch_call_tools calls property = %T, want map[string]any", props["calls"])
			}
			if got := callsProp["maxItems"]; got != float64(MaxBatchCalls) {
				t.Errorf("batch_call_tools calls.maxItems = %#v, want %d", got, MaxBatchCalls)
			}
		}
	}

	// Sanity check that Intercepts does not accidentally claim a non-router tool.
	for _, name := range []string{"find_code", "ask", ""} {
		if Intercepts(name) {
			t.Errorf("Intercepts(%q) = true, want false", name)
		}
	}
	if !slices.Equal(contractNames, []string{FindToolName, CallToolName, BatchCallToolName}) {
		t.Errorf("contractNames = %v, want [%s %s %s]", contractNames, FindToolName, CallToolName, BatchCallToolName)
	}
}

// TestFindChangeSurfaceTargetTypeValidation pins eshu-mcp#185 schema validation
// through ValidateArguments: target_type is optional, accepts repository (and
// the rest of the resolver enum), and rejects unknown enum values.
func TestFindChangeSurfaceTargetTypeValidation(t *testing.T) {
	t.Parallel()

	def, ok := registry.Definition("find_change_surface")
	if !ok {
		t.Fatal("registry.Definition(find_change_surface) missing")
	}

	if errs := ValidateArguments(def.InputSchema, map[string]any{"target": "payments"}); len(errs) != 0 {
		t.Errorf("ValidateArguments(omitted target_type) = %v, want no errors", errs)
	}
	if errs := ValidateArguments(def.InputSchema, map[string]any{"target": "payments", "target_type": "repository"}); len(errs) != 0 {
		t.Errorf("ValidateArguments(target_type=repository) = %v, want no errors", errs)
	}
	errs := ValidateArguments(def.InputSchema, map[string]any{"target": "payments", "target_type": "not_a_type"})
	if len(errs) == 0 || errs[0].Path != "target_type" || errs[0].Keyword != "enum" {
		t.Errorf("ValidateArguments(invalid target_type) = %v, want enum error at target_type", errs)
	}
}
