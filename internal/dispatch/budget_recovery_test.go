// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// TestOverBudgetSuggestedToolsExistInRegistry pins every curated key and
// follow-up suggestion in overBudgetSuggestedTools against the embedded
// registry so a renamed or removed tool cannot silently emit a dead hint.
func TestOverBudgetSuggestedToolsExistInRegistry(t *testing.T) {
	t.Parallel()

	hidden := registry.ProductionHidden()
	for toolName, suggestions := range overBudgetSuggestedTools {
		if _, ok := registry.Definition(toolName); !ok {
			t.Errorf("overBudgetSuggestedTools key %q is not registered", toolName)
		}
		if hidden[toolName] {
			t.Errorf("overBudgetSuggestedTools key %q is production_hidden", toolName)
		}
		if len(suggestions) == 0 {
			t.Errorf("overBudgetSuggestedTools[%q] is empty", toolName)
		}
		for _, suggested := range suggestions {
			if suggested == toolName {
				t.Errorf("overBudgetSuggestedTools[%q] recommends itself", toolName)
			}
			if _, ok := registry.Definition(suggested); !ok {
				t.Errorf("overBudgetSuggestedTools[%q] suggests unregistered tool %q", toolName, suggested)
			}
			if hidden[suggested] {
				t.Errorf("overBudgetSuggestedTools[%q] suggests production_hidden tool %q", toolName, suggested)
			}
		}
	}
}

// TestOverBudgetRecoveryHintForDossierTools proves non-list composite tools
// never recommend nonexistent parameters (limit, detail=summary) and instead
// attach structured recovery_hint objects naming real narrower tools and actual
// schema knobs.
func TestOverBudgetRecoveryHintForDossierTools(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool           string
		wantSuggested  []string
		wantInGuidance []string
		forbidGuidance []string
		wantActions    []string
	}{
		{
			tool:           "get_repo_story",
			wantSuggested:  []string{"get_repo_working_context", "get_repo_summary", "get_repository_stats", "trace_repo_to_infrastructure", "find_infra_resources"},
			wantInGuidance: []string{"evidence_detail=handles", "get_repo_working_context", "get_repo_summary", "get_repository_stats"},
			forbidGuidance: []string{"lower limit", "detail=summary", "token_budget"},
			wantActions:    []string{"use_evidence_detail_handles", "use_narrower_tools"},
		},
		{
			tool:           "get_repo_context",
			wantSuggested:  []string{"get_repo_working_context", "get_repo_summary", "get_repository_stats", "trace_repo_to_infrastructure", "find_infra_resources"},
			wantInGuidance: []string{"evidence_detail=handles", "get_repo_working_context", "get_repo_summary", "get_repository_stats"},
			forbidGuidance: []string{"lower limit", "detail=summary", "token_budget"},
			wantActions:    []string{"use_evidence_detail_handles", "use_narrower_tools"},
		},
		{
			tool:           "get_service_story",
			wantSuggested:  []string{"get_service_context", "find_infra_resources", "list_kubernetes_resources"},
			wantInGuidance: []string{"downstream_read_limit", "evidence_detail=handles", "get_service_context"},
			forbidGuidance: []string{"lower limit", "detail=summary"},
			wantActions:    []string{"lower_downstream_read_limit", "use_evidence_detail_handles", "use_narrower_tools"},
		},
		{
			tool:           "correlate_cve_end_to_end",
			wantSuggested:  []string{"count_supply_chain_impact_findings", "get_supply_chain_impact_inventory"},
			wantInGuidance: []string{"count_supply_chain_impact_findings", "get_supply_chain_impact_inventory"},
			forbidGuidance: []string{"lower limit", "detail=handles", "token_budget"},
			wantActions:    []string{"use_narrower_tools"},
		},
		{
			tool:           "get_kubernetes_topology",
			wantSuggested:  []string{"count_kubernetes_resources", "list_kubernetes_resources"},
			wantInGuidance: []string{"lower limit", "count_kubernetes_resources", "list_kubernetes_resources"},
			forbidGuidance: []string{"detail=handles"},
			wantActions:    []string{"lower_limit", "use_narrower_tools"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()

			res := overBudgetResult(tc.tool, defaultToolResponseByteBudget+1, defaultToolResponseByteBudget)
			if res.Envelope == nil || res.Envelope.Error == nil {
				t.Fatalf("overBudgetResult(%q) missing error envelope", tc.tool)
			}
			details := res.Envelope.Error.Details
			guidance, ok := details["guidance"].(string)
			if !ok {
				t.Fatalf("details.guidance = %#v, want string", details["guidance"])
			}
			for _, want := range tc.wantInGuidance {
				if !strings.Contains(guidance, want) {
					t.Errorf("guidance = %q, want substring %q", guidance, want)
				}
			}
			for _, forbid := range tc.forbidGuidance {
				if strings.Contains(guidance, forbid) {
					t.Errorf("guidance = %q, must not mention unsupported knob %q", guidance, forbid)
				}
			}

			hint, ok := details["recovery_hint"].(map[string]any)
			if !ok || hint == nil {
				t.Fatalf("details.recovery_hint = %#v, want map[string]any", details["recovery_hint"])
			}
			if hint["tool"] != tc.tool {
				t.Errorf("recovery_hint.tool = %v, want %q", hint["tool"], tc.tool)
			}
			suggested, ok := hint["suggested_tools"].([]string)
			if !ok {
				t.Fatalf("recovery_hint.suggested_tools = %#v, want []string", hint["suggested_tools"])
			}
			for _, wantTool := range tc.wantSuggested {
				if !slices.Contains(suggested, wantTool) {
					t.Errorf("recovery_hint.suggested_tools = %v, want %q", suggested, wantTool)
				}
			}
			actions, ok := hint["actions"].([]string)
			if !ok {
				t.Fatalf("recovery_hint.actions = %#v, want []string", hint["actions"])
			}
			for _, wantAction := range tc.wantActions {
				if !slices.Contains(actions, wantAction) {
					t.Errorf("recovery_hint.actions = %v, want %q", actions, wantAction)
				}
			}

			// Text summary must surface the concrete recovery hint for text-only clients.
			rendered := RenderToolResult(tc.tool, res)
			if len(rendered.Content) == 0 {
				t.Fatalf("RenderToolResult(%q) returned empty content", tc.tool)
			}
			summary := rendered.Content[0].Text
			if !strings.Contains(summary, tc.wantSuggested[0]) {
				t.Errorf("text summary = %q, want narrower tool suggestion %q", summary, tc.wantSuggested[0])
			}
		})
	}
}

// TestOverBudgetRecoveryHintForListAndRawReadCap proves list tools retain
// lower-limit guidance, include rollup suggestions when curated, and propagate
// recovery_hint through raw ErrOverBudget rendering in both Dual and Structured
// shapes.
func TestOverBudgetRecoveryHintForListAndRawReadCap(t *testing.T) {
	t.Parallel()

	err := &readcontract.OverBudgetError{
		Method: "GET",
		Path:   "/api/v0/repositories/repo-1/story",
		Budget: readcontract.DefaultResponseByteBudget,
	}
	for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
		rendered := ToolErrorResultForCall(mode, "get_repo_story", err, nil, DefaultOptions().ResponseByteBudget)
		env, ok := rendered.StructuredContent.(*ResponseEnvelope)
		if !ok || env == nil || env.Error == nil {
			t.Fatalf("shape %s: missing error envelope", mode)
		}
		hint, ok := env.Error.Details["recovery_hint"].(map[string]any)
		if !ok || hint == nil {
			t.Fatalf("shape %s: missing details.recovery_hint", mode)
		}
		suggested, ok := hint["suggested_tools"].([]string)
		if !ok {
			t.Fatalf("shape %s: suggested_tools = %#v, want []string", mode, hint["suggested_tools"])
		}
		if !slices.Contains(suggested, "get_repo_summary") {
			t.Errorf("shape %s: suggested_tools = %v, want get_repo_summary", mode, suggested)
		}
		if strings.Contains(rendered.Content[0].Text, "lower limit") {
			t.Errorf("shape %s: summary = %q, must not suggest nonexistent limit arg", mode, rendered.Content[0].Text)
		}
		if !strings.Contains(rendered.Content[0].Text, "get_repo_summary") {
			t.Errorf("shape %s: summary = %q, want get_repo_summary", mode, rendered.Content[0].Text)
		}
	}

	// List tool with curated rollup keeps lower limit AND recommends rollup.
	listRes := overBudgetResult("list_supply_chain_impact_findings", defaultToolResponseByteBudget+1, defaultToolResponseByteBudget)
	listGuidance, ok := listRes.Envelope.Error.Details["guidance"].(string)
	if !ok {
		t.Fatalf("list guidance = %#v, want string", listRes.Envelope.Error.Details["guidance"])
	}
	if !strings.Contains(listGuidance, "lower limit") {
		t.Errorf("list guidance = %q, want 'lower limit'", listGuidance)
	}
	if !strings.Contains(listGuidance, "count_supply_chain_impact_findings") {
		t.Errorf("list guidance = %q, want rollup tool count_supply_chain_impact_findings", listGuidance)
	}
	listHint, ok := listRes.Envelope.Error.Details["recovery_hint"].(map[string]any)
	if !ok {
		t.Fatalf("list recovery_hint = %#v, want map[string]any", listRes.Envelope.Error.Details["recovery_hint"])
	}
	listSuggested, ok := listHint["suggested_tools"].([]string)
	if !ok {
		t.Fatalf("list suggested_tools = %#v, want []string", listHint["suggested_tools"])
	}
	if !slices.Contains(listSuggested, "count_supply_chain_impact_findings") {
		t.Errorf("list suggested_tools = %v, want count_supply_chain_impact_findings", listSuggested)
	}

	// Unregistered / empty tool names keep generic fallback without panicking or emitting empty tool key.
	emptyRes := overBudgetResult("", defaultToolResponseByteBudget+1, defaultToolResponseByteBudget)
	emptyHint, ok := emptyRes.Envelope.Error.Details["recovery_hint"].(map[string]any)
	if !ok {
		t.Fatalf("empty recovery_hint = %#v, want map[string]any", emptyRes.Envelope.Error.Details["recovery_hint"])
	}
	if _, hasTool := emptyHint["tool"]; hasTool {
		t.Errorf("empty tool recovery_hint must omit tool key, got %#v", emptyHint)
	}
	if g, ok := emptyRes.Envelope.Error.Details["guidance"].(string); !ok || !strings.Contains(g, "lower limit") {
		t.Errorf("empty tool guidance = %q, want generic fallback", g)
	}

	// Tools with source_cache_clipped rows keep the get_entity_content drilldown note.
	clippedRes := overBudgetResult("search_entity_content", defaultToolResponseByteBudget+1, defaultToolResponseByteBudget)
	if g, ok := clippedRes.Envelope.Error.Details["guidance"].(string); !ok || !strings.Contains(g, "get_entity_content") {
		t.Errorf("search_entity_content guidance = %q, want get_entity_content note", g)
	}
}

// TestEcosystemDependencyGraphOverBudgetFailsClosedWithToolSpecificHint proves
// get_ecosystem_dependency_graph uses opaque keyset pagination (never trimming
// rows or fabricating next_cursor) and emits a tool-specific recovery_hint
// recommending include_summaries: false, include_edges: false, match: [...],
// and limit/cursor pagination across both post-read and raw read-cap paths.
func TestEcosystemDependencyGraphOverBudgetFailsClosedWithToolSpecificHint(t *testing.T) {
	t.Parallel()

	const tool = "get_ecosystem_dependency_graph"

	rows := make([]any, 0, 6)
	for i := range 6 {
		rows = append(rows, map[string]any{
			"id":           fmt.Sprintf("repo-%02d", i),
			"name":         fmt.Sprintf("service-%02d", i),
			"repo_slug":    fmt.Sprintf("acme/service-%02d", i),
			"dependencies": []any{"shared-lib"},
			"edges": []any{
				map[string]any{"target": "shared-lib", "verb": "USES_MODULE", "pad": strings.Repeat("e", 1500)},
			},
		})
	}
	data := map[string]any{
		"org":          "acme",
		"scope":        "all",
		"total_count":  float64(508),
		"total_repos":  float64(508),
		"has_more":     true,
		"truncated":    true,
		"next_cursor":  "eyJuYW1lIjoic2VydmljZS0wNSIsImlkIjoicmVwby0wNSJ9",
		"repositories": rows,
	}
	env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
	full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

	replaced := applyResponseBudget(full, tool, 4000, nil)
	if !replaced.IsError || !isOverBudget(replaced) {
		t.Fatalf("over-budget %s = %+v, want fail-closed mcp_response_over_budget (never fabricate opaque next_cursor)", tool, replaced.Envelope)
	}

	assertEcosystemOverBudgetHint := func(t *testing.T, label string, errEnv *ErrorEnvelope, renderedText string) {
		t.Helper()
		if errEnv == nil || errEnv.Details == nil {
			t.Fatalf("%s: missing error details", label)
		}
		guidance, ok := errEnv.Details["guidance"].(string)
		if !ok {
			t.Fatalf("%s: details.guidance = %#v, want string", label, errEnv.Details["guidance"])
		}
		hint, ok := errEnv.Details["recovery_hint"].(map[string]any)
		if !ok || hint == nil {
			t.Fatalf("%s: details.recovery_hint = %#v, want map[string]any", label, errEnv.Details["recovery_hint"])
		}
		if hint["tool"] != tool {
			t.Errorf("%s: recovery_hint.tool = %v, want %q", label, hint["tool"], tool)
		}
		summary, ok := hint["summary"].(string)
		if !ok || summary == "" {
			t.Fatalf("%s: recovery_hint.summary = %#v, want non-empty string", label, hint["summary"])
		}
		for _, wantSubstr := range []string{
			"include_summaries: false",
			"include_edges: false",
			"match",
			"limit",
			"cursor",
		} {
			if !strings.Contains(guidance, wantSubstr) {
				t.Errorf("%s: guidance = %q, want substring %q", label, guidance, wantSubstr)
			}
			if !strings.Contains(summary, wantSubstr) {
				t.Errorf("%s: recovery_hint.summary = %q, want substring %q", label, summary, wantSubstr)
			}
			if !strings.Contains(renderedText, wantSubstr) {
				t.Errorf("%s: rendered text = %q, want substring %q", label, renderedText, wantSubstr)
			}
		}
		actions, ok := hint["actions"].([]string)
		if !ok || len(actions) < 4 {
			t.Fatalf("%s: recovery_hint.actions = %#v, want >= 4 concrete actions", label, hint["actions"])
		}
		if slices.Equal(actions, []string{"narrow_scope_or_filters"}) {
			t.Errorf("%s: recovery_hint.actions = %v, must not be generic narrow_scope_or_filters only", label, actions)
		}
		for _, wantAction := range []string{
			"lower_limit_and_paginate_cursor",
			"disable_include_edges",
			"disable_include_summaries",
			"filter_with_match",
		} {
			if !slices.Contains(actions, wantAction) {
				t.Errorf("%s: recovery_hint.actions = %v, want action %q", label, actions, wantAction)
			}
		}
		recArgs, ok := hint["recommended_arguments"].(map[string]any)
		if !ok || recArgs == nil {
			t.Fatalf("%s: recovery_hint.recommended_arguments = %#v, want map[string]any", label, hint["recommended_arguments"])
		}
		wantRecArgs := map[string]any{
			"include_edges":     false,
			"include_summaries": false,
			"limit":             100,
		}
		if !reflect.DeepEqual(recArgs, wantRecArgs) {
			t.Errorf("%s: recovery_hint.recommended_arguments = %#v, want %#v", label, recArgs, wantRecArgs)
		}
		if _, hasNoOpMatch := recArgs["match"]; hasNoOpMatch {
			t.Errorf("%s: recovery_hint.recommended_arguments must not contain no-op match entry, got %#v", label, recArgs["match"])
		}
	}

	renderedPostRead := RenderToolResult(tool, replaced)
	if len(renderedPostRead.Content) == 0 {
		t.Fatal("RenderToolResult returned empty content")
	}
	assertEcosystemOverBudgetHint(t, "post_read_budget", replaced.Envelope.Error, renderedPostRead.Content[0].Text)

	rawErr := &readcontract.OverBudgetError{
		Method: "GET",
		Path:   "/api/v0/ecosystem/dependency-graph",
		Budget: readcontract.DefaultResponseByteBudget,
	}
	for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
		renderedRaw := ToolErrorResultForCall(mode, tool, rawErr, nil, DefaultOptions().ResponseByteBudget)
		rawEnv, ok := renderedRaw.StructuredContent.(*ResponseEnvelope)
		if !ok || rawEnv == nil || rawEnv.Error == nil {
			t.Fatalf("raw ErrOverBudget (%s): missing error envelope", mode)
		}
		assertEcosystemOverBudgetHint(t, "raw_err_"+string(mode), rawEnv.Error, renderedRaw.Content[0].Text)
	}
}

// TestOverBudgetRecoveryHandlesDefaultForWorkloadAndTrace proves
// get_workload_context always defaults to handles, and trace_deployment_chain
// defaults to handles only when sections is absent/empty (matching
// impacttools.Route).
func TestOverBudgetRecoveryHandlesDefaultForWorkloadAndTrace(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		tool       string
		args       map[string]any
		wantHandle bool
	}{
		{"workload_omitted_defaults_handles", "get_workload_context", map[string]any{"workload_id": "w1"}, true},
		{"workload_explicit_full", "get_workload_context", map[string]any{"workload_id": "w1", "evidence_detail": "full"}, false},
		{"trace_no_sections_defaults_handles", "trace_deployment_chain", map[string]any{"service_name": "api"}, true},
		{"trace_nil_sections_defaults_handles", "trace_deployment_chain", map[string]any{"service_name": "api", "sections": nil}, true},
		{"trace_empty_any_sections_defaults_handles", "trace_deployment_chain", map[string]any{"service_name": "api", "sections": []any{}}, true},
		{"trace_empty_str_sections_defaults_handles", "trace_deployment_chain", map[string]any{"service_name": "api", "sections": []string{}}, true},
		{"trace_named_any_sections_defaults_full", "trace_deployment_chain", map[string]any{"service_name": "api", "sections": []any{"deployments"}}, false},
		{"trace_named_str_sections_defaults_full", "trace_deployment_chain", map[string]any{"service_name": "api", "sections": []string{"deployments"}}, false},
		{"trace_named_sections_explicit_handles", "trace_deployment_chain", map[string]any{"service_name": "api", "sections": []any{"deployments"}, "evidence_detail": "handles"}, true},
		{"trace_no_sections_explicit_full", "trace_deployment_chain", map[string]any{"service_name": "api", "evidence_detail": "full"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			guidance, hint := overBudgetRecoveryWithArgs(tc.tool, tc.args)
			actions, ok := hint["actions"].([]string)
			if !ok {
				t.Fatalf("recovery_hint.actions = %#v, want []string", hint["actions"])
			}
			if tc.wantHandle {
				if strings.Contains(guidance, "use evidence_detail=handles") {
					t.Errorf("guidance = %q, must not advise evidence_detail=handles when already active", guidance)
				}
				if !slices.Contains(actions, "already_using_evidence_detail_handles") || slices.Contains(actions, "use_evidence_detail_handles") {
					t.Errorf("actions = %v, want already_using_evidence_detail_handles without use_evidence_detail_handles", actions)
				}
				return
			}
			if !strings.Contains(guidance, "use evidence_detail=handles") {
				t.Errorf("guidance = %q, want use evidence_detail=handles", guidance)
			}
			if !slices.Contains(actions, "use_evidence_detail_handles") {
				t.Errorf("actions = %v, want use_evidence_detail_handles", actions)
			}
		})
	}
}
