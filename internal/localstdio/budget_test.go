// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestRenderDualShapeCompactAndRepoMapCeiling(t *testing.T) {
	t.Parallel()

	env := wirecontract.ResponseEnvelope{
		Data: map[string]any{
			"store": "sqlite",
			"items": []map[string]any{{"uid": "a.go:function:A"}},
		},
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelDerived,
			Capability: "localgraph.find_symbol",
			Profile:    wirecontract.ProfileLocalLightweight,
			Basis:      wirecontract.TruthBasisSemanticFacts,
			Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh},
		},
	}

	res, cut, _, err := RenderEnvelope(ToolFindSymbol, env, RenderOptions{
		Shape:   resultshape.Dual,
		Compact: false,
	})
	if err != nil || cut || res.IsError {
		t.Fatalf("RenderEnvelope(dual) = (%+v, cut=%v, err=%v)", res, cut, err)
	}
	if len(res.Content) != 2 || res.Content[1].Type != "resource" || res.Content[1].Resource.MIMEType != EnvelopeMIMEType {
		t.Fatalf("expected dual embedded resource with MIME %s, got %+v", EnvelopeMIMEType, res.Content)
	}
	if !strings.Contains(res.Content[1].Resource.Text, "\n  ") {
		t.Fatalf("expected indented JSON in dual compact=false resource text: %s", res.Content[1].Resource.Text)
	}

	// get_repo_map enforces 6000-byte ceiling even if caller passes 65536.
	manyHubs := make([]map[string]any, 60)
	for i := range manyHubs {
		manyHubs[i] = map[string]any{"uid": "pkg/mod/file.go:function:Hub", "path": strings.Repeat("a/", 30) + "file.go"}
	}
	rmEnv := wirecontract.ResponseEnvelope{
		Data:  map[string]any{"store": "sqlite", "hubs": manyHubs, "clusters": []any{}},
		Truth: env.Truth,
	}
	rmRes, rmCut, rmLen, err := RenderEnvelope(ToolGetRepoMap, rmEnv, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: DefaultResponseByteBudget,
	})
	if err != nil || !rmCut || rmLen > RepoMapResponseByteBudget || rmRes.IsError {
		t.Fatalf("get_repo_map ceiling failed: cut=%v len=%d isErr=%v err=%v", rmCut, rmLen, rmRes.IsError, err)
	}
}

func TestParseSurfaceAdvertisedToolsAndRouterHelpers(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		in      string
		want    Surface
		wantLen int
	}{
		{"", SurfaceCoreRouter, 9},
		{"core_router", SurfaceCoreRouter, 9},
		{"router", SurfaceRouter, 2},
		{"full", SurfaceFull, 10},
	} {
		got, err := ParseSurface(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseSurface(%q) = (%q, %v), want %q", tc.in, got, err, tc.want)
		}
		if tools := AdvertisedTools(got); len(tools) != tc.wantLen {
			t.Fatalf("AdvertisedTools(%q) len = %d, want %d", got, len(tools), tc.wantLen)
		}
	}
	if _, err := ParseSurface("bogus"); err == nil {
		t.Fatal("ParseSurface(bogus) succeeded, want error")
	}

	// HandleFindTool with truncation limit.
	found := HandleFindTool(map[string]any{"limit": float64(2)})
	foundMap, ok := found.Data.(map[string]any)
	if !ok {
		t.Fatalf("found.Data not map: %T", found.Data)
	}
	if foundMap["truncated"] != true || foundMap["next_offset"] != 2 {
		t.Fatalf("expected truncated find_tool with next_offset=2: %+v", foundMap)
	}

	// ExtractCallToolTarget error cases.
	if _, _, err := ExtractCallToolTarget(map[string]any{}); err == nil {
		t.Fatal("expected error for missing name")
	}
	if _, _, err := ExtractCallToolTarget(map[string]any{"name": ToolCallTool}); err == nil {
		t.Fatal("expected error for recursive call_tool")
	}
	if _, _, err := ExtractCallToolTarget(map[string]any{"name": ToolFindSymbol, "arguments": "not-obj"}); err == nil {
		t.Fatal("expected error for non-object arguments")
	}
	name, fwd, err := ExtractCallToolTarget(map[string]any{"name": ToolGetIndexStatus})
	if err != nil || name != ToolGetIndexStatus || len(fwd) != 0 {
		t.Fatalf("ExtractCallToolTarget(nil args) = (%q, %v, %v)", name, fwd, err)
	}
}

func TestServeStdioErrorRecoveryAndEdgeCases(t *testing.T) {
	t.Parallel()

	execErr := &stubExecutor{
		fn: func(_ context.Context, toolName string, _ map[string]any) (wirecontract.ResponseEnvelope, error) {
			if toolName == ToolFindDeadCode {
				return wirecontract.ResponseEnvelope{}, errors.New("storage failure")
			}
			return wirecontract.ResponseEnvelope{
				Error: &wirecontract.ErrorEnvelope{Code: wirecontract.ErrorCodeOverloaded, Message: "sqlite busy"},
			}, errors.New("sqlite busy")
		},
	}

	srv := NewServer(
		execErr,
		WithSurface(SurfaceFull),
		WithShape(resultshape.Dual),
		WithCompact(false),
		WithByteBudget(DefaultResponseByteBudget),
		WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))),
	)

	// Send an oversized line (> MaxLineBytes) followed by valid frames to confirm recovery.
	var input bytes.Buffer
	input.WriteString(strings.Repeat("a", MaxLineBytes+16))
	input.WriteByte('\n')
	input.WriteString(`{"jsonrpc":"1.0","id":1,"method":"ping"}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","method":"unknown/notification"}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":2,"method":"initialize","params":"bad"}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":3,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":"bad"}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":""}}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"unknown_tool"}}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"find_dead_code"}}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"get_index_status"}}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"call_tool","arguments":{"name":"call_tool"}}}` + "\n")
	input.WriteString(`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"find_symbol","arguments":{"symbol":"   "}}}` + "\n")

	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), &input, &out); err != nil {
		t.Fatalf("ServeStdio() error = %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 11 {
		t.Fatalf("got %d responses, want 11 (unknown notification ignored):\n%s", len(lines), out.String())
	}

	var first JSONRPCResponse
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil || first.Error == nil || first.Error.Code != ErrCodeParse {
		t.Fatalf("oversized frame response = %s, want -32700 parse error", lines[0])
	}

	// Nil executor returns backend_unavailable cleanly.
	nilSrv := NewServer(nil, WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))
	var nilOut bytes.Buffer
	if err := nilSrv.ServeStdio(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_index_status"}}`+"\n"), &nilOut); err != nil {
		t.Fatalf("nil executor ServeStdio error = %v", err)
	}
	if !strings.Contains(nilOut.String(), string(wirecontract.ErrorCodeBackendUnavailable)) {
		t.Fatalf("expected backend_unavailable for nil executor, got %s", nilOut.String())
	}

	// Canceled context returns error.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := nilSrv.ServeStdio(canceled, strings.NewReader(""), &nilOut); err == nil {
		t.Fatal("expected context canceled error")
	}
}

func mustEnvelope(t *testing.T, v any) wirecontract.ResponseEnvelope {
	t.Helper()
	env, ok := v.(wirecontract.ResponseEnvelope)
	if !ok {
		t.Fatalf("StructuredContent not ResponseEnvelope: %T", v)
	}
	return env
}

func TestRenderEnvelopeRepoMapSchemaPreservingTrim(t *testing.T) {
	t.Parallel()

	// Build a get_repo_map envelope sized near ~5,950 bytes (with pre-existing
	// omissions from localquery) so the ToolResult wrapper pushes it over 6,000.
	hubs := make([]map[string]any, 12)
	for i := range hubs {
		hubs[i] = map[string]any{
			"uid":        fmt.Sprintf("pkg/service_%02d/handler.go:function:HandleRequest%02d", i, i),
			"name":       fmt.Sprintf("HandleRequest%02d", i),
			"qualified":  fmt.Sprintf("pkg/service_%02d.HandleRequest%02d", i, i),
			"kind":       "function",
			"path":       fmt.Sprintf("pkg/service_%02d/handler.go", i),
			"start_line": 10 + i,
			"in_degree":  100 - i,
			"out_degree": i + 1,
			"language":   "go",
			"extractor":  "go_ast",
		}
	}
	clusters := make([]map[string]any, 9)
	for i := range clusters {
		clusters[i] = map[string]any{
			"module_path":   fmt.Sprintf("pkg/service_%02d/subpkg", i),
			"file_count":    6,
			"symbol_count":  30,
			"languages":     []string{"go"},
			"top_symbols":   []string{"HandleRequest", "ValidateInput", "FormatResponse"},
			"imports_out":   []string{"pkg/core", "pkg/auth", "pkg/store"},
			"incoming_refs": 40 - i,
		}
	}

	rmData := map[string]any{
		"store":                 "sqlite",
		"worktree_root":         "/workspace/near-ceiling-repo",
		"file_count":            120,
		"node_count":            640,
		"edge_count":            980,
		"languages":             []string{"go", "typescript"},
		"hubs":                  hubs,
		"clusters":              clusters,
		"byte_size":             5950,
		"estimated_tokens":      5950 / 4,
		"token_estimate_method": "bytes_div_4",
	}
	rmEnv := wirecontract.ResponseEnvelope{
		Data: rmData,
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelPartial,
			Capability: "localgraph.get_repo_map",
			Profile:    wirecontract.ProfileLocalLightweight,
			Basis:      wirecontract.TruthBasisSemanticFacts,
			Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh, ObservedAt: "2026-04-01T00:00:00Z"},
			Reason:     "ranked and summarized repo map derived from pure-Go go/ast, no type checking",
			Truncated:  true,
			Omissions: []wirecontract.TruthOmission{
				{Section: "clusters", Detail: "response_byte_budget", Total: 30},
				{Section: "hubs", Detail: "response_byte_budget", Total: 45},
			},
		},
	}

	rawEnvBefore, err := json.Marshal(rmEnv)
	if err != nil {
		t.Fatalf("json.Marshal(rmEnv): %v", err)
	}
	if len(rawEnvBefore) < 5500 || len(rawEnvBefore) > 6050 {
		t.Fatalf("test fixture envelope size = %d, want near 5950", len(rawEnvBefore))
	}

	res, cut, renderedLen, err := RenderEnvelope(ToolGetRepoMap, rmEnv, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: DefaultResponseByteBudget,
	})
	if err != nil || !cut || res.IsError {
		t.Fatalf("RenderEnvelope(get_repo_map) = (cut=%v, len=%d, isErr=%v, err=%v)", cut, renderedLen, res.IsError, err)
	}
	if renderedLen > RepoMapResponseByteBudget {
		t.Fatalf("renderedLen = %d, exceeds %d", renderedLen, RepoMapResponseByteBudget)
	}
	rawRes, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("json.Marshal(res): %v", err)
	}
	if len(rawRes) > RepoMapResponseByteBudget {
		t.Fatalf("marshaled ToolResult len = %d, exceeds %d", len(rawRes), RepoMapResponseByteBudget)
	}

	// Verify schema-preserving data: NO truncated or next_offset injected.
	trimmedEnv := mustEnvelope(t, res.StructuredContent)
	trimmedData, ok := trimmedEnv.Data.(map[string]any)
	if !ok {
		t.Fatalf("trimmedData not map[string]any: %T", trimmedEnv.Data)
	}
	if _, has := trimmedData["truncated"]; has {
		t.Fatalf("get_repo_map data must NOT contain forbidden key 'truncated': %+v", trimmedData)
	}
	if _, has := trimmedData["next_offset"]; has {
		t.Fatalf("get_repo_map data must NOT contain forbidden key 'next_offset': %+v", trimmedData)
	}

	// Verify byte_size and estimated_tokens match the trimmed structuredContent envelope.
	rawTrimmedEnv, err := json.Marshal(trimmedEnv)
	if err != nil {
		t.Fatalf("json.Marshal(trimmedEnv): %v", err)
	}
	gotByteSize, okSize := intFromAny(trimmedData["byte_size"])
	gotEstTokens, okTok := intFromAny(trimmedData["estimated_tokens"])
	if !okSize || !okTok || gotByteSize != len(rawTrimmedEnv) || gotEstTokens != len(rawTrimmedEnv)/4 {
		t.Fatalf("byte_size=%v estimated_tokens=%v, want %d and %d",
			trimmedData["byte_size"], trimmedData["estimated_tokens"], len(rawTrimmedEnv), len(rawTrimmedEnv)/4)
	}

	// Verify truth.omissions are deduplicated by section and keep original totals.
	if trimmedEnv.Truth == nil {
		t.Fatal("expected non-nil Truth on trimmed get_repo_map")
	}
	seenSections := make(map[string]int)
	for _, om := range trimmedEnv.Truth.Omissions {
		seenSections[om.Section]++
		if om.Section == "clusters" && om.Total != 30 {
			t.Errorf("clusters omission total = %d, want preserved original 30", om.Total)
		}
		if om.Section == "hubs" && om.Total != 45 {
			t.Errorf("hubs omission total = %d, want preserved original 45", om.Total)
		}
	}
	for sec, cnt := range seenSections {
		if cnt > 1 {
			t.Errorf("duplicate truth.omissions section %q (%d times): %+v", sec, cnt, trimmedEnv.Truth.Omissions)
		}
	}

	// Tight budget trimming down to metadata stripping + TruthLevelFallback preservation.
	fallbackEnv := rmEnv
	fallbackTruth := *rmEnv.Truth
	fallbackTruth.Level = wirecontract.TruthLevelFallback
	fallbackTruth.Freshness = wirecontract.TruthFreshness{State: wirecontract.FreshnessStale}
	fallbackTruth.Omissions = nil
	fallbackEnv.Truth = &fallbackTruth

	tightRes, tightCut, tightLen, err := RenderEnvelope(ToolGetRepoMap, fallbackEnv, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: 760,
	})
	if err != nil || !tightCut || tightRes.IsError || tightLen > 760 {
		t.Fatalf("tight get_repo_map trim failed: cut=%v len=%d isErr=%v err=%v", tightCut, tightLen, tightRes.IsError, err)
	}
	tightEnv := mustEnvelope(t, tightRes.StructuredContent)
	if tightEnv.Truth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("tight get_repo_map level = %q, want fallback", tightEnv.Truth.Level)
	}
	hasMeta := false
	for _, om := range tightEnv.Truth.Omissions {
		if om.Section == "metadata" && om.Total == 2 {
			hasMeta = true
		}
	}
	if !hasMeta {
		t.Fatalf("expected metadata omission with total=2, got %+v", tightEnv.Truth.Omissions)
	}
}

func TestRenderEnvelopePreservesFallbackAndOrigTruth(t *testing.T) {
	t.Parallel()

	// List trim preserves TruthLevelFallback when already fallback.
	rows := make([]map[string]any, 20)
	for i := range rows {
		rows[i] = map[string]any{"uid": fmt.Sprintf("file_%02d.go:function:Fn%02d", i, i), "sig": strings.Repeat("x", 120)}
	}
	fallbackListEnv := wirecontract.ResponseEnvelope{
		Data: map[string]any{"store": "sqlite", "items": rows, "count": len(rows)},
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelFallback,
			Capability: "localgraph.find_symbol",
			Profile:    wirecontract.ProfileLocalLightweight,
			Basis:      wirecontract.TruthBasisHybrid,
			Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessStale, Detail: "index stale"},
		},
	}
	res, cut, _, err := RenderEnvelope(ToolFindSymbol, fallbackListEnv, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: 1200,
	})
	if err != nil || !cut || res.IsError {
		t.Fatalf("RenderEnvelope(fallback list trim) = (cut=%v, isErr=%v, err=%v)", cut, res.IsError, err)
	}
	trimmedListEnv := mustEnvelope(t, res.StructuredContent)
	if trimmedListEnv.Truth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("trimmed list level = %q, want fallback", trimmedListEnv.Truth.Level)
	}

	// Over-budget error envelope preserves orig.Truth Freshness, Basis, and Level=fallback.
	singleBigRow := wirecontract.ResponseEnvelope{
		Data: map[string]any{"store": "sqlite", "items": []map[string]any{{"uid": strings.Repeat("z", 1500)}}},
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelFallback,
			Capability: "localgraph.find_symbol",
			Profile:    wirecontract.ProfileLocalLightweight,
			Basis:      wirecontract.TruthBasisContentIndex,
			Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessStale, Detail: "2 changed files"},
		},
	}
	overRes, overCut, _, err := RenderEnvelope(ToolFindSymbol, singleBigRow, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: 600,
	})
	if err != nil || !overCut || !overRes.IsError {
		t.Fatalf("expected over-budget error result, got (cut=%v, isErr=%v, err=%v)", overCut, overRes.IsError, err)
	}
	overTruth := mustEnvelope(t, overRes.StructuredContent).Truth
	if overTruth == nil ||
		overTruth.Freshness.State != wirecontract.FreshnessStale ||
		overTruth.Freshness.Detail != "2 changed files" ||
		overTruth.Basis != wirecontract.TruthBasisContentIndex ||
		overTruth.Level != wirecontract.TruthLevelFallback {
		t.Fatalf("overBudgetEnvelope did not preserve orig.Truth: %+v", overTruth)
	}

	// Over-budget with nil orig.Truth defaults Freshness to FreshnessUnavailable.
	nilTruthEnv := wirecontract.ResponseEnvelope{
		Data: map[string]any{"blob": strings.Repeat("y", 1500)},
	}
	nilOverRes, nilOverCut, _, err := RenderEnvelope(ToolGetIndexStatus, nilTruthEnv, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: 600,
	})
	if err != nil || !nilOverCut || !nilOverRes.IsError {
		t.Fatalf("expected over-budget error for nil truth, got (cut=%v, isErr=%v, err=%v)", nilOverCut, nilOverRes.IsError, err)
	}
	nilOverTruth := mustEnvelope(t, nilOverRes.StructuredContent).Truth
	if nilOverTruth == nil || nilOverTruth.Freshness.State != wirecontract.FreshnessUnavailable {
		t.Fatalf("expected FreshnessUnavailable when orig.Truth is nil, got %+v", nilOverTruth)
	}
}

func TestDetectChangesToolSchemaOmitsMisleadingDefaultBaseRef(t *testing.T) {
	t.Parallel()

	def, ok := LookupTool(ToolDetectChanges)
	if !ok {
		t.Fatal("detect_changes tool definition missing")
	}
	props, ok := def.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("detect_changes properties not map: %T", def.InputSchema["properties"])
	}
	baseRefProp, ok := props["base_ref"].(map[string]any)
	if !ok {
		t.Fatalf("base_ref property not map: %T", props["base_ref"])
	}
	if _, hasDefault := baseRefProp["default"]; hasDefault {
		t.Fatalf("detect_changes base_ref must not declare misleading default: %+v", baseRefProp)
	}
	desc, ok := baseRefProp["description"].(string)
	if !ok || !strings.Contains(desc, "staged=true") || !strings.Contains(strings.ToLower(desc), "index") {
		t.Fatalf("base_ref description should clarify omitting base_ref diffs working tree vs index and staged=true vs HEAD, got %q", desc)
	}
}
