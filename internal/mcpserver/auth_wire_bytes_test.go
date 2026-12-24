// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/wirecontract/httpwire"
)

var generatedCorrelationHexPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// TestWriteUnauthorizedWireBytes pins the exact 401 bytes the edge writes
// through wirecontract/httpwire: content type, sorted-key JSON, HTML escaping
// off, and the trailing newline. Core's WriteUnauthorized wrote the same bytes
// before the local helpers were replaced by the shared SDK package.
func TestWriteUnauthorizedWireBytes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		correlationID string
		accept        string
		want          string
	}{
		{
			name:          "plain error_code form",
			correlationID: "trace-1",
			want:          `{"correlation_id":"trace-1","error_code":"unauthenticated","message":"authentication is required"}` + "\n",
		},
		{
			name:          "envelope form",
			correlationID: "trace-1",
			accept:        "application/eshu.envelope+json",
			want:          `{"data":null,"error":{"code":"unauthenticated","correlation_id":"trace-1","message":"authentication is required"},"truth":null}` + "\n",
		},
		{
			name:          "plain preserves literal angle brackets and ampersand",
			correlationID: "trace-<1>&2",
			want:          `{"correlation_id":"trace-<1>&2","error_code":"unauthenticated","message":"authentication is required"}` + "\n",
		},
		{
			name:          "envelope preserves literal angle brackets and ampersand",
			correlationID: "trace-<1>&2",
			accept:        "text/plain, application/eshu.envelope+json; version=1",
			want:          `{"data":null,"error":{"code":"unauthenticated","correlation_id":"trace-<1>&2","message":"authentication is required"},"truth":null}` + "\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			req.Header.Set("X-Correlation-ID", tc.correlationID)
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
			body := rec.Body.String()
			if body != tc.want {
				t.Errorf("body = %q, want %q", body, tc.want)
			}
			if strings.Contains(body, `\u003c`) || strings.Contains(body, `\u003e`) || strings.Contains(body, `\u0026`) {
				t.Errorf("body %q HTML-escaped <, >, or &", body)
			}
			if !strings.HasSuffix(body, "\n") {
				t.Errorf("body %q missing trailing newline", body)
			}
		})
	}
}

// TestWriteAdmissionWireBytes pins byte-exact plain and envelope output across
// writeAdmissionError and writeAdmissionUnavailable, including HTML-escaping
// off (<, >, &) and Retry-After / challenge headers on 503.
func TestWriteAdmissionWireBytes(t *testing.T) {
	t.Parallel()

	t.Run("writeAdmissionError plain and envelope with HTML characters", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name          string
			correlationID string
			accept        string
			status        int
			code          string
			message       string
			want          string
		}{
			{
				name:          "plain forbidden",
				correlationID: "trace-1",
				status:        http.StatusForbidden,
				code:          "forbidden",
				message:       "credential is not permitted",
				want:          `{"correlation_id":"trace-1","error_code":"forbidden","message":"credential is not permitted"}` + "\n",
			},
			{
				name:          "envelope forbidden",
				correlationID: "trace-1",
				accept:        "application/eshu.envelope+json",
				status:        http.StatusForbidden,
				code:          "forbidden",
				message:       "credential is not permitted",
				want:          `{"data":null,"error":{"code":"forbidden","correlation_id":"trace-1","message":"credential is not permitted"},"truth":null}` + "\n",
			},
			{
				name:          "plain keeps HTML characters literal",
				correlationID: "corr-<tag>&id",
				status:        http.StatusForbidden,
				code:          "forbidden",
				message:       "scope <read> & <write> denied",
				want:          `{"correlation_id":"corr-<tag>&id","error_code":"forbidden","message":"scope <read> & <write> denied"}` + "\n",
			},
			{
				name:          "envelope keeps HTML characters literal",
				correlationID: "corr-<tag>&id",
				accept:        "application/eshu.envelope+json; version=1",
				status:        http.StatusForbidden,
				code:          "forbidden",
				message:       "scope <read> & <write> denied",
				want:          `{"data":null,"error":{"code":"forbidden","correlation_id":"corr-<tag>&id","message":"scope <read> & <write> denied"},"truth":null}` + "\n",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
				req.Header.Set("X-Correlation-ID", tc.correlationID)
				if tc.accept != "" {
					req.Header.Set("Accept", tc.accept)
				}
				rec := httptest.NewRecorder()

				writeAdmissionError(rec, req, tc.status, tc.code, tc.message)

				if rec.Code != tc.status {
					t.Fatalf("status = %d, want %d", rec.Code, tc.status)
				}
				if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
					t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
				}
				if got := rec.Body.String(); got != tc.want {
					t.Errorf("body = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("writeAdmissionUnavailable plain and envelope", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			accept string
			want   string
		}{
			{
				name: "plain 503",
				want: `{"correlation_id":"trace-503","error_code":"backend_unavailable","message":"credential admission temporarily unavailable; retry shortly"}` + "\n",
			},
			{
				name:   "envelope 503",
				accept: "application/json, application/eshu.envelope+json; version=1",
				want:   `{"data":null,"error":{"code":"backend_unavailable","correlation_id":"trace-503","message":"credential admission temporarily unavailable; retry shortly"},"truth":null}` + "\n",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
				req.Header.Set("X-Correlation-ID", "trace-503")
				if tc.accept != "" {
					req.Header.Set("Accept", tc.accept)
				}
				rec := httptest.NewRecorder()

				writeAdmissionUnavailable(rec, req)

				if rec.Code != http.StatusServiceUnavailable {
					t.Fatalf("status = %d, want 503", rec.Code)
				}
				if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
					t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
				}
				if got := rec.Header().Get("Retry-After"); got != "1" {
					t.Errorf("Retry-After = %q, want \"1\"", got)
				}
				if got := rec.Header().Get("WWW-Authenticate"); got != "" {
					t.Errorf("WWW-Authenticate = %q, want empty on 503", got)
				}
				if got := rec.Body.String(); got != tc.want {
					t.Errorf("body = %q, want %q", got, tc.want)
				}
			})
		}
	})
}

// TestHTTPWireAcceptsEnvelopeAndCorrelationIDEquivalence pins the edge cases
// previously owned by internal/mcpserver's acceptsEnvelope and correlationID
// helpers: nil request, missing/blank headers generating a 32-char hex ID,
// X-Request-ID fallback, whitespace trimming, X-Correlation-ID precedence, and
// substring Accept negotiation.
func TestHTTPWireAcceptsEnvelopeAndCorrelationIDEquivalence(t *testing.T) {
	t.Parallel()

	acceptCases := []struct {
		name   string
		nilReq bool
		accept string
		want   bool
	}{
		{name: "nil request", nilReq: true, want: false},
		{name: "missing Accept header", accept: "", want: false},
		{name: "plain application/json", accept: "application/json", want: false},
		{name: "vendor MIME does not match canonical envelope MIME", accept: "application/vnd.eshu.envelope+json; version=1", want: false},
		{name: "exact envelope MIME", accept: "application/eshu.envelope+json", want: true},
		{name: "substring Accept with version parameter", accept: "application/eshu.envelope+json; version=1", want: true},
		{name: "substring Accept in multi-type list", accept: "application/json, application/eshu.envelope+json; version=1; q=0.9", want: true},
	}
	for _, tc := range acceptCases {
		t.Run("AcceptsEnvelope/"+tc.name, func(t *testing.T) {
			t.Parallel()

			var req *http.Request
			if !tc.nilReq {
				req = httptest.NewRequest(http.MethodPost, "/mcp", nil)
				if tc.accept != "" {
					req.Header.Set("Accept", tc.accept)
				}
			}
			if got := httpwire.AcceptsEnvelope(req); got != tc.want {
				t.Errorf("AcceptsEnvelope() = %v, want %v (accept=%q)", got, tc.want, tc.accept)
			}
		})
	}

	corrCases := []struct {
		name          string
		nilReq        bool
		headers       map[string]string
		wantExact     string
		wantGenerated bool
	}{
		{
			name:          "nil request generates correlation ID",
			nilReq:        true,
			wantGenerated: true,
		},
		{
			name:          "missing headers generates correlation ID",
			wantGenerated: true,
		},
		{
			name:          "whitespace-only headers fall through to generated ID",
			headers:       map[string]string{"X-Correlation-ID": "   ", "X-Request-ID": "\t\n "},
			wantGenerated: true,
		},
		{
			name:      "X-Request-ID fallback",
			headers:   map[string]string{"X-Request-ID": "req-fallback-1"},
			wantExact: "req-fallback-1",
		},
		{
			name:      "X-Request-ID whitespace trimming when X-Correlation-ID is blank",
			headers:   map[string]string{"X-Correlation-ID": "  \t ", "X-Request-ID": "  req-trimmed-2 \t"},
			wantExact: "req-trimmed-2",
		},
		{
			name:      "X-Correlation-ID whitespace trimming",
			headers:   map[string]string{"X-Correlation-ID": "\t corr-trimmed-3  "},
			wantExact: "corr-trimmed-3",
		},
		{
			name:      "X-Correlation-ID takes precedence over X-Request-ID",
			headers:   map[string]string{"X-Correlation-ID": " corr-wins ", "X-Request-ID": "req-loses"},
			wantExact: "corr-wins",
		},
	}
	for _, tc := range corrCases {
		t.Run("CorrelationID/"+tc.name, func(t *testing.T) {
			t.Parallel()

			var req *http.Request
			if !tc.nilReq {
				req = httptest.NewRequest(http.MethodPost, "/mcp", nil)
				for k, v := range tc.headers {
					req.Header.Set(k, v)
				}
			}
			got := httpwire.CorrelationID(req)

			rec := httptest.NewRecorder()
			writeAdmissionUnavailable(rec, req)
			var wireBody map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &wireBody); err != nil {
				t.Fatalf("decode admission body: %v (raw=%q)", err, rec.Body.String())
			}
			wireCorr := wireBody["correlation_id"]

			if tc.wantGenerated {
				if !generatedCorrelationHexPattern.MatchString(got) {
					t.Errorf("CorrelationID() = %q, want 32-char lowercase hex", got)
				}
				if !generatedCorrelationHexPattern.MatchString(wireCorr) {
					t.Errorf("wire correlation_id = %q, want 32-char lowercase hex", wireCorr)
				}
				if got == wireCorr {
					t.Errorf("generated correlation IDs unexpectedly collided: %q", got)
				}
				return
			}
			if got != tc.wantExact {
				t.Errorf("CorrelationID() = %q, want %q", got, tc.wantExact)
			}
			if wireCorr != tc.wantExact {
				t.Errorf("wire correlation_id = %q, want %q", wireCorr, tc.wantExact)
			}
		})
	}
}
