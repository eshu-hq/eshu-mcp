// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// TestResultShapeParseEquivalence restores and pins the deleted
// internal/resultshape Parse and OrDual contract against
// wirecontract/resultshape so any SDK drift fails unit tests.
func TestResultShapeParseEquivalence(t *testing.T) {
	t.Parallel()

	validCases := []struct {
		raw  string
		want resultshape.Mode
	}{
		{raw: "", want: resultshape.Dual},
		{raw: "dual", want: resultshape.Dual},
		{raw: "DUAL", want: resultshape.Dual},
		{raw: "Dual", want: resultshape.Dual},
		{raw: "structured", want: resultshape.Structured},
		{raw: "STRUCTURED", want: resultshape.Structured},
		{raw: "Structured", want: resultshape.Structured},
	}
	for _, tc := range validCases {
		got, err := resultshape.Parse(tc.raw)
		if err != nil || got != tc.want {
			t.Errorf("Parse(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
		}
	}

	invalidCases := []struct {
		raw     string
		wantErr string
	}{
		{
			raw:     " structured ",
			wantErr: `unknown MCP result shape " structured " (want dual or structured)`,
		},
		{
			raw:     " dual ",
			wantErr: `unknown MCP result shape " dual " (want dual or structured)`,
		},
		{
			raw:     "triple",
			wantErr: `unknown MCP result shape "triple" (want dual or structured)`,
		},
	}
	for _, tc := range invalidCases {
		got, err := resultshape.Parse(tc.raw)
		if err == nil {
			t.Errorf("Parse(%q) = %q, want error %q", tc.raw, got, tc.wantErr)
			continue
		}
		if err.Error() != tc.wantErr {
			t.Errorf("Parse(%q) error = %q, want %q", tc.raw, err.Error(), tc.wantErr)
		}
	}

	orDualCases := []struct {
		in   resultshape.Mode
		want resultshape.Mode
	}{
		{in: resultshape.Mode(""), want: resultshape.Dual},
		{in: resultshape.Dual, want: resultshape.Dual},
		{in: resultshape.Structured, want: resultshape.Structured},
		{in: resultshape.Mode("triple"), want: resultshape.Dual},
		{in: resultshape.Mode("STRUCTURED"), want: resultshape.Dual},
	}
	for _, tc := range orDualCases {
		if got := resultshape.OrDual(tc.in); got != tc.want {
			t.Errorf("OrDual(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestResultShapeContextOverrideEquivalence pins WithOverride and FromContext
// round-trip and absence behavior on empty, plain, and zero-Mode contexts.
func TestResultShapeContextOverrideEquivalence(t *testing.T) {
	t.Parallel()

	for _, mode := range []resultshape.Mode{resultshape.Structured, resultshape.Dual} {
		ctx := resultshape.WithOverride(t.Context(), mode)
		got, ok := resultshape.FromContext(ctx)
		if !ok || got != mode {
			t.Errorf("FromContext(WithOverride(%q)) = (%q, %v), want (%q, true)", mode, got, ok, mode)
		}
	}

	if got, ok := resultshape.FromContext(t.Context()); ok || got != "" {
		t.Errorf("FromContext(t.Context()) = (%q, %v), want (\"\", false)", got, ok)
	}

	type unrelatedKey struct{}
	plainCtx := context.WithValue(context.Background(), unrelatedKey{}, "structured")
	if got, ok := resultshape.FromContext(plainCtx); ok || got != "" {
		t.Errorf("FromContext(plainCtx) = (%q, %v), want (\"\", false)", got, ok)
	}

	emptyOverrideCtx := resultshape.WithOverride(t.Context(), resultshape.Mode(""))
	if got, ok := resultshape.FromContext(emptyOverrideCtx); ok || got != "" {
		t.Errorf("FromContext(WithOverride(\"\")) = (%q, %v), want (\"\", false)", got, ok)
	}
}

// TestParseShapeParamSurfacesExactErrorOnWire proves mcpserver's query-param
// parser and 400 error writer preserve the SDK's allowed-values error string.
func TestParseShapeParamSurfacesExactErrorOnWire(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/mcp?shape=triple", nil)
	_, err := parseShapeParam(req)
	if err == nil {
		t.Fatal("parseShapeParam(shape=triple) succeeded, want rejection")
	}

	rec := httptest.NewRecorder()
	writeSurfaceError(rec, err)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	var resp jsonrpcResponse
	if decErr := json.Unmarshal(rec.Body.Bytes(), &resp); decErr != nil {
		t.Fatalf("decode JSON-RPC error: %v", decErr)
	}
	const wantMsg = `unknown MCP result shape "triple" (want dual or structured)`
	if resp.Error == nil || resp.Error.Message != wantMsg {
		t.Errorf("JSON-RPC error = %+v, want message %q", resp.Error, wantMsg)
	}
}
