// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package terraformtools

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRouteMatchesSeed(t *testing.T) {
	t.Parallel()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed")
	}
	testdata := filepath.Join(filepath.Dir(thisFile), "../testdata")

	argsRaw, err := os.ReadFile(filepath.Join(testdata, "sweep_args.json"))
	if err != nil {
		t.Fatalf("read sweep_args.json: %v", err)
	}
	var argsTable struct {
		Tools map[string][]struct {
			Label     string         `json:"label"`
			Arguments map[string]any `json:"arguments"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(argsRaw, &argsTable); err != nil {
		t.Fatalf("parse sweep_args.json: %v", err)
	}

	expectRaw, err := os.ReadFile(filepath.Join(testdata, "sweep_resolutions.json"))
	if err != nil {
		t.Fatalf("read sweep_resolutions.json: %v", err)
	}
	var expected map[string][]map[string]any
	if err := json.Unmarshal(expectRaw, &expected); err != nil {
		t.Fatalf("parse sweep_resolutions.json: %v", err)
	}

	claimed := 0
	for name, cases := range argsTable.Tools {
		want := expected[name]
		if len(want) != len(cases) {
			t.Fatalf("tool %q: %d seeded rows for %d sweep cases", name, len(want), len(cases))
		}
		for i, c := range cases {
			route, handled := Route(name, routecontract.Arguments(c.Arguments))
			if !handled {
				continue
			}
			claimed++
			got := map[string]any{
				"label":     c.Label,
				"arguments": c.Arguments,
				"method":    route.Method,
				"path":      route.Path,
			}
			if route.Query != nil {
				got["query"] = route.Query
			}
			if route.Body != nil {
				got["body"] = route.Body
			} else {
				got["body"] = nil
			}
			if !wireEqual(got, want[i]) {
				gotJSON, gotErr := json.Marshal(got)
				wantJSON, wantErr := json.Marshal(want[i])
				if gotErr != nil || wantErr != nil {
					t.Errorf("tool %q case %q: remarshal failed: %v %v", name, c.Label, gotErr, wantErr)
				} else {
					t.Errorf("tool %q case %q:\n got: %s\nwant: %s", name, c.Label, gotJSON, wantJSON)
				}
			}
		}
	}
	if claimed != 2 {
		t.Errorf("family claimed %d sweep cases, want 2", claimed)
	}
}

func TestRouteProvidersAndModules(t *testing.T) {
	t.Parallel()

	req, ok := Route(ProvidersToolName, routecontract.Arguments{
		"provider_source": "hashicorp/aws",
		"major_below":     5,
		"limit":           25,
	})
	if !ok {
		t.Fatal("Route(list_terraform_providers) handled = false, want true")
	}
	if req.Method != "GET" || req.Path != "/api/v0/terraform/providers" {
		t.Fatalf("providers route = %+v", req)
	}
	if req.Query["provider_source"] != "hashicorp/aws" || req.Query["major_below"] != "5" || req.Query["limit"] != "25" {
		t.Fatalf("providers query = %+v", req.Query)
	}

	modReq, ok := Route(ModulesToolName, routecontract.Arguments{
		"source":      "terraform-aws-modules/vpc/aws",
		"source_kind": "registry",
		"group_by":    "source",
	})
	if !ok {
		t.Fatal("Route(list_terraform_modules) handled = false, want true")
	}
	if modReq.Method != "GET" || modReq.Path != "/api/v0/terraform/modules" {
		t.Fatalf("modules route = %+v", modReq)
	}
	if modReq.Query["source"] != "terraform-aws-modules/vpc/aws" || modReq.Query["source_kind"] != "registry" || modReq.Query["group_by"] != "source" {
		t.Fatalf("modules query = %+v", modReq.Query)
	}

	if _, ok := Route("list_terraform_provider", routecontract.Arguments{}); ok {
		t.Fatal("unexpected route match for non-member tool name")
	}
}

func TestRouteForwardsWrongTypedAndNonIntegralArgsVerbatim(t *testing.T) {
	t.Parallel()

	req, ok := Route(ProvidersToolName, routecontract.Arguments{
		"provider_source": 123,
		"source_kind":     true,
		"major_below":     5.5,
		"limit":           "not-an-int",
		"group_by":        int64(42),
		"version_below":   math.NaN(),
		"repo_id":         float32(1.25),
		"cursor":          "   ",
	})
	if !ok {
		t.Fatal("Route(list_terraform_providers) handled = false, want true")
	}
	wantProviders := map[string]string{
		"provider_source": "123",
		"source_kind":     "true",
		"major_below":     "5.5",
		"limit":           "not-an-int",
		"group_by":        "42",
		"version_below":   "NaN",
		"repo_id":         "1.25",
	}
	if !reflect.DeepEqual(req.Query, wantProviders) {
		t.Fatalf("providers wrong-typed query = %+v, want %+v", req.Query, wantProviders)
	}

	modReq, ok := Route(ModulesToolName, routecontract.Arguments{
		"source_kind": 99,
		"limit":       2.5,
		"group_by":    false,
		"source":      nil,
	})
	if !ok {
		t.Fatal("Route(list_terraform_modules) handled = false, want true")
	}
	wantModules := map[string]string{
		"source_kind": "99",
		"limit":       "2.5",
		"group_by":    "false",
	}
	if !reflect.DeepEqual(modReq.Query, wantModules) {
		t.Fatalf("modules wrong-typed query = %+v, want %+v", modReq.Query, wantModules)
	}
}

func wireEqual(got, want map[string]any) bool {
	gotJSON, err := json.Marshal(got)
	if err != nil {
		return false
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		return false
	}
	var gotNorm, wantNorm any
	if err := json.Unmarshal(gotJSON, &gotNorm); err != nil {
		return false
	}
	if err := json.Unmarshal(wantJSON, &wantNorm); err != nil {
		return false
	}
	return reflect.DeepEqual(gotNorm, wantNorm)
}
