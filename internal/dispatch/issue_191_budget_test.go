// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// TestIssue191RepoContextHandlesRecoveryHintAndLowerBound proves that when
// get_repo_context already uses evidence_detail=handles (explicitly or by MCP
// default), over-budget recovery guidance does not tell callers to pass
// evidence_detail=handles, and raw read-cap errors mark response_bytes as a
// lower bound ("at least 262145 bytes").
func TestIssue191RepoContextHandlesRecoveryHintAndLowerBound(t *testing.T) {
	t.Parallel()

	t.Run("raw_read_cap_with_explicit_handles", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{t: t, status: http.StatusOK, body: strings.Repeat("x", readcontract.DefaultResponseByteBudget+1)}
		srv := httptest.NewServer(http.HandlerFunc(stub.handler))
		t.Cleanup(srv.Close)

		_, err := Dispatch(context.Background(), testClient(t, srv.URL), "get_repo_context", map[string]any{
			"repo_id":         "repo:big",
			"evidence_detail": "handles",
		}, "", nil, DefaultOptions())
		if !errors.Is(err, readcontract.ErrOverBudget) {
			t.Fatalf("Dispatch err = %v, want ErrOverBudget", err)
		}
		rendered := ToolErrorResultForCall(resultshape.Structured, "get_repo_context", err, nil, DefaultOptions().ResponseByteBudget)
		env, ok := rendered.StructuredContent.(*ResponseEnvelope)
		if !ok || env == nil || env.Error == nil {
			t.Fatalf("structuredContent = %#v, want *ResponseEnvelope with error", rendered.StructuredContent)
		}
		if !strings.Contains(env.Error.Message, "at least 262145 bytes") {
			t.Errorf("error message = %q, want lower-bound phrasing 'at least 262145 bytes'", env.Error.Message)
		}
		details := env.Error.Details
		if details["response_bytes_is_lower_bound"] != true {
			t.Errorf("details.response_bytes_is_lower_bound = %#v, want true", details["response_bytes_is_lower_bound"])
		}
		guidance, ok := details["guidance"].(string)
		if !ok {
			t.Fatalf("details.guidance = %#v, want string", details["guidance"])
		}
		if strings.Contains(guidance, "use evidence_detail=handles") {
			t.Errorf("guidance = %q, must not advise passing evidence_detail=handles when already set", guidance)
		}
		hint := mustMap(t, details["recovery_hint"], "recovery_hint")
		actions, ok := hint["actions"].([]string)
		if !ok {
			t.Fatalf("recovery_hint.actions = %#v, want []string", hint["actions"])
		}
		if slices.Contains(actions, "use_evidence_detail_handles") {
			t.Errorf("recovery_hint.actions = %v, must not include use_evidence_detail_handles", actions)
		}
	})

	t.Run("post_read_with_defaulted_handles", func(t *testing.T) {
		t.Parallel()

		body := `{"data":{"summary":"` + strings.Repeat("z", 80*1024) + `"},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`
		stub := &stubCore{t: t, status: http.StatusOK, body: body}
		srv := httptest.NewServer(http.HandlerFunc(stub.handler))
		t.Cleanup(srv.Close)

		res, err := Dispatch(context.Background(), testClient(t, srv.URL), "get_repo_context", map[string]any{
			"repo_id": "repo:big",
		}, "", nil, DefaultOptions())
		if err != nil || !res.IsError || !isOverBudget(res) {
			t.Fatalf("Dispatch = (%+v, %v), want mcp_response_over_budget", res, err)
		}
		guidance, ok := res.Envelope.Error.Details["guidance"].(string)
		if !ok {
			t.Fatalf("details.guidance = %#v, want string", res.Envelope.Error.Details["guidance"])
		}
		if strings.Contains(guidance, "use evidence_detail=handles") {
			t.Errorf("guidance = %q, must not advise passing evidence_detail=handles when MCP defaults to handles", guidance)
		}
		hint := mustMap(t, res.Envelope.Error.Details["recovery_hint"], "recovery_hint")
		actions, ok := hint["actions"].([]string)
		if !ok {
			t.Fatalf("recovery_hint.actions = %#v, want []string", hint["actions"])
		}
		if slices.Contains(actions, "use_evidence_detail_handles") {
			t.Errorf("recovery_hint.actions = %v, must not include use_evidence_detail_handles", actions)
		}
	})

	t.Run("explicit_full_still_recommends_handles", func(t *testing.T) {
		t.Parallel()

		body := `{"data":{"summary":"` + strings.Repeat("z", 80*1024) + `"},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`
		stub := &stubCore{t: t, status: http.StatusOK, body: body}
		srv := httptest.NewServer(http.HandlerFunc(stub.handler))
		t.Cleanup(srv.Close)

		res, err := Dispatch(context.Background(), testClient(t, srv.URL), "get_repo_context", map[string]any{
			"repo_id":         "repo:big",
			"evidence_detail": "full",
		}, "", nil, DefaultOptions())
		if err != nil || !res.IsError || !isOverBudget(res) {
			t.Fatalf("Dispatch = (%+v, %v), want mcp_response_over_budget", res, err)
		}
		guidance, ok := res.Envelope.Error.Details["guidance"].(string)
		if !ok {
			t.Fatalf("details.guidance = %#v, want string", res.Envelope.Error.Details["guidance"])
		}
		if !strings.Contains(guidance, "use evidence_detail=handles") {
			t.Errorf("guidance = %q, want use evidence_detail=handles when caller asked for full", guidance)
		}
	})
}

// TestIssue191DossierTrimForCollectorReadinessAndRepoStats proves both
// get_collector_readiness and get_repository_stats trim oversized slices down
// to <= 64 KiB with honest truncation metadata (even when core returns flat JSON).
func TestIssue191DossierTrimForCollectorReadinessAndRepoStats(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool    string
		args    map[string]any
		payload map[string]any
		section string
	}{
		{
			tool: "get_collector_readiness",
			args: map[string]any{},
			payload: map[string]any{
				"state":    "degraded",
				"families": makeHandleRows("family", 120, 700),
			},
			section: "families",
		},
		{
			tool: "get_repository_stats",
			args: map[string]any{},
			payload: map[string]any{
				"repositories": makeHandleRows("repo", 120, 700),
				"total":        120,
			},
			section: "repositories",
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()

			body, err := json.Marshal(tc.payload)
			if err != nil {
				t.Fatalf("marshal payload: %v", err)
			}
			stub := &stubCore{t: t, status: http.StatusOK, body: string(body)}
			srv := httptest.NewServer(http.HandlerFunc(stub.handler))
			t.Cleanup(srv.Close)

			ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
			res, err := Dispatch(ctx, testClient(t, srv.URL), tc.tool, tc.args, "", nil, DefaultOptions())
			if err != nil {
				t.Fatalf("Dispatch(%s) error = %v", tc.tool, err)
			}
			if res.IsError {
				t.Fatalf("Dispatch(%s) expected trimmed success, got error: %+v", tc.tool, res.Envelope)
			}
			if got := renderedSizeFor(t, tc.tool, res); got > defaultToolResponseByteBudget {
				t.Fatalf("%s rendered bytes = %d > %d", tc.tool, got, defaultToolResponseByteBudget)
			}
			data := mustMap(t, res.Envelope.Data, tc.tool+" data")
			if data["truncated"] != true {
				t.Errorf("%s data.truncated = %v, want true", tc.tool, data["truncated"])
			}
			meta := mustMap(t, data["budget_trimmed"], tc.tool+" data.budget_trimmed")
			if meta["reason"] != budgetPageReason {
				t.Errorf("%s budget_trimmed.reason = %v, want %q", tc.tool, meta["reason"], budgetPageReason)
			}
			kept := mustSlice(t, data[tc.section], tc.section)
			if len(kept) == 0 || len(kept) >= 120 {
				t.Errorf("%s kept %d rows, want proper non-empty prefix < 120", tc.tool, len(kept))
			}
		})
	}
}

// TestIssue191CursorToolsAdaptiveLimitRetry proves search_documentation and
// get_ecosystem_dependency_graph recover from both raw >256 KiB and post-read
// >64 KiB responses by halving limit against core (so core mints valid cursors
// instead of client-side fabrication), and fail closed if limit=1 still overflows.
func TestIssue191CursorToolsAdaptiveLimitRetry(t *testing.T) {
	t.Parallel()

	t.Run("search_documentation_post_read_175k_halves_5_to_2_to_1", func(t *testing.T) {
		t.Parallel()

		var seenLimits []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lim, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil {
				t.Errorf("parse limit %q: %v", r.URL.Query().Get("limit"), err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			seenLimits = append(seenLimits, lim)
			// Each result is ~35 KiB: limit=5 (~175 KiB) passes 256 KiB raw cap
			// but blows 64 KiB budget; limit=2 (~70 KiB) blows 64 KiB; limit=1 fits.
			rows := make([]any, 0, lim)
			for i := range lim {
				rows = append(rows, map[string]any{
					"document_id": fmt.Sprintf("doc-%d", i),
					"title":       fmt.Sprintf("Runbook %d", i),
					"body":        strings.Repeat("b", 35*1024),
				})
			}
			env := &ResponseEnvelope{
				Data: map[string]any{
					"results":     rows,
					"count":       lim,
					"truncated":   true,
					"next_cursor": fmt.Sprintf("cursor-after-%d", lim),
				},
				Truth: freshTruth(),
			}
			w.Header().Set("Content-Type", "application/json")
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := Dispatch(ctx, testClient(t, srv.URL), "search_documentation", map[string]any{
			"q":     "failover",
			"limit": float64(5),
		}, "", slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultOptions())
		if err != nil || res == nil || res.IsError {
			t.Fatalf("Dispatch(search_documentation) = (%+v, %v), want retried success", res, err)
		}
		if !slices.Equal(seenLimits, []int{5, 2, 1}) {
			t.Fatalf("seenLimits = %v, want [5 2 1]", seenLimits)
		}
		if got := renderedSizeFor(t, "search_documentation", res); got > defaultToolResponseByteBudget {
			t.Fatalf("rendered bytes = %d > %d", got, defaultToolResponseByteBudget)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		if data["next_cursor"] != "cursor-after-1" {
			t.Errorf("next_cursor = %v, want core-issued cursor-after-1", data["next_cursor"])
		}
		if data["budget_trimmed"] == nil {
			t.Errorf("expected budget_trimmed metadata when pagination block is absent")
		}
		if res.Envelope.Truth == nil || !res.Envelope.Truth.Truncated || len(res.Envelope.Truth.Omissions) == 0 {
			t.Errorf("truth = %+v, want truncated=true with omission noting limit reduction", res.Envelope.Truth)
		} else if !strings.Contains(res.Envelope.Truth.Omissions[0].Detail, "to fit MCP response byte budget") {
			t.Errorf("truth.omissions[0].Detail = %q, want 'to fit MCP response byte budget'", res.Envelope.Truth.Omissions[0].Detail)
		}
	})

	t.Run("search_documentation_raw_over_budget_halves_5_to_2", func(t *testing.T) {
		t.Parallel()

		var seenLimits []int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lim, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			seenLimits = append(seenLimits, lim)
			w.Header().Set("Content-Type", "application/json")
			if lim > 2 {
				if _, werr := io.WriteString(w, strings.Repeat("x", readcontract.DefaultResponseByteBudget+1)); werr != nil {
					return
				}
				return
			}
			env := &ResponseEnvelope{
				Data: map[string]any{
					"results":     makeHandleRows("doc", lim, 1000),
					"count":       lim,
					"truncated":   true,
					"next_cursor": fmt.Sprintf("cursor-%d", lim),
				},
				Truth: freshTruth(),
			}
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := Dispatch(ctx, testClient(t, srv.URL), "search_documentation", map[string]any{
			"q":     "runbook",
			"limit": float64(5),
		}, "", nil, DefaultOptions())
		if err != nil || res == nil || res.IsError {
			t.Fatalf("Dispatch(search_documentation raw) = (%+v, %v), want retried success", res, err)
		}
		if !slices.Equal(seenLimits, []int{5, 2}) {
			t.Fatalf("seenLimits = %v, want [5 2]", seenLimits)
		}
	})

	t.Run("ecosystem_dependency_graph_default_halves_limit_preserving_flags", func(t *testing.T) {
		t.Parallel()

		var seenLimits []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limStr := r.URL.Query().Get("limit")
			seenLimits = append(seenLimits, limStr)
			if r.URL.Query().Get("include_edges") != "" || r.URL.Query().Get("include_summaries") != "" {
				t.Errorf("retry must not silently mutate include_edges/include_summaries: %s", r.URL.RawQuery)
			}
			lim := 200
			if limStr != "" {
				var err error
				lim, err = strconv.Atoi(limStr)
				if err != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			}
			rows := make([]any, 0, lim)
			for i := range lim {
				rows = append(rows, map[string]any{
					"name":         fmt.Sprintf("repo-%03d", i),
					"dependencies": []any{"shared"},
					"pad":          strings.Repeat("p", 1500),
				})
			}
			env := &ResponseEnvelope{
				Data: map[string]any{
					"scope":        "all",
					"total_repos":  200,
					"repositories": rows,
					"truncated":    lim < 200,
					"has_more":     lim < 200,
					"next_cursor":  fmt.Sprintf("eco-cursor-%d", lim),
				},
				Truth: freshTruth(),
			}
			w.Header().Set("Content-Type", "application/json")
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := Dispatch(ctx, testClient(t, srv.URL), "get_ecosystem_dependency_graph", map[string]any{}, "", nil, DefaultOptions())
		if err != nil || res == nil || res.IsError {
			t.Fatalf("Dispatch(get_ecosystem_dependency_graph) = (%+v, %v), want retried success", res, err)
		}
		if !slices.Equal(seenLimits, []string{"", "100", "50", "25"}) {
			t.Fatalf("seenLimits = %v, want [\"\" \"100\" \"50\" \"25\"]", seenLimits)
		}
		if got := renderedSizeFor(t, "get_ecosystem_dependency_graph", res); got > defaultToolResponseByteBudget {
			t.Fatalf("rendered bytes = %d > %d", got, defaultToolResponseByteBudget)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		if data["next_cursor"] != "eco-cursor-25" {
			t.Errorf("next_cursor = %v, want core-issued eco-cursor-25", data["next_cursor"])
		}
	})

	t.Run("search_documentation_limit_1_still_over_budget_fails_closed", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			env := &ResponseEnvelope{
				Data: map[string]any{
					"results": []any{map[string]any{"body": strings.Repeat("z", 80*1024)}},
					"count":   1,
				},
				Truth: freshTruth(),
			}
			w.Header().Set("Content-Type", "application/json")
			if encErr := json.NewEncoder(w).Encode(env); encErr != nil {
				t.Errorf("encode response: %v", encErr)
			}
		}))
		t.Cleanup(srv.Close)

		ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
		res, err := Dispatch(ctx, testClient(t, srv.URL), "search_documentation", map[string]any{
			"q":     "huge",
			"limit": float64(2),
		}, "", nil, DefaultOptions())
		if err != nil {
			t.Fatalf("unexpected err = %v", err)
		}
		if !res.IsError || !isOverBudget(res) {
			t.Fatalf("expected fail-closed mcp_response_over_budget, got %+v", res.Envelope)
		}
	})
}
