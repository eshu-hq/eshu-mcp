// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"strings"
	"testing"
)

// TestRelationshipEdgesSummarySurfacesCursorPaging pins the eshu-hq/eshu#12709
// satellite-side summary for list_relationship_edges: the verb and returned
// edge count always render, and truncated/has_more pages add the truncated
// token plus the next_cursor continuation hint. Empty payloads fall back to
// the generic envelope summary.
func TestRelationshipEdgesSummarySurfacesCursorPaging(t *testing.T) {
	t.Parallel()

	paged := summarizeToolText("list_relationship_edges", &ResponseEnvelope{Data: map[string]any{
		"verb":        "DEPENDS_ON",
		"source_tool": "terraform",
		"limit":       float64(50),
		"truncated":   true,
		"has_more":    true,
		"next_cursor": "eyJ2IjoxfQ",
		"edges": []any{
			map[string]any{"verb": "DEPENDS_ON"},
			map[string]any{"verb": "DEPENDS_ON"},
		},
	}})
	for _, want := range []string{
		"relationship edges (verb: DEPENDS_ON)",
		"2 edge(s)",
		"source_tool: terraform",
		"truncated",
		"pass next_cursor as cursor for the next page",
	} {
		if !strings.Contains(paged, want) {
			t.Errorf("paged summary = %q, want substring %q", paged, want)
		}
	}
	if len(paged) > maxSummaryLength {
		t.Errorf("paged summary length = %d, want <= %d", len(paged), maxSummaryLength)
	}

	terminal := summarizeToolText("list_relationship_edges", &ResponseEnvelope{Data: map[string]any{
		"verb":      "SATISFIED_BY",
		"limit":     float64(50),
		"truncated": false,
		"edges":     []any{},
	}})
	for _, want := range []string{"relationship edges (verb: SATISFIED_BY)", "0 edge(s)"} {
		if !strings.Contains(terminal, want) {
			t.Errorf("terminal summary = %q, want substring %q", terminal, want)
		}
	}
	for _, unwanted := range []string{"truncated", "next_cursor"} {
		if strings.Contains(terminal, unwanted) {
			t.Errorf("terminal summary = %q, want no %q substring", terminal, unwanted)
		}
	}

	empty := summarizeToolText("list_relationship_edges", &ResponseEnvelope{Data: map[string]any{}})
	if empty != "Eshu query completed." {
		t.Errorf("empty summary = %q, want generic completion", empty)
	}
}
