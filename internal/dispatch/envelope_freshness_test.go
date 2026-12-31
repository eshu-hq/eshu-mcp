// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

// TestParseCanonicalEnvelopePreservesFreshnessNextCheck guards eshu-mcp#183:
// parseCanonicalEnvelope must preserve truth.freshness.next_check when eshu-api
// sends it and omit next_check when absent.
func TestParseCanonicalEnvelopePreservesFreshnessNextCheck(t *testing.T) {
	t.Parallel()

	t.Run("preserves_next_check_object_round_trip", func(t *testing.T) {
		t.Parallel()

		wireEnv := wirecontract.ResponseEnvelope{
			Data: map[string]any{"items": []any{}},
			Truth: &wirecontract.TruthEnvelope{
				Level:      wirecontract.TruthLevelDerived,
				Capability: "impact.change_surface",
				Basis:      wirecontract.TruthBasisAuthoritativeGraph,
				Freshness: wirecontract.TruthFreshness{
					State:      wirecontract.FreshnessStale,
					ObservedAt: "2026-12-30T12:00:00Z",
					Detail:     "pending repo generation",
					Cause:      wirecontract.FreshnessCausePendingRepoGeneration,
					NextCheck: &wirecontract.FreshnessNextCheck{
						Tool:   "get_generation_lifecycle",
						Route:  "/api/v0/status/generations",
						Reason: "check whether the pending generation has completed",
						Params: map[string]string{"repo_id": "repo:payments"},
					},
				},
			},
		}
		raw, err := json.Marshal(wireEnv)
		if err != nil {
			t.Fatalf("marshal wirecontract envelope: %v", err)
		}

		got, ok := parseCanonicalEnvelope(raw)
		if !ok {
			t.Fatalf("parseCanonicalEnvelope() ok = false, want true")
		}
		if got.Truth == nil {
			t.Fatalf("parseCanonicalEnvelope().Truth = nil, want non-nil")
		}

		reserialized, err := json.Marshal(got.Truth)
		if err != nil {
			t.Fatalf("marshal parsed truth: %v", err)
		}
		var truthObj map[string]any
		if err := json.Unmarshal(reserialized, &truthObj); err != nil {
			t.Fatalf("unmarshal parsed truth: %v", err)
		}
		freshnessObj, ok := truthObj["freshness"].(map[string]any)
		if !ok {
			t.Fatalf("truth.freshness = %T, want object", truthObj["freshness"])
		}
		if freshnessObj["state"] != string(wirecontract.FreshnessStale) {
			t.Errorf("truth.freshness.state = %#v, want %q", freshnessObj["state"], wirecontract.FreshnessStale)
		}
		if freshnessObj["cause"] != string(wirecontract.FreshnessCausePendingRepoGeneration) {
			t.Errorf("truth.freshness.cause = %#v, want %q", freshnessObj["cause"], wirecontract.FreshnessCausePendingRepoGeneration)
		}
		wantNextCheck := map[string]any{
			"tool":   "get_generation_lifecycle",
			"route":  "/api/v0/status/generations",
			"reason": "check whether the pending generation has completed",
			"params": map[string]any{"repo_id": "repo:payments"},
		}
		if !reflect.DeepEqual(freshnessObj["next_check"], wantNextCheck) {
			t.Errorf("truth.freshness.next_check = %#v, want %#v", freshnessObj["next_check"], wantNextCheck)
		}

		// Verify byte-for-byte parity with wirecontract.TruthFreshness.
		wantFreshnessBytes, err := json.Marshal(wireEnv.Truth.Freshness)
		if err != nil {
			t.Fatalf("marshal wirecontract freshness: %v", err)
		}
		gotFreshnessBytes, err := json.Marshal(got.Truth.Freshness)
		if err != nil {
			t.Fatalf("marshal parsed freshness: %v", err)
		}
		if string(gotFreshnessBytes) != string(wantFreshnessBytes) {
			t.Errorf("freshness JSON mismatch:\n got: %s\nwant: %s", gotFreshnessBytes, wantFreshnessBytes)
		}
	})

	t.Run("omits_next_check_when_absent", func(t *testing.T) {
		t.Parallel()

		raw := []byte(`{"data":{},"truth":{"level":"exact","freshness":{"state":"fresh","observed_at":"2026-12-30T12:00:00Z"}},"error":null}`)
		got, ok := parseCanonicalEnvelope(raw)
		if !ok {
			t.Fatalf("parseCanonicalEnvelope() ok = false, want true")
		}
		reserialized, err := json.Marshal(got.Truth)
		if err != nil {
			t.Fatalf("marshal parsed truth: %v", err)
		}
		var truthObj map[string]any
		if err := json.Unmarshal(reserialized, &truthObj); err != nil {
			t.Fatalf("unmarshal parsed truth: %v", err)
		}
		freshnessObj, ok := truthObj["freshness"].(map[string]any)
		if !ok {
			t.Fatalf("truth.freshness = %T, want object", truthObj["freshness"])
		}
		if _, exists := freshnessObj["next_check"]; exists {
			t.Errorf("truth.freshness unexpectedly contains next_check: %#v", freshnessObj["next_check"])
		}
	})

	t.Run("dispatch_and_render_preserve_next_check_in_structured_content", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/eshu.envelope+json")
			if _, err := w.Write([]byte(`{
				"data": {"status": "ok"},
				"truth": {
					"level": "derived",
					"freshness": {
						"state": "stale",
						"cause": "pending_repo_generation",
						"next_check": {
							"tool": "get_generation_lifecycle",
							"route": "/api/v0/status/generations",
							"reason": "inspect active generation",
							"params": {"repo_id": "repo:payments"}
						}
					}
				},
				"error": null
			}`)); err != nil {
				t.Errorf("write mock response: %v", err)
			}
		}))
		t.Cleanup(srv.Close)

		client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}
		res, err := Dispatch(context.Background(), client, "get_index_status", map[string]any{}, "", nil, Options{
			ResponseByteBudget: 1 << 20,
		})
		if err != nil {
			t.Fatalf("Dispatch() error = %v", err)
		}
		rendered := RenderToolResult("get_index_status", res)
		body, err := json.Marshal(rendered.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structuredContent: %v", err)
		}
		var env map[string]any
		if err := json.Unmarshal(body, &env); err != nil {
			t.Fatalf("unmarshal structuredContent: %v", err)
		}
		truthObj, ok := env["truth"].(map[string]any)
		if !ok {
			t.Fatalf("structuredContent.truth = %T, want object", env["truth"])
		}
		freshnessObj, ok := truthObj["freshness"].(map[string]any)
		if !ok {
			t.Fatalf("structuredContent.truth.freshness = %T, want object", truthObj["freshness"])
		}
		wantNextCheck := map[string]any{
			"tool":   "get_generation_lifecycle",
			"route":  "/api/v0/status/generations",
			"reason": "inspect active generation",
			"params": map[string]any{"repo_id": "repo:payments"},
		}
		if !reflect.DeepEqual(freshnessObj["next_check"], wantNextCheck) {
			t.Errorf("structuredContent.truth.freshness.next_check = %#v, want %#v", freshnessObj["next_check"], wantNextCheck)
		}
	})
}
