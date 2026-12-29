// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"errors"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type failingRanker struct{}

func (failingRanker) Rank(context.Context, Query, []registry.ToolDefinition, func(string) bool) ([]Candidate, error) {
	return nil, errors.New("boom")
}

func TestRouterEmitsBoundedSpansForFindCallAndBatch(t *testing.T) {
	t.Parallel()

	spanRec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRec))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("tp.Shutdown: %v", err)
		}
	}()

	tools := registry.Definitions()
	eng := NewEngine(Config{
		Registry:       tools,
		TracerProvider: tp,
	})
	req := Request{
		Visible: tools,
		Dispatch: func(_ context.Context, name string, _ map[string]any) (any, error) {
			if name == "get_index_status" {
				return map[string]any{"ok": true}, nil
			}
			return nil, errors.New("dispatch failed")
		},
	}

	// find_tool: exact match, unknown, invalid, ranker_unavailable.
	_ = eng.Find(context.Background(), req, map[string]any{"name": "get_index_status"})
	_ = eng.Find(context.Background(), req, map[string]any{"name": "no_such_tool_secret_arg"})
	_ = eng.Find(context.Background(), req, map[string]any{})
	_ = eng.Find(context.Background(), req, map[string]any{"intent": "find repos"})

	// rank_failed branch.
	failEng := NewEngine(Config{Registry: tools, Ranker: failingRanker{}, TracerProvider: tp})
	_ = failEng.Find(context.Background(), req, map[string]any{"intent": "find repos"})

	// call_tool: dispatched ok, refused, unknown, invalid, dispatch_error.
	_ = eng.Call(context.Background(), req, map[string]any{"name": "get_index_status", "arguments": map[string]any{}})
	_ = eng.Call(context.Background(), req, map[string]any{"name": "call_tool", "arguments": map[string]any{}})
	_ = eng.Call(context.Background(), req, map[string]any{"name": "raw_unregistered_attacker_tool", "arguments": map[string]any{}})
	_ = eng.Call(context.Background(), req, map[string]any{"name": "list_repositories", "arguments": map[string]any{}})

	// batch_call_tools: ok and invalid.
	_ = eng.BatchCall(context.Background(), req, map[string]any{
		"calls": []any{map[string]any{"name": "get_index_status", "arguments": map[string]any{}}},
	})
	_ = eng.BatchCall(context.Background(), req, map[string]any{"calls": []any{}})

	counts := make(map[string]int)
	for _, sp := range spanRec.Ended() {
		counts[sp.Name()]++
		for _, attr := range sp.Attributes() {
			if attr.Value.AsString() == "raw_unregistered_attacker_tool" || attr.Value.AsString() == "no_such_tool_secret_arg" {
				t.Errorf("span %s leaked unbounded tool name in attr %s=%s", sp.Name(), attr.Key, attr.Value.AsString())
			}
		}
	}
	for _, name := range []string{telemetry.SpanMCPRouterFind, telemetry.SpanMCPRouterCall, telemetry.SpanMCPRouterBatch} {
		if counts[name] == 0 {
			t.Errorf("missing router span %q; got %v", name, counts)
		}
	}
}
