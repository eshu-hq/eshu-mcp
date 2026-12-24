// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestObservedValuesHintsOnEmptyFilteredResponses(t *testing.T) {
	t.Parallel()

	t.Run("non_canonical_source_service_on_empty_security_findings", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"findings":[],"count":0,"limit":50,"offset":0,"truncated":false},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "list_security_findings",
			map[string]any{"source_service": "aws-guardduty"}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		data, ok := res.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("Data = %T, want map", res.Envelope.Data)
		}
		obs, ok := data["observed_values"].(map[string][]string)
		if !ok {
			t.Fatalf("observed_values = %#v, want map[string][]string", data["observed_values"])
		}
		vals := obs["source_service"]
		joined := strings.Join(vals, ",")
		for _, want := range []string{"guardduty", "inspector2", "securityhub"} {
			if !strings.Contains(joined, want) {
				t.Errorf("observed_values.source_service = %v, missing %q", vals, want)
			}
		}
		rendered := RenderToolResult("list_security_findings", res)
		if len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "observed_values") {
			t.Errorf("text summary missing observed_values hint: %+v", rendered.Content)
		}
	})

	t.Run("non_canonical_provider_on_empty_security_alert_reconciliations", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"reconciliations":[],"total_reconciliations":0},"truth":null,"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "list_security_alert_reconciliations",
			map[string]any{"provider": "dependabot"}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		data, ok := res.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("Data = %T, want map", res.Envelope.Data)
		}
		obs, ok := data["observed_values"].(map[string][]string)
		if !ok || len(obs["provider"]) == 0 {
			t.Fatalf("observed_values.provider missing: %#v", data["observed_values"])
		}
		if !strings.Contains(strings.Join(obs["provider"], ","), "github_dependabot") {
			t.Errorf("observed_values.provider = %v, want github_dependabot", obs["provider"])
		}
	})

	t.Run("non_canonical_ecosystem_on_empty_supply_chain_findings", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"findings":[],"total_findings":0},"truth":null,"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "list_supply_chain_impact_findings",
			map[string]any{"ecosystem": "nodejs"}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		data, ok := res.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("Data = %T, want map", res.Envelope.Data)
		}
		obs, ok := data["observed_values"].(map[string][]string)
		if !ok || len(obs["ecosystem"]) == 0 {
			t.Fatalf("observed_values.ecosystem missing: %#v", data["observed_values"])
		}
		joined := strings.Join(obs["ecosystem"], ",")
		for _, want := range []string{"npm", "pypi", "go", "maven", "cargo", "rubygems", "nuget", "composer"} {
			if !strings.Contains(joined, want) {
				t.Errorf("observed_values.ecosystem = %v, missing %q", obs["ecosystem"], want)
			}
		}
	})

	t.Run("canonical_filter_or_nonempty_response_omits_observed_values", func(t *testing.T) {
		t.Parallel()
		emptyStub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"findings":[],"count":0},"truth":null,"error":null}`,
		}
		res, err := dispatchAgainstStub(t, emptyStub, "list_security_findings",
			map[string]any{"source_service": "guardduty"}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		data1, ok := res.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("Data = %T, want map", res.Envelope.Data)
		}
		if _, exists := data1["observed_values"]; exists {
			t.Errorf("canonical source_service unexpectedly attached observed_values: %#v", res.Envelope.Data)
		}

		nonEmptyStub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"findings":[{"uid":"f1"}],"count":1},"truth":null,"error":null}`,
		}
		res2, err := dispatchAgainstStub(t, nonEmptyStub, "list_security_findings",
			map[string]any{"source_service": "aws-guardduty"}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		data2, ok := res2.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("Data = %T, want map", res2.Envelope.Data)
		}
		if _, exists := data2["observed_values"]; exists {
			t.Errorf("non-empty response unexpectedly attached observed_values: %#v", res2.Envelope.Data)
		}
	})
}

func TestTimeoutRecoveryHints(t *testing.T) {
	t.Parallel()

	t.Run("timeout_error_envelope_includes_structured_recovery_hint", func(t *testing.T) {
		t.Parallel()
		err := dispatchContextError("list_security_findings", 30*time.Second, context.DeadlineExceeded, nil)
		structured, ok := dispatchErrorStructuredContent(err)
		if !ok {
			t.Fatalf("dispatchErrorStructuredContent = false")
		}
		raw, err := json.Marshal(structured)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		errObj, ok := structured["error"].(map[string]any)
		if !ok {
			t.Fatalf("error = %T, want map", structured["error"])
		}
		details, ok := errObj["details"].(map[string]any)
		if !ok {
			t.Fatalf("details = %T, want map", errObj["details"])
		}
		hint, ok := details["recovery_hint"].(map[string]any)
		if !ok {
			t.Fatalf("timeout details missing structured recovery_hint: %s", raw)
		}
		summary, ok := hint["summary"].(string)
		if !ok {
			t.Fatalf("recovery_hint.summary = %T, want string", hint["summary"])
		}
		lower := strings.ToLower(summary)
		for _, want := range []string{"limit", "count_", "summary"} {
			if !strings.Contains(lower, want) {
				t.Errorf("recovery_hint.summary %q missing %q", summary, want)
			}
		}
		actions, ok := hint["actions"].([]string)
		if !ok || len(actions) < 3 {
			t.Errorf("recovery_hint.actions = %#v, want >= 3 structured actions", hint["actions"])
		}
	})

	t.Run("canceled_error_omits_timeout_recovery_hint", func(t *testing.T) {
		t.Parallel()
		err := dispatchContextError("list_security_findings", 30*time.Second, context.Canceled, nil)
		structured, ok := dispatchErrorStructuredContent(err)
		if !ok {
			t.Fatalf("dispatchErrorStructuredContent = false")
		}
		errObj, ok := structured["error"].(map[string]any)
		if !ok {
			t.Fatalf("error = %T, want map", structured["error"])
		}
		details, ok := errObj["details"].(map[string]any)
		if !ok {
			t.Fatalf("details = %T, want map", errObj["details"])
		}
		if _, exists := details["recovery_hint"]; exists {
			t.Errorf("canceled error should not attach timeout recovery_hint: %#v", details)
		}
	})

	t.Run("deadline_partial_result_attaches_structured_recovery_hint", func(t *testing.T) {
		t.Parallel()
		marked := partialBody(`{"deadline_truncated":true}`)
		res, ok := deadlinePartialResult(200, marked, "investigate_code_topic", resultshape.Dual, 4096, nil, callShaping{})
		if !ok || res == nil || res.Envelope == nil {
			t.Fatalf("deadlinePartialResult failed: %+v", res)
		}
		data, ok := res.Envelope.Data.(map[string]any)
		if !ok {
			t.Fatalf("Data = %T, want map", res.Envelope.Data)
		}
		hint, ok := data["recovery_hint"].(map[string]any)
		if !ok {
			t.Fatalf("deadline partial result missing structured recovery_hint: %#v", data)
		}
		if hint["tool"] != "investigate_code_topic" {
			t.Errorf("recovery_hint.tool = %v, want investigate_code_topic", hint["tool"])
		}
	})
}

func TestObservedValuesFamiliesAndHelpers(t *testing.T) {
	t.Parallel()

	providerTools := []struct {
		tool     string
		wantHint string
	}{
		{"list_security_alert_reconciliations", "github_dependabot"},
		{"list_ci_cd_run_correlations", "github_actions"},
		{"list_service_catalog_correlations", "backstage"},
		{"list_observability_coverage_correlations", "datadog"},
		{"get_incident_context", "pagerduty"},
		{"list_deployment_config_inventory", "vault"},
		{"find_infra_resources", "kubernetes"},
		{"list_cloud_runtime_drift_findings", "aws"},
		{"list_cloud_resource_inventory", "cloudflare"},
	}
	for _, tc := range providerTools {
		vals := knownLowCardinalityValues(tc.tool, "provider")
		if !strings.Contains(strings.Join(vals, ","), tc.wantHint) {
			t.Errorf("knownLowCardinalityValues(%q, provider) = %v, want %q", tc.tool, vals, tc.wantHint)
		}
	}
	if vals := knownLowCardinalityValues("unknown_tool", "source_service"); vals != nil {
		t.Errorf("unknown tool source_service = %v, want nil", vals)
	}
	if vals := knownLowCardinalityValues("unknown_tool", "unknown_field"); vals != nil {
		t.Errorf("unknown field = %v, want nil", vals)
	}

	// isEmptyFilteredData handles int/int64 counts, []map[string]any slices, and skips non-row keys.
	if !isEmptyFilteredData(map[string]any{"count": 0, "filters": []any{"x"}}) {
		t.Error("int zero count should be empty")
	}
	if !isEmptyFilteredData(map[string]any{"total": int64(0), "rows": []map[string]any{}}) {
		t.Error("int64 zero count and empty typed slice should be empty")
	}
	if isEmptyFilteredData(map[string]any{"rows": []map[string]any{{"id": 1}}}) {
		t.Error("non-empty typed slice should not be empty")
	}
	if isEmptyFilteredData(map[string]any{"total": "not-a-num"}) {
		t.Error("non-numeric total without empty signal should not be empty")
	}

	// summarizeObservedValues formats JSON-decoded map[string]any as well as typed maps.
	decodedSummary := summarizeObservedValues(map[string]any{
		"observed_values": map[string]any{
			"provider": []any{"aws", "gcp"},
		},
	})
	if !strings.Contains(decodedSummary, "provider=[aws, gcp]") {
		t.Errorf("summarizeObservedValues(map[string]any) = %q, want provider=[aws, gcp]", decodedSummary)
	}
	if got := summarizeObservedValues(nil); got != "" {
		t.Errorf("summarizeObservedValues(nil) = %q, want empty", got)
	}
	if got := summarizeObservedValues(map[string]any{"observed_values": map[string][]string{}}); got != "" {
		t.Errorf("summarizeObservedValues(empty map) = %q, want empty", got)
	}

	// Already-populated observed_values from core is preserved untouched.
	env := &ResponseEnvelope{Data: map[string]any{
		"count":           0,
		"observed_values": map[string][]string{"provider": {"custom_core_value"}},
	}}
	attachObservedValuesHints("list_security_alert_reconciliations", map[string]any{"provider": "bad"}, env)
	data, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("Data = %T, want map", env.Data)
	}
	obs, ok := data["observed_values"].(map[string][]string)
	if !ok || len(obs["provider"]) != 1 || obs["provider"][0] != "custom_core_value" {
		t.Errorf("existing observed_values was clobbered: %#v", data["observed_values"])
	}
}
