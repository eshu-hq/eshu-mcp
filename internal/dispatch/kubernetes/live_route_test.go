// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package kubernetestools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// Ported from go/internal/mcp/kubernetes/live_routes_test.go at
// eshu-hq/eshu#12232 (4d6507d663); only the routecontract import path changed,
// plus the empty-string omission case below.

func liveArguments() routecontract.Arguments {
	return routecontract.Arguments{
		"cluster_id": "c1", "environment": "prod", "image_ref": "img", "kind": "Pod",
		"label": "app=web", "namespace": "ns", "node_name": "n1", "q": "web",
		"repo_id": "repo-1", "service_account": "sa", "workload_id": "w1",
		"limit": float64(7), "cursor": "tok", "group_by": "kind", "decoy": "x",
	}
}

func wantLiveFilters() map[string]string {
	return map[string]string{
		"cluster_id": "c1", "environment": "prod", "image_ref": "img", "kind": "Pod",
		"label": "app=web", "namespace": "ns", "node_name": "n1", "q": "web",
		"repo_id": "repo-1", "service_account": "sa", "workload_id": "w1", "limit": "7",
	}
}

func TestRouteListKubernetesResourcesSendsEveryFilter(t *testing.T) {
	t.Parallel()
	got, ok := Route("list_kubernetes_resources", liveArguments())
	if !ok {
		t.Fatal("list_kubernetes_resources not handled")
	}
	wantQuery := wantLiveFilters()
	wantQuery["cursor"] = "tok"
	want := routecontract.Request{Method: "GET", Path: "/api/v0/kubernetes/resources", Query: wantQuery}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Route() = %#v, want %#v", got, want)
	}
}

func TestRouteCountKubernetesResourcesSendsGroupBy(t *testing.T) {
	t.Parallel()
	got, ok := Route("count_kubernetes_resources", liveArguments())
	if !ok {
		t.Fatal("count_kubernetes_resources not handled")
	}
	wantQuery := wantLiveFilters()
	wantQuery["group_by"] = "kind"
	want := routecontract.Request{Method: "GET", Path: "/api/v0/kubernetes/resources/summary", Query: wantQuery}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Route() = %#v, want %#v", got, want)
	}
}

func TestRouteLiveResourcesDefaultsLimit(t *testing.T) {
	t.Parallel()
	got, _ := Route("list_kubernetes_resources", routecontract.Arguments{})
	if got.Query["limit"] != "50" {
		t.Fatalf("limit = %q, want 50", got.Query["limit"])
	}
}

func TestRouteGetKubernetesTopologyEscapesObjectID(t *testing.T) {
	t.Parallel()
	got, ok := Route("get_kubernetes_topology", routecontract.Arguments{"object_id": "apps/v1/Deployment/ns/web", "cluster_id": "c1"})
	if !ok {
		t.Fatal("get_kubernetes_topology not handled")
	}
	want := routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/kubernetes/topology/apps%2Fv1%2FDeployment%2Fns%2Fweb",
		Query:  map[string]string{"cluster_id": "c1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Route() = %#v, want %#v", got, want)
	}
}

func TestRouteGetKubernetesTopologyForwardsLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		args      routecontract.Arguments
		wantQuery map[string]string
	}{
		{"int", routecontract.Arguments{"object_id": "o1", "limit": 50}, map[string]string{"limit": "50"}},
		{"float64", routecontract.Arguments{"object_id": "o1", "limit": float64(50)}, map[string]string{"limit": "50"}},
		{"omitted", routecontract.Arguments{"object_id": "o1"}, map[string]string{}},
		{"nil", routecontract.Arguments{"object_id": "o1", "limit": nil}, map[string]string{}},
		{"blank", routecontract.Arguments{"object_id": "o1", "limit": "   "}, map[string]string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := Route("get_kubernetes_topology", tc.args)
			if !ok {
				t.Fatal("get_kubernetes_topology not handled")
			}
			if !reflect.DeepEqual(got.Query, tc.wantQuery) {
				t.Fatalf("query = %#v, want %#v", got.Query, tc.wantQuery)
			}
		})
	}
}

// TestRouteLiveToolsOmitUnsetFilters pins that a filter the caller did not
// name is absent from the query, not present as an empty value; the
// resources handler rejects an empty label= with 400.
func TestRouteLiveToolsOmitUnsetFilters(t *testing.T) {
	t.Parallel()
	for tool, want := range map[string]map[string]string{
		"list_kubernetes_resources":  {"limit": "50"},
		"count_kubernetes_resources": {"limit": "50"},
		"get_kubernetes_topology":    {},
	} {
		got, ok := Route(tool, routecontract.Arguments{"object_id": "o1"})
		if !ok {
			t.Fatalf("%s not handled", tool)
		}
		if !reflect.DeepEqual(got.Query, want) {
			t.Errorf("%s query = %#v, want %#v", tool, got.Query, want)
		}
	}
}

// TestRouteLiveToolsOmitEmptyAndNilFilters pins the #12232 R1 invariant for
// callers that send an optional key explicitly empty or null: the key is
// dropped, never forwarded as key=, so core never sees label= (a 400).
func TestRouteLiveToolsOmitEmptyAndNilFilters(t *testing.T) {
	t.Parallel()
	optional := []string{
		"label", "cluster_id", "namespace", "kind", "q", "image_ref",
		"service_account", "node_name", "workload_id", "environment",
		"repo_id", "cursor", "group_by",
	}
	for _, blank := range []any{"", nil} {
		args := routecontract.Arguments{"object_id": "o1", "offset": blank}
		for _, key := range optional {
			args[key] = blank
		}
		for tool, want := range map[string]map[string]string{
			"list_kubernetes_resources":  {"limit": "50"},
			"count_kubernetes_resources": {"limit": "50"},
			"get_kubernetes_topology":    {},
		} {
			got, ok := Route(tool, args)
			if !ok {
				t.Fatalf("%s not handled", tool)
			}
			if !reflect.DeepEqual(got.Query, want) {
				t.Errorf("%s with %#v filters: query = %#v, want %#v", tool, blank, got.Query, want)
			}
		}
	}
}

func TestRouteCountKubernetesResourcesForwardsOffset(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      routecontract.Arguments
		wantQuery map[string]string
	}{
		{
			name:      "positive_int_offset",
			args:      routecontract.Arguments{"group_by": "kind", "offset": 50},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "50"},
		},
		{
			name:      "positive_float64_offset",
			args:      routecontract.Arguments{"group_by": "kind", "offset": float64(50)},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "50"},
		},
		{
			name:      "zero_offset_preserved",
			args:      routecontract.Arguments{"group_by": "kind", "offset": 0},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "0"},
		},
		{
			name:      "omitted_offset_absent",
			args:      routecontract.Arguments{"group_by": "kind"},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50"},
		},
		{
			name:      "invalid_string_offset_forwarded_verbatim",
			args:      routecontract.Arguments{"group_by": "kind", "offset": "bad"},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "bad"},
		},
		{
			name:      "fractional_offset_forwarded_verbatim",
			args:      routecontract.Arguments{"group_by": "kind", "offset": float64(12.5)},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "12.5"},
		},
		{
			name:      "whitespace_string_offset_omitted",
			args:      routecontract.Arguments{"group_by": "kind", "offset": "   "},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50"},
		},
		{
			name:      "negative_offset_forwarded_verbatim",
			args:      routecontract.Arguments{"group_by": "kind", "offset": -1},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "-1"},
		},
		{
			name:      "above_max_offset_forwarded_verbatim",
			args:      routecontract.Arguments{"group_by": "kind", "offset": 10001},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "10001"},
		},
		{
			name:      "overflow_float64_offset_not_wrapped_to_int64",
			args:      routecontract.Arguments{"group_by": "kind", "offset": float64(1e20)},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "1e+20"},
		},
		{
			name:      "overflow_float32_offset_not_wrapped_to_int64",
			args:      routecontract.Arguments{"group_by": "kind", "offset": float32(1e20)},
			wantQuery: map[string]string{"group_by": "kind", "limit": "50", "offset": "1e+20"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := Route("count_kubernetes_resources", tc.args)
			if !ok {
				t.Fatal("count_kubernetes_resources not handled")
			}
			want := routecontract.Request{
				Method: "GET",
				Path:   "/api/v0/kubernetes/resources/summary",
				Query:  tc.wantQuery,
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Route() = %#v, want %#v", got, want)
			}
		})
	}
}
