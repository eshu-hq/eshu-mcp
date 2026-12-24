// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestBudgetPagingFailClosedGuards(t *testing.T) {
	t.Parallel()

	t.Run("search_file_content_ordered_without_partial_or_group_by_pages_normally", func(t *testing.T) {
		t.Parallel()
		rows := textRows("o", 6, 1500)
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"order":     "ordered",
			"offset":    float64(0),
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "search_file_content", 4000, nil)
		if paged.IsError {
			t.Fatalf("search_file_content(ordered) = %+v, want budget page", paged.Envelope)
		}
		page := mustMap(t, paged.Envelope.Data, "data")
		kept := mustSlice(t, page["results"], "results")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
	})

	t.Run("search_file_content_unordered_fails_closed", func(t *testing.T) {
		t.Parallel()
		rows := textRows("u", 6, 1500)
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"order":     "unordered",
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "search_file_content", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("search_file_content(unordered) = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("search_file_content_partial_fails_closed", func(t *testing.T) {
		t.Parallel()
		rows := textRows("p", 6, 1500)
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"partial":   map[string]any{"cursor": map[string]any{"offset": float64(5)}},
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "search_file_content", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("search_file_content(partial) = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("search_entity_content_unordered_fails_closed", func(t *testing.T) {
		t.Parallel()
		rows := textRows("eu", 6, 1500)
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"order":     "unordered",
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "search_entity_content", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("search_entity_content(unordered) = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("search_entity_content_unordered_arg_fails_closed_even_without_data_order", func(t *testing.T) {
		t.Parallel()
		rows := textRows("eua", 6, 1500)
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{
			Value:       env,
			Envelope:    env,
			Shape:       resultshape.Structured,
			callShaping: callShaping{Args: map[string]any{"pattern": "needle", "order": "unordered"}},
		}

		replaced := applyResponseBudget(full, "search_entity_content", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("search_entity_content(args order=unordered) = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("search_entity_content_partial_fails_closed_without_rank_walk", func(t *testing.T) {
		t.Parallel()
		rows := textRows("ep", 6, 1500)
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"partial":   map[string]any{"cursor": map[string]any{"offset": float64(5)}},
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "search_entity_content", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("search_entity_content(partial) = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("search_entity_content_partial_still_pages_in_rank_walk_mode", func(t *testing.T) {
		t.Parallel()
		ids := []string{"e1", "e2", "e3", "e4", "e5"}
		rows := make([]any, 0, len(ids))
		for _, id := range ids {
			rows = append(rows, map[string]any{"entity_id": id, "text": strings.Repeat("w", 2000)})
		}
		const mintedCursor = "rc1.AQEBAAUAAAAAAAAAAAAAAAAAAAAA-GI23p67wfMTRYhNBGQ99yhw8rAbyiR6"
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"partial":   map[string]any{"cursor": map[string]any{"offset": float64(5)}},
			"rank_walk": map[string]any{"page_cursor": mintedCursor},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "search_entity_content", 5000, nil)
		if paged.IsError {
			t.Fatalf("search_entity_content(rank_walk+partial) = %+v, want rank_walk budget page", paged.Envelope)
		}
	})

	t.Run("search_file_content_group_by_fails_closed", func(t *testing.T) {
		t.Parallel()
		rows := textRows("g", 6, 1500)
		data := map[string]any{
			"results":   rows,
			"count":     float64(len(rows)),
			"group_by":  "repo_id",
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "search_file_content", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("search_file_content(group_by) = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("pagination_mode_none_fails_closed_even_on_known_tool", func(t *testing.T) {
		t.Parallel()
		rows := textRows("n", 6, 1500)
		data := map[string]any{
			"findings": rows,
			"count":    float64(len(rows)),
			"pagination": map[string]any{
				"mode":     "none",
				"returned": float64(len(rows)),
				"has_more": false,
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "list_security_findings", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("pagination.mode=none = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("single_row_primary_slice_never_falls_through_to_secondary_slice", func(t *testing.T) {
		t.Parallel()
		secondary := []any{
			map[string]any{"id": "e1", "text": strings.Repeat("e", 1500)},
			map[string]any{"id": "e2", "text": strings.Repeat("e", 1500)},
			map[string]any{"id": "e3", "text": strings.Repeat("e", 1500)},
		}
		data := map[string]any{
			"findings":  []any{map[string]any{"finding_id": "f-1", "blob": strings.Repeat("x", 2500)}},
			"evidence":  secondary,
			"count":     float64(1),
			"offset":    float64(0),
			"truncated": false,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		// Budget 5000 fits findings(2500)+1 evidence(1500), so falling through to
		// evidence would wrongly produce a trimmed page instead of failing closed.
		replaced := applyResponseBudget(full, "list_security_findings", 5000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("single-row primary with secondary slice = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
		if len(secondary) != 3 {
			t.Errorf("secondary slice mutated: len = %d, want 3", len(secondary))
		}
	})

	t.Run("generic_pagination_tool_never_falls_through_to_secondary_slice", func(t *testing.T) {
		t.Parallel()
		paths := []any{
			map[string]any{"path": "a.go", "snippet": strings.Repeat("p", 1500)},
			map[string]any{"path": "b.go", "snippet": strings.Repeat("p", 1500)},
			map[string]any{"path": "c.go", "snippet": strings.Repeat("p", 1500)},
		}
		data := map[string]any{
			"items": []any{map[string]any{"id": "item-1", "blob": strings.Repeat("x", 2500)}},
			"paths": paths,
			"pagination": map[string]any{
				"mode":      "offset",
				"returned":  float64(1),
				"limit":     float64(1),
				"has_more":  true,
				"next_args": map[string]any{"offset": float64(1)},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		// Budget 5000 fits items(2500)+1 path(1500), so falling through to paths
		// would wrongly produce a trimmed page instead of failing closed.
		replaced := applyResponseBudget(full, "list_custom_ordered_items", 5000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("generic pagination single-row primary with secondary slice = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
		if len(paths) != 3 {
			t.Errorf("secondary paths slice mutated: len = %d, want 3", len(paths))
		}
	})

	t.Run("generic_pagination_tool_tied_slice_lengths_fail_closed", func(t *testing.T) {
		t.Parallel()
		items := textRows("i", 3, 1500)
		paths := textRows("p", 3, 1500)
		data := map[string]any{
			"items": items,
			"paths": paths,
			"pagination": map[string]any{
				"mode":      "offset",
				"returned":  float64(3),
				"limit":     float64(3),
				"has_more":  true,
				"next_args": map[string]any{"offset": float64(3)},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		// Budget 7500 fits 1 item(1500)+3 paths(4500), so picking either tied slice
		// would wrongly produce a trimmed page instead of failing closed.
		replaced := applyResponseBudget(full, "list_custom_ordered_items", 7500, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("tied slice lengths = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("generic_pagination_tool_without_expected_count_pages_sole_map_slice", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"items": textRows("s", 6, 1500),
			"paths": []any{"a.go", "b.go", "c.go"},
			"pagination": map[string]any{
				"mode":      "offset",
				"limit":     float64(6),
				"has_more":  true,
				"next_args": map[string]any{"offset": float64(6)},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "list_collectors", 4500, nil)
		if paged.IsError {
			t.Fatalf("sole map slice without expectedCount = %+v, want budget page", paged.Envelope)
		}
		page := mustMap(t, paged.Envelope.Data, "data")
		kept := mustSlice(t, page["items"], "items")
		if len(kept) < 1 || len(kept) >= 6 {
			t.Fatalf("kept = %d, want proper prefix of 6", len(kept))
		}
	})

	t.Run("generic_pagination_tool_without_expected_count_and_two_slices_fails_closed", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"items": textRows("a", 3, 1500),
			"paths": textRows("b", 4, 1500),
			"pagination": map[string]any{
				"mode":      "offset",
				"limit":     float64(3),
				"has_more":  true,
				"next_args": map[string]any{"offset": float64(3)},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "list_custom_ordered_items", 9000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("two map slices without expectedCount = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})
}

func TestBudgetPagingWireContractAlignment(t *testing.T) {
	t.Parallel()

	t.Run("terraform_and_aws_drift_use_drift_findings_and_findings_count", func(t *testing.T) {
		t.Parallel()
		for _, tool := range []string{"list_terraform_config_state_drift_findings", "list_aws_runtime_drift_findings"} {
			rows := make([]any, 0, 6)
			for i := 0; i < 6; i++ {
				rows = append(rows, map[string]any{"id": fmt.Sprintf("d-%d", i), "blob": strings.Repeat("d", 1500)})
			}
			data := map[string]any{
				"drift_findings": rows,
				"findings_count": float64(len(rows)),
				"offset":         float64(0),
				"truncated":      false,
			}
			env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
			full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

			paged := applyResponseBudget(full, tool, 4500, nil)
			if paged.IsError {
				t.Fatalf("%s: got error %+v, want budget page", tool, paged.Envelope)
			}
			page := mustMap(t, paged.Envelope.Data, tool+" data")
			kept := mustSlice(t, page["drift_findings"], tool+" drift_findings")
			if len(kept) < 1 || len(kept) >= len(rows) {
				t.Fatalf("%s: kept = %d, want proper prefix of %d", tool, len(kept), len(rows))
			}
			if intVal(page, "findings_count") != len(kept) {
				t.Errorf("%s: findings_count = %v, want %d", tool, page["findings_count"], len(kept))
			}
			if _, injected := page["count"]; injected {
				t.Errorf("%s: unexpectedly injected non-contract count key", tool)
			}
		}
	})

	t.Run("list_repositories_by_language_syncs_repository_count_and_respects_maxOffset", func(t *testing.T) {
		t.Parallel()
		rows := make([]any, 0, 6)
		for i := 0; i < 6; i++ {
			rows = append(rows, map[string]any{"id": fmt.Sprintf("r-%d", i), "blob": strings.Repeat("r", 1500)})
		}
		data := map[string]any{
			"repositories":     rows,
			"repository_count": float64(len(rows)),
			"offset":           float64(10000),
			"truncated":        false,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "list_repositories_by_language", 4500, nil)
		if paged.IsError {
			t.Fatalf("got error %+v, want budget page", paged.Envelope)
		}
		page := mustMap(t, paged.Envelope.Data, "data")
		kept := mustSlice(t, page["repositories"], "repositories")
		if intVal(page, "repository_count") != len(kept) {
			t.Errorf("repository_count = %v, want %d", page["repository_count"], len(kept))
		}
		if _, injected := page["count"]; injected {
			t.Errorf("unexpectedly injected non-contract count key")
		}
		if _, hasNext := page["next_offset"]; hasNext {
			t.Errorf("next_offset emitted past maxOffset 10000: %v", page["next_offset"])
		}
	})

	t.Run("maxOffset_caps_enforced_from_schema_maximum", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			tool      string
			arrayKey  string
			args      map[string]any
			maxOffset int
		}{
			{"list_indexed_repositories", "repositories", nil, 10000},
			{"list_repositories_by_language", "repositories", map[string]any{"language": "go"}, 10000},
			{"count_security_findings", "buckets", nil, 10000},
		}
		for _, tc := range cases {
			rows := make([]any, 0, 6)
			for i := 0; i < 6; i++ {
				rows = append(rows, map[string]any{"id": fmt.Sprintf("x-%d", i), "blob": strings.Repeat("x", 1500)})
			}
			data := map[string]any{
				tc.arrayKey: rows,
				"count":     float64(len(rows)),
				"offset":    float64(tc.maxOffset),
				"truncated": false,
			}
			env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
			full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured, callShaping: callShaping{Args: tc.args}}

			paged := applyResponseBudget(full, tc.tool, 4500, nil)
			if paged.IsError {
				t.Fatalf("%s: got error %+v, want budget page", tc.tool, paged.Envelope)
			}
			page := mustMap(t, paged.Envelope.Data, tc.tool+" data")
			if _, hasNext := page["next_offset"]; hasNext {
				t.Errorf("%s: emitted next_offset past maxOffset %d: %v", tc.tool, tc.maxOffset, page["next_offset"])
			}
		}
	})
}
