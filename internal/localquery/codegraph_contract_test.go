// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
)

// Compile-time assertions proving localquery DTOs are exact type aliases to
// github.com/eshu-hq/eshu-sdk/wirecontract/codegraph (zero mirrored structs).
var (
	_ codegraph.LineRange            = LineRange{}
	_ codegraph.ChangedFile          = ChangedFile{}
	_ codegraph.SymbolRecord         = SymbolRecord{}
	_ codegraph.TraversalHit         = TraversalHit{}
	_ codegraph.ChangedSymbolImpact  = ChangedSymbolImpact{}
	_ codegraph.DetectChangesSummary = DetectChangesSummary{}
	_ codegraph.DetectChangesRequest = DetectChangesRequest{}
	_ codegraph.DetectChangesData    = DetectChangesData{}
	_ codegraph.RepoMapRequest       = RepoMapRequest{}
	_ codegraph.RepoMapHub           = RepoMapHub{}
	_ codegraph.ModuleCluster        = ModuleCluster{}
	_ codegraph.RepoMapData          = RepoMapData{}
	_ codegraph.LineRange            = localsqlite.LineRange{}
	_ codegraph.SymbolRecord         = localsqlite.SymbolRecord{}
	_ codegraph.ModuleCluster        = localsqlite.ModuleCluster{}
)

func TestWirecontractCodegraphRequestAndResponseValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	symCore := localsqlite.SymbolRecord{
		UID: "pkg/core/core.go:function:Compute", Path: "pkg/core/core.go", Name: "Compute",
		Qualified: "pkg/core.Compute", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
		Exported: true, StartLine: 10, EndLine: 25, ModulePath: "pkg/core",
	}
	caller := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/api/h.ts:function:Handle", Path: "pkg/api/h.ts", Name: "Handle",
			Qualified: "pkg/api.Handle", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter,
			Exported: true, StartLine: 1, EndLine: 10, ModulePath: "pkg/api",
		},
		Depth: 1, ResolutionMethod: localsqlite.ResolutionImportBinding, CallLine: 5,
	}

	r := &stubReader{
		worktreeRoot: "/repo",
		status: localsqlite.IndexStatus{
			Store:        codegraph.StoreSQLite,
			WorktreeRoot: "/repo",
			FileCount:    2,
			NodeCount:    2,
			EdgeCount:    1,
			Languages:    []string{"go", "typescript"},
			Extractors:   []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter},
		},
		freshness: localsqlite.FreshnessReport{State: "fresh"},
		symbols:   []localsqlite.SymbolRecord{symCore},
		callers:   map[string][]localsqlite.TraversalHit{symCore.UID: {caller}},
		hubs:      []localsqlite.HubRecord{{Symbol: symCore, InDegree: 1, OutCount: 0}},
		clusters: []localsqlite.ModuleCluster{
			{ModulePath: "pkg/core", FileCount: 1, SymbolCount: 1, Languages: []string{"go"}, TopSymbols: []string{"Compute"}},
		},
	}
	gitRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("diff --git a/pkg/core/core.go b/pkg/core/core.go\n--- a/pkg/core/core.go\n+++ a/pkg/core/core.go\n@@ -12,1 +12,2 @@\n"), nil
	}
	svc := NewService(r, WithGitRunner(gitRunner))

	// Valid DetectChanges request & response pass all codegraph validators.
	dcReq := DetectChangesRequest{BaseRef: "HEAD", MaxDepth: 3, MaxCallersPerSymbol: 10, Limit: 25}
	if err := codegraph.ValidateDetectChangesRequest(dcReq); err != nil {
		t.Fatalf("ValidateDetectChangesRequest: %v", err)
	}
	dcEnv, err := svc.DetectChanges(ctx, dcReq)
	if err != nil || dcEnv.Error != nil {
		t.Fatalf("DetectChanges = (%+v, %v)", dcEnv, err)
	}
	dcData, ok := dcEnv.Data.(codegraph.DetectChangesData)
	if !ok {
		t.Fatalf("DetectChanges data type = %T, want codegraph.DetectChangesData", dcEnv.Data)
	}
	if err := codegraph.ValidateDetectChangesData(dcData); err != nil {
		t.Fatalf("ValidateDetectChangesData: %v", err)
	}
	if err := codegraph.ValidateDetectChangesTruth(dcEnv.Truth, codegraph.StoreSQLite); err != nil {
		t.Fatalf("ValidateDetectChangesTruth: %v", err)
	}

	// Invalid DetectChangesRequest via codegraph validator returns invalid_argument.
	badDCEnv, err := svc.DetectChanges(ctx, DetectChangesRequest{CommitRange: "-evil"})
	if err != nil || badDCEnv.Error == nil || badDCEnv.Error.Code != wirecontract.ErrorCodeInvalidArgument {
		t.Fatalf("DetectChanges(invalid commit_range) = (%+v, %v), want invalid_argument", badDCEnv, err)
	}

	// Valid RepoMap request & response pass all codegraph validators.
	rmReq := RepoMapRequest{MaxHubs: 10, MaxClusters: 10, MaxBytes: 6000}
	if err := codegraph.ValidateRepoMapRequest(rmReq); err != nil {
		t.Fatalf("ValidateRepoMapRequest: %v", err)
	}
	rmEnv, err := svc.GetRepoMap(ctx, rmReq)
	if err != nil || rmEnv.Error != nil {
		t.Fatalf("GetRepoMap = (%+v, %v)", rmEnv, err)
	}
	rmData, ok := rmEnv.Data.(codegraph.RepoMapData)
	if !ok {
		t.Fatalf("GetRepoMap data type = %T, want codegraph.RepoMapData", rmEnv.Data)
	}
	if err := codegraph.ValidateRepoMapData(rmData); err != nil {
		t.Fatalf("ValidateRepoMapData: %v", err)
	}
	if err := codegraph.ValidateRepoMapTruth(rmEnv.Truth, codegraph.StoreSQLite); err != nil {
		t.Fatalf("ValidateRepoMapTruth: %v", err)
	}

	// Invalid RepoMapRequest via codegraph validator returns invalid_argument.
	badRMEnv, err := svc.GetRepoMap(ctx, RepoMapRequest{MaxHubs: -1})
	if err != nil || badRMEnv.Error == nil || badRMEnv.Error.Code != wirecontract.ErrorCodeInvalidArgument {
		t.Fatalf("GetRepoMap(negative max_hubs) = (%+v, %v), want invalid_argument", badRMEnv, err)
	}

	// Runtime fail-closed contract validation rejects malformed store data.
	badSym := localsqlite.SymbolRecord{
		UID: "bad", Path: "bad.go", Name: "Bad", Qualified: "p.Bad",
		Kind: "function", Language: "go", Extractor: "unknown_extractor", StartLine: 1, EndLine: 2,
	}
	badReader := &stubReader{
		worktreeRoot: "/repo",
		status:       localsqlite.IndexStatus{Store: codegraph.StoreSQLite, WorktreeRoot: "/repo", Extractors: []string{"unknown_extractor"}},
		freshness:    localsqlite.FreshnessReport{State: "fresh"},
		symbols:      []localsqlite.SymbolRecord{badSym},
		hubs:         []localsqlite.HubRecord{{Symbol: badSym, InDegree: 1}},
	}
	badSvc := NewService(badReader, WithGitRunner(func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("diff --git a/bad.go b/bad.go\n--- a/bad.go\n+++ b/bad.go\n@@ -1,1 +1,1 @@\n"), nil
	}))
	if env, err := badSvc.DetectChanges(ctx, DetectChangesRequest{}); err == nil || env.Error == nil {
		t.Fatalf("DetectChanges with unknown extractor should fail closed, got (%+v, %v)", env, err)
	}
	if env, err := badSvc.GetRepoMap(ctx, RepoMapRequest{}); err == nil || env.Error == nil {
		t.Fatalf("GetRepoMap with unknown extractor should fail closed, got (%+v, %v)", env, err)
	}
}

func TestSCIPTruthHelpersAndEdgeBranches(t *testing.T) {
	t.Parallel()

	// Parity allowlist edge cases.
	if IsTreeSitterParityProven("   ") {
		t.Fatal("blank language must not be parity-proven")
	}
	gotSorted := sortedLanguageSet(map[string]struct{}{"typescript": {}, "go": {}})
	if len(gotSorted) != 2 || gotSorted[0] != "go" || gotSorted[1] != "typescript" {
		t.Fatalf("sortedLanguageSet = %v, want [go typescript]", gotSorted)
	}

	// Normalization helpers for local-SQLite codegraph schema compliance.
	if got := normalizeLocalCodegraphExtractor(localsqlite.ExtractorSCIP, "typescript"); got != localsqlite.ExtractorTreeSitter {
		t.Errorf("normalizeLocalCodegraphExtractor(scip, ts) = %q, want tree_sitter", got)
	}
	if got := normalizeLocalCodegraphExtractor("custom", "go"); got != "custom" {
		t.Errorf("normalizeLocalCodegraphExtractor(custom, go) = %q, want custom", got)
	}
	if got := normalizeLocalCodegraphResolutionMethod(localsqlite.ResolutionSCIP, "a.go", "a.go"); got != localsqlite.ResolutionSameFile {
		t.Errorf("normalizeLocalCodegraphResolutionMethod(scip same file) = %q, want same_file", got)
	}
	if got := normalizeLocalCodegraphResolutionMethod(localsqlite.ResolutionSCIP, "a.go", "b.go"); got != localsqlite.ResolutionImportBinding {
		t.Errorf("normalizeLocalCodegraphResolutionMethod(scip cross file) = %q, want import_binding", got)
	}
	if got := normalizeLocalCodegraphResolutionMethod("custom", "a.go", "b.go"); got != "custom" {
		t.Errorf("normalizeLocalCodegraphResolutionMethod(custom) = %q, want custom", got)
	}

	// Basis descriptions for SCIP combinations.
	for _, ev := range []extractorEvidence{
		{hasSCIP: true},
		{hasSCIP: true, hasTreeSitter: true},
		{hasSCIP: true, hasLexical: true},
		{hasGoAST: true, hasTreeSitter: true},
	} {
		if describeCallGraphBasis(ev) == "" || describeSymbolBasis(ev, true) == "" || describeSymbolBasis(ev, false) == "" {
			t.Errorf("empty description for %+v", ev)
		}
	}
	if allHitsSCIP(nil) {
		t.Fatal("allHitsSCIP(nil) = true, want false")
	}

	// Zero-hit isFindSymbolExactProven negative/edge branches.
	svcUnprovenGo := NewService(&stubReader{}, WithGoASTExactProven(false), WithParityProvenLanguages("typescript"))
	if svcUnprovenGo.isTreeSitterLanguageProven("   ") {
		t.Fatal("blank language must not be proven")
	}
	svcProvenGo := NewService(&stubReader{}, WithGoASTExactProven(true), WithParityProvenLanguages("go", "typescript"))
	for _, tc := range []struct {
		name   string
		svc    *Service
		status localsqlite.IndexStatus
		want   bool
	}{
		{"empty extractors", svcProvenGo, localsqlite.IndexStatus{}, false},
		{"lexical extractor", svcProvenGo, localsqlite.IndexStatus{Extractors: []string{localsqlite.ExtractorLexical}}, false},
		{"go_ast without GoASTExactProven", svcUnprovenGo, localsqlite.IndexStatus{Extractors: []string{localsqlite.ExtractorGoAST}, Languages: []string{"go"}}, false},
		{"tree_sitter without languages", svcProvenGo, localsqlite.IndexStatus{Extractors: []string{localsqlite.ExtractorTreeSitter}}, false},
		{"blank language entry", svcProvenGo, localsqlite.IndexStatus{Extractors: []string{localsqlite.ExtractorGoAST}, Languages: []string{""}}, false},
		{"go indexed with tree_sitter unproven", svcUnprovenGo, localsqlite.IndexStatus{FileCount: 1, Extractors: []string{localsqlite.ExtractorTreeSitter}, Languages: []string{"go"}}, false},
		{"go indexed with tree_sitter proven", svcProvenGo, localsqlite.IndexStatus{FileCount: 1, Extractors: []string{localsqlite.ExtractorTreeSitter}, Languages: []string{"go"}}, true},
		{"go indexed with tree_sitter proven but empty index", svcProvenGo, localsqlite.IndexStatus{FileCount: 0, Extractors: []string{localsqlite.ExtractorTreeSitter}, Languages: []string{"go"}}, false},
		{"go indexed with skipped files", svcProvenGo, localsqlite.IndexStatus{FileCount: 1, Extractors: []string{localsqlite.ExtractorGoAST}, Languages: []string{"go"}, SkippedFiles: []string{"a.go"}}, false},
		{"non-go language with go_ast only", svcProvenGo, localsqlite.IndexStatus{FileCount: 1, Extractors: []string{localsqlite.ExtractorGoAST}, Languages: []string{"python"}}, false},
	} {
		if got := tc.svc.isFindSymbolExactProven(nil, tc.status); got != tc.want {
			t.Errorf("isFindSymbolExactProven(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAdversarialReviewRegressions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("out-of-range offset over non-SCIP callers stays derived even when AllFilesSCIPCovered", func(t *testing.T) {
		store, wtRoot := createLocalQueryTestSQLite(t, [][4]string{
			{"uid:A", "uid:B", "pkg/a.go", localsqlite.ResolutionSameFile},
		}, `["pkg/a.go","pkg/b.go","pkg/c.go"]`)
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		env, err := svc.Execute(ctx, ToolGetCallers, map[string]any{
			"symbol": "FuncB",
			"offset": 10,
		})
		if err != nil || env.Error != nil {
			t.Fatalf("get_callers(offset=10) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("out-of-range offset over heuristic callers promoted to %q, want derived", env.Truth.Level)
		}
	})

	t.Run("get_repo_map at max_bytes=512 with large counts and unavailable freshness stays schema-valid", func(t *testing.T) {
		hubs := make([]localsqlite.HubRecord, 25)
		clusters := make([]localsqlite.ModuleCluster, 20)
		for i := range hubs {
			hubs[i] = localsqlite.HubRecord{
				Symbol: localsqlite.SymbolRecord{
					UID: "pkg/a.go:fn:F", Path: "pkg/a.go", Name: "F", Qualified: "pkg.F",
					Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
					Exported: true, StartLine: 1, EndLine: 5, ModulePath: "pkg",
				},
				InDegree: 100 - i,
			}
		}
		for i := range clusters {
			clusters[i] = localsqlite.ModuleCluster{
				ModulePath: "pkg/sub", FileCount: 50, SymbolCount: 500,
				Languages: []string{"go"}, TopSymbols: []string{"F"},
			}
		}
		r := &stubReader{
			worktreeRoot: "/very/long/worktree/root/path/for/repo/map/budget/test",
			status: localsqlite.IndexStatus{
				Store:        "sqlite",
				WorktreeRoot: "/very/long/worktree/root/path/for/repo/map/budget/test",
				FileCount:    1000000,
				NodeCount:    10000000,
				EdgeCount:    50000000,
				Languages:    []string{"go", "typescript", "python"},
				Extractors:   []string{localsqlite.ExtractorGoAST},
			},
			freshness: localsqlite.FreshnessReport{State: "unavailable"},
			hubs:      hubs,
			clusters:  clusters,
		}
		svc := NewService(r)
		env, err := svc.GetRepoMap(ctx, RepoMapRequest{MaxBytes: MinRepoMapMaxBytes})
		if err != nil || env.Error != nil {
			t.Fatalf("GetRepoMap(512) = (%+v, %v)", env, err)
		}
		if err := codegraph.ValidateRepoMapTruth(env.Truth, codegraph.StoreSQLite); err != nil {
			t.Fatalf("ValidateRepoMapTruth failed: %v", err)
		}
		for _, om := range env.Truth.Omissions {
			if om.Section != "hubs" && om.Section != "clusters" && om.Section != "metadata" {
				t.Errorf("invalid omission section %q", om.Section)
			}
			if om.Detail != "response_byte_budget" {
				t.Errorf("invalid omission detail %q, want response_byte_budget", om.Detail)
			}
		}
		raw, err := json.Marshal(env)
		if err != nil {
			t.Fatalf("marshal env: %v", err)
		}
		if len(raw) > MinRepoMapMaxBytes {
			t.Fatalf("env len = %d, want <= %d (%s)", len(raw), MinRepoMapMaxBytes, string(raw))
		}
	})

	t.Run("direct DetectChanges rejects hosted-only CommitRange and ChangedFiles", func(t *testing.T) {
		svc := NewService(&stubReader{})
		envCR, err := svc.DetectChanges(ctx, DetectChangesRequest{CommitRange: "main..HEAD"})
		if err != nil || envCR.Error == nil || envCR.Error.Code != wirecontract.ErrorCodeInvalidArgument {
			t.Fatalf("DetectChanges(CommitRange) = (%+v, %v), want invalid_argument", envCR, err)
		}
		envCF, err := svc.DetectChanges(ctx, DetectChangesRequest{
			ChangedFiles: []ChangedFile{{Path: "pkg/a.go", Status: "modified"}},
		})
		if err != nil || envCF.Error == nil || envCF.Error.Code != wirecontract.ErrorCodeInvalidArgument {
			t.Fatalf("DetectChanges(ChangedFiles) = (%+v, %v), want invalid_argument", envCF, err)
		}
	})
}
