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

type stubExecutor struct {
	fn func(ctx context.Context, toolName string, args map[string]any) (wirecontract.ResponseEnvelope, error)
}

func (s *stubExecutor) Execute(ctx context.Context, toolName string, args map[string]any) (wirecontract.ResponseEnvelope, error) {
	return s.fn(ctx, toolName, args)
}

type stubAutoIndexer struct {
	calls int
	err   error
}

func (a *stubAutoIndexer) EnsureFresh(_ context.Context) error {
	a.calls++
	return a.err
}

func mustMarshalJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

func mustMarshalRaw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	return json.RawMessage(mustMarshalJSON(t, v))
}

func TestServeStdioLifecycleAndSurfaces(t *testing.T) {
	t.Parallel()

	exec := &stubExecutor{
		fn: func(_ context.Context, toolName string, args map[string]any) (wirecontract.ResponseEnvelope, error) {
			return wirecontract.ResponseEnvelope{
				Data: map[string]any{"store": "sqlite", "tool": toolName, "args": args},
				Truth: &wirecontract.TruthEnvelope{
					Level:      wirecontract.TruthLevelDerived,
					Capability: "localgraph." + toolName,
					Profile:    wirecontract.ProfileLocalLightweight,
					Basis:      wirecontract.TruthBasisRuntimeState,
					Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh},
				},
			}, nil
		},
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	idx := &stubAutoIndexer{}
	srv := NewServer(exec, WithLogger(logger), WithAutoIndexer(idx), WithServerInfo("eshu-mcp", "test-v1"))

	frames := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"find_tool","arguments":{"query":"status"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"call_tool","arguments":{"name":"get_index_status","arguments":{}}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_index_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"unknown/method"}`,
		`not-valid-json`,
	}

	var stdout bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(strings.Join(frames, "\n")+"\n"), &stdout); err != nil {
		t.Fatalf("ServeStdio() error = %v", err)
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 8 {
		t.Fatalf("got %d response lines, want 8 (notifications/initialized emits no reply): %s", len(lines), stdout.String())
	}

	// Verify initialize negotiated 2024-11-05.
	var initResp JSONRPCResponse
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatalf("unmarshal init: %v", err)
	}
	initRes, ok := initResp.Result.(map[string]any)
	if !ok {
		t.Fatalf("init result not map: %T", initResp.Result)
	}
	if initRes["protocolVersion"] != ProtocolVersion20241105 {
		t.Fatalf("protocolVersion = %v, want %s", initRes["protocolVersion"], ProtocolVersion20241105)
	}

	// Verify core_router tools/list advertises 9 tools (no get_index_status).
	var listResp JSONRPCResponse
	if err := json.Unmarshal([]byte(lines[2]), &listResp); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	listMap, ok := listResp.Result.(map[string]any)
	if !ok {
		t.Fatalf("list result not map: %T", listResp.Result)
	}
	tools, ok := listMap["tools"].([]any)
	if !ok {
		t.Fatalf("tools not slice: %T", listMap["tools"])
	}
	if len(tools) != 9 {
		t.Fatalf("core_router advertised %d tools, want 9", len(tools))
	}
	for _, raw := range tools {
		toolObj, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("tool entry not map: %T", raw)
		}
		if toolObj["name"] == ToolGetIndexStatus {
			t.Fatal("core_router should not advertise get_index_status directly in tools/list")
		}
	}

	// Verify find_tool discovers get_index_status.
	var findResp JSONRPCResponse
	if err := json.Unmarshal([]byte(lines[3]), &findResp); err != nil {
		t.Fatalf("unmarshal find_tool: %v", err)
	}
	if !strings.Contains(lines[3], ToolGetIndexStatus) {
		t.Fatalf("find_tool(status) did not return get_index_status: %s", lines[3])
	}

	// Verify call_tool and direct tools/call both invoked auto-indexer & executor.
	if idx.calls != 2 {
		t.Fatalf("auto-indexer calls = %d, want 2", idx.calls)
	}

	snap := srv.MetricsSnapshot()
	if snap.CallsTotal != 3 || snap.AutoIndexRuns != 2 || snap.ErrorsTotal != 0 {
		t.Fatalf("unexpected metrics snapshot: %+v", snap)
	}
	if logBuf.Len() == 0 {
		t.Fatal("expected structured logs on injected stderr logger")
	}
}

func TestAutoIndexFailureReturnsBackendUnavailable(t *testing.T) {
	t.Parallel()
	exec := &stubExecutor{
		fn: func(_ context.Context, _ string, _ map[string]any) (wirecontract.ResponseEnvelope, error) {
			t.Fatal("executor must not run when auto-index fails")
			return wirecontract.ResponseEnvelope{}, nil
		},
	}
	srv := NewServer(
		exec,
		WithAutoIndexer(&stubAutoIndexer{err: errors.New("eshu binary not found")}),
		WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))),
	)
	req := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_index_status","arguments":{}}}` + "\n"
	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(req), &out); err != nil {
		t.Fatalf("ServeStdio() error = %v", err)
	}
	var resp JSONRPCResponse
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	res, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result not map: %T", resp.Result)
	}
	isErr, ok := res["isError"].(bool)
	if !ok || !isErr {
		t.Fatalf("expected isError=true, got %+v", res)
	}
	sc, ok := res["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("structuredContent not map: %T", res["structuredContent"])
	}
	errObj, ok := sc["error"].(map[string]any)
	if !ok {
		t.Fatalf("error not map: %T", sc["error"])
	}
	if errObj["code"] != string(wirecontract.ErrorCodeBackendUnavailable) {
		t.Fatalf("code = %v, want backend_unavailable", errObj["code"])
	}
	if srv.MetricsSnapshot().AutoIndexErrors != 1 {
		t.Fatalf("AutoIndexErrors = %d, want 1", srv.MetricsSnapshot().AutoIndexErrors)
	}
}

func TestBudgetTrimmingAndOverBudgetError(t *testing.T) {
	t.Parallel()

	bigItems := make([]map[string]any, 60)
	for i := range bigItems {
		bigItems[i] = map[string]any{
			"uid":       "pkg/file.go:function:Fn",
			"signature": strings.Repeat("x", 1500),
		}
	}
	env := wirecontract.ResponseEnvelope{
		Data: map[string]any{
			"store":  "sqlite",
			"items":  bigItems,
			"count":  len(bigItems),
			"total":  len(bigItems),
			"offset": 0,
		},
		Truth: &wirecontract.TruthEnvelope{
			Level:      wirecontract.TruthLevelDerived,
			Capability: "localgraph.find_symbol",
			Profile:    wirecontract.ProfileLocalLightweight,
			Basis:      wirecontract.TruthBasisSemanticFacts,
			Freshness:  wirecontract.TruthFreshness{State: wirecontract.FreshnessFresh},
		},
	}

	res, cut, finalLen, err := RenderEnvelope(ToolFindSymbol, env, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: DefaultResponseByteBudget,
	})
	if err != nil {
		t.Fatalf("RenderEnvelope() error = %v", err)
	}
	if !cut || finalLen > DefaultResponseByteBudget || res.IsError {
		t.Fatalf("expected whole-row budget trim <= 65536 without error: cut=%v len=%d isErr=%v", cut, finalLen, res.IsError)
	}
	sc, ok := res.StructuredContent.(wirecontract.ResponseEnvelope)
	if !ok {
		t.Fatalf("structuredContent not ResponseEnvelope: %T", res.StructuredContent)
	}
	if !sc.Truth.Truncated || sc.Truth.Level != wirecontract.TruthLevelPartial || len(sc.Truth.Omissions) == 0 {
		t.Fatalf("expected partial/truncated truth with omissions: %+v", sc.Truth)
	}
	dataMap, ok := sc.Data.(map[string]any)
	if !ok {
		t.Fatalf("sc.Data not map: %T", sc.Data)
	}
	if _, exists := dataMap["next_offset"]; !exists {
		t.Fatalf("expected next_offset on trimmed response: %+v", dataMap)
	}

	// Single item exceeding 64 KiB must fail closed with mcp_response_over_budget.
	hugeSingle := wirecontract.ResponseEnvelope{
		Data: map[string]any{
			"store": "sqlite",
			"items": []map[string]any{{"blob": strings.Repeat("z", DefaultResponseByteBudget+1000)}},
		},
		Truth: env.Truth,
	}
	overRes, overCut, overLen, err := RenderEnvelope(ToolFindSymbol, hugeSingle, RenderOptions{
		Shape:      resultshape.Structured,
		Compact:    true,
		ByteBudget: DefaultResponseByteBudget,
	})
	if err != nil {
		t.Fatalf("RenderEnvelope(over) error = %v", err)
	}
	if !overCut || !overRes.IsError || overLen > DefaultResponseByteBudget {
		t.Fatalf("expected over-budget error <= 65536: cut=%v isErr=%v len=%d", overCut, overRes.IsError, overLen)
	}
	overSC, ok := overRes.StructuredContent.(wirecontract.ResponseEnvelope)
	if !ok {
		t.Fatalf("overRes.StructuredContent not ResponseEnvelope: %T", overRes.StructuredContent)
	}
	if overSC.Error == nil || overSC.Error.Code != ErrorCodeResponseOverBudget {
		t.Fatalf("expected mcp_response_over_budget, got %+v", overSC.Error)
	}
}
