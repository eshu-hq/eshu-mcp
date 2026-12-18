// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package contenttools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestSearchFileContentForwardsGroupByAndOrderWithGroupByDefaultLimit50(t *testing.T) {
	t.Parallel()

	t.Run("group_by repo_id defaults limit to 50", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{
			"pattern":  "terraform",
			"group_by": "repo_id",
		})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if got := body["group_by"]; got != "repo_id" {
			t.Errorf("body[group_by] = %#v, want \"repo_id\"", got)
		}
		if got := body["limit"]; got != 50 {
			t.Errorf("body[limit] = %#v, want 50", got)
		}
	})

	t.Run("group_by repo_id preserves explicit limit", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{
			"pattern":  "terraform",
			"group_by": "repo_id",
			"limit":    25,
		})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if got := body["group_by"]; got != "repo_id" {
			t.Errorf("body[group_by] = %#v, want \"repo_id\"", got)
		}
		if got := body["limit"]; got != 25 {
			t.Errorf("body[limit] = %#v, want 25", got)
		}
	})

	t.Run("order unordered keeps default limit 10", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{
			"pattern": "terraform",
			"order":   "unordered",
		})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if got := body["order"]; got != "unordered" {
			t.Errorf("body[order] = %#v, want \"unordered\"", got)
		}
		if got := body["limit"]; got != 10 {
			t.Errorf("body[limit] = %#v, want 10", got)
		}
	})

	t.Run("invalid group_by and order forwarded verbatim", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{
			"pattern":  "terraform",
			"group_by": "invalid_group",
			"order":    "invalid_order",
		})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if got := body["group_by"]; got != "invalid_group" {
			t.Errorf("body[group_by] = %#v, want \"invalid_group\"", got)
		}
		if got := body["order"]; got != "invalid_order" {
			t.Errorf("body[order] = %#v, want \"invalid_order\"", got)
		}
		if got := body["limit"]; got != 10 {
			t.Errorf("body[limit] = %#v, want 10", got)
		}
	})

	t.Run("omitted group_by and order stay absent", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_file_content", routecontract.Arguments{"pattern": "terraform"})
		if !ok {
			t.Fatal("Route(search_file_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if _, present := body["group_by"]; present {
			t.Errorf("omitted group_by was forwarded: %#v", body)
		}
		if _, present := body["order"]; present {
			t.Errorf("omitted order was forwarded: %#v", body)
		}
		if got := body["limit"]; got != 10 {
			t.Errorf("body[limit] = %#v, want 10", got)
		}
	})

	// eshu#12975 (eshu-mcp#141): entity search now forwards order like the
	// file route; group_by remains file-only.
	t.Run("search_entity_content forwards order but not group_by", func(t *testing.T) {
		t.Parallel()

		req, ok := Route("search_entity_content", routecontract.Arguments{
			"pattern":  "terraform",
			"group_by": "repo_id",
			"order":    "unordered",
		})
		if !ok {
			t.Fatal("Route(search_entity_content) handled = false, want true")
		}
		body := mustMapBody(t, req)
		if _, present := body["group_by"]; present {
			t.Errorf("search_entity_content unexpectedly forwarded group_by: %#v", body)
		}
		if got := body["order"]; got != "unordered" {
			t.Errorf("search_entity_content body[order] = %#v, want unordered (eshu#12975)", got)
		}
		if got := body["limit"]; got != 10 {
			t.Errorf("body[limit] = %#v, want 10", got)
		}
	})
}
