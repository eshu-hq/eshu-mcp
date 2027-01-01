# Reference: configuring eshu-mcp

In hosted HTTP mode (`--transport http`, the default), `--core-base-url` and
a credential source are required; everything else has a default. Local SQLite
stdio mode (`--transport stdio --local-sqlite`) queries a local worktree
index without `eshu-api`. For a credential walkthrough, see
[Auth setup](../guides/auth-setup.md).

| Setting | Required | Default | What it does |
| --- | --- | --- | --- |
| `--addr` | No | `:8080` | Address and port to listen on in HTTP mode |
| `--core-base-url` | HTTP mode | none | `eshu-api` origin, for example `https://eshu-api:8443` |
| `--transport` | No | `http` | MCP transport: `http` or `stdio` (overrides `ESHU_MCP_TRANSPORT`) |
| `--local-sqlite` | Stdio mode | `false` | Serve local SQLite code-graph queries over stdio (requires `--transport stdio`) |
| `--worktree` | No | cwd root | Worktree directory for `--local-sqlite` |
| `--surface` | No | `core_router` | Local stdio tool surface: `core_router`, `router`, or `full` |
| `--shape` | No | `structured` | Local stdio result shape: `structured` or `dual` |
| `--compact` | No | `true` | Compact text summaries and JSON in local stdio mode |
| `--auto-index` | No | `true` | Refresh missing or stale local SQLite index before tool calls |
| `--indexer-binary` | No | auto | Indexer binary for `--auto-index` (defaults to `ESHU_LOCAL_INDEXER_BIN`, `eshu-local` on `PATH`, else `eshu`) |
| `ESHU_API_KEY` (env) | One of three* | empty | Shared key. Everyone who presents it shares one identity |
| `ESHU_SCOPED_TOKENS_FILE` (env) | One of three* | empty | Path to the scoped-token file |
| `ESHU_AUTH_RESOURCE_URI` (env) | One of three* | empty | OAuth resource URI. Pairs with the issuers below |
| `ESHU_AUTH_AUTHORIZATION_SERVERS` (env) | No | empty | Space-separated issuer URLs for OAuth discovery |
| `ESHU_AUTH_RESOURCE_DOCUMENTATION` (env) | No | empty | Copied into the discovery document as-is |
| `ESHU_AUTH_PREREGISTERED_CLIENT_ID` (env) | No | empty | Copied into the discovery document as-is |
| `ESHU_MCP_ALLOW_UNAUTHENTICATED` (env) | No | off | Truthy (`1`, `true`, `t`, `yes`, `y`, `on`) starts HTTP mode with no edge check. Local use only |
| `ESHU_MCP_TRANSPORT` (env) | No | `http` | `http` or `stdio` (stdio requires `--local-sqlite`) |
| `ESHU_LOCAL_INDEXER_BIN` (env) | No | auto | Default indexer binary for `--auto-index` when `--indexer-binary` is unset |
| `ESHU_MCP_TOOL_SURFACE` (env) | No | `full` | `full`, `router`, or `core_router`. Controls what HTTP `tools/list` advertises |
| `ESHU_MCP_RESULT_SHAPE` (env) | No | `dual` | `dual` or `structured`. Controls the HTTP tool-result layout |
| `ESHU_MCP_QUERY_PROFILE` (env) | No | empty | Exactly `production` hides the production-hidden tools |
| `ESHU_MCP_RESPONSE_BYTE_BUDGET` (env) | No | `65536` | Max serialized MCP tool-result wire bytes (64 KiB default). Positive whole number |
| `ESHU_MCP_MAX_SSE_SESSIONS_PER_PRINCIPAL` (env) | No | `32` | Open SSE sessions per identity. Positive whole number |
| `ESHU_MCP_MAX_SSE_SESSIONS_TOTAL` (env) | No | `2048` | Open SSE sessions for the whole process. Positive whole number |

*Set at least one of the three, or the escape hatch. Keys travel by
env only, never by flag, so they stay out of process listings.

The simplest working setup:

```bash
ESHU_API_KEY='change-me' /tmp/eshu-mcp \
  --addr :8081 \
  --core-base-url http://localhost:8080
```

## Picking a credential source

With none of the three set, startup fails with an error that names
your options. That's the server protecting you from yourself: an HTTP
service with no credential posture would otherwise start wide open and
say nothing.

- The shared key (`ESHU_API_KEY`) is the easy path. Callers present it
  as a Bearer token and share one identity, which also means they
  share one SSE session allowance. Fine for a small team, worth
  reading [Operating: SSE session limits](../operations.md) before you
  hand it to a big one.
- A scoped-token file (`ESHU_SCOPED_TOKENS_FILE`) gives callers their
  own tokens and identities.
- OAuth (`ESHU_AUTH_RESOURCE_URI` plus
  `ESHU_AUTH_AUTHORIZATION_SERVERS`) turns on discovery at
  `/.well-known/oauth-protected-resource` and lets the edge verify
  Bearer JWTs itself. Discovery only counts as enabled when the
  resource URI is valid and at least one issuer is set. If an issuer
  URL uses plain HTTP outside loopback, startup logs a warning,
  because its signing keys then travel unauthenticated. Prefer
  `https`.

Whichever you pick, remember the division of labour: the edge forwards
the caller's credential to the core on every dispatch, and the core
stays in charge of admission. Edge checks turn bad callers away early.
They don't replace the core's call. The escape hatch,
`ESHU_MCP_ALLOW_UNAUTHENTICATED=true`, skips the edge check for local
or loopback work and logs a warning at startup so you can't set it by
accident and forget. Never expose this port publicly with it set.

Your client sends its credential as `Authorization: Bearer <token>` on
every request: `POST /mcp` and `DELETE /mcp` for Streamable HTTP (the
primary transport), or `GET /sse` and `POST /mcp/message` for legacy
SSE. Store the URL and header in
your client's own config format, and use an env-var reference for the
token if your client supports one. Don't paste raw secrets into shared
config files. (`eshu mcp setup` in `eshu-cli` will generate this
config for you, env-var reference included.)

## Surfaces, shapes, and profiles

These three knobs shape what clients see, and all three fail fast on a
typo rather than falling back silently:

- `ESHU_MCP_TOOL_SURFACE` takes `full` (the default; all 232 registered
  tools advertised, 228 under the `production` profile),
  `router` (just the three router tools: `find_tool`, `call_tool`, and
  `batch_call_tools`), or `core_router` (12 core tools plus the 3 router
  tools). Matching is case-insensitive. Direct
  calls to registered tools work on every surface.
- `ESHU_MCP_RESULT_SHAPE` takes `dual` or `structured`,
  case-insensitive. `dual` sends text plus structured content;
  `structured` sends one text summary plus structured content.
- `ESHU_MCP_QUERY_PROFILE` only reacts to the exact value `production`
  (surrounding spaces are trimmed, case is not forgiven). That hides
  the production-hidden tools. Anything else keeps the full list.

`ESHU_MCP_TRANSPORT` (or `--transport`) selects `http` (default) or `stdio`.
`stdio` requires `--local-sqlite` and serves local SQLite code-graph queries
over `stdin`/`stdout` with logs strictly on `stderr`; passing `--local-sqlite`
with `http`, or `stdio` without `--local-sqlite`, fails at startup.

The two SSE limits are covered properly, with the shared-key maths, in
[Operating: SSE session limits](../operations.md). Short version:
leave them alone until `/healthz` tells you not to.

## Response budgets

Two limits guard a dispatch, in order, and `TestDispatchBudgetsStayAligned`
pins the default MCP wire budget below the raw HTTP read cap:

1. The raw HTTP read cap (`DefaultResponseByteBudget` = 256 KiB in
   `internal/readcontract`, raised automatically when
   `ESHU_MCP_RESPONSE_BYTE_BUDGET` is larger) guards the wire bytes read
   from core before parsing. Keeping the raw cap at 256 KiB allows larger
   core replies to be read so universal `fields` projection and generic
   offset auto-paging can shrink them before the MCP wire guard fires.
   When a core body exceeds the raw cap, the read fails before parsing and
   the caller gets `mcp_response_over_budget` reporting at least cap + 1,
   never echoing the body.
2. The MCP wire render budget (`defaultToolResponseByteBudget` = 64 KiB /
   65,536 bytes in `internal/dispatch`, configurable via
   `ESHU_MCP_RESPONSE_BYTE_BUDGET`) guards every serialized `tools/call`
   result, including router tools and `batch_call_tools` aggregate
   responses. Before sizing, optional universal `fields` projection
   (`[]string`, up to 64 dot-paths) shrinks rows and buckets while
   preserving pagination and truth metadata (stripped before core HTTP
   routing). If the rendered result still exceeds the budget:
   - Under `dual` shape (or a two-copy router answer), dropping the
     duplicate copy is tried first.
   - If still over budget and the response is provably offset-paged (the
     schema declares `offset`, the selected route forwards `offset`, and
     `internal/resultpage` identifies the row collection) — or is one of
     the legacy code/content search tools — generic offset auto-paging
     trims it to the largest page of whole rows that fits and attaches
     `budget_page`, `next_offset`, and `response_hints` (including
     `recommended_next_calls` preserving `fields`).
   - Otherwise, `mcp_response_over_budget` replaces the result
     (`batch_call_tools` first evicts its largest item(s) to fit the
     configured aggregate budget before returning a whole-batch error).
