// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	securitytools "github.com/eshu-hq/eshu-mcp/internal/dispatch/security"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

// TestToxicCombinationsRouteResolution pins route resolution for
// list_toxic_exposure_combinations (eshu-hq/eshu#12306 / #12396): GET to
// /api/v0/security/toxic-combinations forwarding present non-nil filter values
// verbatim, skipping nil values, and dropping undeclared keys.
func TestToxicCombinationsRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      map[string]any
		wantQuery map[string]string
	}{
		{
			name:      "empty arguments yields empty query",
			args:      map[string]any{},
			wantQuery: map[string]string{},
		},
		{
			name: "all filters forwarded verbatim and undeclared ignored",
			args: map[string]any{
				"account":       "111122223333",
				"environment":   "prod",
				"min_factors":   float64(3),
				"severity":      "critical",
				"limit":         float64(50),
				"offset":        float64(10),
				"unknown_extra": "must-not-forward",
			},
			wantQuery: map[string]string{
				"account":     "111122223333",
				"environment": "prod",
				"min_factors": "3",
				"severity":    "critical",
				"limit":       "50",
				"offset":      "10",
			},
		},
		{
			name: "nil skipped and wrong-typed forwarded verbatim",
			args: map[string]any{
				"severity":    nil,
				"min_factors": "not-an-int",
				"limit":       12.5,
				"offset":      true,
			},
			wantQuery: map[string]string{
				"min_factors": "not-an-int",
				"limit":       "12.5",
				"offset":      "true",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute("list_toxic_exposure_combinations", tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(list_toxic_exposure_combinations) error = %v, want nil", err)
			}
			if route.Method != "GET" {
				t.Errorf("Method = %q, want GET", route.Method)
			}
			if route.Path != "/api/v0/security/toxic-combinations" {
				t.Errorf("Path = %q, want /api/v0/security/toxic-combinations", route.Path)
			}
			if route.Body != nil {
				t.Errorf("Body = %#v, want nil", route.Body)
			}
			if !reflect.DeepEqual(route.Query, tc.wantQuery) {
				t.Errorf("Query = %#v, want %#v", route.Query, tc.wantQuery)
			}
		})
	}
}

// TestHostBlastRadiusRouteResolution pins route resolution for
// investigate_host_blast_radius (eshu-hq/eshu#12306 / #12396): POST to
// /api/v0/impact/host-blast-radius forwarding only present non-nil fields
// (uid, arn, instance_id, hostname, limit) and dropping undeclared keys.
func TestHostBlastRadiusRouteResolution(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     map[string]any
		wantBody map[string]any
	}{
		{
			name:     "empty arguments yields empty body",
			args:     map[string]any{},
			wantBody: map[string]any{},
		},
		{
			name: "all fields forwarded with integral float64 limit coerced to int",
			args: map[string]any{
				"uid":          "host-uid-1",
				"arn":          "arn:aws:ec2:us-east-1:111:instance/i-1",
				"instance_id":  "i-1",
				"hostname":     "edge-1",
				"limit":        float64(7),
				"unused_decoy": "ignored",
			},
			wantBody: map[string]any{
				"uid":         "host-uid-1",
				"arn":         "arn:aws:ec2:us-east-1:111:instance/i-1",
				"instance_id": "i-1",
				"hostname":    "edge-1",
				"limit":       7,
			},
		},
		{
			name: "nil skipped and wrong-typed values preserved verbatim",
			args: map[string]any{
				"uid":         nil,
				"instance_id": 42,
				"limit":       12.5,
			},
			wantBody: map[string]any{
				"instance_id": 42,
				"limit":       12.5,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute("investigate_host_blast_radius", tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(investigate_host_blast_radius) error = %v, want nil", err)
			}
			if route.Method != "POST" {
				t.Errorf("Method = %q, want POST", route.Method)
			}
			if route.Path != "/api/v0/impact/host-blast-radius" {
				t.Errorf("Path = %q, want /api/v0/impact/host-blast-radius", route.Path)
			}
			if len(route.Query) != 0 {
				t.Errorf("Query = %#v, want empty", route.Query)
			}
			body, ok := route.Body.(map[string]any)
			if !ok {
				t.Fatalf("Body = %T, want map[string]any", route.Body)
			}
			if !reflect.DeepEqual(body, tc.wantBody) {
				t.Errorf("Body = %#v, want %#v", body, tc.wantBody)
			}
		})
	}
}

// TestToxicCombinationsAndHostBlastRadiusDispatchToCore proves HTTP dispatch,
// credential forwarding, {data, truth, error} envelope pass-through (200/400),
// and 256 KiB over-budget replacement for both #12306 tools.
func TestToxicCombinationsAndHostBlastRadiusDispatchToCore(t *testing.T) {
	t.Parallel()

	t.Run("toxic_combinations_200", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 200,
			body:   `{"data":{"items":[{"finding_id":"tc-1","severity":"critical"}],"count":1,"limit":25,"offset":0,"truncated":false},"truth":{"level":"derived","freshness":{"state":"fresh"},"omissions":[{"section":"collector:ssm","detail":"omitted: optional SSM host telemetry absent for host","total":1}]},"error":null}`,
		}
		result, err := dispatchAgainstStub(t, stub, "list_toxic_exposure_combinations", map[string]any{
			"account":     "111122223333",
			"severity":    "critical",
			"min_factors": 3,
			"limit":       25,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(list_toxic_exposure_combinations) error = %v, want nil", err)
		}
		if result.IsError {
			t.Errorf("IsError = true, want false")
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/toxic-combinations" {
			t.Errorf("dispatched %s %s, want GET /api/v0/security/toxic-combinations", stub.seenMethod, stub.seenPath)
		}
		if stub.seenQuery != "account=111122223333&limit=25&min_factors=3&severity=critical" {
			t.Errorf("query = %q, want account=111122223333&limit=25&min_factors=3&severity=critical", stub.seenQuery)
		}
		if stub.seenAuth != "Bearer [REDACTED]" {
			t.Errorf("Authorization = %q, want caller credential verbatim", stub.seenAuth)
		}
		if result.Envelope == nil || result.Envelope.Truth == nil {
			t.Fatalf("Envelope/Truth missing: %+v", result.Envelope)
		}
		if len(result.Envelope.Truth.Omissions) != 1 || result.Envelope.Truth.Omissions[0].Section != "collector:ssm" {
			t.Errorf("Truth.Omissions = %+v, want collector:ssm omission preserved", result.Envelope.Truth.Omissions)
		}
		rendered := RenderToolResult("list_toxic_exposure_combinations", result)
		if rendered.IsError || rendered.StructuredContent == nil {
			t.Errorf("RenderToolResult = %+v, want non-error with structuredContent", rendered)
		}
	})

	t.Run("host_blast_radius_200", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 200,
			body:   `{"data":{"host":{"instance_id":"i-0123"},"ingress_edge":{},"host_posture_and_cves":{}},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`,
		}
		result, err := dispatchAgainstStub(t, stub, "investigate_host_blast_radius", map[string]any{
			"instance_id": "i-0123",
			"limit":       10,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch(investigate_host_blast_radius) error = %v, want nil", err)
		}
		if result.IsError {
			t.Errorf("IsError = true, want false")
		}
		if stub.seenMethod != "POST" || stub.seenPath != "/api/v0/impact/host-blast-radius" {
			t.Errorf("dispatched %s %s, want POST /api/v0/impact/host-blast-radius", stub.seenMethod, stub.seenPath)
		}
		if stub.seenCT != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", stub.seenCT)
		}
		var sent map[string]any
		if err := json.Unmarshal([]byte(stub.seenBody), &sent); err != nil {
			t.Fatalf("unmarshal sent body: %v (raw=%q)", err, stub.seenBody)
		}
		wantSent := map[string]any{"instance_id": "i-0123", "limit": float64(10)}
		if !reflect.DeepEqual(sent, wantSent) {
			t.Errorf("sent body = %#v, want %#v", sent, wantSent)
		}
		if result.Envelope == nil || result.Envelope.Truth == nil {
			t.Fatalf("Envelope/Truth missing: %+v", result.Envelope)
		}
	})

	t.Run("host_blast_radius_upstream_400", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 400,
			body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"provide at least one of uid, arn, instance_id, or hostname"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "investigate_host_blast_radius", map[string]any{}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch error = %v, want nil", err)
		}
		if !result.IsError || result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatalf("result = %+v, want error envelope", result)
		}
		if !strings.Contains(result.Envelope.Error.Message, "uid, arn, instance_id, or hostname") {
			t.Errorf("Envelope.Error.Message = %q, want upstream 400 message", result.Envelope.Error.Message)
		}
	})

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{tool: "list_toxic_exposure_combinations", args: map[string]any{"limit": 5}},
		{tool: "investigate_host_blast_radius", args: map[string]any{"instance_id": "i-0123"}},
	} {
		t.Run("over_budget_"+tc.tool, func(t *testing.T) {
			t.Parallel()

			big := `{"data":{"items":[{"id":"` + strings.Repeat("x", readcontract.DefaultResponseByteBudget+1) + `"}]},"truth":null,"error":null}`
			stub := &stubCore{status: 200, body: big}
			result, err := dispatchAgainstStub(t, stub, tc.tool, tc.args, "Bearer [REDACTED]", DefaultOptions())
			if result != nil || !errors.Is(err, readcontract.ErrOverBudget) {
				t.Fatalf("Dispatch(%s) = (%v, %v), want ErrOverBudget", tc.tool, result, err)
			}
			rendered := ToolErrorResultForCall("structured", tc.tool, err, nil, DefaultOptions().ResponseByteBudget)
			if !rendered.IsError {
				t.Fatalf("rendered IsError = false, want true")
			}
			env, ok := rendered.StructuredContent.(*ResponseEnvelope)
			if !ok || env == nil || env.Error == nil || env.Error.Code != errorCodeResponseOverBudget {
				t.Fatalf("rendered structuredContent = %#v, want %q", rendered.StructuredContent, errorCodeResponseOverBudget)
			}
		})
	}
}

// TestToxicAndHostBlastRouteForwardedKeysDeclaredInSchema binds the resolved
// GET query / POST body keys directly against each tool's served input schema
// so adding any undeclared forwarded key or omitting a schema property fails.
func TestToxicAndHostBlastRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool   string
		isPOST bool
	}{
		{tool: "list_toxic_exposure_combinations", isPOST: false},
		{tool: "investigate_host_blast_radius", isPOST: true},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()

			def, ok := registry.Definition(tc.tool)
			if !ok {
				t.Fatalf("registry.Definition(%s) missing", tc.tool)
			}
			schema, ok := def.InputSchema.(map[string]any)
			if !ok {
				t.Fatalf("InputSchema for %s is %T, want map[string]any", tc.tool, def.InputSchema)
			}
			props, ok := schema["properties"].(map[string]any)
			if !ok {
				t.Fatalf("InputSchema properties for %s is %T, want map[string]any", tc.tool, schema["properties"])
			}

			if _, declared := props["fields"]; !declared {
				t.Errorf("%s schema missing universal dispatch property \"fields\"", tc.tool)
			}
			args := make(map[string]any, len(props))
			for key := range props {
				if key == "fields" {
					continue
				}
				args[key] = "probe-" + key
			}
			if tc.tool == securitytools.ToolName {
				if len(securitytools.FilterKeys) != len(props)-1 {
					t.Errorf("securitytools.FilterKeys has %d keys, want %d (excluding dispatch-level fields)", len(securitytools.FilterKeys), len(props)-1)
				}
				for _, key := range securitytools.FilterKeys {
					if _, declared := props[key]; !declared {
						t.Errorf("%s FilterKeys declares undeclared key %q", tc.tool, key)
					}
				}
			}

			route, err := ResolveRoute(tc.tool, args)
			if err != nil {
				t.Fatalf("ResolveRoute(%s) error = %v, want nil", tc.tool, err)
			}
			if tc.isPOST {
				body, ok := route.Body.(map[string]any)
				if !ok {
					t.Fatalf("ResolveRoute(%s).Body = %T, want map[string]any", tc.tool, route.Body)
				}
				for bk := range body {
					if _, declared := props[bk]; !declared {
						t.Errorf("%s ResolveRoute emitted undeclared body key %q", tc.tool, bk)
					}
				}
				for pk := range props {
					if pk == "fields" {
						continue
					}
					if _, emitted := body[pk]; !emitted {
						t.Errorf("%s schema declares property %q that ResolveRoute did not emit", tc.tool, pk)
					}
				}
			} else {
				for qk := range route.Query {
					if _, declared := props[qk]; !declared {
						t.Errorf("%s ResolveRoute emitted undeclared query key %q", tc.tool, qk)
					}
				}
				for pk := range props {
					if pk == "fields" {
						continue
					}
					if _, emitted := route.Query[pk]; !emitted {
						t.Errorf("%s schema declares property %q that ResolveRoute did not emit", tc.tool, pk)
					}
				}
			}
		})
	}
}
