// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package contenttools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func mustMapBody(t *testing.T, req routecontract.Request) map[string]any {
	t.Helper()
	body, ok := req.Body.(map[string]any)
	if !ok {
		t.Fatalf("body type = %T, want map[string]any", req.Body)
	}
	return body
}

// TestRouteKeepsContentSearchSelectors pins the eshu-hq/eshu-mcp#79 kept
// reads on search_file_content and search_entity_content: query takes
// precedence over pattern when non-empty; repo_id provides the single-repo
// fallback when repo_ids is empty; and rank_cursor forwards when non-empty
// (supported on entity search, 400 rank_cursor_unsupported on file search).
func TestRouteKeepsContentSearchSelectors(t *testing.T) {
	t.Parallel()

	tools := []struct {
		name     string
		wantPath string
	}{
		{name: "search_file_content", wantPath: "/api/v0/content/files/search"},
		{name: "search_entity_content", wantPath: "/api/v0/content/entities/search"},
	}

	queryCases := []struct {
		label     string
		args      routecontract.Arguments
		wantQuery string
	}{
		{
			label:     "non-empty query overrides pattern",
			args:      routecontract.Arguments{"pattern": "fallback-pattern", "query": "override-query"},
			wantQuery: "override-query",
		},
		{
			label:     "empty query falls back to pattern",
			args:      routecontract.Arguments{"pattern": "fallback-pattern", "query": ""},
			wantQuery: "fallback-pattern",
		},
		{
			label:     "wrong-typed query falls back to pattern",
			args:      routecontract.Arguments{"pattern": "fallback-pattern", "query": 42},
			wantQuery: "fallback-pattern",
		},
		{
			label:     "absent query uses pattern",
			args:      routecontract.Arguments{"pattern": "fallback-pattern"},
			wantQuery: "fallback-pattern",
		},
	}

	for _, tool := range tools {
		for _, tc := range queryCases {
			t.Run(tool.name+"/query/"+tc.label, func(t *testing.T) {
				t.Parallel()

				req, handled := Route(tool.name, tc.args)
				if !handled {
					t.Fatalf("Route(%s) handled = false, want true", tool.name)
				}
				if req.Method != "POST" || req.Path != tool.wantPath {
					t.Fatalf("Route(%s) = %s %s, want POST %s", tool.name, req.Method, req.Path, tool.wantPath)
				}
				body := mustMapBody(t, req)
				if got := body["query"]; got != tc.wantQuery {
					t.Errorf("body[query] = %#v, want %q", got, tc.wantQuery)
				}
			})
		}

		t.Run(tool.name+"/repo_id_fallback", func(t *testing.T) {
			t.Parallel()

			req, handled := Route(tool.name, routecontract.Arguments{
				"pattern": "tok",
				"repo_id": "repo-fallback",
			})
			if !handled {
				t.Fatalf("Route(%s) handled = false", tool.name)
			}
			body := mustMapBody(t, req)
			if got := body["repo_id"]; got != "repo-fallback" {
				t.Errorf("body[repo_id] = %#v, want %q", got, "repo-fallback")
			}
			if _, hasIDs := body["repo_ids"]; hasIDs {
				t.Errorf("body unexpectedly set repo_ids = %#v", body["repo_ids"])
			}

			reqSingle, handled := Route(tool.name, routecontract.Arguments{
				"pattern":  "tok",
				"repo_id":  "repo-fallback",
				"repo_ids": []any{"repo-single"},
			})
			if !handled {
				t.Fatalf("Route(%s) single repo_ids handled = false", tool.name)
			}
			bodySingle := mustMapBody(t, reqSingle)
			if got := bodySingle["repo_id"]; got != "repo-single" {
				t.Errorf("single repo_ids: body[repo_id] = %#v, want %q", got, "repo-single")
			}

			reqMulti, handled := Route(tool.name, routecontract.Arguments{
				"pattern":  "tok",
				"repo_id":  "repo-fallback",
				"repo_ids": []any{"repo-a", "repo-b"},
			})
			if !handled {
				t.Fatalf("Route(%s) multi repo_ids handled = false", tool.name)
			}
			bodyMulti := mustMapBody(t, reqMulti)
			if !reflect.DeepEqual(bodyMulti["repo_ids"], []any{"repo-a", "repo-b"}) {
				t.Errorf("multi repo_ids: body[repo_ids] = %#v, want [repo-a repo-b]", bodyMulti["repo_ids"])
			}
			if _, hasID := bodyMulti["repo_id"]; hasID {
				t.Errorf("multi repo_ids unexpectedly set repo_id = %#v", bodyMulti["repo_id"])
			}
		})

		t.Run(tool.name+"/rank_cursor", func(t *testing.T) {
			t.Parallel()

			reqWithout, handled := Route(tool.name, routecontract.Arguments{"pattern": "tok"})
			if !handled {
				t.Fatalf("Route(%s) without rank_cursor handled = false", tool.name)
			}
			bodyWithout := mustMapBody(t, reqWithout)
			if _, ok := bodyWithout["rank_cursor"]; ok {
				t.Errorf("absent rank_cursor must stay absent from body, got %#v", bodyWithout["rank_cursor"])
			}

			reqWith, handled := Route(tool.name, routecontract.Arguments{"pattern": "tok", "rank_cursor": "start"})
			if !handled {
				t.Fatalf("Route(%s) with rank_cursor handled = false", tool.name)
			}
			bodyWith := mustMapBody(t, reqWith)
			if got := bodyWith["rank_cursor"]; got != "start" {
				t.Errorf("body[rank_cursor] = %#v, want \"start\"", got)
			}
		})
	}
}
