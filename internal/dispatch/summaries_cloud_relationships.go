// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "fmt"

// Text summaries for the eshu-mcp#144 cloud catalog, cloud relationship, and
// security-group rule tools. They read only counts, enum-valued labels, and
// the caller-supplied anchor identity, so no CIDR, attribute, or neighbor
// value reaches the text summary.

// summarizeCloudResourceTypes renders a compact summary for
// list_cloud_resource_types (GET /api/v0/cloud/resource-types).
func summarizeCloudResourceTypes(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, ok := data["resource_types"]; !ok {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "resource_types")
	}
	summary := fmt.Sprintf("Returned %d cloud resource type(s)", count)
	if totalTypes, ok := optionalIntVal(data, "total_types"); ok {
		summary += fmt.Sprintf(" of %d supported or observed", totalTypes)
	}
	if total, ok := optionalIntVal(data, "total"); ok {
		summary += fmt.Sprintf(", %d observed resource(s)", total)
	}
	if providers := mcpSliceLen(data, "grouped_by_provider"); providers > 0 {
		summary += fmt.Sprintf(" across %d provider(s)", providers)
	}
	return summary + truncationSuffix(data, "page with next_cursor after_provider/after_service_kind/after_resource_type") + "."
}

// summarizeCloudResourceRelationships renders a compact summary for
// list_cloud_resource_relationships
// (GET /api/v0/cloud/resources/{id}/relationships).
func summarizeCloudResourceRelationships(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, ok := data["relationships"]; !ok {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "relationships")
	}
	inbound, outbound := 0, 0
	for _, row := range mcpMetadataRows(data, "relationships") {
		switch stringVal(row, "direction") {
		case "inbound":
			inbound++
		case "outbound":
			outbound++
		}
	}
	summary := fmt.Sprintf("Returned %d cloud resource relationship(s) (inbound %d, outbound %d)", count, inbound, outbound)
	if anchor := mcpMapField(data, "resource"); anchor != nil {
		label := stringVal(anchor, "uid")
		if label == "" {
			label = stringVal(anchor, "name")
		}
		if label != "" {
			summary += fmt.Sprintf(" for %s", clampField(label))
		}
	}
	return summary + truncationSuffix(data, "pass next_cursor as cursor") + "."
}

// summarizeSecurityGroupRules renders a compact summary for
// list_security_group_rules (GET /api/v0/cloud/security-groups/rules).
func summarizeSecurityGroupRules(data map[string]any) string {
	if data == nil {
		return ""
	}
	if _, ok := data["rules"]; !ok {
		return ""
	}
	count := intVal(data, "count")
	if count == 0 {
		count = mcpSliceLen(data, "rules")
	}
	public := 0
	for _, row := range mcpMetadataRows(data, "rules") {
		if boolVal(row, "is_public") {
			public++
		}
	}
	summary := fmt.Sprintf("Returned %d security-group rule(s)", count)
	if total, ok := optionalIntVal(data, "total_matched"); ok && total >= count {
		summary = fmt.Sprintf("Returned %d of %d matched security-group rule(s)", count, total)
	}
	summary += fmt.Sprintf(", %d public on this page", public)
	return summary + truncationSuffix(data, "pass next_cursor as cursor") + "."
}

// truncationSuffix reports truncation honestly: continuation guidance only
// when core returned a next_cursor, and an explicit no-continuation note when
// a scan or fetch cap truncated the final page without one.
func truncationSuffix(data map[string]any, guidance string) string {
	if !boolVal(data, "truncated") && !boolVal(data, "has_more") {
		return ""
	}
	switch cursor := data["next_cursor"].(type) {
	case string:
		if cursor != "" {
			return "; truncated, " + guidance
		}
	case map[string]any:
		if len(cursor) > 0 {
			return "; truncated, " + guidance
		}
	}
	return "; truncated by a core scan cap with no continuation cursor, narrow the filters"
}
