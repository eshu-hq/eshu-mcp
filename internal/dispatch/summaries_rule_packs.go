// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// maxSummaryRulePacks caps how many packs one summary names; the rest collapse
// into a "+N more" marker.
const maxSummaryRulePacks = 3

// shortDigestLength is how many digest characters a summary shows after the
// algorithm prefix.
const shortDigestLength = 12

// summarizeRulePacksList renders a bounded summary for list_rule_packs
// (GET /api/v0/rule-packs). The continuation hint precedes the pack names so a
// clamp can only cut names, never the hint.
func summarizeRulePacksList(data map[string]any) string {
	if _, ok := data["rule_packs"]; !ok {
		return ""
	}
	rows := mcpMetadataRows(data, "rule_packs")
	pagination := mcpMapField(data, "pagination")

	summary := fmt.Sprintf("Returned %d", len(rows))
	total, ok := optionalIntVal(data, "total_count")
	if !ok {
		total, ok = optionalIntVal(pagination, "total_count")
	}
	if ok {
		summary += fmt.Sprintf(" of %d", total)
	}
	summary += " rule pack(s)"

	if boolVal(data, "truncated") || boolVal(pagination, "has_more") {
		summary += "; truncated"
		if next, ok := optionalIntVal(data, "next_offset"); ok && next > 0 {
			summary += fmt.Sprintf(", pass offset=%d for the next page", next)
		}
	}

	var names []string
	for _, row := range rows {
		label := rulePackLabel(stringVal(row, "name"), stringVal(row, "version"))
		if label == "" {
			continue
		}
		if status := stringVal(row, "status"); status != "" {
			label += " (" + clampField(status) + ")"
		}
		names = append(names, label)
	}
	if list := joinCapped(names, maxSummaryRulePacks); list != "" {
		summary += "; packs: " + list
	}
	return summary + "."
}

// summarizeRulePackDetail renders a bounded summary for describe_rule_pack
// (GET /api/v0/rule-packs/{name}). A count appears only when its field is
// present, so a fields projection never reads as "0 rule(s)".
func summarizeRulePackDetail(data map[string]any) string {
	label := rulePackLabel(stringVal(data, "name"), stringVal(data, "version"))
	if label == "" {
		return ""
	}
	parts := []string{"Rule pack " + label}
	for _, key := range []string{"status", "domain", "source"} {
		if value := stringVal(data, key); value != "" {
			parts = append(parts, key+" "+clampField(value))
		}
	}
	if digest := shortDigest(stringVal(data, "pack_digest")); digest != "" {
		parts = append(parts, "digest "+digest)
	}

	var counts []string
	for _, field := range []struct {
		noun string
		keys []string
	}{
		{"input(s)", []string{"inputs"}},
		{"grant(s)", []string{"grants", "granted_outputs"}},
		{"rule(s)", []string{"rule_count", "rules"}},
	} {
		for _, key := range field.keys {
			if n, ok := memberCount(data[key]); ok {
				counts = append(counts, fmt.Sprintf("%d %s", n, field.noun))
				break
			}
		}
	}
	if len(counts) > 0 {
		parts = append(parts, strings.Join(counts, ", "))
	}

	if decisions := summarizeDecisionCounts(data["decision_counts"]); decisions != "" {
		parts = append(parts, "decisions: "+decisions)
	}
	return strings.Join(parts, "; ") + "."
}

// summarizeDecisionCounts formats decision_counts whether the wire payload
// carries an object ({state: count}) or an array of {decision/state/status/name,
// count} rows (falling back to entry count when rows lack label/count pairs).
func summarizeDecisionCounts(raw any) string {
	switch typed := raw.(type) {
	case map[string]any:
		var decisions []string
		for _, key := range slices.Sorted(maps.Keys(typed)) {
			if n, ok := optionalIntVal(typed, key); ok {
				decisions = append(decisions, fmt.Sprintf("%s %d", clampField(key), n))
			}
		}
		return joinCapped(decisions, maxSummaryRulePacks)
	case []any:
		if len(typed) == 0 {
			return ""
		}
		byLabel := map[string]int{}
		for _, item := range typed {
			row, ok := item.(map[string]any)
			if !ok {
				continue
			}
			label := firstDecisionLabel(row)
			n, hasCount := optionalIntVal(row, "count")
			if label != "" && hasCount {
				byLabel[label] += n
			}
		}
		if len(byLabel) > 0 {
			decisions := make([]string, 0, len(byLabel))
			for _, label := range slices.Sorted(maps.Keys(byLabel)) {
				decisions = append(decisions, fmt.Sprintf("%s %d", clampField(label), byLabel[label]))
			}
			return joinCapped(decisions, maxSummaryRulePacks)
		}
		return fmt.Sprintf("%d entry(s)", len(typed))
	default:
		return ""
	}
}

func firstDecisionLabel(row map[string]any) string {
	for _, key := range []string{"decision", "state", "status", "kind", "name"} {
		if value := stringVal(row, key); value != "" {
			return value
		}
	}
	return ""
}

// memberCount counts the members of a field whose shape the wire contract
// leaves open: a number is the count itself, an array counts its elements, and
// an object counts its entries, with array entries counted by length (so
// {"edge_types": [a, b], "labels": [c]} is 3).
func memberCount(value any) (int, bool) {
	switch typed := value.(type) {
	case float64:
		return int(typed), true
	case []any:
		return len(typed), true
	case map[string]any:
		total := 0
		for _, member := range typed {
			if list, ok := member.([]any); ok {
				total += len(list)
			} else {
				total++
			}
		}
		return total, true
	default:
		return 0, false
	}
}

// shortDigest keeps the algorithm prefix and the first characters of a digest.
func shortDigest(digest string) string {
	algorithm, hash, found := strings.Cut(strings.TrimSpace(digest), ":")
	if !found {
		algorithm, hash = "", algorithm
	} else {
		algorithm = clampField(algorithm) + ":"
	}
	if len(hash) > shortDigestLength {
		hash = hash[:shortDigestLength]
	}
	return algorithm + hash
}

// rulePackLabel renders name@version, or name alone without a version.
func rulePackLabel(name, version string) string {
	name, version = clampField(name), clampField(version)
	if name == "" || version == "" {
		return name
	}
	return name + "@" + version
}

// joinCapped joins at most limit items, counting the rest as "+N more".
func joinCapped(items []string, limit int) string {
	if len(items) <= limit {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(items[:limit], ", "), len(items)-limit)
}

// rulePackProvenance names the rule packs that produced the given rows and how
// many rows each one produced, most rows first and then by name. It returns ""
// when no row carries rule_pack provenance, so summaries of other rows do not
// change.
func rulePackProvenance(rows []map[string]any) string {
	rowCounts := map[string]int{}
	for _, row := range rows {
		if label := rulePackProvenanceLabel(row); label != "" {
			rowCounts[label]++
		}
	}
	if len(rowCounts) == 0 {
		return ""
	}
	labels := slices.SortedFunc(maps.Keys(rowCounts), func(a, b string) int {
		if rowCounts[a] != rowCounts[b] {
			return rowCounts[b] - rowCounts[a]
		}
		return strings.Compare(a, b)
	})
	for i, label := range labels {
		labels[i] = fmt.Sprintf("%s x%d", label, rowCounts[label])
	}
	return "rule_pack provenance: " + joinCapped(labels, maxSummaryRulePacks)
}

// rulePackProvenanceLabel reads one row's ProvenanceRulePack block. rule_pack
// may be an object or a plain pack name with sibling rule_pack_version and
// truth_level; rule_pack_provenance is accepted only as an object. Precedence
// is provenance.rule_pack, then row.rule_pack, then
// provenance.rule_pack_provenance, then row.rule_pack_provenance, so a flat
// rule_pack keeps its label when a nested structured block is also present.
func rulePackProvenanceLabel(row map[string]any) string {
	holders := []map[string]any{mcpMapField(row, "provenance"), row}
	for _, holder := range holders {
		if label := rulePackFieldLabel(holder); label != "" {
			return label
		}
	}
	for _, holder := range holders {
		if label := rulePackProvenanceFieldLabel(holder); label != "" {
			return label
		}
	}
	return ""
}

// rulePackFieldLabel reads rule_pack from one holder map as an object or as a
// plain pack name with sibling rule_pack_version and truth_level.
func rulePackFieldLabel(holder map[string]any) string {
	block, isObject := holder["rule_pack"].(map[string]any)
	if !isObject {
		if _, isName := holder["rule_pack"].(string); isName {
			block = holder
		} else {
			return ""
		}
	}
	return formatRulePackProvenanceLabel(block, isObject)
}

// rulePackProvenanceFieldLabel reads rule_pack_provenance from one holder map.
// The field is accepted only as an object.
func rulePackProvenanceFieldLabel(holder map[string]any) string {
	provenance, ok := holder["rule_pack_provenance"].(map[string]any)
	if !ok {
		return ""
	}
	return formatRulePackProvenanceLabel(provenance, true)
}

// formatRulePackProvenanceLabel renders name@version (truth_level) from a
// ProvenanceRulePack object or from a flat holder whose pack name lives in
// rule_pack. A flat holder's own name and version belong to the row.
func formatRulePackProvenanceLabel(block map[string]any, isObject bool) string {
	name := stringVal(block, "name")
	if !isObject || name == "" {
		name = stringVal(block, "rule_pack")
	}
	version := stringVal(block, "rule_pack_version")
	if isObject && version == "" {
		version = stringVal(block, "version")
	}
	label := rulePackLabel(name, version)
	if label == "" {
		return ""
	}
	if truth := stringVal(block, "truth_level"); truth != "" {
		label += " (" + clampField(truth) + ")"
	}
	return label
}

// storyRelationshipRows returns the relationship rows of a service, workload,
// or repository story. The evidence graph repeats the dependency edges, so it
// is read only when no other list carries rule_pack provenance.
func storyRelationshipRows(data map[string]any) []map[string]any {
	rows := slices.Concat(
		mcpMetadataRows(data, "upstream_dependencies"),
		mcpMetadataRows(mcpMapField(data, "downstream_consumers"), "graph_dependents"),
		mcpMetadataRows(mcpMapField(data, "relationship_overview"), "relationships"),
	)
	if rulePackProvenance(rows) != "" {
		return rows
	}
	return mcpMetadataRows(mcpMapField(data, "evidence_graph"), "edges")
}

// appendRulePackProvenance adds the rule_pack provenance of rows to summary,
// falling back to a block on the response itself. It returns summary unchanged
// when neither carries one.
func appendRulePackProvenance(summary string, data map[string]any, rows []map[string]any) string {
	note := rulePackProvenance(rows)
	if note == "" {
		if label := rulePackProvenanceLabel(data); label != "" {
			note = "rule_pack provenance: " + label
		}
	}
	if note == "" {
		return summary
	}
	return summary + "; " + note
}
