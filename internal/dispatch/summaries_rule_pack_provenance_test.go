// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"strings"
	"testing"
)

func TestRulePackProvenanceLabelShapes(t *testing.T) {
	t.Parallel()

	block := map[string]any{
		"name": "s3_logs_to", "version": "1.2.0", "truth_level": "exact",
		"pack_digest": "sha256:ab", "evidence_source": "reducer/rule-pack/s3_logs_to", "matched_rules": []any{"r1"},
	}
	const full = "s3_logs_to@1.2.0 (exact)"
	for _, tc := range []struct {
		name string
		row  map[string]any
		want string
	}{
		{"nil row", nil, ""},
		{"provenance without rule_pack", map[string]any{"provenance": map[string]any{"truth_state": "derived"}}, ""},
		{"null rule_pack", map[string]any{"rule_pack": nil}, ""},
		{"empty rule_pack", map[string]any{"rule_pack": "", "provenance": map[string]any{"rule_pack": map[string]any{}}}, ""},
		{"non-object rule_pack", map[string]any{"rule_pack": []any{"x"}}, ""},
		{"nested object", map[string]any{"provenance": map[string]any{"rule_pack": block}}, full},
		{"row object", map[string]any{"rule_pack": block}, full},
		{"alias keys", map[string]any{"rule_pack": map[string]any{
			"rule_pack": "s3_logs_to", "rule_pack_version": "1.2.0", "truth_level": "exact",
		}}, full},
		{"flat provenance", map[string]any{"provenance": map[string]any{
			"rule_pack": "s3_logs_to", "rule_pack_version": "1.2.0", "truth_level": "exact",
		}}, full},
		{"flat row ignores the row's own name and version", map[string]any{
			"rule_pack": "s3_logs_to", "name": "bucket-a", "version": "9",
		}, "s3_logs_to"},
		{"nested wins over row", map[string]any{
			"provenance": map[string]any{"rule_pack": block}, "rule_pack": "other",
		}, full},
		{"empty nested falls back to row", map[string]any{
			"provenance": map[string]any{"rule_pack": map[string]any{}}, "rule_pack": block,
		}, full},
		{"provenance that is not an object", map[string]any{"provenance": "reducer", "rule_pack": block}, full},
		{"row rule_pack_provenance object", map[string]any{"rule_pack_provenance": block}, full},
		{"nested rule_pack_provenance object", map[string]any{
			"provenance": map[string]any{"rule_pack_provenance": block},
		}, full},
		{"rule_pack_provenance alias keys", map[string]any{"rule_pack_provenance": map[string]any{
			"rule_pack": "s3_logs_to", "rule_pack_version": "1.2.0", "truth_level": "exact",
		}}, full},
		{"rule_pack_provenance ignores the row's own name and version", map[string]any{
			"rule_pack_provenance": map[string]any{"name": "s3_logs_to"},
			"name":                 "bucket-a", "version": "9",
		}, "s3_logs_to"},
		{"null rule_pack_provenance", map[string]any{"rule_pack_provenance": nil}, ""},
		{"non-object rule_pack_provenance", map[string]any{"rule_pack_provenance": "s3_logs_to"}, ""},
		{"empty nested rule_pack falls back to row rule_pack_provenance", map[string]any{
			"provenance":           map[string]any{"rule_pack": map[string]any{}},
			"rule_pack_provenance": block,
		}, full},
		{"existing rule_pack wins over rule_pack_provenance", map[string]any{
			"rule_pack":            block,
			"rule_pack_provenance": map[string]any{"name": "other", "version": "9.9.9", "truth_level": "heuristic"},
		}, full},
		{"row rule_pack wins over nested rule_pack_provenance", map[string]any{
			"provenance": map[string]any{
				"rule_pack_provenance": map[string]any{"name": "other", "version": "9.9.9", "truth_level": "heuristic"},
			},
			"rule_pack": block,
		}, full},
		{"nested rule_pack_provenance wins over row", map[string]any{
			"provenance":           map[string]any{"rule_pack_provenance": block},
			"rule_pack_provenance": map[string]any{"name": "other", "version": "9.9.9", "truth_level": "heuristic"},
		}, full},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := rulePackProvenanceLabel(tc.row); got != tc.want {
				t.Errorf("label = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRulePackProvenanceOrdersByRowsThenName(t *testing.T) {
	t.Parallel()

	var rows []map[string]any
	for _, name := range []string{"delta", "beta", "gamma", "alpha", "gamma"} {
		rows = append(rows, map[string]any{"rule_pack": map[string]any{"name": name}})
	}
	rows = append(rows, map[string]any{"name": "no provenance"})

	const want = "rule_pack provenance: gamma x2, alpha x1, beta x1 (+1 more)"
	for range 20 {
		if got := rulePackProvenance(rows); got != want {
			t.Fatalf("provenance = %q, want %q", got, want)
		}
	}
}

// TestSummariesHighlightRulePackProvenance pins, per tool, the exact summary
// without rule_pack provenance (the text served before eshu-hq/eshu#13812) and
// the same response with it.
func TestSummariesHighlightRulePackProvenance(t *testing.T) {
	t.Parallel()

	type object = map[string]any
	pack := object{"name": "s3_logs_to", "version": "1.2.0", "truth_level": "exact"}
	const note = "; rule_pack provenance: s3_logs_to@1.2.0 (exact)"

	derived := func(extra object) object {
		provenance := object{"truth_state": "derived"}
		for key, value := range extra {
			provenance[key] = value
		}
		return object{"provenance": provenance}
	}
	codeStory := func(rows ...any) object {
		return object{"relationships": rows, "count": float64(len(rows))}
	}
	const codeBase = "2 relationship(s): 2 derived, 0 heuristic/ambiguous, 0 unsupported"
	coverage := object{"resolved_count": float64(2), "input_handle_count": float64(2)}
	const citationBase = "coverage: resolved 2/requested 2; missing 0"
	const storyBase = "service; API surface 0; deps 0; consumers 0"
	plainRow := object{"relationship_type": "DEPLOYS_FROM"}
	packRow := object{"relationship_type": "LOGS_TO", "rule_pack": pack}

	for _, tc := range []struct {
		name, tool      string
		absent, present object
		base, want      string
	}{
		{
			name: "code relationship story", tool: "analyze_code_relationships",
			absent:  codeStory(derived(nil), derived(nil)),
			present: codeStory(derived(object{"rule_pack": pack}), derived(nil)),
			base:    codeBase, want: codeBase + note + " x1",
		},
		{
			name: "generic code relationship story", tool: "get_code_relationship_story",
			absent:  codeStory(derived(nil), derived(nil)),
			present: codeStory(derived(object{"rule_pack": pack}), derived(object{"rule_pack": pack})),
			base:    "Returned 2 result(s).", want: "Returned 2 result(s)." + note + " x2",
		},
		{
			name: "relationship edges", tool: "list_relationship_edges",
			absent:  object{"verb": "LOGS_TO", "edges": []any{plainRow}, "next_cursor": "c"},
			present: object{"verb": "LOGS_TO", "edges": []any{packRow, plainRow}, "next_cursor": "c"},
			base:    "relationship edges (verb: LOGS_TO); 1 edge(s); pass next_cursor as cursor for the next page",
			want:    "relationship edges (verb: LOGS_TO); 2 edge(s); pass next_cursor as cursor for the next page" + note + " x1",
		},
		{
			name: "relationship edges rule_pack_provenance", tool: "list_relationship_edges",
			absent: object{"verb": "LOGS_TO", "edges": []any{plainRow}, "next_cursor": "c"},
			present: object{
				"verb": "LOGS_TO",
				"edges": []any{
					object{"relationship_type": "LOGS_TO", "rule_pack_provenance": pack},
					plainRow,
				},
				"next_cursor": "c",
			},
			base: "relationship edges (verb: LOGS_TO); 1 edge(s); pass next_cursor as cursor for the next page",
			want: "relationship edges (verb: LOGS_TO); 2 edge(s); pass next_cursor as cursor for the next page" + note + " x1",
		},
		{
			name: "citation rows", tool: "build_evidence_citation_packet",
			absent:  object{"coverage": coverage, "citations": []any{object{"provenance": object{"basis": "content"}}}},
			present: object{"coverage": coverage, "citations": []any{object{"provenance": object{"basis": "graph", "rule_pack": pack}}}},
			base:    citationBase, want: citationBase + note + " x1",
		},
		{
			name: "citation packet block", tool: "build_evidence_citation_packet",
			absent:  object{"coverage": coverage},
			present: object{"coverage": coverage, "provenance": object{"rule_pack": pack}},
			base:    citationBase, want: citationBase + note,
		},
		{
			name: "service story counts each edge once", tool: "get_service_story",
			absent: object{"upstream_dependencies": []any{plainRow}, "evidence_graph": object{"edges": []any{plainRow}}},
			present: object{
				"upstream_dependencies": []any{packRow},
				"downstream_consumers":  object{"graph_dependents": []any{packRow}},
				"evidence_graph":        object{"edges": []any{packRow}},
			},
			base: storyBase, want: storyBase + note + " x2",
		},
		{
			name: "service story evidence graph only", tool: "get_service_story",
			absent:  object{},
			present: object{"upstream_dependencies": []any{plainRow}, "evidence_graph": object{"edges": []any{packRow}}},
			base:    storyBase, want: storyBase + note + " x1",
		},
		{
			name: "repository story", tool: "get_repo_story",
			absent:  object{"relationship_overview": object{"relationships": []any{plainRow}}},
			present: object{"relationship_overview": object{"relationships": []any{packRow}}},
			base:    storyBase, want: storyBase + note + " x1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := summarizeToolText(tc.tool, envelopeWith(tc.absent, nil)); got != tc.base {
				t.Errorf("summary without rule_pack = %q\nwant %q", got, tc.base)
			}
			if got := summarizeToolText(tc.tool, envelopeWith(tc.present, nil)); got != tc.want {
				t.Errorf("summary with rule_pack = %q\nwant %q", got, tc.want)
			}
		})
	}
}

// TestRulePackProvenanceStaysBounded proves provenance survives a long coverage
// explanation and that oversized pack fields cannot break the summary bound.
func TestRulePackProvenanceStaysBounded(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("z", 5000)
	got := summarizeToolText("analyze_code_relationships", envelopeWith(map[string]any{
		"relationships": []any{map[string]any{
			"provenance": map[string]any{"truth_state": "heuristic"}, "rule_pack": map[string]any{"name": "s3_logs_to"},
		}},
		"coverage": map[string]any{"missing_edge_reason": "partial", "evidence_explanation": long},
	}, freshTruth()))
	if len(got) > maxSummaryLength || !strings.Contains(got, "rule_pack provenance: s3_logs_to x1") || !strings.Contains(got, "not canonical code truth") {
		t.Errorf("summary (%d bytes) = %q, want the heuristic caveat and provenance within %d bytes", len(got), got, maxSummaryLength)
	}

	huge := map[string]any{"rule_pack": map[string]any{"name": long, "version": long, "truth_level": long}}
	got = summarizeToolText("list_relationship_edges", envelopeWith(map[string]any{
		"verb": "LOGS_TO", "edges": []any{huge}, "has_more": true, "next_cursor": "c",
	}, freshTruth()))
	if len(got) > maxSummaryLength || !strings.Contains(got, "pass next_cursor") {
		t.Errorf("summary (%d bytes) = %q, want the cursor hint within %d bytes", len(got), got, maxSummaryLength)
	}
}
