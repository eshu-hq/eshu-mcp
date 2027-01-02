// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func buildLargeExactDeadCodeSnapshot(fileCount int) exactdeadcode.Snapshot {
	snap := exactdeadcode.Snapshot{WorktreeID: "wt-byte-budget"}
	hash := strings.Repeat("a", 64)
	longDir := "internal/very/deeply/nested/service/deadcode/budgetfixture"
	for i := 0; i < fileCount; i++ {
		p := fmt.Sprintf("%s/unit_%02d.go", longDir, i)
		snap.Files = append(snap.Files, exactdeadcode.FileRecord{
			Path:        p,
			Language:    "go",
			ContentHash: hash,
			Extractor:   localsqlite.ExtractorGoAST,
		})
		snap.Coverage = append(snap.Coverage, exactdeadcode.FileCoverage{
			Path:           p,
			CoverageMethod: exactdeadcode.CoverageCompilerGo,
			ContentHash:    hash,
		})
		snap.Nodes = append(snap.Nodes, exactdeadcode.NodeRecord{
			UID:        fmt.Sprintf("%s:function:unusedBudgetSymbol%02d", p, i),
			Path:       p,
			Name:       fmt.Sprintf("unusedBudgetSymbol%02d", i),
			Qualified:  fmt.Sprintf("github.com/eshu-hq/eshu/%s.unusedBudgetSymbol%02d", longDir, i),
			Kind:       "function",
			Language:   "go",
			ModulePath: longDir,
			Signature:  fmt.Sprintf("func unusedBudgetSymbol%02d(ctx context.Context, input string) error", i),
			StartLine:  10 + i,
			EndLine:    30 + i,
		})
	}
	return snap
}

func TestDeadCodeV2InternalByteBudgetSetsPartialTruthAndOmission(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	snap := buildLargeExactDeadCodeSnapshot(60)

	t.Run("fresh scope emits partial truth, truncated=true, and items omission", func(t *testing.T) {
		r := &stubReader{
			status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness:        localsqlite.FreshnessReport{State: "fresh"},
			deadCodeSnapshot: snap,
		}
		svc := NewService(r)
		env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 100})
		if err != nil || env.Error != nil {
			t.Fatalf("find_dead_code = (%+v, %v)", env, err)
		}
		if env.Truth == nil {
			t.Fatal("expected non-nil truth envelope")
		}
		if env.Truth.Level != wirecontract.TruthLevelPartial {
			t.Fatalf("truth.level = %q, want partial (reason=%q)", env.Truth.Level, env.Truth.Reason)
		}
		if !env.Truth.Truncated {
			t.Fatalf("truth.truncated = false, want true when internal deadCodeReportMaxBytes cut report")
		}
		var foundItemOmission bool
		for _, om := range env.Truth.Omissions {
			if om.Section == "items" && om.Detail == "dead_code_report_byte_budget" && om.Total == 60 {
				foundItemOmission = true
			}
		}
		if !foundItemOmission {
			t.Fatalf("truth.omissions = %+v, want {Section:items Detail:dead_code_report_byte_budget Total:60}", env.Truth.Omissions)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || !data.Truncated || data.Analysis == nil || data.Analysis.ExactnessCertified {
			t.Fatalf("unexpected data on byte-budget cut: %+v", env.Data)
		}
		if len(data.Items) >= 60 {
			t.Fatalf("expected internal byte budget to cut items below 60, got %d", len(data.Items))
		}
	})

	t.Run("stale scope preserves fallback while setting truth.truncated and items omission", func(t *testing.T) {
		r := &stubReader{
			status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness:        localsqlite.FreshnessReport{State: "stale", ChangedFiles: 2},
			deadCodeSnapshot: snap,
		}
		svc := NewService(r)
		env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 100})
		if err != nil || env.Error != nil {
			t.Fatalf("stale byte-budget find_dead_code = (%+v, %v)", env, err)
		}
		if env.Truth == nil || env.Truth.Level != wirecontract.TruthLevelFallback {
			t.Fatalf("stale byte-budget truth = %+v, want level=fallback", env.Truth)
		}
		if !env.Truth.Truncated {
			t.Fatalf("stale byte-budget truth.truncated = false, want true")
		}
		var foundItemOmission bool
		for _, om := range env.Truth.Omissions {
			if om.Section == "items" && om.Detail == "dead_code_report_byte_budget" && om.Total == 60 {
				foundItemOmission = true
			}
		}
		if !foundItemOmission {
			t.Fatalf("stale byte-budget truth.omissions = %+v, want items omission with Total=60", env.Truth.Omissions)
		}
	})
}

func TestDeadCodeV2TestOnlyGoScopeFailsClosedWithBlockersOrMissingCoverage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	hash := strings.Repeat("b", 64)

	t.Run("test-only Go scope missing compiler coverage fails closed to derived", func(t *testing.T) {
		snap := exactdeadcode.Snapshot{
			WorktreeID: "wt-testonly-uncovered",
			Files: []exactdeadcode.FileRecord{
				{
					Path:        "pkg/testonly/only_test.go",
					Language:    "go",
					ContentHash: hash,
					Extractor:   localsqlite.ExtractorGoAST,
					IsTest:      true,
				},
			},
			Nodes: []exactdeadcode.NodeRecord{
				{
					UID:       "pkg/testonly/only_test.go:function:TestOnly",
					Path:      "pkg/testonly/only_test.go",
					Name:      "TestOnly",
					Qualified: "testonly.TestOnly",
					Kind:      "function",
					Language:  "go",
					IsTest:    true,
					StartLine: 3,
					EndLine:   8,
				},
			},
		}
		r := &stubReader{
			status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness:        localsqlite.FreshnessReport{State: "fresh"},
			deadCodeSnapshot: snap,
		}
		svc := NewService(r)
		env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "pkg/testonly"})
		if err != nil || env.Error != nil {
			t.Fatalf("uncovered test-only scope = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("uncovered test-only level = %q, want derived", env.Truth.Level)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || data.Analysis == nil || data.Analysis.ExactnessCertified {
			t.Fatalf("uncovered test-only analysis = %+v, want ExactnessCertified=false", env.Data)
		}
		if len(data.Analysis.ObservedBlockers) == 0 {
			t.Fatalf("expected missing_compiler_coverage blocker, got none")
		}
	})

	t.Run("test-only Go scope with reflect blocker fails closed to derived", func(t *testing.T) {
		snap := exactdeadcode.Snapshot{
			WorktreeID: "wt-testonly-blocked",
			Files: []exactdeadcode.FileRecord{
				{
					Path:        "pkg/testonly/only_test.go",
					Language:    "go",
					ContentHash: hash,
					Extractor:   localsqlite.ExtractorGoAST,
					IsTest:      true,
				},
			},
			Coverage: []exactdeadcode.FileCoverage{
				{
					Path:           "pkg/testonly/only_test.go",
					CoverageMethod: exactdeadcode.CoverageCompilerGo,
					ContentHash:    hash,
				},
			},
			Blockers: []exactdeadcode.BlockerRecord{
				{
					Path:   "pkg/testonly/only_test.go",
					Kind:   exactdeadcode.BlockerReflectUsage,
					Line:   12,
					Detail: "reflect usage in test",
				},
			},
		}
		r := &stubReader{
			status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness:        localsqlite.FreshnessReport{State: "fresh"},
			deadCodeSnapshot: snap,
		}
		svc := NewService(r)
		env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "pkg/testonly"})
		if err != nil || env.Error != nil {
			t.Fatalf("blocked test-only scope = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("blocked test-only level = %q, want derived", env.Truth.Level)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || data.Analysis == nil || data.Analysis.ExactnessCertified {
			t.Fatalf("blocked test-only analysis = %+v, want ExactnessCertified=false", env.Data)
		}
	})
}

func TestDeadCodeV2EmptyScopeStaysHeuristicAndEnforceMaxBytesHelper(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, wtRoot, _ := openDeadCodeParityV2Store(t)
	svc := NewService(store, WithWorktreeRoot(wtRoot))
	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "does/not/exist"})
	if err != nil || env.Error != nil {
		t.Fatalf("empty scope = (%+v, %v)", env, err)
	}
	if env.Truth.Level != wirecontract.TruthLevelDerived || !strings.Contains(env.Truth.Reason, "heuristic SQL") {
		t.Fatalf("empty scope truth = %+v, want derived heuristic SQL", env.Truth)
	}
	if got, cut := enforceCappedReportMaxBytes(exactdeadcode.Report{}, 0); cut || got.Truncated {
		t.Fatalf("enforceCappedReportMaxBytes(maxBytes=0) = (cut=%v, truncated=%v), want false", cut, got.Truncated)
	}
}
