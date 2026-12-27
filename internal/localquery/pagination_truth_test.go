// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestPaginatedMixedProvenanceNeverPromotesExact(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("get_callers and get_callees stay derived on paginated mixed-provenance total", func(t *testing.T) {
		store, wtRoot := createLocalQueryTestSQLite(t, [][4]string{
			{"uid:A", "uid:C", "pkg/a.go", localsqlite.ResolutionSCIP},
			{"uid:B", "uid:C", "pkg/b.go", localsqlite.ResolutionSameFile},
			{"uid:C", "uid:A", "pkg/c.go", localsqlite.ResolutionSCIP},
			{"uid:C", "uid:B", "pkg/c.go", localsqlite.ResolutionSameFile},
		}, `["pkg/a.go","pkg/c.go"]`)
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		for _, tc := range []struct {
			tool string
			sym  string
		}{
			{ToolGetCallers, "FuncC"},
			{ToolGetCallees, "FuncC"},
		} {
			for _, offset := range []int{0, 1, 2} {
				env, err := svc.Execute(ctx, tc.tool, map[string]any{
					"symbol":    tc.sym,
					"max_depth": 1,
					"limit":     1,
					"offset":    offset,
				})
				if err != nil || env.Error != nil {
					t.Fatalf("%s(offset=%d) = (%+v, %v)", tc.tool, offset, env, err)
				}
				if env.Truth.Level != wirecontract.TruthLevelDerived {
					t.Errorf("%s(offset=%d) paginated mixed total level = %q, want derived (reason=%q)",
						tc.tool, offset, env.Truth.Level, env.Truth.Reason)
				}
			}
		}
	})

	t.Run("get_callers stays derived on paginated pure-SCIP slice until full result set returned", func(t *testing.T) {
		store, wtRoot := createLocalQueryTestSQLite(t, [][4]string{
			{"uid:A", "uid:C", "pkg/a.go", localsqlite.ResolutionSCIP},
			{"uid:B", "uid:C", "pkg/b.go", localsqlite.ResolutionSCIP},
		}, `["pkg/a.go","pkg/b.go","pkg/c.go"]`)
		svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

		// Paginated slice (limit=1 of total=2) stays derived; full result set promotes to exact.
		page0, err := svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "FuncC", "max_depth": 1, "limit": 1, "offset": 0})
		if err != nil || page0.Error != nil {
			t.Fatalf("get_callers(limit=1,offset=0) = (%+v, %v)", page0, err)
		}
		if page0.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("paginated slice level = %q, want derived", page0.Truth.Level)
		}

		page1, err := svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "FuncC", "max_depth": 1, "limit": 1, "offset": 1})
		if err != nil || page1.Error != nil {
			t.Fatalf("get_callers(limit=1,offset=1) = (%+v, %v)", page1, err)
		}
		if page1.Truth.Level != wirecontract.TruthLevelDerived {
			t.Errorf("second page slice level = %q, want derived", page1.Truth.Level)
		}

		full, err := svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "FuncC", "max_depth": 1, "limit": 10, "offset": 0})
		if err != nil || full.Error != nil {
			t.Fatalf("get_callers(full) = (%+v, %v)", full, err)
		}
		if full.Truth.Level != wirecontract.TruthLevelExact {
			t.Errorf("full result set level = %q, want exact", full.Truth.Level)
		}
	})

	t.Run("find_symbol stays derived on paginated mixed-provenance total", func(t *testing.T) {
		tsSym := localsqlite.SymbolRecord{UID: "a.ts:fn:Handle", Path: "a.ts", Name: "Handle", Qualified: "a.Handle", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter, StartLine: 1, EndLine: 5}
		rsSym := localsqlite.SymbolRecord{UID: "b.rs:fn:Handle", Path: "b.rs", Name: "Handle", Qualified: "b.Handle", Kind: "function", Language: "rust", Extractor: localsqlite.ExtractorTreeSitter, StartLine: 1, EndLine: 5}
		r := &stubReader{
			status: localsqlite.IndexStatus{
				Store:      "sqlite",
				Languages:  []string{"rust", "typescript"},
				Extractors: []string{localsqlite.ExtractorTreeSitter},
			},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols:   []localsqlite.SymbolRecord{tsSym, rsSym},
		}
		svc := NewService(r, WithParityProvenLanguages("typescript"))

		for _, offset := range []int{0, 1, 2} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{
				"symbol": "Handle",
				"limit":  1,
				"offset": offset,
			})
			if err != nil || env.Error != nil {
				t.Fatalf("find_symbol(offset=%d) = (%+v, %v)", offset, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Errorf("find_symbol(offset=%d) paginated mixed total level = %q, want derived", offset, env.Truth.Level)
			}
		}
	})

	t.Run("find_function_call_chain stays derived on paginated mixed-provenance total", func(t *testing.T) {
		symA := localsqlite.SymbolRecord{UID: "a.go:fn:A", Path: "a.go", Name: "A", Qualified: "p.A", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
		symB := localsqlite.SymbolRecord{UID: "b.go:fn:B", Path: "b.go", Name: "B", Qualified: "p.B", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
		symC := localsqlite.SymbolRecord{UID: "c.go:fn:C", Path: "c.go", Name: "C", Qualified: "p.C", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
		r := &stubReader{
			status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}, AllFilesSCIPCovered: false},
			freshness: localsqlite.FreshnessReport{State: "fresh"},
			symbols:   []localsqlite.SymbolRecord{symA, symB, symC},
			chains: []localsqlite.CallChain{
				{Depth: 1, Nodes: []localsqlite.SymbolRecord{symA, symC}, ResolutionMethods: []string{localsqlite.ResolutionSCIP}},
				{Depth: 2, Nodes: []localsqlite.SymbolRecord{symA, symB, symC}, ResolutionMethods: []string{localsqlite.ResolutionSCIP, localsqlite.ResolutionSameFile}},
			},
		}
		svc := NewService(r)

		for _, offset := range []int{0, 1, 2} {
			env, err := svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{
				"start":  "A",
				"end":    "C",
				"limit":  1,
				"offset": offset,
			})
			if err != nil || env.Error != nil {
				t.Fatalf("find_function_call_chain(offset=%d) = (%+v, %v)", offset, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Errorf("find_function_call_chain(offset=%d) paginated mixed total level = %q, want derived", offset, env.Truth.Level)
			}
		}
	})
}
