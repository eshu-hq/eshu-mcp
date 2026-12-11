// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteWave3SecurityPostureAndTrustedAdvisor(t *testing.T) {
	t.Parallel()

	t.Run("count_compute_posture", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(ComputePostureSummaryToolName, routecontract.Arguments{
			"account_id":         "123456789012",
			"env":                "PROD",
			"region":             "us-east-1",
			"resource_type":      "AWS_EC2_INSTANCE",
			"platform":           "Ubuntu 20.04",
			"eol_only":           true,
			"exposure_tier":      "INTERNET_FACING",
			"has_public_exploit": true,
			"fix_available":      false,
			"image_digest":       "sha256:abcdef",
			"scan_status":        "ACTIVE",
			"group_by":           "platform",
			"limit":              float64(25),
			"ignored_extra":      "drop-me",
		})
		if !handled {
			t.Fatal("count_compute_posture not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/compute-posture/summary" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{
			"account_id":         "123456789012",
			"env":                "PROD",
			"region":             "us-east-1",
			"resource_type":      "AWS_EC2_INSTANCE",
			"platform":           "Ubuntu 20.04",
			"eol_only":           "true",
			"exposure_tier":      "INTERNET_FACING",
			"has_public_exploit": "true",
			"fix_available":      "false",
			"image_digest":       "sha256:abcdef",
			"scan_status":        "ACTIVE",
			"group_by":           "platform",
			"limit":              "25",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("list_compute_posture", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(ComputePostureListToolName, routecontract.Arguments{
			"account_id":         "123456789012",
			"env":                "NON-PROD",
			"region":             nil,
			"eol_only":           false,
			"has_public_exploit": true,
			"fix_available":      true,
			"limit":              float64(10),
			"offset":             float64(20),
			"group_by":           "not-a-list-param",
		})
		if !handled {
			t.Fatal("list_compute_posture not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/compute-posture" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{
			"account_id":         "123456789012",
			"env":                "NON-PROD",
			"eol_only":           "false",
			"has_public_exploit": "true",
			"fix_available":      "true",
			"limit":              "10",
			"offset":             "20",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("get_security_remediation_progress", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(RemediationProgressToolName, routecontract.Arguments{
			"account_id":           "123456789012",
			"region":               "us-west-2",
			"resource_type":        "AWS_ECR_CONTAINER_IMAGE",
			"cve_id":               "CVE-2024-3094",
			"project_key":          "SEC",
			"baseline_date":        "2026-11-01",
			"baseline_window_days": float64(30),
			"current_date":         "2026-12-01",
			"max_deltas":           float64(50),
			"max_tickets":          float64(25),
		})
		if !handled {
			t.Fatal("get_security_remediation_progress not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/remediation/progress" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{
			"account_id":           "123456789012",
			"region":               "us-west-2",
			"resource_type":        "AWS_ECR_CONTAINER_IMAGE",
			"cve_id":               "CVE-2024-3094",
			"project_key":          "SEC",
			"baseline_date":        "2026-11-01",
			"baseline_window_days": "30",
			"current_date":         "2026-12-01",
			"max_deltas":           "50",
			"max_tickets":          "25",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("count_trusted_advisor_checks", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(TrustedAdvisorChecksSummaryToolName, routecontract.Arguments{
			"account_id":  "123456789012",
			"check_id":    "chk-1",
			"status":      "ERROR",
			"source":      "ta_check",
			"aws_service": "EC2",
			"category":    "security",
			"group_by":    "aws_service",
			"limit":       float64(20),
		})
		if !handled {
			t.Fatal("count_trusted_advisor_checks not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/trusted-advisor/checks/summary" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{
			"account_id":  "123456789012",
			"check_id":    "chk-1",
			"status":      "ERROR",
			"source":      "ta_check",
			"aws_service": "EC2",
			"category":    "security",
			"group_by":    "aws_service",
			"limit":       "20",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("list_trusted_advisor_checks", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(TrustedAdvisorChecksListToolName, routecontract.Arguments{
			"account_id":  "123456789012",
			"check_id":    "chk-2",
			"status":      "WARNING",
			"source":      "security_hub",
			"aws_service": "IAM",
			"category":    "security",
			"limit":       float64(15),
			"offset":      float64(30),
		})
		if !handled {
			t.Fatal("list_trusted_advisor_checks not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/trusted-advisor/checks" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{
			"account_id":  "123456789012",
			"check_id":    "chk-2",
			"status":      "WARNING",
			"source":      "security_hub",
			"aws_service": "IAM",
			"category":    "security",
			"limit":       "15",
			"offset":      "30",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})

	t.Run("list_trusted_advisor_resources", func(t *testing.T) {
		t.Parallel()
		req, handled := Route(TrustedAdvisorResourcesListToolName, routecontract.Arguments{
			"account_id":         "123456789012",
			"check_id":           "chk-2",
			"status":             "ERROR",
			"target_resource_id": "sg-0123456789abcdef0",
			"resource_arn":       "arn:aws:ec2:us-east-1:123456789012:security-group/sg-0123456789abcdef0",
			"include_excluded":   true,
			"limit":              float64(10),
			"offset":             float64(5),
		})
		if !handled {
			t.Fatal("list_trusted_advisor_resources not handled")
		}
		if req.Method != "GET" || req.Path != "/api/v0/security/trusted-advisor/resources" {
			t.Fatalf("route = %s %s", req.Method, req.Path)
		}
		want := map[string]string{
			"account_id":         "123456789012",
			"check_id":           "chk-2",
			"status":             "ERROR",
			"target_resource_id": "sg-0123456789abcdef0",
			"resource_arn":       "arn:aws:ec2:us-east-1:123456789012:security-group/sg-0123456789abcdef0",
			"include_excluded":   "true",
			"limit":              "10",
			"offset":             "5",
		}
		if !reflect.DeepEqual(req.Query, want) {
			t.Errorf("Query = %#v, want %#v", req.Query, want)
		}
	})
}
