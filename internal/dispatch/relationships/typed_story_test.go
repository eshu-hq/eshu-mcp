// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package relationshiptools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func mustBody(t *testing.T, req routecontract.Request) map[string]any {
	t.Helper()
	body, ok := req.Body.(map[string]any)
	if !ok {
		t.Fatalf("body type %T", req.Body)
	}
	return body
}

func TestTypedStoryRequestShape(t *testing.T) {
	t.Parallel()

	args := routecontract.Arguments{
		"target":         "pkg.Foo",
		"repo_id":        "r1",
		"language":       "go",
		"max_depth":      3,
		"min_confidence": 0.5,
	}
	req := analyzeCodeRelationshipsTypedStoryRequest(args, "overrides", "both", "OVERRIDES")
	if req.Method != "POST" || req.Path != "/api/v0/code/relationships/story" {
		t.Fatalf("request = %s %s", req.Method, req.Path)
	}
	body, ok := req.Body.(map[string]any)
	if !ok {
		t.Fatalf("body type %T", req.Body)
	}
	if body["query_type"] != "overrides" || body["direction"] != "both" || body["relationship_type"] != "OVERRIDES" {
		t.Fatalf("body = %#v", body)
	}
	if body["max_depth"] != 3 {
		t.Fatalf("max_depth = %#v", body["max_depth"])
	}
	if body["min_confidence"] != 0.5 {
		t.Fatalf("min_confidence = %#v", body["min_confidence"])
	}
	def := analyzeCodeRelationshipsTypedStoryRequest(routecontract.Arguments{}, "q", "d", "r")
	defBody, ok := def.Body.(map[string]any)
	if !ok {
		t.Fatalf("body type %T", def.Body)
	}
	if defBody["max_depth"] != 5 || defBody["limit"] != 25 {
		t.Fatalf("defaults = %#v", defBody)
	}
	if _, ok := defBody["min_confidence"]; ok {
		t.Fatal("absent min_confidence must stay absent")
	}
}

func TestCrossRepoAndMaxDepth(t *testing.T) {
	t.Parallel()

	if !analyzeCodeRelationshipsCrossRepo(routecontract.Arguments{"cross_repo": true}, false) {
		t.Fatal("explicit cross_repo not honored")
	}
	if !analyzeCodeRelationshipsCrossRepo(routecontract.Arguments{"scope": "CROSS_repo"}, false) {
		t.Fatal("scope cross_repo not honored")
	}
	if !analyzeCodeRelationshipsCrossRepo(routecontract.Arguments{}, true) {
		t.Fatal("forced cross_repo not honored")
	}
	if analyzeCodeRelationshipsCrossRepo(routecontract.Arguments{}, false) {
		t.Fatal("default must not be cross_repo")
	}
	if got := parseCodeRelationshipMaxDepth(routecontract.Arguments{"max_depth": 2.0}, 5); got != 2 {
		t.Fatalf("float depth = %d", got)
	}
	if got := parseCodeRelationshipMaxDepth(routecontract.Arguments{"max_depth": 4}, 5); got != 4 {
		t.Fatalf("int depth = %d", got)
	}
	if got := parseCodeRelationshipMaxDepth(routecontract.Arguments{}, 5); got != 5 {
		t.Fatalf("default depth = %d", got)
	}
}

func TestResolveQueryTypeSweep(t *testing.T) {
	t.Parallel()

	story := map[string]string{
		"find_callers": "incoming", "find_callees": "outgoing",
		"find_all_callers": "incoming", "find_all_callees": "outgoing",
		"find_cross_repo_callers": "incoming", "find_cross_repo_callees": "outgoing",
		"find_importers": "incoming", "find_cross_repo_importers": "incoming",
	}
	for queryType, direction := range story {
		req, err := resolveAnalyzeCodeRelationshipsRequest(routecontract.Arguments{"query_type": queryType, "target": "T"})
		if err != nil {
			t.Fatalf("%s: %v", queryType, err)
		}
		if req.Path != "/api/v0/code/relationships/story" {
			t.Fatalf("%s path = %s", queryType, req.Path)
		}
		if body := mustBody(t, req); body["direction"] != direction {
			t.Fatalf("%s direction = %#v", queryType, body["direction"])
		}
	}
	typed := map[string]string{
		"class_hierarchy": "INHERITS", "cross_repo_class_hierarchy": "INHERITS",
		"overrides": "OVERRIDES", "cross_repo_overrides": "OVERRIDES",
	}
	for queryType, rel := range typed {
		req, err := resolveAnalyzeCodeRelationshipsRequest(routecontract.Arguments{"query_type": queryType})
		if err != nil {
			t.Fatalf("%s: %v", queryType, err)
		}
		if body := mustBody(t, req); body["relationship_type"] != rel {
			t.Fatalf("%s rel = %#v", queryType, body["relationship_type"])
		}
	}
	dead, err := resolveAnalyzeCodeRelationshipsRequest(routecontract.Arguments{"query_type": "dead_code", "repo_id": "r"})
	if err != nil {
		t.Fatal(err)
	}
	if dead.Path != "/api/v0/code/dead-code" {
		t.Fatalf("dead path = %s", dead.Path)
	}
	if body := mustBody(t, dead); body["repo_id"] != "r" {
		t.Fatalf("dead body = %#v", body)
	}
	fallback, err := resolveAnalyzeCodeRelationshipsRequest(routecontract.Arguments{"query_type": "who_modifies", "target": "T"})
	if err != nil {
		t.Fatal(err)
	}
	if fallback.Path != "/api/v0/code/relationships" {
		t.Fatalf("fallback path = %s", fallback.Path)
	}
	chain, err := resolveAnalyzeCodeRelationshipsRequest(routecontract.Arguments{"query_type": "call_chain", "target": "A -> B"})
	if err != nil {
		t.Fatalf("call_chain: %v", err)
	}
	if chain.Path != "/api/v0/code/call-chain" {
		t.Fatalf("chain path = %s", chain.Path)
	}
	if body := mustBody(t, chain); body["start"] != "A" || body["end"] != "B" {
		t.Fatalf("chain body = %#v", body)
	}
	if _, err := resolveAnalyzeCodeRelationshipsRequest(routecontract.Arguments{"query_type": "call_chain", "target": "noarrow"}); err == nil {
		t.Fatal("bad chain target passed")
	}
	xchain, err := resolveAnalyzeCodeRelationshipsRequest(routecontract.Arguments{"query_type": "find_cross_repo_call_chain", "start_entity_id": "s", "end_entity_id": "e"})
	if err != nil {
		t.Fatalf("xchain: %v", err)
	}
	if body := mustBody(t, xchain); body["cross_repo"] != true {
		t.Fatalf("xchain cross_repo = %#v", body)
	}
}

// TestAnalyzeCodeRelationshipsForwardsEntityIDAcrossQueryTypes proves
// analyze_code_relationships forwards entity_id without requiring target across
// every story, typed-story, and route query_type that accepts an entity
// selector, and supports start_entity_id/end_entity_id for call_chain modes.
func TestAnalyzeCodeRelationshipsForwardsEntityIDAcrossQueryTypes(t *testing.T) {
	t.Parallel()

	const entityID = "content-entity:repo-1:fn:handleOrder"

	storyModes := []struct {
		queryType        string
		direction        string
		relationshipType string
		wantQueryTypeKey bool
	}{
		{"find_callers", "incoming", "CALLS", false},
		{"find_callees", "outgoing", "CALLS", false},
		{"find_all_callers", "incoming", "CALLS", false},
		{"find_all_callees", "outgoing", "CALLS", false},
		{"find_cross_repo_callers", "incoming", "CALLS", false},
		{"find_cross_repo_callees", "outgoing", "CALLS", false},
		{"find_importers", "incoming", "IMPORTS", false},
		{"find_cross_repo_importers", "incoming", "IMPORTS", false},
		{"class_hierarchy", "both", "INHERITS", true},
		{"cross_repo_class_hierarchy", "both", "INHERITS", false},
		{"overrides", "both", "OVERRIDES", true},
		{"cross_repo_overrides", "both", "OVERRIDES", false},
	}
	for _, tc := range storyModes {
		t.Run(tc.queryType, func(t *testing.T) {
			t.Parallel()
			req, handled, err := CodeRoute("analyze_code_relationships", routecontract.Arguments{
				"query_type": tc.queryType,
				"entity_id":  entityID,
				"repo_id":    "repo-1",
			})
			if err != nil || !handled {
				t.Fatalf("CodeRoute(%s) handled=%v err=%v", tc.queryType, handled, err)
			}
			if req.Method != "POST" || req.Path != "/api/v0/code/relationships/story" {
				t.Fatalf("%s request = %s %s, want POST /api/v0/code/relationships/story", tc.queryType, req.Method, req.Path)
			}
			body := mustBody(t, req)
			if body["entity_id"] != entityID {
				t.Errorf("%s body[entity_id] = %#v, want %q", tc.queryType, body["entity_id"], entityID)
			}
			if body["target"] != "" {
				t.Errorf("%s body[target] = %#v, want empty string", tc.queryType, body["target"])
			}
			if body["direction"] != tc.direction || body["relationship_type"] != tc.relationshipType {
				t.Errorf("%s body direction/rel = %v/%v, want %s/%s", tc.queryType, body["direction"], body["relationship_type"], tc.direction, tc.relationshipType)
			}
			if tc.wantQueryTypeKey && body["query_type"] != tc.queryType {
				t.Errorf("%s body[query_type] = %#v, want %q", tc.queryType, body["query_type"], tc.queryType)
			}
		})
	}

	routeModes := []string{
		"who_modifies",
		"module_deps",
		"variable_scope",
		"find_complexity",
		"find_functions_by_argument",
		"find_functions_by_decorator",
	}
	for _, queryType := range routeModes {
		t.Run(queryType, func(t *testing.T) {
			t.Parallel()
			req, handled, err := CodeRoute("analyze_code_relationships", routecontract.Arguments{
				"query_type": queryType,
				"entity_id":  entityID,
				"repo_id":    "repo-1",
			})
			if err != nil || !handled {
				t.Fatalf("CodeRoute(%s) handled=%v err=%v", queryType, handled, err)
			}
			if req.Method != "POST" || req.Path != "/api/v0/code/relationships" {
				t.Fatalf("%s request = %s %s, want POST /api/v0/code/relationships", queryType, req.Method, req.Path)
			}
			body := mustBody(t, req)
			if body["entity_id"] != entityID {
				t.Errorf("%s body[entity_id] = %#v, want %q", queryType, body["entity_id"], entityID)
			}
			if body["name"] != "" {
				t.Errorf("%s body[name] = %#v, want empty string", queryType, body["name"])
			}
		})
	}

	t.Run("entity_id_alongside_target", func(t *testing.T) {
		t.Parallel()
		req, handled, err := CodeRoute("analyze_code_relationships", routecontract.Arguments{
			"query_type": "find_callers",
			"entity_id":  entityID,
			"target":     "handleOrder",
		})
		if err != nil || !handled {
			t.Fatalf("CodeRoute(find_callers, both) handled=%v err=%v", handled, err)
		}
		body := mustBody(t, req)
		if body["entity_id"] != entityID || body["target"] != "handleOrder" {
			t.Errorf("body = %#v, want both entity_id and target forwarded", body)
		}
	})
}
