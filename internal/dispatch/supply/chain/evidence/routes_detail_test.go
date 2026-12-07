// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package supplychainevidencetools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteDefaultsAndForwardsAdvisoryEvidenceDetailAndLimit(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name      string
		detail    any
		limit     any
		wantDet   string
		wantLimit string
	}{
		{name: "absent defaults detail=summary and limit=10", detail: nil, limit: nil, wantDet: "summary", wantLimit: "10"},
		{name: "empty detail defaults to summary", detail: "", limit: nil, wantDet: "summary", wantLimit: "10"},
		{name: "whitespace-only detail defaults to summary", detail: " \t\n ", limit: nil, wantDet: "summary", wantLimit: "10"},
		{name: "non-string detail defaults to summary", detail: 42, limit: nil, wantDet: "summary", wantLimit: "10"},
		{name: "explicit summary", detail: "summary", limit: nil, wantDet: "summary", wantLimit: "10"},
		{name: "explicit handles", detail: "handles", limit: nil, wantDet: "handles", wantLimit: "10"},
		{name: "explicit full with explicit limit", detail: "full", limit: 25, wantDet: "full", wantLimit: "25"},
		{name: "padded value forwarded verbatim", detail: " summary ", limit: nil, wantDet: " summary ", wantLimit: "10"},
		{name: "invalid detail forwarded verbatim", detail: "invalid", limit: 5, wantDet: "invalid", wantLimit: "5"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			args := routecontract.Arguments{"cve_id": "CVE-2026-0001"}
			if tt.detail != nil {
				args["detail"] = tt.detail
			}
			if tt.limit != nil {
				args["limit"] = tt.limit
			}
			request, handled := Route("list_advisory_evidence", args)
			if !handled {
				t.Fatal("Route handled = false, want true")
			}
			if request.Method != "GET" || request.Path != "/api/v0/supply-chain/advisories/evidence" {
				t.Fatalf("Route = %s %s, want GET /api/v0/supply-chain/advisories/evidence", request.Method, request.Path)
			}
			if got := request.Query["detail"]; got != tt.wantDet {
				t.Errorf("detail = %q, want %q", got, tt.wantDet)
			}
			if got := request.Query["limit"]; got != tt.wantLimit {
				t.Errorf("limit = %q, want %q", got, tt.wantLimit)
			}
		})
	}

	// No sibling route in the family reads detail.
	for _, toolName := range []string{
		"get_vulnerability_scanner_read_contract",
		"list_sbom_attestation_attachments",
		"count_sbom_attestation_attachments",
		"get_sbom_attestation_attachment_inventory",
	} {
		request, handled := Route(toolName, routecontract.Arguments{"detail": "handles"})
		if !handled {
			t.Fatalf("Route(%s) handled = false, want true", toolName)
		}
		if value, present := request.Query["detail"]; present {
			t.Errorf("Route(%s) carries detail = %q, want absent", toolName, value)
		}
	}
}
