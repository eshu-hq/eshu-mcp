// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"strings"
	"testing"
)

func TestIncidentFleetRouteAndSummaries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool     string
		wantPath string
		args     map[string]any
		wantKeys map[string]string
	}{
		{
			tool:     "list_incidents",
			wantPath: "/api/v0/incidents",
			args: map[string]any{
				"q":                    "5xx",
				"provider":             "pagerduty",
				"status":               "triggered",
				"severity":             "critical",
				"urgency":              "high",
				"service_id":           "PSVC1",
				"service_name":         "checkout",
				"escalation_policy_id": "PE1",
				"team_id":              "PT1",
				"scope_id":             "inc:pd:prod",
				"since":                "2026-12-01T00:00:00Z",
				"until":                "2026-12-02T00:00:00Z",
				"cursor":               "cur-1",
				"limit":                20,
			},
			wantKeys: map[string]string{
				"q": "5xx", "provider": "pagerduty", "status": "triggered",
				"severity": "critical", "urgency": "high", "service_id": "PSVC1",
				"service_name": "checkout", "escalation_policy_id": "PE1",
				"team_id": "PT1", "scope_id": "inc:pd:prod",
				"since": "2026-12-01T00:00:00Z", "until": "2026-12-02T00:00:00Z",
				"cursor": "cur-1", "limit": "20",
			},
		},
		{
			tool:     "list_pagerduty_services",
			wantPath: "/api/v0/incidents/services",
			args: map[string]any{
				"q": "checkout", "service_id": "PSVC1", "escalation_policy_id": "PE1",
				"team_id": "PT1", "service_type": "technical", "scope_id": "inc:pd:prod", "cursor": "cur-2",
			},
			wantKeys: map[string]string{
				"q": "checkout", "service_id": "PSVC1", "escalation_policy_id": "PE1",
				"team_id": "PT1", "service_type": "technical", "scope_id": "inc:pd:prod",
				"cursor": "cur-2", "limit": "50",
			},
		},
		{
			tool:     "list_escalation_policies",
			wantPath: "/api/v0/incidents/escalation-policies",
			args: map[string]any{
				"q": "payments", "service_id": "PSVC1", "team_id": "PT1", "scope_id": "inc:pd:prod", "cursor": "cur-3",
			},
			wantKeys: map[string]string{
				"q": "payments", "service_id": "PSVC1", "team_id": "PT1", "scope_id": "inc:pd:prod",
				"cursor": "cur-3", "limit": "50",
			},
		},
		{
			tool:     "get_oncall_schedule",
			wantPath: "/api/v0/incidents/oncall",
			args: map[string]any{
				"q": "primary", "schedule_id": "PSCH1", "escalation_policy_id": "PE1",
				"service_id": "PSVC1", "team_id": "PT1", "scope_id": "inc:pd:prod", "cursor": "cur-4", "limit": 10,
			},
			wantKeys: map[string]string{
				"q": "primary", "schedule_id": "PSCH1", "escalation_policy_id": "PE1",
				"service_id": "PSVC1", "team_id": "PT1", "scope_id": "inc:pd:prod",
				"cursor": "cur-4", "limit": "10",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()

			req, err := ResolveRoute(tc.tool, tc.args)
			if err != nil {
				t.Fatalf("Resolve(%q) error = %v", tc.tool, err)
			}
			if req.Method != "GET" || req.Path != tc.wantPath {
				t.Fatalf("Resolve(%q) = %s %s, want GET %s", tc.tool, req.Method, req.Path, tc.wantPath)
			}
			for k, want := range tc.wantKeys {
				if req.Query[k] != want {
					t.Errorf("query[%q] = %q, want %q", k, req.Query[k], want)
				}
			}
		})
	}

	if _, ok := incidentFleetRoute("not_an_incident_tool", nil); ok {
		t.Fatal("unknown tool should not match incidentFleetRoute")
	}

	if got := summarizeFleetList(nil, "items", "item(s)", "title"); got != "" {
		t.Errorf("nil summarizeFleetList = %q, want empty", got)
	}
	if got := summarizeOnCallScheduleList(nil); got != "" {
		t.Errorf("nil summarizeOnCallScheduleList = %q, want empty", got)
	}

	for _, tc := range []struct {
		tool string
		data map[string]any
		want string
	}{
		{
			tool: "list_observability_dashboards",
			data: map[string]any{"dashboards": []any{map[string]any{"title": "Checkout SLO"}}, "truncated": true},
			want: "Returned 1 observability dashboard(s) (first: Checkout SLO); truncated.",
		},
		{
			tool: "list_observability_rules",
			data: map[string]any{"count": 2, "rules": []any{map[string]any{"title": "High5xx"}}},
			want: "Returned 2 observability rule(s) (first: High5xx).",
		},
		{
			tool: "list_observability_signals",
			data: map[string]any{"signals": []any{map[string]any{"title": "checkout-traces"}}},
			want: "Returned 1 observability signal(s) (first: checkout-traces).",
		},
		{
			tool: "list_incidents",
			data: map[string]any{"incidents": []any{map[string]any{"title": "Elevated 5xx"}}},
			want: "Returned 1 incident(s) (first: Elevated 5xx).",
		},
		{
			tool: "list_pagerduty_services",
			data: map[string]any{"services": []any{map[string]any{"name": "Checkout API"}}},
			want: "Returned 1 PagerDuty service(s) (first: Checkout API).",
		},
		{
			tool: "list_escalation_policies",
			data: map[string]any{"escalation_policies": []any{map[string]any{"name": "Payments Primary"}}},
			want: "Returned 1 escalation policy(s) (first: Payments Primary).",
		},
		{
			tool: "get_oncall_schedule",
			data: map[string]any{
				"schedules": []any{
					map[string]any{
						"name":             "Payments Rotation",
						"current_on_calls": []any{map[string]any{"user_name": "Alice"}},
					},
				},
				"truncated": true,
			},
			want: "Returned 1 on-call schedule(s), 1 active responder(s) (first: Payments Rotation); truncated.",
		},
	} {
		got := summarizeToolText(tc.tool, &ResponseEnvelope{Data: tc.data})
		if got != tc.want {
			t.Errorf("summarize(%q) = %q, want %q", tc.tool, got, tc.want)
		}
		if !strings.Contains(got, "Returned ") {
			t.Errorf("summarize(%q) unexpected format: %q", tc.tool, got)
		}
	}
}
