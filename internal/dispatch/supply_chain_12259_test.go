// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// TestSupplyChain12259ResolveRoutes proves every eshu-hq/eshu#12259 tool is
// wired through selectRoute to its upstream route with its filters forwarded
// under the upstream wire keys.
func TestSupplyChain12259ResolveRoutes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			tool:     "list_container_images",
			args:     map[string]any{"digest": "sha256:abc", "repository_id": "oci-registry://r/team/api", "tag": "1.2.3", "limit": 10, "offset": 20},
			wantPath: "/api/v0/images",
			wantQuery: map[string]string{
				"digest": "sha256:abc", "limit": "10", "offset": "20",
				"repository_id": "oci-registry://r/team/api", "tag": "1.2.3",
			},
		},
		{
			tool:      "list_package_dependency_chains",
			args:      map[string]any{"repository_id": "repository:r_1", "after_correlation_id": "c-9", "limit": 5},
			wantPath:  "/api/v0/package-registry/dependency-chains",
			wantQuery: map[string]string{"after_correlation_id": "c-9", "limit": "5", "repository_id": "repository:r_1"},
		},
		{
			tool:     "list_dependencies",
			args:     map[string]any{"direction": "reverse", "package": "lodash", "ecosystem": "npm", "after_name": "a", "after_edge": "e1"},
			wantPath: "/api/v0/dependencies",
			wantQuery: map[string]string{
				"after_edge": "e1", "after_name": "a", "direction": "reverse",
				"ecosystem": "npm", "limit": "50", "package": "lodash",
			},
		},
		{
			tool:     "list_repository_manifest_dependencies",
			args:     map[string]any{"repository_id": "repository:r_1", "include_dev_dependencies": false, "after_observed_at": "2026-12-01T00:00:00Z", "after_fact_id": "f1"},
			wantPath: "/api/v0/repository/manifest-dependencies",
			wantQuery: map[string]string{
				"after_fact_id": "f1", "after_observed_at": "2026-12-01T00:00:00Z",
				"include_dev_dependencies": "false", "limit": "50", "repository_id": "repository:r_1",
			},
		},
		{
			tool:     "list_advisories",
			args:     map[string]any{"severity": "HIGH", "kev": false, "after_cvss": 7.5, "after_advisory_key": "k"},
			wantPath: "/api/v0/supply-chain/advisories",
			wantQuery: map[string]string{
				"after_advisory_key": "k", "after_cvss": "7.5", "ecosystem": "",
				"kev": "false", "limit": "50", "q": "", "severity": "HIGH",
			},
		},
		{
			tool:     "get_vulnerability_detail",
			args:     map[string]any{"advisory_id": "CVE-2026-1234"},
			wantPath: "/api/v0/supply-chain/vulnerabilities/CVE-2026-1234",
		},
		{
			tool:     "list_sbom_components",
			args:     map[string]any{"purl": "pkg:npm/lodash@4.17.21", "license": "MIT"},
			wantPath: "/api/v0/supply-chain/sbom-components",
			wantQuery: map[string]string{
				"cursor": "", "ecosystem": "", "license": "MIT", "limit": "50", "package_name": "",
				"purl": "pkg:npm/lodash@4.17.21", "repository_id": "", "scope_id": "",
				"subject_digest": "", "version": "", "workload_id": "",
			},
		},
		{
			tool:     "list_code_scanning_alerts",
			args:     map[string]any{"repository_id": "repository:r_1", "state": "open"},
			wantPath: "/api/v0/supply-chain/code-scanning/alerts",
			wantQuery: map[string]string{
				"cursor": "", "limit": "50", "provider": "", "repository_id": "repository:r_1",
				"rule_id": "", "scope_id": "", "severity": "", "state": "open",
			},
		},
		{
			tool:     "list_secret_scanning_alerts",
			args:     map[string]any{"validity": "active"},
			wantPath: "/api/v0/supply-chain/secret-scanning/alerts",
			wantQuery: map[string]string{
				"cursor": "", "limit": "50", "provider": "", "repository_id": "", "resolution": "",
				"scope_id": "", "secret_type": "", "state": "", "validity": "active",
			},
		},
		{
			tool:     "list_ci_cd_runs",
			args:     map[string]any{"workflow_name": "ci", "branch": "main", "status": "completed"},
			wantPath: "/api/v0/ci-cd/runs",
			wantQuery: map[string]string{
				"branch": "main", "commit_sha": "", "cursor": "", "environment": "", "limit": "50",
				"provider": "", "repository_id": "", "scope_id": "", "status": "completed", "workflow_name": "ci",
			},
		},
		{
			tool:     "list_ci_cd_deployments",
			args:     map[string]any{"environment": "prod", "limit": 3},
			wantPath: "/api/v0/ci-cd/deployments",
			wantQuery: map[string]string{
				"branch": "", "commit_sha": "", "cursor": "", "environment": "prod", "limit": "3",
				"provider": "", "repository_id": "", "scope_id": "", "status": "",
			},
		},
	}
	for _, tc := range cases {
		route, err := ResolveRoute(tc.tool, tc.args)
		if err != nil {
			t.Fatalf("ResolveRoute(%s) error = %v", tc.tool, err)
		}
		if route.Method != "GET" || route.Path != tc.wantPath {
			t.Fatalf("ResolveRoute(%s) = %s %s, want GET %s", tc.tool, route.Method, route.Path, tc.wantPath)
		}
		if len(route.Query) != len(tc.wantQuery) {
			t.Fatalf("ResolveRoute(%s) query = %v, want %v", tc.tool, route.Query, tc.wantQuery)
		}
		for key, want := range tc.wantQuery {
			if got := route.Query[key]; got != want {
				t.Errorf("ResolveRoute(%s) query[%q] = %q, want %q", tc.tool, key, got, want)
			}
		}
	}
}

// TestListAdvisoriesRejectsNonBooleanKEVThroughDispatch mirrors upstream
// TestListAdvisoriesRejectsNonBooleanKEVThroughMCPDispatch: a string kev is a
// route refusal and core is never called.
func TestListAdvisoriesRejectsNonBooleanKEVThroughDispatch(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	_, err := Dispatch(context.Background(), testClient(t, srv.URL), "list_advisories", map[string]any{"kev": "true"}, "Bearer k", slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultOptions())
	if err == nil || !strings.Contains(err.Error(), "kev must be a boolean") {
		t.Fatalf("Dispatch(list_advisories, kev=\"true\") err = %v, want kev must be a boolean", err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("core called %d time(s); a non-boolean kev must be refused before the HTTP call", got)
	}
}

// TestServiceStoryDispatchPreservesSupplyChainPosture proves the satellite
// passes the eshu#12259 supply_chain_posture section of get_service_story
// through untouched, with the secret-scanning block metadata-only, and that
// the text summary does not echo posture content.
func TestServiceStoryDispatchPreservesSupplyChainPosture(t *testing.T) {
	t.Parallel()

	posture := map[string]any{
		"status":     "present",
		"dependabot": map[string]any{"total": 3, "open": 2, "by_severity": map[string]any{"high": 2, "medium": 1}},
		"code_scanning_alerts": map[string]any{
			"total": 2, "open": 1, "by_severity": map[string]any{"high": 1}, "top_rules": []any{"go/sqli"}, "truncated": false,
		},
		"secret_scanning_alerts": map[string]any{
			"metadata_only": true, "total": 1, "open": 1,
			"by_validity": map[string]any{"active": 1}, "by_secret_type": map[string]any{"aws_access_key_id": 1},
		},
		"cve_impact": map[string]any{
			"total_findings": 4, "affected_findings": 3, "kev_findings": 1, "reachable_findings": 2,
			"by_severity": map[string]any{"critical": 1, "high": 3},
		},
		"package_summary": map[string]any{"total_components": 12, "by_ecosystem": map[string]any{"npm": 12}, "truncated": true},
	}
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"service_identity":     map[string]any{"service_id": "workload:payments", "service_name": "payments"},
			"api_surface":          map[string]any{"endpoint_count": 2},
			"result_limits":        map[string]any{"upstream_count": 1, "downstream_count": 0},
			"supply_chain_posture": posture,
		},
		"truth": map[string]any{"level": "exact"},
		"error": nil,
	})
	if err != nil {
		t.Fatalf("marshal stub body: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v0/services/payments/story" {
			t.Errorf("core path = %q, want /api/v0/services/payments/story", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/eshu.envelope+json")
		writeStub(t, w, body)
	}))
	t.Cleanup(srv.Close)

	result, err := Dispatch(context.Background(), testClient(t, srv.URL), "get_service_story", map[string]any{"service_name": "payments"}, "Bearer k", slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultOptions())
	if err != nil || result == nil || result.Envelope == nil {
		t.Fatalf("Dispatch(get_service_story) = (%v, %v)", result, err)
	}
	data := mustMap(t, result.Envelope.Data, "service story data")
	got := mustMap(t, data["supply_chain_posture"], "supply_chain_posture")
	wantJSON := mustJSON(t, posture)
	gotJSON := mustJSON(t, got)
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("supply_chain_posture = %s, want verbatim %s", gotJSON, wantJSON)
	}
	secret := mustMap(t, got["secret_scanning_alerts"], "secret_scanning_alerts")
	if secret["metadata_only"] != true {
		t.Fatalf("secret_scanning_alerts.metadata_only = %#v, want true", secret["metadata_only"])
	}
	for _, forbidden := range []string{"raw_secret", "secret", "snippet", "sarif_message", "dismissed_comment"} {
		if _, leaked := secret[forbidden]; leaked {
			t.Fatalf("secret_scanning_alerts carries forbidden field %q", forbidden)
		}
	}
	summary := summarizeToolText("get_service_story", result.Envelope)
	if !strings.Contains(summary, "payments") || strings.Contains(summary, "aws_access_key_id") {
		t.Fatalf("service story summary = %q, want the service name and no posture content", summary)
	}
}

// TestSupplyChain12259Summaries pins the text summary for each new tool.
func TestSupplyChain12259Summaries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool string
		data map[string]any
		want string
	}{
		{"list_container_images", map[string]any{"count": 2, "images": []any{map[string]any{"digest": "sha256:abc"}}, "truncated": true}, "Returned 2 container image(s) (first: sha256:abc); truncated."},
		{"list_package_dependency_chains", map[string]any{"chains": []any{map[string]any{"package_name": "lodash"}}}, "Returned 1 package dependency chain(s) (first: lodash)."},
		{"list_dependencies", map[string]any{"count": 1, "dependencies": []any{map[string]any{"related_package": "chalk"}}}, "Returned 1 package dependency edge(s) (first: chalk)."},
		{"list_repository_manifest_dependencies", map[string]any{"count": 1, "dependencies": []any{map[string]any{"package_name": "express"}}}, "Returned 1 declared manifest dependency(s) (first: express)."},
		{"list_advisories", map[string]any{"count": 1, "advisories": []any{map[string]any{"advisory_key": "CVE-2026-1"}}}, "Returned 1 advisory(s) (first: CVE-2026-1)."},
		{"list_sbom_components", map[string]any{"count": 1, "components": []any{map[string]any{"purl": "pkg:npm/a@1"}}}, "Returned 1 SBOM component(s) (first: pkg:npm/a@1)."},
		{"list_code_scanning_alerts", map[string]any{"count": 1, "alerts": []any{map[string]any{"rule_id": "go/sqli"}}}, "Returned 1 code scanning alert(s) (first: go/sqli)."},
		{"list_ci_cd_runs", map[string]any{"count": 1, "runs": []any{map[string]any{"workflow_name": "ci"}}}, "Returned 1 CI/CD run(s) (first: ci)."},
		{"list_ci_cd_deployments", map[string]any{"count": 1, "deployments": []any{map[string]any{"environment": "prod"}}}, "Returned 1 CI/CD deployment(s) (first: prod)."},
		{
			"list_secret_scanning_alerts",
			map[string]any{"count": 1, "metadata_only": true, "alerts": []any{map[string]any{"secret_type": "aws_access_key_id", "file_path": "cfg/prod.env"}}},
			"Returned 1 metadata-only secret scanning alert(s) (first: aws_access_key_id).",
		},
		{
			"get_vulnerability_detail",
			map[string]any{
				"advisory_key": "adv-1", "canonical_id": "CVE-2026-1234",
				"sources": []any{map[string]any{}, map[string]any{}}, "affected_packages": []any{map[string]any{}},
				"references": []any{map[string]any{}}, "kev": []any{map[string]any{}},
			},
			"Advisory CVE-2026-1234: 2 source(s), 1 affected package(s), 1 reference(s); KEV listed.",
		},
		{
			"get_vulnerability_detail",
			map[string]any{"advisory_key": "adv-2"},
			"Advisory adv-2: 0 source(s), 0 affected package(s), 0 reference(s).",
		},
	}
	for _, tc := range cases {
		got := summarizeToolText(tc.tool, &ResponseEnvelope{Data: tc.data})
		if got != tc.want {
			t.Errorf("summarizeToolText(%s) = %q, want %q", tc.tool, got, tc.want)
		}
	}
	secret := summarizeToolText("list_secret_scanning_alerts", &ResponseEnvelope{Data: map[string]any{"alerts": []any{map[string]any{"secret_type": "x", "file_path": "cfg/prod.env", "commit_sha": "deadbeef"}}}})
	if strings.Contains(secret, "cfg/prod.env") || strings.Contains(secret, "deadbeef") {
		t.Fatalf("secret scanning summary echoed alert location: %q", secret)
	}
}

// TestResourceTraceToolsForwardSupplyChainAnchors proves investigate_resource
// and trace_resource_to_code forward ContainerImage, Package, SBOMDocument,
// and AdvisoryGroup anchors verbatim. Upstream eshu#12259 resolves those
// labels through the default selector label set (no resource_type), so the
// satellite sends an empty resource_type and the anchor unchanged, and the
// supply_chain_context section core adds survives dispatch untouched.
func TestResourceTraceToolsForwardSupplyChainAnchors(t *testing.T) {
	t.Parallel()

	anchors := []string{
		"sha256:0123456789abcdef",            // ContainerImage digest/uid
		"pkg:npm/lodash",                     // Package
		"sbom-document:sha256:feedface",      // SBOMDocument id
		"advisory-group:GHSA-xxxx-yyyy-zzzz", // AdvisoryGroup id
	}
	for _, anchor := range anchors {
		inv, err := ResolveRoute("investigate_resource", map[string]any{"resource_id": anchor})
		if err != nil {
			t.Fatalf("ResolveRoute(investigate_resource, %s) error = %v", anchor, err)
		}
		body := mustMap(t, inv.Body, "investigate_resource body")
		if inv.Path != "/api/v0/impact/resource-investigation" || body["resource_id"] != anchor || body["resource_type"] != "" {
			t.Fatalf("investigate_resource(%s) = %s %#v, want resource_id forwarded with empty resource_type", anchor, inv.Path, inv.Body)
		}
		trace, err := ResolveRoute("trace_resource_to_code", map[string]any{"start": anchor})
		if err != nil {
			t.Fatalf("ResolveRoute(trace_resource_to_code, %s) error = %v", anchor, err)
		}
		traceBody := mustMap(t, trace.Body, "trace_resource_to_code body")
		if trace.Path != "/api/v0/impact/trace-resource-to-code" || traceBody["start"] != anchor {
			t.Fatalf("trace_resource_to_code(%s) = %s %#v, want start forwarded", anchor, trace.Path, trace.Body)
		}
	}

	supplyContext := map[string]any{
		"sbom_documents": []any{map[string]any{"id": "sbom-document:sha256:feedface", "subject_digest": "sha256:0123456789abcdef"}},
		"advisories":     []any{map[string]any{"id": "advisory-group:GHSA-xxxx-yyyy-zzzz", "kev": true}},
	}
	raw, err := json.Marshal(map[string]any{
		"data":  map[string]any{"target": map[string]any{"labels": []any{"ContainerImage"}}, "supply_chain_context": supplyContext},
		"truth": map[string]any{"level": "derived"},
		"error": nil,
	})
	if err != nil {
		t.Fatalf("marshal stub body: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/eshu.envelope+json")
		writeStub(t, w, raw)
	}))
	t.Cleanup(srv.Close)

	result, err := Dispatch(context.Background(), testClient(t, srv.URL), "investigate_resource", map[string]any{"resource_id": anchors[0]}, "Bearer k", slog.New(slog.NewTextHandler(io.Discard, nil)), DefaultOptions())
	if err != nil || result == nil || result.Envelope == nil {
		t.Fatalf("Dispatch(investigate_resource) = (%v, %v)", result, err)
	}
	data := mustMap(t, result.Envelope.Data, "investigate_resource data")
	gotJSON := mustJSON(t, data["supply_chain_context"])
	wantJSON := mustJSON(t, supplyContext)
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("supply_chain_context = %s, want verbatim %s", gotJSON, wantJSON)
	}
}

// writeStub writes a canned core response body, failing the test on error.
func writeStub(t *testing.T, w http.ResponseWriter, body []byte) {
	t.Helper()
	if _, err := w.Write(body); err != nil {
		t.Errorf("write stub body: %v", err)
	}
}

// mustJSON marshals v for verbatim comparison, failing the test on error.
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal(%T): %v", v, err)
	}
	return raw
}
