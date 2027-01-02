// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

type stubReader struct {
	worktreeRoot        string
	status              localsqlite.IndexStatus
	freshness           localsqlite.FreshnessReport
	symbols             []localsqlite.SymbolRecord
	callers             map[string][]localsqlite.TraversalHit
	callees             map[string][]localsqlite.TraversalHit
	chains              []localsqlite.CallChain
	chainWalkRows       int
	chainWalkTruncated  bool
	deadCode            []localsqlite.SymbolRecord
	symbolRootsExcluded int
	deadCodeSnapshot    exactdeadcode.Snapshot
	snapshotErr         error
	hubs                []localsqlite.HubRecord
	clusters            []localsqlite.ModuleCluster
	err                 error
}

func (r *stubReader) WorktreeRoot() string { return r.worktreeRoot }
func (r *stubReader) CheckFreshness(_ context.Context, _ string) (localsqlite.FreshnessReport, error) {
	if r.err != nil {
		return localsqlite.FreshnessReport{}, r.err
	}
	return r.freshness, nil
}

func (r *stubReader) FindSymbols(_ context.Context, req localsqlite.SymbolQuery) ([]localsqlite.SymbolRecord, int, error) {
	if r.err != nil {
		return nil, 0, r.err
	}
	var out []localsqlite.SymbolRecord
	for _, s := range r.symbols {
		if req.Symbol == "" || s.Name == req.Symbol || s.Qualified == req.Symbol || (req.MatchMode == "fuzzy" && strings.Contains(strings.ToLower(s.Name), strings.ToLower(req.Symbol))) {
			out = append(out, s)
		}
	}
	return out, len(out), nil
}

func (r *stubReader) SymbolsByFileRanges(_ context.Context, relPath string, _ []localsqlite.LineRange) ([]localsqlite.SymbolRecord, error) {
	if r.err != nil {
		return nil, r.err
	}
	var out []localsqlite.SymbolRecord
	for _, s := range r.symbols {
		if s.Path == relPath {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *stubReader) GetCallers(_ context.Context, uid string, _, _, _ int) ([]localsqlite.TraversalHit, int, error) {
	if r.err != nil {
		return nil, 0, r.err
	}
	hits := r.callers[uid]
	return hits, len(hits), nil
}

func (r *stubReader) GetCallees(_ context.Context, uid string, _, _, _ int) ([]localsqlite.TraversalHit, int, error) {
	if r.err != nil {
		return nil, 0, r.err
	}
	hits := r.callees[uid]
	return hits, len(hits), nil
}

func (r *stubReader) FindCallChains(_ context.Context, _, _ string, _, _, _ int) (localsqlite.CallChainResult, error) {
	if r.err != nil {
		return localsqlite.CallChainResult{}, r.err
	}
	return localsqlite.CallChainResult{
		Chains:        r.chains,
		Total:         len(r.chains),
		WalkRows:      r.chainWalkRows,
		WalkTruncated: r.chainWalkTruncated,
	}, nil
}

func (r *stubReader) FindDeadCode(_ context.Context, _ localsqlite.DeadCodeQuery) (localsqlite.DeadCodeResult, error) {
	if r.err != nil {
		return localsqlite.DeadCodeResult{}, r.err
	}
	return localsqlite.DeadCodeResult{
		Items:               r.deadCode,
		Total:               len(r.deadCode),
		SymbolRootsExcluded: r.symbolRootsExcluded,
	}, nil
}

func (r *stubReader) LoadDeadCodeSnapshot(_ context.Context) (exactdeadcode.Snapshot, error) {
	if r.snapshotErr != nil {
		return exactdeadcode.Snapshot{}, r.snapshotErr
	}
	if r.err != nil {
		return exactdeadcode.Snapshot{}, r.err
	}
	return r.deadCodeSnapshot, nil
}

func (r *stubReader) TopHubs(_ context.Context, _ int) ([]localsqlite.HubRecord, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.hubs, nil
}

func (r *stubReader) ModuleClusters(_ context.Context, _ int) ([]localsqlite.ModuleCluster, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.clusters, nil
}

func (r *stubReader) Status(_ context.Context) (localsqlite.IndexStatus, error) {
	if r.err != nil {
		return localsqlite.IndexStatus{}, r.err
	}
	return r.status, nil
}

func TestTruthHonestyAcrossExtractors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("go_ast only fresh parity-proven find_symbol is exact", func(t *testing.T) {
		r := &stubReader{
			status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols: []localsqlite.SymbolRecord{
				{UID: "a.go:function:Foo", Path: "a.go", Name: "Foo", Qualified: "a.Foo", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5},
			},
		}
		svc := NewService(r, WithGoASTExactProven(true))
		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Foo"})
		if err != nil || env.Error != nil {
			t.Fatalf("Execute(find_symbol) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelExact ||
			env.Truth.Basis != wirecontract.TruthBasisSemanticFacts ||
			env.Truth.Backend != "" ||
			env.Truth.Profile != wirecontract.ProfileLocalLightweight ||
			env.Truth.Capability != "localgraph.find_symbol" {
			t.Fatalf("unexpected truth envelope: %+v", env.Truth)
		}
	})

	t.Run("unproven tree_sitter language stays derived and never mentions go/ast", func(t *testing.T) {
		r := &stubReader{
			status:    localsqlite.IndexStatus{Store: "sqlite", Languages: []string{"scala"}, Extractors: []string{localsqlite.ExtractorTreeSitter}},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols: []localsqlite.SymbolRecord{
				{UID: "app.scala:function:Greet", Path: "app.scala", Name: "Greet", Qualified: "app.Greet", Kind: "function", Language: "scala", Extractor: localsqlite.ExtractorTreeSitter, StartLine: 1, EndLine: 5},
			},
		}
		svc := NewService(r, WithGoASTExactProven(true))
		for _, sym := range []string{"Greet", "MissingZeroHit"} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": sym})
			if err != nil || env.Error != nil {
				t.Fatalf("Execute(find_symbol %s) = (%+v, %v)", sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Fatalf("unproven tree_sitter find_symbol(%s) level = %q, want derived", sym, env.Truth.Level)
			}
			if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
				t.Fatalf("unproven tree_sitter find_symbol(%s) basis = %q, want semantic_facts", sym, env.Truth.Basis)
			}
			if strings.Contains(strings.ToLower(env.Truth.Reason), "go/ast") {
				t.Fatalf("unproven tree_sitter find_symbol(%s) reason falsely mentions go/ast: %q", sym, env.Truth.Reason)
			}
		}
	})

	t.Run("parity-proven tree_sitter language promotes find_symbol to exact without mentioning go/ast", func(t *testing.T) {
		r := &stubReader{
			status:    localsqlite.IndexStatus{Store: "sqlite", FileCount: 1, Languages: []string{"typescript"}, Extractors: []string{localsqlite.ExtractorTreeSitter}},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols: []localsqlite.SymbolRecord{
				{UID: "app.ts:function:Greet", Path: "app.ts", Name: "Greet", Qualified: "app.Greet", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter, StartLine: 1, EndLine: 5},
			},
		}
		svc := NewService(r, WithGoASTExactProven(true))
		for _, sym := range []string{"Greet", "MissingZeroHit"} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": sym})
			if err != nil || env.Error != nil {
				t.Fatalf("Execute(find_symbol %s) = (%+v, %v)", sym, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelExact {
				t.Fatalf("proven tree_sitter find_symbol(%s) level = %q, want exact", sym, env.Truth.Level)
			}
			if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
				t.Fatalf("proven tree_sitter find_symbol(%s) basis = %q, want semantic_facts", sym, env.Truth.Basis)
			}
			if strings.Contains(strings.ToLower(env.Truth.Reason), "go/ast") {
				t.Fatalf("proven tree_sitter find_symbol(%s) reason falsely mentions go/ast: %q", sym, env.Truth.Reason)
			}
		}
	})

	t.Run("lexical only reports content_index and derived", func(t *testing.T) {
		r := &stubReader{
			status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorLexical}},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols: []localsqlite.SymbolRecord{
				{UID: "s.py:function:run", Path: "s.py", Name: "run", Qualified: "s.run", Kind: "function", Language: "python", Extractor: localsqlite.ExtractorLexical, StartLine: 1, EndLine: 5},
			},
		}
		svc := NewService(r, WithGoASTExactProven(true))
		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "run"})
		if err != nil || env.Error != nil {
			t.Fatalf("Execute(find_symbol) = (%+v, %v)", env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived || env.Truth.Basis != wirecontract.TruthBasisContentIndex {
			t.Fatalf("lexical truth = %+v, want derived/content_index", env.Truth)
		}
	})

	t.Run("mixed tree_sitter and lexical reports hybrid without go/ast", func(t *testing.T) {
		r := &stubReader{
			status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorTreeSitter, localsqlite.ExtractorLexical}},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols: []localsqlite.SymbolRecord{
				{UID: "app.ts:function:Handle", Path: "app.ts", Name: "Handle", Qualified: "app.Handle", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter, StartLine: 1, EndLine: 5},
			},
			callers: map[string][]localsqlite.TraversalHit{
				"app.ts:function:Handle": {
					{Symbol: localsqlite.SymbolRecord{UID: "s.py:function:run", Path: "s.py", Name: "run", Qualified: "s.run", Kind: "function", Language: "python", Extractor: localsqlite.ExtractorLexical, StartLine: 1, EndLine: 5}, Depth: 1, ResolutionMethod: localsqlite.ResolutionRepoUniqueName},
				},
			},
		}
		svc := NewService(r, WithGoASTExactProven(true))
		env, err := svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "Handle"})
		if err != nil || env.Error != nil {
			t.Fatalf("Execute(get_callers) = (%+v, %v)", env, err)
		}
		if env.Truth.Basis != wirecontract.TruthBasisHybrid || env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("mixed truth = %+v, want derived/hybrid", env.Truth)
		}
		if strings.Contains(strings.ToLower(env.Truth.Reason), "go/ast") {
			t.Fatalf("mixed tree_sitter+lexical reason falsely mentions go/ast: %q", env.Truth.Reason)
		}
		raw, err := json.Marshal(env)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		if strings.Contains(string(raw), `"backend"`) {
			t.Fatalf("local response must omit truth.backend: %s", string(raw))
		}
	})
}
