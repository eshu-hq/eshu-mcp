// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package contenttools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestRouteForwardsWave12ContentSearchFilters pins eshu#12975 parity as
// synced by eshu-mcp#141: search_file_content forwards include_lockfiles
// (raw, never BoolOr-coerced), language, and path_prefix; search_entity_content
// forwards include_lockfiles (raw), order, and budget_ms. Absent arguments
// keep the exact prior wire body.
func TestRouteForwardsWave12ContentSearchFilters(t *testing.T) {
	t.Parallel()

	t.Run("search_file_content forwards lockfile language and path filters", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{
			"pattern":           "decode",
			"include_lockfiles": true,
			"language":          "go",
			"path_prefix":       "src/",
		})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		if req.Path != "/api/v0/content/files/search" {
			t.Errorf("path = %q, want /api/v0/content/files/search", req.Path)
		}
		body := mustMapBody(t, req)
		if got := body["include_lockfiles"]; got != true {
			t.Errorf("body[include_lockfiles] = %#v, want true", got)
		}
		if got := body["language"]; got != "go" {
			t.Errorf("body[language] = %#v, want \"go\"", got)
		}
		if got := body["path_prefix"]; got != "src/" {
			t.Errorf("body[path_prefix] = %#v, want \"src/\"", got)
		}
	})

	t.Run("search_file_content forwards non-boolean include_lockfiles raw", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{
			"pattern":           "decode",
			"include_lockfiles": "yes",
		})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if got := body["include_lockfiles"]; got != "yes" {
			t.Errorf("body[include_lockfiles] = %#v, want raw \"yes\" (never BoolOr-coerced)", got)
		}
	})

	t.Run("search_file_content omits wave12 filters when absent", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{"pattern": "decode"})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		for _, key := range []string{"include_lockfiles", "language", "path_prefix"} {
			if _, present := body[key]; present {
				t.Errorf("body[%q] present = %#v, want absent", key, body[key])
			}
		}
	})

	t.Run("search_entity_content forwards lockfile order and budget", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_entity_content", routecontract.Arguments{
			"pattern":           "decode",
			"include_lockfiles": true,
			"order":             "unordered",
			"budget_ms":         float64(5000),
		})
		if !ok {
			t.Fatal("Route(search_entity_content) handled = false, want true")
		}
		if req.Path != "/api/v0/content/entities/search" {
			t.Errorf("path = %q, want /api/v0/content/entities/search", req.Path)
		}
		body := mustMapBody(t, req)
		if got := body["include_lockfiles"]; got != true {
			t.Errorf("body[include_lockfiles] = %#v, want true", got)
		}
		if got := body["order"]; got != "unordered" {
			t.Errorf("body[order] = %#v, want \"unordered\"", got)
		}
		if got := body["budget_ms"]; got != float64(5000) {
			t.Errorf("body[budget_ms] = %#v, want 5000", got)
		}
	})

	t.Run("search_entity_content forwards non-boolean include_lockfiles raw", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_entity_content", routecontract.Arguments{
			"pattern":           "decode",
			"include_lockfiles": "yes",
		})
		if !ok {
			t.Fatal("Route(search_entity_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if got := body["include_lockfiles"]; got != "yes" {
			t.Errorf("body[include_lockfiles] = %#v, want raw \"yes\" (never BoolOr-coerced)", got)
		}
	})

	t.Run("search_entity_content omits wave12 filters when absent", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_entity_content", routecontract.Arguments{"pattern": "decode"})
		if !ok {
			t.Fatal("Route(search_entity_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		for _, key := range []string{"include_lockfiles", "order", "budget_ms"} {
			if _, present := body[key]; present {
				t.Errorf("body[%q] present = %#v, want absent", key, body[key])
			}
		}
	})
}
