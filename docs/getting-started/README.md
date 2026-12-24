# Getting started with eshu-mcp

Fastest path from nothing to a connected MCP client.

## Before you start

You need three things in place first:

1. **Go 1.26.12** (see `go.mod`) to build the server.
2. **A running Eshu core HTTP backend** (the Eshu API/core read
   surface). This server holds no data of its own: every tool call
   becomes an HTTP read against the core given by `--core-base-url`,
   so start the core first (or point at one you already run).
3. **A credential.** The server refuses to start with no credential
   source. The shared key below (`ESHU_API_KEY`) is the simplest of
   the three options; the others are a per-caller bearer token
   forwarded to the core and OIDC token verification. Read
   [Auth setup](../guides/auth-setup.md) before deploying anything
   shared.

## 1. Build and run

```bash
go build -o /tmp/eshu-mcp ./cmd/eshu-mcp
ESHU_API_KEY='change-me' /tmp/eshu-mcp --core-base-url http://localhost:8080
```

Two things will stop the boot, both on purpose: `--core-base-url` is
required, and with no credential source set at all the server refuses
to start. That refusal is deliberate — an HTTP service with no
credential posture would otherwise start wide open and say nothing.
[Auth setup](../guides/auth-setup.md) walks through your options.

## 2. Check it's alive

```bash
curl -s http://localhost:8080/health
curl -s http://localhost:8080/healthz
```

You're up when `/health` answers `{"status":"ok"}` and `/healthz`
shows a non-zero tool count.

## 3. Connect your client

Point your MCP client at Streamable HTTP `2025-06-18` (`POST/DELETE/GET /mcp`,
supporting `MCP-Protocol-Version`, `Mcp-Session-Id`, `outputSchema`, and
SSE `notifications/progress`) or legacy `2024-11-05` HTTP+SSE (`GET /sse`
and `POST /mcp/message`), with an `Authorization: Bearer <token>` header
on every request. (`eshu mcp setup` in `eshu-cli` will generate this config
for you, env-var reference included.)

Your first calls will be `initialize`, then `tools/list`, then a
`tools/call` — the full trip is told in
[Request story](../concepts/request-story.md) and drawn in
[Diagrams](../diagrams/README.md).

## Where next?

- [Operate](../guides/operate.md) — image or binary, health, logs,
  shutdown, and the SSE session limits.
- [Auth setup](../guides/auth-setup.md) — the three credential options,
  step by step.
- [Troubleshoot](../guides/troubleshoot.md) — every startup refusal,
  decoded.
