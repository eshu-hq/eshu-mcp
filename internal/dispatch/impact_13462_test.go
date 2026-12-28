// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"errors"
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestTraceDeploymentChainResolveRouteSelectors(t *testing.T) {
	t.Parallel()

	t.Run("workload_id_only", func(t *testing.T) {
		t.Parallel()
		req, err := ResolveRoute("trace_deployment_chain", map[string]any{"workload_id": "workload:orders"})
		if err != nil {
			t.Fatalf("ResolveRoute(workload_id) error = %v", err)
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("Body = %T, want map[string]any", req.Body)
		}
		if body["workload_id"] != "workload:orders" {
			t.Errorf("body[workload_id] = %#v, want workload:orders", body["workload_id"])
		}
		if _, present := body["service_name"]; present {
			t.Errorf("body unexpectedly has service_name: %#v", body)
		}
		if _, present := body["service_id"]; present {
			t.Errorf("body unexpectedly has service_id: %#v", body)
		}
	})

	t.Run("service_id_only", func(t *testing.T) {
		t.Parallel()
		req, err := ResolveRoute("trace_deployment_chain", map[string]any{"service_id": "service:orders"})
		if err != nil {
			t.Fatalf("ResolveRoute(service_id) error = %v", err)
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("Body = %T, want map[string]any", req.Body)
		}
		if body["service_id"] != "service:orders" {
			t.Errorf("body[service_id] = %#v, want service:orders", body["service_id"])
		}
		if _, present := body["service_name"]; present {
			t.Errorf("body unexpectedly has service_name: %#v", body)
		}
		if _, present := body["workload_id"]; present {
			t.Errorf("body unexpectedly has workload_id: %#v", body)
		}
	})

	t.Run("service_name_only", func(t *testing.T) {
		t.Parallel()
		req, err := ResolveRoute("trace_deployment_chain", map[string]any{"service_name": "orders"})
		if err != nil {
			t.Fatalf("ResolveRoute(service_name) error = %v", err)
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("Body = %T, want map[string]any", req.Body)
		}
		if body["service_name"] != "orders" {
			t.Errorf("body[service_name] = %#v, want orders", body["service_name"])
		}
		if _, present := body["workload_id"]; present {
			t.Errorf("body unexpectedly has workload_id: %#v", body)
		}
		if _, present := body["service_id"]; present {
			t.Errorf("body unexpectedly has service_id: %#v", body)
		}
	})

	t.Run("missing_selectors_refused", func(t *testing.T) {
		t.Parallel()
		for _, args := range []map[string]any{
			{},
			{"service_name": "   ", "workload_id": "", "service_id": "  "},
		} {
			_, err := ResolveRoute("trace_deployment_chain", args)
			if err == nil {
				t.Fatalf("ResolveRoute(%#v) error = nil, want *routecontract.MissingSelectorError", args)
			}
			var missing *routecontract.MissingSelectorError
			if !errors.As(err, &missing) {
				t.Fatalf("ResolveRoute(%#v) error = %T (%v), want *routecontract.MissingSelectorError", args, err, err)
			}
			wantFields := []string{"service_name", "workload_id", "service_id"}
			if !reflect.DeepEqual(missing.Fields, wantFields) {
				t.Errorf("missing.Fields = %v, want %v", missing.Fields, wantFields)
			}
		}
	})
}

func TestTraceResourceToCodeResolveRouteMaxDepth(t *testing.T) {
	t.Parallel()

	req, err := ResolveRoute("trace_resource_to_code", map[string]any{"start": "res-1"})
	if err != nil {
		t.Fatalf("ResolveRoute(omitted max_depth) error = %v", err)
	}
	body, ok := req.Body.(map[string]any)
	if !ok {
		t.Fatalf("Body = %T, want map[string]any", req.Body)
	}
	if body["max_depth"] != 3 {
		t.Errorf("omitted max_depth = %#v, want 3", body["max_depth"])
	}

	reqExplicit, err := ResolveRoute("trace_resource_to_code", map[string]any{"start": "res-1", "max_depth": 6})
	if err != nil {
		t.Fatalf("ResolveRoute(explicit max_depth) error = %v", err)
	}
	bodyExplicit, ok := reqExplicit.Body.(map[string]any)
	if !ok {
		t.Fatalf("Body = %T, want map[string]any", reqExplicit.Body)
	}
	if bodyExplicit["max_depth"] != 6 {
		t.Errorf("explicit max_depth = %#v, want 6", bodyExplicit["max_depth"])
	}
}
