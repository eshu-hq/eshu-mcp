// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/resultpage"
)

// TestParity144FieldsProjectionAndSummaries proves the universal fields
// projection reaches resource_types[] and rules[] rows (eshu-mcp#144 adds
// resource_types and relationships to the fields collection keys), keeps the
// continuation cursor and rollups, and renders summaries that report counts
// without echoing CIDR or attribute values.
func TestParity144FieldsProjectionAndSummaries(t *testing.T) {
	t.Parallel()

	t.Run("resource_types_projection_keeps_cursor_and_rollups", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{t: t, status: 200, body: `{"data":{` +
			`"resource_types":[` +
			`{"provider":"aws","service_kind":"ec2","resource_type":"aws_ec2_instance","count":3,"supported":true},` +
			`{"provider":"aws","service_kind":"ec2","resource_type":"aws_ec2_security_group","count":0,"supported":true}` +
			`],"grouped_by_provider":[{"provider":"aws","count":3}],` +
			`"grouped_by_service_kind":[{"provider":"aws","service_kind":"ec2","count":3}],` +
			`"count":2,"limit":2,"total":3,"total_types":9,"truncated":true,` +
			`"next_cursor":{"after_provider":"aws","after_service_kind":"ec2","after_resource_type":"aws_ec2_security_group"},` +
			`"pagination":{"mode":"cursor","returned":2,"limit":2,"has_more":true},"scope":{"provider":"aws"},"include_catalog":true},` +
			`"truth":{"level":"authoritative","freshness":{"state":"fresh"}},"error":null}`}
		res, err := dispatchAgainstStub(t, stub, "list_cloud_resource_types", map[string]any{
			"provider": "aws",
			"limit":    float64(2),
			"fields":   []any{"resource_type", "count"},
		}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch() = (%+v, %v), want success", res, err)
		}
		if stub.seenPath != "/api/v0/cloud/resource-types" || stub.seenQuery != "limit=2&provider=aws" {
			t.Fatalf("request = %s?%s, want /api/v0/cloud/resource-types?limit=2&provider=aws", stub.seenPath, stub.seenQuery)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		rows := mustSlice(t, data["resource_types"], "resource_types")
		row := mustMap(t, rows[1], "resource_types[1]")
		if _, leaked := row["supported"]; leaked {
			t.Errorf("supported leaked past fields projection: %#v", row)
		}
		if row["resource_type"] != "aws_ec2_security_group" || row["count"] != float64(0) {
			t.Errorf("projected row = %#v, want resource_type and zero count kept", row)
		}
		cursor := mustMap(t, data["next_cursor"], "next_cursor")
		if cursor["after_resource_type"] != "aws_ec2_security_group" {
			t.Errorf("next_cursor = %#v, want the keyset triple preserved", cursor)
		}
		if got := mustSlice(t, data["grouped_by_provider"], "grouped_by_provider"); len(got) != 1 {
			t.Errorf("grouped_by_provider = %#v, want rollup preserved", got)
		}
		rendered := RenderToolResult("list_cloud_resource_types", res)
		want := "Returned 2 cloud resource type(s) of 9 supported or observed, 3 observed resource(s) across 1 provider(s); truncated, page with next_cursor after_provider/after_service_kind/after_resource_type."
		if len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, want) {
			t.Errorf("summary = %+v, want %q", rendered.Content, want)
		}
	})

	t.Run("security_group_rules_projection_and_redaction_safe_summary", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{t: t, status: 200, body: `{"data":{"rules":[` +
			`{"security_group_id":"sg-1","direction":"ingress","protocol":"tcp","from_port":22,"to_port":22,"cidr":"0.0.0.0/0","exposure_class":"public_any","is_public":true},` +
			`{"security_group_id":"sg-2","direction":"ingress","protocol":"tcp","from_port":5432,"to_port":5432,"exposure_class":"rfc1918","is_public":false}` +
			`],"count":2,"total_matched":7,"limit":2,"truncated":true,"next_cursor":"rules-next",` +
			`"pagination":{"mode":"cursor","returned":2,"limit":2,"has_more":true},"filters":{"port":22},"scoped":false},` +
			`"truth":{"level":"authoritative","freshness":{"state":"fresh"}},"error":null}`}
		res, err := dispatchAgainstStub(t, stub, "list_security_group_rules", map[string]any{
			"port":   float64(22),
			"limit":  float64(2),
			"fields": []any{"security_group_id", "exposure_class"},
		}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch() = (%+v, %v), want success", res, err)
		}
		if stub.seenPath != "/api/v0/cloud/security-groups/rules" || stub.seenQuery != "limit=2&port=22" {
			t.Fatalf("request = %s?%s, want /api/v0/cloud/security-groups/rules?limit=2&port=22", stub.seenPath, stub.seenQuery)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		row := mustMap(t, mustSlice(t, data["rules"], "rules")[0], "rules[0]")
		if _, leaked := row["cidr"]; leaked {
			t.Errorf("cidr leaked past fields projection: %#v", row)
		}
		if data["next_cursor"] != "rules-next" {
			t.Errorf("next_cursor = %v, want rules-next", data["next_cursor"])
		}
		// Summaries read the unprojected payload, so prove they never echo a CIDR.
		full := summarizeToolText("list_security_group_rules", envelopeWith(map[string]any{
			"rules": []any{
				map[string]any{"cidr": "203.0.113.0/24", "is_public": true},
				map[string]any{"exposure_class": "rfc1918", "is_public": false},
			},
			"count": 2, "total_matched": 7, "truncated": true, "next_cursor": "rules-next",
		}, freshTruth()))
		if !strings.Contains(full, "Returned 2 of 7 matched security-group rule(s), 1 public on this page; truncated, pass next_cursor as cursor.") {
			t.Errorf("summary = %q", full)
		}
		if strings.Contains(full, "203.0.113") {
			t.Errorf("summary leaked a CIDR: %q", full)
		}
	})

	t.Run("scan_capped_truncation_reports_no_continuation", func(t *testing.T) {
		t.Parallel()
		got := summarizeCloudResourceTypes(map[string]any{
			"resource_types": []any{map[string]any{"resource_type": "aws_ec2_instance"}},
			"count":          1, "truncated": true,
		})
		if !strings.Contains(got, "truncated by a core scan cap with no continuation cursor") {
			t.Errorf("summary = %q, want scan-cap wording without a cursor", got)
		}
		if got := summarizeSecurityGroupRules(map[string]any{"rules": []any{}, "count": 0, "truncated": false}); got != "Returned 0 security-group rule(s), 0 public on this page." {
			t.Errorf("empty rules summary = %q", got)
		}
		if got := summarizeCloudResourceRelationships(nil); got != "" {
			t.Errorf("nil relationships summary = %q, want empty", got)
		}
	})
}

// TestParity144KeysetResponsesFailClosedOverBudget proves the three #144 list
// tools, whose pages continue by an opaque or keyset next_cursor, are never
// trimmed to a smaller page (a trimmed page would hand back a cursor that
// skips the dropped rows): an over-budget response fails closed with
// mcp_response_over_budget instead.
func TestParity144KeysetResponsesFailClosedOverBudget(t *testing.T) {
	t.Parallel()

	pad := strings.Repeat("p", 2400)
	build := func(collection string, cursor any, rowFn func(int) map[string]any) string {
		rows := make([]any, 0, 40)
		for i := range 40 {
			rows = append(rows, rowFn(i))
		}
		data := map[string]any{
			collection:    rows,
			"count":       len(rows),
			"limit":       40,
			"truncated":   true,
			"next_cursor": cursor,
			"pagination":  map[string]any{"mode": "cursor", "returned": len(rows), "limit": 40, "has_more": true},
		}
		raw, err := json.Marshal(map[string]any{"data": data, "truth": freshTruth(), "error": nil})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if col, ok := resultpage.Collection(data); ok {
			t.Fatalf("resultpage.Collection(%s) = %q, want not offset-pageable", collection, col)
		}
		return string(raw)
	}

	cases := []struct {
		tool string
		args map[string]any
		body string
	}{
		{
			tool: "list_cloud_resource_relationships",
			args: map[string]any{"id": "sg-1", "limit": float64(40)},
			body: build("relationships", "opaque-next", func(i int) map[string]any {
				return map[string]any{"direction": "outbound", "relationship_type": fmt.Sprintf("R%02d", i), "attributes": map[string]any{"pad": pad}}
			}),
		},
		{
			tool: "list_security_group_rules",
			args: map[string]any{"limit": float64(40)},
			body: build("rules", "rules-next", func(i int) map[string]any {
				return map[string]any{"security_group_id": fmt.Sprintf("sg-%02d", i), "description": pad}
			}),
		},
		{
			tool: "list_cloud_resource_types",
			args: map[string]any{"limit": float64(40)},
			body: build("resource_types", map[string]any{"after_provider": "aws", "after_service_kind": "ec2", "after_resource_type": "t39"}, func(i int) map[string]any {
				return map[string]any{"provider": "aws", "service_kind": "ec2", "resource_type": fmt.Sprintf("t%02d", i), "pad": pad}
			}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()
			stub := &stubCore{t: t, status: 200, body: tc.body}
			res, err := dispatchAgainstStub(t, stub, tc.tool, tc.args, "", DefaultOptions())
			if err != nil {
				t.Fatalf("Dispatch() error = %v", err)
			}
			if !res.IsError || !isOverBudget(res) {
				t.Fatalf("Dispatch(%s) over budget = %+v, want mcp_response_over_budget (no trimmed page with a stale cursor)", tc.tool, res.Envelope)
			}
		})
	}
}
