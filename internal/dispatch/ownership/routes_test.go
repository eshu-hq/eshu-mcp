// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package ownershiptools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteMapsResolveResourceOwners(t *testing.T) {
	t.Parallel()

	req, handled := Route("resolve_resource_owners", routecontract.Arguments{
		"resources": []any{
			"arn:aws:ecr:us-east-1:123456789012:repository/orders-api",
			"acme/payments",
		},
	})
	if !handled {
		t.Fatal("Route(resolve_resource_owners) handled = false, want true")
	}
	if req.Method != "POST" {
		t.Fatalf("Method = %q, want POST", req.Method)
	}
	if req.Path != "/api/v0/ownership/resolve" {
		t.Fatalf("Path = %q, want /api/v0/ownership/resolve", req.Path)
	}
	if req.Query != nil {
		t.Fatalf("Query = %#v, want nil", req.Query)
	}
	body, ok := req.Body.(map[string]any)
	if !ok {
		t.Fatalf("Body type = %T, want map[string]any", req.Body)
	}
	wantResources := []any{
		"arn:aws:ecr:us-east-1:123456789012:repository/orders-api",
		"acme/payments",
	}
	if !reflect.DeepEqual(body["resources"], wantResources) {
		t.Fatalf("Body[resources] = %#v, want %#v", body["resources"], wantResources)
	}

	emptyReq, handled := Route("resolve_resource_owners", routecontract.Arguments{})
	if !handled {
		t.Fatal("Route(resolve_resource_owners) with empty args handled = false, want true")
	}
	emptyBody, ok := emptyReq.Body.(map[string]any)
	if !ok {
		t.Fatalf("empty Body type = %T, want map[string]any", emptyReq.Body)
	}
	if !reflect.DeepEqual(emptyBody["resources"], []any{}) {
		t.Fatalf("empty Body[resources] = %#v, want empty []any", emptyBody["resources"])
	}

	if _, handled := Route("list_codeowners_ownership", routecontract.Arguments{}); handled {
		t.Fatal("Route(list_codeowners_ownership) handled = true, want false")
	}
}
