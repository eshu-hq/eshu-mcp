// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestWriteUnauthorizedWireBytes pins the exact 401 bytes the edge writes
// through wirecontract/httpwire: content type, sorted-key JSON, HTML escaping
// off, and the trailing newline. Core's WriteUnauthorized wrote the same bytes
// before the local helpers were replaced by the shared SDK package.
func TestWriteUnauthorizedWireBytes(t *testing.T) {
	cases := []struct {
		name   string
		accept string
		want   string
	}{
		{
			name: "plain error_code form",
			want: `{"correlation_id":"trace-1","error_code":"unauthenticated","message":"authentication is required"}` + "\n",
		},
		{
			name:   "envelope form",
			accept: "application/eshu.envelope+json",
			want:   `{"data":null,"error":{"code":"unauthenticated","correlation_id":"trace-1","message":"authentication is required"},"truth":null}` + "\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			req.Header.Set("X-Correlation-ID", "trace-1")
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			rec := httptest.NewRecorder()

			writeUnauthorized(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != BareChallenge {
				t.Errorf("WWW-Authenticate = %q, want %q", got, BareChallenge)
			}
			if got := rec.Body.String(); got != tc.want {
				t.Errorf("body = %q, want %q", got, tc.want)
			}
		})
	}
}
