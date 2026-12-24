// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestRawOverBudgetAdaptiveLimitHalving(t *testing.T) {
	t.Parallel()

	t.Run("list_security_findings_halves_200_to_100_to_50_and_succeeds", func(t *testing.T) {
		t.Parallel()

		var seenLimits []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limitVal, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil {
				t.Errorf("parse limit %q: %v", r.URL.Query().Get("limit"), err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			seenLimits = append(seenLimits, limitVal)
			if r.URL.Query().Get("source_service") != "inspector2" {
				t.Errorf("source_service = %q, want inspector2", r.URL.Query().Get("source_service"))
			}

			// Each finding row is ~3.2 KiB, so limit=200 (~640 KiB) and limit=100
			// (~320 KiB) exceed the 256 KiB wire read cap, while limit=50 (~165 KiB)
			// fits cleanly under 256 KiB.
			rows := make([]any, 0, limitVal)
			for i := 0; i < limitVal; i++ {
				rows = append(rows, map[string]any{
					"uid":            fmt.Sprintf("csf:%04d", i),
					"source_service": "inspector2",
					"details":        strings.Repeat("x", 3200),
				})
			}
			env := &ResponseEnvelope{
				Data: map[string]any{
					"findings":    rows,
					"count":       limitVal,
					"limit":       limitVal,
					"offset":      0,
					"truncated":   true,
					"next_offset": limitVal,
					"pagination": map[string]any{
						"mode":                  "offset",
						"returned":              limitVal,
						"limit":                 limitVal,
						"total_count":           31643,
						"total_count_accuracy":  "exact",
						"total_pages":           ceilDiv(31643, limitVal),
						"current_page":          1,
						"has_more":              true,
						"next_args":             map[string]any{"offset": limitVal},
						"suggested_rollup_tool": "count_security_findings",
					},
				},
				Truth: freshTruth(),
			}
			w.Header().Set("Content-Type", "application/json")
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		var logBuf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
		client := testClient(t, srv.URL)
		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)

		res, err := Dispatch(ctx, client, "list_security_findings", map[string]any{
			"source_service": "inspector2",
			"limit":          float64(200),
		}, "Bearer [REDACTED]", logger, DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v, want nil after adaptive limit halving", err)
		}
		if res == nil || res.IsError {
			t.Fatalf("Dispatch() result = %+v, want non-error paged result", res)
		}

		wantLimits := []int{200, 100, 50}
		if len(seenLimits) != len(wantLimits) {
			t.Fatalf("core saw limits %v, want %v", seenLimits, wantLimits)
		}
		for i, want := range wantLimits {
			if seenLimits[i] != want {
				t.Errorf("seenLimits[%d] = %d, want %d (all=%v)", i, seenLimits[i], want, seenLimits)
			}
		}

		if gotBytes := renderedSizeFor(t, "list_security_findings", res); gotBytes > DefaultOptions().ResponseByteBudget {
			t.Errorf("rendered bytes = %d > budget %d", gotBytes, DefaultOptions().ResponseByteBudget)
		}
		page := mustMap(t, res.Envelope.Data, "paged data")
		kept := mustSlice(t, page["findings"], "findings")
		if len(kept) == 0 || len(kept) > 50 {
			t.Errorf("kept rows = %d, want 1..50", len(kept))
		}
		pag := mustMap(t, page["pagination"], "pagination")
		if pag["budget_trimmed"] != true {
			t.Errorf("pagination.budget_trimmed = %v, want true", pag["budget_trimmed"])
		}
		if res.Envelope.Truth == nil || len(res.Envelope.Truth.Omissions) == 0 {
			t.Fatalf("truth.omissions = %+v, want response_byte_budget omission", res.Envelope.Truth)
		}
		foundOmission := false
		for _, om := range res.Envelope.Truth.Omissions {
			if strings.Contains(om.Detail, budgetPageReason) && strings.Contains(om.Detail, "200") && strings.Contains(om.Detail, "50") {
				foundOmission = true
			}
		}
		if !foundOmission {
			t.Errorf("truth.omissions = %+v, want response_byte_budget noting 200 -> 50", res.Envelope.Truth.Omissions)
		}
		if !strings.Contains(logBuf.String(), "mcp tool response raw-budget limit retry") {
			t.Errorf("logs = %q, want raw-budget limit retry log", logBuf.String())
		}

		rendered := RenderToolResult("list_security_findings", res)
		summary := rendered.Content[0].Text
		for _, want := range []string{"of 31,643 result(s)", "budget-trimmed", "count_security_findings"} {
			if !strings.Contains(summary, want) {
				t.Errorf("summary = %q, want %q", summary, want)
			}
		}
	})

	t.Run("single_row_over_budget_at_limit_1_returns_ErrOverBudget", func(t *testing.T) {
		t.Parallel()

		var seenLimits []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limitVal, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil {
				t.Errorf("parse limit %q: %v", r.URL.Query().Get("limit"), err)
			}
			seenLimits = append(seenLimits, limitVal)
			w.Header().Set("Content-Type", "application/json")
			if _, werr := w.Write([]byte(`{"data":{"findings":[{"uid":"` + strings.Repeat("x", readcontract.DefaultResponseByteBudget+1) + `"}]},"truth":null,"error":null}`)); werr != nil {
				t.Errorf("write body: %v", werr)
			}
		}))
		t.Cleanup(srv.Close)

		client := testClient(t, srv.URL)
		res, err := Dispatch(context.Background(), client, "list_security_findings", map[string]any{
			"limit": float64(4),
		}, "", nil, DefaultOptions())
		if res != nil || !errors.Is(err, readcontract.ErrOverBudget) {
			t.Fatalf("Dispatch() = (%v, %v), want ErrOverBudget", res, err)
		}
		wantLimits := []int{4, 2, 1}
		if len(seenLimits) != len(wantLimits) {
			t.Fatalf("seenLimits = %v, want %v", seenLimits, wantLimits)
		}
		for i, want := range wantLimits {
			if seenLimits[i] != want {
				t.Errorf("seenLimits[%d] = %d, want %d", i, seenLimits[i], want)
			}
		}
	})

	t.Run("non_list_tool_and_unordered_search_file_content_do_not_retry", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			tool string
			args map[string]any
		}{
			{
				name: "non_list_tool",
				tool: "get_repo_summary",
				args: map[string]any{"repo_id": "repo-1"},
			},
			{
				name: "search_file_content_unordered",
				tool: "search_file_content",
				args: map[string]any{"pattern": "needle", "order": "unordered", "limit": float64(50)},
			},
			{
				name: "search_file_content_group_by",
				tool: "search_file_content",
				args: map[string]any{"pattern": "needle", "group_by": "repo_id", "limit": float64(50)},
			},
			{
				name: "search_entity_content_unordered",
				tool: "search_entity_content",
				args: map[string]any{"pattern": "needle", "order": "unordered", "limit": float64(50)},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				var calls atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					w.Header().Set("Content-Type", "application/json")
					if _, werr := w.Write([]byte(strings.Repeat("x", readcontract.DefaultResponseByteBudget+1))); werr != nil {
						t.Errorf("write body: %v", werr)
					}
				}))
				t.Cleanup(srv.Close)

				client := testClient(t, srv.URL)
				res, err := Dispatch(context.Background(), client, tc.tool, tc.args, "", nil, DefaultOptions())
				if res != nil || !errors.Is(err, readcontract.ErrOverBudget) {
					t.Fatalf("Dispatch(%s) = (%v, %v), want ErrOverBudget", tc.tool, res, err)
				}
				if got := calls.Load(); got != 1 {
					t.Errorf("Dispatch(%s) made %d HTTP calls, want 1 (no retry)", tc.tool, got)
				}
			})
		}
	})

	t.Run("omitted_limit_uses_schema_default_and_limit_1_does_not_retry", func(t *testing.T) {
		t.Parallel()

		// Omitted limit on list_security_findings starts from schema default 50 -> 25.
		var seenLimits []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lim := r.URL.Query().Get("limit")
			seenLimits = append(seenLimits, lim)
			if lim == "" {
				w.Header().Set("Content-Type", "application/json")
				if _, werr := w.Write([]byte(strings.Repeat("x", readcontract.DefaultResponseByteBudget+1))); werr != nil {
					t.Errorf("write oversized body: %v", werr)
				}
				return
			}
			env := &ResponseEnvelope{
				Data: map[string]any{
					"findings": []any{map[string]any{"uid": "csf:1"}},
					"count":    1,
					"limit":    25,
					"offset":   0,
					"pagination": map[string]any{
						"mode":                 "offset",
						"returned":             1,
						"limit":                25,
						"total_count":          100,
						"total_count_accuracy": "exact",
						"has_more":             true,
						"next_args":            map[string]any{"offset": 1},
					},
				},
				Truth: freshTruth(),
			}
			w.Header().Set("Content-Type", "application/json")
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		client := testClient(t, srv.URL)
		res, err := Dispatch(context.Background(), client, "list_security_findings", map[string]any{}, "", nil, DefaultOptions())
		if err != nil || res == nil || res.IsError {
			t.Fatalf("Dispatch(omitted limit) = (%+v, %v), want retried success", res, err)
		}
		if len(seenLimits) != 2 || seenLimits[0] != "" || seenLimits[1] != "25" {
			t.Errorf("seenLimits = %v, want [\"\" \"25\"]", seenLimits)
		}

		// Explicit limit=1 cannot halve further -> 1 HTTP call, ErrOverBudget.
		var calls atomic.Int32
		srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if _, werr := w.Write([]byte(strings.Repeat("x", readcontract.DefaultResponseByteBudget+1))); werr != nil {
				t.Errorf("write body: %v", werr)
			}
		}))
		t.Cleanup(srv1.Close)

		client1 := testClient(t, srv1.URL)
		res1, err1 := Dispatch(context.Background(), client1, "list_security_findings", map[string]any{"limit": 1}, "", nil, DefaultOptions())
		if res1 != nil || !errors.Is(err1, readcontract.ErrOverBudget) {
			t.Fatalf("Dispatch(limit=1) = (%v, %v), want ErrOverBudget", res1, err1)
		}
		if got := calls.Load(); got != 1 {
			t.Errorf("Dispatch(limit=1) made %d calls, want 1", got)
		}
	})

	t.Run("halves_all_the_way_from_max_limit_200_down_to_1", func(t *testing.T) {
		t.Parallel()

		var seenLimits []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limitVal, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil {
				t.Errorf("parse limit %q: %v", r.URL.Query().Get("limit"), err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			seenLimits = append(seenLimits, limitVal)
			w.Header().Set("Content-Type", "application/json")
			if limitVal > 1 {
				if _, werr := w.Write([]byte(strings.Repeat("x", readcontract.DefaultResponseByteBudget+1))); werr != nil {
					t.Errorf("write oversized body: %v", werr)
				}
				return
			}
			env := &ResponseEnvelope{
				Data: map[string]any{
					"findings": []any{map[string]any{"uid": "csf:0000", "details": strings.Repeat("y", 1024)}},
					"count":    1,
					"limit":    1,
					"offset":   0,
					"pagination": map[string]any{
						"mode":                 "offset",
						"returned":             1,
						"limit":                1,
						"total_count":          200,
						"total_count_accuracy": "exact",
						"total_pages":          200,
						"current_page":         1,
						"has_more":             true,
						"next_args":            map[string]any{"offset": 1},
					},
				},
				Truth: freshTruth(),
			}
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		client := testClient(t, srv.URL)
		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := Dispatch(ctx, client, "list_security_findings", map[string]any{"limit": float64(200)}, "", nil, DefaultOptions())
		if err != nil || res == nil || res.IsError {
			t.Fatalf("Dispatch(limit=200->1) = (%+v, %v), want retried success at limit=1", res, err)
		}
		wantLimits := []int{200, 100, 50, 25, 12, 6, 3, 1}
		if len(seenLimits) != len(wantLimits) {
			t.Fatalf("seenLimits = %v, want %v", seenLimits, wantLimits)
		}
		for i, want := range wantLimits {
			if seenLimits[i] != want {
				t.Errorf("seenLimits[%d] = %d, want %d (all=%v)", i, seenLimits[i], want, seenLimits)
			}
		}
		page := mustMap(t, res.Envelope.Data, "paged data")
		pag := mustMap(t, page["pagination"], "pagination")
		if pag["budget_trimmed"] != true {
			t.Errorf("pagination.budget_trimmed = %v, want true", pag["budget_trimmed"])
		}
	})

	t.Run("list_cloud_resources_halves_limit_on_raw_over_budget_and_preserves_keyset", func(t *testing.T) {
		t.Parallel()

		var seenLimits []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limitVal, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil {
				t.Errorf("parse limit %q: %v", r.URL.Query().Get("limit"), err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			seenLimits = append(seenLimits, limitVal)
			w.Header().Set("Content-Type", "application/json")
			if limitVal > 25 {
				if _, werr := w.Write([]byte(strings.Repeat("x", readcontract.DefaultResponseByteBudget+1))); werr != nil {
					t.Errorf("write oversized body: %v", werr)
				}
				return
			}
			rows := make([]any, 0, limitVal)
			for i := 0; i < limitVal; i++ {
				rows = append(rows, map[string]any{
					"id":            fmt.Sprintf("arn:aws:lambda:us-east-1:123456789012:function:fn-%03d", i),
					"resource_type": "aws_lambda_function",
					"name":          fmt.Sprintf("fn-%03d", i),
				})
			}
			env := &ResponseEnvelope{
				Data: map[string]any{
					"resources": rows,
					"count":     limitVal,
					"limit":     limitVal,
					"truncated": true,
					"next_cursor": map[string]any{
						"after_resource_type": "aws_lambda_function",
						"after_id":            fmt.Sprintf("arn:aws:lambda:us-east-1:123456789012:function:fn-%03d", limitVal-1),
					},
					"pagination": map[string]any{
						"mode":     "keyset",
						"returned": limitVal,
						"limit":    limitVal,
						"has_more": true,
					},
				},
				Truth: freshTruth(),
			}
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		client := testClient(t, srv.URL)
		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := Dispatch(ctx, client, "list_cloud_resources", map[string]any{"limit": float64(100)}, "", nil, DefaultOptions())
		if err != nil || res == nil || res.IsError {
			t.Fatalf("Dispatch(list_cloud_resources) = (%+v, %v), want retried keyset page", res, err)
		}
		wantLimits := []int{100, 50, 25}
		if len(seenLimits) != len(wantLimits) {
			t.Fatalf("seenLimits = %v, want %v", seenLimits, wantLimits)
		}
		for i, want := range wantLimits {
			if seenLimits[i] != want {
				t.Errorf("seenLimits[%d] = %d, want %d", i, seenLimits[i], want)
			}
		}
		page := mustMap(t, res.Envelope.Data, "paged data")
		pag := mustMap(t, page["pagination"], "pagination")
		if pag["budget_trimmed"] != true {
			t.Errorf("pagination.budget_trimmed = %v, want true", pag["budget_trimmed"])
		}
	})
}
