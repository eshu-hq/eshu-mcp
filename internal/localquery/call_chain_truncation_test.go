// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestFindFunctionCallChainCTEWalkTruncation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	symA := localsqlite.SymbolRecord{UID: "a.go:fn:A", Path: "a.go", Name: "A", Qualified: "p.A", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
	symB := localsqlite.SymbolRecord{UID: "b.go:fn:B", Path: "b.go", Name: "B", Qualified: "p.B", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
	symC := localsqlite.SymbolRecord{UID: "c.go:fn:C", Path: "c.go", Name: "C", Qualified: "p.C", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}

	scipChain := localsqlite.CallChain{
		Depth:             2,
		Nodes:             []localsqlite.SymbolRecord{symA, symB, symC},
		ResolutionMethods: []string{localsqlite.ResolutionSCIP, localsqlite.ResolutionSCIP},
	}

	hasWalkLimitOmission := func(omissions []wirecontract.TruthOmission, wantTotal int) bool {
		for _, om := range omissions {
			if om.Section == "chains" && om.Detail == "cte_walk_limit" && om.Total == wantTotal {
				return true
			}
		}
		return false
	}

	t.Run("total_zero_walk_truncated_surfaces_partial_and_omission", func(t *testing.T) {
		t.Parallel()
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:               "sqlite",
				Extractors:          []string{localsqlite.ExtractorGoAST},
				AllFilesSCIPCovered: true,
			},
			freshness:          localsqlite.FreshnessReport{State: "fresh"},
			symbols:            []localsqlite.SymbolRecord{symA, symC},
			chains:             nil,
			chainWalkRows:      4000,
			chainWalkTruncated: true,
		}
		svc := NewService(r)

		env, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "C"})
		if err != nil || env.Error != nil {
			t.Fatalf("Execute = (%+v, %v)", env, err)
		}
		data, ok := env.Data.(CallChainData)
		if !ok {
			t.Fatalf("data type = %T, want CallChainData", env.Data)
		}
		if data.Total != 0 || data.Count != 0 || len(data.Chains) != 0 {
			t.Errorf("data chains/counts = (len=%d count=%d total=%d), want 0/0/0", len(data.Chains), data.Count, data.Total)
		}
		if !data.Truncated {
			t.Errorf("data.Truncated = false, want true")
		}
		if data.NextOffset != nil {
			t.Errorf("data.NextOffset = %v, want nil when total==0", *data.NextOffset)
		}
		if env.Truth == nil {
			t.Fatal("env.Truth is nil")
		}
		if !env.Truth.Truncated {
			t.Errorf("truth.Truncated = false, want true")
		}
		if env.Truth.Level != wirecontract.TruthLevelPartial {
			t.Errorf("truth.Level = %q, want partial (reason=%q)", env.Truth.Level, env.Truth.Reason)
		}
		if !hasWalkLimitOmission(env.Truth.Omissions, 4000) {
			t.Errorf("truth.Omissions = %+v, want {Section:chains Detail:cte_walk_limit Total:4000}", env.Truth.Omissions)
		}
		if !strings.Contains(env.Truth.Reason, "CTE walk limit") {
			t.Errorf("truth.Reason = %q, want mention of CTE walk limit", env.Truth.Reason)
		}
	})

	t.Run("total_positive_scip_walk_truncated_blocks_exact_and_surfaces_partial", func(t *testing.T) {
		t.Parallel()
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:               "sqlite",
				Extractors:          []string{localsqlite.ExtractorGoAST},
				AllFilesSCIPCovered: true,
			},
			freshness:          localsqlite.FreshnessReport{State: "fresh"},
			symbols:            []localsqlite.SymbolRecord{symA, symB, symC},
			chains:             []localsqlite.CallChain{scipChain},
			chainWalkRows:      4000,
			chainWalkTruncated: true,
		}
		svc := NewService(r)

		env, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "C"})
		if err != nil || env.Error != nil {
			t.Fatalf("Execute = (%+v, %v)", env, err)
		}
		data, ok := env.Data.(CallChainData)
		if !ok {
			t.Fatalf("data type = %T, want CallChainData", env.Data)
		}
		if data.Total != 1 || data.Count != 1 || !data.Truncated {
			t.Errorf("data = (count=%d total=%d truncated=%v), want 1/1/true", data.Count, data.Total, data.Truncated)
		}
		if env.Truth == nil || !env.Truth.Truncated || env.Truth.Level != wirecontract.TruthLevelPartial {
			t.Errorf("truth = %+v, want level=partial truncated=true", env.Truth)
		}
		if !hasWalkLimitOmission(env.Truth.Omissions, 4000) {
			t.Errorf("truth.Omissions = %+v, want cte_walk_limit omission", env.Truth.Omissions)
		}
		if !strings.Contains(env.Truth.Reason, "CTE walk limit") {
			t.Errorf("truth.Reason = %q, want mention of CTE walk limit", env.Truth.Reason)
		}
	})

	t.Run("stale_freshness_preserves_fallback_with_walk_truncation_and_coverage_omissions", func(t *testing.T) {
		t.Parallel()
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:        "sqlite",
				Extractors:   []string{localsqlite.ExtractorGoAST},
				SkippedFiles: []string{"broken.go"},
			},
			freshness:          localsqlite.FreshnessReport{State: "stale"},
			symbols:            []localsqlite.SymbolRecord{symA, symC},
			chains:             nil,
			chainWalkRows:      4000,
			chainWalkTruncated: true,
		}
		svc := NewService(r)

		env, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "C"})
		if err != nil || env.Error != nil {
			t.Fatalf("Execute = (%+v, %v)", env, err)
		}
		if env.Truth == nil || env.Truth.Level != wirecontract.TruthLevelFallback || !env.Truth.Truncated {
			t.Errorf("truth = %+v, want level=fallback truncated=true", env.Truth)
		}
		if len(env.Truth.Omissions) != 2 || !hasWalkLimitOmission(env.Truth.Omissions, 4000) {
			t.Errorf("truth.Omissions = %+v, want skipped_files + cte_walk_limit", env.Truth.Omissions)
		}
		if !strings.Contains(env.Truth.Reason, "CTE walk limit") || !strings.Contains(env.Truth.Reason, "stale") {
			t.Errorf("truth.Reason = %q, want both CTE walk limit and stale", env.Truth.Reason)
		}
	})

	t.Run("non_truncated_control_keeps_truncated_false_and_no_cte_walk_limit_omission", func(t *testing.T) {
		t.Parallel()
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:               "sqlite",
				Extractors:          []string{localsqlite.ExtractorGoAST},
				AllFilesSCIPCovered: true,
			},
			freshness:          localsqlite.FreshnessReport{State: "fresh"},
			symbols:            []localsqlite.SymbolRecord{symA, symB, symC},
			chains:             []localsqlite.CallChain{scipChain},
			chainWalkRows:      25,
			chainWalkTruncated: false,
		}
		svc := NewService(r)

		env, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "C"})
		if err != nil || env.Error != nil {
			t.Fatalf("Execute = (%+v, %v)", env, err)
		}
		data, ok := env.Data.(CallChainData)
		if !ok {
			t.Fatalf("data type = %T, want CallChainData", env.Data)
		}
		if data.Truncated {
			t.Errorf("data.Truncated = true, want false")
		}
		if env.Truth == nil || env.Truth.Truncated {
			t.Errorf("truth.Truncated = true, want false")
		}
		if env.Truth.Level != wirecontract.TruthLevelExact {
			t.Errorf("truth.Level = %q, want exact for complete SCIP chain", env.Truth.Level)
		}
		if len(env.Truth.Omissions) != 0 {
			t.Errorf("truth.Omissions = %+v, want empty", env.Truth.Omissions)
		}
		if strings.Contains(env.Truth.Reason, "CTE walk limit") {
			t.Errorf("truth.Reason = %q, must not mention CTE walk limit when not truncated", env.Truth.Reason)
		}
	})
}
