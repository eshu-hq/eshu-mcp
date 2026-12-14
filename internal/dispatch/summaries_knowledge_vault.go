// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "fmt"

// summarizeWorkItemDetail summarizes the single Jira work-item detail record
// returned by get_work_item_detail (eshu-hq/eshu#12264). Only non-identity
// structural fields (key, issue_type, status, linked repo/subtask counts, and
// bounded summary text) are rendered; assignee and reporter identity are never
// surfaced.
func summarizeWorkItemDetail(data map[string]any) string {
	if data == nil {
		return ""
	}
	item, ok := data["work_item"].(map[string]any)
	if !ok || item == nil {
		item = data
	}
	key := stringVal(item, "work_item_key")
	if key == "" {
		return ""
	}
	summary := fmt.Sprintf("Work item %s", clampField(key))
	if issueType := stringVal(item, "issue_type"); issueType != "" {
		summary += fmt.Sprintf(" (%s)", clampField(issueType))
	}
	if status := stringVal(item, "status"); status != "" {
		summary += fmt.Sprintf(" [%s]", clampField(status))
	}
	if title := stringVal(item, "summary"); title != "" {
		summary += ": " + clampField(title)
	}
	linkedRepos := mcpSliceLen(item, "linked_repository_ids")
	subtasks := mcpSliceLen(item, "subtasks")
	if linkedRepos > 0 || subtasks > 0 {
		summary += fmt.Sprintf(" (%d linked repo(s), %d subtask(s))", linkedRepos, subtasks)
	}
	return summary + "."
}
