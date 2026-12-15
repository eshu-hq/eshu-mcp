// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package resultpage

import "github.com/eshu-hq/eshu-mcp/internal/fields"

// Collection names the array of data that the response's offset addresses. It
// reports false unless the response is offset paged and that array is provable:
// it must be the only array of objects whose length equals the response's count
// and pagination.returned, or, when neither is present, the only non-empty
// object array. It must hold at least two rows.
func Collection(data map[string]any) (string, bool) {
	if !offsetPaged(data) {
		return "", false
	}
	witnesses := rowCountWitnesses(data)
	var matches []string
	for key, value := range data {
		rows, ok := value.([]any)
		if !ok || len(rows) == 0 || !objectRows(rows) {
			continue
		}
		if len(witnesses) > 0 && !allEqual(witnesses, len(rows)) {
			continue
		}
		matches = append(matches, key)
	}
	if len(matches) != 1 || !fields.IsCollectionKey(matches[0]) {
		return "", false
	}
	rows, ok := data[matches[0]].([]any)
	if !ok || len(rows) < 2 || !objectRows(rows) {
		return "", false
	}
	return matches[0], true
}

// offsetPaged reports whether data is continued by offset: a pagination block
// in offset mode, or numeric offset with limit or an explicit row-count witness,
// and no cursor other than an object that carries only an offset.
func offsetPaged(data map[string]any) bool {
	if data == nil {
		return false
	}
	if _, walk := data["rank_walk"]; walk {
		return false
	}
	switch cursor := data["next_cursor"].(type) {
	case nil:
	case string:
		if cursor != "" {
			return false
		}
	case map[string]any:
		if _, ok := cursor["offset"]; !ok || len(cursor) != 1 {
			return false
		}
	default:
		return false
	}
	if pagination, ok := data["pagination"].(map[string]any); ok {
		if mode, ok := pagination["mode"].(string); ok && mode != "" {
			return mode == "offset"
		}
	}
	_, hasOffset := numberInt(data["offset"])
	if !hasOffset {
		return false
	}
	_, hasLimit := numberInt(data["limit"])
	return hasLimit || len(rowCountWitnesses(data)) > 0
}

// rowCountWitnesses returns the response's own statements of how many rows the
// page holds.
func rowCountWitnesses(data map[string]any) []int {
	var out []int
	for _, key := range []string{"count", "findings_count", "repository_count"} {
		if n, ok := numberInt(data[key]); ok {
			out = append(out, n)
		}
	}
	if pagination, ok := data["pagination"].(map[string]any); ok {
		if returned, ok := numberInt(pagination["returned"]); ok {
			out = append(out, returned)
		}
	}
	return out
}

func numberInt(raw any) (int, bool) {
	switch v := raw.(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	default:
		return 0, false
	}
}

func allEqual(values []int, want int) bool {
	for _, value := range values {
		if value != want {
			return false
		}
	}
	return true
}

func objectRows(rows []any) bool {
	for _, row := range rows {
		if _, ok := row.(map[string]any); !ok {
			return false
		}
	}
	return true
}
