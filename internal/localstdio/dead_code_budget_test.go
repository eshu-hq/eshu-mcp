// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestBudgetCutDowngradesExactDeadCodeAnalysisInStructuredAndDualShapes(t *testing.T) {
	t.Parallel()

	items := make([]localsqlite.SymbolRecord, 12)
	for i := range items {
		items[i] = localsqlite.SymbolRecord{
			UID:         fmt.Sprintf("internal/svc/file_%02d.go:function:deadHelper%02d", i, i),
			Path:        fmt.Sprintf("internal/svc/file_%02d.go", i),
			Name:        fmt.Sprintf("deadHelper%02d", i),
			Qualified:   fmt.Sprintf("svc.deadHelper%02d", i),
			Kind:        "function",
			Language:    "go",
			Extractor:   localsqlite.ExtractorGoAST,
			StartLine:   10 + i,
			EndLine:     20 + i,
			Signature:   fmt.Sprintf("func deadHelper%02d(ctx context.Context, payload string) error // %s", i, strings.Repeat("x", 96)),
			ModulePath:  "internal/svc",
			ContentHash: strings.Repeat("a", 64),
		}
	}

	analysis := &exactdeadcode.Analysis{
		ExactnessCertified:    true,
		RootCategoriesUsed:    []string{exactdeadcode.RootCategoryLanguageEntrypoints},
		FrameworksRecognized:  []string{},
		ModeledFrameworks:     exactdeadcode.ModeledGoFrameworks(),
		ObservedBlockers:      []exactdeadcode.BlockerRecord{},
		TestsExcluded:         true,
		GeneratedCodeExcluded: true,
		Coverage: exactdeadcode.ScopeCoverageSummary{
			TotalFiles:      12,
			CompilerGoFiles: 12,
		},
	}

	origEnv := wirecontract.ResponseEnvelope{
		Data: localquery.DeadCodeData{
			Store:      localquery.StoreKindSQLite,
			Items:      items,
			Count:      len(items),
			Total:      len(items),
			Limit:      25,
			Offset:     0,
			Truncated:  false,
			Analysis:   analysis,
			Suppressed: []exactdeadcode.SuppressedSymbol{},
		},
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelExact,
			Capability: "localgraph." + ToolFindDeadCode,
			Profile:    wirecontract.ProfileLocalLightweight,
			Basis:      wirecontract.TruthBasisSemanticFacts,
			Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh},
			Reason:     "items produced by exactdeadcode reachability; certified exact",
		},
	}

	for _, tc := range []struct {
		name    string
		shape   resultshape.Mode
		compact bool
		budget  int
	}{
		{name: "structured_compact", shape: resultshape.Structured, compact: true, budget: 3200},
		{name: "structured_pretty", shape: resultshape.Structured, compact: false, budget: 3200},
		{name: "dual_compact", shape: resultshape.Dual, compact: true, budget: 6500},
		{name: "dual_pretty", shape: resultshape.Dual, compact: false, budget: 9500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, cut, rawLen, err := RenderEnvelope(ToolFindDeadCode, origEnv, RenderOptions{
				Shape:      tc.shape,
				Compact:    tc.compact,
				ByteBudget: tc.budget,
			})
			if err != nil {
				t.Fatalf("RenderEnvelope(%s) error = %v", tc.name, err)
			}
			if !cut || res.IsError || rawLen > tc.budget {
				t.Fatalf("RenderEnvelope(%s) = cut=%v isErr=%v len=%d budget=%d", tc.name, cut, res.IsError, rawLen, tc.budget)
			}

			sc, ok := res.StructuredContent.(wirecontract.ResponseEnvelope)
			if !ok {
				t.Fatalf("StructuredContent type = %T, want wirecontract.ResponseEnvelope", res.StructuredContent)
			}
			if sc.Truth == nil || sc.Truth.Level != wirecontract.TruthLevelPartial || !sc.Truth.Truncated {
				t.Fatalf("expected partial+truncated truth, got %+v", sc.Truth)
			}
			dataMap, ok := sc.Data.(map[string]any)
			if !ok {
				t.Fatalf("sc.Data type = %T, want map[string]any", sc.Data)
			}
			anMap, ok := dataMap["analysis"].(map[string]any)
			if !ok {
				t.Fatalf("sc.Data[analysis] type = %T, want map[string]any", dataMap["analysis"])
			}
			if cert, ok := anMap["exactness_certified"].(bool); !ok || cert {
				t.Fatalf("structuredContent analysis.exactness_certified = %v, want false on partial budget cut", anMap["exactness_certified"])
			}

			if tc.shape == resultshape.Dual {
				if len(res.Content) != 2 || res.Content[1].Resource == nil {
					t.Fatalf("dual shape missing embedded resource: %+v", res.Content)
				}
				var resEnv map[string]any
				if err := json.Unmarshal([]byte(res.Content[1].Resource.Text), &resEnv); err != nil {
					t.Fatalf("unmarshal dual resource text: %v", err)
				}
				resTruth, ok := resEnv["truth"].(map[string]any)
				if !ok || resTruth["level"] != string(wirecontract.TruthLevelPartial) {
					t.Fatalf("dual resource truth = %+v, want partial", resEnv["truth"])
				}
				resData, ok := resEnv["data"].(map[string]any)
				if !ok {
					t.Fatalf("dual resource data missing: %+v", resEnv)
				}
				resAn, ok := resData["analysis"].(map[string]any)
				if !ok {
					t.Fatalf("dual resource analysis missing: %+v", resData)
				}
				if cert, ok := resAn["exactness_certified"].(bool); !ok || cert {
					t.Fatalf("dual resource analysis.exactness_certified = %v, want false", resAn["exactness_certified"])
				}
			}

			// Verify original envelope analysis was not mutated.
			if !analysis.ExactnessCertified {
				t.Fatal("original DeadCodeData.Analysis.ExactnessCertified was mutated to false")
			}
		})
	}
}

type worstCaseSnapshotReader struct {
	schemaTestReader
	snap exactdeadcode.Snapshot
}

func (r *worstCaseSnapshotReader) LoadDeadCodeSnapshot(_ context.Context) (exactdeadcode.Snapshot, error) {
	return r.snap, nil
}

// TestDeadCodeReportMaxBytesFitsDualShapeBudget verifies on a worst-case Go
// fixture (long paths, long signatures, 64-char hashes, dead + test-only +
// suppressed symbols + blockers) that localquery's deadCodeReportMaxBytes keeps
// the serialized MCP ToolResult within localstdio's 64 KiB budget in both
// structured and dual shapes (compact=true and compact=false).
func TestDeadCodeReportMaxBytesFitsDualShapeBudget(t *testing.T) {
	t.Parallel()

	snap := exactdeadcode.Snapshot{WorktreeID: "wt-worst"}
	hash := strings.Repeat("f", 64)
	longDir := "go/internal/very/deeply/nested/enterprise/subsystem/deadcode/fixture"

	for i := 0; i < 60; i++ {
		p := fmt.Sprintf("%s/component_%02d.go", longDir, i)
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
			UID:        fmt.Sprintf("%s:function:unusedEnterpriseHandler%02d", p, i),
			Path:       p,
			Name:       fmt.Sprintf("unusedEnterpriseHandler%02d", i),
			Qualified:  fmt.Sprintf("github.com/eshu-hq/eshu/%s.unusedEnterpriseHandler%02d", longDir, i),
			Kind:       "method",
			Language:   "go",
			Receiver:   "*EnterpriseCoordinatorService",
			ModulePath: longDir,
			Signature:  fmt.Sprintf("func (s *EnterpriseCoordinatorService) unusedEnterpriseHandler%02d(ctx context.Context, req *EnvelopeRequest, opts ...Option) (*EnvelopeResponse, error)", i),
			Exported:   false,
			StartLine:  100 + i,
			EndLine:    140 + i,
		})
		// Also add a rooted suppressed symbol per file.
		supUID := fmt.Sprintf("%s:function:ServeHTTP%02d", p, i)
		snap.Nodes = append(snap.Nodes, exactdeadcode.NodeRecord{
			UID:        supUID,
			Path:       p,
			Name:       fmt.Sprintf("ServeHTTP%02d", i),
			Qualified:  fmt.Sprintf("github.com/eshu-hq/eshu/%s.ServeHTTP%02d", longDir, i),
			Kind:       "method",
			Language:   "go",
			Receiver:   "*EnterpriseCoordinatorService",
			ModulePath: longDir,
			Signature:  "func (s *EnterpriseCoordinatorService) ServeHTTP(w http.ResponseWriter, r *http.Request)",
			StartLine:  10 + i,
			EndLine:    30 + i,
		})
		snap.Roots = append(snap.Roots, exactdeadcode.SymbolRootRecord{
			UID:       supUID,
			Path:      p,
			Category:  exactdeadcode.RootCategoryHTTPAndRPCRoots,
			Kind:      "go.net_http_handler",
			Framework: exactdeadcode.FrameworkNetHTTP,
		})
		// And a test-only helper per file.
		testOnlyUID := fmt.Sprintf("%s:function:testOnlyHelper%02d", p, i)
		testPath := fmt.Sprintf("%s/component_%02d_test.go", longDir, i)
		testFnUID := fmt.Sprintf("%s:function:TestComponent%02d", testPath, i)
		snap.Files = append(snap.Files, exactdeadcode.FileRecord{
			Path:        testPath,
			Language:    "go",
			ContentHash: hash,
			Extractor:   localsqlite.ExtractorGoAST,
			IsTest:      true,
		})
		snap.Coverage = append(snap.Coverage, exactdeadcode.FileCoverage{
			Path:           testPath,
			CoverageMethod: exactdeadcode.CoverageCompilerGo,
			ContentHash:    hash,
		})
		snap.Nodes = append(snap.Nodes,
			exactdeadcode.NodeRecord{
				UID:        testOnlyUID,
				Path:       p,
				Name:       fmt.Sprintf("testOnlyHelper%02d", i),
				Qualified:  fmt.Sprintf("github.com/eshu-hq/eshu/%s.testOnlyHelper%02d", longDir, i),
				Kind:       "function",
				Language:   "go",
				ModulePath: longDir,
				Signature:  fmt.Sprintf("func testOnlyHelper%02d(t testing.TB, input []byte) error", i),
				StartLine:  50 + i,
				EndLine:    70 + i,
			},
			exactdeadcode.NodeRecord{
				UID:       testFnUID,
				Path:      testPath,
				Name:      fmt.Sprintf("TestComponent%02d", i),
				Qualified: fmt.Sprintf("github.com/eshu-hq/eshu/%s.TestComponent%02d", longDir, i),
				Kind:      "function",
				Language:  "go",
				IsTest:    true,
				StartLine: 1,
				EndLine:   20,
			},
		)
		snap.Edges = append(snap.Edges, exactdeadcode.EdgeRecord{
			SourceUID:        testFnUID,
			TargetUID:        testOnlyUID,
			EdgeKind:         exactdeadcode.EdgeKindCalls,
			SourcePath:       testPath,
			ResolutionMethod: localsqlite.ResolutionCompilerGo,
			Line:             10,
		})
	}

	reader := &worstCaseSnapshotReader{
		schemaTestReader: schemaTestReader{
			status: localsqlite.IndexStatus{
				Store:         "sqlite",
				SchemaVersion: 2,
				Extractors:    []string{localsqlite.ExtractorGoAST},
				Languages:     []string{"go"},
			},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
		},
		snap: snap,
	}

	svc := localquery.NewService(reader)
	env, err := svc.Execute(context.Background(), ToolFindDeadCode, map[string]any{"limit": 50})
	if err != nil || env.Error != nil {
		t.Fatalf("Execute(find_dead_code) = (%+v, %v)", env, err)
	}

	for _, tc := range []struct {
		name    string
		shape   resultshape.Mode
		compact bool
	}{
		{"structured_compact", resultshape.Structured, true},
		{"structured_pretty", resultshape.Structured, false},
		{"dual_compact", resultshape.Dual, true},
		{"dual_pretty", resultshape.Dual, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, cut, rawLen, renderErr := RenderEnvelope(ToolFindDeadCode, env, RenderOptions{
				Shape:      tc.shape,
				Compact:    tc.compact,
				ByteBudget: DefaultResponseByteBudget,
			})
			t.Logf("%s: rawLen=%d cut=%v isErr=%v", tc.name, rawLen, cut, res.IsError)
			if renderErr != nil || res.IsError {
				t.Fatalf("RenderEnvelope(%s) error=%v isErr=%v", tc.name, renderErr, res.IsError)
			}
			if rawLen > DefaultResponseByteBudget {
				t.Fatalf("RenderEnvelope(%s) len=%d > budget %d", tc.name, rawLen, DefaultResponseByteBudget)
			}
			if cut {
				t.Errorf("RenderEnvelope(%s) unexpectedly required localstdio budget cut (len=%d); tighten deadCodeReportMaxBytes", tc.name, rawLen)
			}
		})
	}
}
