// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

const incidentFleetDefaultLimit = 50

// incidentFleetRoute selects the internal HTTP request for the four fleet
// incident and PagerDuty read-model tools (#12237).
func incidentFleetRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	switch toolName {
	case "list_incidents":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/incidents",
			Query: incidentFleetQuery(args,
				"q", "provider", "status", "severity", "urgency",
				"service_id", "service_name", "escalation_policy_id",
				"team_id", "scope_id", "since", "until", "cursor",
			),
		}, true
	case "list_pagerduty_services":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/incidents/services",
			Query: incidentFleetQuery(args,
				"q", "service_id", "escalation_policy_id",
				"team_id", "service_type", "scope_id", "cursor",
			),
		}, true
	case "list_escalation_policies":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/incidents/escalation-policies",
			Query: incidentFleetQuery(args,
				"q", "service_id", "team_id", "scope_id", "cursor",
			),
		}, true
	case "get_oncall_schedule":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/incidents/oncall",
			Query: incidentFleetQuery(args,
				"q", "schedule_id", "escalation_policy_id",
				"service_id", "team_id", "scope_id", "cursor",
			),
		}, true
	default:
		return nil, false
	}
}

func incidentFleetQuery(args map[string]any, keys ...string) map[string]string {
	q := make(map[string]string, len(keys)+1)
	for _, key := range keys {
		if value := str(args, key); value != "" {
			q[key] = value
		}
	}
	q["limit"] = intString(args, "limit", incidentFleetDefaultLimit)
	return q
}
