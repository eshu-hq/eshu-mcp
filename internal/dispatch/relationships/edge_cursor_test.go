// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package relationshiptools

import (
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestEdgeRouteForwardsCursorAndRejectsNonStringCursor pins eshu-hq/eshu#12709
// cursor forwarding on POST /api/v0/relationships/edges: an opaque string
// cursor rides the JSON body verbatim, while absent, null, and empty cursors
// are omitted and a present non-string cursor fails closed.
func TestEdgeRouteForwardsCursorAndRejectsNonStringCursor(t *testing.T) {
	t.Parallel()

	request, handled, err := EdgeRoute("list_relationship_edges", routecontract.Arguments{
		"verb":   "DEPENDS_ON",
		"cursor": "opaque-token",
	})
	if err != nil || !handled {
		t.Fatalf("EdgeRoute() = (_, %v, %v), want handled without error", handled, err)
	}
	if got := mustBody(t, request)["cursor"]; got != "opaque-token" {
		t.Fatalf("body[cursor] = %#v, want %q", got, "opaque-token")
	}

	for _, tc := range []struct {
		name string
		args routecontract.Arguments
	}{
		{"absent", routecontract.Arguments{"verb": "SATISFIED_BY"}},
		{"null", routecontract.Arguments{"verb": "SATISFIED_BY", "cursor": nil}},
		{"empty", routecontract.Arguments{"verb": "SATISFIED_BY", "cursor": ""}},
		{"whitespace", routecontract.Arguments{"verb": "SATISFIED_BY", "cursor": "   "}},
	} {
		request, handled, err := EdgeRoute("list_relationship_edges", tc.args)
		if err != nil || !handled {
			t.Fatalf("EdgeRoute(%s) = (_, %v, %v), want handled without error", tc.name, handled, err)
		}
		if body := mustBody(t, request); body["cursor"] != nil {
			t.Errorf("EdgeRoute(%s) body[cursor] = %#v, want omitted", tc.name, body["cursor"])
		}
	}

	_, handled, err = EdgeRoute("list_relationship_edges", routecontract.Arguments{
		"verb":   "DEPENDS_ON",
		"cursor": 123,
	})
	if !handled || err == nil {
		t.Fatalf("EdgeRoute(non-string cursor) = (_, %v, %v), want handled error", handled, err)
	}
	if !strings.Contains(err.Error(), "cursor must be a string") {
		t.Errorf("EdgeRoute(non-string cursor) error = %q, want cursor-must-be-string", err.Error())
	}
}
