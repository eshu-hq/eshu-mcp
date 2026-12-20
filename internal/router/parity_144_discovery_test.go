// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"reflect"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestParity144FindToolIntentRankings verifies the eshu-mcp#144 router_catalog
// seeds rank each new tool (and the service_kind grouping on
// count_cloud_resources) first for its intent under the seeded BM25 ranker,
// and pins the collector readiness kinds for the three new tools.
func TestParity144FindToolIntentRankings(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	for _, tc := range []struct {
		intent string
		want   string
	}{
		{"list supported cloud resource types", "list_cloud_resource_types"},
		{"what cloud resource types are supported", "list_cloud_resource_types"},
		{"cloud resource relationships", "list_cloud_resource_relationships"},
		{"what is connected to this cloud resource", "list_cloud_resource_relationships"},
		{"which network interfaces use this security group", "list_cloud_resource_relationships"},
		{"list security group rules", "list_security_group_rules"},
		{"security groups open to the internet", "list_security_group_rules"},
		{"which security groups allow port 22 from anywhere", "list_security_group_rules"},
		{"count cloud resources by service kind", "count_cloud_resources"},
	} {
		got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Limit: 5}, tools, allow)
		if err != nil {
			t.Fatalf("Rank(%q) error = %v", tc.intent, err)
		}
		if len(got) == 0 || got[0].Name != tc.want {
			names := make([]string, 0, len(got))
			for _, cand := range got {
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q) = %v, want #1 = %q", tc.intent, names, tc.want)
		}
	}

	for toolName, wantKinds := range map[string][]string{
		"list_cloud_resource_types":         {"aws", "azure", "gcp", "cloudflare"},
		"list_cloud_resource_relationships": {"aws", "azure", "gcp", "cloudflare"},
		"list_security_group_rules":         {"aws"},
	} {
		if got := router.ToolCollectorKinds(toolName); !reflect.DeepEqual(got, wantKinds) {
			t.Errorf("ToolCollectorKinds(%s) = %v, want %v", toolName, got, wantKinds)
		}
	}

	catalog := registry.RouterCatalog()
	for name, wantCost := range map[string]string{
		"list_cloud_resource_types":         "low",
		"list_cloud_resource_relationships": "moderate",
		"list_security_group_rules":         "moderate",
	} {
		entry, ok := catalog[name]
		if !ok {
			t.Errorf("router_catalog missing %s", name)
			continue
		}
		if entry.Cost != wantCost || entry.Canonical || len(entry.Intents) < 4 {
			t.Errorf("router_catalog[%s] = %+v, want cost %q, non-canonical, >= 4 intents", name, entry, wantCost)
		}
	}
}

// TestParity144SchemaValidation verifies closed-world argument validation for
// the three new tools and the count_cloud_resources additions.
func TestParity144SchemaValidation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool  string
		valid map[string]any
		bad   map[string]map[string]any
	}{
		{
			tool: "list_cloud_resource_types",
			valid: map[string]any{
				"provider": "aws", "service_kind": "ec2", "region": "us-east-1", "account_id": "123456789012",
				"project_id": "p", "subscription_id": "s", "management_origin": "observed",
				"include_catalog": false, "limit": float64(500), "after_provider": "aws",
				"after_service_kind": "ec2", "after_resource_type": "aws_ec2_instance",
				"fields": []any{"resource_type", "count"},
			},
			bad: map[string]map[string]any{
				"invalid_origin":    {"management_origin": "imported"},
				"limit_too_high":    {"limit": float64(501)},
				"non_bool_catalog":  {"include_catalog": "true"},
				"undeclared_offset": {"offset": float64(10)},
			},
		},
		{
			tool: "list_cloud_resource_relationships",
			valid: map[string]any{
				"id": "arn:aws:iam::123456789012:role/app-role", "direction": "inbound",
				"relationship_type": "ALLOWS_INGRESS", "target_type": "SecurityGroupRule",
				"account_id": "123456789012", "limit": float64(200), "cursor": "opaque",
				"fields": []any{"direction", "target.uid"},
			},
			bad: map[string]map[string]any{
				"missing_id":        {"direction": "both"},
				"invalid_direction": {"id": "x", "direction": "sideways"},
				"limit_too_high":    {"id": "x", "limit": float64(201)},
				"limit_too_low":     {"id": "x", "limit": float64(0)},
				"undeclared_key":    {"id": "x", "depth": float64(2)},
			},
		},
		{
			tool: "list_security_group_rules",
			valid: map[string]any{
				"account_id": "111122223333", "region": "us-east-1", "vpc_id": "vpc-1",
				"security_group_id": "sg-1", "security_group_name": "web", "direction": "egress",
				"protocol": "-1", "port": float64(65535), "peer_kind": "prefix_list",
				"public_only": true, "is_public": true, "exposure_class": "public_specific",
				"cidr_scope": "link_local", "limit": float64(1), "cursor": "c",
				"fields": []any{"security_group_id"},
			},
			bad: map[string]map[string]any{
				"invalid_direction": {"direction": "both"},
				"port_too_high":     {"port": float64(65536)},
				"invalid_peer_kind": {"peer_kind": "vpc"},
				"invalid_exposure":  {"exposure_class": "public"},
				"invalid_scope":     {"cidr_scope": "private"},
				"non_bool_public":   {"public_only": "yes"},
				"undeclared_key":    {"cidr": "0.0.0.0/0"},
			},
		},
		{
			tool:  "count_cloud_resources",
			valid: map[string]any{"group_by": "service_kind", "include_catalog": true},
			bad: map[string]map[string]any{
				"invalid_group_by": {"group_by": "state"},
				"non_bool_catalog": {"include_catalog": 1},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()
			def, ok := registry.Definition(tc.tool)
			if !ok {
				t.Fatalf("Definition(%s) missing", tc.tool)
			}
			if errs := router.ValidateArguments(def.InputSchema, tc.valid); len(errs) != 0 {
				t.Errorf("ValidateArguments(%s, valid) = %v, want empty", tc.tool, errs)
			}
			for name, bad := range tc.bad {
				if errs := router.ValidateArguments(def.InputSchema, bad); len(errs) == 0 {
					t.Errorf("ValidateArguments(%s, %s) succeeded, want error", tc.tool, name)
				}
			}
		})
	}
}
