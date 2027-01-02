// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func buildOversizedDetectChangesEnvelope(
	numFiles int,
	numTests int,
	numSymbols int,
	callersPerSymbol int,
	testsPerSymbol int,
) wirecontract.ResponseEnvelope {
	longPkg := "internal/platform/enterprise/subsystem/workflow/orchestrator"
	hash := strings.Repeat("a", 64)

	changedFiles := make([]localquery.ChangedFile, numFiles)
	for i := range changedFiles {
		changedFiles[i] = localquery.ChangedFile{
			Path:   fmt.Sprintf("%s/module_%03d/handler_%03d.go", longPkg, i/10, i),
			Status: "modified",
			Ranges: []localquery.LineRange{{Start: 10, End: 45}, {Start: 80, End: 120}},
		}
	}

	affectedTests := make([]localquery.SymbolRecord, numTests)
	for i := range affectedTests {
		affectedTests[i] = localquery.SymbolRecord{
			UID:         fmt.Sprintf("%s/test_suite_%03d_test.go:function:TestWorkflowDispatch%03d", longPkg, i, i),
			Path:        fmt.Sprintf("%s/test_suite_%03d_test.go", longPkg, i),
			Name:        fmt.Sprintf("TestWorkflowDispatch%03d", i),
			Qualified:   fmt.Sprintf("github.com/eshu-hq/eshu/%s.TestWorkflowDispatch%03d", longPkg, i),
			Kind:        "function",
			Language:    "go",
			Extractor:   localsqlite.ExtractorGoAST,
			Exported:    true,
			IsTest:      true,
			StartLine:   10 + i,
			EndLine:     40 + i,
			Signature:   fmt.Sprintf("func TestWorkflowDispatch%03d(t *testing.T)", i),
			ModulePath:  longPkg,
			ContentHash: hash,
		}
	}

	changedSymbols := make([]localquery.ChangedSymbolImpact, numSymbols)
	for i := range changedSymbols {
		callers := make([]localquery.TraversalHit, callersPerSymbol)
		for j := range callers {
			callers[j] = localquery.TraversalHit{
				Symbol: localquery.SymbolRecord{
					UID:         fmt.Sprintf("%s/caller_%03d_%03d.go:function:InvokeHandler%03d", longPkg, i, j, j),
					Path:        fmt.Sprintf("%s/caller_%03d_%03d.go", longPkg, i, j),
					Name:        fmt.Sprintf("InvokeHandler%03d", j),
					Qualified:   fmt.Sprintf("github.com/eshu-hq/eshu/%s.InvokeHandler%03d", longPkg, j),
					Kind:        "function",
					Language:    "go",
					Extractor:   localsqlite.ExtractorGoAST,
					Exported:    true,
					StartLine:   15 + j,
					EndLine:     45 + j,
					Signature:   fmt.Sprintf("func InvokeHandler%03d(ctx context.Context, req *DispatchRequest, opts ...CallOption) (*DispatchResponse, error)", j),
					ModulePath:  longPkg,
					ContentHash: hash,
				},
				Depth:            1 + (j % 3),
				ResolutionMethod: localsqlite.ResolutionImportBinding,
				CallLine:         20 + j,
			}
		}
		symTests := make([]localquery.TraversalHit, testsPerSymbol)
		for j := range symTests {
			symTests[j] = localquery.TraversalHit{
				Symbol: localquery.SymbolRecord{
					UID:         fmt.Sprintf("%s/sym_test_%03d_%03d_test.go:function:TestCaller%03d", longPkg, i, j, j),
					Path:        fmt.Sprintf("%s/sym_test_%03d_%03d_test.go", longPkg, i, j),
					Name:        fmt.Sprintf("TestCaller%03d", j),
					Qualified:   fmt.Sprintf("github.com/eshu-hq/eshu/%s.TestCaller%03d", longPkg, j),
					Kind:        "function",
					Language:    "go",
					Extractor:   localsqlite.ExtractorGoAST,
					Exported:    true,
					IsTest:      true,
					StartLine:   5 + j,
					EndLine:     25 + j,
					Signature:   fmt.Sprintf("func TestCaller%03d(t *testing.T)", j),
					ModulePath:  longPkg,
					ContentHash: hash,
				},
				Depth:            1,
				ResolutionMethod: localsqlite.ResolutionImportBinding,
				CallLine:         12 + j,
			}
		}
		changedSymbols[i] = localquery.ChangedSymbolImpact{
			Symbol: localquery.SymbolRecord{
				UID:         fmt.Sprintf("%s/changed_%03d.go:function:ExecuteChange%03d", longPkg, i, i),
				Path:        fmt.Sprintf("%s/changed_%03d.go", longPkg, i),
				Name:        fmt.Sprintf("ExecuteChange%03d", i),
				Qualified:   fmt.Sprintf("github.com/eshu-hq/eshu/%s.ExecuteChange%03d", longPkg, i),
				Kind:        "function",
				Language:    "go",
				Extractor:   localsqlite.ExtractorGoAST,
				Exported:    true,
				StartLine:   10 + i,
				EndLine:     50 + i,
				Signature:   fmt.Sprintf("func ExecuteChange%03d(ctx context.Context, payload []byte) error", i),
				ModulePath:  longPkg,
				ContentHash: hash,
			},
			Callers:          callers,
			AffectedTests:    symTests,
			TotalCallers:     callersPerSymbol + testsPerSymbol,
			CallersTruncated: false,
		}
	}

	return wirecontract.ResponseEnvelope{
		Data: localquery.DetectChangesData{
			Store:          localquery.StoreKindSQLite,
			FileListTruth:  localquery.FileListTruthExact,
			BaseRef:        "HEAD~3",
			Staged:         false,
			Risk:           localquery.RiskHigh,
			RiskReasons:    []string{"high caller fan-in across modules"},
			Summary:        localquery.DetectChangesSummary{ChangedFilesCount: numFiles, ChangedSymbolsCount: numSymbols, TotalCallersCount: numSymbols * callersPerSymbol, AffectedTestsCount: numTests, ExportedTouched: numSymbols},
			ChangedFiles:   changedFiles,
			ChangedSymbols: changedSymbols,
			AffectedTests:  affectedTests,
			Count:          numSymbols,
			Total:          numSymbols,
			Limit:          50,
			Offset:         0,
			Truncated:      false,
		},
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelDerived,
			Capability: "localgraph." + ToolDetectChanges,
			Profile:    wirecontract.ProfileLocalLightweight,
			Basis:      wirecontract.TruthBasisSemanticFacts,
			Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh},
			Reason:     "git diff changed_files list is exact; call-graph blast radius is derived from go/ast",
		},
	}
}

func TestDetectChangesBudgetResilienceHugeNonCompactDiff(t *testing.T) {
	t.Parallel()

	// 200 KiB+ non-compact detect_changes response:
	// 400 changed_files, 150 affected_tests, and 1 huge changed_symbols[0] with 50 callers + 10 nested tests.
	env := buildOversizedDetectChangesEnvelope(400, 150, 1, 50, 10)
	rawOrig, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("json.Marshal(orig): %v", err)
	}
	if len(rawOrig) < 150*1024 {
		t.Fatalf("fixture size = %d bytes, want > 150 KiB", len(rawOrig))
	}

	dcSchema := mustParseEmbeddedSchema(t, codegraph.DetectChangesSchemaJSON())
	dcRespDef := mustSchemaDef(t, dcSchema, "response")

	for _, tc := range []struct {
		name    string
		shape   resultshape.Mode
		compact bool
	}{
		{name: "structured_non_compact", shape: resultshape.Structured, compact: false},
		{name: "structured_compact", shape: resultshape.Structured, compact: true},
		{name: "dual_non_compact", shape: resultshape.Dual, compact: false},
		{name: "dual_compact", shape: resultshape.Dual, compact: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, cut, rawLen, renderErr := RenderEnvelope(ToolDetectChanges, env, RenderOptions{
				Shape:      tc.shape,
				Compact:    tc.compact,
				ByteBudget: DefaultResponseByteBudget,
			})
			if renderErr != nil {
				t.Fatalf("RenderEnvelope(%s) error = %v", tc.name, renderErr)
			}
			if !cut || res.IsError {
				t.Fatalf("RenderEnvelope(%s) = cut=%v isErr=%v len=%d, want trimmed non-error response", tc.name, cut, res.IsError, rawLen)
			}
			if rawLen > DefaultResponseByteBudget {
				t.Fatalf("RenderEnvelope(%s) len = %d, exceeds %d", tc.name, rawLen, DefaultResponseByteBudget)
			}

			sc := mustEnvelope(t, res.StructuredContent)
			if sc.Data == nil {
				t.Fatalf("RenderEnvelope(%s) returned nil data", tc.name)
			}
			if sc.Truth == nil || !sc.Truth.Truncated || sc.Truth.Level != wirecontract.TruthLevelPartial {
				t.Fatalf("RenderEnvelope(%s) truth = %+v, want truncated=true level=partial", tc.name, sc.Truth)
			}
			if err := codegraph.ValidateDetectChangesTruth(sc.Truth, localquery.StoreKindSQLite); err != nil {
				t.Fatalf("ValidateDetectChangesTruth(%s): %v", tc.name, err)
			}

			omSections := make(map[string]wirecontract.TruthOmission, len(sc.Truth.Omissions))
			for _, om := range sc.Truth.Omissions {
				omSections[om.Section] = om
			}
			for _, wantSec := range []string{"changed_symbols.callers", "affected_tests", "changed_files"} {
				if _, ok := omSections[wantSec]; !ok {
					t.Errorf("RenderEnvelope(%s) missing truth.omissions section %q; got %+v", tc.name, wantSec, sc.Truth.Omissions)
				}
			}

			// Validate trimmed envelope strictly conforms to Draft 2020-12 detect_changes schema.
			normalized := normalizeSchemaJSON(t, sc)
			if err := validateAgainstDraft202012Schema(dcSchema, dcRespDef, normalized, "$"); err != nil {
				t.Fatalf("trimmed detect_changes (%s) violated Draft 2020-12 schema: %v", tc.name, err)
			}
		})
	}
}

func TestDetectChangesBudgetTrimStagesFallbackAndTinyBudget(t *testing.T) {
	t.Parallel()

	dcSchema := mustParseEmbeddedSchema(t, codegraph.DetectChangesSchemaJSON())
	dcRespDef := mustSchemaDef(t, dcSchema, "response")

	t.Run("step1_multi_symbol_trim_keeps_changed_files_and_sets_next_offset", func(t *testing.T) {
		env := buildOversizedDetectChangesEnvelope(5, 5, 25, 10, 0)
		res, cut, rawLen, err := RenderEnvelope(ToolDetectChanges, env, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: DefaultResponseByteBudget,
		})
		if err != nil || !cut || res.IsError || rawLen > DefaultResponseByteBudget {
			t.Fatalf("step1 trim = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, rawLen, err)
		}
		sc := mustEnvelope(t, res.StructuredContent)
		dataMap, ok := sc.Data.(map[string]any)
		if !ok {
			t.Fatalf("data type = %T", sc.Data)
		}
		if nextOff, ok := intFromAny(dataMap["next_offset"]); !ok || nextOff < 1 {
			t.Fatalf("expected next_offset >= 1, got %v", dataMap["next_offset"])
		}
		if files, ok := dataMap["changed_files"].([]any); !ok || len(files) != 5 {
			t.Fatalf("step1 changed_files len = %d, want 5", len(files))
		}
		if syms, ok := dataMap["changed_symbols"].([]any); !ok || len(syms) == 0 || len(syms) >= 25 {
			t.Fatalf("step1 changed_symbols len = %d, want in (0,25)", len(syms))
		}
		for _, om := range sc.Truth.Omissions {
			if om.Section == "changed_files" {
				t.Fatalf("step1 unexpectedly omitted changed_files: %+v", sc.Truth.Omissions)
			}
		}
		if err := validateAgainstDraft202012Schema(dcSchema, dcRespDef, normalizeSchemaJSON(t, sc), "$"); err != nil {
			t.Fatalf("step1 schema violation: %v", err)
		}
	})

	t.Run("step2a_single_symbol_trims_callers_and_sets_callers_truncated", func(t *testing.T) {
		env := buildOversizedDetectChangesEnvelope(2, 2, 1, 120, 0)
		res, cut, rawLen, err := RenderEnvelope(ToolDetectChanges, env, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: DefaultResponseByteBudget,
		})
		if err != nil || !cut || res.IsError || rawLen > DefaultResponseByteBudget {
			t.Fatalf("step2a trim = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, rawLen, err)
		}
		sc := mustEnvelope(t, res.StructuredContent)
		dataMap, ok := sc.Data.(map[string]any)
		if !ok {
			t.Fatalf("data type = %T, want map[string]any", sc.Data)
		}
		syms, ok := dataMap["changed_symbols"].([]any)
		if !ok || len(syms) != 1 {
			t.Fatalf("expected 1 symbol preserved, got %T (%v)", dataMap["changed_symbols"], dataMap["changed_symbols"])
		}
		sym0, ok := syms[0].(map[string]any)
		if !ok {
			t.Fatalf("changed_symbols[0] type = %T, want map[string]any", syms[0])
		}
		if sym0["callers_truncated"] != true {
			t.Fatalf("expected callers_truncated=true on trimmed symbol, got %+v", sym0["callers_truncated"])
		}
		if err := validateAgainstDraft202012Schema(dcSchema, dcRespDef, normalizeSchemaJSON(t, sc), "$"); err != nil {
			t.Fatalf("step2a schema violation: %v", err)
		}
	})

	t.Run("step2b_huge_affected_tests_with_fallback_truth_preserved", func(t *testing.T) {
		env := buildOversizedDetectChangesEnvelope(2, 200, 1, 2, 0)
		env.Truth.Level = wirecontract.TruthLevelFallback
		env.Truth.Freshness = wirecontract.TruthFreshness{State: wirecontract.FreshnessStale}
		res, cut, rawLen, err := RenderEnvelope(ToolDetectChanges, env, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: DefaultResponseByteBudget,
		})
		if err != nil || !cut || res.IsError || rawLen > DefaultResponseByteBudget {
			t.Fatalf("step2b trim = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, rawLen, err)
		}
		sc := mustEnvelope(t, res.StructuredContent)
		if sc.Truth.Level != wirecontract.TruthLevelFallback || !sc.Truth.Truncated {
			t.Fatalf("expected TruthLevelFallback preserved + truncated=true, got %+v", sc.Truth)
		}
		if err := validateAgainstDraft202012Schema(dcSchema, dcRespDef, normalizeSchemaJSON(t, sc), "$"); err != nil {
			t.Fatalf("step2b schema violation: %v", err)
		}
	})

	t.Run("step2d_empty_lists_minimal_envelope_and_absurd_tiny_budget_fallback", func(t *testing.T) {
		env := buildOversizedDetectChangesEnvelope(30, 30, 30, 5, 0)
		// Fit minimal empty-lists metadata envelope (~1100 B).
		minRes, minCut, minLen, err := RenderEnvelope(ToolDetectChanges, env, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: 1200,
		})
		if err != nil || !minCut || minRes.IsError || minLen > 1200 {
			t.Fatalf("minimal trim = (cut=%v isErr=%v len=%d err=%v)", minCut, minRes.IsError, minLen, err)
		}
		minSC := mustEnvelope(t, minRes.StructuredContent)
		if err := validateAgainstDraft202012Schema(dcSchema, dcRespDef, normalizeSchemaJSON(t, minSC), "$"); err != nil {
			t.Fatalf("minimal envelope schema violation: %v", err)
		}

		// Absurdly tiny budget falls back to overBudgetEnvelope.
		overRes, overCut, _, err := RenderEnvelope(ToolDetectChanges, env, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: 200,
		})
		if err != nil || !overCut || !overRes.IsError {
			t.Fatalf("tiny budget = (cut=%v isErr=%v err=%v), want over-budget error", overCut, overRes.IsError, err)
		}
		overSC := mustEnvelope(t, overRes.StructuredContent)
		if overSC.Error == nil || overSC.Error.Code != ErrorCodeResponseOverBudget {
			t.Fatalf("tiny budget error = %+v, want %s", overSC.Error, ErrorCodeResponseOverBudget)
		}
	})

	t.Run("additional_branches_stripped_symbols_nil_truth_and_zero_symbols", func(t *testing.T) {
		// Step 2a stripped multi-symbol trim when single full symbol > budget.
		envMulti := buildOversizedDetectChangesEnvelope(1, 1, 10, 60, 0)
		if res, cut, rawLen, err := RenderEnvelope(ToolDetectChanges, envMulti, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: 6000,
		}); err != nil || !cut || res.IsError || rawLen > 6000 {
			t.Fatalf("stripped multi-symbol trim = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, rawLen, err)
		}

		// Step 2b stripped-symbol trim with intact changed_files and empty affected_tests.
		envTests := buildOversizedDetectChangesEnvelope(15, 25, 15, 5, 0)
		if res, cut, rawLen, err := RenderEnvelope(ToolDetectChanges, envTests, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: 5000,
		}); err != nil || !cut || res.IsError || rawLen > 5000 {
			t.Fatalf("step2b stripped trim = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, rawLen, err)
		}

		// Step 2c stripped[:1] + trimmed changed_files when all stripped symbols > budget.
		envFilesMulti := buildOversizedDetectChangesEnvelope(80, 10, 40, 2, 0)
		if res, cut, rawLen, err := RenderEnvelope(ToolDetectChanges, envFilesMulti, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: 6000,
		}); err != nil || !cut || res.IsError || rawLen > 6000 {
			t.Fatalf("step2c single-symbol+files trim = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, rawLen, err)
		}

		// Zero changed_symbols with huge changed_files + nil Truth validates Basis default.
		envZero := buildOversizedDetectChangesEnvelope(80, 0, 0, 0, 0)
		envZero.Truth = nil
		zeroRes, zeroCut, zeroLen, err := RenderEnvelope(ToolDetectChanges, envZero, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: 4000,
		})
		if err != nil || !zeroCut || zeroRes.IsError || zeroLen > 4000 {
			t.Fatalf("zero-symbol trim = (cut=%v isErr=%v len=%d err=%v)", zeroCut, zeroRes.IsError, zeroLen, err)
		}
		zeroSC := mustEnvelope(t, zeroRes.StructuredContent)
		if err := codegraph.ValidateDetectChangesTruth(zeroSC.Truth, localquery.StoreKindSQLite); err != nil {
			t.Fatalf("nil-truth ValidateDetectChangesTruth failed: %v (truth=%+v)", err, zeroSC.Truth)
		}

		// Retained prefix k=1 where symbols[0] has 0 callers and dropped symbols[1] had 10 callers:
		// changed_symbols.callers omission must NOT be falsely emitted.
		envDropCallers := buildOversizedDetectChangesEnvelope(2, 10, 2, 10, 0)
		dcDrop, ok := envDropCallers.Data.(localquery.DetectChangesData)
		if !ok {
			t.Fatalf("unexpected data type %T", envDropCallers.Data)
		}
		dcDrop.ChangedSymbols[0].Callers = []localquery.TraversalHit{}
		dcDrop.ChangedSymbols[0].TotalCallers = 0
		envDropCallers.Data = dcDrop
		dropRes, dropCut, dropLen, err := RenderEnvelope(ToolDetectChanges, envDropCallers, RenderOptions{
			Shape:      resultshape.Structured,
			Compact:    true,
			ByteBudget: 2300,
		})
		if err != nil || !dropCut || dropRes.IsError || dropLen > 2300 {
			t.Fatalf("dropped-symbol callers trim = (cut=%v isErr=%v len=%d err=%v)", dropCut, dropRes.IsError, dropLen, err)
		}
		dropSC := mustEnvelope(t, dropRes.StructuredContent)
		dropData, ok := dropSC.Data.(map[string]any)
		if !ok {
			t.Fatalf("dropSC.Data type = %T, want map[string]any", dropSC.Data)
		}
		dropSyms, ok := dropData["changed_symbols"].([]any)
		if !ok || len(dropSyms) != 1 {
			t.Fatalf("expected retained prefix k=1, got %T len=%d", dropData["changed_symbols"], len(dropSyms))
		}
		for _, om := range dropSC.Truth.Omissions {
			if om.Section == "changed_symbols.callers" {
				t.Fatalf("dropped symbols[1] falsely emitted changed_symbols.callers omission: %+v", dropSC.Truth.Omissions)
			}
		}

		// Step 2d: huge single symbol fits only at k=0 minimal metadata.
		envStep2d := buildOversizedDetectChangesEnvelope(1, 0, 1, 0, 0)
		dc2d, ok := envStep2d.Data.(localquery.DetectChangesData)
		if !ok {
			t.Fatalf("unexpected data type %T", envStep2d.Data)
		}
		dc2d.ChangedSymbols[0].Symbol.Signature = "func Huge(" + strings.Repeat("x", 2000) + ")"
		envStep2d.Data = dc2d
		if res, cut, n, err := RenderEnvelope(ToolDetectChanges, envStep2d, RenderOptions{
			Shape: resultshape.Structured, Compact: true, ByteBudget: 1400,
		}); err != nil || !cut || res.IsError || n > 1400 {
			t.Fatalf("step-2d minimal metadata = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, n, err)
		}

		// Zero changed_symbols fitting minimal empty-lists metadata, then over-budget.
		envZeroMeta := buildOversizedDetectChangesEnvelope(10, 0, 0, 0, 0)
		if res, cut, n, err := RenderEnvelope(ToolDetectChanges, envZeroMeta, RenderOptions{
			Shape: resultshape.Structured, Compact: true, ByteBudget: 1100,
		}); err != nil || !cut || res.IsError || n > 1100 {
			t.Fatalf("zero-symbol minimal fit = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, n, err)
		}
		if res, cut, _, err := RenderEnvelope(ToolDetectChanges, buildOversizedDetectChangesEnvelope(0, 0, 0, 0, 0), RenderOptions{
			Shape: resultshape.Structured, Compact: true, ByteBudget: 200,
		}); err != nil || !cut || !res.IsError {
			t.Fatalf("zero-symbol tiny budget = (cut=%v isErr=%v err=%v), want over-budget", cut, res.IsError, err)
		}

		// Pre-capped symbol (total_callers > len(callers)) + empty truth reason + paginated total.
		envCapped := buildOversizedDetectChangesEnvelope(1, 0, 2, 10, 0)
		dcData, ok := envCapped.Data.(localquery.DetectChangesData)
		if !ok {
			t.Fatalf("unexpected data type %T", envCapped.Data)
		}
		dcData.Total = 20
		dcData.ChangedSymbols[0].TotalCallers = 99
		envCapped.Data = dcData
		envCapped.Truth.Reason = ""
		res, cut, rawLen, err := RenderEnvelope(ToolDetectChanges, envCapped, RenderOptions{
			Shape: resultshape.Structured, Compact: true, ByteBudget: 2400,
		})
		if err != nil || !cut || res.IsError || rawLen > 2400 {
			t.Fatalf("pre-capped trim = (cut=%v isErr=%v len=%d err=%v)", cut, res.IsError, rawLen, err)
		}
		sc := mustEnvelope(t, res.StructuredContent)
		if sc.Truth.Reason == "" {
			t.Fatal("expected non-empty budget note when orig reason was empty")
		}
		var sawSym20, sawCallers99 bool
		for _, om := range sc.Truth.Omissions {
			sawSym20 = sawSym20 || (om.Section == "changed_symbols" && om.Detail == "response_byte_budget" && om.Total == 20)
			sawCallers99 = sawCallers99 || (om.Section == "changed_symbols.callers" && om.Detail == "response_byte_budget" && om.Total == 99)
		}
		if !sawSym20 || !sawCallers99 {
			t.Fatalf("pre-capped omissions = %+v, want changed_symbols(20) and changed_symbols.callers(99)", sc.Truth.Omissions)
		}

		// Non-object Data returns over-budget cleanly without panic.
		if res, cut, _, err := RenderEnvelope(ToolDetectChanges, wirecontract.ResponseEnvelope{
			Data: strings.Repeat("x", 1500),
		}, RenderOptions{Shape: resultshape.Structured, Compact: true, ByteBudget: 400}); err != nil || !cut || !res.IsError {
			t.Fatalf("non-object data = (cut=%v isErr=%v err=%v), want over-budget", cut, res.IsError, err)
		}
	})
}
