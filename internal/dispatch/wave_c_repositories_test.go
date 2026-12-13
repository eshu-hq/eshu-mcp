// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"testing"
)

// TestIndexedRepositoriesRouteForwardsOrgAndIncludeStubs pins eshu-hq/eshu#12710
// query forwarding on GET /api/v0/repositories: org is trimmed and omitted
// when empty, include_stubs forwards explicit true/false and is omitted when
// absent or null, and the pre-existing limit/offset/name/projection behavior
// is unchanged.
func TestIndexedRepositoriesRouteForwardsOrgAndIncludeStubs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      map[string]any
		wantQuery map[string]string
	}{
		{
			name:      "defaults_omit_new_filters",
			args:      map[string]any{},
			wantQuery: map[string]string{"limit": "100", "offset": "0", "projection": "compact"},
		},
		{
			name: "org_and_include_stubs_true",
			args: map[string]any{
				"limit":         50,
				"name":          "api",
				"org":           "eshu-hq",
				"include_stubs": true,
				"projection":    "full",
			},
			wantQuery: map[string]string{
				"limit": "50", "offset": "0", "name": "api",
				"org": "eshu-hq", "include_stubs": "true", "projection": "full",
			},
		},
		{
			name: "org_trimmed_and_include_stubs_false",
			args: map[string]any{
				"org":           "  acme  ",
				"include_stubs": false,
			},
			wantQuery: map[string]string{
				"limit": "100", "offset": "0", "projection": "compact",
				"org": "acme", "include_stubs": "false",
			},
		},
		{
			name: "empty_org_and_null_stubs_omitted",
			args: map[string]any{
				"org":           "   ",
				"include_stubs": nil,
			},
			wantQuery: map[string]string{"limit": "100", "offset": "0", "projection": "compact"},
		},
	}

	for _, tc := range cases {
		route, err := ResolveRoute("list_indexed_repositories", tc.args)
		if err != nil {
			t.Fatalf("ResolveRoute(%s) error = %v, want nil", tc.name, err)
		}
		if route.Method != "GET" || route.Path != "/api/v0/repositories" {
			t.Fatalf("ResolveRoute(%s) = %s %s, want GET /api/v0/repositories", tc.name, route.Method, route.Path)
		}
		if len(route.Query) != len(tc.wantQuery) {
			t.Fatalf("ResolveRoute(%s) query = %v, want %v", tc.name, route.Query, tc.wantQuery)
		}
		for key, want := range tc.wantQuery {
			if route.Query[key] != want {
				t.Errorf("ResolveRoute(%s) query[%q] = %q, want %q", tc.name, key, route.Query[key], want)
			}
		}
	}
}
