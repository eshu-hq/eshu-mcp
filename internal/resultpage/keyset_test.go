// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package resultpage_test

import (
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/resultpage"
)

func TestTrimKeysetReMintsCursorAndSupportsFieldsFallback(t *testing.T) {
	t.Parallel()

	raw := `{"resources":[
		{"id":"cloud_resource:1","resource_type":"aws_lambda_function","name":"fn-1"},
		{"id":"cloud_resource:2","resource_type":"aws_lambda_function","name":"fn-2"},
		{"id":"cloud_resource:3","resource_type":"aws_s3_bucket","name":"bkt-3"}
	],"count":3,"limit":50,"truncated":false,
	"pagination":{"mode":"cursor","returned":3,"has_more":false,"suggested_rollup_tool":"count_cloud_resources"}}`
	orig := decode(t, raw)
	cursors := resultpage.SnapshotCloudResourceCursors(orig)
	if len(cursors) != 3 || cursors[1].AfterID != "cloud_resource:2" {
		t.Fatalf("SnapshotCloudResourceCursors() = %+v, want 3 cursors with row 2 id", cursors)
	}
	// Simulate fields projection stripping id and resource_type from each row.
	projected := decode(t, `{"resources":[{"name":"fn-1"},{"name":"fn-2"},{"name":"bkt-3"}],"count":3,"limit":50,"truncated":false,"pagination":{"mode":"cursor","returned":3,"has_more":false,"suggested_rollup_tool":"count_cloud_resources"}}`)

	out, ok := resultpage.Trim(resultpage.Input{
		Tool:         "list_cloud_resources",
		Collection:   "resources",
		Data:         projected,
		Budget:       90,
		Args:         map[string]any{"account_id": "123456789012", "limit": float64(50)},
		KeysetCursor: resultpage.CloudResourceKeysetCursor(cursors),
		Size: func(d map[string]any, _ int) int {
			rows, ok := d["resources"].([]any)
			if !ok {
				return 0
			}
			return 40 * len(rows)
		},
	})
	if !ok || out.Returned != 2 || out.Available != 3 {
		t.Fatalf("Trim(keyset) = %+v, %v, want 2 of 3", out, ok)
	}
	if out.Data["count"] != 2 || out.Data["truncated"] != true {
		t.Fatalf("count/truncated = %v/%v, want 2/true", out.Data["count"], out.Data["truncated"])
	}
	if _, hasOffset := out.Data["next_offset"]; hasOffset {
		t.Fatalf("keyset budget page must not emit next_offset: %v", out.Data["next_offset"])
	}
	wantCursor := `{"after_id":"cloud_resource:2","after_resource_type":"aws_lambda_function"}`
	if gotCursor := mustMarshalJSON(t, out.Data["next_cursor"]); gotCursor != wantCursor {
		t.Fatalf("next_cursor = %s, want %s", gotCursor, wantCursor)
	}
	wantPagination := `{"has_more":true,"mode":"cursor","next_args":{"after_id":"cloud_resource:2","after_resource_type":"aws_lambda_function"},"returned":2,"suggested_rollup_tool":"count_cloud_resources"}`
	if gotPagination := mustMarshalJSON(t, out.Data["pagination"]); gotPagination != wantPagination {
		t.Fatalf("pagination = %s, want %s", gotPagination, wantPagination)
	}
	hints := mustMarshalJSON(t, out.Data["response_hints"])
	if !strings.Contains(hints, `"after_id":"cloud_resource:2"`) ||
		!strings.Contains(hints, `"after_resource_type":"aws_lambda_function"`) {
		t.Fatalf("response_hints missing keyset continuation: %s", hints)
	}

	// Fail closed when even the first row lacks an id.
	missingID := decode(t, `{"resources":[{"name":"a"},{"name":"b"}],"count":2}`)
	if _, ok := resultpage.Trim(resultpage.Input{
		Tool: "list_cloud_resources", Collection: "resources", Data: missingID, Budget: 100,
		KeysetCursor: resultpage.CloudResourceKeysetCursor(nil),
		Size:         func(map[string]any, int) int { return 10 },
	}); ok {
		t.Fatal("Trim(keyset) must fail closed when id is missing")
	}

	// Fail closed when even a single row exceeds the byte budget (fits(1) == false).
	oversized := decode(t, raw)
	if _, ok := resultpage.Trim(resultpage.Input{
		Tool: "list_cloud_resources", Collection: "resources", Data: oversized, Budget: 50,
		KeysetCursor: resultpage.CloudResourceKeysetCursor(cursors),
		Size:         func(map[string]any, int) int { return 51 },
	}); ok {
		t.Fatal("Trim(keyset) must fail closed when single row exceeds budget")
	}

	// Clone-then-set pagination.next_args preserves existing keys without mutating input.
	withExistingNextArgs := decode(t, `{"resources":[
		{"id":"cloud_resource:1","resource_type":"aws_lambda_function","name":"fn-1"},
		{"id":"cloud_resource:2","resource_type":"aws_lambda_function","name":"fn-2"}
	],"count":2,"limit":50,"truncated":true,
	"pagination":{"mode":"cursor","returned":2,"has_more":true,"next_args":{"account_id":"123456789012","after_id":"old"}}}`)
	trimmed, ok := resultpage.Trim(resultpage.Input{
		Tool: "list_cloud_resources", Collection: "resources", Data: withExistingNextArgs, Budget: 50,
		KeysetCursor: resultpage.CloudResourceKeysetCursor(nil),
		Size: func(d map[string]any, _ int) int {
			rows, ok := d["resources"].([]any)
			if !ok {
				return 0
			}
			return 40 * len(rows)
		},
	})
	if !ok || trimmed.Returned != 1 {
		t.Fatalf("Trim(keyset existing next_args) = %+v, %v, want 1", trimmed, ok)
	}
	wantNextArgs := `{"account_id":"123456789012","after_id":"cloud_resource:1","after_resource_type":"aws_lambda_function"}`
	trimmedPagination, ok := trimmed.Data["pagination"].(map[string]any)
	if !ok {
		t.Fatalf("pagination type = %T, want map[string]any", trimmed.Data["pagination"])
	}
	if gotNextArgs := mustMarshalJSON(t, trimmedPagination["next_args"]); gotNextArgs != wantNextArgs {
		t.Fatalf("pagination.next_args = %s, want %s", gotNextArgs, wantNextArgs)
	}
	origPagination, ok := withExistingNextArgs["pagination"].(map[string]any)
	if !ok {
		t.Fatalf("pagination type = %T, want map[string]any", withExistingNextArgs["pagination"])
	}
	origNextArgs, ok := origPagination["next_args"].(map[string]any)
	if !ok {
		t.Fatalf("pagination.next_args type = %T, want map[string]any", origPagination["next_args"])
	}
	if origNextArgs["after_id"] != "old" {
		t.Fatalf("Trim(keyset) mutated input pagination.next_args: %#v", origNextArgs)
	}
}
