// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestGetRepoMapHard6000ByteBudgetAndDeterministicTrimming(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	hubs := make([]localsqlite.HubRecord, 45)
	for i := range hubs {
		hubs[i] = localsqlite.HubRecord{
			Symbol: localsqlite.SymbolRecord{
				UID:        fmt.Sprintf("pkg/service_%02d/handler.ts:function:HandleRequest%02d", i, i),
				Path:       fmt.Sprintf("pkg/service_%02d/handler.ts", i),
				Name:       fmt.Sprintf("HandleRequest%02d", i),
				Qualified:  fmt.Sprintf("pkg/service_%02d.HandleRequest%02d", i, i),
				Kind:       "function",
				Language:   "typescript",
				Extractor:  localsqlite.ExtractorTreeSitter,
				Exported:   true,
				StartLine:  10 + i,
				EndLine:    40 + i,
				ModulePath: fmt.Sprintf("pkg/service_%02d", i),
			},
			InDegree: 100 - i,
			OutCount: i + 1,
		}
	}
	clusters := make([]localsqlite.ModuleCluster, 30)
	for i := range clusters {
		clusters[i] = localsqlite.ModuleCluster{
			ModulePath:   fmt.Sprintf("pkg/service_%02d", i),
			FileCount:    5,
			SymbolCount:  25,
			Languages:    []string{"typescript"},
			TopSymbols:   []string{"HandleRequest", "ValidateInput", "FormatResponse"},
			ImportsOut:   []string{"pkg/core", "pkg/auth"},
			IncomingRefs: 50 - i,
		}
	}

	reader := &stubReader{
		worktreeRoot: "/workspace/large-ts-repo",
		status: localsqlite.IndexStatus{
			Store:        "sqlite",
			WorktreeRoot: "/workspace/large-ts-repo",
			FileCount:    150,
			NodeCount:    750,
			EdgeCount:    1200,
			Languages:    []string{"typescript"},
			Extractors:   []string{localsqlite.ExtractorTreeSitter},
		},
		freshness: localsqlite.FreshnessReport{State: "fresh"},
		hubs:      hubs,
		clusters:  clusters,
	}

	svc := NewService(reader)
	env, err := svc.Execute(ctx, ToolGetRepoMap, map[string]any{"max_hubs": 45, "max_clusters": 30})
	if err != nil || env.Error != nil {
		t.Fatalf("GetRepoMap = (%+v, %v)", env, err)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if len(raw) > DefaultRepoMapMaxBytes {
		t.Fatalf("get_repo_map serialized to %d bytes, exceeds hard cap %d", len(raw), DefaultRepoMapMaxBytes)
	}

	if !env.Truth.Truncated || env.Truth.Level != wirecontract.TruthLevelPartial || len(env.Truth.Omissions) == 0 {
		t.Fatalf("expected truncated partial truth with omissions, got %+v", env.Truth)
	}
	if env.Truth.Backend != "" || env.Truth.Profile != wirecontract.ProfileLocalLightweight || env.Truth.Capability != "localgraph.get_repo_map" {
		t.Fatalf("unexpected truth metadata: %+v", env.Truth)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	data, ok := decoded["data"].(map[string]any)
	if !ok {
		t.Fatalf("decoded data not map: %T", decoded["data"])
	}
	for _, reqKey := range []string{"store", "file_count", "node_count", "edge_count", "hubs", "clusters", "byte_size", "estimated_tokens", "token_estimate_method"} {
		if _, exists := data[reqKey]; !exists {
			t.Errorf("get_repo_map data missing required wirecontract key %q", reqKey)
		}
	}
	if data["token_estimate_method"] != TokenEstimateMethod {
		t.Fatalf("token_estimate_method = %v, want %s", data["token_estimate_method"], TokenEstimateMethod)
	}
	rawByteSize, ok := data["byte_size"].(float64)
	if !ok {
		t.Fatalf("byte_size not float64: %T", data["byte_size"])
	}
	rawEstTokens, ok := data["estimated_tokens"].(float64)
	if !ok {
		t.Fatalf("estimated_tokens not float64: %T", data["estimated_tokens"])
	}
	byteSize := int(rawByteSize)
	estTokens := int(rawEstTokens)
	if byteSize != len(raw) || estTokens != len(raw)/4 {
		t.Fatalf("byte_size=%d estimated_tokens=%d, want %d and %d", byteSize, estTokens, len(raw), len(raw)/4)
	}

	// Deterministic across repeated calls.
	env2, err := svc.Execute(ctx, ToolGetRepoMap, map[string]any{"max_hubs": 45, "max_clusters": 30})
	if err != nil || env2.Error != nil {
		t.Fatalf("GetRepoMap(2) = (%+v, %v)", env2, err)
	}
	raw2, err := json.Marshal(env2)
	if err != nil {
		t.Fatalf("json.Marshal(env2): %v", err)
	}
	if string(raw) != string(raw2) {
		d2, ok2 := env2.Data.(RepoMapData)
		d1, ok1 := env.Data.(RepoMapData)
		if !ok1 || !ok2 || len(d1.Hubs) != len(d2.Hubs) || len(d1.Clusters) != len(d2.Clusters) {
			t.Fatalf("non-deterministic trimming: (%d,%d) vs (%d,%d)", len(d1.Hubs), len(d1.Clusters), len(d2.Hubs), len(d2.Clusters))
		}
	}

	// Very tight max_bytes (512) strips optional metadata too and still fits.
	envTight, err := svc.Execute(ctx, ToolGetRepoMap, map[string]any{"max_bytes": MinRepoMapMaxBytes})
	if err != nil || envTight.Error != nil {
		t.Fatalf("GetRepoMap(512) = (%+v, %v)", envTight, err)
	}
	tightData, ok := envTight.Data.(RepoMapData)
	if !ok {
		t.Fatalf("tightData not RepoMapData: %T", envTight.Data)
	}
	if len(tightData.Hubs) != 0 || len(tightData.Clusters) != 0 {
		t.Fatalf("expected tight 512 budget to trim hubs/clusters, got %d/%d", len(tightData.Hubs), len(tightData.Clusters))
	}
	rawTight, err := json.Marshal(envTight)
	if err != nil {
		t.Fatalf("json.Marshal(envTight): %v", err)
	}
	if len(rawTight) > MinRepoMapMaxBytes {
		t.Fatalf("envTight serialized to %d bytes, exceeds max_bytes=%d: %s", len(rawTight), MinRepoMapMaxBytes, string(rawTight))
	}
	if tightData.ByteSize > MinRepoMapMaxBytes || tightData.ByteSize != len(rawTight) {
		t.Fatalf("tightData.ByteSize = %d, want == len(rawTight) (%d) and <= %d", tightData.ByteSize, len(rawTight), MinRepoMapMaxBytes)
	}
	if tightData.EstimatedTokens != len(rawTight)/4 {
		t.Fatalf("tightData.EstimatedTokens = %d, want %d", tightData.EstimatedTokens, len(rawTight)/4)
	}
	if envTight.Truth == nil || !envTight.Truth.Truncated {
		t.Fatalf("expected envTight.Truth.Truncated=true, got %+v", envTight.Truth)
	}
	foundMetaOmission := false
	for _, om := range envTight.Truth.Omissions {
		if om.Section == "metadata" && om.Total == 2 {
			foundMetaOmission = true
		}
	}
	if !foundMetaOmission {
		t.Fatalf("expected metadata omission with total=2 in envTight.Truth.Omissions, got %+v", envTight.Truth.Omissions)
	}
}

func TestGetRepoMapMergesWorktreeExtractorsWithGoASTHubs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	goHub := localsqlite.HubRecord{
		Symbol: localsqlite.SymbolRecord{
			UID:        "pkg/core/app.go:function:Run",
			Path:       "pkg/core/app.go",
			Name:       "Run",
			Qualified:  "pkg/core.Run",
			Kind:       "function",
			Language:   "go",
			Extractor:  localsqlite.ExtractorGoAST,
			Exported:   true,
			StartLine:  10,
			EndLine:    25,
			ModulePath: "pkg/core",
		},
		InDegree: 25,
		OutCount: 4,
	}

	cases := []struct {
		name           string
		extractors     []string
		wantBasis      wirecontract.TruthBasis
		wantSubstrings []string
	}{
		{
			name:           "go_ast hubs with lexical worktree extractors",
			extractors:     []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorLexical},
			wantBasis:      wirecontract.TruthBasisHybrid,
			wantSubstrings: []string{"go/ast", "lexical"},
		},
		{
			name:           "go_ast hubs with tree_sitter worktree extractors",
			extractors:     []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter},
			wantBasis:      wirecontract.TruthBasisSemanticFacts,
			wantSubstrings: []string{"go/ast", "tree-sitter"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &stubReader{
				worktreeRoot: "/workspace/polyglot",
				status: localsqlite.IndexStatus{
					Store:        "sqlite",
					WorktreeRoot: "/workspace/polyglot",
					FileCount:    20,
					NodeCount:    120,
					EdgeCount:    200,
					Languages:    []string{"go", "python"},
					Extractors:   tc.extractors,
				},
				freshness: localsqlite.FreshnessReport{State: "fresh"},
				hubs:      []localsqlite.HubRecord{goHub},
				clusters: []localsqlite.ModuleCluster{
					{ModulePath: "pkg/core", FileCount: 5, SymbolCount: 30, Languages: []string{"go"}},
				},
			}
			svc := NewService(reader)
			env, err := svc.Execute(ctx, ToolGetRepoMap, map[string]any{})
			if err != nil || env.Error != nil {
				t.Fatalf("GetRepoMap = (%+v, %v)", env, err)
			}
			if env.Truth == nil {
				t.Fatal("expected non-nil Truth")
			}
			if env.Truth.Basis != tc.wantBasis {
				t.Fatalf("Truth.Basis = %q, want %q (reason=%q)", env.Truth.Basis, tc.wantBasis, env.Truth.Reason)
			}
			lowerReason := strings.ToLower(env.Truth.Reason)
			for _, sub := range tc.wantSubstrings {
				if !strings.Contains(lowerReason, sub) {
					t.Errorf("Truth.Reason = %q, want substring %q", env.Truth.Reason, sub)
				}
			}
		})
	}
}

func TestGetRepoMapPreservesFallbackLevelOnBudgetTrim(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	hubs := make([]localsqlite.HubRecord, 40)
	for i := range hubs {
		hubs[i] = localsqlite.HubRecord{
			Symbol: localsqlite.SymbolRecord{
				UID:        fmt.Sprintf("pkg/m%02d/f.go:function:Fn%02d", i, i),
				Path:       fmt.Sprintf("pkg/m%02d/f.go", i),
				Name:       fmt.Sprintf("Fn%02d", i),
				Qualified:  fmt.Sprintf("pkg/m%02d.Fn%02d", i, i),
				Kind:       "function",
				Language:   "go",
				Extractor:  localsqlite.ExtractorGoAST,
				StartLine:  1,
				EndLine:    20,
				ModulePath: fmt.Sprintf("pkg/m%02d", i),
			},
			InDegree: 50 - i,
		}
	}
	reader := &stubReader{
		worktreeRoot: "/workspace/stale-repo",
		status: localsqlite.IndexStatus{
			Store:        "sqlite",
			WorktreeRoot: "/workspace/stale-repo",
			FileCount:    80,
			NodeCount:    400,
			EdgeCount:    600,
			Languages:    []string{"go"},
			Extractors:   []string{localsqlite.ExtractorGoAST},
		},
		freshness: localsqlite.FreshnessReport{State: "stale", ChangedFiles: 3},
		hubs:      hubs,
	}
	svc := NewService(reader)

	// Stale + default 6000 budget cut must keep TruthLevelFallback.
	env, err := svc.Execute(ctx, ToolGetRepoMap, map[string]any{"max_hubs": 40})
	if err != nil || env.Error != nil {
		t.Fatalf("GetRepoMap(stale) = (%+v, %v)", env, err)
	}
	if env.Truth.Level != wirecontract.TruthLevelFallback || !env.Truth.Truncated {
		t.Fatalf("expected stale trimmed repo_map to keep level=fallback and truncated=true, got %+v", env.Truth)
	}

	// Stale + tight 512 budget must also fit <= 512 and preserve fallback.
	envTight, err := svc.Execute(ctx, ToolGetRepoMap, map[string]any{"max_bytes": MinRepoMapMaxBytes})
	if err != nil || envTight.Error != nil {
		t.Fatalf("GetRepoMap(stale, 512) = (%+v, %v)", envTight, err)
	}
	rawTight, err := json.Marshal(envTight)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if len(rawTight) > MinRepoMapMaxBytes {
		t.Fatalf("stale envTight serialized to %d bytes > %d: %s", len(rawTight), MinRepoMapMaxBytes, string(rawTight))
	}
	if envTight.Truth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("expected level=fallback under 512 budget, got %q", envTight.Truth.Level)
	}
}
