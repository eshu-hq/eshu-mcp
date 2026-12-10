// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"reflect"
	"testing"
)

func TestOwnership12459RoutesAndSummaries(t *testing.T) {
	t.Parallel()

	t.Run("resolve_resource_owners_route", func(t *testing.T) {
		t.Parallel()

		req, err := ResolveRoute("resolve_resource_owners", map[string]any{
			"resources": []any{
				"arn:aws:ecr:us-east-1:123456789012:repository/orders-api",
				"acme/payments",
			},
		})
		if err != nil {
			t.Fatalf("ResolveRoute(resolve_resource_owners) error = %v", err)
		}
		if req.Method != "POST" || req.Path != "/api/v0/ownership/resolve" {
			t.Fatalf("route = %s %s, want POST /api/v0/ownership/resolve", req.Method, req.Path)
		}
		if req.Query != nil {
			t.Errorf("Query = %v, want nil", req.Query)
		}
		wantBody := map[string]any{
			"resources": []any{
				"arn:aws:ecr:us-east-1:123456789012:repository/orders-api",
				"acme/payments",
			},
		}
		if !reflect.DeepEqual(req.Body, wantBody) {
			t.Errorf("Body = %#v, want %#v", req.Body, wantBody)
		}
	})

	t.Run("resolve_resource_owners_empty_args", func(t *testing.T) {
		t.Parallel()

		req, err := ResolveRoute("resolve_resource_owners", map[string]any{})
		if err != nil {
			t.Fatalf("ResolveRoute(resolve_resource_owners, empty) error = %v", err)
		}
		wantBody := map[string]any{"resources": []any{}}
		if !reflect.DeepEqual(req.Body, wantBody) {
			t.Errorf("Body = %#v, want %#v", req.Body, wantBody)
		}
	})

	t.Run("list_codeowners_ownership_bulk_route", func(t *testing.T) {
		t.Parallel()

		req, err := ResolveRoute("list_codeowners_ownership", map[string]any{
			"repository_ids":      []any{"repo-1", "acme/payments"},
			"owner_ref":           "@acme/platform",
			"after_repository_id": "repo-0",
			"limit":               25,
		})
		if err != nil {
			t.Fatalf("ResolveRoute(list_codeowners_ownership) error = %v", err)
		}
		if req.Method != "GET" || req.Path != "/api/v0/codeowners/ownership" {
			t.Fatalf("route = %s %s, want GET /api/v0/codeowners/ownership", req.Method, req.Path)
		}
		if got := req.Query["repository_ids"]; got != "repo-1,acme/payments" {
			t.Errorf("Query[repository_ids] = %q, want repo-1,acme/payments", got)
		}
		if got := req.Query["owner_ref"]; got != "@acme/platform" {
			t.Errorf("Query[owner_ref] = %q, want @acme/platform", got)
		}
		if got := req.Query["after_repository_id"]; got != "repo-0" {
			t.Errorf("Query[after_repository_id] = %q, want repo-0", got)
		}
		if got := req.Query["limit"]; got != "25" {
			t.Errorf("Query[limit] = %q, want 25", got)
		}
	})

	t.Run("resolve_resource_owners_summary", func(t *testing.T) {
		t.Parallel()

		got := summarizeToolText("resolve_resource_owners", &ResponseEnvelope{
			Data: map[string]any{
				"count":            float64(5),
				"resolved_count":   float64(3),
				"ambiguous_count":  float64(1),
				"unresolved_count": float64(1),
			},
		})
		want := "Resolved 3/5 resource(s) (1 ambiguous, 1 unresolved)."
		if got != want {
			t.Errorf("summarizeToolText(resolve_resource_owners) = %q, want %q", got, want)
		}

		nilGot := summarizeToolText("resolve_resource_owners", &ResponseEnvelope{Data: nil})
		if nilGot == "" {
			t.Error("summarizeToolText(resolve_resource_owners, nil data) = empty, want generic fallback")
		}
	})
}
