// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package fields_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/fields"
)

func TestPropertySchema(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(fields.Property())
	if err != nil {
		t.Fatalf("marshal Property(): %v", err)
	}
	want := `{"description":"Optional dot-path field names to include in each returned item (pagination and truth metadata are always preserved).","items":{"type":"string"},"maxItems":64,"type":"array"}`
	if string(raw) != want {
		t.Errorf("Property() = %s, want %s", raw, want)
	}
}

func TestSplitAndValidation(t *testing.T) {
	t.Parallel()

	args := map[string]any{"repo_id": "r", "fields": []any{"id", "nested.name"}}
	clean, set, err := fields.Split(args)
	if err != nil || set.Empty() {
		t.Fatalf("Split() = (%v, %v), want non-empty set", set, err)
	}
	if _, present := clean["fields"]; present || clean["repo_id"] != "r" {
		t.Errorf("clean args = %#v, want repo_id without fields", clean)
	}
	if _, present := args["fields"]; !present {
		t.Error("Split mutated caller args")
	}

	for _, empty := range []map[string]any{
		nil,
		{"repo_id": "r"},
		{"fields": nil},
		{"fields": []any{}},
		{"fields": []string{}},
	} {
		if _, set, err := fields.Split(empty); err != nil || !set.Empty() {
			t.Errorf("Split(%v) = (%v, %v), want empty set", empty, set, err)
		}
	}

	tooMany := make([]any, fields.MaxFields+1)
	for i := range tooMany {
		tooMany[i] = "a"
	}
	for name, bad := range map[string]any{
		"string":        "id",
		"number":        3,
		"non-string":    []any{1},
		"invalid chars": []any{"a b"},
		"empty part":    []any{"a..b"},
		"too deep":      []any{"a.b.c.d.e"},
		"too long":      []any{strings.Repeat("a", 129)},
		"too many":      tooMany,
	} {
		if _, _, err := fields.Split(map[string]any{"fields": bad}); err == nil {
			t.Errorf("Split(%s) error = nil, want error", name)
		}
	}
}

func mustMap(t *testing.T, v any, label string) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s = %T, want map[string]any", label, v)
	}
	return m
}

func mustSlice(t *testing.T, v any, label string) []any {
	t.Helper()
	s, ok := v.([]any)
	if !ok {
		t.Fatalf("%s = %T, want []any", label, v)
	}
	return s
}

func TestProjectRowsBucketsAndTopLevel(t *testing.T) {
	t.Parallel()

	t.Run("collection_rows_keep_control_keys_and_markers", func(t *testing.T) {
		t.Parallel()

		set, err := fields.Parse([]string{"id", "meta.kind"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		data := map[string]any{
			"findings": []any{
				map[string]any{
					"id":            "f-1",
					"blob":          "huge",
					"meta":          map[string]any{"kind": "cve", "drop": "x"},
					"page_position": float64(0),
				},
			},
			"count":      float64(1),
			"limit":      float64(10),
			"offset":     float64(0),
			"pagination": map[string]any{"mode": "offset"},
		}
		projected := mustMap(t, set.Project(data), "projected")
		if projected["count"] != float64(1) || projected["pagination"] == nil {
			t.Fatalf("control keys lost: %#v", projected)
		}
		findings := mustSlice(t, projected["findings"], "findings")
		row := mustMap(t, findings[0], "findings[0]")
		if row["id"] != "f-1" || row["page_position"] != float64(0) {
			t.Errorf("projected row = %#v, want id and page_position", row)
		}
		if _, leaked := row["blob"]; leaked {
			t.Errorf("projected row leaked blob: %#v", row)
		}
		meta := mustMap(t, row["meta"], "meta")
		if len(meta) != 1 || meta["kind"] != "cve" {
			t.Errorf("projected meta = %#v, want only kind", meta)
		}
	})

	t.Run("bucket_collections_project_nested_rows", func(t *testing.T) {
		t.Parallel()

		set, err := fields.Parse([]string{"entity_id"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		data := map[string]any{
			"candidate_buckets": map[string]any{
				"high": []any{
					map[string]any{"entity_id": "e1", "docstring": "very long"},
				},
			},
		}
		projected := mustMap(t, set.Project(data), "projected")
		bucket := mustMap(t, projected["candidate_buckets"], "candidate_buckets")
		high := mustSlice(t, bucket["high"], "high")
		row := mustMap(t, high[0], "high[0]")
		if len(row) != 1 || row["entity_id"] != "e1" {
			t.Errorf("projected bucket row = %#v, want only entity_id", row)
		}
	})

	t.Run("unmatched_nested_path_omitted_and_rowless_unmatched_unchanged", func(t *testing.T) {
		t.Parallel()

		set, err := fields.Parse([]string{"missing.nested"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		rowless := map[string]any{"name": "svc", "count": float64(1)}
		got := mustMap(t, set.Project(rowless), "rowless")
		if got["name"] != "svc" {
			t.Errorf("rowless unmatched changed: %#v", got)
		}
	})

	t.Run("empty_collection_preserved_on_top_level_select", func(t *testing.T) {
		t.Parallel()

		set, err := fields.Parse([]string{"summary"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		data := map[string]any{
			"summary":  "ok",
			"extra":    "drop-me",
			"findings": []any{},
			"count":    float64(0),
		}
		got := mustMap(t, set.Project(data), "top-level")
		if got["summary"] != "ok" || got["findings"] == nil {
			t.Errorf("top-level projection = %#v, want summary and empty findings", got)
		}
		if _, leaked := got["extra"]; leaked {
			t.Errorf("top-level projection leaked extra: %#v", got)
		}
	})

	t.Run("budget_trimmed_preserved_on_top_level_select", func(t *testing.T) {
		t.Parallel()

		set, err := fields.Parse([]string{"summary"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		data := map[string]any{
			"summary":        "ok",
			"extra":          "drop-me",
			"budget_trimmed": map[string]any{"reason": "response_byte_budget"},
			"budget_page":    map[string]any{"reason": "response_byte_budget"},
			"pagination":     map[string]any{"mode": "offset"},
			"truncated":      true,
		}
		got := mustMap(t, set.Project(data), "top-level")
		for _, key := range []string{"summary", "budget_trimmed", "budget_page", "pagination", "truncated"} {
			if _, ok := got[key]; !ok {
				t.Errorf("top-level projection missing %q: %#v", key, got)
			}
		}
		if _, leaked := got["extra"]; leaked {
			t.Errorf("top-level projection leaked extra: %#v", got)
		}
	})

	t.Run("summaries_collection_projects_cloudtrail_rows", func(t *testing.T) {
		t.Parallel()

		set, err := fields.Parse([]string{"anchor_finding_uid", "event_count"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		data := map[string]any{
			"status": "observed",
			"summaries": []any{
				map[string]any{
					"anchor_finding_uid": "csf:gd:1",
					"event_count":        float64(3),
					"events":             []any{map[string]any{"event_name": "GetSecretValue"}},
				},
			},
			"count":  float64(1),
			"limit":  float64(25),
			"offset": float64(0),
		}
		projected := mustMap(t, set.Project(data), "projected")
		summaries := mustSlice(t, projected["summaries"], "summaries")
		row := mustMap(t, summaries[0], "summaries[0]")
		if row["anchor_finding_uid"] != "csf:gd:1" || row["event_count"] != float64(3) {
			t.Errorf("projected summary row = %#v, want anchor_finding_uid and event_count", row)
		}
		if _, leaked := row["events"]; leaked {
			t.Errorf("projected summary row leaked events: %#v", row)
		}
	})

	t.Run("parity_144_relationships_and_resource_types_project_rows", func(t *testing.T) {
		t.Parallel()

		for _, key := range []string{"relationships", "resource_types", "rules"} {
			if !fields.IsCollectionKey(key) {
				t.Errorf("IsCollectionKey(%q) = false, want true for the #144 cloud tools", key)
			}
		}
		set, err := fields.Parse([]string{"resource_type", "count"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		data := map[string]any{
			"resource_types": []any{
				map[string]any{"provider": "aws", "resource_type": "aws_ec2_instance", "count": float64(3), "supported": true},
			},
			"grouped_by_provider": []any{map[string]any{"provider": "aws", "count": float64(3)}},
			"next_cursor":         map[string]any{"after_provider": "aws", "after_service_kind": "ec2", "after_resource_type": "aws_ec2_instance"},
			"count":               float64(1),
		}
		projected := mustMap(t, set.Project(data), "projected")
		row := mustMap(t, mustSlice(t, projected["resource_types"], "resource_types")[0], "resource_types[0]")
		if _, leaked := row["supported"]; leaked || row["resource_type"] != "aws_ec2_instance" {
			t.Errorf("projected resource type row = %#v, want resource_type and count only", row)
		}
		if _, kept := projected["next_cursor"]; !kept {
			t.Errorf("projection dropped next_cursor: %#v", projected)
		}
		if _, kept := projected["grouped_by_provider"]; !kept {
			t.Errorf("projection dropped grouped_by_provider rollup: %#v", projected)
		}
	})

	t.Run("project_raw_preserves_json_numbers", func(t *testing.T) {
		t.Parallel()

		set, err := fields.Parse([]string{"id"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		raw := json.RawMessage(`{"items":[{"id":9007199254740993,"drop":"x"}],"count":1}`)
		got := string(set.ProjectRaw(raw))
		if !strings.Contains(got, "9007199254740993") || strings.Contains(got, "drop") {
			t.Errorf("ProjectRaw() = %s", got)
		}
	})

	t.Run("repo_map_projects_hubs_without_corrupting_clusters", func(t *testing.T) {
		t.Parallel()

		asMap := func(v any, label string) map[string]any {
			t.Helper()
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("%s = %T, want map[string]any", label, v)
			}
			return m
		}
		asSlice := func(v any, label string) []any {
			t.Helper()
			s, ok := v.([]any)
			if !ok {
				t.Fatalf("%s = %T, want []any", label, v)
			}
			return s
		}

		repoMap := map[string]any{
			"store":      "neo4j",
			"file_count": 42,
			"languages":  []any{"go"},
			"hubs":       []any{map[string]any{"uid": "h1", "name": "Dispatch", "in_degree": 19}},
			"clusters":   []any{map[string]any{"module_path": "internal/dispatch", "file_count": 12}},
		}

		setHubs, err := fields.Parse([]string{"name", "in_degree"})
		if err != nil {
			t.Fatalf("Parse(hubs): %v", err)
		}
		projHubs := asMap(setHubs.Project(repoMap), "projHubs")
		hub0 := asMap(asSlice(projHubs["hubs"], "hubs")[0], "hubs[0]")
		if hub0["name"] != "Dispatch" || hub0["in_degree"] != 19 || len(hub0) != 2 {
			t.Fatalf("hubs[0] = %#v, want only name and in_degree", hub0)
		}
		cluster0 := asMap(asSlice(projHubs["clusters"], "clusters")[0], "clusters[0]")
		if cluster0["module_path"] != "internal/dispatch" || cluster0["file_count"] != 12 {
			t.Fatalf("clusters[0] corrupted = %#v", cluster0)
		}

		setTop, err := fields.Parse([]string{"file_count"})
		if err != nil {
			t.Fatalf("Parse(file_count): %v", err)
		}
		projTop := asMap(setTop.Project(repoMap), "projTop")
		if projTop["file_count"] != 42 || len(projTop) != 1 {
			t.Fatalf("top-level file_count projection = %#v, want only file_count", projTop)
		}

		setBoth, err := fields.Parse([]string{"hubs.name", "clusters.module_path"})
		if err != nil {
			t.Fatalf("Parse(both): %v", err)
		}
		projBoth := asMap(setBoth.Project(repoMap), "projBoth")
		bothHub0 := asMap(asSlice(projBoth["hubs"], "both.hubs")[0], "both.hubs[0]")
		bothCluster0 := asMap(asSlice(projBoth["clusters"], "both.clusters")[0], "both.clusters[0]")
		if bothHub0["name"] != "Dispatch" || bothCluster0["module_path"] != "internal/dispatch" {
			t.Fatalf("explicit hubs+clusters projection = %#v", projBoth)
		}
	})
}
