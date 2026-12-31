// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package impacttools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestRouteMatchesSeed re-resolves every sweep case this family claims and
// requires the identical request the source answers. Cases the family does
// not handle belong to another family and are skipped here. The sweep table
// is the verbatim source catalog_sweep_args.json at the seeded commit; the
// expectations are the source answers.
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
			got := map[string]any{"label": c.Label, "arguments": c.Arguments}
			got["method"] = route.Method
			got["path"] = route.Path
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
	if claimed == 0 {
		t.Errorf("family claims no sweep case; the family moved or the table changed")
	}
}

// wireEqual compares two rows by their JSON wire form.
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

func TestRouteOwnsInvestigateHostBlastRadius(t *testing.T) {
	t.Parallel()

	req, handled := Route("investigate_host_blast_radius", routecontract.Arguments{
		"uid":          "host-uid-1",
		"arn":          "arn:aws:ec2:us-east-1:111:instance/i-1",
		"instance_id":  "i-1",
		"hostname":     "edge-1",
		"limit":        float64(7),
		"unused_decoy": "ignored",
	})
	if !handled {
		t.Fatal("Route(investigate_host_blast_radius) handled = false, want true")
	}
	want := routecontract.Request{
		Method: "POST",
		Path:   "/api/v0/impact/host-blast-radius",
		Body: map[string]any{
			"uid":         "host-uid-1",
			"arn":         "arn:aws:ec2:us-east-1:111:instance/i-1",
			"instance_id": "i-1",
			"hostname":    "edge-1",
			"limit":       7,
		},
	}
	if !reflect.DeepEqual(req, want) {
		t.Fatalf("Route(investigate_host_blast_radius) = %#v, want %#v", req, want)
	}

	emptyReq, handled := Route("investigate_host_blast_radius", nil)
	if !handled {
		t.Fatal("Route(investigate_host_blast_radius, nil) handled = false")
	}
	if !reflect.DeepEqual(emptyReq.Body, map[string]any{}) {
		t.Fatalf("Route(investigate_host_blast_radius, nil).Body = %#v, want empty map", emptyReq.Body)
	}

	for _, tc := range []struct {
		name      string
		limit     any
		wantLimit any
	}{
		{name: "int", limit: int(5), wantLimit: int(5)},
		{name: "int64", limit: int64(8), wantLimit: int(8)},
		{name: "fractional float64", limit: float64(12.5), wantLimit: float64(12.5)},
		{name: "string", limit: "bad", wantLimit: "bad"},
	} {
		r, ok := Route("investigate_host_blast_radius", routecontract.Arguments{"instance_id": "i-1", "limit": tc.limit})
		if !ok {
			t.Fatalf("%s: Route handled = false", tc.name)
		}
		body, ok := r.Body.(map[string]any)
		if !ok {
			t.Fatalf("%s: Body = %T, want map[string]any", tc.name, r.Body)
		}
		if !reflect.DeepEqual(body["limit"], tc.wantLimit) {
			t.Errorf("%s: body[limit] = %#v (%T), want %#v (%T)", tc.name, body["limit"], body["limit"], tc.wantLimit, tc.wantLimit)
		}
	}
}

func TestTraceDeploymentChainSelectors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     routecontract.Arguments
		wantBody map[string]any
		omitted  []string
	}{
		{
			name: "workload_id_only",
			args: routecontract.Arguments{"workload_id": "workload:payments-api"},
			wantBody: map[string]any{
				"workload_id":                  "workload:payments-api",
				"direct_only":                  true,
				"max_depth":                    0,
				"include_related_module_usage": false,
				"evidence_detail":              "handles",
			},
			omitted: []string{"service_name", "service_id"},
		},
		{
			name: "service_id_only",
			args: routecontract.Arguments{"service_id": "service:payments-api"},
			wantBody: map[string]any{
				"service_id":                   "service:payments-api",
				"direct_only":                  true,
				"max_depth":                    0,
				"include_related_module_usage": false,
				"evidence_detail":              "handles",
			},
			omitted: []string{"service_name", "workload_id"},
		},
		{
			name: "service_name_only",
			args: routecontract.Arguments{"service_name": "payments-api"},
			wantBody: map[string]any{
				"service_name":                 "payments-api",
				"direct_only":                  true,
				"max_depth":                    0,
				"include_related_module_usage": false,
				"evidence_detail":              "handles",
			},
			omitted: []string{"workload_id", "service_id"},
		},
		{
			name: "whitespace_selectors_omitted",
			args: routecontract.Arguments{
				"service_name": "   ",
				"workload_id":  "workload:payments-api",
				"service_id":   "",
			},
			wantBody: map[string]any{
				"workload_id":                  "workload:payments-api",
				"direct_only":                  true,
				"max_depth":                    0,
				"include_related_module_usage": false,
				"evidence_detail":              "handles",
			},
			omitted: []string{"service_name", "service_id"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req, handled := Route("trace_deployment_chain", tc.args)
			if !handled {
				t.Fatal("Route(trace_deployment_chain) handled = false, want true")
			}
			if req.Method != "POST" || req.Path != "/api/v0/impact/trace-deployment-chain" {
				t.Fatalf("Route = %s %s, want POST /api/v0/impact/trace-deployment-chain", req.Method, req.Path)
			}
			body, ok := req.Body.(map[string]any)
			if !ok {
				t.Fatalf("Body = %T, want map[string]any", req.Body)
			}
			if !reflect.DeepEqual(body, tc.wantBody) {
				t.Errorf("body = %#v, want %#v", body, tc.wantBody)
			}
			for _, key := range tc.omitted {
				if _, present := body[key]; present {
					t.Errorf("body unexpectedly contains %q: %#v", key, body)
				}
			}
		})
	}
}

func TestTraceResourceToCodeDefaultMaxDepth(t *testing.T) {
	t.Parallel()

	t.Run("omitted_defaults_to_3", func(t *testing.T) {
		t.Parallel()
		req, handled := Route("trace_resource_to_code", routecontract.Arguments{"start": "arn:aws:s3:::bucket"})
		if !handled {
			t.Fatal("Route(trace_resource_to_code) handled = false, want true")
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("Body = %T, want map[string]any", req.Body)
		}
		if body["max_depth"] != 3 {
			t.Errorf("body[max_depth] = %#v, want 3", body["max_depth"])
		}
	})

	t.Run("explicit_max_depth_preserved", func(t *testing.T) {
		t.Parallel()
		req, handled := Route("trace_resource_to_code", routecontract.Arguments{
			"start":     "arn:aws:s3:::bucket",
			"max_depth": float64(6),
		})
		if !handled {
			t.Fatal("Route(trace_resource_to_code) handled = false, want true")
		}
		body, ok := req.Body.(map[string]any)
		if !ok {
			t.Fatalf("Body = %T, want map[string]any", req.Body)
		}
		if body["max_depth"] != 6 {
			t.Errorf("body[max_depth] = %#v, want 6", body["max_depth"])
		}
	})
}

func TestFindChangeSurfaceTargetType(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		args           routecontract.Arguments
		wantBody       map[string]any
		wantOmitTarget bool
	}{
		{
			name: "target_type_forwarded_repository",
			args: routecontract.Arguments{
				"target":      "payments",
				"target_type": "repository",
				"environment": "production",
				"limit":       float64(20),
			},
			wantBody: map[string]any{
				"target":      "payments",
				"target_type": "repository",
				"environment": "production",
				"limit":       20,
			},
		},
		{
			name: "target_type_trimmed",
			args: routecontract.Arguments{
				"target":      "payments",
				"target_type": "  repository  ",
			},
			wantBody: map[string]any{
				"target":      "payments",
				"target_type": "repository",
				"environment": "",
				"limit":       50,
			},
		},
		{
			name: "target_type_omitted_preserves_existing_body",
			args: routecontract.Arguments{
				"target": "payments",
			},
			wantBody: map[string]any{
				"target":      "payments",
				"environment": "",
				"limit":       50,
			},
			wantOmitTarget: true,
		},
		{
			name: "target_type_whitespace_omitted",
			args: routecontract.Arguments{
				"target":      "payments",
				"target_type": "   ",
			},
			wantBody: map[string]any{
				"target":      "payments",
				"environment": "",
				"limit":       50,
			},
			wantOmitTarget: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req, handled := Route("find_change_surface", tc.args)
			if !handled {
				t.Fatal("Route(find_change_surface) handled = false, want true")
			}
			if req.Method != "POST" || req.Path != "/api/v0/impact/change-surface" {
				t.Fatalf("Route = %s %s, want POST /api/v0/impact/change-surface", req.Method, req.Path)
			}
			body, ok := req.Body.(map[string]any)
			if !ok {
				t.Fatalf("Body = %T, want map[string]any", req.Body)
			}
			if !reflect.DeepEqual(body, tc.wantBody) {
				t.Errorf("body = %#v, want %#v", body, tc.wantBody)
			}
			if tc.wantOmitTarget {
				if _, present := body["target_type"]; present {
					t.Errorf("body unexpectedly contains target_type: %#v", body)
				}
			}
		})
	}
}
