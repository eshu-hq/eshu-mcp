// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
)

func TestInitializeIncludesBoundedInstructions(t *testing.T) {
	t.Parallel()

	core := &stubCore{status: 200, body: `{}`}
	mcp, cleanup := testServer(core, registry.Definitions())
	defer cleanup()
	mux := mcp.Handler(nil)

	status, first := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		"Bearer k")
	if status != http.StatusOK {
		t.Fatalf("initialize status = %d, want 200", status)
	}
	result := mustMap(t, first["result"])
	instructions, ok := result["instructions"].(string)
	if !ok || strings.TrimSpace(instructions) == "" {
		t.Fatalf("initialize result missing non-empty instructions: %v", result)
	}

	// Deterministic across repeated requests and version fallback.
	_, second := postMessage(t, mux,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		"Bearer k")
	secondResult := mustMap(t, second["result"])
	if secondResult["instructions"] != instructions {
		t.Fatalf("instructions drifted across initialize calls:\nfirst:  %q\nsecond: %q", instructions, secondResult["instructions"])
	}

	// Strict length & approximate token bounds (~200-300 tokens, <= 1800 chars).
	if len(instructions) > 1800 {
		t.Errorf("instructions length = %d bytes, want <= 1800", len(instructions))
	}
	words := len(strings.Fields(instructions))
	if words < 120 || words > 260 {
		t.Errorf("instructions word count = %d, want 120..260 (~200-300 tokens)", words)
	}

	// Required operational playbook sections.
	lower := strings.ToLower(instructions)
	requiredSnippets := []struct {
		label   string
		snippet string
	}{
		{"count before list", "count_"},
		{"inventory before list", "inventory"},
		{"summary before list", "summary"},
		{"list discipline", "list_"},
		{"pagination metadata", "pagination"},
		{"next_args continuation", "next_args"},
		{"total_pages rollup threshold", "total_pages > 10"},
		{"truth.level", "truth.level"},
		{"truth omissions", "omissions"},
		{"truth missing_evidence", "missing_evidence"},
		{"parallel call_tool batching", "parallel"},
		{"read-only safety", "read-only"},
		{"find_tool entry", "find_tool"},
		{"call_tool entry", "call_tool"},
	}
	for _, req := range requiredSnippets {
		if !strings.Contains(lower, req.snippet) {
			t.Errorf("instructions missing %s (%q)", req.label, req.snippet)
		}
	}

	// Every backtick-quoted identifier token (excluding wildcard patterns like
	// `count_*`) must be either a registered/router tool name or an explicit
	// response-envelope metadata field. Any typo in a tool name fails the test.
	knownTools := map[string]bool{}
	for _, tool := range registry.Definitions() {
		knownTools[tool.Name] = true
	}
	for _, tool := range registry.RouterTools() {
		knownTools[tool.Name] = true
	}
	allowedMetadata := map[string]bool{
		"pagination":       true,
		"next_args":        true,
		"data":             true,
		"omissions":        true,
		"missing_evidence": true,
	}
	re := regexp.MustCompile("`([a-z][a-z0-9_]+)`")
	matches := re.FindAllStringSubmatch(instructions, -1)
	toolRefs := 0
	for _, m := range matches {
		token := m[1]
		if knownTools[token] {
			toolRefs++
			continue
		}
		if !allowedMetadata[token] {
			t.Errorf("instructions contains unrecognized backtick token %q (neither a known tool nor allowed envelope metadata)", token)
		}
	}
	if toolRefs < 8 {
		t.Errorf("instructions referenced only %d verified tool names, want at least 8 domain entry points + router tools", toolRefs)
	}
}

func assertWireToolAnnotations(t *testing.T, surface string, rawTool map[string]any) {
	t.Helper()
	name, ok := rawTool["name"].(string)
	if !ok || name == "" {
		t.Fatalf("surface=%s tool missing string name: %v", surface, rawTool)
	}
	ann, ok := rawTool["annotations"].(map[string]any)
	if !ok {
		t.Fatalf("surface=%s tool=%q missing annotations object: %v", surface, name, rawTool)
	}
	want := map[string]bool{
		"readOnlyHint":    true,
		"destructiveHint": false,
		"idempotentHint":  true,
		"openWorldHint":   false,
	}
	for key, wantVal := range want {
		gotVal, present := ann[key]
		if !present {
			t.Errorf("surface=%s tool=%q annotations missing %q", surface, name, key)
			continue
		}
		if gotBool, ok := gotVal.(bool); !ok || gotBool != wantVal {
			t.Errorf("surface=%s tool=%q annotations[%q] = %#v, want %v", surface, name, key, gotVal, wantVal)
		}
	}
}

func TestToolsListEmitsReadOnlyAnnotationsAcrossSurfaces(t *testing.T) {
	t.Parallel()

	surfaces := []struct {
		name      string
		surface   router.Surface
		wantCount int
		wantNames []string
	}{
		{
			name:      "full",
			surface:   router.SurfaceFull,
			wantCount: len(registry.Definitions()),
			wantNames: []string{"find_code", "list_security_findings"},
		},
		{
			name:      "router",
			surface:   router.SurfaceRouter,
			wantCount: 3,
			wantNames: []string{"find_tool", "call_tool", "batch_call_tools"},
		},
		{
			name:      "core_router",
			surface:   router.SurfaceCoreRouter,
			wantCount: len(registry.CoreRouterNames()) + 3,
			wantNames: []string{"find_tool", "call_tool", "batch_call_tools", "find_code", "search_file_content", "get_devsecops_posture", "correlate_cve_end_to_end"},
		},
	}

	for _, tc := range surfaces {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{status: 200, body: `{}`}
			mcp, cleanup := testServer(core, registry.Definitions(), WithToolSurface(tc.surface))
			defer cleanup()

			req := httptest.NewRequest(http.MethodPost, "/mcp/message",
				strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
			req.Header.Set("Authorization", "Bearer k")
			rec := httptest.NewRecorder()
			mcp.Handler(nil).ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			rawBody := rec.Body.String()
			if !strings.Contains(rawBody, `"readOnlyHint":true`) ||
				!strings.Contains(rawBody, `"destructiveHint":false`) ||
				!strings.Contains(rawBody, `"idempotentHint":true`) ||
				!strings.Contains(rawBody, `"openWorldHint":false`) {
				t.Fatalf("surface=%s wire JSON missing explicit boolean hints", tc.name)
			}

			var decoded map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
				t.Fatalf("decode tools/list: %v", err)
			}
			result := mustMap(t, decoded["result"])
			tools := mustSlice(t, result["tools"])
			if len(tools) != tc.wantCount {
				t.Fatalf("surface=%s served %d tools, want %d", tc.name, len(tools), tc.wantCount)
			}
			seen := map[string]bool{}
			for _, item := range tools {
				toolMap := mustMap(t, item)
				if name, ok := toolMap["name"].(string); ok {
					seen[name] = true
				}
				if title, ok := toolMap["title"].(string); !ok || strings.TrimSpace(title) == "" {
					t.Errorf("surface=%s tool=%v missing non-empty title", tc.name, toolMap["name"])
				}
				assertWireToolAnnotations(t, tc.name, toolMap)
			}
			for _, wantName := range tc.wantNames {
				if !seen[wantName] {
					t.Errorf("surface=%s missing expected tool %q", tc.name, wantName)
				}
			}
		})
	}
}

func TestToolsListDefaultsAnnotationsForCustomTools(t *testing.T) {
	t.Parallel()

	core := &stubCore{status: 200, body: `{}`}
	custom := []registry.ToolDefinition{
		{Name: "custom_probe", Description: "Custom tool without pre-populated annotations.", InputSchema: map[string]any{"type": "object"}},
	}
	mcp, cleanup := testServer(core, custom)
	defer cleanup()

	_, decoded := postMessage(t, mcp.Handler(nil), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "Bearer k")
	result := mustMap(t, decoded["result"])
	tools := mustSlice(t, result["tools"])
	if len(tools) != 1 {
		t.Fatalf("len(tools) = %d, want 1", len(tools))
	}
	assertWireToolAnnotations(t, "custom", mustMap(t, tools[0]))
	if custom[0].Annotations != nil {
		t.Fatal("NewServer/tools/list mutated caller's input ToolDefinition slice")
	}
}
