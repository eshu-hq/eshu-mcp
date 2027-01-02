# Reference: telemetry and observability

`eshu-mcp` uses `github.com/eshu-hq/eshu-sdk/otel` (`v0.2.0`) and
`github.com/eshu-hq/eshu-sdk/runtimecontract/telemetrycontract` (`v0.8.0`)
for OpenTelemetry metrics, distributed tracing, W3C trace propagation, and
canonical JSON logging. Non-test packages do not import
`go.opentelemetry.io/otel/exporters/...` or construct
`sdkmetric.NewMeterProvider` / `sdktrace.NewTracerProvider` directly; all
provider, exporter, and Prometheus wiring goes through `eshu-sdk/otel`.

## Operational HTTP endpoints

All operational endpoints are served without authentication. `GET` and
`HEAD` requests to their cleaned paths are excluded from `otelhttp` HTTP
server tracing automatically by `eshu-sdk/otel.WrapHTTPHandler`
(`DefaultHTTPFilter`):

| Endpoint | Purpose | Response |
| --- | --- | --- |
| `GET /health` | Liveness probe | `200 OK` `{"status":"ok"}` |
| `GET /healthz` | Runtime summary | `200 OK` with contract version, tool count, core URL, SSE/streamable session counters, and admission counters |
| `GET /readyz` | Readiness probe | `200 OK` `{"status":"ready","checks":{"registry":"ok","core":"ok"}}` when the embedded tool registry loaded and `eshu-api` is reachable (`GET /readyz`, falling back to `GET /health` on `404`, cached for 2 s with in-flight coalescing to prevent probe bursts from amplifying core traffic), else `503 Service Unavailable` with sanitized check statuses (never leaks credentials or upstream bodies) |
| `GET /metrics` | Prometheus scrape | Private-registry Prometheus exposition format with constant resource labels `service_name="mcp-server"`, `service_namespace="eshu"`, reserved resource-label collision protection, `ContinueOnError` partial-scrape isolation, Go and process runtime collectors, and `eshu_dp_gomemlimit_bytes` |

## Prometheus metrics (`eshu_dp_mcp_*`)

Every label on `eshu_dp_mcp_*` instruments is strictly closed-set and
bounded. Caller tokens, user arguments, and unregistered tool names
never enter metric labels (unregistered tool names collapse to
`tool="unknown"`).

| Metric | Type | Unit | Labels | Description |
| --- | --- | --- | --- | --- |
| `eshu_dp_mcp_tool_calls_total` | Counter | — | `tool`, `outcome` | Total MCP tool calls. `tool` is a registered/router tool name or `unknown`. `outcome` is one of `ok`, `error`, `over_budget`, `unknown_tool`, `invalid_request`, `timeout`, `partial_timeout`, `canceled`. |
| `eshu_dp_mcp_tool_call_duration_seconds` | Histogram | `s` | `tool`, `outcome` | Tool call duration in seconds (`0.005`..`30` s explicit buckets). |
| `eshu_dp_mcp_response_bytes` | Histogram | `By` | `tool` | Serialized MCP `ToolResult` wire size in bytes (`256`..`524288` B explicit buckets). |
| `eshu_dp_mcp_response_over_budget_total` | Counter | — | `tool` | Tool responses rejected for exceeding the configured byte budget (wire budget or raw read cap). |
| `eshu_dp_mcp_sse_sessions_active` | Gauge | — | — | Live legacy HTTP+SSE sessions (`GET /sse`), backed directly by `Server.SSEStats().Active`. |
| `eshu_dp_mcp_sse_sessions_rejected_total` | Counter | — | `reason` | Rejected legacy SSE session mints (`principal_cap`, `process_ceiling`; unknown reasons fold to `other`). |
| `eshu_dp_mcp_streamable_sessions_active` | Gauge | — | — | Live Streamable HTTP sessions (`POST /mcp`), backed directly by `Server.StreamableSessionsActive()`. |
| `eshu_dp_mcp_streamable_sessions_evicted_total` | Counter | — | `reason` | Evicted Streamable HTTP sessions (`principal_cap`, `global_cap`; unknown reasons fold to `other`). |
| `eshu_dp_mcp_admission_decisions_total` | Counter | — | `outcome` | Edge admission probe decisions for forwarded credentials (`admitted`, `denied`, `unavailable`, `cache_hit`). |
| `eshu_dp_mcp_transport_auth_denied_total` | Counter | — | `mcp_method`, `reason` | Denied HTTP transport requests (`reason`: `unauthenticated`, `forbidden`, `unavailable`, `other`). |

HTTP endpoints also emit standard `otelhttp` server metrics and spans
for `/mcp`, `/mcp/message`, and `/sse`.

### Runtime and scrape-health signals (`eshu-sdk/otel` `v0.2.0`)

`BootstrapService` registers two default operational signals alongside Go
and process runtime collectors on the private Prometheus registry:

| Metric | Type | Unit | Labels | Description |
| --- | --- | --- | --- | --- |
| `eshu_dp_gomemlimit_bytes` | Gauge | `By` | — | Effective Go runtime soft memory limit (`GOMEMLIMIT`) in bytes (`0` when no limit is set). |
| `eshu_dp_metrics_gather_errors_total` | Counter | — | — | Metric series dropped during a `/metrics` scrape because a collector failed to gather or encode; zero-initialized at bootstrap so the first failure produces an observable `increase()`. |

Partial-scrape error isolation and scrape safety:

- **`ContinueOnError` partial scrapes**: `MetricsHandler()` serves the
  private registry with `promhttp.ContinueOnError`. If one collector
  returns an error during `Gather`, surviving metric families are still
  returned with `200 OK` instead of turning the entire scrape into `500`.
- **Rate-limited failure logging**: Dropped series increment
  `eshu_dp_metrics_gather_errors_total` and emit a canonical JSON error
  log with `event_name="telemetry.metrics.gather_failed"`, `error_count`,
  and UTF-8 safely truncated `error` text (rate-limited per distinct error
  message to once every 5 minutes, capped at 64 tracked keys).
- **Reserved resource-label collision protection**: `BootstrapService`
  installs an OpenTelemetry view that strips `service.name`,
  `service_name`, `service.namespace`, and `service_namespace` from
  per-point metric attributes so they cannot collide with the constant
  resource labels on `/metrics`.

## Distributed tracing and W3C propagation

### Inbound HTTP instrumentation

`Server.Handler` wraps the HTTP mux with `eshu-sdk/otel.WrapHTTPHandler`
using W3C TraceContext + Baggage propagation:

- `GET` and `HEAD` requests whose cleaned path matches `/health`,
  `/healthz`, `/readyz`, or `/metrics` are excluded automatically by
  `eshu-sdk/otel.WrapHTTPHandler` (`DefaultHTTPFilter`).
- `http.Flusher` is preserved end-to-end through `otelhttp` and the
  transport auth recorder for both legacy `GET /sse` streams and
  Streamable `POST /mcp` progress streams.
- Span names use closed-set HTTP methods (`GET`, `HEAD`, `POST`, `DELETE`, or
  `OTHER`) and closed-set paths (`POST /mcp`, `POST /mcp/message`, `GET /sse`,
  OAuth discovery routes, or `other`).
- `BootstrapService` configures `sdktrace.WithoutPanicRecording` on the
  tracer provider and silences default OpenTelemetry `logr` stderr output,
  routing background SDK errors to sanitized structured `slog.Warn` logs
  (`event_name="telemetry.otel.sdk_error"`).

### Router and dispatch spans

| Span | Bounded attributes |
| --- | --- |
| `mcp.router.find` | `mcp.router.lookup_mode` (`exact_name`, `rank`), `mcp.router.outcome`, `mcp.router.candidates` |
| `mcp.router.call` | `mcp.tool.name` (bounded), `mcp.router.outcome` |
| `mcp.router.batch_call` | `mcp.router.batch_size` (`1..5`), `mcp.router.outcome` |
| `mcp.tool.dispatch` | `mcp.tool.name` (bounded), `mcp.tool.outcome` |

### Outbound propagation boundary

- **Core (`eshu-api`) requests**: `internal/readcontract.Client` uses
  `eshu-sdk/otel.NewHTTPClient` so `DoRaw`, `Do`, and `ProbeAdmission`
  propagate W3C `traceparent` and `tracestate` headers to `eshu-api`.
  Readiness probes (`GET /readyz`, `GET /health`) are filtered out of
  outbound client spans.
- **External OIDC JWKS fetches**: `TokenVerifier` (`oidc_verify.go` /
  `oidc_jwks.go`) uses an uninstrumented `http.Client` so internal
  `traceparent`, `tracestate`, and `baggage` headers are never leaked to
  external identity providers.

## Canonical JSON logging

Both HTTP mode (`stdout`) and stdio mode (`stderr`) emit canonical Eshu
JSON log records via `telemetrycontract.NewLoggerWithWriter`:

```json
{
  "timestamp": "2026-01-15T12:00:00.123456Z",
  "severity_text": "INFO",
  "message": "eshu-mcp serving",
  "service_name": "mcp-server",
  "service_namespace": "eshu",
  "component": "mcp",
  "runtime_role": "mcp"
}
```

When a request-scoped log executes inside an active OpenTelemetry span,
`TraceHandler` attaches top-level `trace_id`, `span_id`, and
`severity_number` fields automatically. Caller `Authorization` headers,
API keys, and bearer credentials are never written to logs.

## Environment variables

When `OTEL_EXPORTER_OTLP_ENDPOINT` is unset, OTLP exporters are omitted
with zero background export overhead while `/metrics` remains active.

| Variable | Default | Purpose |
| --- | --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | unset | OTLP collector endpoint for trace and metric export |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `grpc` | OTLP transport protocol (`grpc` or `http/protobuf`) |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | unset | Trace-only OTLP endpoint; takes precedence over `OTEL_EXPORTER_OTLP_ENDPOINT` for traces |
| `OTEL_EXPORTER_OTLP_TRACES_PROTOCOL` | unset | Trace-only OTLP protocol (`grpc` or `http/protobuf`); takes precedence over `OTEL_EXPORTER_OTLP_PROTOCOL` for traces |
| `OTEL_EXPORTER_OTLP_INSECURE` | `false` | Disable TLS for bare `host:port` OTLP endpoints when `true` |

## Signal-aware shutdown

In HTTP mode, `cmd/eshu-mcp` listens for `SIGINT` and `SIGTERM`,
drains the HTTP server with a 5-second bound, and flushes the
OpenTelemetry `TracerProvider` and `MeterProvider` with a 5-second
bound before exiting.

## Stdio mode purity

In local stdio mode (`--transport stdio --local-sqlite` or
`localmcp.ServeStdio`):

- `stdout` is reserved exclusively for newline-delimited JSON-RPC 2.0
  frames; zero log lines or metrics bytes are written to `stdout`.
- All canonical JSON logs are written to `stderr`.
- No Prometheus HTTP listener or OTLP HTTP bootstrap is started.
