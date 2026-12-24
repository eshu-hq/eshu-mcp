// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestDevSecOps106DispatchAndSummaries(t *testing.T) {
	t.Parallel()

	t.Run("count_security_findings", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"group_by":"severity","total_findings":42,"groups":[{"key":"CRITICAL","count":5},{"key":"HIGH","count":37}],"totals":{"exploit_available":3,"fix_available":20,"cross_tool_deduped":7},"truncated":true,"filters":{"severity":"HIGH"}},"truth":{"level":"authoritative_graph","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "count_security_findings", map[string]any{
			"group_by":          "severity",
			"severity":          "HIGH",
			"exploit_available": true,
			"deduped_only":      false,
		}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/findings/summary" {
			t.Fatalf("wire = %s %s", stub.seenMethod, stub.seenPath)
		}
		gotQuery, err := url.ParseQuery(stub.seenQuery)
		if err != nil {
			t.Fatalf("url.ParseQuery(%q) err = %v", stub.seenQuery, err)
		}
		if gotQuery.Get("group_by") != "severity" || gotQuery.Get("exploit_available") != "true" || gotQuery.Get("deduped_only") != "false" {
			t.Errorf("query = %v", gotQuery)
		}
		rendered := RenderToolResult("count_security_findings", res)
		txt := rendered.Content[0].Text
		for _, want := range []string{"42 cloud security finding(s)", "2 severity group(s)", "exploit_available: 3", "fix_available: 20", "cross_tool_deduped: 7", "(truncated)"} {
			if !strings.Contains(txt, want) {
				t.Errorf("summary = %q, missing %q", txt, want)
			}
		}
	})

	t.Run("correlate_cve_end_to_end", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"cve_id":"CVE-2024-3094","summary":{"code_repos_count":3,"alerts_count":2,"container_images_count":4,"sbom_attachments_count":1,"cloud_findings_count":5,"cloud_accounts":["acct-1"],"toxic_hosts_count":1,"correlates_code_and_cloud":true},"missing_bridges":[{"stage":"sbom","code":"absent","detail":"no sbom"}]},"truth":{"level":"authoritative_graph","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "correlate_cve_end_to_end", map[string]any{
			"cve_id": "CVE-2024-3094",
		}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/cve/CVE-2024-3094/correlation" {
			t.Fatalf("wire = %s %s", stub.seenMethod, stub.seenPath)
		}
		txt := RenderToolResult("correlate_cve_end_to_end", res).Content[0].Text
		for _, want := range []string{"CVE-2024-3094", "3 code repo(s)", "2 alert(s)", "4 image(s)", "5 cloud finding(s)", "1 toxic host(s)", "code+cloud overlap: true", "1 missing bridge(s)"} {
			if !strings.Contains(txt, want) {
				t.Errorf("summary = %q, missing %q", txt, want)
			}
		}
	})

	t.Run("get_devsecops_posture", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"code_supply_chain":{"total_findings":120},"cloud_findings":{"total_findings":45},"toxic_hosts":{"unique_hosts":3},"hardcoded_secrets":{"candidate_count":9},"collector_readiness":{"live":6,"total":8},"correlation_coverage":{},"filters":{"environment":"prod"}},"truth":{"level":"authoritative_graph","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "get_devsecops_posture", map[string]any{
			"account_id":  "acct-demo-1",
			"environment": "prod",
		}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/posture" {
			t.Fatalf("wire = %s %s", stub.seenMethod, stub.seenPath)
		}
		gotQuery, err := url.ParseQuery(stub.seenQuery)
		if err != nil {
			t.Fatalf("url.ParseQuery(%q) err = %v", stub.seenQuery, err)
		}
		if gotQuery.Get("account_id") != "acct-demo-1" || gotQuery.Get("environment") != "prod" {
			t.Errorf("query = %v", gotQuery)
		}
		txt := RenderToolResult("get_devsecops_posture", res).Content[0].Text
		for _, want := range []string{"code impact: 120 finding(s)", "cloud findings: 45", "toxic hosts: 3", "secret candidates: 9", "collectors: 6/8 live"} {
			if !strings.Contains(txt, want) {
				t.Errorf("summary = %q, missing %q", txt, want)
			}
		}
	})

	t.Run("rank_remediation_actions", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			t:      t,
			status: 200,
			body:   `{"data":{"actions":[{"rank":1,"action_id":"a1","category":"dependency_upgrade","title":"Upgrade openssl to 3.2.2","score":95}],"count":1,"total_candidates":14,"limit":5,"truncated":true,"filters":{}},"truth":{"level":"authoritative_graph","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "rank_remediation_actions", map[string]any{
			"limit": 5,
		}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/remediation/top-actions" {
			t.Fatalf("wire = %s %s", stub.seenMethod, stub.seenPath)
		}
		gotQuery, err := url.ParseQuery(stub.seenQuery)
		if err != nil {
			t.Fatalf("url.ParseQuery(%q) err = %v", stub.seenQuery, err)
		}
		if gotQuery.Get("limit") != "5" {
			t.Errorf("limit = %q, want 5", gotQuery.Get("limit"))
		}
		txt := RenderToolResult("rank_remediation_actions", res).Content[0].Text
		for _, want := range []string{"1 ranked remediation action(s) of 14 candidate(s)", "Upgrade openssl to 3.2.2", "score 95", "(truncated)"} {
			if !strings.Contains(txt, want) {
				t.Errorf("summary = %q, missing %q", txt, want)
			}
		}
	})

	t.Run("count_cloud_resources_group_by_provider", func(t *testing.T) {
		t.Parallel()
		req, err := ResolveRoute("count_cloud_resources", map[string]any{"group_by": "provider", "limit": 25})
		if err != nil {
			t.Fatalf("ResolveRoute(count_cloud_resources) err = %v", err)
		}
		if req.Path != "/api/v0/cloud/resources/summary" || req.Query["group_by"] != "provider" {
			t.Errorf("route = %+v", req)
		}
	})
}

func TestDevSecOps106SummarizerEdgeCasesAndNonPagedSpec(t *testing.T) {
	t.Parallel()

	for _, tool := range []string{
		"correlate_cve_end_to_end",
		"get_devsecops_posture",
		"rank_remediation_actions",
	} {
		if _, paged := offsetArgument(tool); paged {
			t.Errorf("%s must not declare offset pagination (non-paged dossier/ranking)", tool)
		}
	}
	for _, tool := range []string{
		"count_security_findings",
		"correlate_cve_end_to_end",
		"get_devsecops_posture",
		"rank_remediation_actions",
	} {
		// Empty/nil data must safely fall back to generic completion text without panicking.
		if got := summarizeToolText(tool, &ResponseEnvelope{Data: nil}); got != "Eshu query completed." {
			t.Errorf("summarizeToolText(%s, nil data) = %q, want %q", tool, got, "Eshu query completed.")
		}
		if got := summarizeToolText(tool, &ResponseEnvelope{Data: map[string]any{}}); got != "Eshu query completed." {
			t.Errorf("summarizeToolText(%s, empty data) = %q, want %q", tool, got, "Eshu query completed.")
		}
	}

	if got := summarizeSecurityFindingsSummary(map[string]any{}); got != "" {
		t.Errorf("summarizeSecurityFindingsSummary({}) = %q, want empty string", got)
	}
	if got := summarizeSecurityFindingsSummary(map[string]any{"group_by": "severity"}); got != "" {
		t.Errorf("summarizeSecurityFindingsSummary(group_by only) = %q, want empty string", got)
	}

	// Count derived from actions slice when explicit count field is absent.
	got := summarizeRemediationActions(map[string]any{
		"actions":          []any{map[string]any{"title": "Enable IMDSv2", "score": float64(70)}},
		"total_candidates": float64(2),
	})
	if !strings.Contains(got, "1 ranked remediation action(s) of 2 candidate(s)") || !strings.Contains(got, "Enable IMDSv2") {
		t.Errorf("summarizeRemediationActions = %q", got)
	}
	if got := summarizeCVECorrelation(map[string]any{"summary": map[string]any{"code_repos_count": float64(1)}}); !strings.Contains(got, "CVE — 1 code repo(s)") {
		t.Errorf("summarizeCVECorrelation default label = %q", got)
	}
}

func TestDevSecOpsPostureUnavailableAndAbsentSections(t *testing.T) {
	t.Parallel()

	t.Run("explicit_available_false_renders_unavailable", func(t *testing.T) {
		t.Parallel()
		got := summarizeDevSecOpsPosture(map[string]any{
			"code_supply_chain":   map[string]any{"available": false, "total_findings": float64(0)},
			"cloud_findings":      map[string]any{"available": false},
			"toxic_hosts":         map[string]any{"available": false, "unique_hosts": float64(0)},
			"hardcoded_secrets":   map[string]any{"available": false},
			"collector_readiness": map[string]any{"available": false, "live": float64(0), "total": float64(0)},
		})
		want := "posture — code supply chain: unavailable, cloud findings: unavailable, toxic hosts: unavailable, secret candidates: unavailable, collectors: unavailable"
		if got != want {
			t.Errorf("summarizeDevSecOpsPosture(all available=false) =\n got: %q\nwant: %q", got, want)
		}
	})

	t.Run("absent_sections_render_unavailable_not_zero", func(t *testing.T) {
		t.Parallel()
		got := summarizeDevSecOpsPosture(map[string]any{
			"cloud_findings": map[string]any{"available": true, "total_findings": float64(7)},
		})
		want := "posture — code supply chain: unavailable, cloud findings: 7, toxic hosts: unavailable, secret candidates: unavailable, collectors: unavailable"
		if got != want {
			t.Errorf("summarizeDevSecOpsPosture(partial absent) =\n got: %q\nwant: %q", got, want)
		}
	})

	t.Run("mixed_available_false_absent_and_live", func(t *testing.T) {
		t.Parallel()
		got := summarizeDevSecOpsPosture(map[string]any{
			"code_supply_chain":   map[string]any{"available": true, "total_findings": float64(12)},
			"cloud_findings":      map[string]any{"available": false},
			"hardcoded_secrets":   map[string]any{"candidate_count": float64(4)},
			"collector_readiness": map[string]any{"available": true, "live": float64(5), "total": float64(6)},
		})
		want := "posture — code impact: 12 finding(s), cloud findings: unavailable, toxic hosts: unavailable, secret candidates: 4, collectors: 5/6 live"
		if got != want {
			t.Errorf("summarizeDevSecOpsPosture(mixed) =\n got: %q\nwant: %q", got, want)
		}
	})
}

func TestCountSecurityFindingsObservedValuesHint(t *testing.T) {
	t.Parallel()

	stub := &stubCore{
		t:      t,
		status: 200,
		body:   `{"data":{"group_by":"account_id","total_findings":0,"groups":[]},"truth":null,"error":null}`,
	}
	res, err := dispatchAgainstStub(t, stub, "count_security_findings", map[string]any{
		"source_service": "guard_duty",
	}, "", DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch() err = %v", err)
	}
	data, ok := res.Envelope.Data.(map[string]any)
	if !ok {
		t.Fatalf("Data = %T, want map", res.Envelope.Data)
	}
	obs, ok := data["observed_values"].(map[string][]string)
	if !ok || len(obs["source_service"]) == 0 {
		t.Fatalf("observed_values.source_service missing: %#v", data["observed_values"])
	}
}

func TestDispatchSelectorValidationForAlertReconciliationsUnmanagedAndCVE(t *testing.T) {
	t.Parallel()

	refusalCases := []struct {
		name       string
		tool       string
		args       map[string]any
		wantFields []string
	}{
		{
			name:       "find_unmanaged_resources_empty",
			tool:       "find_unmanaged_resources",
			args:       map[string]any{},
			wantFields: []string{"scope_id", "account_id"},
		},
		{
			name:       "find_unmanaged_resources_whitespace_only",
			tool:       "find_unmanaged_resources",
			args:       map[string]any{"scope_id": "   ", "region": "us-east-1"},
			wantFields: []string{"scope_id", "account_id"},
		},
		{
			name:       "list_security_alert_reconciliations_empty",
			tool:       "list_security_alert_reconciliations",
			args:       map[string]any{},
			wantFields: []string{"repository_id", "provider", "package_id", "cve_id", "ghsa_id"},
		},
		{
			name:       "list_security_alert_reconciliations_filter_only",
			tool:       "list_security_alert_reconciliations",
			args:       map[string]any{"provider_state": "open", "reconciliation_status": "matched"},
			wantFields: []string{"repository_id", "provider", "package_id", "cve_id", "ghsa_id"},
		},
		{
			name:       "correlate_cve_end_to_end_empty_cve_id",
			tool:       "correlate_cve_end_to_end",
			args:       map[string]any{},
			wantFields: []string{"cve_id"},
		},
	}

	for _, tc := range refusalCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := runDispatch(context.Background(), nil, tc.tool, tc.args, "", nil, DefaultOptions())
			if err == nil {
				t.Fatalf("runDispatch(%s, %v) = nil, want MissingSelectorError", tc.tool, tc.args)
			}
			var selErr *routecontract.MissingSelectorError
			if !errors.As(err, &selErr) {
				t.Fatalf("error = %T (%v), want *routecontract.MissingSelectorError", err, err)
			}
			if selErr.Tool != tc.tool {
				t.Errorf("Tool = %q, want %q", selErr.Tool, tc.tool)
			}
			if strings.Join(selErr.Fields, ",") != strings.Join(tc.wantFields, ",") {
				t.Errorf("Fields = %v, want %v", selErr.Fields, tc.wantFields)
			}
			res := ToolErrorResultForCall(resultshape.Structured, tc.tool, err, nil, DefaultOptions().ResponseByteBudget)
			raw, err := json.Marshal(res.StructuredContent)
			if err != nil {
				t.Fatalf("json.Marshal(StructuredContent) err = %v", err)
			}
			if !strings.Contains(string(raw), `"code":"mcp_router_invalid_arguments"`) ||
				!strings.Contains(string(raw), `"schema_hint":"call find_tool with name=`+tc.tool) {
				t.Errorf("rendered error missing code or schema_hint: %s", raw)
			}
		})
	}

	// Positive cases: each documented anchor satisfies ResolveRoute.
	validCases := []struct {
		tool string
		args map[string]any
	}{
		{"find_unmanaged_resources", map[string]any{"scope_id": "aws:123456789012:us-east-1:lambda"}},
		{"find_unmanaged_resources", map[string]any{"account_id": "123456789012"}},
		{"list_security_alert_reconciliations", map[string]any{"repository_id": "repo-1"}},
		{"list_security_alert_reconciliations", map[string]any{"provider": "github_dependabot"}},
		{"list_security_alert_reconciliations", map[string]any{"package_id": "pkg:npm/example"}},
		{"list_security_alert_reconciliations", map[string]any{"cve_id": "CVE-2024-3094"}},
		{"list_security_alert_reconciliations", map[string]any{"ghsa_id": "GHSA-aaaa-bbbb-cccc"}},
		{"correlate_cve_end_to_end", map[string]any{"cve_id": "CVE-2024-3094"}},
	}
	for _, tc := range validCases {
		if _, err := ResolveRoute(tc.tool, tc.args); err != nil {
			t.Errorf("ResolveRoute(%s, %v) unexpected error = %v", tc.tool, tc.args, err)
		}
	}
}
