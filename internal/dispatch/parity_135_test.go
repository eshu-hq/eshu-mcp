// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestListCollectorsPaginationAndFields proves eshu-hq/eshu#12760 & #12758
// parity for list_collectors: limit/offset forwarding (defaults and explicit),
// fields projection stripped from HTTP query, and generic 64 KiB auto-paging.
func TestListCollectorsPaginationAndFields(t *testing.T) {
	t.Parallel()

	t.Run("forwards_limit_offset_and_projects_fields", func(t *testing.T) {
		t.Parallel()
		var gotPath, gotLimit, gotOffset string
		var sawFields bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotLimit = r.URL.Query().Get("limit")
			gotOffset = r.URL.Query().Get("offset")
			_, sawFields = r.URL.Query()["fields"]
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"collectors": []any{
						map[string]any{"collector": "aws-security", "state": "fresh", "extra": "dropped"},
						map[string]any{"collector": "github-git", "state": "stale", "extra": "dropped"},
					},
					"count":  2,
					"limit":  25,
					"offset": 50,
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		res, err := Dispatch(t.Context(), testClient(t, srv.URL), "list_collectors", map[string]any{
			"limit":  float64(25),
			"offset": float64(50),
			"fields": []any{"collector", "state"},
		}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if res.IsError {
			t.Fatalf("Dispatch() returned error: %+v", res.Envelope)
		}
		if gotPath != "/api/v0/status/collectors" || gotLimit != "25" || gotOffset != "50" {
			t.Errorf("request = %s?limit=%s&offset=%s, want /api/v0/status/collectors?limit=25&offset=50", gotPath, gotLimit, gotOffset)
		}
		if sawFields {
			t.Errorf("dispatch forwarded fields query parameter to core HTTP route")
		}
		data := mustMap(t, res.Envelope.Data, "data")
		rows := mustSlice(t, data["collectors"], "collectors")
		if len(rows) != 2 {
			t.Fatalf("len(collectors) = %d, want 2", len(rows))
		}
		first := mustMap(t, rows[0], "collectors[0]")
		if first["collector"] != "aws-security" || first["state"] != "fresh" {
			t.Errorf("projected row = %#v, want collector+state", first)
		}
		if _, leaked := first["extra"]; leaked {
			t.Errorf("unrequested key \"extra\" leaked past fields projection: %#v", first)
		}
	})

	t.Run("default_limit_100_offset_0_and_auto_pages_over_budget", func(t *testing.T) {
		t.Parallel()
		rows := make([]any, 0, 50)
		for i := range 50 {
			rows = append(rows, map[string]any{
				"collector": fmt.Sprintf("collector-%03d", i),
				"state":     "fresh",
				"details":   strings.Repeat("c", 2200),
			})
		}
		var gotLimit, gotOffset string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotLimit = r.URL.Query().Get("limit")
			gotOffset = r.URL.Query().Get("offset")
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
				Data: map[string]any{
					"collectors": rows,
					"count":      len(rows),
					"limit":      100,
					"offset":     0,
					"truncated":  false,
				},
				Truth: freshTruth(),
			}); err != nil {
				t.Errorf("encode response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		res, err := Dispatch(t.Context(), testClient(t, srv.URL), "list_collectors", nil, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		if res.IsError {
			t.Fatalf("over-budget list_collectors should auto-page, got error: %+v", res.Envelope)
		}
		if gotLimit != "100" || gotOffset != "0" {
			t.Errorf("default query limit=%q offset=%q, want 100 and 0", gotLimit, gotOffset)
		}
		if gotBytes := renderedSizeFor(t, "list_collectors", res); gotBytes > defaultToolResponseByteBudget {
			t.Errorf("rendered bytes = %d > 64 KiB budget %d", gotBytes, defaultToolResponseByteBudget)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		kept := mustSlice(t, data["collectors"], "collectors")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
		if intVal(data, "next_offset") != len(kept) {
			t.Errorf("next_offset = %v, want %d", data["next_offset"], len(kept))
		}
		if _, ok := data["response_hints"].(map[string]any); !ok {
			t.Errorf("expected response_hints on auto-paged list_collectors response")
		}
	})
}

// TestListSecurityFindingsFiltersAutoPageAndFields proves eshu-hq/eshu#12505
// and #12758 parity on list_security_findings: forwarding since/finding_type/q/sort,
// auto-paging over-budget limit=50 under the 64 KiB default instead of returning
// mcp_response_over_budget, and fitting significantly more rows with fields.
func TestListSecurityFindingsFiltersAutoPageAndFields(t *testing.T) {
	t.Parallel()

	const totalRows = 50
	rows := make([]any, 0, totalRows)
	for i := range totalRows {
		rows = append(rows, map[string]any{
			"finding_id":   fmt.Sprintf("finding-%03d", i),
			"severity":     "HIGH",
			"finding_type": "UnauthorizedAccess:EC2/SSHBruteForce",
			"last_seen_at": "2026-12-10T00:00:00Z",
			"description":  strings.Repeat("d", 2400),
		})
	}

	var lastQuery map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
			Data: map[string]any{
				"findings":  rows,
				"count":     len(rows),
				"limit":     totalRows,
				"offset":    0,
				"truncated": false,
				"pagination": map[string]any{
					"mode":     "offset",
					"returned": len(rows),
					"limit":    totalRows,
					"has_more": false,
				},
			},
			Truth: freshTruth(),
		}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	baseArgs := map[string]any{
		"since":        "2026-12-01T00:00:00Z",
		"finding_type": "UnauthorizedAccess:EC2/SSHBruteForce",
		"q":            "ssh",
		"sort":         "last_seen_desc",
		"limit":        float64(totalRows),
	}

	// 1. Without fields: ~125 KiB payload exceeds 64 KiB default budget and
	// auto-pages cleanly with next_offset instead of returning mcp_response_over_budget.
	unprojected, err := Dispatch(t.Context(), testClient(t, srv.URL), "list_security_findings", baseArgs, "", nil, DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch(unprojected) error = %v", err)
	}
	if unprojected.IsError {
		t.Fatalf("over-budget list_security_findings limit=50 returned error %+v, want auto-page", unprojected.Envelope)
	}
	for k, want := range map[string]string{
		"since":        "2026-12-01T00:00:00Z",
		"finding_type": "UnauthorizedAccess:EC2/SSHBruteForce",
		"q":            "ssh",
		"sort":         "last_seen_desc",
		"limit":        "50",
	} {
		if got := strings.Join(lastQuery[k], ","); got != want {
			t.Errorf("query[%q] = %q, want %q", k, got, want)
		}
	}
	if _, leaked := lastQuery["fields"]; leaked {
		t.Errorf("dispatch forwarded fields query parameter to /api/v0/security/findings")
	}
	if gotBytes := renderedSizeFor(t, "list_security_findings", unprojected); gotBytes > defaultToolResponseByteBudget {
		t.Errorf("unprojected rendered bytes = %d > 64 KiB budget %d", gotBytes, defaultToolResponseByteBudget)
	}
	unprojData := mustMap(t, unprojected.Envelope.Data, "unprojected data")
	unprojRows := mustSlice(t, unprojData["findings"], "unprojected findings")
	if len(unprojRows) < 1 || len(unprojRows) >= totalRows {
		t.Fatalf("unprojected rows = %d, want proper prefix of %d", len(unprojRows), totalRows)
	}
	if intVal(unprojData, "next_offset") != len(unprojRows) {
		t.Errorf("next_offset = %v, want %d", unprojData["next_offset"], len(unprojRows))
	}

	// 2. With fields projection: projecting before sizing drops the 2.4 KiB
	// description field so all 50 rows fit easily in a single 64 KiB page.
	projectedArgs := map[string]any{
		"since":        "2026-12-01T00:00:00Z",
		"finding_type": "UnauthorizedAccess:EC2/SSHBruteForce",
		"q":            "ssh",
		"sort":         "last_seen_desc",
		"limit":        float64(totalRows),
		"fields":       []any{"finding_id", "severity", "finding_type"},
	}
	projected, err := Dispatch(t.Context(), testClient(t, srv.URL), "list_security_findings", projectedArgs, "", nil, DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch(projected) error = %v", err)
	}
	if projected.IsError {
		t.Fatalf("projected list_security_findings returned error: %+v", projected.Envelope)
	}
	if _, leaked := lastQuery["fields"]; leaked {
		t.Errorf("dispatch forwarded fields query parameter when fields was passed")
	}
	projData := mustMap(t, projected.Envelope.Data, "projected data")
	projRows := mustSlice(t, projData["findings"], "projected findings")
	if len(projRows) != totalRows {
		t.Errorf("projected rows = %d, want all %d rows to fit under 64 KiB (unprojected fit %d)", len(projRows), totalRows, len(unprojRows))
	}
	if len(projRows) <= len(unprojRows) {
		t.Errorf("expected fields projection (%d rows) to fit significantly more rows than unprojected (%d rows)", len(projRows), len(unprojRows))
	}
	firstProj := mustMap(t, projRows[0], "projected findings[0]")
	if _, leaked := firstProj["description"]; leaked {
		t.Errorf("unrequested description field leaked past fields projection")
	}
}

// TestCountSecurityFindingsPaginationFiltersAndFields proves eshu-hq/eshu#12756,
// #12505, and #12758 parity on count_security_findings: forwarding limit,
// offset, since, finding_type, stripping fields, and auto-paging past 4 KiB.
func TestCountSecurityFindingsPaginationFiltersAndFields(t *testing.T) {
	t.Parallel()

	buckets := make([]any, 0, 20)
	for i := range 20 {
		buckets = append(buckets, map[string]any{
			"key":                 fmt.Sprintf("finding-type-%02d", i),
			"total":               float64(100 - i),
			"exploit_available":   float64(5),
			"fix_available":       float64(20),
			"cross_tool_deduped":  float64(2),
			"severity_breakdown":  map[string]any{"CRITICAL": 1, "HIGH": 10, "MEDIUM": 89},
			"description_padding": strings.Repeat("p", 600),
		})
	}
	var gotPath string
	var gotQuery map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
			Data: map[string]any{
				"group_by":       "finding_type",
				"total_findings": 1810,
				"buckets":        buckets,
				"count":          len(buckets),
				"limit":          50,
				"offset":         10,
				"truncated":      false,
				"pagination": map[string]any{
					"mode":     "offset",
					"returned": len(buckets),
					"limit":    50,
					"has_more": false,
				},
			},
			Truth: freshTruth(),
		}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	opts := DefaultOptions()
	opts.ResponseByteBudget = 4096

	// 1. Over 4 KiB without fields -> auto-pages cleanly with next_offset = 10 + kept.
	res, err := Dispatch(t.Context(), testClient(t, srv.URL), "count_security_findings", map[string]any{
		"group_by":     "finding_type",
		"limit":        float64(50),
		"offset":       float64(10),
		"since":        "2026-12-01T00:00:00Z",
		"finding_type": "UnauthorizedAccess:EC2/SSHBruteForce",
	}, "", nil, opts)
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	if res.IsError {
		t.Fatalf("count_security_findings over 4 KiB should auto-page, got error: %+v", res.Envelope)
	}
	if gotPath != "/api/v0/security/findings/summary" {
		t.Errorf("path = %q, want /api/v0/security/findings/summary", gotPath)
	}
	for k, want := range map[string]string{
		"group_by":     "finding_type",
		"limit":        "50",
		"offset":       "10",
		"since":        "2026-12-01T00:00:00Z",
		"finding_type": "UnauthorizedAccess:EC2/SSHBruteForce",
	} {
		if got := strings.Join(gotQuery[k], ","); got != want {
			t.Errorf("query[%q] = %q, want %q", k, got, want)
		}
	}
	if gotBytes := renderedSizeFor(t, "count_security_findings", res); gotBytes > 4096 {
		t.Errorf("rendered bytes = %d > 4096", gotBytes)
	}
	data := mustMap(t, res.Envelope.Data, "paged summary data")
	kept := mustSlice(t, data["buckets"], "paged buckets")
	if len(kept) < 1 || len(kept) >= len(buckets) {
		t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(buckets))
	}
	if intVal(data, "next_offset") != 10+len(kept) {
		t.Errorf("next_offset = %v, want %d", data["next_offset"], 10+len(kept))
	}

	// 2. With fields=["key", "total"] -> all 20 buckets fit under 4 KiB.
	proj, err := Dispatch(t.Context(), testClient(t, srv.URL), "count_security_findings", map[string]any{
		"group_by":     "finding_type",
		"limit":        float64(50),
		"offset":       float64(10),
		"since":        "2026-12-01T00:00:00Z",
		"finding_type": "UnauthorizedAccess:EC2/SSHBruteForce",
		"fields":       []any{"key", "total"},
	}, "", nil, opts)
	if err != nil {
		t.Fatalf("Dispatch(projected) error = %v", err)
	}
	if proj.IsError {
		t.Fatalf("projected count_security_findings returned error: %+v", proj.Envelope)
	}
	if _, leaked := gotQuery["fields"]; leaked {
		t.Errorf("dispatch forwarded fields query parameter to /api/v0/security/findings/summary")
	}
	projData := mustMap(t, proj.Envelope.Data, "projected summary data")
	projBuckets := mustSlice(t, projData["buckets"], "projected buckets")
	if len(projBuckets) != len(buckets) {
		t.Errorf("projected buckets = %d, want all %d under 4 KiB", len(projBuckets), len(buckets))
	}
}

// TestMalformedFieldsRejectedBeforeRoute verifies invalid fields values return
// a structured invalid_argument error without calling core HTTP.
func TestMalformedFieldsRejectedBeforeRoute(t *testing.T) {
	t.Parallel()

	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	res, err := Dispatch(t.Context(), testClient(t, srv.URL), "list_collectors", map[string]any{
		"fields": "not-an-array",
	}, "", logger, DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch() returned transport err = %v, want structured tool error", err)
	}
	if !res.IsError || res.Envelope == nil || res.Envelope.Error == nil {
		t.Fatalf("expected structured error result, got %+v", res)
	}
	if res.Envelope.Error.Code != "invalid_argument" {
		t.Errorf("error.code = %q, want invalid_argument", res.Envelope.Error.Code)
	}
	if called {
		t.Errorf("malformed fields reached core HTTP handler")
	}
	if !strings.Contains(logBuf.String(), "rejected invalid fields argument") || !strings.Contains(logBuf.String(), `"tool":"list_collectors"`) {
		t.Errorf("expected structured warn log for invalid fields, got: %s", logBuf.String())
	}
}

// TestRouteDroppingOffsetNeverAutoPages proves a tool whose schema declares
// offset (analyze_code_relationships) never auto-pages when the selected mode
// (dead_code) drops offset from the HTTP route.
func TestRouteDroppingOffsetNeverAutoPages(t *testing.T) {
	t.Parallel()

	rows := make([]any, 0, 12)
	for i := range 12 {
		rows = append(rows, map[string]any{
			"symbol":  fmt.Sprintf("deadFunc%02d", i),
			"details": strings.Repeat("d", 1200),
		})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
			Data: map[string]any{
				"results": rows,
				"count":   len(rows),
				"limit":   12,
				"offset":  0,
			},
			Truth: freshTruth(),
		}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	opts := DefaultOptions()
	opts.ResponseByteBudget = 4096
	res, err := Dispatch(t.Context(), testClient(t, srv.URL), "analyze_code_relationships", map[string]any{
		"query_type": "dead_code",
		"repo_id":    "repo-1",
	}, "", nil, opts)
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	if !res.IsError || !isOverBudget(res) {
		t.Fatalf("dropped-offset route = %+v, want mcp_response_over_budget", res.Envelope)
	}
}

// TestResponseByteBudgetFromEnv verifies ESHU_MCP_RESPONSE_BYTE_BUDGET parsing
// and fallback to the 64 KiB default.
func TestResponseByteBudgetFromEnv(t *testing.T) {
	t.Setenv(ResponseByteBudgetEnv, "")
	if got := ResponseByteBudgetFromEnv("", nil); got != 64*1024 {
		t.Errorf("empty value = %d, want 65536", got)
	}
	if got := DefaultOptions().ResponseByteBudget; got != 64*1024 {
		t.Errorf("unset DefaultOptions().ResponseByteBudget = %d, want 65536", got)
	}
	t.Setenv(ResponseByteBudgetEnv, "131072")
	if got := ResponseByteBudgetFromEnv("131072", nil); got != 131072 {
		t.Errorf("131072 value = %d, want 131072", got)
	}
	if got := DefaultOptions().ResponseByteBudget; got != 131072 {
		t.Errorf("DefaultOptions().ResponseByteBudget = %d, want 131072", got)
	}
	for _, bad := range []string{"0", "-10", "not-a-number"} {
		t.Setenv(ResponseByteBudgetEnv, bad)
		if got := ResponseByteBudgetFromEnv(bad, nil); got != 64*1024 {
			t.Errorf("invalid value %q = %d, want fallback 65536", bad, got)
		}
	}
}
