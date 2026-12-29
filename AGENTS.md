# AGENTS.md

Repository-specific engineering rules for `eshu-mcp`.

## Architectural boundaries

- **HTTP-only core reads**: `eshu-mcp` owns the MCP tool registry,
  protocol transport (Streamable HTTP `/mcp`, legacy SSE `/sse` +
  `/mcp/message`, and local SQLite stdio), router, and HTTP dispatch.
  It never imports storage packages or `github.com/eshu-hq/eshu/go/internal`.
- **Pure Go**: The entire dependency graph must compile with
  `CGO_ENABLED=0` (enforced by `TestPureGoBoundaryNoCGONoCoreInternalImports`).
- **No `replace` directives**: `go.mod` must consume published module
  versions only; never commit `replace` directives.
- **No silent open mode**: HTTP transport refuses to start without a
  configured credential posture unless `ESHU_MCP_ALLOW_UNAUTHENTICATED`
  is explicitly set.

## Code quality and CI gates

- Run `make ci` before pushing (`vet`, `lint`, `fmt`, `tidy`, `cap`,
  `build`, `test`, `race`).
- **500-line file cap**: Every `.go` file (including `*_test.go`) must
  stay at or under 500 lines (`make cap`).
- **Coverage floor**: Keep total statement coverage at or above `90%`.
  Never weaken assertions or lower the coverage floor.
- **Package documentation**: Every non-test Go package must include a
  `doc.go` file with an SPDX MIT header (`// SPDX-License-Identifier: MIT`
  and `// Copyright (c) 2025-2026 eshu-hq`).
- **Formatter and linter**: Match `golangci-lint` v2.13.0 and `gofumpt`.

## Telemetry, streaming, and security invariants

- **Closed-vocabulary telemetry**: Metric labels and span attributes
  must stay strictly bounded and closed-set. Never place caller tokens,
  raw arguments, or unbounded tool/path strings into metric labels or
  span names.
- **Preserve `http.Flusher`**: Any middleware wrapping MCP HTTP
  endpoints (including `otelhttp` and auth status recorders) must
  preserve `http.Flusher` for `/sse` and `/mcp` progress streaming.
- **Uninstrumented operational endpoints**: Exclude `/health`,
  `/healthz`, `/readyz`, and `/metrics` from `otelhttp` server tracing.
- **Trace propagation boundary**: Propagate W3C `traceparent`/`tracestate`
  on outbound `eshu-api` calls (`internal/readcontract`), and never
  propagate internal trace headers to external OIDC JWKS fetches
  (`oidc_verify.go` / `oidc_jwks.go`).
- **Stdio `stdout` purity**: In `--transport stdio` / `localmcp.ServeStdio`,
  write only JSON-RPC 2.0 frames to `stdout`; all logs go to `stderr`,
  and no Prometheus HTTP listener is started.
- **Secret redaction**: Never log or expose `Authorization` headers,
  shared keys, bearer tokens, or raw upstream error bodies on probes.
