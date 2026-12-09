// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"strings"
	"testing"
)

func TestSummarizePaginationCanonical(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		data       map[string]any
		wantSubstr []string
		forbid     []string
	}{
		"complete exact": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(14),
				"pagination": map[string]any{
					"mode":                 "offset",
					"returned":             float64(14),
					"limit":                float64(50),
					"total_count":          float64(14),
					"total_count_accuracy": "exact",
					"total_pages":          float64(1),
					"current_page":         float64(1),
					"has_more":             false,
				},
			},
			wantSubstr: []string{"Returned 14 of 14 result(s) (complete)."},
			forbid:     []string{"truncated", "next_args", "page 0"},
		},
		"complete empty": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(0),
				"pagination": map[string]any{
					"mode":                 "offset",
					"returned":             float64(0),
					"limit":                float64(50),
					"total_count":          float64(0),
					"total_count_accuracy": "exact",
					"total_pages":          float64(0),
					"current_page":         float64(1),
					"has_more":             false,
				},
			},
			wantSubstr: []string{"Returned 0 of 0 result(s) (complete)."},
			forbid:     []string{"truncated", "page 0", "page 1 of 0"},
		},
		"complete final page with unknown total": {
			data: map[string]any{
				"resources": []any{},
				"count":     float64(12),
				"pagination": map[string]any{
					"mode":                 "cursor",
					"returned":             float64(12),
					"limit":                float64(50),
					"total_count_accuracy": "lower_bound",
					"has_more":             false,
				},
			},
			wantSubstr: []string{"Returned 12 result(s) (complete)."},
			forbid:     []string{"of 0", "truncated"},
		},
		"bounded pages page 1 of 10": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(35),
				"pagination": map[string]any{
					"mode":                 "offset",
					"returned":             float64(35),
					"limit":                float64(35),
					"total_count":          float64(316),
					"total_count_accuracy": "exact",
					"total_pages":          float64(10),
					"current_page":         float64(1),
					"has_more":             true,
					"next_args":            map[string]any{"offset": float64(35)},
				},
			},
			wantSubstr: []string{
				"Returned 35 of 316 result(s) (page 1 of 10, truncated).",
				"Pass next_args for page 2.",
			},
			forbid: []string{"instead of paginating"},
		},
		"bounded pages deep cursor without current_page": {
			data: map[string]any{
				"resources": []any{},
				"count":     float64(50),
				"pagination": map[string]any{
					"mode":                 "cursor",
					"returned":             float64(50),
					"limit":                float64(50),
					"total_count":          float64(250),
					"total_count_accuracy": "exact",
					"total_pages":          float64(5),
					"current_page":         float64(0),
					"has_more":             true,
					"next_args":            map[string]any{"after_id": "res-50"},
				},
			},
			wantSubstr: []string{
				"Returned 50 of 250 result(s) (5 pages, truncated).",
				"Pass next_args for the next page.",
			},
			forbid: []string{"page 0", "page 1"},
		},
		"large pages with suggested rollup tool": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(35),
				"pagination": map[string]any{
					"mode":                  "offset",
					"returned":              float64(35),
					"limit":                 float64(35),
					"total_count":           float64(31643),
					"total_count_accuracy":  "exact",
					"total_pages":           float64(905),
					"current_page":          float64(1),
					"has_more":              true,
					"next_args":             map[string]any{"offset": float64(35)},
					"suggested_rollup_tool": "count_security_findings",
				},
			},
			wantSubstr: []string{
				"Returned 35 of 31,643 result(s) (page 1 of 905, truncated).",
				"Narrow filters or call count_security_findings instead of paginating.",
			},
		},
		"large pages without suggested rollup tool": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(50),
				"pagination": map[string]any{
					"mode":                 "offset",
					"returned":             float64(50),
					"limit":                float64(50),
					"total_count":          float64(12500),
					"total_count_accuracy": "exact",
					"total_pages":          float64(250),
					"current_page":         float64(1),
					"has_more":             true,
					"next_args":            map[string]any{"offset": float64(50)},
				},
			},
			wantSubstr: []string{
				"Returned 50 of 12,500 result(s) (page 1 of 250, truncated).",
				"Narrow filters or call a count/summary rollup tool instead of paginating.",
			},
		},
		"lower bound with rollup tool": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(35),
				"pagination": map[string]any{
					"mode":                  "cursor",
					"returned":              float64(35),
					"limit":                 float64(35),
					"total_count":           float64(35),
					"total_count_accuracy":  "lower_bound",
					"total_pages":           float64(0),
					"current_page":          float64(0),
					"has_more":              true,
					"next_args":             map[string]any{"after_finding_id": "f-35"},
					"suggested_rollup_tool": "get_supply_chain_impact_inventory",
				},
			},
			wantSubstr: []string{
				"Returned 35 of 35+ result(s) (truncated).",
				"Pass next_args for the next page",
				"get_supply_chain_impact_inventory",
			},
			forbid: []string{"page 0", "page 1 of 0", "of 35 result"},
		},
		"lower bound without rollup tool": {
			data: map[string]any{
				"reconciliations": []any{},
				"count":           float64(35),
				"pagination": map[string]any{
					"mode":                 "cursor",
					"returned":             float64(35),
					"limit":                float64(35),
					"total_count":          float64(35),
					"total_count_accuracy": "lower_bound",
					"has_more":             true,
					"next_args":            map[string]any{"after_reconciliation_id": "r-35"},
				},
			},
			wantSubstr: []string{
				"Returned 35 of 35+ result(s) (truncated).",
				"Pass next_args for the next page.",
			},
			forbid: []string{"page 0", "page 1 of 0", "of 35 result"},
		},
		"estimate total large pages": {
			data: map[string]any{
				"items": []any{},
				"count": float64(50),
				"pagination": map[string]any{
					"mode":                 "offset",
					"returned":             float64(50),
					"limit":                float64(50),
					"total_count":          float64(5000),
					"total_count_accuracy": "estimate",
					"total_pages":          float64(100),
					"current_page":         float64(1),
					"has_more":             true,
					"next_args":            map[string]any{"offset": float64(50)},
				},
			},
			wantSubstr: []string{
				"Returned 50 of ~5,000 result(s) (page 1 of ~100, truncated).",
				"Narrow filters or call a count/summary rollup tool instead of paginating.",
			},
		},
		"budget trimmed exact": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(18),
				"pagination": map[string]any{
					"mode":                  "offset",
					"returned":              float64(18),
					"limit":                 float64(50),
					"total_count":           float64(31643),
					"total_count_accuracy":  "exact",
					"total_pages":           float64(1758),
					"current_page":          float64(1),
					"has_more":              true,
					"budget_trimmed":        true,
					"next_args":             map[string]any{"offset": float64(18)},
					"suggested_rollup_tool": "count_security_findings",
				},
			},
			wantSubstr: []string{
				"Returned 18 of 31,643 result(s) (page 1 of 1,758, budget-trimmed, truncated).",
				"count_security_findings",
			},
		},
		"canonical derives total_pages and returned when omitted": {
			data: map[string]any{
				"findings": []any{},
				"count":    float64(20),
				"pagination": map[string]any{
					"mode":                 "offset",
					"limit":                float64(20),
					"total_count":          float64(100),
					"total_count_accuracy": "exact",
					"current_page":         float64(5),
					"has_more":             true,
					"next_args":            map[string]any{"offset": float64(100)},
				},
			},
			wantSubstr: []string{
				"Returned 20 of 100 result(s) (page 5 of 5, truncated).",
				"Pass next_args for the next page.",
			},
		},
		"lower bound zero returned": {
			data: map[string]any{
				"findings": []any{},
				"pagination": map[string]any{
					"mode":                 "cursor",
					"returned":             float64(0),
					"total_count":          float64(0),
					"total_count_accuracy": "lower_bound",
					"has_more":             true,
					"next_args":            map[string]any{"after_finding_id": "f-0"},
				},
			},
			wantSubstr: []string{
				"Returned 0 result(s) (truncated).",
				"Pass next_args for the next page.",
			},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := summarizeToolText("list_security_findings", envelopeWith(tc.data, freshTruth()))
			for _, want := range tc.wantSubstr {
				if !strings.Contains(got, want) {
					t.Errorf("summary = %q, want substring %q", got, want)
				}
			}
			for _, bad := range tc.forbid {
				if strings.Contains(got, bad) {
					t.Errorf("summary = %q, must not contain %q", got, bad)
				}
			}
			if len(got) > maxSummaryLength {
				t.Errorf("summary length %d exceeds maxSummaryLength %d: %q", len(got), maxSummaryLength, got)
			}
		})
	}
}

func TestSummarizePaginationLegacyFallback(t *testing.T) {
	t.Parallel()

	t.Run("legacy count only stays compatible", func(t *testing.T) {
		t.Parallel()
		got := summarizeToolText("count_repositories_by_language", envelopeWith(map[string]any{"count": float64(1)}, nil))
		if got != "Returned 1 result(s)." {
			t.Errorf("legacy count-only summary = %q, want %q", got, "Returned 1 result(s).")
		}
	})

	t.Run("legacy unmanaged resources with total_findings_count", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"findings_count":       float64(25),
			"total_findings_count": float64(1250),
			"limit":                float64(25),
			"offset":               float64(0),
			"truncated":            true,
			"next_offset":          float64(25),
		}
		got := summarizeToolText("find_unmanaged_resources", envelopeWith(data, freshTruth()))
		for _, want := range []string{
			"Returned 25 of 1,250 result(s) (page 1 of 50, truncated).",
			"Narrow filters or call a count/summary rollup tool instead of paginating.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("summary = %q, want %q", got, want)
			}
		}
	})

	t.Run("legacy truncated without total", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"count":       float64(50),
			"limit":       float64(50),
			"truncated":   true,
			"next_cursor": map[string]any{"after_finding_id": "f-50"},
		}
		got := summarizeToolText("list_supply_chain_impact_findings", envelopeWith(data, freshTruth()))
		for _, want := range []string{
			"Returned 50 of 50+ result(s) (truncated).",
			"Pass next_cursor for the next page.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("summary = %q, want %q", got, want)
			}
		}
	})

	t.Run("legacy complete non-truncated", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"count":     float64(14),
			"limit":     float64(50),
			"offset":    float64(0),
			"truncated": false,
		}
		got := summarizeToolText("list_security_findings", envelopeWith(data, freshTruth()))
		if !strings.Contains(got, "Returned 14 of 14 result(s) (complete).") {
			t.Errorf("summary = %q, want complete summary", got)
		}
	})
}

func TestFormatIntWithCommas(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   int
		want string
	}{
		{0, "0"},
		{7, "7"},
		{999, "999"},
		{1000, "1,000"},
		{31643, "31,643"},
		{1234567, "1,234,567"},
		{-12345, "-12,345"},
	}
	for _, tc := range cases {
		if got := formatIntWithCommas(tc.in); got != tc.want {
			t.Errorf("formatIntWithCommas(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
