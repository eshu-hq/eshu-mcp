// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAnalyzeCodeRelationshipsDispatchForwardsEntityIDWithoutTarget proves
// calling analyze_code_relationships with entity_id and no target forwards
// entity_id over HTTP to the expected eshu-api route for story, typed-story,
// and route query types instead of dropping entity_id.
func TestAnalyzeCodeRelationshipsDispatchForwardsEntityIDWithoutTarget(t *testing.T) {
	t.Parallel()

	const wantEntityID = "content-entity:repo-1:fn:computeTotal"

	cases := []struct {
		queryType string
		wantPath  string
	}{
		{queryType: "find_callers", wantPath: "/api/v0/code/relationships/story"},
		{queryType: "find_callees", wantPath: "/api/v0/code/relationships/story"},
		{queryType: "class_hierarchy", wantPath: "/api/v0/code/relationships/story"},
		{queryType: "overrides", wantPath: "/api/v0/code/relationships/story"},
		{queryType: "who_modifies", wantPath: "/api/v0/code/relationships"},
	}

	for _, tc := range cases {
		t.Run(tc.queryType, func(t *testing.T) {
			t.Parallel()

			var gotPath string
			var gotBody map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("decode request body: %v", err)
					http.Error(w, "bad json", http.StatusBadRequest)
					return
				}
				if gotBody["entity_id"] != wantEntityID {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					if err := json.NewEncoder(w).Encode(map[string]any{
						"error":  "Bad Request",
						"detail": "entity_id or target is required",
					}); err != nil {
						t.Errorf("encode error response: %v", err)
					}
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
					Data: map[string]any{
						"relationships": []any{},
						"count":         0,
					},
					Truth: freshTruth(),
				}); err != nil {
					t.Errorf("encode response: %v", err)
				}
			}))
			t.Cleanup(srv.Close)

			res, err := Dispatch(t.Context(), testClient(t, srv.URL), "analyze_code_relationships", map[string]any{
				"query_type": tc.queryType,
				"entity_id":  wantEntityID,
			}, "", nil, DefaultOptions())
			if err != nil {
				t.Fatalf("Dispatch(%s) error = %v", tc.queryType, err)
			}
			if res == nil || res.IsError {
				t.Fatalf("Dispatch(%s) result = %+v, want non-error result", tc.queryType, res)
			}
			if gotPath != tc.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tc.wantPath)
			}
			if gotBody["entity_id"] != wantEntityID {
				t.Errorf("forwarded body[entity_id] = %#v, want %q", gotBody["entity_id"], wantEntityID)
			}
		})
	}
}

// TestGetGenerationLifecycleDispatchStatusCompletedPassthrough proves
// get_generation_lifecycle forwards status="completed" verbatim to
// GET /api/v0/freshness/generations and preserves the response envelope.
func TestGetGenerationLifecycleDispatchStatusCompletedPassthrough(t *testing.T) {
	t.Parallel()

	var gotPath, gotStatus string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotStatus = r.URL.Query().Get("status")
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
			Data: map[string]any{
				"generations": []any{
					map[string]any{"generation_id": "gen-1", "status": "active"},
				},
				"count": 1,
			},
			Truth: freshTruth(),
		}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	res, err := Dispatch(t.Context(), testClient(t, srv.URL), "get_generation_lifecycle", map[string]any{
		"status": "completed",
	}, "", nil, DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch(get_generation_lifecycle) error = %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("Dispatch(get_generation_lifecycle) = %+v, want non-error", res)
	}
	if gotPath != "/api/v0/freshness/generations" {
		t.Errorf("path = %q, want /api/v0/freshness/generations", gotPath)
	}
	if gotStatus != "completed" {
		t.Errorf("query status = %q, want completed", gotStatus)
	}
}

// TestGetRepositoryCoverageDispatchClearedLastErrorPassthrough proves
// get_repository_coverage forwards to GET /api/v0/repositories/{repo_id}/coverage
// and preserves cleared last_error and graph_stats_skipped fields without
// transforming or synthesizing errors.
func TestGetRepositoryCoverageDispatchClearedLastErrorPassthrough(t *testing.T) {
	t.Parallel()

	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(&ResponseEnvelope{
			Data: map[string]any{
				"repo_id":             "repo-1",
				"last_error":          "",
				"graph_stats_skipped": false,
				"completeness_state":  "complete",
			},
			Truth: freshTruth(),
		}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)

	res, err := Dispatch(t.Context(), testClient(t, srv.URL), "get_repository_coverage", map[string]any{
		"repo_id": "repo-1",
	}, "", nil, DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch(get_repository_coverage) error = %v", err)
	}
	if res == nil || res.IsError || res.Envelope == nil {
		t.Fatalf("Dispatch(get_repository_coverage) = %+v, want non-error envelope", res)
	}
	if gotPath != "/api/v0/repositories/repo-1/coverage" {
		t.Errorf("path = %q, want /api/v0/repositories/repo-1/coverage", gotPath)
	}
	data, ok := res.Envelope.Data.(map[string]any)
	if !ok {
		t.Fatalf("data = %T, want map[string]any", res.Envelope.Data)
	}
	if data["last_error"] != "" {
		t.Errorf("data[last_error] = %#v, want empty string", data["last_error"])
	}
	if data["graph_stats_skipped"] != false {
		t.Errorf("data[graph_stats_skipped] = %#v, want false", data["graph_stats_skipped"])
	}
}
