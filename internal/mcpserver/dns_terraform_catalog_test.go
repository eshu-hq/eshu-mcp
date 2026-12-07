// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// TestDirectCallDNSAndTerraformCatalogValid proves direct tools/call dispatches
// list_dns_records, list_cloud_resource_inventory, list_terraform_providers,
// and list_terraform_modules to their expected core HTTP routes with query
// parameters intact and passes through upstream structured responses verbatim.
func TestDirectCallDNSAndTerraformCatalogValid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery string
		coreBody  string
		wantKey   string
	}{
		{
			name:      "list_dns_records default",
			tool:      "list_dns_records",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: "limit=50",
			coreBody:  `{"data":{"records":[{"record_name":"api.example.com","record_type":"A"}],"count":1,"limit":50,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "records",
		},
		{
			name: "list_dns_records filtered",
			tool: "list_dns_records",
			args: map[string]any{
				"provider":         "aws",
				"account_id":       "123456789012",
				"hosted_zone_id":   "Z123456",
				"hosted_zone_name": "example.com",
				"record_name":      "api.example.com",
				"record_type":      "CNAME",
				"target":           "alb-1.us-east-1.elb.amazonaws.com",
				"owning_repo_id":   "repository:infra",
				"limit":            10,
				"cursor":           "opaque-cursor-1",
			},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: "account_id=123456789012&cursor=opaque-cursor-1&hosted_zone_id=Z123456&hosted_zone_name=example.com&limit=10&owning_repo_id=repository%3Ainfra&provider=aws&record_name=api.example.com&record_type=CNAME&target=alb-1.us-east-1.elb.amazonaws.com",
			coreBody:  `{"data":{"records":[],"count":0,"limit":10,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "records",
		},
		{
			name: "list_dns_records cloudflare filtered",
			tool: "list_dns_records",
			args: map[string]any{
				"provider":    "cloudflare",
				"account_id":  "cf-acct-123",
				"record_name": "edge.example.com",
				"record_type": "CNAME",
				"limit":       10,
			},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: "account_id=cf-acct-123&limit=10&provider=cloudflare&record_name=edge.example.com&record_type=CNAME",
			coreBody:  `{"data":{"records":[{"provider":"cloudflare","record_name":"edge.example.com"}],"count":1,"limit":10,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "records",
		},
		{
			name: "list_cloud_resource_inventory cloudflare with account_id",
			tool: "list_cloud_resource_inventory",
			args: map[string]any{
				"provider":   "cloudflare",
				"account_id": "cf-acct-123",
				"limit":      25,
			},
			wantPath:  "/api/v0/cloud/inventory",
			wantQuery: "account_id=cf-acct-123&limit=25&provider=cloudflare",
			coreBody:  `{"data":{"resources":[{"provider":"cloudflare","resource_type":"cloudflare_zone"}],"count":1,"limit":25,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "resources",
		},
		{
			name:      "list_terraform_providers default",
			tool:      "list_terraform_providers",
			args:      map[string]any{},
			wantPath:  "/api/v0/terraform/providers",
			wantQuery: "",
			coreBody:  `{"data":{"items":[{"provider_source":"registry.terraform.io/hashicorp/aws"}],"count":1,"limit":50,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "items",
		},
		{
			name: "list_terraform_providers filtered",
			tool: "list_terraform_providers",
			args: map[string]any{
				"provider_source": "hashicorp/aws",
				"repo_id":         "repository:infra",
				"source_kind":     "lockfile",
				"major_below":     5,
				"group_by":        "provider_source",
				"limit":           25,
				"cursor":          "prov-cursor-1",
			},
			wantPath:  "/api/v0/terraform/providers",
			wantQuery: "cursor=prov-cursor-1&group_by=provider_source&limit=25&major_below=5&provider_source=hashicorp%2Faws&repo_id=repository%3Ainfra&source_kind=lockfile",
			coreBody:  `{"data":{"items":[],"count":0,"limit":25,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "items",
		},
		{
			name:      "list_terraform_modules default",
			tool:      "list_terraform_modules",
			args:      map[string]any{},
			wantPath:  "/api/v0/terraform/modules",
			wantQuery: "",
			coreBody:  `{"data":{"items":[{"source":"terraform-aws-modules/vpc/aws"}],"count":1,"limit":50,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "items",
		},
		{
			name: "list_terraform_modules filtered",
			tool: "list_terraform_modules",
			args: map[string]any{
				"source":        "terraform-aws-modules/vpc/aws",
				"source_kind":   "registry",
				"version_below": "5.10.0",
				"repo_id":       "repository:infra",
				"group_by":      "source_version",
				"limit":         15,
				"cursor":        "mod-cursor-1",
			},
			wantPath:  "/api/v0/terraform/modules",
			wantQuery: "cursor=mod-cursor-1&group_by=source_version&limit=15&repo_id=repository%3Ainfra&source=terraform-aws-modules%2Fvpc%2Faws&source_kind=registry&version_below=5.10.0",
			coreBody:  `{"data":{"items":[],"count":0,"limit":15,"truncated":false},"truth":null,"error":null}`,
			wantKey:   "items",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{t: t, status: 200, body: tc.coreBody}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  "tools/call",
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}

			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			result := mustMap(t, decoded["result"])
			if result["isError"] == true {
				t.Fatalf("direct tools/call(%s) isError = true, want valid dispatch: %v", tc.tool, result)
			}
			if core.calls != 1 {
				t.Fatalf("core calls = %d, want 1", core.calls)
			}
			if core.seenMethod != "GET" {
				t.Errorf("method = %q, want GET", core.seenMethod)
			}
			if core.seenPath != tc.wantPath {
				t.Errorf("path = %q, want %q", core.seenPath, tc.wantPath)
			}
			if core.seenQuery != tc.wantQuery {
				t.Errorf("query = %q, want %q", core.seenQuery, tc.wantQuery)
			}
			structured := mustMap(t, result["structuredContent"])
			data := mustMap(t, structured["data"])
			if _, ok := data[tc.wantKey]; !ok {
				t.Errorf("structuredContent.data = %v, want key %q passed through from upstream", data, tc.wantKey)
			}
		})
	}
}

// TestDirectCallDNSAndTerraformCatalogRejectsInvalid proves direct tools/call
// validates schema enums, bounds, and types for list_dns_records,
// list_terraform_providers, and list_terraform_modules before dispatching.
func TestDirectCallDNSAndTerraformCatalogRejectsInvalid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		tool        string
		args        map[string]any
		wantPath    string
		wantKeyword string
	}{
		{
			name:        "list_dns_records invalid provider enum",
			tool:        "list_dns_records",
			args:        map[string]any{"provider": "oracle"},
			wantPath:    "provider",
			wantKeyword: "enum",
		},
		{
			name:        "list_cloud_resource_inventory invalid provider enum",
			tool:        "list_cloud_resource_inventory",
			args:        map[string]any{"provider": "oracle"},
			wantPath:    "provider",
			wantKeyword: "enum",
		},
		{
			name:        "list_dns_records limit above maximum",
			tool:        "list_dns_records",
			args:        map[string]any{"limit": 201},
			wantPath:    "limit",
			wantKeyword: "maximum",
		},
		{
			name:        "list_terraform_providers invalid source_kind enum",
			tool:        "list_terraform_providers",
			args:        map[string]any{"source_kind": "plan"},
			wantPath:    "source_kind",
			wantKeyword: "enum",
		},
		{
			name:        "list_terraform_providers invalid group_by enum",
			tool:        "list_terraform_providers",
			args:        map[string]any{"group_by": "account"},
			wantPath:    "group_by",
			wantKeyword: "enum",
		},
		{
			name:        "list_terraform_providers non-integer major_below",
			tool:        "list_terraform_providers",
			args:        map[string]any{"major_below": 5.5},
			wantPath:    "major_below",
			wantKeyword: "type",
		},
		{
			name:        "list_terraform_providers limit below minimum",
			tool:        "list_terraform_providers",
			args:        map[string]any{"limit": 0},
			wantPath:    "limit",
			wantKeyword: "minimum",
		},
		{
			name:        "list_terraform_modules invalid source_kind enum",
			tool:        "list_terraform_modules",
			args:        map[string]any{"source_kind": "s3"},
			wantPath:    "source_kind",
			wantKeyword: "enum",
		},
		{
			name:        "list_terraform_modules invalid group_by enum",
			tool:        "list_terraform_modules",
			args:        map[string]any{"group_by": "version"},
			wantPath:    "group_by",
			wantKeyword: "enum",
		},
		{
			name:        "list_terraform_modules limit above maximum",
			tool:        "list_terraform_modules",
			args:        map[string]any{"limit": 201},
			wantPath:    "limit",
			wantKeyword: "maximum",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			core := &stubCore{t: t, status: 200, body: `{}`}
			mcp, cleanup := testServer(core, registry.Definitions())
			defer cleanup()

			payload, err := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      2,
				"method":  "tools/call",
				"params":  map[string]any{"name": tc.tool, "arguments": tc.args},
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}

			_, decoded := postMessage(t, mcp.Handler(nil), string(payload), "Bearer k")
			if core.calls != 0 {
				t.Fatalf("core calls = %d, want 0 (validation must block dispatch)", core.calls)
			}
			result := mustMap(t, decoded["result"])
			if result["isError"] != true {
				t.Fatalf("isError = %v, want true", result["isError"])
			}
			structured := mustMap(t, result["structuredContent"])
			failure := mustMap(t, structured["error"])
			if failure["code"] != "mcp_router_invalid_arguments" {
				t.Fatalf("error.code = %v, want mcp_router_invalid_arguments", failure["code"])
			}
			details := mustMap(t, failure["details"])
			if details["tool"] != tc.tool {
				t.Errorf("details.tool = %v, want %q", details["tool"], tc.tool)
			}
			fieldErrors := mustSlice(t, details["field_errors"])
			found := false
			for _, raw := range fieldErrors {
				fe := mustMap(t, raw)
				if fe["path"] == tc.wantPath && fe["keyword"] == tc.wantKeyword {
					found = true
				}
			}
			if !found {
				t.Errorf("field_errors = %v, want path=%q keyword=%q", fieldErrors, tc.wantPath, tc.wantKeyword)
			}
		})
	}
}
