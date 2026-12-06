// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "testing"

// TestResolveRouteKeepsIncidentIDFallback pins the eshu-hq/eshu-mcp#77
// kept read: when provider_incident_id is absent, ResolveRoute still
// resolves the older incident_id spelling into the incident path, exactly
// as the source does. The schema declares the alias; this test proves the
// route keeps honoring it.
func TestResolveRouteKeepsIncidentIDFallback(t *testing.T) {
	t.Parallel()

	route, err := ResolveRoute("get_incident_context", map[string]any{
		"incident_id": "inc-9",
	})
	if err != nil {
		t.Fatalf("ResolveRoute() error = %v, want nil", err)
	}
	if got, want := route.Path, "/api/v0/incidents/inc-9/context"; got != want {
		t.Fatalf("route.Path = %q, want %q", got, want)
	}
}

// TestResolveRouteKeepsEntityNameFallback pins eshu-hq/eshu-mcp#76 through
// ResolveRoute: resolve_entity keeps preferring name over query.
func TestResolveRouteKeepsEntityNameFallback(t *testing.T) {
	t.Parallel()

	route, err := ResolveRoute("resolve_entity", map[string]any{
		"name":  "EntityName",
		"query": "QueryName",
	})
	if err != nil {
		t.Fatalf("ResolveRoute(resolve_entity) error = %v, want nil", err)
	}
	if route.Path != "/api/v0/entities/resolve" {
		t.Fatalf("route.Path = %q, want /api/v0/entities/resolve", route.Path)
	}
	body, ok := route.Body.(map[string]any)
	if !ok {
		t.Fatalf("route.Body = %T, want map[string]any", route.Body)
	}
	if got := body["name"]; got != "EntityName" {
		t.Fatalf("body[name] = %#v, want \"EntityName\"", got)
	}
}
