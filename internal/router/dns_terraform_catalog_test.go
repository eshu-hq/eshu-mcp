// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallDNSAndTerraformCatalogValidAndInvalid proves routed call_tool accepts
// valid filter shapes for the DNS, Terraform catalog, and cloud inventory tools
// (eshu-hq/eshu#12224, #12225, and #12303, including list_cloud_resource_inventory),
// rejects invalid enums/bounds/types with mcp_router_invalid_arguments before
// dispatch, and rejects undeclared call_tool wrapper keys under
// additionalProperties: false.
func TestCallDNSAndTerraformCatalogValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	validCases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{
			name: "list_dns_records_aws",
			tool: "list_dns_records",
			args: map[string]any{
				"provider":    "aws",
				"record_name": "api.example.com",
				"record_type": "A",
				"limit":       50,
			},
		},
		{
			name: "list_dns_records_cloudflare",
			tool: "list_dns_records",
			args: map[string]any{
				"provider":    "cloudflare",
				"account_id":  "cf-acct-123",
				"record_name": "edge.example.com",
				"record_type": "CNAME",
				"limit":       50,
			},
		},
		{
			name: "list_cloud_resource_inventory_cloudflare",
			tool: "list_cloud_resource_inventory",
			args: map[string]any{
				"provider":   "cloudflare",
				"account_id": "cf-acct-123",
				"limit":      50,
			},
		},
		{
			name: "list_terraform_providers",
			tool: "list_terraform_providers",
			args: map[string]any{
				"provider_source": "hashicorp/aws",
				"source_kind":     "lockfile",
				"major_below":     5,
				"group_by":        "provider_source",
				"limit":           50,
			},
		},
		{
			name: "list_terraform_modules",
			tool: "list_terraform_modules",
			args: map[string]any{
				"source":        "terraform-aws-modules/vpc/aws",
				"source_kind":   "registry",
				"version_below": "5.5.0",
				"group_by":      "source",
				"limit":         50,
			},
		},
	}

	for _, tc := range validCases {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
				map[string]any{"name": tc.tool, "arguments": tc.args})
			if !out.Dispatched {
				body, err := json.Marshal(out.Result.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structured content: %v", err)
				}
				t.Fatalf("Call(%s) Dispatched = false, want true: %s", tc.tool, body)
			}
		})
	}

	invalidCases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantField string
	}{
		{
			name:      "list_dns_records bad provider",
			tool:      "list_dns_records",
			args:      map[string]any{"provider": "oracle"},
			wantField: "provider",
		},
		{
			name:      "list_cloud_resource_inventory bad provider",
			tool:      "list_cloud_resource_inventory",
			args:      map[string]any{"provider": "oracle"},
			wantField: "provider",
		},
		{
			name:      "list_dns_records limit below minimum",
			tool:      "list_dns_records",
			args:      map[string]any{"limit": 0},
			wantField: "limit",
		},
		{
			name:      "list_terraform_providers bad source_kind",
			tool:      "list_terraform_providers",
			args:      map[string]any{"source_kind": "hcl"},
			wantField: "source_kind",
		},
		{
			name:      "list_terraform_providers string major_below",
			tool:      "list_terraform_providers",
			args:      map[string]any{"major_below": "5"},
			wantField: "major_below",
		},
		{
			name:      "list_terraform_modules bad source_kind",
			tool:      "list_terraform_modules",
			args:      map[string]any{"source_kind": "oci"},
			wantField: "source_kind",
		},
		{
			name:      "list_terraform_modules limit above maximum",
			tool:      "list_terraform_modules",
			args:      map[string]any{"limit": 201},
			wantField: "limit",
		},
	}

	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			text := invalidArgumentsBody(t, callMissingArgs(t, engine, tc.tool, tc.args))
			if !strings.Contains(text, tc.wantField) {
				t.Errorf("Call(%s) field errors lack %q: %s", tc.tool, tc.wantField, text)
			}
		})
	}

	t.Run("wrapper rejects undeclared key", func(t *testing.T) {
		t.Parallel()

		called := false
		out := engine.Call(context.Background(), Request{Dispatch: func(context.Context, string, map[string]any) (any, error) {
			called = true
			return nil, nil
		}}, map[string]any{
			"name":      "list_dns_records",
			"arguments": map[string]any{"provider": "aws"},
			"extra":     true,
		})
		if out.Dispatched || called {
			t.Fatal("Call() dispatched with undeclared wrapper key, want rejection")
		}
		text := invalidArgumentsBody(t, out)
		if !strings.Contains(text, "extra") || !strings.Contains(text, "additionalProperties") {
			t.Errorf("Call() error = %s, want extra/additionalProperties", text)
		}
	})
}
