// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "fmt"

// summarizeVulnerabilityDetail summarizes the single advisory evidence row
// get_vulnerability_detail returns (eshu-hq/eshu#12259): its canonical id
// (falling back to advisory_key), source, affected-package, and reference
// counts, and whether any KEV observation is attached.
func summarizeVulnerabilityDetail(data map[string]any) string {
	if data == nil {
		return ""
	}
	id := stringVal(data, "canonical_id")
	if id == "" {
		id = stringVal(data, "advisory_key")
	}
	if id == "" {
		id = "advisory"
	}
	summary := fmt.Sprintf(
		"Advisory %s: %d source(s), %d affected package(s), %d reference(s)",
		clampField(id),
		mcpSliceLen(data, "sources"),
		mcpSliceLen(data, "affected_packages"),
		mcpSliceLen(data, "references"),
	)
	if mcpSliceLen(data, "kev") > 0 {
		summary += "; KEV listed"
	}
	return summary + "."
}
