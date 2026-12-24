// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestKnowledgeVault12264RoutingAndFilterParity(t *testing.T) {
	t.Parallel()

	searchRoute, err := ResolveRoute("search_documentation", map[string]any{
		"q":              "failover",
		"source_system":  "confluence",
		"space_key":      "OPS",
		"document_class": "runbook",
		"fact_kind":      "section",
		"limit":          float64(20),
	})
	if err != nil || searchRoute.Method != "GET" || searchRoute.Path != "/api/v0/documentation/search" {
		t.Fatalf("search_documentation = (%#v, %v)", searchRoute, err)
	}
	for k, want := range map[string]string{
		"q":              "failover",
		"source_system":  "confluence",
		"space_key":      "OPS",
		"document_class": "runbook",
		"fact_kind":      "section",
		"limit":          "20",
	} {
		if got := searchRoute.Query[k]; got != want {
			t.Errorf("search_documentation query[%q] = %q, want %q", k, got, want)
		}
	}

	for _, toolName := range []string{"list_documentation_facts", "list_documentation_findings"} {
		r, err := ResolveRoute(toolName, map[string]any{
			"source_system":  "confluence",
			"space_key":      "OPS",
			"document_class": "runbook",
			"limit":          float64(15),
		})
		if err != nil {
			t.Fatalf("ResolveRoute(%s) error = %v", toolName, err)
		}
		for k, want := range map[string]string{
			"source_system":  "confluence",
			"space_key":      "OPS",
			"document_class": "runbook",
			"limit":          "15",
		} {
			if got := r.Query[k]; got != want {
				t.Errorf("%s query[%q] = %q, want %q", toolName, k, got, want)
			}
		}
	}

	wiList, err := ResolveRoute("list_work_items", map[string]any{
		"scope_id":             "scope:jira:1",
		"provider":             "jira",
		"project_key":          "PLAT",
		"status":               "In Progress",
		"issue_type":           "Story",
		"priority":             "High",
		"epic_key":             "PLAT-1",
		"sprint_name":          "Sprint 42",
		"sprint_state":         "active",
		"label":                "vault",
		"component":            "auth",
		"linked_repository_id": "repository:r_1",
		"q":                    "rotation",
		"cursor":               "cur-1",
		"limit":                float64(25),
	})
	if err != nil || wiList.Method != "GET" || wiList.Path != "/api/v0/work-items" {
		t.Fatalf("list_work_items = (%#v, %v)", wiList, err)
	}
	wantWIList := map[string]string{
		"scope_id":             "scope:jira:1",
		"provider":             "jira",
		"project_key":          "PLAT",
		"status":               "In Progress",
		"issue_type":           "Story",
		"priority":             "High",
		"epic_key":             "PLAT-1",
		"sprint_name":          "Sprint 42",
		"sprint_state":         "active",
		"label":                "vault",
		"component":            "auth",
		"linked_repository_id": "repository:r_1",
		"q":                    "rotation",
		"cursor":               "cur-1",
		"limit":                "25",
	}
	if !reflect.DeepEqual(wiList.Query, wantWIList) {
		t.Errorf("list_work_items query = %#v, want %#v", wiList.Query, wantWIList)
	}

	wiDetail, err := ResolveRoute("get_work_item_detail", map[string]any{
		"work_item_key": "PLAT-42",
		"scope_id":      "scope:jira:1",
		"provider":      "jira",
	})
	if err != nil || wiDetail.Method != "GET" || wiDetail.Path != "/api/v0/work-items/PLAT-42" {
		t.Fatalf("get_work_item_detail = (%#v, %v)", wiDetail, err)
	}
	if !reflect.DeepEqual(wiDetail.Query, map[string]string{"scope_id": "scope:jira:1", "provider": "jira"}) {
		t.Errorf("get_work_item_detail query = %#v", wiDetail.Query)
	}

	wiEscaped, err := ResolveRoute("get_work_item_detail", map[string]any{
		"work_item_key": " PLAT/42 ",
	})
	if err != nil || wiEscaped.Path != "/api/v0/work-items/PLAT%2F42" {
		t.Fatalf("get_work_item_detail escaped = (%#v, %v)", wiEscaped, err)
	}

	vaultRoute, err := ResolveRoute("list_vault_inventory", map[string]any{
		"scope_id":         "scope:vault:1",
		"vault_cluster_id": "vault-prod",
		"entity_kind":      "auth_role",
		"role_name":        "payments-api",
		"limit":            float64(10),
	})
	if err != nil || vaultRoute.Method != "GET" || vaultRoute.Path != "/api/v0/vault/inventory" {
		t.Fatalf("list_vault_inventory = (%#v, %v)", vaultRoute, err)
	}
	if vaultRoute.Query["role_name"] != "payments-api" || vaultRoute.Query["limit"] != "10" {
		t.Errorf("list_vault_inventory query = %#v", vaultRoute.Query)
	}

	invRoute, err := ResolveRoute("list_cloud_resource_inventory", map[string]any{
		"provider":      "gcp",
		"project_id":    "proj-1",
		"resource_type": "gcp_cloud_run_service",
		"region":        "us-central1",
		"q":             "payments",
	})
	if err != nil || invRoute.Query["resource_type"] != "gcp_cloud_run_service" || invRoute.Query["region"] != "us-central1" || invRoute.Query["q"] != "payments" {
		t.Fatalf("list_cloud_resource_inventory = (%#v, %v)", invRoute, err)
	}

	for _, toolName := range []string{"list_cloud_resources", "count_cloud_resources"} {
		r, err := ResolveRoute(toolName, map[string]any{
			"provider":        "gcp",
			"project_id":      "proj-1",
			"subscription_id": "sub-1",
		})
		if err != nil || r.Query["project_id"] != "proj-1" || r.Query["subscription_id"] != "sub-1" {
			t.Fatalf("%s = (%#v, %v)", toolName, r, err)
		}
	}
}

func TestKnowledgeVault12264EdgeCasesF11(t *testing.T) {
	t.Parallel()

	// Non-positive limit values must be forwarded verbatim so HTTP 400 rejects them.
	for _, toolName := range []string{
		"list_vault_inventory",
		"list_work_items",
		"search_documentation",
		"list_documentation_facts",
		"list_documentation_findings",
	} {
		for _, tc := range []struct {
			limit float64
			want  string
		}{
			{0, "0"},
			{-5, "-5"},
		} {
			r, err := ResolveRoute(toolName, map[string]any{"limit": tc.limit})
			if err != nil {
				t.Fatalf("ResolveRoute(%s, limit=%v) error = %v", toolName, tc.limit, err)
			}
			if got := r.Query["limit"]; got != tc.want {
				t.Errorf("%s query[limit] = %q, want %q", toolName, got, tc.want)
			}
		}
	}

	// Blank or reserved "evidence" work_item_key fails closed with a structured MissingSelectorError.
	const wantMsg = `work_item_key is required and cannot be reserved route "evidence"`
	for _, badKey := range []string{"", "   ", "evidence", "EVIDENCE", " Evidence "} {
		_, err := ResolveRoute("get_work_item_detail", map[string]any{"work_item_key": badKey})
		if err == nil {
			t.Fatalf("get_work_item_detail(work_item_key=%q) succeeded, want validation error", badKey)
		}
		var selErr *routecontract.MissingSelectorError
		if !errors.As(err, &selErr) {
			t.Fatalf("get_work_item_detail(work_item_key=%q) error type = %T, want *routecontract.MissingSelectorError", badKey, err)
		}
		if selErr.Tool != "get_work_item_detail" || !reflect.DeepEqual(selErr.Fields, []string{"work_item_key"}) || selErr.Error() != wantMsg {
			t.Errorf("get_work_item_detail(work_item_key=%q) selErr = %#v, want tool=get_work_item_detail fields=[work_item_key] msg=%q", badKey, selErr, wantMsg)
		}
		res := ToolErrorResultForCall(resultshape.Dual, "get_work_item_detail", err, nil, DefaultOptions().ResponseByteBudget)
		if !res.IsError {
			t.Errorf("ToolErrorResultForCall(work_item_key=%q) IsError = false", badKey)
		}
		raw, marshalErr := json.Marshal(res.StructuredContent)
		if marshalErr != nil {
			t.Fatalf("marshal structured error: %v", marshalErr)
		}
		var env struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if unmarshalErr := json.Unmarshal(raw, &env); unmarshalErr != nil {
			t.Fatalf("unmarshal structured error: %v", unmarshalErr)
		}
		if env.Error.Code != "mcp_router_invalid_arguments" || env.Error.Message != wantMsg {
			t.Errorf("structured error for %q = %+v, want mcp_router_invalid_arguments / %q", badKey, env.Error, wantMsg)
		}
	}
}

func TestKnowledgeVault12264Summaries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool string
		data map[string]any
		want string
	}{
		{
			tool: "list_vault_inventory",
			data: map[string]any{
				"count":     2,
				"truncated": true,
				"items": []any{
					map[string]any{"entity_key": "auth_role:auth/kubernetes:payments-api"},
				},
			},
			want: "Returned 2 Vault inventory object(s) (first: auth_role:auth/kubernetes:payments-api); truncated.",
		},
		{
			tool: "list_work_items",
			data: map[string]any{
				"count": 1,
				"items": []any{
					map[string]any{"work_item_key": "PLAT-42"},
				},
			},
			want: "Returned 1 work item(s) (first: PLAT-42).",
		},
		{
			tool: "get_work_item_detail",
			data: map[string]any{
				"work_item": map[string]any{
					"work_item_key":         "PLAT-42",
					"issue_type":            "Story",
					"status":                "In Progress",
					"summary":               "Rotate Vault auth role",
					"linked_repository_ids": []any{"repository:r_1", "repository:r_2"},
					"subtask_keys":          []any{"PLAT-43"},
				},
			},
			want: "Work item PLAT-42 (Story) [In Progress]: Rotate Vault auth role (2 linked repo(s), 1 subtask(s)).",
		},
		{
			tool: "get_work_item_detail",
			data: map[string]any{
				"work_item": map[string]any{
					"work_item_key":         "PLAT-50",
					"issue_type":            "Epic",
					"status":                "Open",
					"summary":               "Migrate auth mounts",
					"linked_repository_ids": []any{},
					"subtask_keys":          []any{"PLAT-51", "PLAT-52"},
				},
			},
			want: "Work item PLAT-50 (Epic) [Open]: Migrate auth mounts (0 linked repo(s), 2 subtask(s)).",
		},
		{
			tool: "search_documentation",
			data: map[string]any{
				"count": 3,
				"results": []any{
					map[string]any{"title": "Payments Failover Runbook"},
				},
			},
			want: "Returned 3 documentation result(s) (first: Payments Failover Runbook).",
		},
		{
			tool: "search_documentation",
			data: map[string]any{
				"truncated": true,
				"results": []any{
					map[string]any{"title": "", "heading_text": "Failover Checklist"},
				},
			},
			want: "Returned 1 documentation result(s) (first: Failover Checklist); truncated.",
		},
	}

	for _, tc := range cases {
		env := &ResponseEnvelope{Data: tc.data}
		if got := summarizeToolText(tc.tool, env); got != tc.want {
			t.Errorf("summarizeToolText(%s) = %q, want %q", tc.tool, got, tc.want)
		}
	}
}
