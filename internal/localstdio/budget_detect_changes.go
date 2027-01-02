// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"fmt"
	"maps"
	"strings"

	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

type symbolNestedOmission struct {
	callersTrimmed bool
	callersTotal   int
	testsTrimmed   bool
	testsTotal     int
}

type detectChangesNestedTrim struct {
	symbols   []any
	omissions []symbolNestedOmission
}

func (n detectChangesNestedTrim) prefix(k int) detectChangesNestedTrim {
	if k <= 0 || len(n.symbols) == 0 {
		return detectChangesNestedTrim{}
	}
	if k > len(n.symbols) {
		k = len(n.symbols)
	}
	return detectChangesNestedTrim{
		symbols:   n.symbols[:k],
		omissions: n.omissions[:k],
	}
}

func (n detectChangesNestedTrim) summary() (bool, int, bool, int) {
	var callersTrimmed, testsTrimmed bool
	var callersTotal, testsTotal int
	for _, om := range n.omissions {
		if om.callersTrimmed {
			callersTrimmed = true
			callersTotal += om.callersTotal
		}
		if om.testsTrimmed {
			testsTrimmed = true
			testsTotal += om.testsTotal
		}
	}
	return callersTrimmed, callersTotal, testsTrimmed, testsTotal
}

type detectChangesCutState struct {
	symbols     []any
	hasSymbols  bool
	origSymbols int
	nested      detectChangesNestedTrim
	tests       []any
	hasTests    bool
	origTests   int
	files       []any
	hasFiles    bool
	origFiles   int
	baseOffset  int
}

// trimDetectChangesEnvelope progressively trims detect_changes payloads to fit
// strictly within opts.ByteBudget while preserving required metadata (store,
// file_list_truth, risk, risk_reasons, summary), schema validity, and explicit
// truth omissions. Only returns ok=false when even the minimal empty-lists
// metadata envelope exceeds opts.ByteBudget.
func trimDetectChangesEnvelope(
	env wirecontract.ResponseEnvelope,
	opts RenderOptions,
) (ToolResult, int, bool, error) {
	dataMap, err := toJSONObject(env.Data)
	if err != nil || dataMap == nil {
		return ToolResult{}, 0, false, nil
	}

	symbols, hasSymbols := sliceFromAny(dataMap["changed_symbols"])
	affectedTests, hasTests := sliceFromAny(dataMap["affected_tests"])
	changedFiles, hasFiles := sliceFromAny(dataMap["changed_files"])
	baseOffset, _ := intFromAny(dataMap["offset"])

	origSymbols := len(symbols)
	origTests := len(affectedTests)
	origFiles := len(changedFiles)

	eval := func(
		syms []any,
		nested detectChangesNestedTrim,
		tests []any,
		files []any,
	) (ToolResult, int, error) {
		candidate := buildDetectChangesCutEnvelope(env, dataMap, detectChangesCutState{
			symbols:     syms,
			hasSymbols:  hasSymbols,
			origSymbols: origSymbols,
			nested:      nested,
			tests:       tests,
			hasTests:    hasTests,
			origTests:   origTests,
			files:       files,
			hasFiles:    hasFiles,
			origFiles:   origFiles,
			baseOffset:  baseOffset,
		})
		return buildToolResult(ToolDetectChanges, candidate, opts)
	}

	// Step 1: trim changed_symbols prefix (k >= 1) while keeping nested callers,
	// top-level affected_tests, and changed_files intact.
	if origSymbols > 1 {
		if res, size, ok, searchErr := searchTrimPrefix(1, origSymbols-1, func(k int) (ToolResult, int, error) {
			return eval(symbols[:k], detectChangesNestedTrim{}, affectedTests, changedFiles)
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
	}

	// Step 2a: trim per-symbol callers and affected_tests inside changed_symbols.
	maxNested := maxSymbolNestedLen(symbols)
	if maxNested > 0 {
		if res, size, ok, searchErr := searchTrimPrefix(0, maxNested-1, func(capLen int) (ToolResult, int, error) {
			trimmed := trimSymbolNestedSlices(symbols, capLen)
			return eval(trimmed.symbols, trimmed, affectedTests, changedFiles)
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
	}

	stripped := trimSymbolNestedSlices(symbols, 0)
	if origSymbols > 1 {
		if res, size, ok, searchErr := searchTrimPrefix(1, origSymbols-1, func(k int) (ToolResult, int, error) {
			p := stripped.prefix(k)
			return eval(p.symbols, p, affectedTests, changedFiles)
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
	}

	// Step 2b: trim top-level affected_tests (0..origTests-1) with stripped
	// changed_symbols and intact changed_files.
	if origTests > 0 {
		if res, size, ok, searchErr := searchTrimPrefix(0, origTests-1, func(t int) (ToolResult, int, error) {
			return eval(stripped.symbols, stripped, affectedTests[:t], changedFiles)
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
		if origSymbols > 0 {
			if res, size, ok, searchErr := searchTrimPrefix(0, origSymbols-1, func(k int) (ToolResult, int, error) {
				p := stripped.prefix(k)
				return eval(p.symbols, p, []any{}, changedFiles)
			}, opts.ByteBudget); searchErr != nil {
				return ToolResult{}, 0, false, searchErr
			} else if ok {
				return res, size, true, nil
			}
		}
	}

	// Step 2c: trim changed_files (0..origFiles-1) with affected_tests empty.
	if origFiles > 0 {
		if res, size, ok, searchErr := searchTrimPrefix(0, origFiles-1, func(f int) (ToolResult, int, error) {
			return eval(stripped.symbols, stripped, []any{}, changedFiles[:f])
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
		if origSymbols > 1 {
			p1 := stripped.prefix(1)
			if res, size, ok, searchErr := searchTrimPrefix(0, origFiles-1, func(f int) (ToolResult, int, error) {
				return eval(p1.symbols, p1, []any{}, changedFiles[:f])
			}, opts.ByteBudget); searchErr != nil {
				return ToolResult{}, 0, false, searchErr
			} else if ok {
				return res, size, true, nil
			}
		}
	}

	// Step 2d: re-try changed_symbols binary search 0..origSymbols-1 with both
	// affected_tests and changed_files empty (includes minimal k=0 metadata view).
	if origSymbols > 0 {
		if res, size, ok, searchErr := searchTrimPrefix(0, origSymbols-1, func(k int) (ToolResult, int, error) {
			p := stripped.prefix(k)
			return eval(p.symbols, p, []any{}, []any{})
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
	}

	// Final check: minimal empty-lists metadata envelope when origSymbols == 0.
	if origSymbols == 0 {
		if res, size, evalErr := eval([]any{}, detectChangesNestedTrim{}, []any{}, []any{}); evalErr != nil {
			return ToolResult{}, 0, false, evalErr
		} else if size <= opts.ByteBudget {
			return res, size, true, nil
		}
	}
	return ToolResult{}, 0, false, nil
}

func searchTrimPrefix(
	lo int,
	hi int,
	eval func(int) (ToolResult, int, error),
	byteBudget int,
) (ToolResult, int, bool, error) {
	bestFound := false
	var bestRes ToolResult
	bestLen := 0

	for lo <= hi {
		mid := lo + (hi-lo)/2
		res, size, err := eval(mid)
		if err != nil {
			return ToolResult{}, 0, false, err
		}
		if size <= byteBudget {
			bestFound = true
			bestRes = res
			bestLen = size
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return bestRes, bestLen, bestFound, nil
}

func maxSymbolNestedLen(symbols []any) int {
	maxLen := 0
	for _, rawSym := range symbols {
		symMap, ok := rawSym.(map[string]any)
		if !ok {
			continue
		}
		if callers, ok := sliceFromAny(symMap["callers"]); ok && len(callers) > maxLen {
			maxLen = len(callers)
		}
		if symTests, ok := sliceFromAny(symMap["affected_tests"]); ok && len(symTests) > maxLen {
			maxLen = len(symTests)
		}
	}
	return maxLen
}

func trimSymbolNestedSlices(symbols []any, maxLen int) detectChangesNestedTrim {
	out := make([]any, len(symbols))
	omissions := make([]symbolNestedOmission, len(symbols))
	for i, rawSym := range symbols {
		symMap, ok := rawSym.(map[string]any)
		if !ok {
			out[i] = rawSym
			continue
		}
		cloned := maps.Clone(symMap)
		var om symbolNestedOmission
		trimmedThis := false
		if callers, ok := sliceFromAny(symMap["callers"]); ok && len(callers) > maxLen {
			cloned["callers"] = nonNilAnySlice(callers[:maxLen])
			trimmedThis = true
			om.callersTrimmed = true
			symTotal := len(callers)
			if tc, hasTotal := intFromAny(symMap["total_callers"]); hasTotal && tc > symTotal {
				symTotal = tc
			}
			om.callersTotal = symTotal
		}
		if symTests, ok := sliceFromAny(symMap["affected_tests"]); ok && len(symTests) > maxLen {
			cloned["affected_tests"] = nonNilAnySlice(symTests[:maxLen])
			trimmedThis = true
			om.testsTrimmed = true
			om.testsTotal = len(symTests)
		}
		if trimmedThis {
			cloned["callers_truncated"] = true
		}
		out[i] = cloned
		omissions[i] = om
	}
	return detectChangesNestedTrim{
		symbols:   out,
		omissions: omissions,
	}
}

func buildDetectChangesCutEnvelope(
	orig wirecontract.ResponseEnvelope,
	dataMap map[string]any,
	cut detectChangesCutState,
) wirecontract.ResponseEnvelope {
	clonedData := maps.Clone(dataMap)
	symbolsTrimmed := cut.hasSymbols && len(cut.symbols) < cut.origSymbols
	testsTrimmed := cut.hasTests && len(cut.tests) < cut.origTests
	filesTrimmed := cut.hasFiles && len(cut.files) < cut.origFiles

	if cut.hasSymbols {
		clonedData["changed_symbols"] = nonNilAnySlice(cut.symbols)
		if _, hasCount := clonedData["count"]; hasCount {
			clonedData["count"] = len(cut.symbols)
		}
	}
	if cut.hasTests {
		clonedData["affected_tests"] = nonNilAnySlice(cut.tests)
	}
	if cut.hasFiles {
		clonedData["changed_files"] = nonNilAnySlice(cut.files)
	}

	clonedData["truncated"] = true
	if symbolsTrimmed {
		nextOffset := cut.baseOffset + len(cut.symbols)
		if nextOffset >= 1 {
			clonedData["next_offset"] = nextOffset
		} else {
			delete(clonedData, "next_offset")
		}
	}

	var truth wirecontract.TruthEnvelope
	if orig.Truth != nil {
		truth = *orig.Truth
		truth.Omissions = dedupeTruthOmissions(orig.Truth.Omissions)
	} else {
		truth.Capability = "localgraph." + ToolDetectChanges
		truth.Profile = wirecontract.ProfileLocalLightweight
		truth.Basis = wirecontract.TruthBasisSemanticFacts
		truth.Freshness = wirecontract.TruthFreshness{State: wirecontract.FreshnessUnavailable}
	}
	if truth.Basis == "" {
		truth.Basis = wirecontract.TruthBasisSemanticFacts
	}
	truth.Truncated = true
	if truth.Level != wirecontract.TruthLevelFallback {
		truth.Level = wirecontract.TruthLevelPartial
	}

	var trimmedSections []string
	if symbolsTrimmed {
		omissionTotal := cut.origSymbols
		if dataTotal, ok := intFromAny(dataMap["total"]); ok && dataTotal > omissionTotal {
			omissionTotal = dataTotal
		}
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "changed_symbols",
			Detail:  "response_byte_budget",
			Total:   omissionTotal,
		}, false)
		trimmedSections = append(trimmedSections, fmt.Sprintf("changed_symbols(%d/%d)", len(cut.symbols), cut.origSymbols))
	}
	callersTrimmed, callersTotal, symTestsTrimmed, symTestsTotal := cut.nested.summary()
	if callersTrimmed && len(cut.symbols) > 0 {
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "changed_symbols.callers",
			Detail:  "response_byte_budget",
			Total:   callersTotal,
		}, false)
		trimmedSections = append(trimmedSections, "changed_symbols.callers")
	}
	if symTestsTrimmed && len(cut.symbols) > 0 {
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "changed_symbols.affected_tests",
			Detail:  "response_byte_budget",
			Total:   symTestsTotal,
		}, false)
		trimmedSections = append(trimmedSections, "changed_symbols.affected_tests")
	}
	if testsTrimmed {
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "affected_tests",
			Detail:  "response_byte_budget",
			Total:   cut.origTests,
		}, false)
		trimmedSections = append(trimmedSections, fmt.Sprintf("affected_tests(%d/%d)", len(cut.tests), cut.origTests))
	}
	if filesTrimmed {
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "changed_files",
			Detail:  "response_byte_budget",
			Total:   cut.origFiles,
		}, false)
		trimmedSections = append(trimmedSections, fmt.Sprintf("changed_files(%d/%d)", len(cut.files), cut.origFiles))
	}

	budgetNote := "response trimmed to fit MCP byte budget"
	if len(trimmedSections) > 0 {
		budgetNote = "response trimmed (" + strings.Join(trimmedSections, ", ") + ") to fit MCP byte budget"
	}
	if existing := strings.TrimSpace(truth.Reason); existing != "" {
		truth.Reason = existing + "; " + budgetNote
	} else {
		truth.Reason = budgetNote
	}

	return wirecontract.ResponseEnvelope{
		Data:  clonedData,
		Truth: &truth,
		Error: orig.Error,
	}
}

func nonNilAnySlice(in []any) []any {
	if len(in) == 0 {
		return []any{}
	}
	return in
}
