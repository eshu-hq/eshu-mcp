// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"reflect"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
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

// TestCloudAndIaCResourceRouteForwardedKeysDeclaredInSchema binds the live
// dispatcher filter slices and resolved GET query maps directly to the served
// tool schemas so adding any undeclared forwarded key in routes_cloud_inventory
// or routes_iac fails immediately.
func TestCloudAndIaCResourceRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool        string
		stringKeys  []string
		extraInputs map[string]any
	}{
		{
			tool:       "list_cloud_resources",
			stringKeys: cloudResourcesStringFilterKeys,
			extraInputs: map[string]any{
				"limit": 25,
				// eshu#12976 object filters (eshu-mcp#141).
				"attributes":       map[string]any{"runtime": "nodejs26.x"},
				"attribute_prefix": map[string]any{"runtime": "nodejs26"},
			},
		},
		{
			tool:       "count_cloud_resources",
			stringKeys: cloudResourcesSummaryStringFilterKeys,
			extraInputs: map[string]any{
				"group_by": "region", "limit": 25, "offset": 40, "include_catalog": true,
				"attributes":       map[string]any{"multi_az": true},
				"attribute_prefix": map[string]any{"engine": "postgres"},
			},
		},
		{
			tool:        "list_iac_resources",
			stringKeys:  iacResourcesStringFilterKeys,
			extraInputs: map[string]any{"include_facets": true, "limit": 25},
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()

			def, ok := registry.Definition(tc.tool)
			if !ok {
				t.Fatalf("registry.Definition(%s) missing", tc.tool)
			}
			schema, ok := def.InputSchema.(map[string]any)
			if !ok {
				t.Fatalf("InputSchema for %s is %T, want map[string]any", tc.tool, def.InputSchema)
			}
			props, ok := schema["properties"].(map[string]any)
			if !ok {
				t.Fatalf("InputSchema properties for %s is %T, want map[string]any", tc.tool, schema["properties"])
			}

			args := make(map[string]any, len(tc.stringKeys)+len(tc.extraInputs))
			for _, key := range tc.stringKeys {
				if _, declared := props[key]; !declared {
					t.Errorf("%s dispatcher forwards undeclared filter key %q", tc.tool, key)
				}
				args[key] = "probe-" + key
			}
			for key, val := range tc.extraInputs {
				if _, declared := props[key]; !declared {
					t.Errorf("%s dispatcher forwards undeclared extra key %q", tc.tool, key)
				}
				args[key] = val
			}

			route, err := ResolveRoute(tc.tool, args)
			if err != nil {
				t.Fatalf("ResolveRoute(%s) error = %v, want nil", tc.tool, err)
			}
			for qk := range route.Query {
				if _, declared := props[qk]; !declared {
					t.Errorf("%s ResolveRoute emitted undeclared query key %q", tc.tool, qk)
				}
			}
			for pk := range props {
				if pk == "fields" {
					continue
				}
				if _, emitted := route.Query[pk]; !emitted {
					t.Errorf("%s schema declares property %q that ResolveRoute did not emit", tc.tool, pk)
				}
			}
		})
	}
}
