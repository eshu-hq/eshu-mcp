// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestAllQueryToolsAndErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	fixedNow := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }

	symA := localsqlite.SymbolRecord{UID: "a.go:function:Alpha", Path: "a.go", Name: "Alpha", Qualified: "pkg.Alpha", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, Exported: true, StartLine: 1, EndLine: 10, ModulePath: "pkg"}
	symB := localsqlite.SymbolRecord{UID: "b.ts:function:Beta", Path: "b.ts", Name: "Beta", Qualified: "ui.Beta", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter, Exported: true, StartLine: 5, EndLine: 20, ModulePath: "ui"}
	symDup1 := localsqlite.SymbolRecord{UID: "c1.go:function:Dup", Path: "c1.go", Name: "Dup", Qualified: "p1.Dup", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}
	symDup2 := localsqlite.SymbolRecord{UID: "c2.go:function:Dup", Path: "c2.go", Name: "Dup", Qualified: "p2.Dup", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5}

	reader := &stubReader{
		worktreeRoot: "/repo/myproj",
		status: localsqlite.IndexStatus{
			Store:         "sqlite",
			SchemaVersion: 1,
			WorktreeID:    "wt-123",
			WorktreeRoot:  "/repo/myproj",
			FileCount:     2,
			NodeCount:     4,
			EdgeCount:     2,
			Languages:     []string{"go", "typescript"},
			Extractors:    []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter},
		},
		freshness: localsqlite.FreshnessReport{State: "fresh"},
		symbols:   []localsqlite.SymbolRecord{symA, symB, symDup1, symDup2},
		callers: map[string][]localsqlite.TraversalHit{
			symA.UID: {{Symbol: symB, Depth: 1, ResolutionMethod: localsqlite.ResolutionImportBinding, CallLine: 9}},
		},
		callees: map[string][]localsqlite.TraversalHit{
			symB.UID: {{Symbol: symA, Depth: 1, ResolutionMethod: localsqlite.ResolutionImportBinding, CallLine: 9}},
		},
		chains: []localsqlite.CallChain{
			{Depth: 1, Nodes: []localsqlite.SymbolRecord{symB, symA}, ResolutionMethods: []string{localsqlite.ResolutionImportBinding}},
		},
		deadCode: []localsqlite.SymbolRecord{symDup1},
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc := NewService(reader, WithWorktreeRoot("/repo/myproj"), WithGoASTExactProven(true), WithLogger(logger), WithClock(fixedNow))

	// 1. find_symbol with entity_type, entity_types, fields projection, repo_id match
	env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{
		"symbol":       "Alpha",
		"match_mode":   "exact",
		"entity_type":  "function",
		"entity_types": []any{"function", "method"},
		"language":     "go",
		"limit":        float64(10),
		"offset":       json.Number("0"),
		"fields":       []any{"uid", "name"},
		"repo_id":      "myproj",
	})
	if err != nil || env.Error != nil {
		t.Fatalf("find_symbol = (%+v, %v)", env, err)
	}
	if env.Truth.Level != wirecontract.TruthLevelExact {
		t.Fatalf("go_ast-only Alpha should be exact, got %+v", env.Truth)
	}
	dataMap, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("data not map: %T", env.Data)
	}
	projItems, ok := dataMap["items"].([]map[string]any)
	if !ok {
		t.Fatalf("items not []map[string]any: %T", dataMap["items"])
	}
	if len(projItems) != 1 || projItems[0]["name"] != "Alpha" || projItems[0]["path"] != nil {
		t.Fatalf("unexpected projected items: %+v", projItems)
	}

	// 2. get_callers & get_callees (by symbol, by uid, ambiguous, not found)
	env, err = svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "Alpha", "max_depth": 2, "limit": 5, "offset": 0, "fields": []string{"symbol.name", "depth"}})
	if err != nil || env.Error != nil || env.Truth.Level != wirecontract.TruthLevelDerived {
		t.Fatalf("get_callers = (%+v, %v)", env, err)
	}
	env, err = svc.Execute(ctx, ToolGetCallees, map[string]any{"entity_id": symB.UID, "max_depth": 3})
	if err != nil || env.Error != nil {
		t.Fatalf("get_callees = (%+v, %v)", env, err)
	}
	env, err = svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "Dup"})
	if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeAmbiguous {
		t.Fatalf("expected ambiguous error, got (%+v, %v)", env, err)
	}
	env, err = svc.Execute(ctx, ToolGetCallers, map[string]any{"symbol": "Missing"})
	if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeNotFound {
		t.Fatalf("expected not_found error, got (%+v, %v)", env, err)
	}

	// 3. find_function_call_chain
	env, err = svc.Execute(ctx, ToolFindFunctionCallChain, map[string]any{
		"start": "Beta", "end": "Alpha", "max_depth": 4, "limit": 5, "offset": 0,
		"fields": []string{"depth", "nodes.name"},
	})
	if err != nil || env.Error != nil || env.Truth.Level != wirecontract.TruthLevelDerived {
		t.Fatalf("find_function_call_chain = (%+v, %v)", env, err)
	}
	// Reject cross_repo / start_repo_id / end_repo_id
	for _, badArgs := range []map[string]any{
		{"start": "Beta", "end": "Alpha", "cross_repo": true},
		{"start": "Beta", "end": "Alpha", "start_repo_id": "r1"},
		{"start": "Beta", "end": "Alpha", "end_repo_id": "r2"},
		{"end": "Alpha"},
		{"start": "Beta"},
	} {
		env, err = svc.Execute(ctx, ToolFindFunctionCallChain, badArgs)
		if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeInvalidArgument {
			t.Fatalf("bad call_chain args %v -> (%+v, %v), want invalid_argument", badArgs, env, err)
		}
	}

	// 4. find_dead_code
	env, err = svc.Execute(ctx, ToolFindDeadCode, map[string]any{
		"exclude_decorated_with": []any{"@route", "  "},
		"limit":                  10,
		"offset":                 0,
		"repo_id":                "wt-123",
	})
	if err != nil || env.Error != nil || env.Truth.Level != wirecontract.TruthLevelDerived {
		t.Fatalf("find_dead_code = (%+v, %v)", env, err)
	}
	if !strings.Contains(env.Truth.Reason, "blind spots") {
		t.Fatalf("find_dead_code reason missing blind spots: %q", env.Truth.Reason)
	}

	// 5. get_index_status with object fields projection
	env, err = svc.Execute(ctx, ToolGetIndexStatus, map[string]any{"fields": []string{"status.node_count", "freshness.state"}})
	if err != nil || env.Error != nil {
		t.Fatalf("get_index_status = (%+v, %v)", env, err)
	}
	if env.Truth.Basis != wirecontract.TruthBasisRuntimeState {
		t.Fatalf("get_index_status basis = %q, want runtime_state", env.Truth.Basis)
	}
	statusData, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("status data not map: %T", env.Data)
	}
	if statusData["store"] != StoreKindSQLite {
		t.Fatalf("store key should be preserved in projected object: %+v", statusData)
	}

	// 6. Unknown tool & argument validation errors
	assertInvalidToolArgsAndMetrics(t, ctx, svc, &logBuf)
}

func assertInvalidToolArgsAndMetrics(t *testing.T, ctx context.Context, svc *Service, logBuf *bytes.Buffer) {
	t.Helper()
	env, err := svc.Execute(ctx, "no_such_tool", nil)
	if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeInvalidArgument {
		t.Fatalf("unknown tool = (%+v, %v)", env, err)
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{ToolFindSymbol, map[string]any{"symbol": ""}},
		{ToolFindSymbol, map[string]any{"symbol": "A", "match_mode": "regex"}},
		{ToolFindSymbol, map[string]any{"symbol": "A", "limit": 999}},
		{ToolFindSymbol, map[string]any{"symbol": "A", "unknown_param": true}},
		{ToolFindSymbol, map[string]any{"symbol": 123}},
		{ToolFindSymbol, map[string]any{"symbol": "A", "fields": []any{"bad..path"}}},
		{ToolFindSymbol, map[string]any{"symbol": "A", "fields": []any{123}}},
		{ToolFindSymbol, map[string]any{"symbol": "A", "repo_id": "other-repo"}},
		{ToolGetCallers, map[string]any{}},
		{ToolGetCallers, map[string]any{"entity_id": "a", "uid": "b"}},
		{ToolGetCallers, map[string]any{"symbol": "A", "max_depth": 99}},
		{ToolFindDeadCode, map[string]any{"limit": 999}},
		{ToolFindDeadCode, map[string]any{"offset": 3000}},
		{ToolGetIndexStatus, map[string]any{"fields": "not-an-array"}},
		{ToolDetectChanges, map[string]any{"base_ref": "--evil"}},
		{ToolDetectChanges, map[string]any{"base_ref": "bad ref"}},
		{ToolDetectChanges, map[string]any{"staged": "yes"}},
		{ToolGetRepoMap, map[string]any{"max_bytes": 100}},
		{ToolGetRepoMap, map[string]any{"max_hubs": 500}},
	} {
		env, err = svc.Execute(ctx, tc.tool, tc.args)
		if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeInvalidArgument {
			t.Fatalf("Execute(%s, %v) = (%+v, %v), want invalid_argument", tc.tool, tc.args, env, err)
		}
	}

	// Verify operator metrics recorded calls and errors.
	snap := svc.MetricsSnapshot()
	if snap.TotalCalls == 0 || snap.TotalErrors == 0 {
		t.Fatalf("unexpected metrics snapshot: %+v", snap)
	}
	if logBuf.Len() == 0 {
		t.Fatal("expected structured query logs")
	}
}

func TestStoreErrorMappingAndNilReader(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	nilSvc := NewService(nil)
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{ToolFindSymbol, map[string]any{"symbol": "A"}},
		{ToolGetCallers, map[string]any{"symbol": "A"}},
		{ToolGetCallees, map[string]any{"symbol": "A"}},
		{ToolFindFunctionCallChain, map[string]any{"start": "A", "end": "B"}},
		{ToolFindDeadCode, nil},
		{ToolGetIndexStatus, nil},
		{ToolDetectChanges, nil},
		{ToolGetRepoMap, nil},
	} {
		env, err := nilSvc.Execute(ctx, tc.tool, tc.args)
		if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeBackendUnavailable {
			t.Fatalf("nil reader Execute(%s) = (%+v, %v), want backend_unavailable", tc.tool, env, err)
		}
	}

	errCases := []struct {
		err  error
		want wirecontract.ErrorCode
	}{
		{localsqlite.ErrStoreBusy, wirecontract.ErrorCodeOverloaded},
		{localsqlite.ErrNotIndexed, wirecontract.ErrorCodeBackendUnavailable},
		{localsqlite.ErrSchemaMismatch, wirecontract.ErrorCodeBackendUnavailable},
		{context.DeadlineExceeded, wirecontract.ErrorCodeBackendTimeout},
		{errors.New("boom"), wirecontract.ErrorCodeInternalError},
	}
	for _, tc := range errCases {
		r := &stubReader{err: tc.err}
		svc := NewService(r)
		env, gotErr := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "A"})
		if gotErr == nil || !errors.Is(gotErr, tc.err) {
			t.Fatalf("expected wrapped error %v, got %v", tc.err, gotErr)
		}
		if env.Error == nil || env.Error.Code != tc.want {
			t.Fatalf("err=%v -> code=%v, want %v", tc.err, env.Error, tc.want)
		}
	}
}

func TestStaleFreshnessDowngradesToFallback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	for _, state := range []string{"stale", "building", "unavailable"} {
		r := &stubReader{
			status:    localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness: localsqlite.FreshnessReport{State: state, ChangedFiles: 2},
			symbols: []localsqlite.SymbolRecord{
				{UID: "a.go:function:Foo", Path: "a.go", Name: "Foo", Qualified: "a.Foo", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST, StartLine: 1, EndLine: 5},
			},
		}
		svc := NewService(r, WithGoASTExactProven(true))
		env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": "Foo"})
		if err != nil || env.Error != nil {
			t.Fatalf("state=%s error = (%+v, %v)", state, env, err)
		}
		if env.Truth.Level != wirecontract.TruthLevelFallback {
			t.Fatalf("state=%s level = %q, want fallback", state, env.Truth.Level)
		}
	}
}
