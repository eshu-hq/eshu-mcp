// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"math"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	terraformtools "github.com/eshu-hq/eshu-mcp/internal/dispatch/terraform"
)

// TestDNSAndTerraformCatalogRouteResolution pins route resolution for the three
// Wave 3 read-only tools (eshu-hq/eshu#12224 and eshu-hq/eshu#12225): defaults,
// optional filters, verbatim forwarding of wrong-typed and non-integral scalar
// arguments, whitespace trimming, and dropping undeclared keys.
func TestDNSAndTerraformCatalogRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name:      "list_dns_records defaults",
			tool:      "list_dns_records",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: map[string]string{"limit": "50"},
		},
		{
			name: "list_dns_records all filters and ignores unknown keys",
			tool: "list_dns_records",
			args: map[string]any{
				"provider":         "aws",
				"account_id":       "123456789012",
				"hosted_zone_id":   "Z123456",
				"hosted_zone_name": "example.com",
				"record_name":      "api.example.com",
				"record_type":      "A",
				"target":           "10.0.0.1",
				"owning_repo_id":   "repository:infra",
				"limit":            25,
				"cursor":           "dns-cursor-1",
				"unknown_extra":    "must-not-forward",
			},
			wantPath: "/api/v0/cloud/dns-records",
			wantQuery: map[string]string{
				"provider":         "aws",
				"account_id":       "123456789012",
				"hosted_zone_id":   "Z123456",
				"hosted_zone_name": "example.com",
				"record_name":      "api.example.com",
				"record_type":      "A",
				"target":           "10.0.0.1",
				"owning_repo_id":   "repository:infra",
				"limit":            "25",
				"cursor":           "dns-cursor-1",
			},
		},
		{
			name: "list_dns_records forwards wrong-typed and non-integral scalars verbatim",
			tool: "list_dns_records",
			args: map[string]any{
				"provider":         123,
				"record_type":      true,
				"limit":            2.5,
				"account_id":       int64(99),
				"hosted_zone_id":   float32(1.25),
				"hosted_zone_name": math.NaN(),
				"record_name":      "   ",
				"target":           nil,
			},
			wantPath: "/api/v0/cloud/dns-records",
			wantQuery: map[string]string{
				"provider":         "123",
				"record_type":      "true",
				"limit":            "2.5",
				"account_id":       "99",
				"hosted_zone_id":   "1.25",
				"hosted_zone_name": "NaN",
			},
		},
		{
			name:      "list_dns_records forwards zero and string limit verbatim",
			tool:      "list_dns_records",
			args:      map[string]any{"provider": "gcp", "limit": 0},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: map[string]string{"provider": "gcp", "limit": "0"},
		},
		{
			name:      "list_dns_records forwards non-numeric limit string verbatim",
			tool:      "list_dns_records",
			args:      map[string]any{"provider": "azure", "limit": "not-an-int"},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: map[string]string{"provider": "azure", "limit": "not-an-int"},
		},
		{
			name:      "list_terraform_providers defaults",
			tool:      "list_terraform_providers",
			args:      map[string]any{},
			wantPath:  "/api/v0/terraform/providers",
			wantQuery: map[string]string{},
		},
		{
			name: "list_terraform_providers all filters and ignores unknown keys",
			tool: "list_terraform_providers",
			args: map[string]any{
				"provider_source": "hashicorp/aws",
				"repo_id":         "repository:infra",
				"source_kind":     "lockfile",
				"version_below":   "5.42.0",
				"major_below":     5,
				"group_by":        "provider_source",
				"limit":           25,
				"cursor":          "prov-cursor-1",
				"unknown_extra":   "must-not-forward",
			},
			wantPath: "/api/v0/terraform/providers",
			wantQuery: map[string]string{
				"provider_source": "hashicorp/aws",
				"repo_id":         "repository:infra",
				"source_kind":     "lockfile",
				"version_below":   "5.42.0",
				"major_below":     "5",
				"group_by":        "provider_source",
				"limit":           "25",
				"cursor":          "prov-cursor-1",
			},
		},
		{
			name: "list_terraform_providers forwards wrong-typed and non-integral scalars verbatim",
			tool: "list_terraform_providers",
			args: map[string]any{
				"provider_source": 123,
				"source_kind":     true,
				"major_below":     5.5,
				"limit":           "not-an-int",
				"group_by":        42,
			},
			wantPath: "/api/v0/terraform/providers",
			wantQuery: map[string]string{
				"provider_source": "123",
				"source_kind":     "true",
				"major_below":     "5.5",
				"limit":           "not-an-int",
				"group_by":        "42",
			},
		},
		{
			name:      "list_terraform_modules defaults",
			tool:      "list_terraform_modules",
			args:      map[string]any{},
			wantPath:  "/api/v0/terraform/modules",
			wantQuery: map[string]string{},
		},
		{
			name: "list_terraform_modules all filters and ignores unknown keys",
			tool: "list_terraform_modules",
			args: map[string]any{
				"source":        "terraform-aws-modules/vpc/aws",
				"source_kind":   "registry",
				"version_below": "5.5.0",
				"repo_id":       "repository:infra",
				"group_by":      "source_version",
				"limit":         30,
				"cursor":        "mod-cursor-1",
				"unknown_extra": "must-not-forward",
			},
			wantPath: "/api/v0/terraform/modules",
			wantQuery: map[string]string{
				"source":        "terraform-aws-modules/vpc/aws",
				"source_kind":   "registry",
				"version_below": "5.5.0",
				"repo_id":       "repository:infra",
				"group_by":      "source_version",
				"limit":         "30",
				"cursor":        "mod-cursor-1",
			},
		},
		{
			name: "list_terraform_modules forwards wrong-typed and non-integral scalars verbatim",
			tool: "list_terraform_modules",
			args: map[string]any{
				"source_kind": 99,
				"limit":       2.5,
				"group_by":    false,
				"repo_id":     math.Inf(1),
			},
			wantPath: "/api/v0/terraform/modules",
			wantQuery: map[string]string{
				"source_kind": "99",
				"limit":       "2.5",
				"group_by":    "false",
				"repo_id":     "+Inf",
			},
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

// TestDNSAndTerraformCatalogDispatchToCore proves all three Wave 3 tools
// dispatch over HTTP GET with caller Authorization preserved and pass through
// both upstream 200 envelopes and upstream 400 error responses.
func TestDNSAndTerraformCatalogDispatchToCore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery string
		body      string
		wantField string
	}{
		{
			tool: "list_dns_records",
			args: map[string]any{
				"provider":    "aws",
				"record_type": "CNAME",
				"limit":       15,
			},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: "limit=15&provider=aws&record_type=CNAME",
			body:      `{"data":{"records":[{"record_name":"app.example.com"}],"count":1,"limit":15,"truncated":false},"truth":null,"error":null}`,
			wantField: "records",
		},
		{
			tool: "list_terraform_providers",
			args: map[string]any{
				"provider_source": "hashicorp/aws",
				"major_below":     5,
				"limit":           20,
			},
			wantPath:  "/api/v0/terraform/providers",
			wantQuery: "limit=20&major_below=5&provider_source=hashicorp%2Faws",
			body:      `{"data":{"items":[{"provider_source":"registry.terraform.io/hashicorp/aws"}],"count":1,"limit":20,"truncated":false},"truth":null,"error":null}`,
			wantField: "items",
		},
		{
			tool: "list_terraform_modules",
			args: map[string]any{
				"source_kind":   "registry",
				"version_below": "5.5.0",
				"limit":         10,
			},
			wantPath:  "/api/v0/terraform/modules",
			wantQuery: "limit=10&source_kind=registry&version_below=5.5.0",
			body:      `{"data":{"items":[{"source":"terraform-aws-modules/vpc/aws"}],"count":1,"limit":10,"truncated":false},"truth":null,"error":null}`,
			wantField: "items",
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool+"/ok", func(t *testing.T) {
			t.Parallel()

			stub := &stubCore{status: 200, body: tc.body}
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
			if result.Envelope == nil {
				t.Fatalf("Dispatch(%s) Envelope = nil, want parsed response envelope", tc.tool)
			}
			data, ok := result.Envelope.Data.(map[string]any)
			if !ok {
				t.Fatalf("Envelope.Data = %T, want map[string]any", result.Envelope.Data)
			}
			if _, ok := data[tc.wantField]; !ok {
				t.Errorf("Envelope.Data = %v, want upstream key %q", data, tc.wantField)
			}
			rendered := RenderToolResult(tc.tool, result)
			if rendered.IsError || rendered.StructuredContent == nil {
				t.Errorf("RenderToolResult(%s) = %+v, want non-error with structuredContent", tc.tool, rendered)
			}
		})

		t.Run(tc.tool+"/upstream_400", func(t *testing.T) {
			t.Parallel()

			stub := &stubCore{
				status: 400,
				body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"limit must be an integer between 1 and 200"}}`,
			}
			result, err := dispatchAgainstStub(t, stub, tc.tool, map[string]any{"limit": 2.5}, "Bearer [REDACTED]", DefaultOptions())
			if err != nil {
				t.Fatalf("Dispatch(%s) error = %v, want nil", tc.tool, err)
			}
			if !result.IsError {
				t.Fatalf("Dispatch(%s) IsError = false on HTTP 400, want true", tc.tool)
			}
			if stub.seenQuery != "limit=2.5" {
				t.Errorf("query = %q, want limit=2.5 forwarded verbatim", stub.seenQuery)
			}
			if result.Envelope == nil || result.Envelope.Error == nil {
				t.Fatalf("Envelope.Error = nil on HTTP 400, want upstream error envelope")
			}
			if !strings.Contains(result.Envelope.Error.Message, "limit must be an integer between 1 and 200") {
				t.Errorf("Envelope.Error.Message = %q, want upstream 400 message passed through", result.Envelope.Error.Message)
			}
			rendered := RenderToolResult(tc.tool, result)
			if !rendered.IsError || len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, "limit must be an integer between 1 and 200") {
				t.Errorf("rendered error = %+v, want upstream 400 text passed through", rendered)
			}
		})
	}
}

// TestDNSAndTerraformCatalogRouteForwardedKeysDeclaredInSchema binds the live
// dispatcher filter slices and resolved GET query maps directly to the served
// tool schemas so adding any undeclared forwarded key or omitting a schema
// property in routes_cloud_inventory or internal/dispatch/terraform fails.
func TestDNSAndTerraformCatalogRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool       string
		filterKeys []string
	}{
		{
			tool:       "list_dns_records",
			filterKeys: cloudDNSRecordsFilterKeys,
		},
		{
			tool:       terraformtools.ProvidersToolName,
			filterKeys: terraformtools.ProviderFilterKeys,
		},
		{
			tool:       terraformtools.ModulesToolName,
			filterKeys: terraformtools.ModuleFilterKeys,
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

			args := make(map[string]any, len(tc.filterKeys))
			for _, key := range tc.filterKeys {
				if _, declared := props[key]; !declared {
					t.Errorf("%s dispatcher forwards undeclared filter key %q", tc.tool, key)
				}
				args[key] = "probe-" + key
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
