// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestAllExtractorBasisDescriptionsAndTruthGuards(t *testing.T) {
	t.Parallel()

	combos := []struct {
		ev        extractorEvidence
		wantBasis wirecontract.TruthBasis
		noGoAST   bool
	}{
		{extractorEvidence{hasGoAST: true}, wirecontract.TruthBasisSemanticFacts, false},
		{extractorEvidence{hasTreeSitter: true}, wirecontract.TruthBasisSemanticFacts, true},
		{extractorEvidence{hasGoAST: true, hasTreeSitter: true}, wirecontract.TruthBasisSemanticFacts, false},
		{extractorEvidence{hasLexical: true}, wirecontract.TruthBasisContentIndex, true},
		{extractorEvidence{hasGoAST: true, hasLexical: true}, wirecontract.TruthBasisHybrid, false},
		{extractorEvidence{hasTreeSitter: true, hasLexical: true}, wirecontract.TruthBasisHybrid, true},
		{extractorEvidence{hasGoAST: true, hasTreeSitter: true, hasLexical: true}, wirecontract.TruthBasisHybrid, false},
		{extractorEvidence{}, wirecontract.TruthBasisHybrid, true},
	}

	for _, tc := range combos {
		if got := tc.ev.basis(nil); got != tc.wantBasis {
			t.Errorf("%+v basis = %q, want %q", tc.ev, got, tc.wantBasis)
		}
		cgDesc := describeCallGraphBasis(tc.ev)
		symExact := describeSymbolBasis(tc.ev, true)
		symDerived := describeSymbolBasis(tc.ev, false)
		if cgDesc == "" || symExact == "" || symDerived == "" {
			t.Errorf("empty description for %+v", tc.ev)
		}
		if tc.noGoAST {
			for _, d := range []string{cgDesc, symExact, symDerived} {
				if strings.Contains(strings.ToLower(d), "go/ast") {
					t.Errorf("%+v description falsely mentions go/ast: %q", tc.ev, d)
				}
			}
		}
	}

	// newTruthEnvelope must never allow authoritative_graph in local mode.
	env := newTruthEnvelope(ToolFindSymbol, wirecontract.TruthLevelDerived, wirecontract.TruthBasisAuthoritativeGraph, wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh}, "test")
	if env.Basis != wirecontract.TruthBasisHybrid || env.Backend != "" {
		t.Fatalf("unexpected truth guard result: %+v", env)
	}
}

func TestArgDecodersAndEdgeCases(t *testing.T) {
	t.Parallel()

	// argInt valid types & invalid edge cases.
	for _, v := range []any{int(5), int32(5), int64(5), float64(5), json.Number("5")} {
		got, present, err := argInt(map[string]any{"n": v}, "n")
		if err != nil || !present || got != 5 {
			t.Fatalf("argInt(%T) = (%d, %v, %v), want 5", v, got, present, err)
		}
	}
	for _, bad := range []any{math.NaN(), math.Inf(1), 1.5, json.Number("bad"), "str"} {
		if _, _, err := argInt(map[string]any{"n": bad}, "n"); err == nil {
			t.Fatalf("argInt(%v) succeeded, want error", bad)
		}
	}

	// Type errors across decoders.
	badCases := []struct {
		fn   func(map[string]any) error
		args map[string]any
	}{
		{func(a map[string]any) error { _, e := decodeFindSymbolArgs(a); return e }, map[string]any{"match_mode": 1}},
		{func(a map[string]any) error { _, e := decodeFindSymbolArgs(a); return e }, map[string]any{"entity_type": 1}},
		{func(a map[string]any) error { _, e := decodeFindSymbolArgs(a); return e }, map[string]any{"entity_types": 1}},
		{func(a map[string]any) error { _, e := decodeFindSymbolArgs(a); return e }, map[string]any{"language": 1}},
		{func(a map[string]any) error { _, e := decodeFindSymbolArgs(a); return e }, map[string]any{"offset": -1}},
		{func(a map[string]any) error { _, e := decodeFindSymbolArgs(a); return e }, map[string]any{"repo_id": 1}},
		{func(a map[string]any) error { _, e := decodeTraversalArgs(a); return e }, map[string]any{"symbol": 1}},
		{func(a map[string]any) error { _, e := decodeTraversalArgs(a); return e }, map[string]any{"entity_id": 1}},
		{func(a map[string]any) error { _, e := decodeTraversalArgs(a); return e }, map[string]any{"uid": 1}},
		{func(a map[string]any) error { _, e := decodeTraversalArgs(a); return e }, map[string]any{"limit": 999}},
		{func(a map[string]any) error { _, e := decodeTraversalArgs(a); return e }, map[string]any{"offset": -1}},
		{func(a map[string]any) error { _, e := decodeTraversalArgs(a); return e }, map[string]any{"fields": 1}},
		{func(a map[string]any) error { _, e := decodeTraversalArgs(a); return e }, map[string]any{"repo_id": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"start": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"start_entity_id": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"end": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"end_entity_id": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"max_depth": 99}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"limit": 99}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"offset": -1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"fields": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"repo_id": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"cross_repo": "yes"}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"start_repo_id": 1}},
		{func(a map[string]any) error { _, e := decodeCallChainArgs(a); return e }, map[string]any{"end_repo_id": 1}},
		{func(a map[string]any) error { _, e := decodeDeadCodeArgs(a); return e }, map[string]any{"exclude_decorated_with": 1}},
		{func(a map[string]any) error { _, e := decodeDeadCodeArgs(a); return e }, map[string]any{"fields": 1}},
		{func(a map[string]any) error { _, e := decodeDeadCodeArgs(a); return e }, map[string]any{"repo_id": 1}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"base_ref": 1}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"include_untracked": 1}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"max_depth": 99}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"max_callers_per_symbol": 99}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"limit": 999}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"offset": -1}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"fields": 1}},
		{func(a map[string]any) error { _, e := decodeDetectChangesArgs(a); return e }, map[string]any{"repo_id": 1}},
		{func(a map[string]any) error { _, e := decodeRepoMapArgs(a); return e }, map[string]any{"max_clusters": 999}},
		{func(a map[string]any) error { _, e := decodeRepoMapArgs(a); return e }, map[string]any{"fields": 1}},
		{func(a map[string]any) error { _, e := decodeRepoMapArgs(a); return e }, map[string]any{"repo_id": 1}},
	}
	for i, tc := range badCases {
		if err := tc.fn(tc.args); err == nil {
			t.Errorf("case %d (%v) succeeded, want error", i, tc.args)
		}
	}

	// Direct typed struct validation bounds for detect_changes, repo_map, call_chain, traversal, dead_code, find_symbol.
	svc := NewService(&stubReader{status: localsqlite.IndexStatus{Store: "sqlite"}, freshness: localsqlite.FreshnessReport{State: "fresh"}})
	ctx := context.Background()
	assertErrEnv := func(name string, env wirecontract.ResponseEnvelope, err error) {
		t.Helper()
		if err != nil || env.Error == nil {
			t.Fatalf("%s: expected error envelope, got (%+v, %v)", name, env, err)
		}
	}
	env, err := svc.DetectChanges(ctx, DetectChangesRequest{MaxDepth: 99})
	assertErrEnv("DetectChanges.MaxDepth", env, err)
	env, err = svc.DetectChanges(ctx, DetectChangesRequest{MaxCallersPerSymbol: 99})
	assertErrEnv("DetectChanges.MaxCallersPerSymbol", env, err)
	env, err = svc.DetectChanges(ctx, DetectChangesRequest{Limit: 999})
	assertErrEnv("DetectChanges.Limit", env, err)
	env, err = svc.DetectChanges(ctx, DetectChangesRequest{Offset: -1})
	assertErrEnv("DetectChanges.Offset", env, err)
	env, err = svc.GetRepoMap(ctx, RepoMapRequest{MaxClusters: 999})
	assertErrEnv("GetRepoMap.MaxClusters", env, err)
	env, err = svc.FindFunctionCallChain(ctx, FindFunctionCallChainRequest{Start: "A", End: "B", MaxDepth: 99})
	assertErrEnv("CallChain.MaxDepth", env, err)
	env, err = svc.FindFunctionCallChain(ctx, FindFunctionCallChainRequest{Start: "A", End: "B", Limit: 99})
	assertErrEnv("CallChain.Limit", env, err)
	env, err = svc.FindFunctionCallChain(ctx, FindFunctionCallChainRequest{Start: "A", End: "B", Offset: -1})
	assertErrEnv("CallChain.Offset", env, err)
	env, err = svc.GetCallers(ctx, TraversalRequest{Symbol: "A", Limit: 999})
	assertErrEnv("GetCallers.Limit", env, err)
	env, err = svc.GetCallers(ctx, TraversalRequest{Symbol: "A", Offset: -1})
	assertErrEnv("GetCallers.Offset", env, err)
	env, err = svc.FindSymbol(ctx, FindSymbolRequest{Symbol: "A", Offset: -1})
	assertErrEnv("FindSymbol.Offset", env, err)
}

func TestDefaultGitRunnerAndGitDiffEdgeCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Exercise defaultGitRunner + stripAmbientGitEnv against a real temp git repo.
	repoDir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, string(out))
		}
	}
	runGit("init", "-q", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repoDir, "a.go"), []byte("package a\nfunc F() {}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGit("add", ".")
	runGit("commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(repoDir, "a.go"), []byte("package a\nfunc F() { _ = 1 }\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(mod): %v", err)
	}

	out, err := defaultGitRunner(ctx, repoDir, "diff", "--unified=0", "--")
	if err != nil || !strings.Contains(string(out), "a.go") {
		t.Fatalf("defaultGitRunner(diff) = (%q, %v)", string(out), err)
	}
	if _, err := defaultGitRunner(ctx, repoDir, "rev-parse", "no-such-ref-xyz"); err == nil {
		t.Fatal("defaultGitRunner(bad ref) succeeded, want error")
	}
	stripped := stripAmbientGitEnv([]string{"PATH=/bin", "GIT_DIR=/bad", "GIT_WORK_TREE=/bad", "HOME=/tmp"})
	if len(stripped) != 2 {
		t.Fatalf("stripAmbientGitEnv = %v, want 2 entries", stripped)
	}

	// Hunk header & quoted path edge cases.
	if _, ok := parseHunkHeader("not a hunk", false); ok {
		t.Fatal("invalid hunk header should fail")
	}
	if _, ok := parseHunkHeader("@@ -1 +1", false); ok {
		t.Fatal("unterminated hunk header should fail")
	}
	if lr, ok := parseHunkHeader("@@ -0,0 +0,0 @@", false); !ok || lr.Start != 1 || lr.End != 1 {
		t.Fatalf("zero-count hunk = (%+v, %v), want 1..1", lr, ok)
	}
	if lr, ok := parseHunkHeader("@@ -0,0 +0,0 @@", true); !ok || lr.Start != 1 || lr.End != 1 {
		t.Fatalf("deleted zero-count hunk = (%+v, %v), want 1..1", lr, ok)
	}
	if findClosingQuote(`"abc\"def"`) != 9 {
		t.Fatalf("findClosingQuote escaped quote failed: %d", findClosingQuote(`"abc\"def"`))
	}

	// Tie-breaker sorting in repo_map hubs & clusters + error propagation on reader failure.
	hubs, _ := toRankedRepoMapHubs([]localsqlite.HubRecord{
		{Symbol: localsqlite.SymbolRecord{UID: "b", Path: "b.go", StartLine: 2}, InDegree: 5, OutCount: 1},
		{Symbol: localsqlite.SymbolRecord{UID: "a", Path: "a.go", StartLine: 1}, InDegree: 5, OutCount: 1},
		{Symbol: localsqlite.SymbolRecord{UID: "c", Path: "a.go", StartLine: 1}, InDegree: 5, OutCount: 2},
	})
	if hubs[0].UID != "c" || hubs[1].UID != "a" || hubs[2].UID != "b" {
		t.Fatalf("unexpected hub sort order: %+v", hubs)
	}
	clusters := sortModuleClusters([]localsqlite.ModuleCluster{
		{ModulePath: "b", IncomingRefs: 1, SymbolCount: 2, FileCount: 1},
		{ModulePath: "a", IncomingRefs: 1, SymbolCount: 2, FileCount: 2},
		{ModulePath: "c", IncomingRefs: 1, SymbolCount: 5, FileCount: 1},
	})
	if clusters[0].ModulePath != "c" || clusters[1].ModulePath != "a" || clusters[2].ModulePath != "b" {
		t.Fatalf("unexpected cluster sort order: %+v", clusters)
	}

	// Error propagation from reader on GetRepoMap, FindDeadCode, GetIndexStatus, FindFunctionCallChain, DetectChanges.
	failReader := &stubReader{err: errors.New("io error")}
	failSvc := NewService(failReader, WithGitRunner(func(_ context.Context, _ string, _ ...string) ([]byte, error) { return nil, nil }))
	for _, fn := range []func() error{
		func() error { _, e := failSvc.GetRepoMap(ctx, RepoMapRequest{}); return e },
		func() error { _, e := failSvc.FindDeadCode(ctx, FindDeadCodeRequest{}); return e },
		func() error { _, e := failSvc.GetIndexStatus(ctx, GetIndexStatusRequest{}); return e },
		func() error {
			_, e := failSvc.FindFunctionCallChain(ctx, FindFunctionCallChainRequest{StartEntityID: "a", EndEntityID: "b"})
			return e
		},
		func() error { _, e := failSvc.DetectChanges(ctx, DetectChangesRequest{}); return e },
	} {
		if err := fn(); err == nil {
			t.Fatal("expected propagated reader error")
		}
	}

	// Pagination, fields edge cases, and stale DetectChanges/GetRepoMap/FindDeadCode/FindFunctionCallChain.
	assertStalePaginationAndFieldsEdgeCases(t, ctx)
}

func assertStalePaginationAndFieldsEdgeCases(t *testing.T, ctx context.Context) {
	t.Helper()
	syms := []localsqlite.SymbolRecord{
		{UID: "a.go:function:F1", Path: "a.go", Name: "F1", Qualified: "a.F1", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5},
		{UID: "a.go:function:F2", Path: "a.go", Name: "F2", Qualified: "a.F2", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 6, EndLine: 10},
		{UID: "b.go:function:F3", Path: "b.go", Name: "F3", Qualified: "b.F3", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5},
	}
	staleReader := &stubReader{
		status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}},
		freshness: localsqlite.FreshnessReport{State: "stale"},
		symbols:   syms,
		deadCode:  syms,
		chains:    []localsqlite.CallChain{{Depth: 1, Nodes: syms[:2]}},
	}
	staleSvc := NewService(staleReader, WithGitRunner(func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == "diff" {
			return []byte("diff --git a/a.go b/a.go\n--- a/a.go\n+++ a/a.go\n@@ -1,10 +1,10 @@\ndiff --git a/b.go b/b.go\n--- a/b.go\n+++ a/b.go\n@@ -1,5 +1,5 @@\n"), nil
		}
		return nil, nil
	}))
	dcEnv, err := staleSvc.DetectChanges(ctx, DetectChangesRequest{Limit: 1, Offset: 0, Fields: []string{"symbol.name", "symbol.name"}})
	if err != nil || dcEnv.Error != nil || dcEnv.Truth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("stale DetectChanges = (%+v, %v)", dcEnv, err)
	}
	if rmEnv, err := staleSvc.GetRepoMap(ctx, RepoMapRequest{}); err != nil || rmEnv.Error != nil || rmEnv.Truth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("stale GetRepoMap = (%+v, %v)", rmEnv, err)
	}
	if fcEnv, err := staleSvc.FindFunctionCallChain(ctx, FindFunctionCallChainRequest{StartEntityID: "u1", EndEntityID: "u2", Limit: 1}); err != nil || fcEnv.Error != nil || fcEnv.Truth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("stale FindFunctionCallChain = (%+v, %v)", fcEnv, err)
	}
	if fdEnv, err := staleSvc.FindDeadCode(ctx, FindDeadCodeRequest{Limit: 1}); err != nil || fdEnv.Error != nil || fdEnv.Truth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("stale FindDeadCode = (%+v, %v)", fdEnv, err)
	}
	if page, tot, next, trunc := paginateSymbols(syms, 10, 5); page != nil || tot != 3 || next != nil || trunc {
		t.Fatalf("paginateSymbols past end = (%v, %d, %v, %v)", page, tot, next, trunc)
	}
	// Fields validation: >64, blank, invalid char, missing path in extractPathValue.
	tooMany := make([]string, MaxFieldsCount+1)
	for i := range tooMany {
		tooMany[i] = "name"
	}
	if _, err := validateAndParseFields(tooMany); err == nil {
		t.Fatal("expected error for >64 fields")
	}
	if _, err := validateAndParseFields([]string{"  "}); err == nil {
		t.Fatal("expected error for blank field")
	}
	if _, err := validateAndParseFields([]string{"bad$field"}); err == nil {
		t.Fatal("expected error for invalid field char")
	}
	if _, ok := extractPathValue(map[string]any{"a": 1}, []string{"missing"}); ok {
		t.Fatal("expected false for missing path")
	}
	if _, ok := extractPathValue([]any{map[string]any{"x": 1}}, []string{"missing"}); ok {
		t.Fatal("expected false for missing path in slice")
	}
	if _, _, ok := parseRangeSpec(""); ok {
		t.Fatal("expected false for empty range spec")
	}
	if _, _, ok := parseRangeSpec("abc"); ok {
		t.Fatal("expected false for non-numeric range spec")
	}
	if _, _, ok := parseRangeSpec("1,abc"); ok {
		t.Fatal("expected false for non-numeric range count")
	}

	// nextOffsetPtr non-nil + empty results + DetectChanges git error & 0 changed files + RepoMap validation errors.
	if next, trunc := nextOffsetPtr(0, 1, 5); !trunc || next == nil || *next != 1 {
		t.Fatalf("nextOffsetPtr(0,1,5) = (%v, %v), want 1/true", next, trunc)
	}
	emptyReader := &stubReader{
		status:    localsqlite.IndexStatus{WorktreeRoot: "/wt"},
		freshness: localsqlite.FreshnessReport{State: "fresh"},
	}
	emptySvc := NewService(emptyReader, WithGitRunner(func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, nil
	}))
	if env, err := emptySvc.DetectChanges(ctx, DetectChangesRequest{}); err != nil || env.Error != nil {
		t.Fatalf("empty DetectChanges = (%+v, %v)", env, err)
	}
	if env, err := emptySvc.GetCallers(ctx, TraversalRequest{EntityID: "u1"}); err != nil || env.Error != nil {
		t.Fatalf("empty GetCallers = (%+v, %v)", env, err)
	}
	if env, err := emptySvc.FindFunctionCallChain(ctx, FindFunctionCallChainRequest{StartEntityID: "u1", EndEntityID: "u2"}); err != nil || env.Error != nil {
		t.Fatalf("empty CallChain = (%+v, %v)", env, err)
	}
	if env, err := emptySvc.GetIndexStatus(ctx, GetIndexStatusRequest{}); err != nil || env.Error != nil {
		t.Fatalf("empty GetIndexStatus = (%+v, %v)", env, err)
	}
	if env, err := emptySvc.GetRepoMap(ctx, RepoMapRequest{MaxHubs: 999}); err != nil || env.Error == nil {
		t.Fatalf("expected invalid max_hubs: (%+v, %v)", env, err)
	}
	if env, err := emptySvc.GetRepoMap(ctx, RepoMapRequest{MaxBytes: 100}); err != nil || env.Error == nil {
		t.Fatalf("expected invalid max_bytes: (%+v, %v)", env, err)
	}
	if env, err := emptySvc.GetRepoMap(ctx, RepoMapRequest{Fields: []string{"bad..field"}}); err != nil || env.Error == nil {
		t.Fatalf("expected invalid fields: (%+v, %v)", env, err)
	}
	if env, err := emptySvc.GetRepoMap(ctx, RepoMapRequest{RepoID: "wrong-repo"}); err != nil || env.Error == nil {
		t.Fatalf("expected invalid repo_id: (%+v, %v)", env, err)
	}
	errGitSvc := NewService(emptyReader, WithGitRunner(func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, errors.New("git failed")
	}))
	if _, err := errGitSvc.DetectChanges(ctx, DetectChangesRequest{}); err == nil {
		t.Fatal("expected git error propagation in DetectChanges")
	}
}
