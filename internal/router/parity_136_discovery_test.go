// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestParity136FindToolIntentRankings verifies the five eshu-mcp#136 security
// triage intent queries against the seeded BM25 ranker and checks AWS
// collector readiness mappings for the new coverage and CloudTrail tools.
func TestParity136FindToolIntentRankings(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	rankNames := func(intent string) []string {
		t.Helper()
		got, err := r.Rank(context.Background(), router.Query{Intent: intent, Limit: 5}, tools, allow)
		if err != nil {
			t.Fatalf("Rank(%q) error = %v", intent, err)
		}
		names := make([]string, 0, len(got))
		for _, cand := range got {
			names = append(names, cand.Name)
		}
		return names
	}

	// #1 exact-top requirements:
	exactTop1 := []struct {
		intent string
		want   string
	}{
		{"findings from IP 95.131.86.34", "list_security_findings"},
		{"which AWS regions are scanned by GuardDuty", "get_security_findings_coverage"},
		{"cloudtrail activity for GuardDuty finding", "get_security_cloudtrail_activity"},
	}
	for _, tc := range exactTop1 {
		names := rankNames(tc.intent)
		if len(names) == 0 || names[0] != tc.want {
			t.Errorf("Rank(%q) = %v, want #1 = %q", tc.intent, names, tc.want)
		}
	}

	// Multi-tool triage intents: both relevant tools must rank in the top 2.
	top2Pairs := []struct {
		intent string
		want   []string
	}{
		{
			intent: "who used access key ASIAIOSFODNN7EXAMPLE",
			want:   []string{"list_security_findings", "get_security_cloudtrail_activity"},
		},
		{
			intent: "did GuardDuty finding page PagerDuty",
			want:   []string{"list_security_findings", "get_incident_context"},
		},
	}
	for _, tc := range top2Pairs {
		names := rankNames(tc.intent)
		if len(names) < 2 {
			t.Fatalf("Rank(%q) = %v, want at least 2 candidates", tc.intent, names)
		}
		top2 := names[:2]
		for _, wantTool := range tc.want {
			if !slices.Contains(top2, wantTool) {
				t.Errorf("Rank(%q) top-5 = %v, want %q in top 2", tc.intent, names, wantTool)
			}
		}
	}

	readinessCases := map[string][]string{
		"get_security_findings_coverage":   {"aws"},
		"get_security_cloudtrail_activity": {"aws"},
	}
	for toolName, wantKinds := range readinessCases {
		if got := router.ToolCollectorKinds(toolName); !reflect.DeepEqual(got, wantKinds) {
			t.Errorf("ToolCollectorKinds(%s) = %v, want %v", toolName, got, wantKinds)
		}
	}
}

// TestParity136SchemaValidation verifies closed-world argument validation for
// the #136 filters on list_security_findings and count_security_findings plus
// the two new read-only tools.
func TestParity136SchemaValidation(t *testing.T) {
	t.Parallel()

	t.Run("list_security_findings_new_filters", func(t *testing.T) {
		t.Parallel()
		def, ok := registry.Definition("list_security_findings")
		if !ok {
			t.Fatal("Definition(list_security_findings) missing")
		}
		valid := map[string]any{
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-12-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:sts::111122223333:assumed-role/admin/sess",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "sess",
			"include_samples":   true,
			"paged":             false,
			"view":              "compact",
			"fields":            []any{"uid", "actor_summary.role_session_name"},
		}
		if errs := router.ValidateArguments(def.InputSchema, valid); len(errs) != 0 {
			t.Errorf("ValidateArguments(list_security_findings, valid) = %v, want empty", errs)
		}
		for name, bad := range map[string]map[string]any{
			"invalid_view":            {"view": "minimal"},
			"non_bool_paged":          {"paged": "true"},
			"non_bool_include_sample": {"include_samples": "false"},
			"undeclared_extra":        {"unknown_triage_key": "x"},
		} {
			if errs := router.ValidateArguments(def.InputSchema, bad); len(errs) == 0 {
				t.Errorf("ValidateArguments(list_security_findings, %s) succeeded, want error", name)
			}
		}
	})

	t.Run("count_security_findings_new_filters", func(t *testing.T) {
		t.Parallel()
		def, ok := registry.Definition("count_security_findings")
		if !ok {
			t.Fatal("Definition(count_security_findings) missing")
		}
		valid := map[string]any{
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-12-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:iam::111122223333:role/admin",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "sess",
			"include_samples":   false,
			"sort":              "critical_desc",
		}
		if errs := router.ValidateArguments(def.InputSchema, valid); len(errs) != 0 {
			t.Errorf("ValidateArguments(count_security_findings, valid) = %v, want empty", errs)
		}
		for name, bad := range map[string]map[string]any{
			"invalid_sort":     {"sort": "severity"},
			"non_bool_samples": {"include_samples": 1},
			"undeclared_paged": {"paged": true},
		} {
			if errs := router.ValidateArguments(def.InputSchema, bad); len(errs) == 0 {
				t.Errorf("ValidateArguments(count_security_findings, %s) succeeded, want error", name)
			}
		}
	})

	t.Run("get_security_findings_coverage", func(t *testing.T) {
		t.Parallel()
		def, ok := registry.Definition("get_security_findings_coverage")
		if !ok {
			t.Fatal("Definition(get_security_findings_coverage) missing")
		}
		if def.Title != "Get Security Findings Coverage" {
			t.Errorf("Title = %q, want Get Security Findings Coverage", def.Title)
		}
		valid := map[string]any{
			"account_id":     "111122223333",
			"region":         "us-east-1",
			"source_service": "guardduty",
			"status":         "covered",
			"limit":          float64(50),
			"offset":         float64(0),
			"fields":         []any{"account_id", "region", "coverage_state"},
		}
		if errs := router.ValidateArguments(def.InputSchema, valid); len(errs) != 0 {
			t.Errorf("ValidateArguments(get_security_findings_coverage, valid) = %v, want empty", errs)
		}
		for name, bad := range map[string]map[string]any{
			"invalid_service": {"source_service": "macie"},
			"invalid_status":  {"status": "unknown"},
			"limit_too_high":  {"limit": float64(201)},
			"offset_too_high": {"offset": float64(10001)},
			"extra_key":       {"unexpected": true},
		} {
			if errs := router.ValidateArguments(def.InputSchema, bad); len(errs) == 0 {
				t.Errorf("ValidateArguments(get_security_findings_coverage, %s) succeeded, want error", name)
			}
		}
	})

	t.Run("get_security_cloudtrail_activity", func(t *testing.T) {
		t.Parallel()
		def, ok := registry.Definition("get_security_cloudtrail_activity")
		if !ok {
			t.Fatal("Definition(get_security_cloudtrail_activity) missing")
		}
		if def.Title != "Get Security CloudTrail Activity" {
			t.Errorf("Title = %q, want Get Security CloudTrail Activity", def.Title)
		}
		valid := map[string]any{
			"finding_uid":  "csf:gd:1",
			"account_id":   "111122223333",
			"region":       "us-east-1",
			"anchor_kind":  "access_key_id",
			"anchor_value": "ASIAIOSFODNN7EXAMPLE",
			"limit":        float64(25),
			"offset":       float64(0),
			"fields":       []any{"anchor_finding_uid", "events"},
		}
		if errs := router.ValidateArguments(def.InputSchema, valid); len(errs) != 0 {
			t.Errorf("ValidateArguments(get_security_cloudtrail_activity, valid) = %v, want empty", errs)
		}
		for name, bad := range map[string]map[string]any{
			"invalid_anchor_kind": {"anchor_kind": "role_session_name"},
			"limit_too_high":      {"limit": float64(101)},
			"offset_too_high":     {"offset": float64(10001)},
			"extra_key":           {"unexpected": true},
		} {
			if errs := router.ValidateArguments(def.InputSchema, bad); len(errs) == 0 {
				t.Errorf("ValidateArguments(get_security_cloudtrail_activity, %s) succeeded, want error", name)
			}
		}
	})
}
