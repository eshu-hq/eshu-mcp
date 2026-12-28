// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"strings"
	"testing"
)

// Required-argument wire shape (eshu-hq/eshu-mcp#61), dispatch side: the
// direct tools/call path has no schema gate, so a call that omits an
// argument the route cannot build without is refused here with a named
// error before any core call. This table pins the exact refusal for every
// such tool, including the anyOf-selector tools whose schemas deliberately
// stay open (get_repo_summary, the service trio, investigate_service): for
// those the refusal text IS the edge contract.

// TestResolveRouteRefusesMissingSelector proves each route-level refusal
// names the missing selector and never reaches core.
func TestResolveRouteRefusesMissingSelector(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"check_documentation_evidence_packet_freshness": "packet_id is required",
		"get_collector_extraction_readiness":            "family is required",
		"get_component_extension_diagnostics":           "component_id is required",
		"get_documentation_evidence_packet":             "finding_id is required",
		"get_entity_context":                            "entity_id is required",
		"get_fact_schema_version":                       "fact_kind is required",
		"get_incident_context":                          "provider_incident_id is required",
		"get_repo_context":                              "repo_id is required",
		"get_repo_story":                                "repo_id is required",
		"get_repo_summary":                              "repo_id or repo_name is required",
		"get_repository_coverage":                       "repo_id is required",
		"get_repository_freshness":                      "repo_id is required",
		"get_service_context":                           "get_service_context requires workload_id",
		"get_service_intelligence_report":               "get_service_intelligence_report requires service_id, workload_id, or service_name",
		"get_service_story":                             "get_service_story requires service_id, workload_id, or service_name",
		"list_service_api_endpoints":                    "list_service_api_endpoints requires service_id, workload_id, or service_name",
		"list_service_downstream_consumers":             "list_service_downstream_consumers requires service_id, workload_id, or service_name",
		"get_workload_context":                          "workload_id is required",
		"get_workload_story":                            "workload_id is required",
		"investigate_service":                           "investigate_service requires service_id or service_name",
		"list_changed_since_poisoned_links":             "limit is required",
		"list_dead_letter_work_items":                   "limit is required",
		"list_reducer_input_invalid_facts":              "scope_id is required",
		"list_repository_files":                         "repo_id is required",
	}
	if len(cases) != 24 {
		t.Fatalf("refusal table has %d tools, want the 24 honest-error refusals", len(cases))
	}
	for tool, want := range cases {
		route, err := ResolveRoute(tool, map[string]any{})
		if err == nil {
			t.Errorf("ResolveRoute(%s, {}) = %+v, want the %q refusal", tool, route, want)
			continue
		}
		if err.Error() != want {
			t.Errorf("ResolveRoute(%s, {}) error = %q, want %q", tool, err.Error(), want)
		}
	}
}

// TestResolveRouteRefusesConflictingRepositorySelectors proves the repo
// filter aliases refuse conflicting values (eshu-hq/eshu-mcp#75) and accept
// identical ones, at the dispatch level where the refusal surfaces.
func TestResolveRouteRefusesConflictingRepositorySelectors(t *testing.T) {
	t.Parallel()

	_, err := ResolveRoute("get_service_story", map[string]any{
		"service_id":    "service:pay",
		"repo":          "r1",
		"repository_id": "r2",
	})
	if err == nil || !strings.Contains(err.Error(), "conflicting repository selectors repo and repository_id") {
		t.Errorf("ResolveRoute(conflicting repo aliases) error = %v, want the conflict refusal", err)
	}

	route, err := ResolveRoute("get_service_story", map[string]any{
		"service_id": "service:pay",
		"repo":       "r1",
		"repo_id":    "r1",
	})
	if err != nil {
		t.Fatalf("ResolveRoute(identical repo aliases) error = %v, want nil", err)
	}
	if route.Query["repo"] != "r1" {
		t.Fatalf("ResolveRoute(identical repo aliases) query = %v, want repo=r1", route.Query)
	}
}

// TestResolveCallChainRequiresTarget proves the conditional selector: a
// call_chain analysis without a start->end target or start/end entity ids
// is refused with the format error instead of reaching the handler with
// empty selectors.
func TestResolveCallChainRequiresTarget(t *testing.T) {
	t.Parallel()

	_, err := ResolveRoute("analyze_code_relationships",
		map[string]any{"query_type": "call_chain"})
	if err == nil || !strings.Contains(err.Error(), "call_chain target must use start->end format") {
		t.Fatalf("ResolveRoute(call_chain, no target) error = %v, want the target-format refusal", err)
	}
	route, err := ResolveRoute("analyze_code_relationships",
		map[string]any{"query_type": "call_chain", "target": "a->b"})
	if err != nil {
		t.Fatalf("ResolveRoute(call_chain, a->b) error = %v, want a route", err)
	}
	if route == nil || route.Path != "/api/v0/code/call-chain" {
		t.Fatalf("ResolveRoute(call_chain, a->b) = %+v, want the call-chain route", route)
	}
}

// TestDispatchAnchor400Passthrough proves the edge contract for anchor-group
// tools: with no selector the dispatcher forwards the request to core (rather
// than refusing pre-dispatch with mcp_router_invalid_arguments) and wraps
// core's non-canonical HTTP 400 validation body in the canonical
// {data, truth, error} envelope preserving the core anchor text.
func TestDispatchAnchor400Passthrough(t *testing.T) {
	t.Parallel()

	stub := &stubCore{t: t, status: 400, body: `{"error":"Bad Request","detail":"scope_id, cluster_id, workload_object_id, namespace, image_ref, or source_digest is required"}`}
	res, err := dispatchAgainstStub(t, stub, "list_kubernetes_correlations", map[string]any{}, "", DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch() error = %v, want wrapped {data, truth, error} Result", err)
	}
	if stub.seenPath == "" {
		t.Fatal("core never saw the forwarded anchor-group request")
	}
	if res == nil || !res.IsError || res.Envelope == nil || res.Envelope.Error == nil {
		t.Fatalf("Dispatch() result = %+v, want IsError=true canonical error envelope", res)
	}
	if res.Envelope.Error.Code != "invalid_argument" {
		t.Errorf("error.code = %q, want invalid_argument", res.Envelope.Error.Code)
	}
	if !strings.Contains(res.Envelope.Error.Message, "source_digest is required") {
		t.Errorf("error.message = %q, want the core anchor text", res.Envelope.Error.Message)
	}
}
