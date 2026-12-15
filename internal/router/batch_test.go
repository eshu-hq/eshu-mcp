// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
)

func decodeBatchResponse(t *testing.T, res ToolResult) batchResponse {
	t.Helper()
	if res.IsError {
		t.Fatalf("BatchCall returned top-level error: %+v", res.StructuredContent)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal batch structuredContent: %v", err)
	}
	var decoded batchResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal batchResponse: %v", err)
	}
	return decoded
}

func TestBatchCallConcurrentFanOutAndInputOrder(t *testing.T) {
	t.Parallel()

	engine := NewEngine(Config{Registry: registry.Definitions(), Logger: quietRouterLogger()})

	// Barrier proves all 5 calls are in-flight simultaneously (not serialized).
	var inFlight atomic.Int32
	allRunning := make(chan struct{})
	var closeOnce sync.Once
	releaseOrder := make([]chan struct{}, 5)
	for i := range releaseOrder {
		releaseOrder[i] = make(chan struct{})
	}

	dispatch := func(ctx context.Context, name string, args map[string]any) (any, error) {
		lang, ok := args["language"].(string)
		if !ok {
			return nil, fmt.Errorf("missing language arg in %v", args)
		}
		if inFlight.Add(1) == 5 {
			closeOnce.Do(func() { close(allRunning) })
		}
		select {
		case <-allRunning:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		// Force reverse completion order (lang-4 finishes first, lang-0 last).
		idx := int(lang[len(lang)-1] - '0')
		if idx < 4 {
			select {
			case <-releaseOrder[idx+1]:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		defer close(releaseOrder[idx])
		return map[string]any{"data": map[string]any{"tool": name, "lang": lang}, "truth": nil, "error": nil}, nil
	}

	calls := make([]any, 5)
	for i := range 5 {
		calls[i] = map[string]any{
			"name":      "count_repositories_by_language",
			"arguments": map[string]any{"language": fmt.Sprintf("lang-%d", i)},
		}
	}

	res := engine.BatchCall(context.Background(), Request{Dispatch: dispatch}, map[string]any{"calls": calls})
	decoded := decodeBatchResponse(t, res)
	if len(decoded.Results) != 5 {
		t.Fatalf("len(results) = %d, want 5", len(decoded.Results))
	}
	for i, item := range decoded.Results {
		if item.Index != i {
			t.Errorf("results[%d].Index = %d, want %d", i, item.Index, i)
		}
		if item.Name != "count_repositories_by_language" {
			t.Errorf("results[%d].Name = %q", i, item.Name)
		}
		if item.IsError {
			t.Errorf("results[%d].IsError = true, want false (%v)", i, item.Result)
		}
		resMap, ok := item.Result.(map[string]any)
		if !ok {
			t.Fatalf("results[%d].Result = %T, want map", i, item.Result)
		}
		dataMap, ok := resMap["data"].(map[string]any)
		if !ok {
			t.Fatalf("results[%d].Result.data = %T, want map", i, resMap["data"])
		}
		wantLang := fmt.Sprintf("lang-%d", i)
		if dataMap["lang"] != wantLang {
			t.Errorf("results[%d] lang = %v, want %q (input order must be preserved)", i, dataMap["lang"], wantLang)
		}
	}
}

func TestBatchCallEnforcesBoundsAndValidation(t *testing.T) {
	t.Parallel()

	called := false
	engine := NewEngine(Config{Registry: registry.Definitions(), Logger: quietRouterLogger()})
	dispatch := func(context.Context, string, map[string]any) (any, error) {
		called = true
		return map[string]any{"ok": true}, nil
	}

	overSix := make([]any, 6)
	for i := range overSix {
		overSix[i] = map[string]any{"name": "get_index_status"}
	}

	cases := map[string]map[string]any{
		"empty calls":     {"calls": []any{}},
		"over cap 6":      {"calls": overSix},
		"missing calls":   {},
		"unknown top key": {"calls": []any{map[string]any{"name": "get_index_status"}}, "bogus": true},
		"missing name":    {"calls": []any{map[string]any{"arguments": map[string]any{}}}},
		"unknown itemkey": {"calls": []any{map[string]any{"name": "get_index_status", "extra": 1}}},
		"bad args type":   {"calls": []any{map[string]any{"name": "get_index_status", "arguments": "nope"}}},
	}
	for label, args := range cases {
		res := engine.BatchCall(context.Background(), Request{Dispatch: dispatch}, args)
		if !res.IsError {
			t.Errorf("%s: IsError = false, want true", label)
			continue
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("%s: marshal: %v", label, err)
		}
		if !strings.Contains(string(raw), "mcp_router_invalid_arguments") {
			t.Errorf("%s: result lacks mcp_router_invalid_arguments: %s", label, raw)
		}
	}
	if called {
		t.Fatal("invalid batch_call_tools request reached Dispatcher")
	}

	// Omitted arguments defaults to {} and dispatches cleanly.
	okRes := engine.BatchCall(context.Background(), Request{Dispatch: dispatch}, map[string]any{
		"calls": []any{map[string]any{"name": "get_index_status"}},
	})
	decoded := decodeBatchResponse(t, okRes)
	if len(decoded.Results) != 1 || decoded.Results[0].IsError || !called {
		t.Fatalf("omitted arguments call failed: %+v called=%v", decoded, called)
	}
}

func TestBatchCallRefusesRecursiveTargetsWithPartialIsolation(t *testing.T) {
	t.Parallel()

	engine := NewEngine(Config{Registry: registry.Definitions(), Logger: quietRouterLogger()})
	dispatch := func(_ context.Context, name string, _ map[string]any) (any, error) {
		return map[string]any{"data": map[string]any{"tool": name}, "truth": nil, "error": nil}, nil
	}

	res := engine.BatchCall(context.Background(), Request{Dispatch: dispatch}, map[string]any{
		"calls": []any{
			map[string]any{"name": FindToolName, "arguments": map[string]any{"intent": "x"}},
			map[string]any{"name": CallToolName, "arguments": map[string]any{"name": "find_code", "arguments": map[string]any{}}},
			map[string]any{"name": BatchCallToolName, "arguments": map[string]any{"calls": []any{}}},
			map[string]any{"name": "ask", "arguments": map[string]any{"question": "hi"}},
			map[string]any{"name": "get_index_status"},
		},
	})
	decoded := decodeBatchResponse(t, res)
	if len(decoded.Results) != 5 {
		t.Fatalf("len(results) = %d, want 5", len(decoded.Results))
	}
	for i := range 4 {
		item := decoded.Results[i]
		if !item.IsError {
			t.Errorf("results[%d] (%s) IsError = false, want true", i, item.Name)
		}
		raw, err := json.Marshal(item.Result)
		if err != nil {
			t.Fatalf("marshal item %d: %v", i, err)
		}
		if !strings.Contains(string(raw), "recursive_target") {
			t.Errorf("results[%d] (%s) missing recursive_target: %s", i, item.Name, raw)
		}
	}
	if decoded.Results[4].IsError || decoded.Results[4].Name != "get_index_status" {
		t.Errorf("healthy sibling results[4] = %+v, want success", decoded.Results[4])
	}
}

func TestBatchCallPartialFailureIsolationAndUnwrapShapes(t *testing.T) {
	t.Parallel()

	engine := NewEngine(Config{
		Registry:         registry.Definitions(),
		BatchCallTimeout: 40 * time.Millisecond,
		Logger:           quietRouterLogger(),
	})

	dispatch := func(ctx context.Context, name string, args map[string]any) (any, error) {
		switch name {
		case "get_index_status":
			// Simulate a ResourceOnly dual ToolResult (structuredContent omitted).
			return map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": "summary"},
					{"type": "resource", "resource": map[string]any{
						"uri":      "eshu://tool-result/envelope",
						"mimeType": "application/eshu.envelope+json",
						"text":     `{"data":{"repos":9},"truth":null,"error":null}`,
					}},
				},
				"isError": false,
			}, nil
		case "get_hosted_readiness":
			return nil, errors.New("core connection refused")
		case "get_collector_readiness":
			// Simulate a dispatched ToolResult carrying IsError: true.
			return ToolResult{
				Content:           []Content{{Type: "text", Text: `{"error":"denied"}`}},
				StructuredContent: map[string]any{"data": nil, "truth": nil, "error": map[string]any{"code": "forbidden"}},
				IsError:           true,
			}, nil
		case "list_collectors":
			<-ctx.Done()
			return nil, ctx.Err()
		default:
			return map[string]any{"ok": true, "args": args}, nil
		}
	}

	res := engine.BatchCall(context.Background(), Request{Dispatch: dispatch}, map[string]any{
		"calls": []any{
			map[string]any{"name": "get_index_status"},
			map[string]any{"name": "get_hosted_readiness"},
			map[string]any{"name": "get_collector_readiness"},
			map[string]any{"name": "list_collectors"},
			map[string]any{"name": "count_repositories_by_language", "arguments": map[string]any{}}, // missing required language
		},
	})
	decoded := decodeBatchResponse(t, res)
	if len(decoded.Results) != 5 {
		t.Fatalf("len(results) = %d, want 5", len(decoded.Results))
	}

	// Item 0 succeeded and unwrapped ResourceOnly JSON cleanly.
	if decoded.Results[0].IsError {
		t.Fatalf("results[0] unexpectedly errored: %+v", decoded.Results[0])
	}
	r0, ok := decoded.Results[0].Result.(map[string]any)
	if !ok {
		t.Fatalf("results[0].Result = %T, want decoded map", decoded.Results[0].Result)
	}
	data0, ok := r0["data"].(map[string]any)
	if !ok || data0["repos"] != float64(9) {
		t.Errorf("results[0].Result = %v, want data.repos=9", r0)
	}

	// Items 1..4 all failed independently without failing item 0.
	wantSubstrings := []string{
		"",
		"mcp_router_dispatch_failed",
		"forbidden",
		"deadline exceeded",
		"mcp_router_invalid_arguments",
	}
	for i := 1; i < 5; i++ {
		if !decoded.Results[i].IsError {
			t.Errorf("results[%d] IsError = false, want true", i)
		}
		raw, err := json.Marshal(decoded.Results[i].Result)
		if err != nil {
			t.Fatalf("marshal item %d: %v", i, err)
		}
		if !strings.Contains(string(raw), wantSubstrings[i]) {
			t.Errorf("results[%d] = %s, want %q", i, raw, wantSubstrings[i])
		}
	}
}

func TestBatchCallPerCallAndAggregateByteBudget(t *testing.T) {
	t.Parallel()

	// 1. Per-call sub-budget isolates an oversized item while sibling succeeds.
	perCallEngine := NewEngine(Config{
		Registry:                registry.Definitions(),
		BatchResponseByteBudget: 16 * 1024,
		BatchPerCallByteBudget:  512,
		Logger:                  quietRouterLogger(),
	})
	resPerCall := perCallEngine.BatchCall(context.Background(), Request{
		Dispatch: func(_ context.Context, name string, _ map[string]any) (any, error) {
			if name == "get_index_status" {
				return map[string]any{"blob": strings.Repeat("A", 1024)}, nil
			}
			return map[string]any{"small": true}, nil
		},
	}, map[string]any{
		"calls": []any{
			map[string]any{"name": "get_index_status"},
			map[string]any{"name": "get_hosted_readiness"},
		},
	})
	decodedPerCall := decodeBatchResponse(t, resPerCall)
	if !decodedPerCall.Results[0].IsError {
		t.Fatalf("oversized item 0 IsError = false, want true")
	}
	raw0, err := json.Marshal(decodedPerCall.Results[0].Result)
	if err != nil {
		t.Fatalf("marshal item 0: %v", err)
	}
	if !strings.Contains(string(raw0), "mcp_response_over_budget") {
		t.Errorf("oversized item 0 lacks mcp_response_over_budget: %s", raw0)
	}
	if decodedPerCall.Results[1].IsError {
		t.Errorf("small sibling item 1 IsError = true, want false: %+v", decodedPerCall.Results[1])
	}

	// 2. Aggregate budget truncates only the largest offending item(s) and stays <= budget.
	const aggBudget = 4096
	aggEngine := NewEngine(Config{
		Registry:                registry.Definitions(),
		BatchResponseByteBudget: aggBudget,
		BatchPerCallByteBudget:  2048,
		Logger:                  quietRouterLogger(),
	})
	resAgg := aggEngine.BatchCall(context.Background(), Request{
		Dispatch: func(_ context.Context, name string, _ map[string]any) (any, error) {
			switch name {
			case "get_index_status":
				return map[string]any{"small": "kept"}, nil
			default:
				return map[string]any{"pad": strings.Repeat("B", 1200)}, nil
			}
		},
	}, map[string]any{
		"calls": []any{
			map[string]any{"name": "get_index_status"},
			map[string]any{"name": "get_hosted_readiness"},
			map[string]any{"name": "get_collector_readiness"},
		},
	})
	wireBytes, err := json.Marshal(resAgg)
	if err != nil {
		t.Fatalf("marshal resAgg: %v", err)
	}
	if len(wireBytes) > aggBudget {
		t.Fatalf("aggregate wire bytes = %d, exceeds budget %d", len(wireBytes), aggBudget)
	}
	decodedAgg := decodeBatchResponse(t, resAgg)
	if !decodedAgg.Truncated {
		t.Error("decodedAgg.Truncated = false, want true")
	}
	if decodedAgg.Results[0].IsError {
		t.Errorf("small item 0 should be preserved, got error: %+v", decodedAgg.Results[0])
	}
	if !decodedAgg.Results[2].IsError {
		t.Errorf("trailing oversized item 2 should be evicted, got %+v", decodedAgg.Results[2])
	}

	// 3. When all items must be evicted to fit aggregate budget, top-level mcp_response_over_budget fires.
	tinyEngine := NewEngine(Config{
		Registry:                registry.Definitions(),
		BatchResponseByteBudget: 1200,
		BatchPerCallByteBudget:  1000,
		Logger:                  quietRouterLogger(),
	})
	resTiny := tinyEngine.BatchCall(context.Background(), Request{
		Dispatch: func(_ context.Context, _ string, _ map[string]any) (any, error) {
			return map[string]any{"pad": strings.Repeat("C", 800)}, nil
		},
	}, map[string]any{
		"calls": []any{
			map[string]any{"name": "get_index_status"},
			map[string]any{"name": "get_hosted_readiness"},
		},
	})
	if !resTiny.IsError {
		t.Fatalf("resTiny.IsError = false, want top-level over-budget error")
	}
	tinyWire, err := json.Marshal(resTiny)
	if err != nil {
		t.Fatalf("marshal resTiny: %v", err)
	}
	if len(tinyWire) > 1200 {
		t.Fatalf("top-level over-budget wire bytes = %d, exceeds 1200", len(tinyWire))
	}
	if !strings.Contains(string(tinyWire), "mcp_response_over_budget") {
		t.Errorf("resTiny lacks mcp_response_over_budget: %s", tinyWire)
	}

	// 4. Default 64 KiB aggregate cap holds on full-scale payloads by evicting oversized items.
	defaultEngine := NewEngine(Config{Registry: registry.Definitions(), Logger: quietRouterLogger()})
	res64 := defaultEngine.BatchCall(context.Background(), Request{
		Dispatch: func(_ context.Context, _ string, _ map[string]any) (any, error) {
			return map[string]any{"chunk": strings.Repeat("Z", 26*1024)}, nil
		},
	}, map[string]any{
		"calls": []any{
			map[string]any{"name": "get_index_status"},
			map[string]any{"name": "get_hosted_readiness"},
			map[string]any{"name": "get_collector_readiness"},
		},
	})
	wire64, err := json.Marshal(res64)
	if err != nil {
		t.Fatalf("marshal res64: %v", err)
	}
	if len(wire64) > DefaultBatchResponseByteBudget {
		t.Fatalf("64 KiB batch wire bytes = %d, exceeds %d", len(wire64), DefaultBatchResponseByteBudget)
	}
	if res64.IsError {
		t.Fatalf("64 KiB batch returned whole-batch error, want partial eviction: %s", wire64)
	}
}

func TestBatchUnwrapDispatchedValueAndHostServe(t *testing.T) {
	t.Parallel()

	// Exercise unwrapDispatchedValue across pointer/value ToolResult, text-only, and plain values.
	var nilPtr *ToolResult
	if payload, isErr := unwrapDispatchedValue(nilPtr); payload != nil || isErr {
		t.Errorf("nil *ToolResult = (%v, %v), want (nil, false)", payload, isErr)
	}
	ptrRes := &ToolResult{Content: []Content{{Type: "text", Text: "plain-err"}}, IsError: true}
	if payload, isErr := unwrapDispatchedValue(ptrRes); payload != "plain-err" || !isErr {
		t.Errorf("*ToolResult text = (%v, %v), want (plain-err, true)", payload, isErr)
	}
	if payload, isErr := unwrapDispatchedValue(ToolResult{}); payload != nil || isErr {
		t.Errorf("empty ToolResult = (%v, %v), want (nil, false)", payload, isErr)
	}
	// Wire ToolResult with structuredContent, text JSON, and plain text.
	if payload, isErr := unwrapDispatchedValue(map[string]any{
		"content":           []map[string]any{{"type": "text", "text": "sum"}},
		"structuredContent": map[string]any{"count": 3},
		"isError":           false,
	}); isErr || payload == nil {
		t.Errorf("wire structuredContent = (%v, %v), want non-nil/false", payload, isErr)
	}
	if payload, isErr := unwrapDispatchedValue(map[string]any{
		"content": []map[string]any{{"type": "text", "text": `{"ok":true}`}},
		"isError": false,
	}); isErr || payload == nil {
		t.Errorf("wire text JSON = (%v, %v), want decoded map", payload, isErr)
	}
	if payload, isErr := unwrapDispatchedValue(map[string]any{
		"content": []map[string]any{{"type": "text", "text": "raw failure"}},
		"isError": true,
	}); !isErr || payload != "raw failure" {
		t.Errorf("wire plain text = (%v, %v), want (raw failure, true)", payload, isErr)
	}
	if payload, isErr := unwrapDispatchedValue("plain-string"); isErr || payload != "plain-string" {
		t.Errorf("plain string = (%v, %v), want (plain-string, false)", payload, isErr)
	}

	// Host.Serve routes batch_call_tools cleanly.
	var host Host
	served := host.Serve(
		context.Background(),
		func() Config { return Config{Registry: registry.Definitions(), Logger: quietRouterLogger()} },
		Request{
			Visible: registry.Definitions(),
			Dispatch: func(_ context.Context, name string, _ map[string]any) (any, error) {
				return map[string]any{"tool": name}, nil
			},
		},
		BatchCallToolName,
		map[string]any{"calls": []any{map[string]any{"name": "get_index_status"}}},
	)
	tr, ok := served.(ToolResult)
	if !ok || tr.IsError {
		t.Fatalf("Host.Serve(batch_call_tools) = %#v, want non-error ToolResult", served)
	}
}
