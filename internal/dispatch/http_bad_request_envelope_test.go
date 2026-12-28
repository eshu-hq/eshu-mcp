// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

func TestDispatchHTTP400ValidationErrorsWrappedInEnvelope(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		tool        string
		args        map[string]any
		body        string
		wantCode    ErrorCode
		wantMessage string
	}{
		{
			name:        "find_infra_resources_json_error_field",
			tool:        "find_infra_resources",
			args:        map[string]any{},
			body:        `{"error":"query or structured filter is required"}`,
			wantCode:    "invalid_argument",
			wantMessage: "query or structured filter is required",
		},
		{
			name:        "find_infra_resources_plain_text",
			tool:        "find_infra_resources",
			args:        map[string]any{"category": "unknown"},
			body:        "invalid category: unknown\n",
			wantCode:    "invalid_argument",
			wantMessage: "invalid category: unknown",
		},
		{
			name:        "list_supply_chain_impact_findings_error_and_detail",
			tool:        "list_supply_chain_impact_findings",
			args:        map[string]any{},
			body:        `{"error":"Bad Request","detail":"at least one scope anchor is required"}`,
			wantCode:    "invalid_argument",
			wantMessage: "at least one scope anchor is required",
		},
		{
			name:        "list_advisory_evidence_json_error",
			tool:        "list_advisory_evidence",
			args:        map[string]any{"detail": "bogus"},
			body:        `{"error":"invalid detail parameter"}`,
			wantCode:    "invalid_argument",
			wantMessage: "invalid detail parameter",
		},
		{
			name:        "list_advisory_evidence_nested_error_object",
			tool:        "list_advisory_evidence",
			args:        map[string]any{},
			body:        `{"error":{"code":"invalid_filter","message":"at least one advisory selector is required"}}`,
			wantCode:    "invalid_filter",
			wantMessage: "at least one advisory selector is required",
		},
		{
			name:        "empty_400_body_falls_back_cleanly",
			tool:        "find_infra_resources",
			args:        map[string]any{},
			body:        "",
			wantCode:    "invalid_argument",
			wantMessage: "HTTP 400 Bad Request",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
				t.Run(string(mode), func(t *testing.T) {
					t.Parallel()

					stub := &stubCore{t: t, status: http.StatusBadRequest, body: tc.body}
					ctx := resultshape.WithOverride(context.Background(), mode)
					srv := httptest.NewServer(http.HandlerFunc(stub.handler))
					t.Cleanup(srv.Close)
					client := testClient(t, srv.URL)

					res, err := Dispatch(ctx, client, tc.tool, tc.args, "", nil, DefaultOptions())
					if err != nil {
						t.Fatalf("Dispatch(%s) returned raw error %v, want wrapped {data, truth, error} Result", tc.tool, err)
					}
					if res == nil || !res.IsError {
						t.Fatalf("Dispatch(%s) = %+v, want IsError=true Result", tc.tool, res)
					}
					if res.Envelope == nil || res.Envelope.Error == nil {
						t.Fatalf("Dispatch(%s) envelope = %+v, want non-nil error envelope", tc.tool, res.Envelope)
					}
					if res.Envelope.Data != nil {
						t.Errorf("Dispatch(%s) envelope.Data = %#v, want nil", tc.tool, res.Envelope.Data)
					}
					if res.Envelope.Error.Code != tc.wantCode {
						t.Errorf("Dispatch(%s) error.code = %q, want %q", tc.tool, res.Envelope.Error.Code, tc.wantCode)
					}
					if res.Envelope.Error.Message != tc.wantMessage {
						t.Errorf("Dispatch(%s) error.message = %q, want %q", tc.tool, res.Envelope.Error.Message, tc.wantMessage)
					}
					if res.Envelope.Error.Details["http_status"] != http.StatusBadRequest {
						t.Errorf("Dispatch(%s) details.http_status = %#v, want 400", tc.tool, res.Envelope.Error.Details["http_status"])
					}
					if res.Envelope.Error.Details["tool"] != tc.tool {
						t.Errorf("Dispatch(%s) details.tool = %#v, want %q", tc.tool, res.Envelope.Error.Details["tool"], tc.tool)
					}

					rendered := RenderToolResult(tc.tool, res)
					if !rendered.IsError {
						t.Errorf("rendered IsError = false, want true")
					}
					if len(rendered.Content) == 0 || !strings.Contains(rendered.Content[0].Text, tc.wantMessage) {
						t.Errorf("rendered text = %+v, want substring %q", rendered.Content, tc.wantMessage)
					}
					rawStructured, marshalErr := json.Marshal(rendered.StructuredContent)
					if marshalErr != nil {
						t.Fatalf("marshal structuredContent: %v", marshalErr)
					}
					var decoded map[string]any
					if unmarshalErr := json.Unmarshal(rawStructured, &decoded); unmarshalErr != nil {
						t.Fatalf("unmarshal structuredContent: %v", unmarshalErr)
					}
					for _, key := range []string{"data", "truth", "error"} {
						if _, ok := decoded[key]; !ok {
							t.Errorf("structuredContent missing canonical envelope key %q: %s", key, rawStructured)
						}
					}
					if mode == resultshape.Dual {
						if len(rendered.Content) < 2 || rendered.Content[1].Resource == nil || rendered.Content[1].Resource.MimeType != "application/eshu.envelope+json" {
							t.Errorf("dual rendered content = %+v, want embedded application/eshu.envelope+json resource", rendered.Content)
						}
					}
				})
			}
		})
	}
}

func TestDispatchHTTP400CanonicalEnvelopePassesThroughVerbatim(t *testing.T) {
	t.Parallel()

	stub := &stubCore{
		t:      t,
		status: http.StatusBadRequest,
		body:   `{"data":null,"truth":null,"error":{"code":"missing_scope","message":"custom canonical error","capability":"infra.search"}}`,
	}
	res, err := dispatchAgainstStub(t, stub, "find_infra_resources", map[string]any{}, "", DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch() error = %v, want nil", err)
	}
	if !res.IsError || res.Envelope == nil || res.Envelope.Error == nil {
		t.Fatalf("Dispatch() = %+v, want canonical error envelope", res)
	}
	if res.Envelope.Error.Code != "missing_scope" || res.Envelope.Error.Capability != "infra.search" {
		t.Errorf("canonical 400 envelope altered: %+v", res.Envelope.Error)
	}
}

func TestDispatchHTTP400OversizedBodyClampedCleanly(t *testing.T) {
	t.Parallel()

	stub := &stubCore{
		t:      t,
		status: http.StatusBadRequest,
		body:   strings.Repeat("x", 8192),
	}
	res, err := dispatchAgainstStub(t, stub, "find_infra_resources", map[string]any{}, "", DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch() error = %v, want nil", err)
	}
	if res == nil || !res.IsError || res.Envelope == nil || res.Envelope.Error == nil {
		t.Fatalf("Dispatch() = %+v, want wrapped 400 envelope", res)
	}
	if len(res.Envelope.Error.Message) > 1027 {
		t.Errorf("error message length = %d, want bounded <= 1027 bytes", len(res.Envelope.Error.Message))
	}
}

func TestDispatchHTTP400NestedErrorObjectAndUTF8Handling(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		body     string
		wantCode ErrorCode
		wantMsg  string
	}{
		{
			name:     "nested error object with code and detail",
			body:     `{"error":{"code":"invalid_filter","detail":"at least one selector is required"}}`,
			wantCode: "invalid_filter",
			wantMsg:  "at least one selector is required",
		},
		{
			name:     "nested error object with code and top-level detail",
			body:     `{"error":{"code":"invalid_filter"},"detail":"missing repo_id"}`,
			wantCode: "invalid_filter",
			wantMsg:  "missing repo_id",
		},
		{
			name:     "nested error object with code only avoids map formatting",
			body:     `{"error":{"code":"invalid_filter"}}`,
			wantCode: "invalid_filter",
			wantMsg:  `{"error":{"code":"invalid_filter"}}`,
		},
		{
			name:     "non-string detail avoids go slice formatting",
			body:     `{"detail":["a","b"]}`,
			wantCode: "invalid_argument",
			wantMsg:  `{"detail":["a","b"]}`,
		},
		{
			name:     "invalid UTF-8 bytes normalized",
			body:     "bad input \xff\xfe bytes",
			wantCode: "invalid_argument",
			wantMsg:  "bad input \uFFFD bytes",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			stub := &stubCore{t: t, status: http.StatusBadRequest, body: tc.body}
			res, err := dispatchAgainstStub(t, stub, "find_infra_resources", map[string]any{}, "", DefaultOptions())
			if err != nil {
				t.Fatalf("Dispatch() error = %v, want nil", err)
			}
			if res == nil || !res.IsError || res.Envelope == nil || res.Envelope.Error == nil {
				t.Fatalf("Dispatch() = %+v, want wrapped 400 envelope", res)
			}
			if got := res.Envelope.Error.Code; got != tc.wantCode {
				t.Errorf("error.code = %q, want %q", got, tc.wantCode)
			}
			if got := res.Envelope.Error.Message; got != tc.wantMsg {
				t.Errorf("error.message = %q, want %q", got, tc.wantMsg)
			}
			if strings.Contains(res.Envelope.Error.Message, "map[") {
				t.Errorf("error.message leaked Go map formatting: %q", res.Envelope.Error.Message)
			}
		})
	}

	t.Run("multibyte UTF-8 clamped on valid rune boundary", func(t *testing.T) {
		t.Parallel()
		// 400 x 3-byte runes = 1200 bytes (> 1024); must truncate cleanly on a rune boundary.
		stub := &stubCore{t: t, status: http.StatusBadRequest, body: strings.Repeat("日", 400)}
		res, err := dispatchAgainstStub(t, stub, "find_infra_resources", map[string]any{}, "", DefaultOptions())
		if err != nil {
			t.Fatalf("Dispatch() error = %v, want nil", err)
		}
		msg := res.Envelope.Error.Message
		if !strings.HasSuffix(msg, "...") {
			t.Fatalf("expected truncated suffix ..., got len=%d", len(msg))
		}
		if len(msg) > 1027 {
			t.Errorf("len(message) = %d, want <= 1027", len(msg))
		}
		if strings.Contains(msg, "\uFFFD") {
			t.Errorf("clamping split a valid UTF-8 rune: %q", msg[len(msg)-12:])
		}
	})
}
