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

## Shared Dependencies & Anti-Duplication (eshu-sdk & eshu-parser)

- **Current shared modules in `go.mod`:** `github.com/eshu-hq/eshu-sdk/otel`, `github.com/eshu-hq/eshu-sdk/runtimecontract`, `github.com/eshu-hq/eshu-sdk/wirecontract` (indirect: `github.com/eshu-hq/eshu-sdk/collector`).
- **Pull as needed — never add unused deps, never reinvent:** only add a module to `go.mod` when this repository actually needs that capability, and consume the canonical module instead of writing local substitutes:
  - OpenTelemetry, Prometheus, W3C trace propagation, canonical stderr JSON logs (sanitized OTEL SDK errors): `github.com/eshu-hq/eshu-sdk/otel` (`BootstrapService`, `BootstrapCollector`)
  - Collector stdio protocol, `cli`, `result`, paging, streaming, scope cursors, SSRF HTTP transport, URL/value redaction, conformance: `github.com/eshu-hq/eshu-sdk/collector` (and `eshu-sdk/collectorpack` for declarative HTTP packs)
  - Typed fact payloads, JSON Schemas, `StableID`, `docfacts`, fixtures: `github.com/eshu-hq/eshu-sdk/factschema`
  - Shared runtime/auth, truth, scope, query contracts, telemetry constants, `redact`, `exactdeadcode`: `github.com/eshu-hq/eshu-sdk/runtimecontract`
  - `{data, truth, error}` wire envelopes, `httpwire.EnvelopeMIME`, `resultshape`, `codegraph` DTOs: `github.com/eshu-hq/eshu-sdk/wirecontract` (never deprecated `eshu-sdk/apicontract`)
  - Pure-Go analysis engines (`cfg`, `taint`, `summary`, `valueflow`), fingerprints, TOML/manifest/Terraform classifiers & provider schemas: `github.com/eshu-hq/eshu-sdk/parsercontract`, `github.com/eshu-hq/eshu-sdk/terraformschema`
  - Full tree-sitter/HCL/IaC/Dockerfile/lockfile/SCIP parsing (requires CGO): `github.com/eshu-hq/eshu-parser`
  - Rule packs, extension registry index, alpha reducer plugins, `workflow.v1` protocol, local SQLite MCP stdio: `eshu-sdk/rulepack`, `eshu-sdk/registry`, `eshu-sdk/reducer`, `eshu-sdk/workflowv1`, `github.com/eshu-hq/eshu-mcp/localmcp`
- **Repo boundaries & enforcement:** Pure-Go (`CGO_ENABLED=0`) boundary: never import CGO `github.com/eshu-hq/eshu-parser`, `github.com/tree-sitter/*`, or `go-sitter-forest` directly; use pure-Go `eshu-sdk/parsercontract` / `eshu-sdk/terraformschema` when parser contracts or provider schemas are needed. Enforced mechanically by `shared_deps_boundary_test.go` (stdlib AST check banning deprecated `eshu-sdk/apicontract`, direct `go.opentelemetry.io/otel/exporters/*` or `sdk{metric,trace}.New*Provider` setup outside `eshu-sdk/otel`, direct `tree-sitter` / `go-sitter-forest` imports, and CGO `github.com/eshu-hq/eshu-parser` imports).
