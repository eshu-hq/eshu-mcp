// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package relationshiptools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestCodeRouteKeepsDeadCodeExcludeDecoratedWith pins the eshu-hq/eshu-mcp#78
// kept read: analyze_code_relationships with query_type="dead_code" keeps
// reading exclude_decorated_with into POST /api/v0/code/dead-code.
func TestCodeRouteKeepsDeadCodeExcludeDecoratedWith(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		args routecontract.Arguments
		want []any
	}{
		{
			name: "any slice",
			args: routecontract.Arguments{
				"query_type":             "dead_code",
				"repo_id":                "r1",
				"exclude_decorated_with": []any{"route", "handler"},
			},
			want: []any{"route", "handler"},
		},
		{
			name: "string slice",
			args: routecontract.Arguments{
				"query_type":             "dead_code",
				"repo_id":                "r1",
				"exclude_decorated_with": []string{"deprecated"},
			},
			want: []any{"deprecated"},
		},
		{
			name: "omitted",
			args: routecontract.Arguments{
				"query_type": "dead_code",
				"repo_id":    "r1",
			},
			want: nil,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			request, handled, err := CodeRoute("analyze_code_relationships", tt.args)
			if err != nil {
				t.Fatalf("CodeRoute() error = %v, want nil", err)
			}
			if !handled {
				t.Fatal("CodeRoute() handled = false, want true")
			}
			if request.Method != "POST" || request.Path != "/api/v0/code/dead-code" {
				t.Fatalf("CodeRoute() = %s %s, want POST /api/v0/code/dead-code", request.Method, request.Path)
			}
			body, ok := request.Body.(map[string]any)
			if !ok {
				t.Fatalf("body type = %T, want map[string]any", request.Body)
			}
			got := body["exclude_decorated_with"]
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("body[exclude_decorated_with] = %#v, want %#v", got, tt.want)
			}
		})
	}
}
