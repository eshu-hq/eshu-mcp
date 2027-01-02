// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// maxDossierSectionDepth bounds how deeply nested slice sections are scanned
// inside a composite dossier payload (e.g. "api_surface.endpoints" or
// "candidate_buckets.active").
const maxDossierSectionDepth = 3

// dossierTrimEligibleTools names composite dossier, story, context, and
// investigation tools whose over-budget payloads may safely trim their largest
// slice sections down to whole rows with explicit omission metadata when exact
// list pagination does not apply. Cursor-paged list tools (including
// get_ecosystem_dependency_graph) and search tools are deliberately excluded so
// they keep their fail-closed contracts.
var dossierTrimEligibleTools = map[string]bool{
	"correlate_cve_end_to_end":          true,
	"explain_dependency_path":           true,
	"explain_supply_chain_impact":       true,
	"find_cross_repo_dead_code":         true,
	"get_collector_readiness":           true,
	"get_devsecops_posture":             true,
	"get_entity_context":                true,
	"get_incident_context":              true,
	"get_kubernetes_topology":           true,
	"get_repo_context":                  true,
	"get_repo_story":                    true,
	"get_repo_working_context":          true,
	"get_repository_stats":              true,
	"get_security_remediation_progress": true,
	"get_service_context":               true,
	"get_service_story":                 true,
	"get_workload_context":              true,
	"get_workload_story":                true,
	"investigate_code_divergence":       true,
	"investigate_contract_impact":       true,
	"investigate_dead_code":             true,
	"investigate_deployment_config":     true,
	"investigate_host_blast_radius":     true,
	"investigate_resource":              true,
	"investigate_service":               true,
	"trace_deployment_chain":            true,
}

// nonTrimmableDossierKeys names truth, warning, and control keys that dossier
// budget trimming never drops so honesty metadata survives intact.
var nonTrimmableDossierKeys = map[string]bool{
	"budget_page":            true,
	"budget_trimmed":         true,
	"errors":                 true,
	"limitations":            true,
	"missing_evidence":       true,
	"omissions":              true,
	"pagination":             true,
	"recommended_next_calls": true,
	"response_hints":         true,
	"warnings":               true,
}

type dossierSection struct {
	path         []string
	dottedPath   string
	rows         []any
	kept         int
	currentBytes int
}

type trimmedDossierSection struct {
	section   string
	returned  int
	available int
}

// trimDossierToBudget trims the largest slice sections of an eligible
// composite dossier response down to whole rows until the serialized single-copy
// result fits within budget. It records explicit budget_trimmed, truncated, and
// truth.omissions metadata. It reports false when the tool is not an eligible
// dossier, has no trimmable slices, or still exceeds budget after trimming all
// trimmable sections; the caller then returns mcp_response_over_budget.
func trimDossierToBudget(result *Result, toolName string, budget int) (budgetPage, bool) {
	if result == nil || result.IsError || result.Envelope == nil || result.Envelope.Error != nil {
		return budgetPage{}, false
	}
	if !dossierTrimEligibleTools[toolName] {
		return budgetPage{}, false
	}
	data, ok := result.Envelope.Data.(map[string]any)
	if !ok || data == nil {
		return budgetPage{}, false
	}
	sections := collectDossierSections(data, nil, 0)
	if len(sections) == 0 {
		return budgetPage{}, false
	}

	mode := resultshape.OrDual(result.Shape)
	buildResult := func() (*Result, []trimmedDossierSection, int) {
		candData, trimmed := materializeDossierData(data, sections, budget)
		env := wrapDossierTrimmedEnvelope(result.Envelope, candData, trimmed)
		cand := &Result{
			Value:        env,
			Envelope:     env,
			ToolName:     toolName,
			Shape:        mode,
			ResourceOnly: mode == resultshape.Dual,
		}
		return cand, trimmed, estimateResponseBytes(cand)
	}

	var lastTrimmed *dossierSection
	prevLen := 0
	fitted := false
	for {
		target := largestActiveDossierSection(sections)
		if target == nil {
			break
		}
		prevLen = target.kept
		nextLen := target.kept / 2
		target.kept = nextLen
		target.currentBytes = jsonSliceBytes(target.rows[:nextLen])
		lastTrimmed = target

		_, _, size := buildResult()
		if size > 0 && size <= budget {
			fitted = true
			break
		}
	}
	if !fitted {
		return budgetPage{}, false
	}

	// Refine the last trimmed section with binary search to retain the maximum
	// number of whole rows that still fit within budget.
	if lastTrimmed != nil && prevLen-lastTrimmed.kept > 1 {
		lo, hi := lastTrimmed.kept, prevLen
		for hi-lo > 1 {
			mid := lo + (hi-lo)/2
			lastTrimmed.kept = mid
			_, _, size := buildResult()
			if size > 0 && size <= budget {
				lo = mid
			} else {
				hi = mid
			}
		}
		lastTrimmed.kept = lo
	}

	finalResult, trimmed, finalBytes := buildResult()
	if finalBytes <= 0 || finalBytes > budget || len(trimmed) == 0 {
		return budgetPage{}, false
	}
	totalKeptAll := 0
	for _, sec := range sections {
		totalKeptAll += sec.kept
	}
	if totalKeptAll == 0 {
		return budgetPage{}, false
	}
	var totalReturned, totalAvailable int
	for _, sec := range trimmed {
		totalReturned += sec.returned
		totalAvailable += sec.available
	}
	return budgetPage{
		result:          finalResult,
		rowsReturned:    totalReturned,
		rowsAvail:       totalAvailable,
		sectionsTrimmed: len(trimmed),
		bytes:           finalBytes,
	}, true
}

func collectDossierSections(obj map[string]any, prefix []string, depth int) []*dossierSection {
	if obj == nil || depth >= maxDossierSectionDepth {
		return nil
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []*dossierSection
	for _, key := range keys {
		if nonTrimmableDossierKeys[key] {
			continue
		}
		val := obj[key]
		path := make([]string, len(prefix)+1)
		copy(path, prefix)
		path[len(prefix)] = key

		switch typed := val.(type) {
		case []any:
			if len(typed) == 0 {
				continue
			}
			out = append(out, &dossierSection{
				path:         path,
				dottedPath:   strings.Join(path, "."),
				rows:         typed,
				kept:         len(typed),
				currentBytes: jsonSliceBytes(typed),
			})
		case map[string]any:
			out = append(out, collectDossierSections(typed, path, depth+1)...)
		}
	}
	return out
}

func largestActiveDossierSection(sections []*dossierSection) *dossierSection {
	var best *dossierSection
	for _, sec := range sections {
		if sec.kept <= 0 {
			continue
		}
		if best == nil || sec.currentBytes > best.currentBytes ||
			(sec.currentBytes == best.currentBytes && sec.dottedPath < best.dottedPath) {
			best = sec
		}
	}
	return best
}

func jsonSliceBytes(rows []any) int {
	if len(rows) == 0 {
		return 2 // "[]"
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return 0
	}
	return len(encoded)
}

func materializeDossierData(orig map[string]any, sections []*dossierSection, budget int) (map[string]any, []trimmedDossierSection) {
	out := maps.Clone(orig)
	var trimmed []trimmedDossierSection
	for _, sec := range sections {
		if sec.kept == len(sec.rows) {
			continue
		}
		keptSlice := make([]any, sec.kept)
		copy(keptSlice, sec.rows[:sec.kept])
		setNestedCopyOnWrite(out, sec.path, keptSlice)
		trimmed = append(trimmed, trimmedDossierSection{
			section:   sec.dottedPath,
			returned:  sec.kept,
			available: len(sec.rows),
		})
	}
	sort.Slice(trimmed, func(i, j int) bool {
		return trimmed[i].section < trimmed[j].section
	})
	if len(trimmed) > 0 {
		metaSections := make([]any, 0, len(trimmed))
		for _, sec := range trimmed {
			metaSections = append(metaSections, map[string]any{
				"section":   sec.section,
				"returned":  sec.returned,
				"available": sec.available,
				"omitted":   sec.available - sec.returned,
			})
		}
		out["truncated"] = true
		out["budget_trimmed"] = map[string]any{
			"reason":       budgetPageReason,
			"budget_bytes": budget,
			"sections":     metaSections,
		}
	}
	return out, trimmed
}

func setNestedCopyOnWrite(root map[string]any, path []string, value any) {
	if len(path) == 0 {
		return
	}
	cur := root
	for _, key := range path[:len(path)-1] {
		next, ok := cur[key].(map[string]any)
		if !ok || next == nil {
			return
		}
		cloned := maps.Clone(next)
		cur[key] = cloned
		cur = cloned
	}
	cur[path[len(path)-1]] = value
}

func wrapDossierTrimmedEnvelope(orig *ResponseEnvelope, trimmedData map[string]any, trimmed []trimmedDossierSection) *ResponseEnvelope {
	var truth *TruthEnvelope
	if orig.Truth != nil {
		copied := *orig.Truth
		copied.Truncated = true
		omissions := append([]TruthOmission(nil), copied.Omissions...)
		for _, sec := range trimmed {
			omissions = append(omissions, TruthOmission{
				Section: sec.section,
				Detail:  fmt.Sprintf("%s: kept %d of %d rows", budgetPageReason, sec.returned, sec.available),
				Total:   sec.available,
			})
		}
		copied.Omissions = omissions
		truth = &copied
	}
	return &ResponseEnvelope{Data: trimmedData, Truth: truth, Error: orig.Error}
}
