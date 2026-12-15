// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteOwnsListToxicExposureCombinations(t *testing.T) {
	t.Parallel()

	args := routecontract.Arguments{
		"account":     "111122223333",
		"environment": "prod",
		"min_factors": float64(3),
		"severity":    "critical",
		"limit":       float64(50),
		"offset":      float64(10),
	}
	req, handled := Route(ToolName, args)
	if !handled {
		t.Fatal("Route(list_toxic_exposure_combinations) handled = false, want true")
	}
	if req.Method != "GET" || req.Path != "/api/v0/security/toxic-combinations" {
		t.Fatalf("req = %s %s, want GET /api/v0/security/toxic-combinations", req.Method, req.Path)
	}
	wantQuery := map[string]string{
		"account":     "111122223333",
		"environment": "prod",
		"min_factors": "3",
		"severity":    "critical",
		"limit":       "50",
		"offset":      "10",
	}
	if !reflect.DeepEqual(req.Query, wantQuery) {
		t.Fatalf("Query = %#v, want %#v", req.Query, wantQuery)
	}

	if _, handled := Route("investigate_host_blast_radius", args); handled {
		t.Fatal("Route(investigate_host_blast_radius) handled = true, want false")
	}
}

func TestRouteOwnsListSecurityFindings(t *testing.T) {
	t.Parallel()

	args := routecontract.Arguments{
		"account_id":      "111122223333",
		"region":          "us-east-1",
		"source_service":  "guardduty",
		"category":        "threat",
		"severity":        "CRITICAL",
		"status":          "ACTIVE",
		"resource":        "arn:aws:ec2:us-east-1:111122223333:instance/i-0123",
		"limit":           float64(50),
		"offset":          float64(10),
		"scope_ids":       "must-not-forward",
		"source_services": "must-not-forward",
	}
	req, handled := Route(FindingsToolName, args)
	if !handled {
		t.Fatal("Route(list_security_findings) handled = false, want true")
	}
	if req.Method != "GET" || req.Path != "/api/v0/security/findings" {
		t.Fatalf("req = %s %s, want GET /api/v0/security/findings", req.Method, req.Path)
	}
	wantQuery := map[string]string{
		"account_id":     "111122223333",
		"region":         "us-east-1",
		"source_service": "guardduty",
		"category":       "threat",
		"severity":       "CRITICAL",
		"status":         "ACTIVE",
		"resource":       "arn:aws:ec2:us-east-1:111122223333:instance/i-0123",
		"limit":          "50",
		"offset":         "10",
	}
	if !reflect.DeepEqual(req.Query, wantQuery) {
		t.Fatalf("Query = %#v, want %#v", req.Query, wantQuery)
	}

	nilReq, handled := Route(FindingsToolName, routecontract.Arguments{
		"account_id": nil,
		"severity":   "HIGH",
		"limit":      "not-an-int",
	})
	if !handled {
		t.Fatal("Route(list_security_findings) handled = false")
	}
	wantNilQuery := map[string]string{
		"severity": "HIGH",
		"limit":    "not-an-int",
	}
	if !reflect.DeepEqual(nilReq.Query, wantNilQuery) {
		t.Fatalf("nil-filtered Query = %#v, want %#v", nilReq.Query, wantNilQuery)
	}
}

func TestRouteForwardsBadValuesVerbatimAndSkipsNil(t *testing.T) {
	t.Parallel()

	req, handled := Route(ToolName, routecontract.Arguments{
		"severity":    nil,
		"min_factors": "not-an-int",
		"limit":       12.5,
		"offset":      []string{"bad"},
	})
	if !handled {
		t.Fatal("handled = false")
	}
	want := map[string]string{
		"min_factors": "not-an-int",
		"limit":       "12.5",
		"offset":      `["bad"]`,
	}
	if !reflect.DeepEqual(req.Query, want) {
		t.Fatalf("Query = %#v, want %#v", req.Query, want)
	}

	scalarReq, handled := Route(ToolName, routecontract.Arguments{
		"account":     true,
		"environment": int(42),
		"min_factors": int64(3),
		"severity":    float32(1.5),
		"limit":       math.NaN(),
		"offset":      []float64{math.NaN()},
	})
	if !handled {
		t.Fatal("handled = false")
	}
	wantScalar := map[string]string{
		"account":     "true",
		"environment": "42",
		"min_factors": "3",
		"severity":    "1.5",
		"limit":       "NaN",
		"offset":      "[NaN]",
	}
	if !reflect.DeepEqual(scalarReq.Query, wantScalar) {
		t.Fatalf("scalar Query = %#v, want %#v", scalarReq.Query, wantScalar)
	}
	if got := formatArgVerbatim(nil); got != "" {
		t.Fatalf("formatArgVerbatim(nil) = %q, want empty", got)
	}
}

func TestRouteMatchesSeed(t *testing.T) {
	t.Parallel()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed")
	}
	testdata := filepath.Join(filepath.Dir(thisFile), "../testdata")

	argsRaw, err := os.ReadFile(filepath.Join(testdata, "sweep_args.json"))
	if err != nil {
		t.Fatalf("read sweep_args.json: %v", err)
	}
	var argsTable struct {
		Tools map[string][]struct {
			Label     string         `json:"label"`
			Arguments map[string]any `json:"arguments"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(argsRaw, &argsTable); err != nil {
		t.Fatalf("parse sweep_args.json: %v", err)
	}

	expectRaw, err := os.ReadFile(filepath.Join(testdata, "sweep_resolutions.json"))
	if err != nil {
		t.Fatalf("read sweep_resolutions.json: %v", err)
	}
	var expected map[string][]map[string]any
	if err := json.Unmarshal(expectRaw, &expected); err != nil {
		t.Fatalf("parse sweep_resolutions.json: %v", err)
	}

	claimed := 0
	for name, cases := range argsTable.Tools {
		want := expected[name]
		if len(want) != len(cases) {
			t.Fatalf("tool %q: %d seeded rows for %d sweep cases", name, len(want), len(cases))
		}
		for i, c := range cases {
			route, handled := Route(name, routecontract.Arguments(c.Arguments))
			if !handled {
				continue
			}
			claimed++
			got := map[string]any{
				"label":     c.Label,
				"arguments": c.Arguments,
				"method":    route.Method,
				"path":      route.Path,
			}
			if route.Query != nil {
				got["query"] = route.Query
			}
			if route.Body != nil {
				got["body"] = route.Body
			} else {
				got["body"] = nil
			}
			if !wireEqual(got, want[i]) {
				gotJSON, gotErr := json.Marshal(got)
				wantJSON, wantErr := json.Marshal(want[i])
				if gotErr != nil || wantErr != nil {
					t.Errorf("tool %q case %q: remarshal failed: %v %v", name, c.Label, gotErr, wantErr)
				} else {
					t.Errorf("tool %q case %q:\n got: %s\nwant: %s", name, c.Label, gotJSON, wantJSON)
				}
			}
		}
	}
	if claimed < 6 {
		t.Errorf("family claims %d sweep cases, want at least 6 (toxic combinations, security findings, and the 4 #106 DevSecOps tools)", claimed)
	}
}

func TestRouteFindingsBooleanFiltersAndNew106Tools(t *testing.T) {
	t.Parallel()

	t.Run("list_security_findings_boolean_filters", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(FindingsToolName, routecontract.Arguments{
			"severity":          "CRITICAL",
			"exploit_available": true,
			"fix_available":     false,
			"deduped_only":      true,
			"region":            nil,
		})
		if !handled {
			t.Fatal("list_security_findings not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/findings" {
			t.Fatalf("route = %s %s, want GET /api/v0/security/findings", req.Method, req.Path)
		}
		want := map[string]string{
			"severity":          "CRITICAL",
			"exploit_available": "true",
			"fix_available":     "false",
			"deduped_only":      "true",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("count_security_findings", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(FindingsSummaryToolName, routecontract.Arguments{
			"group_by":          "source_service",
			"account_id":        "acct-demo-1",
			"region":            "us-east-1",
			"source_service":    "inspector2",
			"category":          "vulnerability",
			"severity":          "HIGH",
			"status":            "ACTIVE",
			"exploit_available": true,
			"fix_available":     true,
			"deduped_only":      false,
		})
		if !handled {
			t.Fatal("count_security_findings not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/findings/summary" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{
			"group_by":          "source_service",
			"account_id":        "acct-demo-1",
			"region":            "us-east-1",
			"source_service":    "inspector2",
			"category":          "vulnerability",
			"severity":          "HIGH",
			"status":            "ACTIVE",
			"exploit_available": "true",
			"fix_available":     "true",
			"deduped_only":      "false",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("list_and_count_security_findings_parity_135", func(t *testing.T) {
		t.Parallel()
		listReq, handled := Route(FindingsToolName, routecontract.Arguments{
			"since":        "2026-12-08T00:00:00Z",
			"finding_type": "UnauthorizedAccess:IAMUser/InstanceCredentialExfiltration",
			"q":            "root",
			"sort":         "last_seen_desc",
		})
		if !handled || listReq.Path != "/api/v0/security/findings" {
			t.Fatalf("list_security_findings route = handled:%v path:%s", handled, listReq.Path)
		}
		wantList := map[string]string{
			"since":        "2026-12-08T00:00:00Z",
			"finding_type": "UnauthorizedAccess:IAMUser/InstanceCredentialExfiltration",
			"q":            "root",
			"sort":         "last_seen_desc",
		}
		if !reflect.DeepEqual(listReq.Query, wantList) {
			t.Errorf("list Query = %#v, want %#v", listReq.Query, wantList)
		}

		countReq, handled := Route(FindingsSummaryToolName, routecontract.Arguments{
			"limit":        25,
			"offset":       50,
			"since":        "2026-12-08T00:00:00Z",
			"finding_type": "Recon:EC2/PortProbeUnprotectedPort",
		})
		if !handled || countReq.Path != "/api/v0/security/findings/summary" {
			t.Fatalf("count_security_findings route = handled:%v path:%s", handled, countReq.Path)
		}
		wantCount := map[string]string{
			"limit":        "25",
			"offset":       "50",
			"since":        "2026-12-08T00:00:00Z",
			"finding_type": "Recon:EC2/PortProbeUnprotectedPort",
		}
		if !reflect.DeepEqual(countReq.Query, wantCount) {
			t.Errorf("count Query = %#v, want %#v", countReq.Query, wantCount)
		}
	})

	t.Run("correlate_cve_end_to_end_path_escaped", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(CVECorrelationToolName, routecontract.Arguments{
			"cve_id": "CVE-2024/3094",
		})
		if !handled {
			t.Fatal("correlate_cve_end_to_end not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/cve/CVE-2024%2F3094/correlation" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		if req.Query != nil {
			t.Errorf("Query = %#v, want nil", req.Query)
		}
	})

	t.Run("get_devsecops_posture", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(PostureToolName, routecontract.Arguments{
			"account_id":  "acct-demo-1",
			"environment": "staging",
		})
		if !handled {
			t.Fatal("get_devsecops_posture not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/posture" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{"account_id": "acct-demo-1", "environment": "staging"}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("rank_remediation_actions", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(RemediationToolName, routecontract.Arguments{
			"limit":       float64(15),
			"account_id":  "acct-demo-1",
			"environment": nil,
		})
		if !handled {
			t.Fatal("rank_remediation_actions not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/remediation/top-actions" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{"limit": "15", "account_id": "acct-demo-1"}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})
}

func wireEqual(got, want map[string]any) bool {
	gotJSON, err := json.Marshal(got)
	if err != nil {
		return false
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		return false
	}
	var gotNorm, wantNorm any
	if err := json.Unmarshal(gotJSON, &gotNorm); err != nil {
		return false
	}
	if err := json.Unmarshal(wantJSON, &wantNorm); err != nil {
		return false
	}
	return reflect.DeepEqual(gotNorm, wantNorm)
}
