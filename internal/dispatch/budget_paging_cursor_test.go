// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/resultshape"
)

func TestBudgetPagingKeysetCursorReminting(t *testing.T) {
	t.Parallel()

	t.Run("list_supply_chain_impact_findings", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"finding_id": fmt.Sprintf("impact-%03d", i),
				"evidence":   strings.Repeat("e", 1500),
			})
		}
		data := map[string]any{
			"findings":    rows,
			"count":       float64(len(rows)),
			"limit":       float64(8),
			"truncated":   true,
			"next_cursor": map[string]any{"after_finding_id": "impact-007"},
			"pagination": map[string]any{
				"mode":                 "cursor",
				"returned":             float64(len(rows)),
				"limit":                float64(8),
				"total_count":          float64(8),
				"total_count_accuracy": "lower_bound",
				"has_more":             true,
				"next_args":            map[string]any{"after_finding_id": "impact-007"},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		const budget = 6000
		paged := applyResponseBudget(full, "list_supply_chain_impact_findings", budget, nil)
		if paged.IsError {
			t.Fatalf("expected budget page, got error: %+v", paged.Envelope)
		}
		if gotBytes := renderedSizeFor(t, "list_supply_chain_impact_findings", paged); gotBytes > budget {
			t.Fatalf("rendered bytes = %d > budget %d", gotBytes, budget)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["findings"], "findings")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
		wantID := fmt.Sprintf("impact-%03d", len(kept)-1)

		nextCursor := mustMap(t, page["next_cursor"], "next_cursor")
		if nextCursor["after_finding_id"] != wantID {
			t.Errorf("next_cursor.after_finding_id = %v, want %q", nextCursor["after_finding_id"], wantID)
		}
		if _, hasOffset := page["next_offset"]; hasOffset {
			t.Errorf("cursor tool must not emit next_offset: %v", page["next_offset"])
		}
		pag := mustMap(t, page["pagination"], "pagination")
		if pag["budget_trimmed"] != true {
			t.Errorf("pagination.budget_trimmed = %v, want true", pag["budget_trimmed"])
		}
		nextArgs := mustMap(t, pag["next_args"], "next_args")
		if nextArgs["after_finding_id"] != wantID {
			t.Errorf("pagination.next_args.after_finding_id = %v, want %q", nextArgs["after_finding_id"], wantID)
		}
	})

	t.Run("list_security_alert_reconciliations", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"reconciliation_id": fmt.Sprintf("recon-%03d", i),
				"payload":           strings.Repeat("r", 1500),
			})
		}
		data := map[string]any{
			"reconciliations": rows,
			"count":           float64(len(rows)),
			"limit":           float64(8),
			"truncated":       false,
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		const budget = 6000
		paged := applyResponseBudget(full, "list_security_alert_reconciliations", budget, nil)
		if paged.IsError {
			t.Fatalf("expected budget page, got error: %+v", paged.Envelope)
		}
		if gotBytes := renderedSizeFor(t, "list_security_alert_reconciliations", paged); gotBytes > budget {
			t.Fatalf("rendered bytes = %d > budget %d", gotBytes, budget)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["reconciliations"], "reconciliations")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
		wantID := fmt.Sprintf("recon-%03d", len(kept)-1)
		nextCursor := mustMap(t, page["next_cursor"], "next_cursor")
		if nextCursor["after_reconciliation_id"] != wantID {
			t.Errorf("next_cursor.after_reconciliation_id = %v, want %q", nextCursor["after_reconciliation_id"], wantID)
		}
		pag := mustMap(t, page["pagination"], "pagination")
		if pag["budget_trimmed"] != true {
			t.Errorf("pagination.budget_trimmed = %v, want true", pag["budget_trimmed"])
		}
		nextArgs := mustMap(t, pag["next_args"], "next_args")
		if nextArgs["after_reconciliation_id"] != wantID {
			t.Errorf("pagination.next_args.after_reconciliation_id = %v, want %q", nextArgs["after_reconciliation_id"], wantID)
		}
	})

	t.Run("list_cloud_resources_composite_cursor", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"resource_type": fmt.Sprintf("aws_type_%02d", i),
				"id":            fmt.Sprintf("res-%03d", i),
				"attributes":    map[string]any{"blob": strings.Repeat("c", 1500)},
			})
		}
		data := map[string]any{
			"resources": rows,
			"count":     float64(len(rows)),
			"limit":     float64(8),
			"truncated": true,
			"next_cursor": map[string]any{
				"after_resource_type": "aws_type_07",
				"after_id":            "res-007",
			},
			"pagination": map[string]any{
				"mode":                 "cursor",
				"returned":             float64(len(rows)),
				"limit":                float64(8),
				"total_count":          float64(40),
				"total_count_accuracy": "exact",
				"total_pages":          float64(5),
				"current_page":         float64(1),
				"has_more":             true,
				"next_args": map[string]any{
					"after_resource_type": "aws_type_07",
					"after_id":            "res-007",
				},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		const budget = 6000
		paged := applyResponseBudget(full, "list_cloud_resources", budget, nil)
		if paged.IsError {
			t.Fatalf("expected budget page, got error: %+v", paged.Envelope)
		}
		if gotBytes := renderedSizeFor(t, "list_cloud_resources", paged); gotBytes > budget {
			t.Fatalf("rendered bytes = %d > budget %d", gotBytes, budget)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["resources"], "resources")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
		wantType := fmt.Sprintf("aws_type_%02d", len(kept)-1)
		wantID := fmt.Sprintf("res-%03d", len(kept)-1)

		nextCursor := mustMap(t, page["next_cursor"], "next_cursor")
		if nextCursor["after_resource_type"] != wantType || nextCursor["after_id"] != wantID {
			t.Errorf("next_cursor = %#v, want (%q, %q)", nextCursor, wantType, wantID)
		}
		pag := mustMap(t, page["pagination"], "pagination")
		if pag["budget_trimmed"] != true {
			t.Errorf("pagination.budget_trimmed = %v, want true", pag["budget_trimmed"])
		}
		nextArgs := mustMap(t, pag["next_args"], "next_args")
		if nextArgs["after_resource_type"] != wantType || nextArgs["after_id"] != wantID {
			t.Errorf("pagination.next_args = %#v, want (%q, %q)", nextArgs, wantType, wantID)
		}
		if intVal(pag, "current_page") != 1 {
			t.Errorf("current_page = %v, want 1 on trimmed page 1", pag["current_page"])
		}
	})

	t.Run("generic_cursor_tool_derived_from_pagination_next_args", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"order_index": float64(i),
				"pattern":     fmt.Sprintf("dir-%02d/*", i),
				"payload":     strings.Repeat("g", 1500),
			})
		}
		data := map[string]any{
			"ownership": rows,
			"count":     float64(len(rows)),
			"truncated": true,
			"pagination": map[string]any{
				"mode":                 "cursor",
				"returned":             float64(len(rows)),
				"limit":                float64(8),
				"total_count":          float64(8),
				"total_count_accuracy": "lower_bound",
				"has_more":             true,
				"next_args": map[string]any{
					"after_order_index": float64(7),
					"after_pattern":     "dir-07/*",
				},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		const budget = 6000
		paged := applyResponseBudget(full, "list_codeowners_ownership", budget, nil)
		if paged.IsError {
			t.Fatalf("expected budget page, got error: %+v", paged.Envelope)
		}
		if gotBytes := renderedSizeFor(t, "list_codeowners_ownership", paged); gotBytes > budget {
			t.Fatalf("rendered bytes = %d > budget %d", gotBytes, budget)
		}
		page := mustMap(t, paged.Envelope.Data, "paged data")
		kept := mustSlice(t, page["ownership"], "ownership")
		if len(kept) < 1 || len(kept) >= len(rows) {
			t.Fatalf("kept = %d, want proper prefix of %d", len(kept), len(rows))
		}
		wantIdx := float64(len(kept) - 1)
		wantPattern := fmt.Sprintf("dir-%02d/*", len(kept)-1)
		nextCursor := mustMap(t, page["next_cursor"], "next_cursor")
		if nextCursor["after_order_index"] != wantIdx || nextCursor["after_pattern"] != wantPattern {
			t.Errorf("next_cursor = %#v, want (%v, %q)", nextCursor, wantIdx, wantPattern)
		}
		pag := mustMap(t, page["pagination"], "pagination")
		if pag["budget_trimmed"] != true {
			t.Errorf("pagination.budget_trimmed = %v, want true", pag["budget_trimmed"])
		}
	})

	t.Run("opaque_cursor_cannot_remint_falls_back_to_over_budget", func(t *testing.T) {
		t.Parallel()

		rows := make([]any, 0, 8)
		for i := 0; i < 8; i++ {
			rows = append(rows, map[string]any{
				"record_name": fmt.Sprintf("host-%02d.example.com", i),
				"payload":     strings.Repeat("o", 1500),
			})
		}
		data := map[string]any{
			"records":     rows,
			"count":       float64(len(rows)),
			"truncated":   true,
			"next_cursor": "opaque-sealed-token-xyz",
			"pagination": map[string]any{
				"mode":                 "cursor",
				"returned":             float64(len(rows)),
				"limit":                float64(8),
				"total_count":          float64(8),
				"total_count_accuracy": "lower_bound",
				"has_more":             true,
				"next_args":            map[string]any{"cursor": "opaque-sealed-token-xyz"},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "list_dns_records", 6000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("opaque cursor tool = %+v, want mcp_response_over_budget error", replaced.Envelope)
		}
	})

	t.Run("missing_cursor_field_on_kept_row_falls_back_to_over_budget", func(t *testing.T) {
		t.Parallel()

		rows := []any{
			map[string]any{"payload": strings.Repeat("m", 1500)},
			map[string]any{"payload": strings.Repeat("m", 1500)},
			map[string]any{"payload": strings.Repeat("m", 1500)},
		}
		data := map[string]any{
			"findings":  rows,
			"count":     float64(len(rows)),
			"truncated": true,
			"pagination": map[string]any{
				"mode":                 "cursor",
				"returned":             float64(len(rows)),
				"limit":                float64(3),
				"total_count_accuracy": "lower_bound",
				"has_more":             true,
				"next_args":            map[string]any{"after_finding_id": "f-3"},
			},
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "list_supply_chain_impact_findings", 3000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("missing cursor key = %+v, want mcp_response_over_budget error", replaced.Envelope)
		}
	})
}
