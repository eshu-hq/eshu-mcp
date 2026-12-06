// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package entityresolutiontools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestRouteKeepsEntityNameFallback pins the eshu-hq/eshu-mcp#76 kept read:
// resolve_entity continues to prefer the deprecated name alias over query when
// name is a non-empty string, and falls back to query when name is absent,
// empty, or wrong-typed.
func TestRouteKeepsEntityNameFallback(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name     string
		args     routecontract.Arguments
		wantName string
	}{
		{
			name:     "both present name wins",
			args:     routecontract.Arguments{"name": "n-override", "query": "q-fallback"},
			wantName: "n-override",
		},
		{
			name:     "only name",
			args:     routecontract.Arguments{"name": "n-only"},
			wantName: "n-only",
		},
		{
			name:     "empty name falls back to query",
			args:     routecontract.Arguments{"name": "", "query": "q-fallback"},
			wantName: "q-fallback",
		},
		{
			name:     "wrong-typed name falls back to query",
			args:     routecontract.Arguments{"name": 9, "query": "q-fallback"},
			wantName: "q-fallback",
		},
		{
			name:     "only query",
			args:     routecontract.Arguments{"query": "q-only"},
			wantName: "q-only",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			request, handled := Route("resolve_entity", tt.args)
			if !handled {
				t.Fatal("Route(resolve_entity) handled = false, want true")
			}
			if request.Method != "POST" || request.Path != "/api/v0/entities/resolve" {
				t.Fatalf("Route(resolve_entity) = %s %s, want POST /api/v0/entities/resolve", request.Method, request.Path)
			}
			body, ok := request.Body.(map[string]any)
			if !ok {
				t.Fatalf("body type = %T, want map[string]any", request.Body)
			}
			if got := body["name"]; got != tt.wantName {
				t.Errorf("body[name] = %#v, want %q", got, tt.wantName)
			}
		})
	}
}
