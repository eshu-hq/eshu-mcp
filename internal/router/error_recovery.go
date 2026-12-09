// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"unicode/utf8"

	registry "github.com/eshu-hq/eshu-mcp"
)

const (
	// maxFailingFieldSchemas bounds how many distinct failing field schema
	// definitions are echoed inline inside mcp_router_invalid_arguments.
	maxFailingFieldSchemas = 5
	// maxFieldDescriptionBytes bounds each echoed property description.
	maxFieldDescriptionBytes = 256
	// maxEnumItemsEchoed bounds how many enum members are echoed per field.
	maxEnumItemsEchoed = 20
	// maxInlineExampleBytes bounds the serialized inline example payload.
	maxInlineExampleBytes = 1024
)

// buildFailingFieldSchemas resolves the schema definitions for up to
// maxFailingFieldSchemas distinct failing field paths in errs so callers can
// self-correct in 1 turn without echoing the full input schema.
func buildFailingFieldSchemas(schema any, errs []FieldError) map[string]any {
	root, ok := schema.(map[string]any)
	if !ok || len(errs) == 0 {
		return nil
	}
	out := make(map[string]any)
	for _, fe := range errs {
		if len(out) >= maxFailingFieldSchemas {
			break
		}
		if fe.Path == "" {
			continue
		}
		if _, seen := out[fe.Path]; seen {
			continue
		}
		propSchema := resolveFieldSchema(root, fe.Path)
		if propSchema == nil {
			continue
		}
		if compact := compactFieldSchema(propSchema); len(compact) > 0 {
			out[fe.Path] = compact
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// resolveFieldSchema navigates a dot/bracket FieldError.Path (for example
// "severity", "handles[0].kind", or "types[1]") within a JSON-schema object.
func resolveFieldSchema(root map[string]any, path string) map[string]any {
	cur := root
	for _, segment := range strings.Split(path, ".") {
		if cur == nil || segment == "" {
			return nil
		}
		propName := segment
		hasIndex := false
		if idx := strings.IndexByte(segment, '['); idx >= 0 {
			propName = segment[:idx]
			hasIndex = true
		}
		if propName != "" {
			props, ok := cur["properties"].(map[string]any)
			if ok {
				if next, found := props[propName].(map[string]any); found {
					cur = next
				} else if extra, ok := cur["additionalProperties"].(map[string]any); ok {
					cur = extra
				} else {
					return nil
				}
			} else if extra, ok := cur["additionalProperties"].(map[string]any); ok {
				cur = extra
			} else {
				return nil
			}
		}
		if hasIndex {
			items, ok := cur["items"].(map[string]any)
			if !ok {
				return nil
			}
			cur = items
		}
	}
	return cur
}

// compactFieldSchema copies only the bounded recovery metadata for one field
// (type, enum, description, default, and scalar/array constraints).
func compactFieldSchema(prop map[string]any) map[string]any {
	out := make(map[string]any)
	if t, ok := prop["type"].(string); ok && t != "" {
		out["type"] = t
	}
	if desc, ok := prop["description"].(string); ok && strings.TrimSpace(desc) != "" {
		out["description"] = boundDescription(strings.TrimSpace(desc))
	}
	if rawEnum, ok := prop["enum"]; ok {
		if slice, ok := asSlice(rawEnum); ok && len(slice) > 0 {
			if len(slice) > maxEnumItemsEchoed {
				slice = slice[:maxEnumItemsEchoed]
			}
			out["enum"] = append([]any(nil), slice...)
		}
	}
	for _, key := range []string{"default", "minimum", "maximum", "minLength", "maxLength", "maxItems", "pattern", "format"} {
		if val, ok := prop[key]; ok {
			out[key] = val
		}
	}
	if items, ok := prop["items"].(map[string]any); ok {
		if compactItems := compactFieldSchema(items); len(compactItems) > 0 {
			out["items"] = compactItems
		}
	}
	return out
}

func boundDescription(text string) string {
	if len(text) <= maxFieldDescriptionBytes {
		return text
	}
	cut := maxFieldDescriptionBytes - 3
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "..."
}

// buildBoundedExample builds a compact, bounded example arguments object for
// inline error recovery. It starts from the curated registry example when
// available and small enough, filling in sample values for required or failing
// fields so empty curated examples still demonstrate concrete valid arguments.
func buildBoundedExample(name string, schema any, errs []FieldError) map[string]any {
	var out map[string]any
	if curated, ok := registry.Example(name); ok && len(curated) > 0 {
		out = maps.Clone(curated)
	} else {
		out = map[string]any{}
	}
	root, ok := schema.(map[string]any)
	if ok {
		props, propsOK := root["properties"].(map[string]any)
		if !propsOK {
			props = nil
		}
		for _, reqName := range requiredNames(root["required"]) {
			if _, exists := out[reqName]; exists {
				continue
			}
			propSchema, propOK := props[reqName].(map[string]any)
			if !propOK {
				propSchema = nil
			}
			out[reqName] = sampleValueForField(reqName, propSchema)
		}
		for _, fe := range errs {
			if len(out) >= maxFailingFieldSchemas {
				break
			}
			topKey := topLevelFieldName(fe.Path)
			if topKey == "" || fe.Keyword == "additionalProperties" {
				continue
			}
			if _, exists := out[topKey]; exists {
				continue
			}
			if propSchema, found := props[topKey].(map[string]any); found {
				out[topKey] = sampleValueForField(topKey, propSchema)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	raw, err := json.Marshal(out)
	if err == nil && len(raw) <= maxInlineExampleBytes {
		return out
	}
	// Fall back to a minimal example containing only failing/required top-level
	// fields when a curated example exceeds the inline byte cap.
	minimal := map[string]any{}
	if ok {
		props, propsOK := root["properties"].(map[string]any)
		if !propsOK {
			props = nil
		}
		for _, fe := range errs {
			topKey := topLevelFieldName(fe.Path)
			if topKey == "" || fe.Keyword == "additionalProperties" {
				continue
			}
			if propSchema, found := props[topKey].(map[string]any); found {
				minimal[topKey] = sampleValueForField(topKey, propSchema)
			}
		}
	}
	if len(minimal) == 0 {
		return nil
	}
	return minimal
}

func topLevelFieldName(path string) string {
	if path == "" {
		return ""
	}
	if dot := strings.IndexByte(path, '.'); dot >= 0 {
		path = path[:dot]
	}
	if bracket := strings.IndexByte(path, '['); bracket >= 0 {
		path = path[:bracket]
	}
	return path
}

func sampleValueForField(name string, prop map[string]any) any {
	if prop == nil {
		return "<" + name + ">"
	}
	if def, ok := prop["default"]; ok {
		return def
	}
	if rawEnum, ok := prop["enum"]; ok {
		if slice, ok := asSlice(rawEnum); ok && len(slice) > 0 {
			return slice[0]
		}
	}
	if format, ok := prop["format"].(string); ok && format == "date-time" {
		return "2026-01-02T15:04:05Z"
	}
	typeName, ok := prop["type"].(string)
	if !ok {
		typeName = ""
	}
	switch typeName {
	case "integer":
		if minVal, ok := asNumber(prop["minimum"]); ok {
			return int64(minVal)
		}
		return 10
	case "number":
		if minVal, ok := asNumber(prop["minimum"]); ok {
			return minVal
		}
		return 1.0
	case "boolean":
		return false
	case "array":
		if items, ok := prop["items"].(map[string]any); ok {
			return []any{sampleValueForField(name+"_item", items)}
		}
		return []any{}
	case "object":
		return map[string]any{}
	default:
		if minLen, ok := asNumber(prop["minLength"]); ok && int(minLen) > len("<"+name+">") {
			return strings.Repeat("a", min(int(minLen), 32))
		}
		if _, err := strconv.Atoi(name); err == nil {
			return "value"
		}
		return "<" + name + ">"
	}
}
