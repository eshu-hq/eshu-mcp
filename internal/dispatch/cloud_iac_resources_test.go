// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"reflect"
	"testing"
)

// TestCloudAndIaCResourceRouteResolution pins route resolution for the three
// eshu-hq/eshu#12223 read-only tools: defaults, optional filters, keyset
// cursors, boolean/limit edge cases, and dropping undeclared keys.
func TestCloudAndIaCResourceRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name:      "list_cloud_resources defaults",
			tool:      "list_cloud_resources",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/resources",
			wantQuery: map[string]string{"limit": "50"},
		},
		{
			name: "list_cloud_resources all filters and ignores unknown keys",
			tool: "list_cloud_resources",
			args: map[string]any{
				"provider":            "aws",
				"resource_type":       "aws_ec2_instance",
				"region":              "us-east-1",
				"account_id":          "123456789012",
				"service_kind":        "ec2",
				"state":               "running",
				"management_origin":   "applied",
				"owning_repo_id":      "repository:infra",
				"q":                   "web",
				"after_resource_type": "aws_ec2_instance",
				"after_id":            "i-0123",
				"limit":               25,
				"unknown_extra":       "must-not-forward",
			},
			wantPath: "/api/v0/cloud/resources",
			wantQuery: map[string]string{
				"provider":            "aws",
				"resource_type":       "aws_ec2_instance",
				"region":              "us-east-1",
				"account_id":          "123456789012",
				"service_kind":        "ec2",
				"state":               "running",
				"management_origin":   "applied",
				"owning_repo_id":      "repository:infra",
				"q":                   "web",
				"after_resource_type": "aws_ec2_instance",
				"after_id":            "i-0123",
				"limit":               "25",
			},
		},
		{
			name:      "list_cloud_resources non-positive limit omitted",
			tool:      "list_cloud_resources",
			args:      map[string]any{"provider": "aws", "limit": 0},
			wantPath:  "/api/v0/cloud/resources",
			wantQuery: map[string]string{"provider": "aws"},
		},
		{
			name:      "count_cloud_resources defaults",
			tool:      "count_cloud_resources",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/resources/summary",
			wantQuery: map[string]string{"group_by": "resource_type", "limit": "100"},
		},
		{
			name: "count_cloud_resources all filters and ignores unknown keys",
			tool: "count_cloud_resources",
			args: map[string]any{
				"group_by":          "management_origin",
				"provider":          "aws",
				"resource_type":     "aws_s3_bucket",
				"region":            "us-west-2",
				"account_id":        "123456789012",
				"service_kind":      "s3",
				"state":             "available",
				"management_origin": "declared",
				"owning_repo_id":    "repository:storage",
				"q":                 "logs",
				"limit":             200,
				"unknown_extra":     "must-not-forward",
			},
			wantPath: "/api/v0/cloud/resources/summary",
			wantQuery: map[string]string{
				"group_by":          "management_origin",
				"provider":          "aws",
				"resource_type":     "aws_s3_bucket",
				"region":            "us-west-2",
				"account_id":        "123456789012",
				"service_kind":      "s3",
				"state":             "available",
				"management_origin": "declared",
				"owning_repo_id":    "repository:storage",
				"q":                 "logs",
				"limit":             "200",
			},
		},
		{
			name:      "list_iac_resources defaults",
			tool:      "list_iac_resources",
			args:      map[string]any{},
			wantPath:  "/api/v0/iac/resources",
			wantQuery: map[string]string{"limit": "50"},
		},
		{
			name: "list_iac_resources all filters with facets and ignores unknown keys",
			tool: "list_iac_resources",
			args: map[string]any{
				"kind":           "module",
				"q":              "vpc",
				"type":           "aws_vpc",
				"provider":       "aws",
				"module":         "network",
				"repository":     "repository:infra",
				"include_facets": true,
				"after_name":     "main",
				"after_id":       "mod:1",
				"limit":          75,
				"unknown_extra":  "must-not-forward",
			},
			wantPath: "/api/v0/iac/resources",
			wantQuery: map[string]string{
				"kind":           "module",
				"q":              "vpc",
				"type":           "aws_vpc",
				"provider":       "aws",
				"module":         "network",
				"repository":     "repository:infra",
				"include_facets": "true",
				"after_name":     "main",
				"after_id":       "mod:1",
				"limit":          "75",
			},
		},
		{
			name:      "list_iac_resources include_facets false omitted",
			tool:      "list_iac_resources",
			args:      map[string]any{"kind": "backend", "include_facets": false, "limit": 10},
			wantPath:  "/api/v0/iac/resources",
			wantQuery: map[string]string{"kind": "backend", "limit": "10"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute(tc.tool, tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(%s) error = %v, want nil", tc.tool, err)
			}
			if route.Method != "GET" {
				t.Errorf("Method = %q, want GET", route.Method)
			}
			if route.Path != tc.wantPath {
				t.Errorf("Path = %q, want %q", route.Path, tc.wantPath)
			}
			if route.Body != nil {
				t.Errorf("Body = %#v, want nil", route.Body)
			}
			if !reflect.DeepEqual(route.Query, tc.wantQuery) {
				t.Errorf("Query = %#v, want %#v", route.Query, tc.wantQuery)
			}
		})
	}
}

// TestCloudAndIaCResourceDispatchToCore proves all three eshu-hq/eshu#12223
// tools dispatch over HTTP GET with caller Authorization preserved.
func TestCloudAndIaCResourceDispatchToCore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery string
	}{
		{
			tool: "list_cloud_resources",
			args: map[string]any{
				"provider":          "aws",
				"resource_type":     "aws_rds_db_instance",
				"management_origin": "observed",
				"limit":             15,
			},
			wantPath:  "/api/v0/cloud/resources",
			wantQuery: "limit=15&management_origin=observed&provider=aws&resource_type=aws_rds_db_instance",
		},
		{
			tool: "count_cloud_resources",
			args: map[string]any{
				"group_by": "region",
				"provider": "aws",
				"limit":    20,
			},
			wantPath:  "/api/v0/cloud/resources/summary",
			wantQuery: "group_by=region&limit=20&provider=aws",
		},
		{
			tool: "list_iac_resources",
			args: map[string]any{
				"kind":           "state-resource",
				"provider":       "aws",
				"include_facets": true,
				"limit":          10,
			},
			wantPath:  "/api/v0/iac/resources",
			wantQuery: "include_facets=true&kind=state-resource&limit=10&provider=aws",
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()

			stub := &stubCore{status: 200, body: `{"data":{"items":[]},"truth":null,"error":null}`}
			result, err := dispatchAgainstStub(t, stub, tc.tool, tc.args, "Bearer [REDACTED]", DefaultOptions())
			if err != nil {
				t.Fatalf("Dispatch(%s) error = %v, want nil", tc.tool, err)
			}
			if result.IsError {
				t.Errorf("Dispatch(%s) IsError = true, want false", tc.tool)
			}
			if stub.seenMethod != "GET" {
				t.Errorf("method = %q, want GET", stub.seenMethod)
			}
			if stub.seenPath != tc.wantPath {
				t.Errorf("path = %q, want %q", stub.seenPath, tc.wantPath)
			}
			if stub.seenQuery != tc.wantQuery {
				t.Errorf("query = %q, want %q", stub.seenQuery, tc.wantQuery)
			}
			if stub.seenAuth != "Bearer [REDACTED]" {
				t.Errorf("Authorization = %q, want caller credential verbatim", stub.seenAuth)
			}
		})
	}
}
