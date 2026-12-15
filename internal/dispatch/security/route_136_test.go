// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestSecurityTriage136Routes(t *testing.T) {
	t.Parallel()

	t.Run("list_security_findings_forwards_new_triage_params", func(t *testing.T) {
		t.Parallel()
		req, ok := Route(FindingsToolName, routecontract.Arguments{
			"since":             "2026-12-01T00:00:00Z",
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-11-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:sts::111122223333:assumed-role/admin/sess",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "sess",
			"include_samples":   true,
			"paged":             false,
			"view":              "compact",
			"undeclared":        "drop-me",
		})
		if !ok {
			t.Fatalf("Route(%s) handled = false", FindingsToolName)
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/findings" {
			t.Fatalf("Route = %s %s, want GET /api/v0/security/findings", req.Method, req.Path)
		}
		want := map[string]string{
			"since":             "2026-12-01T00:00:00Z",
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-11-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:sts::111122223333:assumed-role/admin/sess",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "sess",
			"include_samples":   "true",
			"paged":             "false",
			"view":              "compact",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("count_security_findings_forwards_new_triage_params", func(t *testing.T) {
		t.Parallel()
		req, ok := Route(FindingsSummaryToolName, routecontract.Arguments{
			"group_by":          "finding_type",
			"sort":              "critical_desc",
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-11-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:iam::111122223333:role/admin",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "sess",
			"include_samples":   false,
			"paged":             true, // not declared on summary; must be ignored
		})
		if !ok {
			t.Fatalf("Route(%s) handled = false", FindingsSummaryToolName)
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/findings/summary" {
			t.Fatalf("Route = %s %s, want GET /api/v0/security/findings/summary", req.Method, req.Path)
		}
		want := map[string]string{
			"group_by":          "finding_type",
			"sort":              "critical_desc",
			"until":             "2026-12-15T00:00:00Z",
			"first_seen_since":  "2026-11-01T00:00:00Z",
			"first_seen_until":  "2026-12-15T00:00:00Z",
			"remote_ip":         "95.131.86.34",
			"principal_arn":     "arn:aws:iam::111122223333:role/admin",
			"access_key_id":     "ASIAIOSFODNN7EXAMPLE",
			"role_session_name": "sess",
			"include_samples":   "false",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("get_security_findings_coverage", func(t *testing.T) {
		t.Parallel()
		req, ok := Route(FindingsCoverageToolName, routecontract.Arguments{
			"account_id":     "111122223333",
			"region":         "us-east-1",
			"source_service": "guardduty",
			"status":         "capped",
			"limit":          float64(25),
			"offset":         float64(10),
			"extra":          "ignored",
		})
		if !ok {
			t.Fatalf("Route(%s) handled = false", FindingsCoverageToolName)
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/findings/coverage" || req.Body != nil {
			t.Fatalf("Route = %s %s body=%v", req.Method, req.Path, req.Body)
		}
		want := map[string]string{
			"account_id":     "111122223333",
			"region":         "us-east-1",
			"source_service": "guardduty",
			"status":         "capped",
			"limit":          "25",
			"offset":         "10",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("get_security_cloudtrail_activity", func(t *testing.T) {
		t.Parallel()
		req, ok := Route(CloudTrailActivityToolName, routecontract.Arguments{
			"finding_uid":  "csf:gd:123",
			"account_id":   "111122223333",
			"region":       "us-west-2",
			"anchor_kind":  "access_key_id",
			"anchor_value": "ASIAIOSFODNN7EXAMPLE",
			"limit":        float64(10),
			"offset":       float64(0),
			"extra":        "ignored",
		})
		if !ok {
			t.Fatalf("Route(%s) handled = false", CloudTrailActivityToolName)
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/cloudtrail/activity" || req.Body != nil {
			t.Fatalf("Route = %s %s body=%v", req.Method, req.Path, req.Body)
		}
		want := map[string]string{
			"finding_uid":  "csf:gd:123",
			"account_id":   "111122223333",
			"region":       "us-west-2",
			"anchor_kind":  "access_key_id",
			"anchor_value": "ASIAIOSFODNN7EXAMPLE",
			"limit":        "10",
			"offset":       "0",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})
}
