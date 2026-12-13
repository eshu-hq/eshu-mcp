// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package readmodel

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestRouteMapsReadModelTools pins the five eshu-hq/eshu#12259 tools this
// package owns to their core routes, with every filter forwarded verbatim
// under the upstream wire key.
func TestRouteMapsReadModelTools(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool      string
		args      routecontract.Arguments
		wantPath  string
		wantQuery map[string]string
	}{
		{
			tool: "list_advisories",
			args: routecontract.Arguments{
				"severity": "CRITICAL", "ecosystem": "npm", "kev": true, "q": "CVE-2026",
				"after_cvss": 9.8, "after_advisory_key": "adv-1", "limit": 25,
			},
			wantPath: "/api/v0/supply-chain/advisories",
			wantQuery: map[string]string{
				"after_advisory_key": "adv-1", "after_cvss": "9.8", "ecosystem": "npm",
				"kev": "true", "limit": "25", "q": "CVE-2026", "severity": "CRITICAL",
			},
		},
		{
			tool: "list_sbom_components",
			args: routecontract.Arguments{
				"purl": "pkg:npm/lodash@4.17.21", "ecosystem": "npm", "package_name": "lodash",
				"version": "4.17.21", "subject_digest": "sha256:abc", "license": "MIT",
				"repository_id": "repository:r_1", "workload_id": "workload:api",
				"scope_id": "scope-1", "cursor": "c1", "limit": 10,
			},
			wantPath: "/api/v0/supply-chain/sbom-components",
			wantQuery: map[string]string{
				"cursor": "c1", "ecosystem": "npm", "license": "MIT", "limit": "10",
				"package_name": "lodash", "purl": "pkg:npm/lodash@4.17.21",
				"repository_id": "repository:r_1", "scope_id": "scope-1",
				"subject_digest": "sha256:abc", "version": "4.17.21", "workload_id": "workload:api",
			},
		},
		{
			tool: "list_code_scanning_alerts",
			args: routecontract.Arguments{
				"repository_id": "repository:r_1", "state": "open", "severity": "high",
				"rule_id": "go/sqli", "provider": "github", "scope_id": "scope-1", "cursor": "c2",
			},
			wantPath: "/api/v0/supply-chain/code-scanning/alerts",
			wantQuery: map[string]string{
				"cursor": "c2", "limit": "50", "provider": "github", "repository_id": "repository:r_1",
				"rule_id": "go/sqli", "scope_id": "scope-1", "severity": "high", "state": "open",
			},
		},
		{
			tool: "list_secret_scanning_alerts",
			args: routecontract.Arguments{
				"repository_id": "repository:r_1", "state": "open", "secret_type": "aws_access_key_id",
				"validity": "active", "resolution": "revoked", "provider": "github", "scope_id": "scope-1",
			},
			wantPath: "/api/v0/supply-chain/secret-scanning/alerts",
			wantQuery: map[string]string{
				"cursor": "", "limit": "50", "provider": "github", "repository_id": "repository:r_1",
				"resolution": "revoked", "scope_id": "scope-1", "secret_type": "aws_access_key_id",
				"state": "open", "validity": "active",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()
			req, handled, err := Route(tc.tool, tc.args)
			if err != nil || !handled {
				t.Fatalf("Route(%s) handled=%v err=%v, want handled without error", tc.tool, handled, err)
			}
			if req.Method != "GET" || req.Path != tc.wantPath {
				t.Fatalf("Route(%s) = %s %s, want GET %s", tc.tool, req.Method, req.Path, tc.wantPath)
			}
			if !reflect.DeepEqual(req.Query, tc.wantQuery) {
				t.Fatalf("Route(%s) query = %#v, want %#v", tc.tool, req.Query, tc.wantQuery)
			}
		})
	}
}

// TestRouteVulnerabilityDetailEscapesAdvisoryID proves the advisory id is a
// single escaped path segment and the route carries no query.
func TestRouteVulnerabilityDetailEscapesAdvisoryID(t *testing.T) {
	t.Parallel()

	req, handled, err := Route("get_vulnerability_detail", routecontract.Arguments{"advisory_id": "GHSA-xxxx/yyyy"})
	if err != nil || !handled {
		t.Fatalf("Route(get_vulnerability_detail) handled=%v err=%v", handled, err)
	}
	if want := "/api/v0/supply-chain/vulnerabilities/GHSA-xxxx%2Fyyyy"; req.Path != want {
		t.Fatalf("path = %q, want %q", req.Path, want)
	}
	if req.Query != nil {
		t.Fatalf("query = %#v, want nil", req.Query)
	}
}

// TestRouteAdvisoriesKEVThreeState proves kev stays absent when unset and an
// explicit false is forwarded (it excludes KEV rows rather than disabling the
// filter), and that a non-boolean kev fails closed with a typed error instead
// of being dropped into an unfiltered catalog read.
func TestRouteAdvisoriesKEVThreeState(t *testing.T) {
	t.Parallel()

	req, _, err := Route("list_advisories", routecontract.Arguments{})
	if err != nil {
		t.Fatalf("unset kev: err = %v", err)
	}
	if _, ok := req.Query["kev"]; ok {
		t.Fatalf("unset kev forwarded: %#v", req.Query)
	}
	if _, ok := req.Query["after_cvss"]; ok {
		t.Fatalf("unset after_cvss forwarded: %#v", req.Query)
	}

	req, _, err = Route("list_advisories", routecontract.Arguments{"kev": false})
	if err != nil || req.Query["kev"] != "false" {
		t.Fatalf("kev=false: query=%#v err=%v, want kev=false", req.Query, err)
	}

	for _, bad := range []any{"true", 1, map[string]any{}} {
		_, handled, err := Route("list_advisories", routecontract.Arguments{"kev": bad})
		if !handled {
			t.Fatalf("kev=%#v: not handled", bad)
		}
		if err == nil || err.Error() != "kev must be a boolean" {
			t.Fatalf("kev=%#v: err = %v, want \"kev must be a boolean\"", bad, err)
		}
	}
}

// TestRouteAdvisoriesAfterCVSSEncodings covers the numeric cursor encodings a
// caller or JSON decoder can produce.
func TestRouteAdvisoriesAfterCVSSEncodings(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		in   any
		want string
		set  bool
	}{
		{float64(7.5), "7.5", true},
		{int(9), "9", true},
		{int64(10), "10", true},
		{"8.1", "8.1", true},
		{true, "", false},
	} {
		req, _, err := Route("list_advisories", routecontract.Arguments{"after_cvss": tc.in})
		if err != nil {
			t.Fatalf("after_cvss=%#v: err = %v", tc.in, err)
		}
		got, ok := req.Query["after_cvss"]
		if ok != tc.set || got != tc.want {
			t.Fatalf("after_cvss=%#v: got %q (set=%v), want %q (set=%v)", tc.in, got, ok, tc.want, tc.set)
		}
	}
}

// TestRouteLeavesOtherToolsUnhandled keeps the family disjoint from its
// neighbours.
func TestRouteLeavesOtherToolsUnhandled(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"list_advisory_evidence", "list_supply_chain_impact_findings", "list_ci_cd_runs"} {
		if _, handled, err := Route(name, routecontract.Arguments{}); handled || err != nil {
			t.Fatalf("Route(%s) handled=%v err=%v, want unhandled", name, handled, err)
		}
	}
}
