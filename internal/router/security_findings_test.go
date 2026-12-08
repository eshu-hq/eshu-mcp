// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestCallSecurityFindingsValidAndInvalid proves routed call_tool accepts valid
// shapes for list_security_findings (eshu-hq/eshu#12406 / eshu-hq/eshu-mcp#103)
// and rejects invalid/undeclared arguments with mcp_router_invalid_arguments
// before dispatch under additionalProperties: false.
func TestCallSecurityFindingsValidAndInvalid(t *testing.T) {
	t.Parallel()

	engine := testEngine()

	t.Run("valid_shapes", func(t *testing.T) {
		t.Parallel()

		for _, args := range []map[string]any{
			{},
			{
				"account_id":     "111122223333",
				"region":         "us-east-1",
				"source_service": "guardduty",
				"category":       "threat",
				"severity":       "CRITICAL",
				"status":         "ACTIVE",
				"resource":       "arn:aws:ec2:us-east-1:111122223333:instance/i-0123",
				"limit":          50,
				"offset":         0,
			},
			{
				"severity": "INFORMATIONAL",
				"status":   "ALL",
				"limit":    200,
			},
			{
				"status": "ARCHIVED",
				"limit":  1,
				"offset": 100,
			},
		} {
			out := engine.Call(context.Background(), Request{Dispatch: testDispatch(nil)},
				map[string]any{"name": "list_security_findings", "arguments": args})
			if !out.Dispatched {
				body, err := json.Marshal(out.Result.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structured content: %v", err)
				}
				t.Fatalf("Call(list_security_findings, %#v) Dispatched = false: %s", args, body)
			}
		}
	})

	invalidCases := []struct {
		name      string
		args      map[string]any
		wantField string
	}{
		{
			name:      "undeclared property",
			args:      map[string]any{"extra": "nope"},
			wantField: "extra",
		},
		{
			name:      "forbidden scope_ids property",
			args:      map[string]any{"scope_ids": []string{"s1"}},
			wantField: "scope_ids",
		},
		{
			name:      "forbidden source_services property",
			args:      map[string]any{"source_services": []string{"guardduty"}},
			wantField: "source_services",
		},
		{
			name:      "lowercase severity rejected by enum",
			args:      map[string]any{"severity": "critical"},
			wantField: "severity",
		},
		{
			name:      "unknown severity rejected by enum",
			args:      map[string]any{"severity": "EXTREME"},
			wantField: "severity",
		},
		{
			name:      "unknown status rejected by enum",
			args:      map[string]any{"status": "OPEN"},
			wantField: "status",
		},
		{
			name:      "limit below minimum",
			args:      map[string]any{"limit": 0},
			wantField: "limit",
		},
		{
			name:      "limit above maximum",
			args:      map[string]any{"limit": 201},
			wantField: "limit",
		},
		{
			name:      "non-integer limit",
			args:      map[string]any{"limit": 12.5},
			wantField: "limit",
		},
		{
			name:      "negative offset",
			args:      map[string]any{"offset": -1},
			wantField: "offset",
		},
		{
			name:      "non-string account_id",
			args:      map[string]any{"account_id": 12345},
			wantField: "account_id",
		},
	}

	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			t.Parallel()

			text := invalidArgumentsBody(t, callMissingArgs(t, engine, "list_security_findings", tc.args))
			if !strings.Contains(text, tc.wantField) {
				t.Errorf("Call(list_security_findings) field errors lack %q: %s", tc.wantField, text)
			}
		})
	}
}
