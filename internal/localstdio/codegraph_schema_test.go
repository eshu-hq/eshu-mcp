// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
)

type schemaTestReader struct {
	worktreeRoot string
	status       localsqlite.IndexStatus
	freshness    localsqlite.FreshnessReport
	symbols      []localsqlite.SymbolRecord
	callers      map[string][]localsqlite.TraversalHit
	hubs         []localsqlite.HubRecord
	clusters     []localsqlite.ModuleCluster
}

func (r *schemaTestReader) WorktreeRoot() string { return r.worktreeRoot }

func (r *schemaTestReader) CheckFreshness(_ context.Context, _ string) (localsqlite.FreshnessReport, error) {
	return r.freshness, nil
}

func (r *schemaTestReader) FindSymbols(_ context.Context, _ localsqlite.SymbolQuery) ([]localsqlite.SymbolRecord, int, error) {
	return r.symbols, len(r.symbols), nil
}

func (r *schemaTestReader) SymbolsByFileRanges(_ context.Context, relPath string, _ []localsqlite.LineRange) ([]localsqlite.SymbolRecord, error) {
	var out []localsqlite.SymbolRecord
	for _, s := range r.symbols {
		if s.Path == relPath {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *schemaTestReader) GetCallers(_ context.Context, uid string, _, _, _ int) ([]localsqlite.TraversalHit, int, error) {
	hits := r.callers[uid]
	return hits, len(hits), nil
}

func (r *schemaTestReader) GetCallees(_ context.Context, _ string, _, _, _ int) ([]localsqlite.TraversalHit, int, error) {
	return nil, 0, nil
}

func (r *schemaTestReader) FindCallChains(_ context.Context, _, _ string, _, _, _ int) (localsqlite.CallChainResult, error) {
	return localsqlite.CallChainResult{}, nil
}

func (r *schemaTestReader) FindDeadCode(_ context.Context, _ localsqlite.DeadCodeQuery) (localsqlite.DeadCodeResult, error) {
	return localsqlite.DeadCodeResult{}, nil
}

func (r *schemaTestReader) LoadDeadCodeSnapshot(_ context.Context) (exactdeadcode.Snapshot, error) {
	return exactdeadcode.Snapshot{}, nil
}

func (r *schemaTestReader) TopHubs(_ context.Context, _ int) ([]localsqlite.HubRecord, error) {
	return r.hubs, nil
}

func (r *schemaTestReader) ModuleClusters(_ context.Context, _ int) ([]localsqlite.ModuleCluster, error) {
	return r.clusters, nil
}

func (r *schemaTestReader) Status(_ context.Context) (localsqlite.IndexStatus, error) {
	return r.status, nil
}

var ecmaUnicodeEscapeRe = regexp.MustCompile(`\\u([0-9a-fA-F]{4})`)

func compileECMAPattern(pat string) (*regexp.Regexp, error) {
	re2Pat := ecmaUnicodeEscapeRe.ReplaceAllString(pat, `\x{$1}`)
	return regexp.Compile(re2Pat)
}

// validateAgainstDraft202012Schema performs structural Draft 2020-12 JSON Schema
// validation for the embedded wirecontract/codegraph schemas ($ref, type, const,
// enum, required, additionalProperties, properties, items, minimum, maximum,
// minLength, pattern, allOf, anyOf, if/then, not).
func validateAgainstDraft202012Schema(rootSchema map[string]any, node map[string]any, val any, path string) error {
	if ref, ok := node["$ref"].(string); ok && ref != "" {
		target, err := resolveJSONPointer(rootSchema, ref)
		if err != nil {
			return fmt.Errorf("%s: resolve %q: %w", path, ref, err)
		}
		if err := validateAgainstDraft202012Schema(rootSchema, target, val, path); err != nil {
			return err
		}
	}

	if err := validateSchemaScalars(node, val, path); err != nil {
		return err
	}
	if err := validateSchemaContainers(rootSchema, node, val, path); err != nil {
		return err
	}
	return validateSchemaCombinators(rootSchema, node, val, path)
}

func validateSchemaScalars(node map[string]any, val any, path string) error {
	if rawType, ok := node["type"]; ok {
		if !matchesSchemaType(rawType, val) {
			return fmt.Errorf("%s: value %#v (%T) does not match type %v", path, val, val, rawType)
		}
	}
	if wantConst, ok := node["const"]; ok {
		if !jsonEqual(wantConst, val) {
			return fmt.Errorf("%s: value %#v does not equal const %#v", path, val, wantConst)
		}
	}
	if rawEnum, ok := node["enum"].([]any); ok {
		matched := false
		for _, allowed := range rawEnum {
			if jsonEqual(allowed, val) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("%s: value %#v not in enum %v", path, val, rawEnum)
		}
	}
	if s, ok := val.(string); ok {
		if minLen, ok := node["minLength"].(float64); ok && len([]rune(s)) < int(minLen) {
			return fmt.Errorf("%s: string %q shorter than minLength %d", path, s, int(minLen))
		}
		if pat, ok := node["pattern"].(string); ok && pat != "" {
			re, err := compileECMAPattern(pat)
			if err != nil {
				return fmt.Errorf("%s: invalid schema pattern %q: %w", path, pat, err)
			}
			if !re.MatchString(s) {
				return fmt.Errorf("%s: string %q does not match pattern %q", path, s, pat)
			}
		}
	}
	if f, ok := val.(float64); ok {
		if minVal, ok := node["minimum"].(float64); ok && f < minVal {
			return fmt.Errorf("%s: value %v < minimum %v", path, f, minVal)
		}
		if maxVal, ok := node["maximum"].(float64); ok && f > maxVal {
			return fmt.Errorf("%s: value %v > maximum %v", path, f, maxVal)
		}
	}
	return nil
}

func validateSchemaContainers(rootSchema, node map[string]any, val any, path string) error {
	if obj, ok := val.(map[string]any); ok {
		if reqRaw, ok := node["required"].([]any); ok {
			for _, item := range reqRaw {
				key, ok := item.(string)
				if !ok {
					continue
				}
				if _, exists := obj[key]; !exists {
					return fmt.Errorf("%s: missing required key %q", path, key)
				}
			}
		}
		var props map[string]any
		if rawProps, ok := node["properties"].(map[string]any); ok {
			props = rawProps
		}
		if addl, ok := node["additionalProperties"].(bool); ok && !addl {
			for k := range obj {
				if _, declared := props[k]; !declared {
					return fmt.Errorf("%s: unexpected additional property %q", path, k)
				}
			}
		}
		for k, propSchemaRaw := range props {
			childVal, exists := obj[k]
			if !exists {
				continue
			}
			propSchema, ok := propSchemaRaw.(map[string]any)
			if !ok {
				continue
			}
			if err := validateAgainstDraft202012Schema(rootSchema, propSchema, childVal, path+"."+k); err != nil {
				return err
			}
		}
	}

	if arr, ok := val.([]any); ok {
		if maxItems, ok := node["maxItems"].(float64); ok && len(arr) > int(maxItems) {
			return fmt.Errorf("%s: array length %d exceeds maxItems %d", path, len(arr), int(maxItems))
		}
		if itemSchema, ok := node["items"].(map[string]any); ok {
			for i, elem := range arr {
				if err := validateAgainstDraft202012Schema(rootSchema, itemSchema, elem, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateSchemaCombinators(rootSchema, node map[string]any, val any, path string) error {
	if allOf, ok := node["allOf"].([]any); ok {
		for _, subRaw := range allOf {
			if sub, ok := subRaw.(map[string]any); ok {
				if err := validateAgainstDraft202012Schema(rootSchema, sub, val, path); err != nil {
					return err
				}
			}
		}
	}
	if anyOf, ok := node["anyOf"].([]any); ok {
		matched := false
		for _, subRaw := range anyOf {
			if sub, ok := subRaw.(map[string]any); ok {
				if validateAgainstDraft202012Schema(rootSchema, sub, val, path) == nil {
					matched = true
					break
				}
			}
		}
		if !matched {
			return fmt.Errorf("%s: value did not match anyOf clause", path)
		}
	}
	if ifNode, ok := node["if"].(map[string]any); ok {
		if validateAgainstDraft202012Schema(rootSchema, ifNode, val, path) == nil {
			if thenNode, ok := node["then"].(map[string]any); ok {
				if err := validateAgainstDraft202012Schema(rootSchema, thenNode, val, path); err != nil {
					return err
				}
			}
		}
	}
	if notNode, ok := node["not"].(map[string]any); ok {
		if validateAgainstDraft202012Schema(rootSchema, notNode, val, path) == nil {
			return fmt.Errorf("%s: value matched forbidden 'not' schema", path)
		}
	}
	return nil
}

func resolveJSONPointer(root map[string]any, ref string) (map[string]any, error) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("unsupported $ref %q", ref)
	}
	var cur any = root
	for _, seg := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("pointer segment %q on non-object", seg)
		}
		next, exists := m[seg]
		if !exists {
			return nil, fmt.Errorf("pointer segment %q not found", seg)
		}
		cur = next
	}
	out, ok := cur.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("$ref %q did not resolve to object", ref)
	}
	return out, nil
}

func matchesSchemaType(rawType any, val any) bool {
	switch t := rawType.(type) {
	case string:
		return matchesSingleSchemaType(t, val)
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && matchesSingleSchemaType(s, val) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func matchesSingleSchemaType(typ string, val any) bool {
	switch typ {
	case "null":
		return val == nil
	case "boolean":
		_, ok := val.(bool)
		return ok
	case "string":
		_, ok := val.(string)
		return ok
	case "object":
		_, ok := val.(map[string]any)
		return ok
	case "array":
		_, ok := val.([]any)
		return ok
	case "number":
		_, ok := val.(float64)
		return ok
	case "integer":
		f, ok := val.(float64)
		return ok && !math.IsNaN(f) && !math.IsInf(f, 0) && math.Trunc(f) == f
	default:
		return false
	}
}

func jsonEqual(a, b any) bool {
	ab, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	return errA == nil && errB == nil && slices.Equal(ab, bb)
}

func mustParseEmbeddedSchema(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("unmarshal embedded schema: %v", err)
	}
	if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("embedded schema $schema = %v, want Draft 2020-12", schema["$schema"])
	}
	return schema
}
