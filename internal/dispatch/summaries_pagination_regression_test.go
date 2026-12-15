// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"strings"
	"testing"
)

func TestSummarizePaginationLegacyNonListAndCountlessEndpoints(t *testing.T) {
	t.Parallel()

	t.Run("get_repo_file_content_not_classified_as_list", func(t *testing.T) {
		t.Parallel()
		for _, trunc := range []bool{false, true} {
			data := map[string]any{
				"path":      "a.go",
				"content":   "package main\n",
				"size":      float64(100),
				"truncated": trunc,
			}
			got := summarizeToolText("get_repo_file_content", envelopeWith(data, freshTruth()))
			if strings.Contains(got, "Returned 0") {
				t.Errorf("truncated=%v: summary = %q, must not classify file content as paginated list", trunc, got)
			}
			if !strings.Contains(got, "Eshu query completed.") {
				t.Errorf("truncated=%v: summary = %q, want generic completion", trunc, got)
			}
		}
	})

	t.Run("get_repo_tree_not_classified_as_list", func(t *testing.T) {
		t.Parallel()
		for _, trunc := range []bool{false, true} {
			data := map[string]any{
				"entries":   []any{map[string]any{"path": "a.go"}, map[string]any{"path": "b.go"}},
				"truncated": trunc,
			}
			got := summarizeToolText("get_repo_tree", envelopeWith(data, freshTruth()))
			if strings.Contains(got, "Returned 0") {
				t.Errorf("truncated=%v: summary = %q, must not classify repo tree as paginated list", trunc, got)
			}
			if !strings.Contains(got, "Eshu query completed.") {
				t.Errorf("truncated=%v: summary = %q, want generic completion", trunc, got)
			}
		}
	})

	t.Run("calculate_blast_radius_keeps_affected_count_summary", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"affected_count": float64(25),
			"truncated":      false,
		}
		got := summarizeToolText("calculate_blast_radius", envelopeWith(data, freshTruth()))
		if strings.Contains(got, "Returned 0") {
			t.Errorf("summary = %q, must not classify blast radius as paginated list", got)
		}
		if !strings.Contains(got, "Found 25 affected result(s).") {
			t.Errorf("summary = %q, want affected_count summary", got)
		}
	})

	t.Run("list_repositories_by_language_uses_primary_slice_length", func(t *testing.T) {
		t.Parallel()
		repos := make([]any, 0, 3)
		for i := 0; i < 3; i++ {
			repos = append(repos, map[string]any{"id": fmt.Sprintf("repo-%d", i)})
		}
		data := map[string]any{
			"repositories":     repos,
			"repository_count": float64(3),
			"limit":            float64(100),
			"offset":           float64(0),
			"truncated":        false,
		}
		got := summarizeToolText("list_repositories_by_language", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 3 of 3 result(s) (complete).") {
			t.Errorf("summary = %q, want Returned 3 of 3 result(s) (complete).", got)
		}
	})

	t.Run("list_service_api_endpoints_uses_primary_slice_length", func(t *testing.T) {
		t.Parallel()
		endpoints := make([]any, 0, 5)
		for i := 0; i < 5; i++ {
			endpoints = append(endpoints, map[string]any{"endpoint_id": fmt.Sprintf("ep-%d", i)})
		}
		data := map[string]any{
			"endpoints":      endpoints,
			"endpoint_count": float64(120),
			"offset":         float64(0),
			"next_offset":    float64(5),
		}
		got := summarizeToolText("list_service_api_endpoints", envelopeWith(data, freshTruth()))
		for _, want := range []string{"Returned 5 of 5+ result(s) (truncated).", "Pass next_offset for the next page."} {
			if !strings.Contains(got, want) {
				t.Errorf("summary = %q, want %q", got, want)
			}
		}
	})

	t.Run("list_service_downstream_consumers_without_count_key", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"consumers": []any{map[string]any{"service": "web"}, map[string]any{"service": "worker"}},
			"limit":     float64(50),
			"offset":    float64(0),
			"truncated": false,
		}
		got := summarizeToolText("list_service_downstream_consumers", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 2 of 2 result(s) (complete).") {
			t.Errorf("summary = %q, want Returned 2 of 2 result(s) (complete).", got)
		}
	})

	t.Run("search_dockerfile_installs_without_count_key", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"matches":     []any{map[string]any{"pkg": "curl"}, map[string]any{"pkg": "jq"}},
			"limit":       float64(50),
			"offset":      float64(0),
			"truncated":   true,
			"next_offset": float64(2),
		}
		got := summarizeToolText("search_dockerfile_installs", envelopeWith(data, freshTruth()))
		for _, want := range []string{"Returned 2 of 2+ result(s) (truncated).", "Pass next_offset for the next page."} {
			if !strings.Contains(got, want) {
				t.Errorf("summary = %q, want %q", got, want)
			}
		}
	})
}

func TestSummarizePaginationLegacyCursorFinalPageHonesty(t *testing.T) {
	t.Parallel()

	t.Run("cursor_final_page_without_offset_does_not_fabricate_exact_total", func(t *testing.T) {
		t.Parallel()
		resources := make([]any, 0, 12)
		for i := 0; i < 12; i++ {
			resources = append(resources, map[string]any{"id": fmt.Sprintf("res-%02d", i)})
		}
		data := map[string]any{
			"resources": resources,
			"count":     float64(12),
			"limit":     float64(50),
			"truncated": false,
		}
		got := summarizeToolText("list_cloud_resources", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 12 result(s) (complete).") {
			t.Errorf("summary = %q, want Returned 12 result(s) (complete).", got)
		}
		if strings.Contains(got, "of 12") {
			t.Errorf("summary = %q, must not fabricate exact total on cursor final page without offset", got)
		}
	})

	t.Run("offset_final_page_with_nonzero_offset_computes_exact_total", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"count":     float64(12),
			"limit":     float64(50),
			"offset":    float64(50),
			"truncated": false,
		}
		got := summarizeToolText("list_security_findings", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 12 of 62 result(s) (complete).") {
			t.Errorf("summary = %q, want Returned 12 of 62 result(s) (complete).", got)
		}
	})

	t.Run("offset_past_end_with_zero_returned_does_not_fabricate_total", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"count":     float64(0),
			"limit":     float64(50),
			"offset":    float64(50),
			"truncated": false,
		}
		got := summarizeToolText("list_security_findings", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 0 result(s) (complete).") {
			t.Errorf("summary = %q, want Returned 0 result(s) (complete).", got)
		}
		if strings.Contains(got, "of 50") {
			t.Errorf("summary = %q, must not fabricate exact total from nonzero offset when returned=0", got)
		}
	})

	t.Run("offset_zero_with_zero_returned_reports_exact_zero_total", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"count":     float64(0),
			"limit":     float64(50),
			"offset":    float64(0),
			"truncated": false,
		}
		got := summarizeToolText("list_security_findings", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 0 of 0 result(s) (complete).") {
			t.Errorf("summary = %q, want Returned 0 of 0 result(s) (complete).", got)
		}
	})

	t.Run("grouped_rollup_total_not_treated_as_group_list_total", func(t *testing.T) {
		t.Parallel()
		groups := make([]any, 0, 12)
		for i := 0; i < 12; i++ {
			groups = append(groups, map[string]any{"key": fmt.Sprintf("type-%02d", i), "count": float64(400)})
		}
		data := map[string]any{
			"group_by":  "resource_type",
			"groups":    groups,
			"count":     float64(12),
			"total":     float64(5000),
			"limit":     float64(100),
			"truncated": false,
		}
		got := summarizeToolText("count_cloud_resources", envelopeWith(data, freshTruth()))
		if strings.Contains(got, "of 5,000") {
			t.Errorf("summary = %q, must not treat grouped rollup sum total=5000 as total groups", got)
		}
		if !strings.Contains(got, "Returned 12 result(s) (complete).") {
			t.Errorf("summary = %q, want Returned 12 result(s) (complete).", got)
		}
	})

	t.Run("ungrouped_legacy_total_still_used_for_total_pages", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"count":       float64(10),
			"total":       float64(250),
			"limit":       float64(10),
			"offset":      float64(0),
			"truncated":   true,
			"next_offset": float64(10),
		}
		got := summarizeToolText("list_security_findings", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 10 of 250 result(s) (page 1 of 25, truncated).") {
			t.Errorf("summary = %q, want exact total 250 on ungrouped payload", got)
		}
	})
}

func TestSummarizePaginationWithoutContinuationNeverSuggestsNextArgs(t *testing.T) {
	t.Parallel()

	t.Run("canonical_lower_bound_without_next_args", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"results": []any{},
			"count":   float64(2),
			"pagination": map[string]any{
				"mode":                 "offset",
				"returned":             float64(2),
				"total_count":          float64(10004),
				"total_count_accuracy": "lower_bound",
				"has_more":             true,
				"budget_trimmed":       true,
			},
		}
		got := summarizeToolText("search_entity_content", envelopeWith(data, freshTruth()))
		if strings.Contains(got, "Pass next_args") {
			t.Errorf("summary = %q, must not suggest Pass next_args when next_args is absent", got)
		}
		if !strings.Contains(got, "Narrow filters") {
			t.Errorf("summary = %q, want Narrow filters guidance", got)
		}
	})

	t.Run("canonical_bounded_pages_with_empty_next_args_and_rollup", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"findings": []any{},
			"count":    float64(20),
			"pagination": map[string]any{
				"mode":                  "offset",
				"returned":              float64(20),
				"limit":                 float64(20),
				"total_count":           float64(100),
				"total_count_accuracy":  "exact",
				"total_pages":           float64(5),
				"current_page":          float64(5),
				"has_more":              true,
				"next_args":             map[string]any{},
				"suggested_rollup_tool": "count_security_findings",
			},
		}
		got := summarizeToolText("list_security_findings", envelopeWith(data, freshTruth()))
		if strings.Contains(got, "Pass next_args") {
			t.Errorf("summary = %q, must not suggest Pass next_args when next_args is empty", got)
		}
		if !strings.Contains(got, "count_security_findings") {
			t.Errorf("summary = %q, want suggested rollup tool", got)
		}
	})

	t.Run("legacy_truncated_without_next_offset_or_next_cursor", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"count":       float64(25),
			"limit":       float64(25),
			"truncated":   true,
			"next_cursor": "",
		}
		got := summarizeToolText("list_security_findings", envelopeWith(data, freshTruth()))
		if strings.Contains(got, "Pass next_") {
			t.Errorf("summary = %q, must not suggest Pass next_* when no continuation token exists", got)
		}
		if !strings.Contains(got, "Narrow filters") {
			t.Errorf("summary = %q, want Narrow filters guidance", got)
		}
	})

	t.Run("legacy_priority_skips_empty_collection_before_nonempty_results", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"results": []any{
				map[string]any{"id": "r-1"},
				map[string]any{"id": "r-2"},
			},
			"candidates": []any{},
			"limit":      float64(10),
			"truncated":  true,
		}
		spec, ok := parseLegacyPagination(data)
		if !ok {
			t.Fatal("parseLegacyPagination() = false, want true")
		}
		if spec.returned != 2 {
			t.Errorf("spec.returned = %d, want 2 (must pick non-empty results over empty candidates)", spec.returned)
		}
		got := summarizeToolText("find_code", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 2 of 2+ result(s)") {
			t.Errorf("summary = %q, want Returned 2 of 2+ result(s)", got)
		}
	})
}
