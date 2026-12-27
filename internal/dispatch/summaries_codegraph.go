// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "fmt"

// summarizeDetectChanges renders a compact, count-only text summary for
// detect_changes (POST /api/v0/code/detect-changes).
func summarizeDetectChanges(data map[string]any) string {
	if data == nil {
		return ""
	}
	summaryMap := mcpMapField(data, "summary")
	if summaryMap == nil && data["risk"] == nil {
		return ""
	}
	files := intVal(summaryMap, "changed_files_count")
	symbols := intVal(summaryMap, "changed_symbols_count")
	callers := intVal(summaryMap, "total_callers_count")
	tests := intVal(summaryMap, "affected_tests_count")
	risk := clampField(stringVal(data, "risk"))
	if risk == "" {
		risk = "unknown"
	}

	out := fmt.Sprintf("Detected %d changed file(s), %d changed symbol(s), %d caller(s), %d affected test(s) (risk: %s)", files, symbols, callers, tests, risk)
	if crossRepo := mcpSliceLen(data, "cross_repo_callers"); crossRepo > 0 {
		out += fmt.Sprintf(", %d cross-repo caller(s)", crossRepo)
	}
	if services := mcpSliceLen(data, "affected_services"); services > 0 {
		out += fmt.Sprintf(", %d affected service(s)", services)
	}
	if boolVal(data, "truncated") {
		if nextOffset, ok := optionalIntVal(data, "next_offset"); ok && nextOffset > 0 {
			out += fmt.Sprintf("; truncated, pass offset=%d (next_offset=%d)", nextOffset, nextOffset)
		} else {
			out += "; truncated"
		}
	}
	return out + "."
}

// summarizeRepoMap renders a compact, count-only text summary for
// get_repo_map (POST /api/v0/code/repo-map).
func summarizeRepoMap(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, hasHubs := data["hubs"]; !hasHubs {
		if _, hasFiles := data["file_count"]; !hasFiles {
			return ""
		}
	}
	files := intVal(data, "file_count")
	nodes := intVal(data, "node_count")
	edges := intVal(data, "edge_count")
	hubs := mcpSliceLen(data, "hubs")
	clusters := mcpSliceLen(data, "clusters")
	byteSize := intVal(data, "byte_size")
	estTokens := intVal(data, "estimated_tokens")

	out := fmt.Sprintf("Repository map: %d file(s), %d node(s), %d edge(s), %d hub(s), %d cluster(s)", files, nodes, edges, hubs, clusters)
	if byteSize > 0 {
		out += fmt.Sprintf(" (%d bytes, ~%d tokens)", byteSize, estTokens)
	}
	return out + "."
}
