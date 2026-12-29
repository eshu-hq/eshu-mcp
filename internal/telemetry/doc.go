// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package telemetry provides the canonical OpenTelemetry bootstrap,
// Prometheus metric instruments, W3C HTTP handler instrumentation, span
// helpers, and structured JSON logging for eshu-mcp.
//
// All metric labels and span attributes are bounded to closed vocabularies;
// caller credentials, raw tool arguments, and unbounded identifiers never
// enter metric series or span names.
package telemetry
