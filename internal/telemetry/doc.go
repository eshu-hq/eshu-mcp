// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package telemetry provides the canonical OpenTelemetry bootstrap,
// Prometheus metric instruments, W3C HTTP handler instrumentation, span
// helpers, and structured JSON logging for eshu-mcp via
// github.com/eshu-hq/eshu-sdk/otel (v0.2.0) and
// github.com/eshu-hq/eshu-sdk/runtimecontract/telemetrycontract (v0.8.0).
//
// BootstrapHTTP configures a private Prometheus registry with reserved
// resource-label collision protection, ContinueOnError partial-scrape
// isolation (eshu_dp_metrics_gather_errors_total), the default
// eshu_dp_gomemlimit_bytes gauge, panic-free spans, and silenced OTel logr
// output. WrapHTTPHandler delegates GET/HEAD probe and scrape path exclusion
// (/health, /healthz, /readyz, /metrics) and http.Flusher preservation to
// eshu-sdk/otel while enforcing bounded MCP span names.
//
// All metric labels and span attributes are bounded to closed vocabularies;
// caller credentials, raw tool arguments, and unbounded identifiers never
// enter metric series or span names.
package telemetry
