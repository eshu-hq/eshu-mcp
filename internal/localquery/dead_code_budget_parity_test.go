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
		if !strings.Contains(env.Truth.Reason, "exactdeadcode reachability") || strings.Contains(env.Truth.Reason, "heuristic SQL") {
			t.Fatalf("uncovered test-only reason = %q, want exactdeadcode path", env.Truth.Reason)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || data.Analysis == nil || data.Analysis.ExactnessCertified {
			t.Fatalf("uncovered test-only analysis = %+v, want ExactnessCertified=false", env.Data)
		}
		if len(data.Analysis.ObservedBlockers) == 0 || data.Analysis.ObservedBlockers[0].Kind != exactdeadcode.BlockerMissingCompilerCoverage {
			t.Fatalf("expected missing_compiler_coverage blocker, got %+v", data.Analysis.ObservedBlockers)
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
		if !strings.Contains(env.Truth.Reason, "exactdeadcode reachability") || strings.Contains(env.Truth.Reason, "heuristic SQL") {
			t.Fatalf("blocked test-only reason = %q, want exactdeadcode path", env.Truth.Reason)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || data.Analysis == nil || data.Analysis.ExactnessCertified {
			t.Fatalf("blocked test-only analysis = %+v, want ExactnessCertified=false", env.Data)
		}
		if len(data.Analysis.ObservedBlockers) == 0 || data.Analysis.ObservedBlockers[0].Kind != exactdeadcode.BlockerReflectUsage {
			t.Fatalf("expected reflect_usage blocker, got %+v", data.Analysis.ObservedBlockers)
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
	if got, cut := enforceCappedReportMaxBytes(exactdeadcode.Report{}, 0); cut.any() || got.Truncated {
		t.Fatalf("enforceCappedReportMaxBytes(maxBytes=0) = (cut=%+v, truncated=%v), want false", cut, got.Truncated)
	}
}

func TestDeadCodeV2SuppressedOnlyBudgetCutDoesNotFalselyOmitItems(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	snap := exactdeadcode.Snapshot{WorktreeID: "wt-suppressed-only-cut"}
	hash := strings.Repeat("c", 64)
	longDir := "internal/very/deeply/nested/enterprise/handlers/suppressedbudget"

	// 2 dead items + 50 suppressed rooted handlers (> 12,288 B total) so only
	// suppressed is cut while both dead items survive intact.
	for i := 0; i < 50; i++ {
		p := fmt.Sprintf("%s/route_%02d.go", longDir, i)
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
		supUID := fmt.Sprintf("%s:function:ServeHTTP%02d", p, i)
		snap.Nodes = append(snap.Nodes, exactdeadcode.NodeRecord{
			UID:        supUID,
			Path:       p,
			Name:       fmt.Sprintf("ServeHTTP%02d", i),
			Qualified:  fmt.Sprintf("github.com/eshu-hq/eshu/%s.ServeHTTP%02d", longDir, i),
			Kind:       "method",
			Language:   "go",
			Receiver:   "*RouteHandler",
			ModulePath: longDir,
			Signature:  "func (h *RouteHandler) ServeHTTP(w http.ResponseWriter, r *http.Request)",
			StartLine:  10 + i,
			EndLine:    20 + i,
		})
		snap.Roots = append(snap.Roots, exactdeadcode.SymbolRootRecord{
			UID:       supUID,
			Path:      p,
			Category:  exactdeadcode.RootCategoryHTTPAndRPCRoots,
			Kind:      "go.net_http_handler",
			Framework: exactdeadcode.FrameworkNetHTTP,
		})
		if i < 2 {
			snap.Nodes = append(snap.Nodes, exactdeadcode.NodeRecord{
				UID:        fmt.Sprintf("%s:function:deadHelper%02d", p, i),
				Path:       p,
				Name:       fmt.Sprintf("deadHelper%02d", i),
				Qualified:  fmt.Sprintf("github.com/eshu-hq/eshu/%s.deadHelper%02d", longDir, i),
				Kind:       "function",
				Language:   "go",
				ModulePath: longDir,
				Signature:  fmt.Sprintf("func deadHelper%02d() error", i),
				StartLine:  30 + i,
				EndLine:    40 + i,
			})
		}
	}

	r := &stubReader{
		status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
		freshness:        localsqlite.FreshnessReport{State: "fresh"},
		deadCodeSnapshot: snap,
	}
	svc := NewService(r)
	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 50})
	if err != nil || env.Error != nil {
		t.Fatalf("suppressed-only budget cut = (%+v, %v)", env, err)
	}
	if env.Truth == nil || env.Truth.Level != wirecontract.TruthLevelPartial || !env.Truth.Truncated {
		t.Fatalf("truth = %+v, want level=partial truncated=true", env.Truth)
	}
	data, ok := env.Data.(DeadCodeData)
	if !ok || len(data.Items) != 2 || data.Total != 2 || !data.SuppressedTruncated {
		t.Fatalf("expected both dead items preserved and suppressed truncated, got total=%d len=%d suppTrunc=%v",
			data.Total, len(data.Items), data.SuppressedTruncated)
	}
	var sawSuppressed, sawItems bool
	for _, om := range env.Truth.Omissions {
		if om.Section == "suppressed" && om.Detail == "dead_code_report_byte_budget" && om.Total == 50 {
			sawSuppressed = true
		}
		if om.Section == "items" {
			sawItems = true
		}
	}
	if !sawSuppressed {
		t.Fatalf("truth.omissions = %+v, want suppressed omission with Total=50", env.Truth.Omissions)
	}
	if sawItems {
		t.Fatalf("truth.omissions = %+v, must NOT falsely list items when all dead items fit", env.Truth.Omissions)
	}

	// When exactdeadcode already pre-capped report.Suppressed (limit=45 < 50
	// suppressed handlers) and the 45-entry slice still exceeds 12,288 B,
	// suppressedPreCapped is true so the omission reports Total=0 rather than
	// misreporting the page-capped count (45) as the full total.
	preEnv, preErr := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 45})
	if preErr != nil || preEnv.Error != nil {
		t.Fatalf("pre-capped suppressed budget cut = (%+v, %v)", preEnv, preErr)
	}
	if preEnv.Truth == nil || preEnv.Truth.Level != wirecontract.TruthLevelPartial || !preEnv.Truth.Truncated {
		t.Fatalf("pre-capped truth = %+v, want level=partial truncated=true", preEnv.Truth)
	}
	var sawPreCapped bool
	for _, om := range preEnv.Truth.Omissions {
		if om.Section == "suppressed" && om.Detail == "dead_code_report_byte_budget" {
			if om.Total != 0 {
				t.Fatalf("pre-capped suppressed omission Total = %d, want 0", om.Total)
			}
			sawPreCapped = true
		}
	}
	if !sawPreCapped {
		t.Fatalf("pre-capped truth.omissions = %+v, want suppressed omission with Total=0", preEnv.Truth.Omissions)
	}
}

func TestDeadCodeV2NonGoTestOnlyScopeRoutesToHeuristicSQL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	snap := exactdeadcode.Snapshot{
		WorktreeID: "wt-ts-testonly",
		Files: []exactdeadcode.FileRecord{
			{
				Path:        "web/foo.test.ts",
				Language:    "typescript",
				ContentHash: strings.Repeat("d", 64),
				Extractor:   localsqlite.ExtractorTreeSitter,
				IsTest:      true,
			},
		},
	}
	r := &stubReader{
		status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorTreeSitter}},
		freshness:        localsqlite.FreshnessReport{State: "fresh"},
		deadCodeSnapshot: snap,
	}
	svc := NewService(r)
	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "web/foo.test.ts"})
	if err != nil || env.Error != nil {
		t.Fatalf("ts test-only scope = (%+v, %v)", env, err)
	}
	if env.Truth == nil || env.Truth.Level != wirecontract.TruthLevelDerived || !strings.Contains(env.Truth.Reason, "heuristic SQL") {
		t.Fatalf("ts test-only scope truth = %+v, want derived heuristic SQL", env.Truth)
	}
}

func TestDeadCodeV2TestOnlyBudgetCutEmitsTestOnlyOmissionWithoutItems(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	snap := exactdeadcode.Snapshot{WorktreeID: "wt-testonly-budget-cut"}
	hash := strings.Repeat("e", 64)
	longDir := "internal/very/deeply/nested/enterprise/helpers/testonlybudget"

	for i := 0; i < 40; i++ {
		p := fmt.Sprintf("%s/helper_%02d.go", longDir, i)
		tp := fmt.Sprintf("%s/helper_%02d_test.go", longDir, i)
		hUID := fmt.Sprintf("%s:function:testOnlyFn%02d", p, i)
		tUID := fmt.Sprintf("%s:function:TestHelper%02d", tp, i)
		snap.Files = append(snap.Files,
			exactdeadcode.FileRecord{Path: p, Language: "go", ContentHash: hash, Extractor: localsqlite.ExtractorGoAST},
			exactdeadcode.FileRecord{Path: tp, Language: "go", ContentHash: hash, Extractor: localsqlite.ExtractorGoAST, IsTest: true},
		)
		snap.Coverage = append(snap.Coverage,
			exactdeadcode.FileCoverage{Path: p, CoverageMethod: exactdeadcode.CoverageCompilerGo, ContentHash: hash},
			exactdeadcode.FileCoverage{Path: tp, CoverageMethod: exactdeadcode.CoverageCompilerGo, ContentHash: hash},
		)
		snap.Nodes = append(snap.Nodes,
			exactdeadcode.NodeRecord{
				UID: hUID, Path: p, Name: fmt.Sprintf("testOnlyFn%02d", i),
				Qualified: fmt.Sprintf("github.com/eshu-hq/eshu/%s.testOnlyFn%02d", longDir, i),
				Kind:      "function", Language: "go", ModulePath: longDir, StartLine: 10 + i, EndLine: 20 + i,
			},
			exactdeadcode.NodeRecord{
				UID: tUID, Path: tp, Name: fmt.Sprintf("TestHelper%02d", i),
				Qualified: fmt.Sprintf("github.com/eshu-hq/eshu/%s.TestHelper%02d", longDir, i),
				Kind:      "function", Language: "go", IsTest: true, StartLine: 1, EndLine: 10,
			},
		)
		snap.Edges = append(snap.Edges, exactdeadcode.EdgeRecord{
			SourceUID: tUID, TargetUID: hUID, EdgeKind: exactdeadcode.EdgeKindCalls,
			SourcePath: tp, ResolutionMethod: localsqlite.ResolutionCompilerGo, Line: 5,
		})
	}

	r := &stubReader{
		status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
		freshness:        localsqlite.FreshnessReport{State: "fresh"},
		deadCodeSnapshot: snap,
	}
	svc := NewService(r)
	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 50})
	if err != nil || env.Error != nil {
		t.Fatalf("test-only budget cut = (%+v, %v)", env, err)
	}
	if env.Truth == nil || env.Truth.Level != wirecontract.TruthLevelPartial || !env.Truth.Truncated {
		t.Fatalf("truth = %+v, want partial+truncated", env.Truth)
	}
	var sawTestOnly, sawItems bool
	for _, om := range env.Truth.Omissions {
		if om.Section == "test_only_consumers" && om.Detail == "dead_code_report_byte_budget" && om.Total == 40 {
			sawTestOnly = true
		}
		if om.Section == "items" {
			sawItems = true
		}
	}
	if !sawTestOnly || sawItems {
		t.Fatalf("truth.omissions = %+v, want test_only_consumers(40) without items", env.Truth.Omissions)
	}
}

func TestIsGoOnlyNonEmptyScopeBackslashAndTrailingSlash(t *testing.T) {
	t.Parallel()
	snap := exactdeadcode.Snapshot{
		Files: []exactdeadcode.FileRecord{
			{Path: `pkg\clean\a.go`, Language: "go"},
			{Path: `web\foo.test.ts`, Language: "typescript", IsTest: true},
		},
	}
	var cert exactdeadcode.Certification
	cert.Coverage.TotalFiles = 1
	if !isGoOnlyNonEmptyScope(snap, `pkg\clean\`, cert) {
		t.Errorf("expected backslash/trailing-slash Go scope to be recognized as Go-only")
	}
	if isGoOnlyNonEmptyScope(snap, `web/`, cert) {
		t.Errorf("expected trailing-slash non-Go test-only scope to return false")
	}
}
