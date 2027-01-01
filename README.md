# eshu-mcp

> **Start here:** New to Eshu? Start with the
> [Eshu overview and quickstart](https://github.com/eshu-hq/eshu) and the
> [Glossary](https://github.com/eshu-hq/eshu/blob/main/docs/public/glossary.md).
> Eshu is a self-hosted context graph; this repo is its MCP server.

`eshu-mcp` is the standalone Model Context Protocol (MCP) server deployed
alongside Eshu core in [`eshu-deploy`](https://github.com/eshu-hq/eshu-deploy).

It translates MCP tool calls into bounded HTTP reads against
[`eshu-api`](https://github.com/eshu-hq/eshu-api) and returns results in MCP
envelope shape. This repo owns the tool registry, protocol handling, and
dispatch; `eshu-api` owns data access and admission. `eshu-mcp` imports no
core storage packages and reaches `eshu-api` only over HTTP.

```mermaid
flowchart LR
    U[MCP client / editor] -->|Streamable HTTP or legacy SSE| M[eshu-mcp<br/>this repo]
    M -->|HTTP reads| C[eshu-api]
    C --> G[(PostgreSQL and Neo4j)]
```

## Capabilities

- **Hosted HTTP mode (`--transport http`, default):** As of **`v0.3.2`**,
  registers **230 read-only MCP tools** (226 advertised when
  `ESHU_MCP_QUERY_PROFILE=production`), serves Streamable HTTP (`2025-06-18`:
  `POST /mcp`, `DELETE /mcp`) alongside legacy HTTP+SSE (`2024-11-05`:
  `GET /sse`, `POST /mcp/message`), and supports `ESHU_MCP_TOOL_SURFACE=full`
  (default), `router` (`find_tool`, `call_tool`, `batch_call_tools`), or
  `core_router` (12 core tools plus the 3 router tools). Every call forwards
  the caller credential to `eshu-api`. Operational endpoints `/health`,
  `/healthz`, `/readyz`, and `/metrics` serve liveness, runtime counters,
  readiness, and Prometheus metrics.
- **Local SQLite stdio mode (`--transport stdio --local-sqlite`):** Serves
  local code-graph queries over stdio against a worktree's SQLite index with
  no `eshu-api` dependency and `stderr`-only logs. Also exported as the
  pure-Go [`localmcp`](localmcp/README.md) package (`CGO_ENABLED=0`).

## Is this the repo you want?

Use this repo to run the MCP server as its own process, work on tool
definitions or result shapes, or connect an editor or agent to Eshu over HTTP
or local stdio.

Use another repo when you want terminal commands
([`eshu-cli`](https://github.com/eshu-hq/eshu-cli)), the plain HTTP API
([`eshu-api`](https://github.com/eshu-hq/eshu-api)), ingestion or graph
storage ([`eshu`](https://github.com/eshu-hq/eshu)), or full-stack
deployment ([`eshu-deploy`](https://github.com/eshu-hq/eshu-deploy)).

## Quickstart

### Hosted HTTP mode

Prerequisites:

1. **Go 1.26.12** (see [go.mod](go.mod)) to build the binary.
2. **A running [`eshu-api`](https://github.com/eshu-hq/eshu-api)** backed by
   PostgreSQL and Neo4j. Every hosted tool call becomes an HTTP read against
   `--core-base-url`.
3. **A credential source.** HTTP mode refuses to start without one. Set a
   shared key (`ESHU_API_KEY`, shown below), a scoped-token file
   (`ESHU_SCOPED_TOKENS_FILE`), or OAuth discovery (`ESHU_AUTH_RESOURCE_URI`
   plus `ESHU_AUTH_AUTHORIZATION_SERVERS`). See
   [Auth setup](docs/guides/auth-setup.md) before sharing a deployment.

`eshu-api` listens on `:8080` by default, so bind `eshu-mcp` to a different
port such as `:8081`:

```bash
go build -o /tmp/eshu-mcp ./cmd/eshu-mcp
ESHU_API_KEY='change-me' /tmp/eshu-mcp \
  --addr :8081 \
  --core-base-url http://localhost:8080
curl -s http://localhost:8081/health
curl -s http://localhost:8081/healthz
curl -s http://localhost:8081/readyz
```

`--core-base-url` is required in HTTP mode; `--addr` sets the listen address
(default `:8080`). When `/health` returns `{"status":"ok"}`, `/healthz`
reports a non-zero tool count, and `/readyz` returns `200`, point your client
at `POST /mcp` with an `Authorization: Bearer <token>` header. See
[Configuration](docs/reference/configuration.md) for all flags and
environment variables.

### Local SQLite stdio mode

To query a local worktree SQLite code graph directly over stdio without
`eshu-api`:

```bash
/tmp/eshu-mcp --transport stdio --local-sqlite --worktree .
```

See [localmcp/README.md](localmcp/README.md) and
[Configuration](docs/reference/configuration.md) for `--surface`, `--shape`,
`--compact`, `--auto-index`, and `--indexer-binary` (`ESHU_LOCAL_INDEXER_BIN`).

## Connect your client

As of `v0.3.2`, `eshu-mcp` speaks **Streamable HTTP** (`2025-06-18`) as its
primary transport (`POST /mcp`, `DELETE /mcp`) and keeps legacy HTTP+SSE
(`2024-11-05`: `GET /sse`, `POST /mcp/message`). `GET /mcp` returns
`405 Method Not Allowed` with a JSON-RPC `-32600` error. Every request carries
`Authorization: Bearer <token>`.

The snippets below assume `eshu-mcp` listens on `localhost:8081`. Export your
token as `ESHU_MCP_TOKEN` first (for the local Quickstart above, `change-me`).
Each snippet references an environment variable or secret prompt so tokens
stay out of config files.

**Claude Code** (`.mcp.json` or `claude mcp add`):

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

**Antigravity** (`~/.gemini/antigravity/mcp_config.json`, opened from the MCP servers panel; uses `ESHU_API_KEY`):

```json
{
  "mcpServers": {
    "eshu": {
      "serverUrl": "http://localhost:8081/mcp",
      "headers": { "Authorization": "Bearer ${env:ESHU_API_KEY}" }
    }
  }
}
```

Config keys and env-var expansion vary across client versions; check your
client documentation if a snippet is rejected, and never commit raw tokens.
`eshu mcp setup` in `eshu-cli` can also generate client config (verify the
URL and port when using `--hosted` with a custom listen port).

## Documentation

| Guide | Contents |
| --- | --- |
| [Documentation index](docs/README.md) | Map of all repository docs |
| [Getting started](docs/getting-started/README.md) | Run the server and connect a client |
| [Guides](docs/guides/README.md) | Operating, auth setup, and troubleshooting |
| [Concepts](docs/concepts/README.md) | Ownership boundaries, request flow, surfaces, and result shapes |
| [Configuration reference](docs/reference/configuration.md) | CLI flags, environment variables, credentials, and response budgets |
| [Telemetry reference](docs/reference/telemetry.md) | `/metrics`, `/readyz`, `eshu_dp_mcp_*` metrics, spans, logs, and stdio purity |
| [Local stdio facade (`localmcp`)](localmcp/README.md) | Pure-Go local SQLite stdio package contract |
| [Architecture](docs/architecture/README.md) | Components, package layout, and stack |
| [Diagrams](docs/diagrams/README.md) | Architecture and sequence diagrams with text equivalents |
| [Operating: SSE session limits](docs/operations.md) | Session caps, refusal shape, and `/healthz` signals |
| [Release](docs/release.md) | Tags, container images, attestations, and digest checks |
| [Tool registry contract](contracts/tool-registry/v1/tools.json) | 232 registered tools in contract order with pinned read bounds |
| [Shared shapes](contracts/shared-shapes/v1/SHARED_SHAPES.md) | Wire shapes shared across Eshu surfaces |

## Canonical wire shapes

Shared wire and API contracts live in
[`eshu-sdk`](https://github.com/eshu-hq/eshu-sdk) (`wirecontract` and
`apicontract`). This server pins its tool registry in
[`contracts/tool-registry/v1/tools.json`](contracts/tool-registry/v1/tools.json)
and documents shared envelope shapes in
[Shared shapes](contracts/shared-shapes/v1/SHARED_SHAPES.md). When a shape
here disagrees with `eshu-sdk`, `eshu-sdk` wins and this repo re-pins.

## Related repos

- [eshu](https://github.com/eshu-hq/eshu) — core graph engine, docs ([MCP guide](https://github.com/eshu-hq/eshu/blob/main/docs/public/mcp/index.md), [Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md))
- [eshu-api](https://github.com/eshu-hq/eshu-api) — HTTP read API backed by PostgreSQL and Neo4j
- [eshu-cli](https://github.com/eshu-hq/eshu-cli) — CLI including `eshu mcp setup` (writes config for Claude Code, Cursor, VS Code, Codex, and Antigravity)
- [eshu-deploy](https://github.com/eshu-hq/eshu-deploy) — full-stack deployment manifests

## Development

```bash
make ci
python3 scripts/check-parity.py
```

`make ci` runs `vet`, `lint`, `fmt`, `tidy`, `cap` (500-line `.go` file cap),
`build`, `test`, and `race`. It requires Go 1.26.12 and `golangci-lint`
v2.13.0.

## Contributing, security, and license

See [CONTRIBUTING.md](CONTRIBUTING.md) for local gates and CI lanes. Licensed
under MIT; see [LICENSE](LICENSE). Report security issues privately through
[GitHub Private Vulnerability Reporting](https://github.com/eshu-hq/eshu/security/advisories/new)
and see the [organization security policy](https://github.com/eshu-hq/.github/blob/main/SECURITY.md).
Do not open public issues for vulnerabilities, and never commit credentials.
