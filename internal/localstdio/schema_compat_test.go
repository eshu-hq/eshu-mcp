// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"testing"

	eshuregistry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestHostedCompatibleSchemasMatchEmbeddedDefinitions(t *testing.T) {
	t.Parallel()

	// ToolFindDeadCode is intentionally excluded from hostedCompatible: core
	// go/internal/mcp is retired and hosted POST /api/v0/code/dead-code is a
	// frozen multi-repo corpus scan (repo_id + scope), whereas local
	// find_dead_code adds worktree-relative scope_prefix for Schema v2 exact
	// certification. Shared properties (exclude_decorated_with, fields, limit)
	// are verified separately by TestFindDeadCodeSharedPropertiesMatchHosted.
	hostedCompatible := []string{
		ToolFindSymbol,
		ToolFindFunctionCallChain,
		ToolGetIndexStatus,
	}
	allowedLocalPagination := map[string]bool{
		"limit":  true,
		"offset": true,
	}

	for _, name := range hostedCompatible {
		t.Run(name, func(t *testing.T) {
			hostedDef, ok := eshuregistry.Definition(name)
			if !ok {
				t.Fatalf("embedded eshu-mcp definitions.go missing %q", name)
			}
			localDef, ok := LookupTool(name)
			if !ok {
				t.Fatalf("localstdio catalog missing %q", name)
			}

			localSchema := normalizeSchemaJSON(t, localDef.InputSchema)
			hostedSchema := normalizeSchemaJSON(t, hostedDef.InputSchema)

			if localSchema["type"] != hostedSchema["type"] {
				t.Fatalf("schema type = %v, want %v", localSchema["type"], hostedSchema["type"])
			}

			localReq := toStringSlice(t, localSchema["required"])
			hostedReq := toStringSlice(t, hostedSchema["required"])
			slices.Sort(localReq)
			slices.Sort(hostedReq)
			if !slices.Equal(localReq, hostedReq) {
				t.Fatalf("required = %v, want exact match with hosted %v", localReq, hostedReq)
			}

			localProps, ok := localSchema["properties"].(map[string]any)
			if !ok {
				t.Fatalf("local schema for %s has non-map properties", name)
			}
			hostedProps, ok := hostedSchema["properties"].(map[string]any)
			if !ok {
				t.Fatalf("hosted schema for %s has non-map properties", name)
			}
			if len(localProps) == 0 {
				t.Fatalf("local schema for %s has no properties", name)
			}

			for propName, rawLocalProp := range localProps {
				rawHostedProp, exists := hostedProps[propName]
				if !exists {
					if !allowedLocalPagination[propName] {
						t.Errorf("property %q exists in local %s schema but not in embedded hosted definitions", propName, name)
					}
					continue
				}
				localProp, ok := rawLocalProp.(map[string]any)
				if !ok {
					t.Fatalf("%s.%s local prop not map: %T", name, propName, rawLocalProp)
				}
				hostedProp, ok := rawHostedProp.(map[string]any)
				if !ok {
					t.Fatalf("%s.%s hosted prop not map: %T", name, propName, rawHostedProp)
				}

				for _, key := range []string{"type", "enum", "maxItems", "default"} {
					if !reflect.DeepEqual(localProp[key], hostedProp[key]) {
						t.Errorf("%s.%s.%s = %#v, want hosted %#v", name, propName, key, localProp[key], hostedProp[key])
					}
				}
				if hostedMin, ok := hostedProp["minimum"].(float64); ok {
					if localMin, lok := localProp["minimum"].(float64); !lok || localMin < hostedMin {
						t.Errorf("%s.%s.minimum = %v, want >= hosted %v", name, propName, localProp["minimum"], hostedMin)
					}
				}
				if hostedMax, ok := hostedProp["maximum"].(float64); ok {
					if localMax, lok := localProp["maximum"].(float64); !lok || localMax > hostedMax {
						t.Errorf("%s.%s.maximum = %v, want <= hosted %v", name, propName, localProp["maximum"], hostedMax)
					}
				}
				if localProp["type"] == "array" {
					localItems, ok := localProp["items"].(map[string]any)
					if !ok {
						t.Fatalf("%s.%s local items not map", name, propName)
					}
					hostedItems, ok := hostedProp["items"].(map[string]any)
					if !ok {
						t.Fatalf("%s.%s hosted items not map", name, propName)
					}
					if localItems["type"] != hostedItems["type"] {
						t.Errorf("%s.%s.items.type = %#v, want hosted %#v", name, propName, localItems["type"], hostedItems["type"])
					}
				}
			}
		})
	}
}

func TestUnsupportedHostedParametersReturnInvalidArgument(t *testing.T) {
	t.Parallel()

	exec := &stubExecutor{
		fn: func(_ context.Context, toolName string, _ map[string]any) (wirecontract.ResponseEnvelope, error) {
			t.Fatalf("executor should not be called when unsupported hosted param is passed to %s", toolName)
			return wirecontract.ResponseEnvelope{}, nil
		},
	}

	srv := NewServer(exec, WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))

	cases := []struct {
		tool string
		args map[string]any
	}{
		{tool: ToolFindSymbol, args: map[string]any{"symbol": "Foo", "repo_id": "org/repo"}},
		{tool: ToolFindDeadCode, args: map[string]any{"repo_id": "org/repo"}},
		{tool: ToolFindDeadCode, args: map[string]any{"scope": "all"}},
		{tool: ToolFindFunctionCallChain, args: map[string]any{"start": "A", "end": "B", "cross_repo": true}},
		{tool: ToolFindFunctionCallChain, args: map[string]any{"start": "A", "end": "B", "start_repo_id": "r1"}},
		{tool: ToolFindFunctionCallChain, args: map[string]any{"start": "A", "end": "B", "end_repo_id": "r2"}},
		{tool: ToolGetIndexStatus, args: map[string]any{"repo_id": "org/repo"}},
		{tool: ToolDetectChanges, args: map[string]any{"repo_id": "org/repo"}},
		{tool: ToolDetectChanges, args: map[string]any{"commit_range": "HEAD~1..HEAD"}},
		{tool: ToolDetectChanges, args: map[string]any{"changed_files": []any{}}},
		{tool: ToolGetRepoMap, args: map[string]any{"repo_id": "org/repo"}},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			reqLine := mustMarshalJSON(t, JSONRPCRequest{
				JSONRPC: JSONRPCVersion,
				ID:      json.RawMessage("1"),
				Method:  "tools/call",
				Params: mustMarshalRaw(t, ToolsCallParams{
					Name:      tc.tool,
					Arguments: tc.args,
				}),
			})
			var out bytes.Buffer
			if err := srv.ServeStdio(context.Background(), bytes.NewReader(append(reqLine, '\n')), &out); err != nil {
				t.Fatalf("ServeStdio() error = %v", err)
			}

			var resp JSONRPCResponse
			if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
				t.Fatalf("Unmarshal response error = %v", err)
			}
			if resp.Error != nil {
				t.Fatalf("unexpected JSON-RPC transport error: %+v", resp.Error)
			}
			resMap, ok := resp.Result.(map[string]any)
			if !ok {
				t.Fatalf("result not map: %T", resp.Result)
			}
			isErr, ok := resMap["isError"].(bool)
			if !ok || !isErr {
				t.Fatalf("expected isError=true for unsupported hosted param in %s, got %+v", tc.tool, resMap)
			}
			sc, ok := resMap["structuredContent"].(map[string]any)
			if !ok {
				t.Fatalf("structuredContent not map: %T", resMap["structuredContent"])
			}
			errObj, ok := sc["error"].(map[string]any)
			if !ok {
				t.Fatalf("error not map: %T", sc["error"])
			}
			if errObj["code"] != string(wirecontract.ErrorCodeInvalidArgument) {
				t.Fatalf("error code = %v, want %s", errObj["code"], wirecontract.ErrorCodeInvalidArgument)
			}
		})
	}
}

func normalizeSchemaJSON(t *testing.T, schema any) map[string]any {
	t.Helper()
	b, err := json.Marshal(schema)
	if err != nil {
		t.Fatalf("json.Marshal(schema) error = %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("json.Unmarshal(schema) error = %v", err)
	}
	return out
}

func toStringSlice(t *testing.T, v any) []string {
	t.Helper()
	if v == nil {
		return nil
	}
	raw, ok := v.([]any)
	if !ok {
		t.Fatalf("expected []any, got %T", v)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("expected string element, got %T", item)
		}
		out = append(out, s)
	}
	return out
}

// TestCodeGraphLocalSchemasAreCompatibleSubsetsOfHosted verifies that local
// stdio detect_changes and get_repo_map schemas remain strict compatible
// subsets of their hosted registry definitions: every local property exists in
// hosted with identical type, enum, maxItems, default, and compatible bounds,
// while hosted adds repo_id as its single-worktree-unneeded required selector.
func TestCodeGraphLocalSchemasAreCompatibleSubsetsOfHosted(t *testing.T) {
	t.Parallel()

	for _, name := range []string{ToolDetectChanges, ToolGetRepoMap} {
		t.Run(name, func(t *testing.T) {
			hostedDef, ok := eshuregistry.Definition(name)
			if !ok {
				t.Fatalf("embedded eshu-mcp definitions.go missing %q", name)
			}
			localDef, ok := LookupTool(name)
			if !ok {
				t.Fatalf("localstdio catalog missing %q", name)
			}

			localSchema := normalizeSchemaJSON(t, localDef.InputSchema)
			hostedSchema := normalizeSchemaJSON(t, hostedDef.InputSchema)

			if localSchema["type"] != hostedSchema["type"] {
				t.Fatalf("schema type = %v, want %v", localSchema["type"], hostedSchema["type"])
			}

			localReq := toStringSlice(t, localSchema["required"])
			hostedReq := toStringSlice(t, hostedSchema["required"])
			if len(localReq) != 0 {
				t.Fatalf("local %s required = %v, want empty", name, localReq)
			}
			if !slices.Equal(hostedReq, []string{"repo_id"}) {
				t.Fatalf("hosted %s required = %v, want [repo_id]", name, hostedReq)
			}

			localProps, ok := localSchema["properties"].(map[string]any)
			if !ok || len(localProps) == 0 {
				t.Fatalf("local %s properties missing or empty", name)
			}
			hostedProps, ok := hostedSchema["properties"].(map[string]any)
			if !ok || len(hostedProps) == 0 {
				t.Fatalf("hosted %s properties missing or empty", name)
			}

			for propName, rawLocalProp := range localProps {
				rawHostedProp, exists := hostedProps[propName]
				if !exists {
					t.Errorf("property %q exists in local %s schema but not in embedded hosted definition", propName, name)
					continue
				}
				localProp, ok := rawLocalProp.(map[string]any)
				if !ok {
					t.Fatalf("%s.%s local prop not map: %T", name, propName, rawLocalProp)
				}
				hostedProp, ok := rawHostedProp.(map[string]any)
				if !ok {
					t.Fatalf("%s.%s hosted prop not map: %T", name, propName, rawHostedProp)
				}
				for _, key := range []string{"type", "enum", "maxItems", "default"} {
					if !reflect.DeepEqual(localProp[key], hostedProp[key]) {
						t.Errorf("%s.%s.%s = %#v, want hosted %#v", name, propName, key, localProp[key], hostedProp[key])
					}
				}
				if hostedMin, ok := hostedProp["minimum"].(float64); ok {
					if localMin, lok := localProp["minimum"].(float64); !lok || localMin < hostedMin {
						t.Errorf("%s.%s.minimum = %v, want >= hosted %v", name, propName, localProp["minimum"], hostedMin)
					}
				}
				if hostedMax, ok := hostedProp["maximum"].(float64); ok {
					if localMax, lok := localProp["maximum"].(float64); !lok || localMax > hostedMax {
						t.Errorf("%s.%s.maximum = %v, want <= hosted %v", name, propName, localProp["maximum"], hostedMax)
					}
				}
			}
		})
	}
}

func TestFindDeadCodeSharedPropertiesMatchHosted(t *testing.T) {
	t.Parallel()

	hostedDef, ok := eshuregistry.Definition(ToolFindDeadCode)
	if !ok {
		t.Fatalf("embedded eshu-mcp definitions.go missing %q", ToolFindDeadCode)
	}
	localDef, ok := LookupTool(ToolFindDeadCode)
	if !ok {
		t.Fatalf("localstdio catalog missing %q", ToolFindDeadCode)
	}

	localSchema := normalizeSchemaJSON(t, localDef.InputSchema)
	hostedSchema := normalizeSchemaJSON(t, hostedDef.InputSchema)

	if localSchema["type"] != hostedSchema["type"] {
		t.Fatalf("schema type = %v, want %v", localSchema["type"], hostedSchema["type"])
	}
	localReq := toStringSlice(t, localSchema["required"])
	hostedReq := toStringSlice(t, hostedSchema["required"])
	slices.Sort(localReq)
	slices.Sort(hostedReq)
	if !slices.Equal(localReq, hostedReq) {
		t.Fatalf("required = %v, want exact match with hosted %v", localReq, hostedReq)
	}

	localProps, ok := localSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("local %s properties not map", ToolFindDeadCode)
	}
	hostedProps, ok := hostedSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("hosted %s properties not map", ToolFindDeadCode)
	}

	for _, propName := range []string{"exclude_decorated_with", "fields", "limit"} {
		localProp, lok := localProps[propName].(map[string]any)
		if !lok {
			t.Fatalf("local %s missing shared property %q", ToolFindDeadCode, propName)
		}
		hostedProp, hok := hostedProps[propName].(map[string]any)
		if !hok {
			t.Fatalf("hosted %s missing shared property %q", ToolFindDeadCode, propName)
		}
		for _, key := range []string{"type", "enum", "maxItems", "default"} {
			if !reflect.DeepEqual(localProp[key], hostedProp[key]) {
				t.Errorf("%s.%s.%s = %#v, want hosted %#v", ToolFindDeadCode, propName, key, localProp[key], hostedProp[key])
			}
		}
		if hostedMin, ok := hostedProp["minimum"].(float64); ok {
			if localMin, lok := localProp["minimum"].(float64); !lok || localMin < hostedMin {
				t.Errorf("%s.%s.minimum = %v, want >= hosted %v", ToolFindDeadCode, propName, localProp["minimum"], hostedMin)
			}
		}
		if hostedMax, ok := hostedProp["maximum"].(float64); ok {
			if localMax, lok := localProp["maximum"].(float64); !lok || localMax > hostedMax {
				t.Errorf("%s.%s.maximum = %v, want <= hosted %v", ToolFindDeadCode, propName, localProp["maximum"], hostedMax)
			}
		}
		if localProp["type"] == "array" {
			localItems, lok := localProp["items"].(map[string]any)
			hostedItems, hok := hostedProp["items"].(map[string]any)
			if !lok || !hok || localItems["type"] != hostedItems["type"] {
				t.Errorf("%s.%s.items.type mismatch: local=%#v hosted=%#v", ToolFindDeadCode, propName, localProp["items"], hostedProp["items"])
			}
		}
	}

	scopeProp, ok := localProps["scope_prefix"].(map[string]any)
	if !ok || scopeProp["type"] != "string" || scopeProp["default"] != "" {
		t.Errorf("local %s scope_prefix = %#v, want string with default \"\"", ToolFindDeadCode, localProps["scope_prefix"])
	}
	for _, deferred := range []string{"include_tests", "include_generated", "closed_world"} {
		if _, exists := localProps[deferred]; exists {
			t.Errorf("Phase 1 %s schema must not expose deferred property %q", ToolFindDeadCode, deferred)
		}
	}
}
