// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/resultshape"
)

func mustMap(t *testing.T, v any, label string) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s = %T, want map[string]any", label, v)
	}
	return m
}

func mustSlice(t *testing.T, v any, label string) []any {
	t.Helper()
	s, ok := v.([]any)
	if !ok {
		t.Fatalf("%s = %T, want []any", label, v)
	}
	return s
}

func renderedSizeFor(t *testing.T, toolName string, result *Result) int {
	t.Helper()
	raw, err := json.Marshal(RenderToolResult(toolName, result))
	if err != nil {
		t.Fatalf("marshal rendered result: %v", err)
	}
	return len(raw)
}

func TestBudgetPagingOffsetListTools(t *testing.T) {
	t.Parallel()

	for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
		t.Run("list_security_findings_nonzero_offset_"+string(mode), func(t *testing.T) {
			t.Parallel()

			rows := make([]any, 0, 10)
			for i := 0; i < 10; i++ {
				rows = append(rows, map[string]any{
					"finding_id": fmt.Sprintf("sec-finding-%02d", i),
					"title":      fmt.Sprintf("Finding %d", i),
					"details":    strings.Repeat("d", 1200),
				})
			}
			origPag := map[string]any{
				"mode":                  "offset",
				"returned":              float64(len(rows)),
				"limit":                 float64(10),
				"total_count":           float64(500),
				"total_count_accuracy":  "exact",
				"total_pages":           float64(50),
				"current_page":          float64(5),
				"has_more":              true,
				"next_args":             map[string]any{"offset": float64(50)},
				"suggested_rollup_tool": "count_security_findings",
			}
			data := map[string]any{
				"findings":   rows,
				"count":      float64(len(rows)),
				"limit":      float64(10),
				"offset":     float64(40),
				"truncated":  true,
				"pagination": origPag,
			}
			env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
			full := &Result{Value: env, Envelope: env, Shape: mode}

			const budget = 6500
			paged := applyResponseBudget(full, "list_security_findings", budget, nil)
			if paged.IsError {
				t.Fatalf("expected budget-trimmed page, got error: %+v", paged.Envelope)
			}
			if gotBytes := renderedSizeFor(t, "list_security_findings", paged); gotBytes > budget {
				t.Fatalf("rendered bytes = %d, exceeds budget %d", gotBytes, budget)
			}

			// Verify copy-on-write: original map and pagination were not mutated.
			if intVal(origPag, "returned") != len(rows) {
				t.Errorf("original pagination mutated: returned = %v", origPag["returned"])
			}

			page := mustMap(t, paged.Envelope.Data, "paged data")
			kept := mustSlice(t, page["findings"], "page findings")
			if len(kept) < 1 || len(kept) >= len(rows) {
				t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
			}
			if intVal(page, "count") != len(kept) {
				t.Errorf("count = %v, want %d", page["count"], len(kept))
			}
			if page["truncated"] != true {
				t.Errorf("truncated = %v, want true", page["truncated"])
			}
			if !paged.Envelope.Truth.Truncated {
				t.Error("truth.truncated = false, want true")
			}

			wantNextOffset := 40 + len(kept)
			if intVal(page, "next_offset") != wantNextOffset {
				t.Errorf("next_offset = %v, want %d", page["next_offset"], wantNextOffset)
			}

			pag := mustMap(t, page["pagination"], "page pagination")
			if intVal(pag, "returned") != len(kept) {
				t.Errorf("pagination.returned = %v, want %d", pag["returned"], len(kept))
			}
			if pag["has_more"] != true || pag["budget_trimmed"] != true {
				t.Errorf("pagination flags = (has_more=%v, budget_trimmed=%v), want (true, true)", pag["has_more"], pag["budget_trimmed"])
			}
			// total_pages must stay consistent with pagination.limit (ceil(500/10)=50)
			// rather than inflating from the trimmed keep count, and offset current_page
			// must be preserved.
			if intVal(pag, "total_pages") != 50 {
				t.Errorf("pagination.total_pages = %v, want 50", pag["total_pages"])
			}
			if intVal(pag, "current_page") != 5 {
				t.Errorf("pagination.current_page = %v, want 5", pag["current_page"])
			}
			nextArgs := mustMap(t, pag["next_args"], "pagination next_args")
			if intVal(nextArgs, "offset") != wantNextOffset {
				t.Errorf("pagination.next_args.offset = %v, want %d", nextArgs["offset"], wantNextOffset)
			}

			rendered := RenderToolResult("list_security_findings", paged)
			summary := rendered.Content[0].Text
			for _, want := range []string{fmt.Sprintf("Returned %d of 500", len(kept)), "budget-trimmed", "count_security_findings"} {
				if !strings.Contains(summary, want) {
					t.Errorf("summary = %q, want %q", summary, want)
				}
			}
		})
	}

	t.Run("find_unmanaged_resources_syncs_findings_count", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"resource_arn": fmt.Sprintf("arn:aws:s3:::bucket-%02d", i),
				"payload":      strings.Repeat("u", 1500),
			})
		}
		data := map[string]any{
			"findings":             rows,
			"findings_count":       float64(len(rows)),
			"total_findings_count": float64(120),
			"limit":                float64(8),
			"offset":               float64(16),
			"truncated":            true,
			"next_offset":          float64(24),
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "find_unmanaged_resources", 6000, nil)
		if paged.IsError {
			t.Fatalf("expected budget page, got error: %+v", paged.Envelope)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["findings"], "page findings")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
		if intVal(page, "findings_count") != len(kept) {
			t.Errorf("findings_count = %v, want %d", page["findings_count"], len(kept))
		}
		if intVal(page, "next_offset") != 16+len(kept) {
			t.Errorf("next_offset = %v, want %d", page["next_offset"], 16+len(kept))
		}
		pag := mustMap(t, page["pagination"], "pagination")
		if intVal(pag, "total_pages") != 15 {
			t.Errorf("pagination.total_pages = %v, want 15 (ceil(120/8))", pag["total_pages"])
		}
		if intVal(pag, "current_page") != 3 {
			t.Errorf("pagination.current_page = %v, want 3 (16/8+1)", pag["current_page"])
		}
		nextArgs := mustMap(t, pag["next_args"], "next_args")
		if intVal(nextArgs, "offset") != 16+len(kept) {
			t.Errorf("pagination.next_args.offset = %v, want %d", nextArgs["offset"], 16+len(kept))
		}
	})

	t.Run("bounded_pages_trim_preserves_total_pages_and_continuation_guidance", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 10)
		for i := 0; i < 10; i++ {
			rows = append(rows, map[string]any{
				"finding_id": fmt.Sprintf("bounded-%02d", i),
				"details":    strings.Repeat("b", 1200),
			})
		}
		data := map[string]any{
			"findings":  rows,
			"count":     float64(len(rows)),
			"limit":     float64(10),
			"offset":    float64(0),
			"truncated": true,
			"pagination": map[string]any{
				"mode":                  "offset",
				"returned":              float64(len(rows)),
				"limit":                 float64(10),
				"total_count":           float64(60),
				"total_count_accuracy":  "exact",
				"total_pages":           float64(6),
				"current_page":          float64(1),
				"has_more":              true,
				"next_args":             map[string]any{"offset": float64(10)},
				"suggested_rollup_tool": "count_security_findings",
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "list_security_findings", 5000, nil)
		if paged.IsError {
			t.Fatalf("expected budget-trimmed page, got error: %+v", paged.Envelope)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["findings"], "findings")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
		pag := mustMap(t, page["pagination"], "pagination")
		if intVal(pag, "total_pages") != 6 {
			t.Errorf("pagination.total_pages = %v, want 6 (ceil(60/10), not inflated by kept=%d)", pag["total_pages"], len(kept))
		}
		if intVal(pag, "current_page") != 1 {
			t.Errorf("pagination.current_page = %v, want 1", pag["current_page"])
		}
		summary := RenderToolResult("list_security_findings", paged).Content[0].Text
		if !strings.Contains(summary, "page 1 of 6") || !strings.Contains(summary, "Pass next_args") {
			t.Errorf("summary = %q, want bounded page 1 of 6 with Pass next_args guidance", summary)
		}
	})

	t.Run("investigate_hardcoded_secrets_syncs_coverage_and_nil_truth", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"rank":    float64(i + 1),
				"excerpt": strings.Repeat("s", 1500),
			})
		}
		origCov := map[string]any{"returned_count": float64(8), "truncated": false}
		data := map[string]any{
			"findings":  rows,
			"count":     float64(len(rows)),
			"limit":     float64(8),
			"offset":    float64(0),
			"truncated": false,
			"coverage":  origCov,
		}
		env := &ResponseEnvelope{Data: data, Truth: nil}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "investigate_hardcoded_secrets", 6000, nil)
		if paged.IsError {
			t.Fatalf("expected budget page, got error: %+v", paged.Envelope)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["findings"], "findings")
		cov := mustMap(t, page["coverage"], "coverage")
		if intVal(cov, "returned_count") != len(kept) || cov["truncated"] != true {
			t.Errorf("coverage = %#v, want returned_count=%d truncated=true", cov, len(kept))
		}
		if intVal(origCov, "returned_count") != 8 {
			t.Errorf("original coverage mutated: %#v", origCov)
		}
	})

	t.Run("dispatch_propagates_request_offset_when_core_omits_offset", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"finding_id": fmt.Sprintf("tox-%02d", i),
				"details":    strings.Repeat("t", 1500),
			})
		}
		rawBody, err := json.Marshal(&ResponseEnvelope{
			Data: map[string]any{
				"findings":  rows,
				"count":     len(rows),
				"limit":     8,
				"truncated": true,
			},
			Truth: freshTruth(),
		})
		if err != nil {
			t.Fatalf("marshal stub envelope: %v", err)
		}
		stub := &stubCore{status: 200, body: string(rawBody)}
		opts := DefaultOptions()
		opts.ResponseByteBudget = 6000
		res, err := dispatchAgainstStub(t, stub, "list_toxic_exposure_combinations", map[string]any{"offset": float64(25), "limit": float64(8)}, "", opts)
		if err != nil {
			t.Fatalf("Dispatch error: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected budget page, got error: %+v", res.Envelope)
		}
		page := mustMap(t, res.Envelope.Data, "paged data")
		kept := mustSlice(t, page["findings"], "findings")
		if got, want := intVal(page, "next_offset"), 25+len(kept); got != want {
			t.Errorf("next_offset = %d, want %d", got, want)
		}
	})

	t.Run("generic_offset_tool_discovered_via_canonical_pagination", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{"id": fmt.Sprintf("item-%d", i), "blob": strings.Repeat("b", 1500)})
		}
		data := map[string]any{
			"items": rows,
			"count": float64(len(rows)),
			"pagination": map[string]any{
				"mode":                 "offset",
				"returned":             float64(len(rows)),
				"limit":                float64(8),
				"total_count":          float64(80),
				"total_count_accuracy": "exact",
				"current_page":         float64(1),
				"has_more":             true,
				"next_args":            map[string]any{"offset": float64(8)},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		paged := applyResponseBudget(full, "list_custom_ordered_items", 6000, nil)
		if paged.IsError {
			t.Fatalf("expected budget page, got error: %+v", paged.Envelope)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["items"], "items")
		pag := mustMap(t, page["pagination"], "pagination")
		if intVal(pag, "current_page") != 1 {
			t.Errorf("current_page = %v, want 1", pag["current_page"])
		}
		nextArgs := mustMap(t, pag["next_args"], "next_args")
		if intVal(nextArgs, "offset") != len(kept) {
			t.Errorf("next_args.offset = %v, want %d", nextArgs["offset"], len(kept))
		}
	})
}

func TestResolveRequestOffsetFallbacks(t *testing.T) {
	t.Parallel()

	if got := resolveRequestOffset(map[string]any{
		"pagination": map[string]any{"next_args": map[string]any{"offset": float64(50)}},
	}, 0, 10); got != 40 {
		t.Errorf("from pagination.next_args = %d, want 40", got)
	}
	if got := resolveRequestOffset(map[string]any{
		"pagination": map[string]any{"current_page": float64(3), "limit": float64(25)},
	}, 0, 10); got != 50 {
		t.Errorf("from current_page/limit = %d, want 50", got)
	}
	if got := resolveRequestOffset(map[string]any{
		"next_offset": float64(30),
	}, 0, 10); got != 20 {
		t.Errorf("from legacy next_offset = %d, want 20", got)
	}
	if got := resolveRequestOffset(map[string]any{}, 0, 10); got != 0 {
		t.Errorf("empty = %d, want 0", got)
	}
}

func TestBudgetPagingSingleRowOverBudgetFallback(t *testing.T) {
	t.Parallel()

	rows := []any{
		map[string]any{"finding_id": "f-1", "payload": strings.Repeat("x", 9000)},
		map[string]any{"finding_id": "f-2", "payload": strings.Repeat("y", 9000)},
	}
	data := map[string]any{
		"findings":  rows,
		"count":     float64(2),
		"offset":    float64(0),
		"truncated": false,
	}
	env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
	full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

	replaced := applyResponseBudget(full, "list_security_findings", 4000, nil)
	if !replaced.IsError || !isOverBudget(replaced) {
		t.Fatalf("oversized first row = %+v, want mcp_response_over_budget", replaced.Envelope)
	}
	guidance, ok := replaced.Envelope.Error.Details["guidance"].(string)
	if !ok || !strings.Contains(guidance, "lower limit") || !strings.Contains(guidance, "count_security_findings") {
		t.Errorf("guidance = %q, want lower limit and count_security_findings guidance", guidance)
	}
	if _, ok := replaced.Envelope.Error.Details["recovery_hint"].(map[string]any); !ok {
		t.Errorf("details.recovery_hint = %#v, want structured recovery_hint map", replaced.Envelope.Error.Details["recovery_hint"])
	}
}

func TestBudgetPagingUnpagedToolNeverSlicesEvenWhenOneRowFits(t *testing.T) {
	t.Parallel()

	rows := textRows("row", 8, 1200)
	env := pagedEnvelope(rows, nil)
	full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

	replaced := applyResponseBudget(full, "get_repo_summary", 4000, nil)
	if !replaced.IsError || !isOverBudget(replaced) {
		t.Fatalf("unpaged tool = %+v, want mcp_response_over_budget", replaced.Envelope)
	}
}
