# Getting started with eshu-mcp

Fastest path from nothing to a connected MCP client. New to Eshu itself?
Start with the [Eshu overview and quickstart](https://github.com/eshu-hq/eshu)
and the [Glossary](https://github.com/eshu-hq/eshu/blob/main/docs/public/glossary.md).

## Before you start

You need three things in place first:

1. **Go 1.26.12** (see `go.mod`) to build the server.
2. **A running [`eshu-api`](https://github.com/eshu-hq/eshu-api)** (the
   Eshu HTTP API, backed by PostgreSQL and Neo4j). This server holds no
   data of its own: every tool call becomes an HTTP read against the
   API given by `--core-base-url`, so start `eshu-api` first (or point
   at one you already run).
3. **A credential.** The server refuses to start with no credential
   source. The shared key below (`ESHU_API_KEY`) is the simplest of
   the three options; the others are a per-caller bearer token
   forwarded to `eshu-api` and OIDC token verification. Read
   [Auth setup](../guides/auth-setup.md) before deploying anything
   shared.

## 1. Build and run

```bash
go build -o /tmp/eshu-mcp ./cmd/eshu-mcp
ESHU_API_KEY='change-me' /tmp/eshu-mcp \
  --addr :8081 \
  --core-base-url http://localhost:8080
```

`eshu-api` listens on `:8080` by default, and so does `eshu-mcp` unless
you override it, so the two would collide on one machine. `--addr :8081`
moves `eshu-mcp` to its own port, while `--core-base-url` keeps pointing
at `eshu-api` on `:8080`.

Two things will stop the boot, both on purpose: `--core-base-url` is
required, and with no credential source set at all the server refuses
to start. That refusal is deliberate — an HTTP service with no
credential posture would otherwise start wide open and say nothing.
[Auth setup](../guides/auth-setup.md) walks through your options.

## 2. Check it's alive

```bash
curl -s http://localhost:8081/health
curl -s http://localhost:8081/healthz
```

You're up when `/health` answers `{"status":"ok"}` and `/healthz`
shows a non-zero tool count.

## 3. Connect your client

When built from **`eshu-mcp` `main` (source build / next release)**, point
your MCP client at Streamable HTTP `2025-06-18` (`POST /mcp` and
`DELETE /mcp`, supporting `MCP-Protocol-Version`, `Mcp-Session-Id`,
`outputSchema`, and `notifications/progress`) or at legacy `2024-11-05`
HTTP+SSE (`GET /sse` and `POST /mcp/message`), with an
`Authorization: Bearer <token>` header on every request. `GET /mcp` is
not offered; it answers `405` with a JSON-RPC `-32600` error. If you are
running the latest tagged release **`v0.2.18`** instead of `main`, use
HTTP+SSE (`GET /sse` and `POST /mcp/message`) — `v0.2.18` serves 180 tools
with a 2-tool router (`find_tool`, `call_tool`). For example, with
`eshu-mcp` built from `main` on `:8081`:

```json
{
  "mcpServers": {
    "eshu": {
      "type": "http",
      "url": "http://localhost:8081/mcp",
      "headers": { "Authorization": "Bearer ${ESHU_MCP_TOKEN}" }
    }
  }
}
```

The [README](../../README.md#connect-your-client) has ready-to-copy snippets
for Claude Code, Cursor, VS Code, and Antigravity. (`eshu mcp setup` in
`eshu-cli` can also generate client config, but `eshu mcp setup --hosted`
currently has URL/port issues and lacks `--platform antigravity` — see
[`eshu-hq/eshu#13284`](https://github.com/eshu-hq/eshu/issues/13284) — so
prefer the inline client snippets in the README until `#13284` lands.)

On **`eshu-mcp` `main` (source build / next release)**, the server registers
228 read-only tools (224 advertised under `ESHU_MCP_QUERY_PROFILE=production`)
and advertises all of them by default (`ESHU_MCP_TOOL_SURFACE=full`). Set
`router` to advertise only the 3-tool router (`find_tool`, `call_tool`,
`batch_call_tools`). Tagged release **`v0.2.18`** serves 180 tools and a
2-tool router (`find_tool`, `call_tool`) over HTTP+SSE (`GET /sse`,
`POST /mcp/message`).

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
