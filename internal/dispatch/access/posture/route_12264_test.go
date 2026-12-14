// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package secretsiamtools

import (
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteVaultInventoryAndVaultFilters(t *testing.T) {
	t.Parallel()

	invReq, handled := Route("list_vault_inventory", routecontract.Arguments{
		"scope_id":         "scope:vault:1",
		"vault_cluster_id": "vault-prod",
		"namespace":        "admin/payments",
		"entity_kind":      "acl_policy",
		"mount_path":       "secret/",
		"role_name":        "payments-api",
		"policy_name":      "payments-read",
		"kv_path":          "payments/db",
		"capability":       "read",
		"cursor":           "tok-1",
		"limit":            float64(25),
	})
	if !handled || invReq.Method != "GET" || invReq.Path != "/api/v0/vault/inventory" {
		t.Fatalf("Route(list_vault_inventory) = (%#v, %v)", invReq, handled)
	}
	wantInv := map[string]string{
		"scope_id":         "scope:vault:1",
		"vault_cluster_id": "vault-prod",
		"namespace":        "admin/payments",
		"entity_kind":      "acl_policy",
		"mount_path":       "secret/",
		"role_name":        "payments-api",
		"policy_name":      "payments-read",
		"kv_path":          "payments/db",
		"capability":       "read",
		"cursor":           "tok-1",
		"limit":            "25",
	}
	if !reflect.DeepEqual(invReq.Query, wantInv) {
		t.Fatalf("list_vault_inventory query = %#v, want %#v", invReq.Query, wantInv)
	}

	// Default and non-positive limits are forwarded verbatim for HTTP 400 validation.
	for _, tc := range []struct {
		name string
		args routecontract.Arguments
		want string
	}{
		{"default", routecontract.Arguments{}, "50"},
		{"zero", routecontract.Arguments{"limit": float64(0)}, "0"},
		{"negative", routecontract.Arguments{"limit": float64(-5)}, "-5"},
	} {
		req, ok := Route("list_vault_inventory", tc.args)
		if !ok {
			t.Fatalf("Route(list_vault_inventory, %s) handled = false", tc.name)
		}
		if got := req.Query["limit"]; got != tc.want {
			t.Errorf("list_vault_inventory(%s) limit = %q, want %q", tc.name, got, tc.want)
		}
	}

	vaultArgs := routecontract.Arguments{
		"scope_id":     "scope:1",
		"vault_role":   "payments-api",
		"vault_mount":  "secret/",
		"vault_policy": "payments-read",
		"kv_path":      "payments/db",
		"capability":   "read",
		"limit":        float64(10),
	}
	for _, toolName := range []string{"list_secrets_iam_identity_trust_chains", "list_secrets_iam_secret_access_paths"} {
		req, ok := Route(toolName, vaultArgs)
		if !ok {
			t.Fatalf("Route(%s) handled = false", toolName)
		}
		for _, key := range []string{"vault_role", "vault_mount", "vault_policy", "kv_path", "capability"} {
			if req.Query[key] == "" {
				t.Fatalf("%s missing forwarded Vault filter %q: %#v", toolName, key, req.Query)
			}
		}

		// Empty/absent Vault filters stay omitted so existing default queries do not drift.
		baseReq, ok := Route(toolName, routecontract.Arguments{"scope_id": "scope:1"})
		if !ok {
			t.Fatalf("Route(%s, base) handled = false", toolName)
		}
		for _, key := range []string{"vault_role", "vault_mount", "vault_policy", "kv_path", "capability"} {
			if _, present := baseReq.Query[key]; present {
				t.Errorf("%s unexpectedly emitted empty Vault filter %q: %#v", toolName, key, baseReq.Query)
			}
		}
	}
}
