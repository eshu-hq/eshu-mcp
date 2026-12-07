// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package entityresolutiontools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestResolveEntityCloudResourceAndGlobalDispatch(t *testing.T) {
	t.Parallel()

	t.Run("explicit type cloud_resource forwards verbatim", func(t *testing.T) {
		t.Parallel()

		req, handled := Route("resolve_entity", routecontract.Arguments{
			"query": "orders-db",
			"type":  "cloud_resource",
			"limit": 5,
		})
		if !handled {
			t.Fatal("Route(resolve_entity) handled = false, want true")
		}
		if req.Method != "POST" || req.Path != "/api/v0/entities/resolve" {
			t.Fatalf("Route(resolve_entity) = %s %s, want POST /api/v0/entities/resolve", req.Method, req.Path)
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("body type = %T, want map[string]any", req.Body)
		}
		if got := body["name"]; got != "orders-db" {
			t.Errorf("body[name] = %#v, want \"orders-db\"", got)
		}
		if got := body["type"]; got != "cloud_resource" {
			t.Errorf("body[type] = %#v, want \"cloud_resource\"", got)
		}
		if got := body["limit"]; got != 5 {
			t.Errorf("body[limit] = %#v, want 5", got)
		}
	})

	t.Run("omitted type stays absent for global multi-kind lookup", func(t *testing.T) {
		t.Parallel()

		req, handled := Route("resolve_entity", routecontract.Arguments{
			"query": "arn:aws:rds:us-east-1:123456789012:db:orders-db",
		})
		if !handled {
			t.Fatal("Route(resolve_entity) handled = false, want true")
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("body type = %T, want map[string]any", req.Body)
		}
		if got := body["name"]; got != "arn:aws:rds:us-east-1:123456789012:db:orders-db" {
			t.Errorf("body[name] = %#v, want ARN", got)
		}
		if _, present := body["type"]; present {
			t.Errorf("omitted type unexpectedly forwarded: %#v", body["type"])
		}
		if got := body["limit"]; got != 10 {
			t.Errorf("body[limit] = %#v, want 10", got)
		}
	})

	t.Run("deprecated types slice forwards cloud_resource when type omitted", func(t *testing.T) {
		t.Parallel()

		req, handled := Route("resolve_entity", routecontract.Arguments{
			"query": "orders-db",
			"types": []any{"cloud_resource"},
		})
		if !handled {
			t.Fatal("Route(resolve_entity) handled = false, want true")
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("body type = %T, want map[string]any", req.Body)
		}
		if got := body["type"]; got != "cloud_resource" {
			t.Errorf("body[type] = %#v, want \"cloud_resource\"", got)
		}
	})
}
