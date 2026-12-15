// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

// TestParity136SecurityTriageDispatch verifies HTTP query forwarding, fields
// stripping/projection, and lossless response passthrough for
// list_security_findings, count_security_findings, and get_incident_context.
func TestParity136SecurityTriageDispatch(t *testing.T) {
	t.Parallel()

	t.Run("list_security_findings_forwarding_and_passthrough", func(t *testing.T) {
		t.Parallel()
		var gotQuery map[string]string
		var sawFields bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = make(map[string]string, len(r.URL.Query()))
			for k := range r.URL.Query() {
				gotQuery[k] = r.URL.Query().Get(k)
			}
			_, sawFields = r.URL.Query()["fields"]
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"findings": []any{
						map[string]any{
							"uid": "csf:gd:1",
							"actor_summary": map[string]any{
								"principal_id":      "AROA1234567890:ops-session",
								"role_session_name": "ops-session",
								"user_name":         "deploy-bot",
								"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
								"remote_ip":         "95.131.86.34",
							},
							"is_sample":      false,
							"paged":          true,
							"incident_count": 1,
							"linked_incidents": []any{
								map[string]any{
									"incident_uid":      "inc:pd:P123",
									"incident_key":      "P123",
									"title":             "GuardDuty UnauthorizedAccess",
									"status":            "triggered",
									"service_name":      "security-oncall",
									"resolution_method": "finding_id_exact",
									"source_confidence": "exact",
								},
							},
						},
					},
					"count":     1,
					"limit":     50,
					"offset":    0,
					"truncated": false,
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		res, err := Dispatch(t.Context(), testClient(t, srv.URL), "list_security_findings", map[string]any{
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-12-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:sts::111122223333:assumed-role/ops/ops-session",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "ops-session",
			"include_samples":   false,
			"paged":             true,
			"view":              "compact",
		}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if res.IsError {
			t.Fatalf("Dispatch() returned error: %+v", res.Envelope)
		}
		if sawFields {
			t.Errorf("unexpected fields query param forwarded")
		}
		wantQuery := map[string]string{
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-12-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:sts::111122223333:assumed-role/ops/ops-session",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "ops-session",
			"include_samples":   "false",
			"paged":             "true",
			"view":              "compact",
		}
		for k, wantVal := range wantQuery {
			if gotQuery[k] != wantVal {
				t.Errorf("query[%q] = %q, want %q", k, gotQuery[k], wantVal)
			}
		}

		data := mustMap(t, res.Envelope.Data, "data")
		findings := mustSlice(t, data["findings"], "findings")
		row := mustMap(t, findings[0], "findings[0]")
		actor := mustMap(t, row["actor_summary"], "actor_summary")
		if actor["principal_id"] != "AROA1234567890:ops-session" ||
			actor["role_session_name"] != "ops-session" ||
			actor["user_name"] != "deploy-bot" {
			t.Errorf("actor_summary = %#v, want principal_id/role_session_name/user_name preserved", actor)
		}
		if row["is_sample"] != false || row["paged"] != true || row["incident_count"] != float64(1) {
			t.Errorf("finding triage fields = %#v, want is_sample=false, paged=true, incident_count=1", row)
		}
		linked := mustSlice(t, row["linked_incidents"], "linked_incidents")
		firstInc := mustMap(t, linked[0], "linked_incidents[0]")
		if firstInc["incident_key"] != "P123" || firstInc["resolution_method"] != "finding_id_exact" {
			t.Errorf("linked_incidents[0] = %#v", firstInc)
		}
	})

	t.Run("count_security_findings_forwarding", func(t *testing.T) {
		t.Parallel()
		var gotQuery map[string]string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = make(map[string]string, len(r.URL.Query()))
			for k := range r.URL.Query() {
				gotQuery[k] = r.URL.Query().Get(k)
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"group_by":       "finding_type",
					"total_findings": 3,
					"groups":         []any{map[string]any{"key": "UnauthorizedAccess:IAMUser/ConsoleLogin", "count": 3}},
					"count":          1,
					"limit":          50,
					"offset":         0,
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		res, err := Dispatch(t.Context(), testClient(t, srv.URL), "count_security_findings", map[string]any{
			"group_by":          "finding_type",
			"sort":              "key_asc",
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-12-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:iam::111122223333:role/admin",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "ops-session",
			"include_samples":   true,
		}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if res.IsError {
			t.Fatalf("Dispatch() returned error: %+v", res.Envelope)
		}
		if gotQuery["sort"] != "key_asc" || gotQuery["include_samples"] != "true" || gotQuery["remote_ip"] != "95.131.86.34" || gotQuery["access_key_id"] != "ASIAIOSFODNN7EXAMPLE" {
			t.Errorf("count_security_findings query = %#v", gotQuery)
		}
	})

	t.Run("get_incident_context_passthrough_linked_security_findings", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v0/incidents/P98765/context" {
				t.Errorf("path = %q, want /api/v0/incidents/P98765/context", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"incident": map[string]any{
						"provider":             "pagerduty",
						"provider_incident_id": "P98765",
						"title":                "GuardDuty alert paged on-call",
					},
					"related_changes":    []any{},
					"missing_evidence":   []any{},
					"ambiguous_evidence": []any{},
					"linked_security_findings": []any{
						map[string]any{
							"finding_uid":       "csf:gd:42",
							"finding_id":        "gd-42",
							"title":             "UnauthorizedAccess:IAMUser/InstanceCredentialExfiltration",
							"severity_label":    "HIGH",
							"source_service":    "guardduty",
							"account_id":        "111122223333",
							"region":            "us-east-1",
							"finding_type":      "UnauthorizedAccess:IAMUser/InstanceCredentialExfiltration.OutsideAWS",
							"resolution_method": "finding_id_exact",
							"source_confidence": "exact",
						},
					},
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		res, err := Dispatch(t.Context(), testClient(t, srv.URL), "get_incident_context", map[string]any{
			"provider_incident_id": "P98765",
		}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if res.IsError {
			t.Fatalf("Dispatch() returned error: %+v", res.Envelope)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		linked := mustSlice(t, data["linked_security_findings"], "linked_security_findings")
		if len(linked) != 1 {
			t.Fatalf("len(linked_security_findings) = %d, want 1", len(linked))
		}
		first := mustMap(t, linked[0], "linked_security_findings[0]")
		if first["finding_uid"] != "csf:gd:42" || first["source_service"] != "guardduty" || first["resolution_method"] != "finding_id_exact" {
			t.Errorf("linked_security_findings[0] = %#v", first)
		}
		rendered := RenderToolResult("get_incident_context", res)
		if len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "1 linked security finding(s)") {
			t.Errorf("summary = %+v, want linked security findings count", rendered.Content)
		}
	})
}

// TestParity136CoverageAndCloudTrailDispatchAndBudget verifies HTTP dispatch,
// fields projection, summary formatting, generic auto-paging, and hard
// over-budget enforcement for get_security_findings_coverage and
// get_security_cloudtrail_activity.
func TestParity136CoverageAndCloudTrailDispatchAndBudget(t *testing.T) {
	t.Parallel()

	t.Run("coverage_dispatch_fields_and_summary", func(t *testing.T) {
		t.Parallel()
		var gotPath string
		var gotQuery map[string]string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotQuery = make(map[string]string, len(r.URL.Query()))
			for k := range r.URL.Query() {
				gotQuery[k] = r.URL.Query().Get(k)
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"rows": []any{
						map[string]any{
							"account_id":      "111122223333",
							"region":          "us-east-1",
							"source_service":  "guardduty",
							"coverage_state":  "covered",
							"attempt_outcome": "succeeded",
							"warning_summary": "dropped-by-fields",
						},
					},
					"summary": map[string]any{
						"accounts_observed": 1,
						"regions_observed":  2,
					},
					"count":       1,
					"total_count": 2,
					"limit":       50,
					"offset":      0,
					"has_more":    true,
					"truncated":   true,
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		res, err := Dispatch(t.Context(), testClient(t, srv.URL), "get_security_findings_coverage", map[string]any{
			"account_id":     "111122223333",
			"region":         "us-east-1",
			"source_service": "guardduty",
			"status":         "covered",
			"limit":          float64(50),
			"offset":         float64(0),
			"fields":         []any{"account_id", "region", "coverage_state"},
		}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if gotPath != "/api/v0/security/findings/coverage" {
			t.Fatalf("path = %q, want /api/v0/security/findings/coverage", gotPath)
		}
		if _, leaked := gotQuery["fields"]; leaked {
			t.Errorf("fields leaked into HTTP query: %#v", gotQuery)
		}
		if gotQuery["source_service"] != "guardduty" || gotQuery["status"] != "covered" {
			t.Errorf("query = %#v", gotQuery)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		rows := mustSlice(t, data["rows"], "rows")
		row := mustMap(t, rows[0], "rows[0]")
		if row["coverage_state"] != "covered" {
			t.Errorf("row = %#v", row)
		}
		if _, leaked := row["warning_summary"]; leaked {
			t.Errorf("unrequested warning_summary leaked past fields projection: %#v", row)
		}
		rendered := RenderToolResult("get_security_findings_coverage", res)
		if len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "1/2 AWS security coverage row(s) across 1 account(s), 2 region(s) (truncated)") {
			t.Errorf("summary = %+v", rendered.Content)
		}
	})

	t.Run("coverage_auto_pages_over_budget_and_enforces_hard_cap", func(t *testing.T) {
		t.Parallel()
		rows := make([]any, 0, 40)
		for i := range 40 {
			rows = append(rows, map[string]any{
				"account_id":      "111122223333",
				"region":          fmt.Sprintf("us-region-%02d", i),
				"source_service":  "guardduty",
				"coverage_state":  "covered",
				"attempt_outcome": "succeeded",
				"warning_summary": strings.Repeat("w", 2400),
			})
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"rows":        rows,
					"count":       len(rows),
					"total_count": len(rows),
					"limit":       50,
					"offset":      0,
					"has_more":    false,
					"truncated":   false,
					"pagination":  map[string]any{"mode": "offset", "returned": len(rows), "limit": 50, "total_count": len(rows)},
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		res, err := Dispatch(t.Context(), testClient(t, srv.URL), "get_security_findings_coverage", map[string]any{"limit": float64(50)}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() auto-page error = %v", err)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		pagedRows := mustSlice(t, data["rows"], "rows")
		if len(pagedRows) == 0 || len(pagedRows) >= len(rows) {
			t.Errorf("auto-paged len(rows) = %d, want 1..%d", len(pagedRows), len(rows)-1)
		}
		if data["truncated"] != true {
			t.Errorf("truncated = %v, want true after budget auto-paging", data["truncated"])
		}

		// Single oversized row still fails closed with ErrOverBudget.
		huge := `{"data":{"rows":[{"warning_summary":"` + strings.Repeat("x", readcontract.DefaultResponseByteBudget+1) + `"}],"count":1,"limit":1,"offset":0},"truth":null,"error":null}`
		stub := &stubCore{status: 200, body: huge}
		if got, err := dispatchAgainstStub(t, stub, "get_security_findings_coverage", map[string]any{"limit": 1}, "", DefaultOptions()); got != nil || !errors.Is(err, readcontract.ErrOverBudget) {
			t.Fatalf("oversized single row = (%v, %v), want ErrOverBudget", got, err)
		}
	})

	t.Run("cloudtrail_dispatch_not_observed_fields_and_budget", func(t *testing.T) {
		t.Parallel()
		// NOT_OBSERVED summary path.
		notObsStub := &stubCore{
			status: 200,
			body:   `{"data":{"status":"NOT_OBSERVED","reason":"permission_denied","summaries":[],"count":0,"limit":25,"offset":0,"has_more":false,"next_offset":null,"truncated":false,"filters":{"anchor_kind":"access_key_id"},"scoped":false},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, notObsStub, "get_security_cloudtrail_activity", map[string]any{
			"finding_uid":  "csf:gd:1",
			"account_id":   "111122223333",
			"region":       "us-east-1",
			"anchor_kind":  "access_key_id",
			"anchor_value": "ASIAIOSFODNN7EXAMPLE",
			"limit":        float64(25),
			"offset":       float64(0),
		}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() NOT_OBSERVED error = %v", err)
		}
		if notObsStub.seenPath != "/api/v0/security/cloudtrail/activity" {
			t.Fatalf("path = %q, want /api/v0/security/cloudtrail/activity", notObsStub.seenPath)
		}
		if !strings.Contains(notObsStub.seenQuery, "anchor_kind=access_key_id") || !strings.Contains(notObsStub.seenQuery, "anchor_value=ASIAIOSFODNN7EXAMPLE") {
			t.Errorf("query = %q", notObsStub.seenQuery)
		}
		rendered := RenderToolResult("get_security_cloudtrail_activity", res)
		if len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "CloudTrail activity NOT_OBSERVED (permission_denied)") {
			t.Errorf("NOT_OBSERVED summary = %+v", rendered.Content)
		}

		// Auto-paging over 64 KiB budget on summaries[].
		summaries := make([]any, 0, 40)
		for i := range 40 {
			summaries = append(summaries, map[string]any{
				"anchor_finding_uid": fmt.Sprintf("csf:gd:%02d", i),
				"anchor_kind":        "access_key_id",
				"anchor_value":       "ASIAIOSFODNN7EXAMPLE",
				"event_count":        1,
				"events":             []any{map[string]any{"event_id": fmt.Sprintf("ev-%02d", i), "user_agent": strings.Repeat("u", 2400)}},
			})
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"status":     "observed",
					"summaries":  summaries,
					"count":      len(summaries),
					"limit":      25,
					"offset":     0,
					"has_more":   false,
					"truncated":  false,
					"pagination": map[string]any{"mode": "offset", "returned": len(summaries), "limit": 25, "total_count": len(summaries)},
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		pagedRes, err := Dispatch(t.Context(), testClient(t, srv.URL), "get_security_cloudtrail_activity", map[string]any{"limit": float64(25)}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() auto-page error = %v", err)
		}
		data := mustMap(t, pagedRes.Envelope.Data, "data")
		pagedSummaries := mustSlice(t, data["summaries"], "summaries")
		if len(pagedSummaries) == 0 || len(pagedSummaries) >= len(summaries) {
			t.Errorf("auto-paged len(summaries) = %d, want 1..%d", len(pagedSummaries), len(summaries)-1)
		}
		if data["truncated"] != true {
			t.Errorf("truncated = %v, want true after budget auto-paging", data["truncated"])
		}

		// fields projection shrinks summaries[] rows cleanly.
		projRes, err := Dispatch(t.Context(), testClient(t, srv.URL), "get_security_cloudtrail_activity", map[string]any{
			"limit":  float64(25),
			"fields": []any{"anchor_finding_uid", "event_count"},
		}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() projected error = %v", err)
		}
		projData := mustMap(t, projRes.Envelope.Data, "data")
		projRows := mustSlice(t, projData["summaries"], "summaries")
		if len(projRows) != len(summaries) {
			t.Errorf("projected len(summaries) = %d, want all %d rows to fit budget", len(projRows), len(summaries))
		}
		firstProj := mustMap(t, projRows[0], "summaries[0]")
		if _, leaked := firstProj["events"]; leaked {
			t.Errorf("events leaked past fields projection: %#v", firstProj)
		}

		// Hard over-budget cap when a single summary exceeds budget.
		huge := `{"data":{"status":"observed","summaries":[{"anchor_finding_uid":"` + strings.Repeat("x", readcontract.DefaultResponseByteBudget+1) + `"}],"count":1,"limit":1,"offset":0},"truth":null,"error":null}`
		stub := &stubCore{status: 200, body: huge}
		if got, err := dispatchAgainstStub(t, stub, "get_security_cloudtrail_activity", map[string]any{"limit": 1}, "", DefaultOptions()); got != nil || !errors.Is(err, readcontract.ErrOverBudget) {
			t.Fatalf("oversized single cloudtrail summary = (%v, %v), want ErrOverBudget", got, err)
		}
	})
}
