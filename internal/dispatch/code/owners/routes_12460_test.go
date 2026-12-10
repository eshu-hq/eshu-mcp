// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package codeownerstools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteMapsBulkFiltersAndEmptySelectorSentinel(t *testing.T) {
	t.Parallel()

	t.Run("bulk_filters_and_cursor", func(t *testing.T) {
		t.Parallel()

		req, handled := Route("list_codeowners_ownership", routecontract.Arguments{
			"repository_ids":      []any{" repo-1 ", "acme/payments", "  ", 42},
			"owner_ref":           "@acme/platform",
			"after_repository_id": "repo-0",
			"limit":               float64(20),
		})
		if !handled {
			t.Fatal("Route(list_codeowners_ownership) handled = false, want true")
		}
		if req.Method != "GET" || req.Path != "/api/v0/codeowners/ownership" {
			t.Fatalf("Route = %s %s, want GET /api/v0/codeowners/ownership", req.Method, req.Path)
		}
		if got, want := len(req.Query), 8; got != want {
			t.Fatalf("len(Query) = %d (%v), want %d", got, req.Query, want)
		}
		wantQuery := map[string]string{
			"repository_id":       "",
			"repository_ids":      "repo-1,acme/payments",
			"owner_ref":           "@acme/platform",
			"limit":               "20",
			"after_order_index":   "",
			"after_pattern":       "",
			"after_ref":           "",
			"after_repository_id": "repo-0",
		}
		for k, want := range wantQuery {
			if got := req.Query[k]; got != want {
				t.Errorf("Query[%q] = %q, want %q", k, got, want)
			}
		}
	})

	t.Run("explicit_empty_repository_ids_emits_comma_sentinel", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			name string
			args routecontract.Arguments
			want string
		}{
			{
				name: "empty_any_slice",
				args: routecontract.Arguments{"repository_ids": []any{}},
				want: ",",
			},
			{
				name: "whitespace_only_string_slice",
				args: routecontract.Arguments{"repository_ids": []string{"  ", ""}},
				want: ",",
			},
			{
				name: "nil_repository_ids_omitted",
				args: routecontract.Arguments{"repository_ids": nil},
				want: "",
			},
			{
				name: "absent_repository_ids_omitted",
				args: routecontract.Arguments{},
				want: "",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				req, handled := Route("list_codeowners_ownership", tc.args)
				if !handled {
					t.Fatal("Route(list_codeowners_ownership) handled = false, want true")
				}
				if got := req.Query["repository_ids"]; got != tc.want {
					t.Errorf("Query[repository_ids] = %q, want %q", got, tc.want)
				}
			})
		}
	})
}
