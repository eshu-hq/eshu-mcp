// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"reflect"
	"testing"
)

// TestCloudflareProviderRouteResolution proves list_cloud_resource_inventory
// and list_dns_records resolve GET routes cleanly when provider=cloudflare,
// including forwarding account_id for Cloudflare accounts.
func TestCloudflareProviderRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name: "list_cloud_resource_inventory cloudflare with account_id",
			tool: "list_cloud_resource_inventory",
			args: map[string]any{
				"provider":          "cloudflare",
				"account_id":        "cf-acct-123",
				"management_origin": "observed",
				"limit":             25,
				"cursor":            "50",
			},
			wantPath: "/api/v0/cloud/inventory",
			wantQuery: map[string]string{
				"provider":          "cloudflare",
				"account_id":        "cf-acct-123",
				"management_origin": "observed",
				"limit":             "25",
				"cursor":            "50",
			},
		},
		{
			name: "list_dns_records cloudflare filtered",
			tool: "list_dns_records",
			args: map[string]any{
				"provider":         "cloudflare",
				"account_id":       "cf-acct-123",
				"hosted_zone_id":   "cf-zone-1",
				"hosted_zone_name": "edge.example.com",
				"record_name":      "api.edge.example.com",
				"record_type":      "CNAME",
				"limit":            20,
			},
			wantPath: "/api/v0/cloud/dns-records",
			wantQuery: map[string]string{
				"provider":         "cloudflare",
				"account_id":       "cf-acct-123",
				"hosted_zone_id":   "cf-zone-1",
				"hosted_zone_name": "edge.example.com",
				"record_name":      "api.edge.example.com",
				"record_type":      "CNAME",
				"limit":            "20",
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

// TestCloudflareProviderDispatchToCore proves both list_cloud_resource_inventory
// and list_dns_records dispatch provider=cloudflare over HTTP GET with caller
// Authorization intact and pass through upstream structured envelopes.
func TestCloudflareProviderDispatchToCore(t *testing.T) {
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
			tool: "list_cloud_resource_inventory",
			args: map[string]any{
				"provider":   "cloudflare",
				"account_id": "cf-acct-123",
				"limit":      25,
			},
			wantPath:  "/api/v0/cloud/inventory",
			wantQuery: "account_id=cf-acct-123&limit=25&provider=cloudflare",
			body:      `{"data":{"resources":[{"provider":"cloudflare","resource_type":"cloudflare_zone"}],"count":1,"limit":25,"truncated":false},"truth":null,"error":null}`,
			wantField: "resources",
		},
		{
			tool: "list_dns_records",
			args: map[string]any{
				"provider":    "cloudflare",
				"account_id":  "cf-acct-123",
				"record_type": "CNAME",
				"limit":       15,
			},
			wantPath:  "/api/v0/cloud/dns-records",
			wantQuery: "account_id=cf-acct-123&limit=15&provider=cloudflare&record_type=CNAME",
			body:      `{"data":{"records":[{"provider":"cloudflare","record_name":"api.edge.example.com"}],"count":1,"limit":15,"truncated":false},"truth":null,"error":null}`,
			wantField: "records",
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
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
		})
	}
}
