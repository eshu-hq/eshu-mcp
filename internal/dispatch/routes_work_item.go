// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"net/url"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// workItemsListRequest maps list_work_items to GET /api/v0/work-items
// (eshu-hq/eshu#12264). limit defaults to 50 and non-positive values are
// forwarded verbatim so core rejects them with HTTP 400.
func workItemsListRequest(args map[string]any) *routecontract.Request {
	q := map[string]string{}
	for _, key := range []string{
		"scope_id", "provider", "project_key", "status", "issue_type", "priority",
		"epic_key", "sprint_name", "sprint_state", "label", "component",
		"linked_repository_id", "q", "cursor",
	} {
		if v := str(args, key); v != "" {
			q[key] = v
		}
	}
	q["limit"] = intString(args, "limit", 50)
	return &routecontract.Request{Method: "GET", Path: "/api/v0/work-items", Query: q}
}

// workItemDetailRequest maps get_work_item_detail to
// GET /api/v0/work-items/{work_item_key} (eshu-hq/eshu#12264). Blank keys and
// the reserved sibling path segment "evidence" (case-insensitive) are refused
// before dispatch with a structured MissingSelectorError so direct tools/call
// and routed call_tool both return mcp_router_invalid_arguments.
func workItemDetailRequest(args map[string]any) (*routecontract.Request, error) {
	key := strings.TrimSpace(str(args, "work_item_key"))
	if key == "" || strings.EqualFold(key, "evidence") {
		return nil, &routecontract.MissingSelectorError{
			Tool:    "get_work_item_detail",
			Fields:  []string{"work_item_key"},
			Message: `work_item_key is required and cannot be reserved route "evidence"`,
		}
	}
	q := map[string]string{}
	for _, k := range []string{"scope_id", "provider"} {
		if v := str(args, k); v != "" {
			q[k] = v
		}
	}
	return &routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/work-items/" + url.PathEscape(key),
		Query:  q,
	}, nil
}
