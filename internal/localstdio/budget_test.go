// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
