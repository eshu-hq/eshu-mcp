// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package readcontract

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestClientPropagatesW3CTraceContextToCore(t *testing.T) {
	t.Parallel()

	spanRec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRec))
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Errorf("tp.Shutdown: %v", err)
		}
	}()

	seenHeaders := make(map[string]http.Header)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHeaders[r.URL.Path] = r.Header.Clone()
		w.Header().Set("Content-Type", EnvelopeMIME)
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(`{"data":{},"truth":null,"error":null}`)); err != nil {
			return
		}
	}))
	defer srv.Close()

	cfg := DefaultConfig(srv.URL, "shared-key")
	cfg.TracerProvider = tp
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ts, err := trace.ParseTraceState("eshu=test")
	if err != nil {
		t.Fatalf("ParseTraceState: %v", err)
	}
	parentCtx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		SpanID:     trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8},
		TraceFlags: trace.FlagsSampled,
		TraceState: ts,
	}))
	ctx, span := tp.Tracer("test").Start(parentCtx, "parent")

	if _, _, err := client.DoRaw(ctx, RawRequest{Method: http.MethodGet, Path: "/api/v0/repos"}, "Bearer tok"); err != nil {
		t.Fatalf("DoRaw: %v", err)
	}
	if _, err := client.Do(ctx, "status", url.Values{"limit": {"1"}}); err != nil {
		t.Fatalf("Do: %v", err)
	}
	if _, _, err := client.ProbeAdmission(ctx, "Bearer tok"); err != nil {
		t.Fatalf("ProbeAdmission: %v", err)
	}
	span.End()

	wantTraceID := span.SpanContext().TraceID().String()
	for _, path := range []string{"/api/v0/repos", "/api/v0/status", "/api/v0/capabilities"} {
		hdr := seenHeaders[path]
		tpHdr := hdr.Get("Traceparent")
		if !strings.Contains(tpHdr, wantTraceID) {
			t.Errorf("%s Traceparent = %q, want trace id %s", path, tpHdr, wantTraceID)
		}
		if gotTS := hdr.Get("Tracestate"); gotTS != "eshu=test" {
			t.Errorf("%s Tracestate = %q, want eshu=test", path, gotTS)
		}
	}
}

func TestProbeReadinessBehaviorAndNoSecretLeak(t *testing.T) {
	t.Parallel()

	t.Run("readyz 200 succeeds without auth header or trace span", func(t *testing.T) {
		t.Parallel()

		spanRec := tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRec))
		defer func() {
			if err := tp.Shutdown(context.Background()); err != nil {
				t.Errorf("tp.Shutdown: %v", err)
			}
		}()

		var gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/readyz" {
				t.Errorf("unexpected path %s", r.URL.Path)
			}
			gotAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		cfg := DefaultConfig(srv.URL, "super-secret-api-key")
		cfg.TracerProvider = tp
		client, err := NewClient(cfg)
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if err := client.ProbeReadiness(context.Background()); err != nil {
			t.Fatalf("ProbeReadiness() error = %v", err)
		}
		if gotAuth != "" {
			t.Errorf("ProbeReadiness sent Authorization = %q, want empty", gotAuth)
		}
		if got := len(spanRec.Ended()); got != 0 {
			t.Errorf("ProbeReadiness emitted %d spans, want 0", got)
		}
	})

	t.Run("readyz 404 falls back to health", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/readyz":
				w.WriteHeader(http.StatusNotFound)
			case "/health":
				w.WriteHeader(http.StatusOK)
			default:
				w.WriteHeader(http.StatusInternalServerError)
			}
		}))
		defer srv.Close()

		client, err := NewClient(DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if err := client.ProbeReadiness(context.Background()); err != nil {
			t.Fatalf("ProbeReadiness() error = %v, want fallback to /health", err)
		}
	})

	t.Run("readyz 503 fails without leaking body", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			if _, err := w.Write([]byte("postgres://user:secret-password@db:5432")); err != nil {
				return
			}
		}))
		defer srv.Close()

		client, err := NewClient(DefaultConfig(srv.URL, "secret-token"))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		err = client.ProbeReadiness(context.Background())
		if err == nil {
			t.Fatal("ProbeReadiness() = nil, want error")
		}
		if strings.Contains(err.Error(), "secret-password") || strings.Contains(err.Error(), "secret-token") {
			t.Errorf("ProbeReadiness leaked secret in error: %v", err)
		}
	})

	t.Run("unreachable core returns sanitized error", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.NewServeMux())
		srv.Close()

		client, err := NewClient(DefaultConfig(srv.URL, "secret-token"))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		err = client.ProbeReadiness(context.Background())
		if err == nil {
			t.Fatal("ProbeReadiness() = nil, want error")
		}
		if !strings.Contains(err.Error(), "unreachable") {
			t.Errorf("ProbeReadiness error = %v, want unreachable", err)
		}
	})

	t.Run("readyz 404 with health 503 fails", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/readyz":
				w.WriteHeader(http.StatusNotFound)
			case "/health":
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		}))
		defer srv.Close()

		client, err := NewClient(DefaultConfig(srv.URL, ""))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if err := client.ProbeReadiness(context.Background()); err == nil || !strings.Contains(err.Error(), "503") {
			t.Errorf("ProbeReadiness() error = %v, want HTTP 503", err)
		}
		if shouldTraceCoreRequest(nil) {
			t.Error("shouldTraceCoreRequest(nil) = true, want false")
		}
	})
}
