// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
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
		replaced := applyResponseBudget(full, "list_supply_chain_impact_findings", budget, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("cursor-paged tool = %+v, want mcp_response_over_budget (cursor tools fail closed)", replaced.Envelope)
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
		replaced := applyResponseBudget(full, "list_security_alert_reconciliations", budget, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("cursor-paged tool = %+v, want mcp_response_over_budget (cursor tools fail closed)", replaced.Envelope)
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

		// eshu#12976/#141: list_cloud_resources now re-mints its keyset cursor
		// and auto-trims instead of failing closed; full continuation
		// assertions live in TestListCloudResourcesKeysetBudgetTrimming.
		const budget = 6000
		replaced := applyResponseBudget(full, "list_cloud_resources", budget, nil)
		if replaced.IsError || isOverBudget(replaced) {
			t.Fatalf("list_cloud_resources = %+v, want keyset-trimmed page (eshu#12976)", replaced.Envelope)
		}
		data, ok := replaced.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("data type = %T, want map[string]any", replaced.Envelope.Data)
		}
		cursor, ok := data["next_cursor"].(map[string]any)
		if !ok || cursor["after_id"] == nil || cursor["after_resource_type"] == nil {
			t.Fatalf("next_cursor = %#v, want re-minted keyset cursor", data["next_cursor"])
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
		replaced := applyResponseBudget(full, "list_codeowners_ownership", budget, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("cursor-paged tool = %+v, want mcp_response_over_budget (cursor tools fail closed)", replaced.Envelope)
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
