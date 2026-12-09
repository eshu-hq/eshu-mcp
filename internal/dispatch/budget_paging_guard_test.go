// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/resultshape"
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
			"partial":   map[string]any{"next_cursor": "part-1"},
			"truncated": true,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "search_file_content", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("search_file_content(partial) = %+v, want mcp_response_over_budget", replaced.Envelope)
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
			"findings":  []any{map[string]any{"finding_id": "f-1", "blob": strings.Repeat("x", 1500)}},
			"evidence":  secondary,
			"count":     float64(1),
			"offset":    float64(0),
			"truncated": false,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "list_security_findings", 4000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("single-row primary with secondary slice = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
		if len(secondary) != 3 {
			t.Errorf("secondary slice mutated: len = %d, want 3", len(secondary))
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

	t.Run("maxOffset_caps_enforced_for_indexed_repos_security_and_toxic", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			tool      string
			arrayKey  string
			maxOffset int
		}{
			{"list_indexed_repositories", "repositories", 10000},
			{"list_security_findings", "findings", 100000},
			{"list_toxic_exposure_combinations", "findings", 100000},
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
			full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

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
