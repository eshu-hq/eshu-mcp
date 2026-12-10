// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "fmt"

func summarizeFleetList(data map[string]any, sliceKey, noun, labelKey string) string {
	if data == nil {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, sliceKey)
	}
	summary := fmt.Sprintf("Returned %d %s", count, noun)
	if first := mcpFirstStringInSlice(data, sliceKey, labelKey); first != "" {
		summary += fmt.Sprintf(" (first: %s)", clampField(first))
	}
	if boolVal(data, "truncated") {
		summary += "; truncated"
	}
	return summary + "."
}

func summarizeOnCallScheduleList(data map[string]any) string {
	if data == nil {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "schedules")
	}
	responders := 0
	for _, row := range mcpMetadataRows(data, "schedules") {
		responders += mcpSliceLen(row, "current_on_calls")
	}
	summary := fmt.Sprintf("Returned %d on-call schedule(s), %d active responder(s)", count, responders)
	if first := mcpFirstStringInSlice(data, "schedules", "name"); first != "" {
		summary += fmt.Sprintf(" (first: %s)", clampField(first))
	}
	if boolVal(data, "truncated") {
		summary += "; truncated"
	}
	return summary + "."
}
