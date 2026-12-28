// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func makeHandleRows(prefix string, count, padLen int) []any {
	rows := make([]any, 0, count)
	for i := range count {
		rows = append(rows, map[string]any{
			"handle_id": fmt.Sprintf("%s:%04d", prefix, i),
			"kind":      prefix,
			"summary":   fmt.Sprintf("%s item %d %s", prefix, i, strings.Repeat("x", padLen)),
		})
	}
	return rows
}

func assertValidDossierTrim(t *testing.T, toolName string, res *Result, budget int, mode resultshape.Mode) map[string]any {
	t.Helper()

	if res == nil {
		t.Fatalf("%s (%s): result is nil", toolName, mode)
	}
	if res.IsError {
		t.Fatalf("%s (%s): expected trimmed dossier success, got error: %+v", toolName, mode, res.Envelope)
	}
	if res.Envelope == nil {
		t.Fatalf("%s (%s): envelope is nil", toolName, mode)
	}
	rendered := RenderToolResult(toolName, res)
	wire, err := json.Marshal(rendered)
	if err != nil {
		t.Fatalf("%s (%s): marshal rendered result: %v", toolName, mode, err)
	}
	if len(wire) > budget {
		t.Fatalf("%s (%s): rendered bytes = %d, exceeds budget %d", toolName, mode, len(wire), budget)
	}
	data := mustMap(t, res.Envelope.Data, toolName+" data")
	if data["truncated"] != true {
		t.Errorf("%s (%s): data.truncated = %v, want true", toolName, mode, data["truncated"])
	}
	trimmedMeta := mustMap(t, data["budget_trimmed"], toolName+" data.budget_trimmed")
	if trimmedMeta["reason"] != budgetPageReason {
		t.Errorf("%s (%s): budget_trimmed.reason = %v, want %q", toolName, mode, trimmedMeta["reason"], budgetPageReason)
	}
	if intVal(trimmedMeta, "budget_bytes") != budget {
		t.Errorf("%s (%s): budget_trimmed.budget_bytes = %v, want %d", toolName, mode, trimmedMeta["budget_bytes"], budget)
	}
	sections := mustSlice(t, trimmedMeta["sections"], toolName+" budget_trimmed.sections")
	if len(sections) == 0 {
		t.Fatalf("%s (%s): budget_trimmed.sections is empty, want at least one trimmed section", toolName, mode)
	}
	for _, rawSec := range sections {
		sec := mustMap(t, rawSec, "trimmed section")
		avail := intVal(sec, "available")
		ret := intVal(sec, "returned")
		omit := intVal(sec, "omitted")
		if avail <= 0 || ret < 0 || ret >= avail || omit != avail-ret {
			t.Errorf("%s (%s): invalid trimmed section stats %+v", toolName, mode, sec)
		}
	}
	if res.Envelope.Truth == nil {
		t.Fatalf("%s (%s): envelope.Truth is nil", toolName, mode)
	}
	if !res.Envelope.Truth.Truncated {
		t.Errorf("%s (%s): truth.truncated = false, want true", toolName, mode)
	}
	if len(res.Envelope.Truth.Omissions) < len(sections) {
		t.Errorf("%s (%s): truth.omissions count = %d, want at least %d", toolName, mode, len(res.Envelope.Truth.Omissions), len(sections))
	}
	return data
}

func TestDossierTrimEligibleToolsExistInRegistry(t *testing.T) {
	t.Parallel()

	for toolName := range dossierTrimEligibleTools {
		if _, ok := registry.Definition(toolName); !ok {
			t.Errorf("dossierTrimEligibleTools contains unregistered tool %q", toolName)
		}
	}
	for _, forbidden := range []string{
		"get_ecosystem_dependency_graph",
		"list_supply_chain_impact_findings",
		"list_security_alert_reconciliations",
		"list_security_findings",
		"search_file_content",
		"search_entity_content",
		"find_code",
		"get_repo_summary",
	} {
		if dossierTrimEligibleTools[forbidden] {
			t.Errorf("dossierTrimEligibleTools must not include fail-closed/list tool %q", forbidden)
		}
	}
}

func TestBudgetDossierTrimsRepoStoryHandles(t *testing.T) {
	t.Parallel()

	for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			origArtifacts := makeHandleRows("artifact", 80, 700)
			origEvidence := makeHandleRows("evidence", 60, 700)
			origWorkloads := makeHandleRows("workload", 3, 80)
			origData := map[string]any{
				"service_identity": map[string]any{
					"service_name": "payments-repo",
					"repo_id":      "repo:payments",
				},
				"evidence_detail":      "handles",
				"deployment_artifacts": origArtifacts,
				"evidence_handles":     origEvidence,
				"workloads":            origWorkloads,
				"limitations":          []any{"runtime metrics unavailable"},
			}
			env := &ResponseEnvelope{Data: origData, Truth: freshTruth()}
			full := &Result{
				Value:       env,
				Envelope:    env,
				Shape:       mode,
				callShaping: callShaping{Args: map[string]any{"repo_id": "repo:payments", "evidence_detail": "handles"}},
			}

			got := applyResponseBudget(full, "get_repo_story", defaultToolResponseByteBudget, nil)
			data := assertValidDossierTrim(t, "get_repo_story", got, defaultToolResponseByteBudget, mode)

			// Scalar identity, small slices, and truth-preserving limitations stay intact.
			identity := mustMap(t, data["service_identity"], "service_identity")
			if identity["repo_id"] != "repo:payments" {
				t.Errorf("service_identity.repo_id = %v, want repo:payments", identity["repo_id"])
			}
			workloads := mustSlice(t, data["workloads"], "workloads")
			if len(workloads) != 3 {
				t.Errorf("small workloads slice trimmed to %d, want 3 preserved", len(workloads))
			}
			limitations := mustSlice(t, data["limitations"], "limitations")
			if len(limitations) != 1 || limitations[0] != "runtime metrics unavailable" {
				t.Errorf("limitations = %v, want preserved verbatim", limitations)
			}
			// Copy-on-write: caller's original slices untouched.
			if len(mustSlice(t, origData["deployment_artifacts"], "orig deployment_artifacts")) != 80 {
				t.Errorf("original deployment_artifacts mutated")
			}
		})
	}
}

func TestBudgetDossierTrimsServiceStoryHandles(t *testing.T) {
	t.Parallel()

	for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			endpoints := makeHandleRows("endpoint", 75, 700)
			consumers := makeHandleRows("consumer", 65, 700)
			origAPISurface := map[string]any{
				"endpoint_count": float64(75),
				"endpoints":      endpoints,
			}
			origData := map[string]any{
				"service_identity": map[string]any{
					"service_id":   "service:billing",
					"service_name": "billing-api",
				},
				"evidence_detail": "handles",
				"api_surface":     origAPISurface,
				"downstream": map[string]any{
					"consumers": consumers,
				},
				"result_limits": map[string]any{
					"upstream_count":   float64(2),
					"downstream_count": float64(65),
				},
			}
			env := &ResponseEnvelope{Data: origData, Truth: freshTruth()}
			full := &Result{
				Value:       env,
				Envelope:    env,
				Shape:       mode,
				callShaping: callShaping{Args: map[string]any{"service_id": "service:billing", "evidence_detail": "handles"}},
			}

			got := applyResponseBudget(full, "get_service_story", defaultToolResponseByteBudget, nil)
			data := assertValidDossierTrim(t, "get_service_story", got, defaultToolResponseByteBudget, mode)

			apiSurface := mustMap(t, data["api_surface"], "api_surface")
			trimmedEndpoints := mustSlice(t, apiSurface["endpoints"], "api_surface.endpoints")
			if len(trimmedEndpoints) >= 75 {
				t.Errorf("api_surface.endpoints len = %d, want < 75", len(trimmedEndpoints))
			}
			// Copy-on-write: original nested map untouched.
			if len(mustSlice(t, origAPISurface["endpoints"], "orig api_surface.endpoints")) != 75 {
				t.Errorf("original api_surface.endpoints mutated")
			}
		})
	}
}

func TestBudgetDossierTrimsInvestigateDeadCode(t *testing.T) {
	t.Parallel()

	for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			active := makeHandleRows("dead-active", 80, 700)
			ambiguous := makeHandleRows("dead-ambiguous", 50, 700)
			blockers := makeHandleRows("blocker", 4, 80)
			origData := map[string]any{
				"repo_id": "repo:monolith",
				"candidate_buckets": map[string]any{
					"active":    active,
					"ambiguous": ambiguous,
				},
				"exactness_blockers": blockers,
				"coverage": map[string]any{
					"language": "go",
					"maturity": "exact",
				},
			}
			env := &ResponseEnvelope{Data: origData, Truth: freshTruth()}
			full := &Result{
				Value:       env,
				Envelope:    env,
				Shape:       mode,
				callShaping: callShaping{Args: map[string]any{"repo_id": "repo:monolith", "limit": float64(100)}},
			}

			got := applyResponseBudget(full, "investigate_dead_code", defaultToolResponseByteBudget, nil)
			data := assertValidDossierTrim(t, "investigate_dead_code", got, defaultToolResponseByteBudget, mode)

			buckets := mustMap(t, data["candidate_buckets"], "candidate_buckets")
			keptActive := mustSlice(t, buckets["active"], "candidate_buckets.active")
			if len(keptActive) == 0 || len(keptActive) >= 80 {
				t.Errorf("candidate_buckets.active len = %d, want proper non-empty trimmed prefix of 80", len(keptActive))
			}
			// Small exactness_blockers slice preserved.
			keptBlockers := mustSlice(t, data["exactness_blockers"], "exactness_blockers")
			if len(keptBlockers) != 4 {
				t.Errorf("exactness_blockers len = %d, want 4 preserved", len(keptBlockers))
			}
		})
	}
}

func TestBudgetDossierNonTrimmableAndTinyBudgetFailClosed(t *testing.T) {
	t.Parallel()

	t.Run("tiny_budget_fails_closed_with_over_budget", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"service_identity": map[string]any{
				"service_name": "payments-repo",
				"repo_id":      "repo:payments",
			},
			"evidence_handles": makeHandleRows("ev", 20, 400),
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "get_repo_story", 128, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("tiny budget result = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("non_trimmable_giant_scalar_fails_closed_with_over_budget", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"service_identity": map[string]any{
				"service_name": "payments-repo",
				"giant_blob":   strings.Repeat("z", defaultToolResponseByteBudget+2048),
			},
			"evidence_handles": makeHandleRows("ev", 10, 200),
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "get_service_story", defaultToolResponseByteBudget, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("non-trimmable scalar result = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})

	t.Run("single_oversized_row_leaving_zero_kept_rows_fails_closed", func(t *testing.T) {
		t.Parallel()
		data := map[string]any{
			"service_identity": map[string]any{"service_name": "payments-repo"},
			"evidence_handles": makeHandleRows("ev", 1, defaultToolResponseByteBudget+1024),
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		full := &Result{Value: env, Envelope: env, Shape: resultshape.Structured}

		replaced := applyResponseBudget(full, "get_repo_story", defaultToolResponseByteBudget, nil)
		if !replaced.IsError || !isOverBudget(replaced) {
			t.Fatalf("single oversized row result = %+v, want mcp_response_over_budget", replaced.Envelope)
		}
	})
}

func TestBudgetDossierPreservesOffsetPagingForInvestigateDeadCode(t *testing.T) {
	t.Parallel()

	candidates := makeHandleRows("cand", 10, 1500)
	data := map[string]any{
		"candidates": candidates,
		"count":      float64(len(candidates)),
		"offset":     float64(0),
		"limit":      float64(10),
		"truncated":  false,
	}
	env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
	full := &Result{
		Value:       env,
		Envelope:    env,
		Shape:       resultshape.Structured,
		callShaping: callShaping{Args: map[string]any{"repo_id": "repo:monolith", "limit": float64(10)}},
	}

	paged := applyResponseBudget(full, "investigate_dead_code", 6000, nil)
	if paged.IsError {
		t.Fatalf("expected offset budget page, got error: %+v", paged.Envelope)
	}
	page := mustMap(t, paged.Envelope.Data, "data")
	if _, hasBudgetPage := page["budget_page"]; !hasBudgetPage {
		t.Errorf("single-collection offset investigate_dead_code should use exact budget_page, got keys %v", page)
	}
	if _, hasNextOffset := page["next_offset"]; !hasNextOffset {
		t.Errorf("single-collection offset investigate_dead_code should emit next_offset")
	}
}

func TestBudgetDossierTrimIsDeterministic(t *testing.T) {
	t.Parallel()

	build := func() *Result {
		data := map[string]any{
			"service_identity": map[string]any{"service_name": "det-repo"},
			"section_a":        makeHandleRows("a", 50, 700),
			"section_b":        makeHandleRows("b", 50, 700),
		}
		env := &ResponseEnvelope{Data: data, Truth: freshTruth()}
		return &Result{Value: env, Envelope: env, Shape: resultshape.Structured}
	}

	first := RenderToolResult("get_repo_story", applyResponseBudget(build(), "get_repo_story", defaultToolResponseByteBudget, nil))
	second := RenderToolResult("get_repo_story", applyResponseBudget(build(), "get_repo_story", defaultToolResponseByteBudget, nil))

	raw1, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal first: %v", err)
	}
	raw2, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("marshal second: %v", err)
	}
	if string(raw1) != string(raw2) {
		t.Errorf("dossier budget trim is non-deterministic")
	}
}
