// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "testing"

// TestGetGenerationLifecycleForwardsStoredStatusStates proves
// get_generation_lifecycle forwards each stored lifecycle status value
// (including "active" and "superseded") verbatim to GET
// /api/v0/freshness/generations.
func TestGetGenerationLifecycleForwardsStoredStatusStates(t *testing.T) {
	t.Parallel()

	for _, status := range []string{"pending", "active", "superseded", "completed", "failed"} {
		route, err := ResolveRoute("get_generation_lifecycle", map[string]any{"status": status})
		if err != nil {
			t.Fatalf("ResolveRoute(get_generation_lifecycle, status=%q) error = %v", status, err)
		}
		if route.Method != "GET" || route.Path != "/api/v0/freshness/generations" {
			t.Fatalf("route = %s %s, want GET /api/v0/freshness/generations", route.Method, route.Path)
		}
		if route.Query["status"] != status {
			t.Errorf("route.Query[status] = %q, want %q", route.Query["status"], status)
		}
	}
}
