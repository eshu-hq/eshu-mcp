// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	routecontract "github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestParity144CloudRouteResolution pins the eshu-mcp#144 route mapping and
// query forwarding for list_cloud_resource_types (eshu#13059),
// list_cloud_resource_relationships (eshu#13062), list_security_group_rules
// (eshu#13061), and the count_cloud_resources include_catalog/service_kind
// additions against core dispatch_cloud_inventory.go and security/routes.go
// at 2d6bff996b.
func TestParity144CloudRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tool      string
		args      map[string]any
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name: "resource types forwards every filter and the triple keyset cursor",
			tool: "list_cloud_resource_types",
			args: map[string]any{
				"provider":            "aws",
				"service_kind":        "ec2",
				"region":              "us-east-1",
				"account_id":          "123456789012",
				"project_id":          "proj-1",
				"subscription_id":     "sub-1",
				"management_origin":   "observed",
				"include_catalog":     true,
				"limit":               float64(25),
				"after_provider":      "aws",
				"after_service_kind":  "ec2",
				"after_resource_type": "aws_ec2_instance",
			},
			wantPath: "/api/v0/cloud/resource-types",
			wantQuery: map[string]string{
				"provider": "aws", "service_kind": "ec2", "region": "us-east-1",
				"account_id": "123456789012", "project_id": "proj-1", "subscription_id": "sub-1",
				"management_origin": "observed", "include_catalog": "true", "limit": "25",
				"after_provider": "aws", "after_service_kind": "ec2", "after_resource_type": "aws_ec2_instance",
			},
		},
		{
			name:      "resource types defaults omit include_catalog and send limit 100",
			tool:      "list_cloud_resource_types",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/resource-types",
			wantQuery: map[string]string{"limit": "100"},
		},
		{
			name:      "resource types forwards explicit include_catalog=false",
			tool:      "list_cloud_resource_types",
			args:      map[string]any{"include_catalog": false},
			wantPath:  "/api/v0/cloud/resource-types",
			wantQuery: map[string]string{"include_catalog": "false", "limit": "100"},
		},
		{
			name: "relationships escapes an ARN path segment and forwards filters",
			tool: "list_cloud_resource_relationships",
			args: map[string]any{
				"id":                "arn:aws:iam::123456789012:role/app-role",
				"direction":         "outbound",
				"relationship_type": "CAN_PERFORM",
				"target_type":       "aws_s3_bucket",
				"account_id":        "123456789012",
				"limit":             float64(25),
				"cursor":            "opaque-token",
			},
			wantPath: "/api/v0/cloud/resources/arn:aws:iam::123456789012:role%2Fapp-role/relationships",
			wantQuery: map[string]string{
				"direction": "outbound", "relationship_type": "CAN_PERFORM", "target_type": "aws_s3_bucket",
				"account_id": "123456789012", "limit": "25", "cursor": "opaque-token",
			},
		},
		{
			name:      "relationships defaults limit to 50 and keeps uid colons",
			tool:      "list_cloud_resource_relationships",
			args:      map[string]any{"id": "aws:123456789012:us-east-1:aws_ec2_security_group:sg-demo"},
			wantPath:  "/api/v0/cloud/resources/aws:123456789012:us-east-1:aws_ec2_security_group:sg-demo/relationships",
			wantQuery: map[string]string{"limit": "50"},
		},
		{
			name: "security group rules forwards every key verbatim",
			tool: "list_security_group_rules",
			args: map[string]any{
				"account_id": "111122223333", "region": "us-east-1", "vpc_id": "vpc-1",
				"security_group_id": "sg-1", "security_group_name": "web",
				"direction": "ingress", "protocol": "tcp", "port": float64(22),
				"peer_kind": "cidr", "public_only": true, "is_public": false,
				"exposure_class": "public_any", "cidr_scope": "public_any",
				"limit": float64(50), "cursor": "c1",
			},
			wantPath: "/api/v0/cloud/security-groups/rules",
			wantQuery: map[string]string{
				"account_id": "111122223333", "region": "us-east-1", "vpc_id": "vpc-1",
				"security_group_id": "sg-1", "security_group_name": "web",
				"direction": "ingress", "protocol": "tcp", "port": "22",
				"peer_kind": "cidr", "public_only": "true", "is_public": "false",
				"exposure_class": "public_any", "cidr_scope": "public_any",
				"limit": "50", "cursor": "c1",
			},
		},
		{
			name:      "security group rules sends no default keys",
			tool:      "list_security_group_rules",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/security-groups/rules",
			wantQuery: map[string]string{},
		},
		{
			name:     "count forwards service_kind grouping and include_catalog",
			tool:     "count_cloud_resources",
			args:     map[string]any{"group_by": "service_kind", "include_catalog": true, "limit": float64(10)},
			wantPath: "/api/v0/cloud/resources/summary",
			wantQuery: map[string]string{
				"group_by": "service_kind", "include_catalog": "true", "limit": "10",
			},
		},
		{
			name:      "count omits absent include_catalog",
			tool:      "count_cloud_resources",
			args:      map[string]any{},
			wantPath:  "/api/v0/cloud/resources/summary",
			wantQuery: map[string]string{"group_by": "resource_type", "limit": "100"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			route, err := ResolveRoute(tc.tool, tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(%s) error = %v", tc.tool, err)
			}
			if route.Method != "GET" || route.Path != tc.wantPath || route.Body != nil {
				t.Fatalf("route = %s %s body=%v, want GET %s", route.Method, route.Path, route.Body, tc.wantPath)
			}
			got := route.Query
			if got == nil {
				got = map[string]string{}
			}
			if !reflect.DeepEqual(got, tc.wantQuery) {
				t.Fatalf("query = %#v, want %#v", got, tc.wantQuery)
			}
		})
	}
}

// TestParity144RelationshipIDEscaping proves every anchor id reaches core as
// exactly one {id} path segment, whatever "/", ":", "?", "#", "%", or space
// it carries, and that an empty id is refused before any request is built.
func TestParity144RelationshipIDEscaping(t *testing.T) {
	t.Parallel()

	for _, id := range []string{
		"arn:aws:ec2:us-east-1:123456789012:security-group/sg-0abc",
		"arn:aws:iam::123456789012:role/service-role/nested/app",
		"aws:123456789012:us-east-1:aws_ec2_security_group:sg-demo",
		"sg-0abc",
		"name with space?and#hash%25",
	} {
		route, err := ResolveRoute("list_cloud_resource_relationships", map[string]any{"id": id})
		if err != nil {
			t.Fatalf("ResolveRoute(id=%q) error = %v", id, err)
		}
		segments := strings.Split(route.Path, "/")
		if len(segments) != 7 || segments[5] != url.PathEscape(id) || segments[6] != "relationships" {
			t.Fatalf("path %q for id %q: segments = %q, want one escaped {id} segment", route.Path, id, segments)
		}
		decoded, err := url.PathUnescape(segments[5])
		if err != nil || decoded != id {
			t.Fatalf("PathUnescape(%q) = (%q, %v), want %q", segments[5], decoded, err, id)
		}
	}

	_, err := ResolveRoute("list_cloud_resource_relationships", map[string]any{"direction": "both"})
	var selErr *routecontract.MissingSelectorError
	if !errors.As(err, &selErr) || !reflect.DeepEqual(selErr.Fields, []string{"id"}) {
		t.Fatalf("ResolveRoute(no id) err = %v, want MissingSelectorError naming id", err)
	}
}

// TestParity144RelationshipWireEscapingAndPassthrough proves the escaped ARN
// survives the HTTP client byte-for-byte (core's {id} wildcard sees one
// segment), that fields never leaks into the query, and that the relationship
// envelope passes through losslessly with an honest text summary.
func TestParity144RelationshipWireEscapingAndPassthrough(t *testing.T) {
	t.Parallel()

	stub := &stubCore{t: t, status: 200, body: `{"data":{` +
		`"resource":{"uid":"arn:aws:iam::123456789012:role/app-role","name":"app-role","resource_type":"aws_iam_role","label":"CloudResource"},` +
		`"relationships":[` +
		`{"direction":"outbound","relationship_type":"CAN_PERFORM","source":{"uid":"arn:aws:iam::123456789012:role/app-role"},"target":{"uid":"arn:aws:s3:::data","resource_type":"aws_s3_bucket"},"attributes":{"actions":["s3:GetObject"]}},` +
		`{"direction":"inbound","relationship_type":"ALLOWS_INGRESS","source":{"name":"rfc1918","label":"CidrBlock","attributes":{"exposure_class":"rfc1918"}},"target":{"uid":"arn:aws:iam::123456789012:role/app-role"}}` +
		`],"count":2,"limit":25,"truncated":true,"has_more":true,"next_cursor":"opaque-next",` +
		`"pagination":{"mode":"cursor","returned":2,"limit":25,"has_more":true},"scope":{"id":"arn:aws:iam::123456789012:role/app-role"}},` +
		`"truth":{"level":"authoritative","freshness":{"state":"fresh"}},"error":null}`}

	res, err := dispatchAgainstStub(t, stub, "list_cloud_resource_relationships", map[string]any{
		"id":        "arn:aws:iam::123456789012:role/app-role",
		"direction": "both",
		"limit":     float64(25),
		"fields":    []any{"direction", "relationship_type", "target.uid"},
	}, "", DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
	if res.IsError {
		t.Fatalf("Dispatch() returned error: %+v", res.Envelope)
	}
	if want := "/api/v0/cloud/resources/arn:aws:iam::123456789012:role%2Fapp-role/relationships"; stub.seenEscapedPath != want {
		t.Fatalf("escaped path on the wire = %q, want %q", stub.seenEscapedPath, want)
	}
	if want := "/api/v0/cloud/resources/arn:aws:iam::123456789012:role/app-role/relationships"; stub.seenPath != want {
		t.Fatalf("decoded path = %q, want %q", stub.seenPath, want)
	}
	if strings.Contains(stub.seenQuery, "fields") {
		t.Fatalf("fields leaked into the core query: %q", stub.seenQuery)
	}
	if stub.seenQuery != "direction=both&limit=25" {
		t.Fatalf("query = %q, want direction=both&limit=25", stub.seenQuery)
	}

	data := mustMap(t, res.Envelope.Data, "data")
	if data["next_cursor"] != "opaque-next" || data["truncated"] != true {
		t.Fatalf("continuation lost: next_cursor=%v truncated=%v", data["next_cursor"], data["truncated"])
	}
	rows := mustSlice(t, data["relationships"], "relationships")
	if len(rows) != 2 {
		t.Fatalf("len(relationships) = %d, want 2", len(rows))
	}
	first := mustMap(t, rows[0], "relationships[0]")
	if _, leaked := first["attributes"]; leaked {
		t.Errorf("attributes leaked past fields projection: %#v", first)
	}
	if first["relationship_type"] != "CAN_PERFORM" || mustMap(t, first["target"], "target")["uid"] != "arn:aws:s3:::data" {
		t.Errorf("projected row = %#v, want relationship_type and target.uid kept", first)
	}
	if anchor := mustMap(t, data["resource"], "resource"); anchor["uid"] != "arn:aws:iam::123456789012:role/app-role" {
		t.Errorf("resource anchor = %#v, want preserved", anchor)
	}

	rendered := RenderToolResult("list_cloud_resource_relationships", res)
	want := "Returned 2 cloud resource relationship(s) (inbound 1, outbound 1) for arn:aws:iam::123456789012:role/app-role; truncated, pass next_cursor as cursor."
	if len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, want) {
		t.Errorf("summary = %+v, want %q", rendered.Content, want)
	}
}
