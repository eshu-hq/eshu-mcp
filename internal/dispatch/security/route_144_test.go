// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestSecurityGroupRules144Route mirrors core TestRouteOwnsListSecurityGroupRules
// at 2d6bff996b (eshu#13061) and pins the exact sgRulesKeys allowlist.
func TestSecurityGroupRules144Route(t *testing.T) {
	t.Parallel()

	req, ok := Route(SecurityGroupRulesListToolName, routecontract.Arguments{
		"account_id": "111122223333", "direction": "ingress", "port": float64(22),
		"public_only": true, "limit": float64(50), "undeclared": "drop-me",
	})
	if !ok {
		t.Fatalf("Route(%s) handled = false, want true", SecurityGroupRulesListToolName)
	}
	if req.Method != "GET" || req.Path != "/api/v0/cloud/security-groups/rules" {
		t.Fatalf("req = %s %s, want GET /api/v0/cloud/security-groups/rules", req.Method, req.Path)
	}
	want := map[string]string{
		"account_id": "111122223333", "direction": "ingress", "port": "22", "public_only": "true", "limit": "50",
	}
	if !reflect.DeepEqual(req.Query, want) {
		t.Fatalf("Query = %#v, want %#v", req.Query, want)
	}

	wantKeys := []string{
		"account_id", "region", "vpc_id", "security_group_id", "security_group_name",
		"direction", "protocol", "port", "peer_kind", "public_only", "is_public",
		"exposure_class", "cidr_scope", "limit", "cursor",
	}
	if !reflect.DeepEqual(SecurityGroupRulesListFilterKeys, wantKeys) {
		t.Fatalf("SecurityGroupRulesListFilterKeys = %v, want core sgRulesKeys %v", SecurityGroupRulesListFilterKeys, wantKeys)
	}
}
