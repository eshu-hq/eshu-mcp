# eshu-mcp

> **Start here:** New to Eshu? Start with the
> [Eshu overview and quickstart](https://github.com/eshu-hq/eshu) and the
> [Glossary](https://github.com/eshu-hq/eshu/blob/main/docs/public/glossary.md).
> Eshu is a self-hosted context graph; this repo is its MCP server.

`eshu-mcp` is the standalone MCP server deployed alongside Eshu core in
live [`eshu-deploy`](https://github.com/eshu-hq/eshu-deploy) deployments.

It lets AI assistants use Eshu as tools. MCP (Model Context
Protocol) is the standard way assistants call tools, where a tool is one
named action like "find this code" or "list repositories". Eshu maps
code and cloud systems into a graph, and this server puts that map
behind MCP over HTTP: your assistant calls a tool, we turn it into a
read against [`eshu-api`](https://github.com/eshu-hq/eshu-api), and the
result comes back in MCP shape. This repo owns the tool registry, the
protocol handling, and dispatch. `eshu-api` owns the data access and
decides who's allowed in. We import no storage code and reach `eshu-api`
only over HTTP.

```mermaid
flowchart LR
    U[AI assistant / MCP client] -->|Streamable HTTP, or legacy SSE| M[eshu-mcp<br/>this repo]
    M -->|HTTP reads| C[eshu-api]
    C --> G[(PostgreSQL and Neo4j)]
```

In short: your client connects here, lists tools, and calls one. On
**`eshu-mcp` `main` (source build / next release)**, the server registers
**228 read-only MCP tools** (224 are advertised when
`ESHU_MCP_QUERY_PROFILE=production` is set, which hides four experimental
code-divergence tools; with the default empty profile, all 228 are
advertised) and serves Streamable HTTP (`POST /mcp`, `DELETE /mcp`) alongside
legacy HTTP+SSE. It defaults to the **`full`** tool surface
(`ESHU_MCP_TOOL_SURFACE=full`), which advertises every tool. To keep an
assistant's context small, switch to `router` (3 tools on `main`: `find_tool`,
`call_tool`, and `batch_call_tools`) or `core_router` (a core subset plus
the router tools). By contrast, the latest tagged release **`v0.2.18`** serves
HTTP+SSE (`GET /sse`, `POST /mcp/message`) with **180 tools** and a **2-tool
router** (`find_tool`, `call_tool`). We forward your credential to `eshu-api`
with each call, and `eshu-api` has the final say on access.

## Is this the repo you want?

Use it to run the MCP server as its own process, to work on tool
definitions or result shapes, or to connect an editor or agent to Eshu
over HTTP.

Skip it when you want terminal commands (use `eshu-cli`), the plain HTTP
API (use `eshu-api`), changes to stored data or ingestion (the `eshu`
core), or one command for the whole stack (see
[eshu-deploy](https://github.com/eshu-hq/eshu-deploy)).

## Quickstart

Before you start, you need three things in place:

1. **Go 1.26.12** (see `go.mod`) to build the server.
2. **A running [`eshu-api`](https://github.com/eshu-hq/eshu-api)** (the
   Eshu HTTP API, itself backed by PostgreSQL and Neo4j). This server
   holds no data of its own: every tool call becomes an HTTP read
   against the API given by `--core-base-url`, so with no reachable
   `eshu-api` there is nothing to serve.
3. **A credential.** The server refuses to start with no credential
   source. Pick one of the three documented options — a shared key
   (`ESHU_API_KEY`, used below), a per-caller bearer token forwarded to
   `eshu-api`, or OIDC token verification — and see
   [Auth setup](docs/guides/auth-setup.md) before you deploy anything
   shared.

The shared key below is the simplest of the three credential options.

`eshu-api` listens on `:8080` by default, so bind `eshu-mcp` to a
different port. This example puts `eshu-mcp` on `:8081`:

```bash
go build -o /tmp/eshu-mcp ./cmd/eshu-mcp
ESHU_API_KEY='change-me' /tmp/eshu-mcp \
  --addr :8081 \
  --core-base-url http://localhost:8080
curl -s http://localhost:8081/health
curl -s http://localhost:8081/healthz
```

`--core-base-url` is required and points at `eshu-api` (`:8080` above);
`--addr` is where `eshu-mcp` itself listens. With no credential source
set the server refuses to start. That refusal is deliberate.
[Configuration](docs/reference/configuration.md) walks through your
options. When `/health` answers `{"status":"ok"}` and `/healthz` shows a
non-zero tool count, point your client at `POST /mcp` with an
`Authorization: Bearer <token>` header.

## Connect your client

On **`eshu-mcp` `main` (source build / next release)**, `eshu-mcp` speaks
**Streamable HTTP** (`2025-06-18`) as its primary transport: `POST /mcp` to
send requests and `DELETE /mcp` to end a session. Legacy HTTP+SSE
(`2024-11-05`) stays available as `GET /sse` plus `POST /mcp/message`.
`GET /mcp` is not offered: it answers `405 Method Not Allowed` with a
JSON-RPC `-32600` error. Every request carries
`Authorization: Bearer <token>`.

> **Tagged release `v0.2.18`:** If you are running the latest tagged release
> **`v0.2.18`** (including pinned container images) instead of building from
> `main`, connect over **HTTP+SSE** (`GET /sse` and `POST /mcp/message`) —
> Streamable HTTP (`POST /mcp`, `DELETE /mcp`), the 228-tool catalog (224
> under `ESHU_MCP_QUERY_PROFILE=production`), and the 3-tool router
> (`find_tool`, `call_tool`, `batch_call_tools`) apply to `main` (next
> release), whereas `v0.2.18` ships 180 tools and the 2-tool router
> (`find_tool`, `call_tool`).

The snippets below assume `eshu-mcp` runs on `localhost:8081`. Export the
token as `ESHU_MCP_TOKEN` first (if you followed the local Quickstart above,
that is the shared key, `change-me`). Claude Code, Cursor, and Antigravity
use an environment-variable reference; VS Code prompts for the token
through an input reference. Either way, no secret lands in a config file.

**Claude Code** (`.mcp.json` in your project, or via `claude mcp add`):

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

**Cursor** (`.cursor/mcp.json`):

```json
{
  "mcpServers": {
    "eshu": {
      "url": "http://localhost:8081/mcp",
      "headers": { "Authorization": "Bearer ${env:ESHU_MCP_TOKEN}" }
    }
  }
}
```

**VS Code** (`.vscode/mcp.json`):

```json
{
  "inputs": [
    {
      "type": "promptString",
      "id": "eshu-mcp-token",
      "description": "Eshu MCP token",
      "password": true
    }
  ],
  "servers": {
    "eshu": {
      "type": "http",
      "url": "http://localhost:8081/mcp",
      "headers": { "Authorization": "Bearer ${input:eshu-mcp-token}" }
    }
  }
}
```

**Antigravity** (`~/.gemini/config/mcp_config.json`). Antigravity speaks
Streamable HTTP only, so point `url` at `/mcp`, not `/sse`:

```json
{
  "mcpServers": {
    "eshu": {
      "url": "http://localhost:8081/mcp",
      "headers": { "Authorization": "Bearer ${ESHU_MCP_TOKEN}" }
    }
  }
}
```

Config keys and environment-variable expansion differ between clients and
versions, so check your client's MCP documentation if a snippet is
rejected, and never paste a raw token into a shared config file.
`eshu mcp setup` in `eshu-cli` can also generate client config, but
`eshu mcp setup --hosted` currently has URL/port issues and lacks
`--platform antigravity`
([`eshu-hq/eshu#13284`](https://github.com/eshu-hq/eshu/issues/13284)), so
prefer the inline client snippets above until `#13284` lands.

## Documentation

| Guide | What you will find |
| --- | --- |
| [Documentation index](docs/README.md) | The map of every page below |
| [Getting started](docs/getting-started/README.md) | Run the server and connect your first client |
| [Guides](docs/guides/README.md) | Operate, auth setup, and troubleshooting, step by step |
| [Concepts](docs/concepts/README.md) | Where this sits, how a tool call travels, surfaces and result shapes |
| [Configuration reference](docs/reference/configuration.md) | Every flag and env var, and the three ways to give it a credential |
| [Architecture](docs/architecture/README.md) | Place in Eshu, components, and stack |
| [Diagrams](docs/diagrams/README.md) | Every diagram, with captions and text versions |
| [Operating: SSE session limits](docs/operations.md) | Session caps, refusal shape, and what to watch — read before a shared-key deploy |
| [Release](docs/release.md) | Tags, images, and how to check a published digest |
| [Tool registry contract](contracts/tool-registry/v1/tools.json) | The 228 registered tools, in contract order, with pinned read bounds |
| [Shared shapes](contracts/shared-shapes/v1/SHARED_SHAPES.md) | Wire shapes shared with the other Eshu surfaces |

## Canonical wire shapes

Shared wire and API contracts live in
[`eshu-sdk`](https://github.com/eshu-hq/eshu-sdk) (`wirecontract` and
`apicontract`). The MCP tool registry for this server is pinned in
[`contracts/tool-registry/v1/tools.json`](contracts/tool-registry/v1/tools.json),
and the shared result and tool shapes are described in
[Shared shapes](contracts/shared-shapes/v1/SHARED_SHAPES.md).
[`eshu-api`](https://github.com/eshu-hq/eshu-api) serves the HTTP API that
this server reads from. When a shape here disagrees with `eshu-sdk`,
`eshu-sdk` wins and this repo re-pins.

## Related repos

[eshu](https://github.com/eshu-hq/eshu) holds the core (see the
[MCP guide](https://github.com/eshu-hq/eshu/blob/main/docs/public/mcp/index.md) and the
[Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md)).
[eshu-api](https://github.com/eshu-hq/eshu-api) is the HTTP front door
this server reads from,
[eshu-cli](https://github.com/eshu-hq/eshu-cli) is the command line (its
`mcp setup` command writes config for Claude Code, Cursor, VS Code, and
Codex), and [eshu-deploy](https://github.com/eshu-hq/eshu-deploy) runs
the full stack.

## Development

`make ci` runs the same checks as CI (vet, lint, fmt, tidy, cap, build,
test, race). It needs `golangci-lint` v2.13.0, and Go files stay at or
under 500 lines.

## Contributing, security, and license

See [CONTRIBUTING.md](CONTRIBUTING.md) for the local checks. The license is MIT; see [LICENSE](LICENSE). Report security problems privately through [GitHub Private Vulnerability Reporting](https://github.com/eshu-hq/eshu/security/advisories/new); see the [organization security policy](https://github.com/eshu-hq/.github/blob/main/SECURITY.md). Do not open a public issue for a vulnerability. And never commit credentials.
