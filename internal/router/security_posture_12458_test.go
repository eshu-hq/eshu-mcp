// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

func TestSecurityPosture12458SchemasTitlesAndReadiness(t *testing.T) {
	t.Parallel()

	wantTitles := map[string]string{
		"count_compute_posture":             "Count Compute Posture",
		"list_compute_posture":              "List Compute Posture",
		"get_security_remediation_progress": "Get Security Remediation Progress",
		"count_trusted_advisor_checks":      "Count Trusted Advisor Checks",
		"list_trusted_advisor_checks":       "List Trusted Advisor Checks",
		"list_trusted_advisor_resources":    "List Trusted Advisor Resources",
		"count_ssm_host_inventory":          "Count SSM Host Inventory",
	}

	closedWorldTools := map[string]bool{
		"count_compute_posture":             true,
		"list_compute_posture":              true,
		"get_security_remediation_progress": true,
		"count_trusted_advisor_checks":      true,
		"list_trusted_advisor_checks":       true,
		"list_trusted_advisor_resources":    true,
	}

	for name, wantTitle := range wantTitles {
		def, ok := registry.Definition(name)
		if !ok {
			t.Fatalf("Definition(%s) missing", name)
		}
		if def.Title != wantTitle {
			t.Errorf("%s title = %q, want %q", name, def.Title, wantTitle)
		}
		if errs := ValidateArguments(def.InputSchema, map[string]any{}); len(errs) != 0 {
			t.Errorf("ValidateArguments(%s, {}) = %v, want valid", name, errs)
		}
		if closedWorldTools[name] {
			if errs := ValidateArguments(def.InputSchema, map[string]any{"unexpected_key": "x"}); len(errs) == 0 {
				t.Errorf("ValidateArguments(%s, unexpected_key) succeeded, want additionalProperties refusal", name)
			}
		}
		if kinds := ToolCollectorKinds(name); len(kinds) == 0 {
			t.Errorf("ToolCollectorKinds(%s) is empty, want mapped collector kinds", name)
		}
	}

	// Verify list_ssm_host_inventory accepts the new platform/EOL filters and
	// rejects wrong types.
	ssmDef, ok := registry.Definition("list_ssm_host_inventory")
	if !ok {
		t.Fatal("Definition(list_ssm_host_inventory) missing")
	}
	if errs := ValidateArguments(ssmDef.InputSchema, map[string]any{
		"platform_name":    "Ubuntu",
		"platform_version": "20.04",
		"eol_only":         true,
		"limit":            float64(25),
	}); len(errs) != 0 {
		t.Errorf("ValidateArguments(list_ssm_host_inventory, valid EOL args) = %v, want valid", errs)
	}
	if errs := ValidateArguments(ssmDef.InputSchema, map[string]any{"eol_only": "yes"}); len(errs) == 0 {
		t.Error("ValidateArguments(list_ssm_host_inventory, non-bool eol_only) succeeded, want type error")
	}

	// Verify enum and numeric bounds on new tools.
	countPostureDef, _ := registry.Definition("count_compute_posture")
	if errs := ValidateArguments(countPostureDef.InputSchema, map[string]any{"env": "STAGING"}); len(errs) == 0 {
		t.Error("ValidateArguments(count_compute_posture, invalid env) succeeded, want enum error")
	}
	if errs := ValidateArguments(countPostureDef.InputSchema, map[string]any{"limit": float64(201)}); len(errs) == 0 {
		t.Error("ValidateArguments(count_compute_posture, limit=201) succeeded, want maximum error")
	}

	progressDef, _ := registry.Definition("get_security_remediation_progress")
	if errs := ValidateArguments(progressDef.InputSchema, map[string]any{"baseline_window_days": float64(366)}); len(errs) == 0 {
		t.Error("ValidateArguments(get_security_remediation_progress, baseline_window_days=366) succeeded, want maximum error")
	}

	taSummaryDef, _ := registry.Definition("count_trusted_advisor_checks")
	if errs := ValidateArguments(taSummaryDef.InputSchema, map[string]any{"source": "unknown_source"}); len(errs) == 0 {
		t.Error("ValidateArguments(count_trusted_advisor_checks, invalid source) succeeded, want enum error")
	}

	// Verify readiness resolution for remediation progress (aws or jira live -> live).
	if got := ResolveToolReadiness("get_security_remediation_progress", ReadinessSnapshot{"aws": ReadinessLive, "jira": ReadinessDisabled}); got != ReadinessLive {
		t.Errorf("ResolveToolReadiness(get_security_remediation_progress) = %q, want live", got)
	}
}
