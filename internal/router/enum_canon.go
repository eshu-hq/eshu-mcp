// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import "strings"

// CanonicalizeEnumArguments walks args against schema and canonicalizes any
// string value whose schema declares an enum and has a UNIQUE case-insensitive
// match among that enum's string members (for example "critical" -> "CRITICAL"
// or "CRITICAL" -> "critical" depending on the tool's schema).
//
// When an enum contains multiple entries that differ only by case (ambiguous),
// or when no enum member matches case-insensitively, the value is left
// unchanged so validation rejects it cleanly without guessing.
//
// Copy-on-write: when no value needs canonicalization, args is returned
// untouched without allocating or mutating the caller's map.
func CanonicalizeEnumArguments(schema any, args map[string]any) map[string]any {
	if args == nil {
		return nil
	}
	schemaMap, ok := schema.(map[string]any)
	if !ok {
		return args
	}
	canon, changed := canonicalizeObject(schemaMap, args)
	if !changed {
		return args
	}
	return canon
}

func canonicalizeValue(rawSchema any, value any) (any, bool) {
	if value == nil {
		return value, false
	}
	schema, ok := rawSchema.(map[string]any)
	if !ok {
		return value, false
	}
	if text, isStr := value.(string); isStr {
		if enum, hasEnum := schema["enum"]; hasEnum {
			if matched, ok := uniqueCaseInsensitiveEnumMatch(enum, text); ok && matched != text {
				return matched, true
			}
		}
		return value, false
	}
	if items, isSlice := asSlice(value); isSlice {
		return canonicalizeArray(schema, items)
	}
	if obj, isObj := asObject(value); isObj {
		return canonicalizeObject(schema, obj)
	}
	return value, false
}

func canonicalizeArray(schema map[string]any, items []any) (any, bool) {
	itemSchema, ok := schema["items"]
	if !ok || len(items) == 0 {
		return items, false
	}
	var out []any
	for i, item := range items {
		next, changed := canonicalizeValue(itemSchema, item)
		if !changed {
			continue
		}
		if out == nil {
			out = make([]any, len(items))
			copy(out, items)
		}
		out[i] = next
	}
	if out == nil {
		return items, false
	}
	return out, true
}

func canonicalizeObject(schema map[string]any, object map[string]any) (map[string]any, bool) {
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		properties = nil
	}
	extraSchema, ok := schema["additionalProperties"].(map[string]any)
	if !ok {
		extraSchema = nil
	}
	if properties == nil && extraSchema == nil {
		return object, false
	}
	var out map[string]any
	for key, value := range object {
		if value == nil {
			continue
		}
		propSchema, hasProp := properties[key]
		if !hasProp {
			if extraSchema == nil {
				continue
			}
			propSchema = extraSchema
		}
		next, changed := canonicalizeValue(propSchema, value)
		if !changed {
			continue
		}
		if out == nil {
			out = make(map[string]any, len(object))
			for k, v := range object {
				out[k] = v
			}
		}
		out[key] = next
	}
	if out == nil {
		return object, false
	}
	return out, true
}

// uniqueCaseInsensitiveEnumMatch returns the exact enum string when text has
// either an exact match or a unique case-insensitive match among enum's string
// members. Ambiguous matches (more than one enum member folding equal to text)
// return ("", false) so validation refuses without guessing.
func uniqueCaseInsensitiveEnumMatch(enum any, text string) (string, bool) {
	options, ok := asSlice(enum)
	if !ok {
		return "", false
	}
	var match string
	matchCount := 0
	for _, option := range options {
		optStr, isStr := option.(string)
		if !isStr {
			continue
		}
		if optStr == text {
			return optStr, true
		}
		if strings.EqualFold(optStr, text) {
			match = optStr
			matchCount++
		}
	}
	if matchCount == 1 {
		return match, true
	}
	return "", false
}
