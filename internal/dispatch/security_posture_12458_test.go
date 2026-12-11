// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"strings"
	"testing"
)

func TestSecurityPosture12458DispatchAndSummaries(t *testing.T) {
	t.Parallel()

	t.Run("count_compute_posture", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 200,
			body:   `{"data":{"totals":{"total_resources":42,"eol_resources":7,"with_public_exploit":3,"with_fix_available":15,"critical_count":9},"group_by":"platform","groups":[{"key":"Ubuntu 20.04","resource_count":7}],"truncated":true},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "count_compute_posture", map[string]any{
			"env":                "PROD",
			"eol_only":           true,
			"has_public_exploit": true,
			"group_by":           "platform",
			"limit":              10,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/compute-posture/summary" {
			t.Fatalf("dispatched %s %s", stub.seenMethod, stub.seenPath)
		}
		wantQuery := "env=PROD&eol_only=true&group_by=platform&has_public_exploit=true&limit=10"
		if stub.seenQuery != wantQuery {
			t.Errorf("query = %q, want %q", stub.seenQuery, wantQuery)
		}
		txt := RenderToolResult("count_compute_posture", res).Content[0].Text
		for _, sub := range []string{"42 compute resource(s)", "eol: 7", "public_exploit: 3", "fix_available: 15", "critical_findings: 9", "across 1 platform group(s)", "(truncated)"} {
			if !strings.Contains(txt, sub) {
				t.Errorf("summary %q missing %q", txt, sub)
			}
		}
	})

	t.Run("list_compute_posture_with_and_without_pagination", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 200,
			body:   `{"data":{"items":[{"resource_id":"i-0123456789abcdef0"}],"count":1,"truncated":false},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "list_compute_posture", map[string]any{
			"account_id":    "123456789012",
			"fix_available": true,
			"limit":         5,
			"offset":        10,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/compute-posture" {
			t.Fatalf("dispatched %s %s", stub.seenMethod, stub.seenPath)
		}
		wantQuery := "account_id=123456789012&fix_available=true&limit=5&offset=10"
		if stub.seenQuery != wantQuery {
			t.Errorf("query = %q, want %q", stub.seenQuery, wantQuery)
		}
		txt := RenderToolResult("list_compute_posture", res).Content[0].Text
		if !strings.Contains(txt, "Returned 1 compute posture resource(s) (first: i-0123456789abcdef0).") {
			t.Errorf("summary = %q", txt)
		}

		pagedStub := &stubCore{
			status: 200,
			body:   `{"data":{"items":[{"resource_id":"i-0123456789abcdef0"}],"count":1,"pagination":{"mode":"offset","returned":1,"limit":1,"total_count":50,"total_pages":50,"current_page":1,"has_more":true,"next_args":{"offset":1,"limit":1},"suggested_rollup_tool":"count_compute_posture"}},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`,
		}
		pagedRes, err := dispatchAgainstStub(t, pagedStub, "list_compute_posture", map[string]any{"limit": 1}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() paged err = %v", err)
		}
		pagedTxt := RenderToolResult("list_compute_posture", pagedRes).Content[0].Text
		if !strings.Contains(pagedTxt, "count_compute_posture") {
			t.Errorf("paged summary = %q, want canonical rollup hint count_compute_posture", pagedTxt)
		}
	})

	t.Run("get_security_remediation_progress", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 200,
			body:   `{"data":{"delta_buckets":{"patched_on_active_resource":12,"closed_resource_replaced_or_retired":4,"closed_scan_stopped_unverified":2,"newly_introduced":3},"scan_lapse_warnings":[{"account_id":"123456789012"}],"ticket_verdicts":[{"ticket_key":"SEC-101"}],"unticketed_exposures":[{"cve_id":"CVE-2024-3094"}],"truncated":false},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "get_security_remediation_progress", map[string]any{
			"account_id":           "123456789012",
			"cve_id":               "CVE-2024-3094",
			"project_key":          "SEC",
			"baseline_window_days": 30,
			"max_deltas":           20,
			"max_tickets":          15,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/remediation/progress" {
			t.Fatalf("dispatched %s %s", stub.seenMethod, stub.seenPath)
		}
		wantQuery := "account_id=123456789012&baseline_window_days=30&cve_id=CVE-2024-3094&max_deltas=20&max_tickets=15&project_key=SEC"
		if stub.seenQuery != wantQuery {
			t.Errorf("query = %q, want %q", stub.seenQuery, wantQuery)
		}
		txt := RenderToolResult("get_security_remediation_progress", res).Content[0].Text
		for _, sub := range []string{"patched: 12", "replaced/retired: 4", "scan_stopped_unverified: 2", "newly_introduced: 3", "1 scan-lapse warning(s)", "1 ticket verdict(s)", "1 unticketed exposure(s)"} {
			if !strings.Contains(txt, sub) {
				t.Errorf("summary %q missing %q", txt, sub)
			}
		}
	})

	t.Run("count_trusted_advisor_checks", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 200,
			body:   `{"data":{"summary":{"total_checks":18,"error_checks":3,"warning_checks":5,"ok_checks":10,"total_error_resources":11,"total_warning_resources":22},"group_by":"status","groups":[{"key":"ERROR"},{"key":"WARNING"}],"truncated":false},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "count_trusted_advisor_checks", map[string]any{
			"status":   "ERROR",
			"source":   "ta_check",
			"group_by": "status",
			"limit":    20,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/trusted-advisor/checks/summary" {
			t.Fatalf("dispatched %s %s", stub.seenMethod, stub.seenPath)
		}
		wantQuery := "group_by=status&limit=20&source=ta_check&status=ERROR"
		if stub.seenQuery != wantQuery {
			t.Errorf("query = %q, want %q", stub.seenQuery, wantQuery)
		}
		txt := RenderToolResult("count_trusted_advisor_checks", res).Content[0].Text
		for _, sub := range []string{"18 Trusted Advisor check(s)", "error: 3, warning: 5, ok: 10", "affected error resources: 11, warning resources: 22", "across 2 status group(s)"} {
			if !strings.Contains(txt, sub) {
				t.Errorf("summary %q missing %q", txt, sub)
			}
		}
	})

	t.Run("list_trusted_advisor_checks", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 200,
			body:   `{"data":{"checks":[{"name":"Security Groups - Unrestricted Access"}],"count":1,"truncated":false},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "list_trusted_advisor_checks", map[string]any{
			"aws_service": "EC2",
			"limit":       5,
			"offset":      0,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/trusted-advisor/checks" {
			t.Fatalf("dispatched %s %s", stub.seenMethod, stub.seenPath)
		}
		txt := RenderToolResult("list_trusted_advisor_checks", res).Content[0].Text
		if !strings.Contains(txt, "Returned 1 Trusted Advisor check(s) (first: Security Groups - Unrestricted Access).") {
			t.Errorf("summary = %q", txt)
		}
	})

	t.Run("list_trusted_advisor_resources", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 200,
			body:   `{"data":{"resources":[{"target_resource_id":"sg-0abc1234"}],"count":1,"truncated":true},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "list_trusted_advisor_resources", map[string]any{
			"check_id":         "chk-sg",
			"include_excluded": true,
			"limit":            10,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/trusted-advisor/resources" {
			t.Fatalf("dispatched %s %s", stub.seenMethod, stub.seenPath)
		}
		wantQuery := "check_id=chk-sg&include_excluded=true&limit=10"
		if stub.seenQuery != wantQuery {
			t.Errorf("query = %q, want %q", stub.seenQuery, wantQuery)
		}
		txt := RenderToolResult("list_trusted_advisor_resources", res).Content[0].Text
		if !strings.Contains(txt, "Returned 1 Trusted Advisor flagged resource(s) (first: sg-0abc1234); truncated.") {
			t.Errorf("summary = %q", txt)
		}
	})

	t.Run("count_ssm_host_inventory_and_list_platform_eol_filters", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{
			status: 200,
			body:   `{"data":{"total_hosts":15,"eol_hosts":4,"support_ending_hosts":2,"supported_hosts":8,"unknown_eol_hosts":1,"group_by":"platform_name","groups":[{"key":"Ubuntu","host_count":4,"eol_host_count":4}],"truncated":false},"truth":{"level":"exact","freshness":{"state":"fresh"}},"error":null}`,
		}
		res, err := dispatchAgainstStub(t, stub, "count_ssm_host_inventory", map[string]any{
			"account_id":       "123456789012",
			"region":           "us-east-1",
			"platform_name":    "Ubuntu",
			"platform_version": "20.04",
			"eol_only":         true,
			"group_by":         "platform_name",
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() err = %v", err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/cloud/ssm-host-inventory/summary" {
			t.Fatalf("dispatched %s %s", stub.seenMethod, stub.seenPath)
		}
		wantSummaryQuery := "account_id=123456789012&eol_only=true&group_by=platform_name&limit=50&platform_name=Ubuntu&platform_version=20.04&region=us-east-1"
		if stub.seenQuery != wantSummaryQuery {
			t.Errorf("summary query = %q, want %q", stub.seenQuery, wantSummaryQuery)
		}
		txt := RenderToolResult("count_ssm_host_inventory", res).Content[0].Text
		for _, sub := range []string{"15 SSM managed host(s)", "eol: 4, support_ending: 2, supported: 8, unknown_eol: 1", "across 1 platform_name group(s)"} {
			if !strings.Contains(txt, sub) {
				t.Errorf("summary %q missing %q", txt, sub)
			}
		}

		listStub := &stubCore{status: 200, body: `{"data":{"hosts":[]},"truth":null,"error":null}`}
		if _, err := dispatchAgainstStub(t, listStub, "list_ssm_host_inventory", map[string]any{
			"platform_name":    "Amazon Linux",
			"platform_version": "2",
			"eol_only":         false,
		}, "Bearer [REDACTED]", DefaultOptions()); err != nil {
			t.Fatalf("Dispatch(list_ssm_host_inventory) err = %v", err)
		}
		if listStub.seenMethod != "GET" || listStub.seenPath != "/api/v0/cloud/ssm-host-inventory" {
			t.Fatalf("dispatched %s %s", listStub.seenMethod, listStub.seenPath)
		}
		wantListQuery := "eol_only=false&limit=10&platform_name=Amazon+Linux&platform_version=2"
		if listStub.seenQuery != wantListQuery {
			t.Errorf("list query = %q, want %q", listStub.seenQuery, wantListQuery)
		}
	})

	t.Run("non_paged_rollups_excluded_from_known_list_specs", func(t *testing.T) {
		t.Parallel()
		for _, tool := range []string{
			"count_compute_posture",
			"get_security_remediation_progress",
			"count_trusted_advisor_checks",
			"count_ssm_host_inventory",
		} {
			if _, paged := knownListToolSpecs[tool]; paged {
				t.Errorf("%s must not be registered in knownListToolSpecs (non-paged rollup/progress)", tool)
			}
		}
	})
}
