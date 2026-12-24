# eshu-mcp

Status: pre-release. You can build and run it today, but don't treat it
as the final production setup yet.

`eshu-mcp` lets AI assistants use Eshu as tools. MCP (Model Context
Protocol) is the standard way assistants call tools, where a tool is one
named action like "find this code" or "list repositories". Eshu maps
code and cloud systems into a graph, and this server puts that map
behind MCP over HTTP: your assistant calls a tool, we turn it into a
read against the Eshu core, and the result comes back in MCP shape. This
repo owns the tool registry, the protocol handling, and dispatch. The
core owns the data and decides who's allowed in. We import no core
storage code and reach the core only over HTTP.

```mermaid
flowchart LR
    U[AI assistant / MCP client] -->|MCP over HTTP + SSE| M[eshu-mcp<br/>this repo]
    M -->|HTTP reads| C[Eshu core]
    C --> G[(Graph and durable stores)]
```

In short: your client connects here, lists tools, and calls one. By
default the server exposes a 2-tool router (`find_tool` and `call_tool`)
in front of all 228 read-only tools so assistants stay within context
budgets. We forward your credential to the core with each call, and the
core has the final say on access.

## Is this the repo you want?

Use it to run the MCP server as its own process, to work on tool
definitions or result shapes, or to connect an editor or agent to Eshu
over HTTP.

Skip it when you want terminal commands (use `eshu-cli`), the plain HTTP
API (use `eshu-api` or the core), changes to stored data or access rules
(the core again), or one command for the whole stack (see
[eshu-deploy](https://github.com/eshu-hq/eshu-deploy)).

## Quickstart

Before you start, you need three things in place:

1. **Go 1.26.12** (see `go.mod`) to build the server.
2. **A running Eshu core HTTP backend** (the Eshu API/core read
   surface). This server holds no data of its own: every tool call
   becomes an HTTP read against the core given by `--core-base-url`,
   so with no reachable core there is nothing to serve.
3. **A credential.** The server refuses to start with no credential
   source. Pick one of the three documented options — a shared key
   (`ESHU_API_KEY`, used below), a per-caller bearer token forwarded to
   the core, or OIDC token verification — and see
   [Auth setup](docs/guides/auth-setup.md) before you deploy anything
   shared.

The shared key below is the simplest of the three credential options.

```bash
go build -o /tmp/eshu-mcp ./cmd/eshu-mcp
ESHU_API_KEY='change-me' /tmp/eshu-mcp --core-base-url http://localhost:8080
curl -s http://localhost:8080/health
curl -s http://localhost:8080/healthz
```

`--core-base-url` is required, and with no credential source set the
server refuses to start. That refusal is deliberate.
[Configuration](docs/reference/configuration.md) walks through your options. When
`/health` answers `{"status":"ok"}` and `/healthz` shows a non-zero
tool count, point your client at `GET /sse` and `POST /mcp/message`
with an `Authorization: Bearer <token>` header on both.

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
| [Tool registry contract](contracts/tool-registry/v1/tools.json) | The 228 tools, in contract order, with pinned read bounds |
| [Shared shapes](contracts/shared-shapes/v1/SHARED_SHAPES.md) | Wire shapes shared with the other Eshu surfaces |

Maintainer extraction and parity records live under
[docs/internal/](docs/internal/README.md) and stay out of the public
navigation above.

## Canonical wire shapes

The canonical source of truth for HTTP/API and MCP wire shapes is
**Eshu core** (`eshu-hq/eshu`): `go/internal/query/querycontract` for
HTTP API envelopes, truth, freshness, and profiles, and
`go/internal/mcp/contract/` plus `go/internal/mcp/result/shape/` for
MCP shapes.

This repo and its siblings publish pinned mirrors of that source —
they do not redefine it:

- `eshu-mcp` (this repo, `contracts/shared-shapes/v1`) publishes the
  pinned MCP shared-shapes reference mirror (per arbiter ruling
  `eshu-hq/eshu#9498`, not the upstream Go definition).
- `eshu-sdk` (`wirecontract` / `apicontract`) publishes the pinned Go
  client mirror.
- `eshu-api` is the HTTP API server implementation serving
  core-derived OpenAPI/contract mirrors.

When a shape here disagrees with core, core wins and the mirror is
re-pinned at the new source commit.

## Related repos

[eshu](https://github.com/eshu-hq/eshu) holds the core (see the
[MCP guide](https://github.com/eshu-hq/eshu/blob/main/docs/public/mcp/index.md) and the 31-repo
[Repository Map](https://github.com/eshu-hq/eshu/blob/main/REPOSITORIES.md)).
[eshu-api](https://github.com/eshu-hq/eshu-api) is the HTTP front door,
[eshu-cli](https://github.com/eshu-hq/eshu-cli) is the command line (its
`mcp setup` command writes config for Claude Code, Cursor, VS Code, and
Codex), and [eshu-deploy](https://github.com/eshu-hq/eshu-deploy) runs
the full stack.

## Development

`make ci` runs the same checks as CI (vet, lint, fmt, tidy, cap, build,
test, race). It needs `golangci-lint` v2.12.2, and Go files stay at or
under 500 lines.

## Contributing, security, and license

See [CONTRIBUTING.md](CONTRIBUTING.md) for the local checks. The license is MIT; see [LICENSE](LICENSE). Report security problems privately through [GitHub Private Vulnerability Reporting](https://github.com/eshu-hq/eshu/security/advisories/new); see the [organization security policy](https://github.com/eshu-hq/.github/blob/main/SECURITY.md). Do not open a public issue for a vulnerability. And never commit credentials.
