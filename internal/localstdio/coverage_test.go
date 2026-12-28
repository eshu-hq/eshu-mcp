// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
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

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write broken")
}

func TestProtocolBudgetAndWriterEdgeCases(t *testing.T) {
	t.Parallel()

	// NegotiateProtocolVersion fallback for unknown protocol.
	if got := NegotiateProtocolVersion("2099-01-01"); got != DefaultProtocolVersion {
		t.Fatalf("NegotiateProtocolVersion(unknown) = %q, want %q", got, DefaultProtocolVersion)
	}

	// Dual compact=true marshals compact JSON in resource.
	env := wirecontract.ResponseEnvelope{
		Data: map[string]any{"store": "sqlite", "items": []any{map[string]any{"uid": "a"}}},
		Truth: &wirecontract.TruthEnvelope{
			Level:     wirecontract.TruthLevelDerived,
			Truncated: true,
		},
	}
	res, _, _, err := RenderEnvelope(ToolFindSymbol, env, RenderOptions{Shape: resultshape.Dual, Compact: true})
	if err != nil || len(res.Content) != 2 || strings.Contains(res.Content[1].Resource.Text, "\n  ") {
		t.Fatalf("expected compact JSON in dual compact=true: %+v err=%v", res, err)
	}
	if !strings.Contains(formatSummaryText(ToolFindSymbol, env, resultshape.Structured, false), "truncated=true") {
		t.Fatal("verbose structured summary should mention truncated=true")
	}
	if !strings.Contains(formatSummaryText(ToolFindSymbol, env, resultshape.Structured, true), "truncated=true") {
		t.Fatal("compact structured summary should mention truncated=true")
	}
	if !strings.Contains(formatSummaryText(ToolFindSymbol, env, resultshape.Dual, false), "embedded resource") {
		t.Fatal("verbose dual summary should mention embedded resource")
	}
	if !strings.Contains(formatSummaryText(ToolFindSymbol, env, resultshape.Dual, true), "shape=dual") {
		t.Fatal("compact dual summary should mention shape=dual")
	}

	// buildBudgetCutEnvelope with nil Truth and with existing Omissions.
	cut1 := buildBudgetCutEnvelope(wirecontract.ResponseEnvelope{}, map[string]any{"items": []any{"a", "b"}}, "items", []any{"a"}, 2, 0)
	if cut1.Truth == nil || cut1.Truth.Level != wirecontract.TruthLevelPartial || len(cut1.Truth.Omissions) != 1 {
		t.Fatalf("unexpected cut1 truth: %+v", cut1.Truth)
	}
	origWithOmit := wirecontract.ResponseEnvelope{
		Truth: &wirecontract.TruthEnvelope{
			Omissions: []wirecontract.TruthOmission{{Section: "other", Detail: "omitted", Total: 1}},
		},
	}
	cut2 := buildBudgetCutEnvelope(origWithOmit, map[string]any{"items": []any{"a", "b"}, "count": 2}, "items", []any{"a"}, 2, 5)
	cut2Data, ok := cut2.Data.(map[string]any)
	if !ok || len(cut2.Truth.Omissions) != 2 || cut2Data["next_offset"] != 6 {
		t.Fatalf("unexpected cut2: %+v", cut2)
	}

	// intFromAny all numeric types.
	for _, v := range []any{int(7), int64(7), float64(7), json.Number("7")} {
		if n, ok := intFromAny(v); !ok || n != 7 {
			t.Fatalf("intFromAny(%T) = (%d, %v), want 7", v, n, ok)
		}
	}
	if _, ok := intFromAny("nope"); ok {
		t.Fatal("intFromAny(string) should be false")
	}

	// ServeStdio propagates write error from out writer.
	srv := NewServer(nil, WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))
	if err := srv.ServeStdio(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"), failingWriter{}); err == nil {
		t.Fatal("expected write error from failingWriter")
	}
}
