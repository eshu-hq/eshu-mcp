// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/fields"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func mustRowMap(t *testing.T, value any, what string) map[string]any {
	t.Helper()
	row, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s type = %T, want map[string]any", what, value)
	}
	return row
}

// TestCloudResourceAttributeFiltersForwarded pins eshu#12976 parity as
// synced by eshu-mcp#141: list_cloud_resources and count_cloud_resources
// forward attributes and attribute_prefix as JSON-object query parameters
// (string passthrough, empty object omitted), and count forwards offset.
func TestCloudResourceAttributeFiltersForwarded(t *testing.T) {
	t.Parallel()

	t.Run("list_cloud_resources forwards attributes and attribute_prefix", func(t *testing.T) {
		t.Parallel()

		route, err := ResolveRoute("list_cloud_resources", map[string]any{
			"provider":         "aws",
			"attributes":       map[string]any{"runtime": "nodejs26.x"},
			"attribute_prefix": map[string]any{"runtime": "nodejs26"},
			"limit":            float64(25),
		})
		if err != nil {
			t.Fatalf("ResolveRoute() error = %v", err)
		}
		if route.Path != "/api/v0/cloud/resources" {
			t.Errorf("path = %q, want /api/v0/cloud/resources", route.Path)
		}
		if got := route.Query["attributes"]; got != `{"runtime":"nodejs26.x"}` {
			t.Errorf("query[attributes] = %q, want JSON object encoding", got)
		}
		if got := route.Query["attribute_prefix"]; got != `{"runtime":"nodejs26"}` {
			t.Errorf("query[attribute_prefix] = %q, want JSON object encoding", got)
		}
	})

	t.Run("count_cloud_resources forwards attributes prefix and offset", func(t *testing.T) {
		t.Parallel()

		route, err := ResolveRoute("count_cloud_resources", map[string]any{
			"provider":         "aws",
			"attributes":       map[string]any{"multi_az": true},
			"attribute_prefix": map[string]any{"engine": "postgres"},
			"offset":           float64(40),
		})
		if err != nil {
			t.Fatalf("ResolveRoute() error = %v", err)
		}
		if route.Path != "/api/v0/cloud/resources/summary" {
			t.Errorf("path = %q, want /api/v0/cloud/resources/summary", route.Path)
		}
		if got := route.Query["attributes"]; got != `{"multi_az":true}` {
			t.Errorf("query[attributes] = %q, want JSON object encoding", got)
		}
		if got := route.Query["attribute_prefix"]; got != `{"engine":"postgres"}` {
			t.Errorf("query[attribute_prefix] = %q, want JSON object encoding", got)
		}
		if got := route.Query["offset"]; got != "40" {
			t.Errorf("query[offset] = %q, want 40", got)
		}
	})

	t.Run("empty and absent attribute objects are omitted", func(t *testing.T) {
		t.Parallel()

		route, err := ResolveRoute("list_cloud_resources", map[string]any{
			"attributes":       map[string]any{},
			"attribute_prefix": nil,
		})
		if err != nil {
			t.Fatalf("ResolveRoute() error = %v", err)
		}
		if _, present := route.Query["attributes"]; present {
			t.Errorf("query[attributes] present = %q, want omitted for empty object", route.Query["attributes"])
		}
		if _, present := route.Query["attribute_prefix"]; present {
			t.Errorf("query[attribute_prefix] present = %q, want omitted for nil", route.Query["attribute_prefix"])
		}
	})

	t.Run("string attribute filters pass through verbatim", func(t *testing.T) {
		t.Parallel()

		route, err := ResolveRoute("list_cloud_resources", map[string]any{
			"attributes": `{"runtime":"nodejs26.x"}`,
		})
		if err != nil {
			t.Fatalf("ResolveRoute() error = %v", err)
		}
		if got := route.Query["attributes"]; got != `{"runtime":"nodejs26.x"}` {
			t.Errorf("query[attributes] = %q, want verbatim string passthrough", got)
		}
	})
}

// cloudResourceRows builds list_cloud_resources rows with oversized blobs so
// a small byte budget forces trimming.
func cloudResourceRows(count int) []any {
	rows := make([]any, 0, count)
	for i := 0; i < count; i++ {
		rows = append(rows, map[string]any{
			"resource_type": fmt.Sprintf("aws_type_%02d", i),
			"id":            fmt.Sprintf("res-%03d", i),
			"attributes":    map[string]any{"blob": strings.Repeat("c", 1500)},
		})
	}
	return rows
}

func cloudResourceEnvelope(rows []any) *ResponseEnvelope {
	data := map[string]any{
		"resources": rows,
		"count":     float64(len(rows)),
		"limit":     float64(len(rows)),
		"truncated": true,
		"next_cursor": map[string]any{
			"after_resource_type": "aws_type_07",
			"after_id":            "res-007",
		},
		"pagination": map[string]any{
			"mode":                 "cursor",
			"returned":             float64(len(rows)),
			"limit":                float64(len(rows)),
			"total_count":          float64(40),
			"total_count_accuracy": "exact",
			"has_more":             true,
			"next_args": map[string]any{
				"account_id":          "123456789012",
				"after_resource_type": "aws_type_07",
				"after_id":            "res-007",
			},
		},
	}
	return &ResponseEnvelope{Data: data, Truth: freshTruth()}
}

// TestListCloudResourcesKeysetBudgetTrimming pins eshu#12976 keyset-aware
// 64 KiB budget trimming as synced by eshu-mcp#141: an over-budget
// list_cloud_resources response auto-trims to whole rows under budget with a
// re-minted next_cursor, pagination.next_args, and recommended_next_calls,
// instead of failing with mcp_response_over_budget.
func TestListCloudResourcesKeysetBudgetTrimming(t *testing.T) {
	t.Parallel()

	dataOf := func(t *testing.T, result *Result) map[string]any {
		t.Helper()
		data, ok := result.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("data type = %T, want map[string]any", result.Envelope.Data)
		}
		return data
	}

	t.Run("auto-trims under budget with valid keyset continuation", func(t *testing.T) {
		t.Parallel()

		rows := cloudResourceRows(8)
		env := cloudResourceEnvelope(rows)
		full := &Result{
			Value: env, Envelope: env, Shape: resultshape.Structured,
			callShaping: callShaping{
				Args: map[string]any{"account_id": "123456789012", "limit": float64(8)},
			},
		}

		const budget = 6000
		replaced := applyResponseBudget(full, "list_cloud_resources", budget, nil)
		if replaced.IsError {
			t.Fatalf("over-budget list_cloud_resources = error %+v, want trimmed page", replaced.Envelope)
		}
		data := dataOf(t, replaced)
		kept, ok := data["resources"].([]any)
		if !ok {
			t.Fatalf("resources type = %T, want []any", data["resources"])
		}
		if len(kept) == 0 || len(kept) >= len(rows) {
			t.Fatalf("kept %d rows, want a proper non-empty prefix of %d", len(kept), len(rows))
		}
		if data["truncated"] != true {
			t.Errorf("truncated = %#v, want true", data["truncated"])
		}
		if _, hasOffset := data["next_offset"]; hasOffset {
			t.Errorf("next_offset = %#v, want absent on a keyset page", data["next_offset"])
		}
		last := mustRowMap(t, kept[len(kept)-1], "last kept row")
		cursor, ok := data["next_cursor"].(map[string]any)
		if !ok {
			t.Fatalf("next_cursor type = %T, want map[string]any", data["next_cursor"])
		}
		if cursor["after_id"] != last["id"] || cursor["after_resource_type"] != last["resource_type"] {
			t.Errorf("next_cursor = %#v, want continuation after last kept row %#v", cursor, last["id"])
		}
		pagination, ok := data["pagination"].(map[string]any)
		if !ok {
			t.Fatalf("pagination type = %T, want map[string]any", data["pagination"])
		}
		nextArgs, ok := pagination["next_args"].(map[string]any)
		if !ok {
			t.Fatalf("pagination.next_args type = %T, want map[string]any", pagination["next_args"])
		}
		if nextArgs["after_id"] != last["id"] || nextArgs["after_resource_type"] != last["resource_type"] {
			t.Errorf("pagination.next_args = %#v, want keyset continuation of last kept row", nextArgs)
		}
		if nextArgs["account_id"] != "123456789012" {
			t.Errorf("pagination.next_args[account_id] = %#v, want preserved prior next_args key", nextArgs["account_id"])
		}
		// The handler's original next_args map must not be mutated.
		origData := mustRowMap(t, env.Data, "original data")
		origPagination := mustRowMap(t, origData["pagination"], "original pagination")
		origNextArgs := mustRowMap(t, origPagination["next_args"], "original pagination.next_args")
		if origNextArgs["after_id"] != "res-007" {
			t.Errorf("input pagination.next_args mutated: %#v", origNextArgs)
		}
		hints, ok := data["response_hints"].(map[string]any)
		if !ok {
			t.Fatalf("response_hints type = %T, want map[string]any", data["response_hints"])
		}
		calls, ok := hints["recommended_next_calls"].([]any)
		if !ok || len(calls) != 1 {
			t.Fatalf("recommended_next_calls = %#v, want one call", hints["recommended_next_calls"])
		}
		call := mustRowMap(t, calls[0], "recommended call")
		if call["tool"] != "list_cloud_resources" {
			t.Errorf("recommended call tool = %#v, want list_cloud_resources", call["tool"])
		}
		callArgs := mustRowMap(t, call["arguments"], "recommended call arguments")
		if callArgs["after_id"] != last["id"] || callArgs["after_resource_type"] != last["resource_type"] {
			t.Errorf("recommended call arguments = %#v, want keyset continuation", callArgs)
		}
		if size := estimateResponseBytes(replaced); size > budget {
			t.Errorf("trimmed size = %d bytes, want <= budget %d", size, budget)
		}
	})

	t.Run("preserves cursor when fields projection strips id and resource_type", func(t *testing.T) {
		t.Parallel()

		rows := cloudResourceRows(8)
		env := cloudResourceEnvelope(rows)
		set, err := fields.Parse([]string{"attributes"})
		if err != nil {
			t.Fatalf("fields.Parse() error = %v", err)
		}
		full := &Result{
			Value: env, Envelope: env, Shape: resultshape.Structured,
			callShaping: callShaping{
				Fields: set,
				Args:   map[string]any{"account_id": "123456789012", "fields": []any{"attributes"}},
			},
		}

		const budget = 6000
		replaced := applyResponseBudget(full, "list_cloud_resources", budget, nil)
		if replaced.IsError {
			t.Fatalf("fields-projected list_cloud_resources = error %+v, want trimmed page", replaced.Envelope)
		}
		data := dataOf(t, replaced)
		kept, ok := data["resources"].([]any)
		if !ok || len(kept) == 0 {
			t.Fatalf("resources = %#v, want non-empty trimmed prefix", data["resources"])
		}
		// Projected rows carry no id/resource_type; the cursor must come from
		// the pre-projection snapshot of the last kept row.
		if first := mustRowMap(t, kept[0], "projected first row"); first["id"] != nil || first["resource_type"] != nil {
			t.Fatalf("projected row leaked id/resource_type: %#v", first)
		}
		cursor, ok := data["next_cursor"].(map[string]any)
		if !ok {
			t.Fatalf("next_cursor type = %T, want map[string]any", data["next_cursor"])
		}
		wantIndex := len(kept) - 1
		if cursor["after_id"] != fmt.Sprintf("res-%03d", wantIndex) ||
			cursor["after_resource_type"] != fmt.Sprintf("aws_type_%02d", wantIndex) {
			t.Errorf("next_cursor = %#v, want snapshot continuation after row %d", cursor, wantIndex)
		}
	})

	t.Run("fails closed on a single oversized row", func(t *testing.T) {
		t.Parallel()

		rows := cloudResourceRows(4)
		// Make every row individually larger than the budget.
		for _, row := range rows {
			mustRowMap(t, row, "oversized row")["attributes"] = map[string]any{"blob": strings.Repeat("c", 8000)}
		}
		env := cloudResourceEnvelope(rows)
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "list_cloud_resources", 6000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("single oversized row = %+v, want mcp_response_over_budget (fail closed)", replaced.Envelope)
		}
	})

	t.Run("fails closed when after_id is missing on the kept row", func(t *testing.T) {
		t.Parallel()

		rows := []any{
			map[string]any{"resource_type": "aws_s3_bucket", "attributes": map[string]any{"blob": strings.Repeat("c", 1500)}},
			map[string]any{"resource_type": "aws_s3_bucket", "attributes": map[string]any{"blob": strings.Repeat("c", 1500)}},
			map[string]any{"resource_type": "aws_s3_bucket", "attributes": map[string]any{"blob": strings.Repeat("c", 1500)}},
		}
		env := cloudResourceEnvelope(rows)
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "list_cloud_resources", 3000, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("missing after_id = %+v, want mcp_response_over_budget (fail closed)", replaced.Envelope)
		}
	})
}
