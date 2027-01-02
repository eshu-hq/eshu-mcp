// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
)

func TestFindCallChainsDeduplicatesMultiLineEdgesWithPrecedence(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("single hop with multiple call lines deduplicates to total=1 with highest precedence method", func(t *testing.T) {
		cases := []struct {
			name       string
			methods    []string
			wantMethod string
		}{
			{
				name:       "scip beats compiler_go and heuristics",
				methods:    []string{ResolutionRepoUniqueName, ResolutionCompilerGo, ResolutionSCIP, ResolutionSameFile},
				wantMethod: ResolutionSCIP,
			},
			{
				name:       "compiler_go beats same_file and import_binding",
				methods:    []string{ResolutionImportBinding, ResolutionSameFile, ResolutionCompilerGo},
				wantMethod: ResolutionCompilerGo,
			},
			{
				name:       "same_file beats import_binding scope_unique_name repo_unique_name",
				methods:    []string{ResolutionRepoUniqueName, ResolutionScopeUniqueName, ResolutionImportBinding, ResolutionSameFile},
				wantMethod: ResolutionSameFile,
			},
			{
				name:       "import_binding beats scope_unique_name and repo_unique_name",
				methods:    []string{ResolutionRepoUniqueName, ResolutionScopeUniqueName, ResolutionImportBinding},
				wantMethod: ResolutionImportBinding,
			},
			{
				name:       "scope_unique_name beats repo_unique_name",
				methods:    []string{ResolutionRepoUniqueName, ResolutionScopeUniqueName},
				wantMethod: ResolutionScopeUniqueName,
			},
			{
				name:       "known repo_unique_name beats unknown method",
				methods:    []string{"alpha_custom", ResolutionRepoUniqueName},
				wantMethod: ResolutionRepoUniqueName,
			},
			{
				name:       "unknown methods fall back to MIN(resolution_method)",
				methods:    []string{"zeta_custom", "alpha_custom", "mid_custom"},
				wantMethod: "alpha_custom",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dbPath := filepath.Join(t.TempDir(), "single_hop.sqlite")
				wtRoot := t.TempDir()
				edges := make([][4]string, 0, len(tc.methods))
				for _, m := range tc.methods {
					edges = append(edges, [4]string{"uid:A", "uid:B", "pkg/a.go", m})
				}
				createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
					seedSCIPGraphFixture(t, db, "wt1", wtRoot, edges, "")
				})

				store, err := Open(ctx, dbPath)
				if err != nil {
					t.Fatalf("Open() error = %v", err)
				}
				defer func() {
					if closeErr := store.Close(); closeErr != nil {
						t.Errorf("store.Close(): %v", closeErr)
					}
				}()

				res, err := store.FindCallChains(ctx, "uid:A", "uid:B", 3, 20, 0)
				if err != nil {
					t.Fatalf("FindCallChains() error = %v", err)
				}
				if res.Total != 1 || len(res.Chains) != 1 || res.WalkTruncated {
					t.Fatalf("FindCallChains() returned %+v, want 1/1 non-truncated", res)
				}
				if res.Chains[0].Depth != 1 || !slices.Equal(res.Chains[0].ResolutionMethods, []string{tc.wantMethod}) {
					t.Errorf("chain = depth:%d methods:%v, want depth:1 methods:[%s]",
						res.Chains[0].Depth, res.Chains[0].ResolutionMethods, tc.wantMethod)
				}
			})
		}
	})

	t.Run("multi-hop chain with multiple call lines on both hops produces single deduplicated chain", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "multi_hop.sqlite")
		wtRoot := t.TempDir()
		createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
			seedSCIPGraphFixture(t, db, "wt1", wtRoot, [][4]string{
				// Hop 1: A -> B on 4 lines (highest precedence: compiler_go)
				{"uid:A", "uid:B", "pkg/a.go", ResolutionRepoUniqueName},
				{"uid:A", "uid:B", "pkg/a.go", ResolutionSameFile},
				{"uid:A", "uid:B", "pkg/a.go", ResolutionCompilerGo},
				{"uid:A", "uid:B", "pkg/a.go", ResolutionImportBinding},
				// Hop 2: B -> C on 5 lines (highest precedence: scip)
				{"uid:B", "uid:C", "pkg/b.go", ResolutionImportBinding},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionCompilerGo},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionSCIP},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionSameFile},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionScopeUniqueName},
			}, "")
		})

		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		res, err := store.FindCallChains(ctx, "uid:A", "uid:C", 5, 20, 0)
		if err != nil {
			t.Fatalf("FindCallChains() error = %v", err)
		}
		if res.Total != 1 || len(res.Chains) != 1 || res.WalkTruncated {
			t.Fatalf("FindCallChains(A->C) = %+v, want 1/1 non-truncated (not 20 duplicates)", res)
		}
		if res.Chains[0].Depth != 2 {
			t.Errorf("depth = %d, want 2", res.Chains[0].Depth)
		}
		wantMethods := []string{ResolutionCompilerGo, ResolutionSCIP}
		if !slices.Equal(res.Chains[0].ResolutionMethods, wantMethods) {
			t.Errorf("ResolutionMethods = %v, want %v", res.Chains[0].ResolutionMethods, wantMethods)
		}
		gotUIDs := []string{res.Chains[0].Nodes[0].UID, res.Chains[0].Nodes[1].UID, res.Chains[0].Nodes[2].UID}
		wantUIDs := []string{"uid:A", "uid:B", "uid:C"}
		if !slices.Equal(gotUIDs, wantUIDs) {
			t.Errorf("node UIDs = %v, want %v", gotUIDs, wantUIDs)
		}
	})

	t.Run("distinct diamond paths with multi-line edges keep both unique paths and exact total", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "diamond_multiline.sqlite")
		wtRoot := t.TempDir()
		createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
			seedSCIPGraphFixture(t, db, "wt1", wtRoot, [][4]string{
				{"uid:A", "uid:B", "pkg/a.go", ResolutionSameFile},
				{"uid:A", "uid:B", "pkg/a.go", ResolutionCompilerGo},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionImportBinding},
				{"uid:B", "uid:C", "pkg/b.go", ResolutionCompilerGo},
				{"uid:A", "uid:B2", "pkg/a.go", ResolutionSameFile},
				{"uid:A", "uid:B2", "pkg/a.go", ResolutionSCIP},
				{"uid:B2", "uid:C", "pkg/b.go", ResolutionRepoUniqueName},
				{"uid:B2", "uid:C", "pkg/b.go", ResolutionSCIP},
			}, "")
		})

		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		res, err := store.FindCallChains(ctx, "uid:A", "uid:C", 5, 20, 0)
		if err != nil {
			t.Fatalf("FindCallChains() error = %v", err)
		}
		if res.Total != 2 || len(res.Chains) != 2 || res.WalkTruncated {
			t.Fatalf("FindCallChains(diamond) = %+v, want 2/2 non-truncated", res)
		}

		// Verify pagination agrees with deduplicated total.
		page1, err := store.FindCallChains(ctx, "uid:A", "uid:C", 5, 1, 0)
		if err != nil || page1.Total != 2 || len(page1.Chains) != 1 {
			t.Fatalf("page1 = (%+v, err:%v), want 1/2", page1, err)
		}
		page2, err := store.FindCallChains(ctx, "uid:A", "uid:C", 5, 1, 1)
		if err != nil || page2.Total != 2 || len(page2.Chains) != 1 {
			t.Fatalf("page2 = (%+v, err:%v), want 1/2", page2, err)
		}
		if page1.Chains[0].Nodes[1].UID == page2.Chains[0].Nodes[1].UID {
			t.Errorf("paginated chains duplicated middle node %s", page1.Chains[0].Nodes[1].UID)
		}
	})
}
