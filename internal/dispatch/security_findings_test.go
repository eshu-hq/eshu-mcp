// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	securitytools "github.com/eshu-hq/eshu-mcp/internal/dispatch/security"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

// TestSecurityFindingsRouteResolution pins route resolution for
// list_security_findings (eshu-hq/eshu#12406 / eshu-hq/eshu-mcp#103): GET to
// /api/v0/security/findings forwarding present non-nil filter values verbatim,
// skipping nil values, and dropping undeclared keys.
func TestSecurityFindingsRouteResolution(t *testing.T) {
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
			name: "all 9 filters forwarded verbatim and undeclared ignored",
			args: map[string]any{
				"account_id":      "111122223333",
				"region":          "us-east-1",
				"source_service":  "guardduty",
				"category":        "threat",
				"severity":        "CRITICAL",
				"status":          "ACTIVE",
				"resource":        "arn:aws:ec2:us-east-1:111122223333:instance/i-0123",
				"limit":           float64(50),
				"offset":          float64(10),
				"scope_ids":       "must-not-forward",
				"source_services": "must-not-forward",
				"unknown_extra":   "must-not-forward",
			},
			wantQuery: map[string]string{
				"account_id":     "111122223333",
				"region":         "us-east-1",
				"source_service": "guardduty",
				"category":       "threat",
				"severity":       "CRITICAL",
				"status":         "ACTIVE",
				"resource":       "arn:aws:ec2:us-east-1:111122223333:instance/i-0123",
				"limit":          "50",
				"offset":         "10",
			},
		},
		{
			name: "nil skipped and wrong-typed forwarded verbatim",
			args: map[string]any{
				"account_id": nil,
				"region":     nil,
				"severity":   "HIGH",
				"limit":      12.5,
				"offset":     true,
			},
			wantQuery: map[string]string{
				"severity": "HIGH",
				"limit":    "12.5",
				"offset":   "true",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			route, err := ResolveRoute("list_security_findings", tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute(list_security_findings) error = %v, want nil", err)
			}
			if route.Method != "GET" {
				t.Errorf("Method = %q, want GET", route.Method)
			}
			if route.Path != "/api/v0/security/findings" {
				t.Errorf("Path = %q, want /api/v0/security/findings", route.Path)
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

// TestSecurityFindingsDispatchEnvelopesAndBudget verifies HTTP dispatch for
// list_security_findings: 200 envelope preservation, upstream 400 error
// propagation, and default 256 KiB response budget enforcement.
func TestSecurityFindingsDispatchEnvelopesAndBudget(t *testing.T) {
	t.Parallel()

	t.Run("200_envelope_and_truth", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 200,
			body:   `{"data":{"findings":[{"uid":"csf:1","source_service":"guardduty","severity_label":"CRITICAL","record_state":"ACTIVE"}],"count":1,"limit":50,"offset":0,"truncated":false,"filters":{"status":"ACTIVE"}},"truth":{"level":"derived","freshness":{"state":"fresh"}},"error":null}`,
		}
		result, err := dispatchAgainstStub(t, stub, "list_security_findings", map[string]any{
			"account_id":     "111122223333",
			"source_service": "guardduty",
			"severity":       "CRITICAL",
			"status":         "ACTIVE",
			"limit":          50,
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch error = %v, want nil", err)
		}
		if result.IsError {
			t.Fatalf("result.IsError = true, want false: %+v", result)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/security/findings" {
			t.Fatalf("core saw %s %s, want GET /api/v0/security/findings", stub.seenMethod, stub.seenPath)
		}
		wantQuery := "account_id=111122223333&limit=50&severity=CRITICAL&source_service=guardduty&status=ACTIVE"
		if stub.seenQuery != wantQuery {
			t.Errorf("core query = %q, want %q", stub.seenQuery, wantQuery)
		}
		if result.Envelope == nil || result.Envelope.Truth == nil {
			t.Fatalf("Envelope/Truth missing: %+v", result.Envelope)
		}
	})

	t.Run("upstream_400", func(t *testing.T) {
		t.Parallel()

		stub := &stubCore{
			status: 400,
			body:   `{"data":null,"truth":null,"error":{"code":"invalid_argument","message":"region must be 1..64 characters"}}`,
		}
		result, err := dispatchAgainstStub(t, stub, "list_security_findings", map[string]any{
			"region": strings.Repeat("r", 65),
		}, "Bearer [REDACTED]", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch error = %v, want nil", err)
		}
		if !result.IsError || result.Envelope == nil || result.Envelope.Error == nil {
			t.Fatalf("result = %+v, want error envelope", result)
		}
		if !strings.Contains(result.Envelope.Error.Message, "region must be 1..64 characters") {
			t.Errorf("Envelope.Error.Message = %q, want upstream 400 message", result.Envelope.Error.Message)
		}
	})

	t.Run("over_budget", func(t *testing.T) {
		t.Parallel()

		big := `{"data":{"findings":[{"uid":"` + strings.Repeat("x", readcontract.DefaultResponseByteBudget+1) + `"}]},"truth":null,"error":null}`
		stub := &stubCore{status: 200, body: big}
		result, err := dispatchAgainstStub(t, stub, "list_security_findings", map[string]any{"limit": 5}, "Bearer [REDACTED]", DefaultOptions())
		if result != nil || !errors.Is(err, readcontract.ErrOverBudget) {
			t.Fatalf("Dispatch(list_security_findings) = (%v, %v), want ErrOverBudget", result, err)
		}
		rendered := ToolErrorResultForCall("structured", "list_security_findings", err, nil, DefaultOptions().ResponseByteBudget)
		if !rendered.IsError {
			t.Fatalf("rendered IsError = false, want true")
		}
		env, ok := rendered.StructuredContent.(*ResponseEnvelope)
		if !ok || env == nil || env.Error == nil || env.Error.Code != errorCodeResponseOverBudget {
			t.Fatalf("rendered structuredContent = %#v, want %q", rendered.StructuredContent, errorCodeResponseOverBudget)
		}
	})
}

// TestSecurityFindingsRouteForwardedKeysDeclaredInSchema binds
// securitytools.FindingsFilterKeys and the resolved GET query keys directly
// against the served input schema for list_security_findings.
func TestSecurityFindingsRouteForwardedKeysDeclaredInSchema(t *testing.T) {
	t.Parallel()

	def, ok := registry.Definition(securitytools.FindingsToolName)
	if !ok {
		t.Fatalf("registry.Definition(%s) missing", securitytools.FindingsToolName)
	}
	schema, ok := def.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("InputSchema is %T, want map[string]any", def.InputSchema)
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("InputSchema properties is %T, want map[string]any", schema["properties"])
	}

	if _, declared := props["fields"]; !declared {
		t.Errorf("schema missing universal dispatch property \"fields\"")
	}
	if len(securitytools.FindingsFilterKeys) != len(props)-1 {
		t.Errorf("FindingsFilterKeys has %d keys, want %d (excluding dispatch-level fields)", len(securitytools.FindingsFilterKeys), len(props)-1)
	}
	for _, key := range securitytools.FindingsFilterKeys {
		if _, declared := props[key]; !declared {
			t.Errorf("FindingsFilterKeys declares undeclared key %q", key)
		}
	}

	args := make(map[string]any, len(props))
	for key := range props {
		if key == "fields" {
			continue
		}
		args[key] = "probe-" + key
	}
	route, err := ResolveRoute(securitytools.FindingsToolName, args)
	if err != nil {
		t.Fatalf("ResolveRoute(%s) error = %v, want nil", securitytools.FindingsToolName, err)
	}
	for qk := range route.Query {
		if _, declared := props[qk]; !declared {
			t.Errorf("ResolveRoute emitted undeclared query key %q", qk)
		}
	}
	for pk := range props {
		if pk == "fields" {
			if _, emitted := route.Query[pk]; emitted {
				t.Errorf("ResolveRoute must not forward dispatch-level property %q", pk)
			}
			continue
		}
		if _, emitted := route.Query[pk]; !emitted {
			t.Errorf("schema declares property %q that ResolveRoute did not emit", pk)
		}
	}
}
