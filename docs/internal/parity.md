# Parity

> Moved to `docs/internal/` during the public-launch docs cleanup. Historical
> extraction and reseed logs (173 -> 232 tools) are preserved in git history,
> and active contract invariants are pinned in `scripts/check-parity.py` and
> `contracts/tool-registry/v1/tools.json`.

Live parity summary and active edge-contract rules for the versioned `v1`
tool-contract surface.

## Method

Verbatim artifacts are compared byte-for-byte against the source commit with
`cmp` and `sha256sum`. The derived registry surface is compared name-by-name
and position-by-position against the source census via an independent
re-extraction. In-repo invariants are enforced on every change by
`scripts/check-parity.py`, which also runs in-memory negative controls (deleted
catalog row, corrupt cost, missing tool titles, missing `fields` property) so a
blind validator fails closed.

## Current contract surface and invariants

Live pins enforced by `scripts/check-parity.py` on the `v1` contract:

| Surface | Pinned value | Source of truth |
| --- | --- | --- |
| Contract version | `v1` | `contracts/tool-registry/v1/tools.json`, `tool_definitions.json` |
| Registry tool count | `232` unique tools (`registry.tool_count`, `tool_order`, `census_count_constant`) | `contracts/tool-registry/v1/tools.json` |
| Router tool count | `3` tools (`find_tool`, `call_tool`, `batch_call_tools`) | `contracts/tool-registry/v1/tool_definitions.json` |
| Ordering pins | First `find_code`; `list_service_api_endpoints` and `list_service_downstream_consumers` at `117-118`; prior census tail at `169-172` (`list_runtime_version_declarations`, `search_dockerfile_installs`, `search_php_configuration`, `list_ssm_host_inventory`); appended parity overlays at `173-231` ending with the rule-pack overlay (`list_rule_packs`, `describe_rule_pack`) | `contracts/tool-registry/v1/tools.json` |
| Base source commit | `21101490edc904cc23f932a26ce32d2215a62ccd` (`github.com/eshu-hq/eshu`) plus deterministic post-pin overlays in `scripts/seed/parity_overlays*.py` | `contracts/tool-registry/v1/tools.json`, `scripts/seed/render.py` |
| Ownership map | Verbatim copy of `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md`, SHA-256 `78194dd44405557de9298c329fecfb1f41249f4f9dbc0128395cd27e8d080807` | [source/CUTOVER_OWNERSHIP.md](source/CUTOVER_OWNERSHIP.md) |
| Envelope MIME | `application/eshu.envelope+json` | `contracts/tool-registry/v1/tools.json` |
| Dispatch bounds | Default timeout `30s`, default response byte budget `65536` bytes | `contracts/tool-registry/v1/tools.json` |
| Router surface and limits | `find_tool`, `call_tool`, `batch_call_tools`; `default_limit: 5`, `max_limit: 10`, `max_batch_calls: 5` | `contracts/tool-registry/v1/tools.json`, `internal/router/tools.go` |
| Router catalog | `232` rows (one per ordered tool), closed-set `cost` (`low`, `moderate`, `high`), `42` canonical marks, non-empty `intents` of at most `8` phrases | `contracts/tool-registry/v1/tool_definitions.json` |
| Titles and universal `fields` | Every tool in `registry_tools` and `router_tools` carries a non-empty `title` and declares the universal `fields` array property | `contracts/tool-registry/v1/tool_definitions.json` |

## Re-running verification

Run the contract-parity suite (mirrors `.github/workflows/contract-parity.yml`):

```bash
python3 scripts/check-parity.py
python3 -B scripts/test_check_parity.py
python3 -B scripts/seed/test_render.py
git diff --check
```

Run the Go contract, schema-vs-handler, route-sweep, router-validation, and
wire tests:

```bash
go test ./... -count=1
```

Cross-repo byte-parity re-verification and re-rendering from fresh source facts
require a `github.com/eshu-hq/eshu` checkout and `scripts/seed/render.py`.

## Selector precedence and decision table

Tool descriptions state, per family, which selector wins and when to choose one
repository tool over another. The recorded contract rule is: reject conflicting
selectors, accept identical or agreeing values, and keep first-wins only where
it is already pinned.

- **Service selectors** (`get_service_story`, `list_service_api_endpoints`,
  `list_service_downstream_consumers`, `get_service_intelligence_report`):
  `service_id` > `workload_id` > `service_name`, first-wins (already pinned by
  `TestListServiceAPIEndpointsSelectorPrecedence` and
  `TestListServiceDownstreamConsumersSelectorPrecedence`).
  `investigate_service`: `service_id` > `service_name`.
- **Repository filter** (`repo`, `repository_id`, `repo_id`): aliases for one
  filter. Conflicting values are refused by `serviceStoryRepositorySelector` in
  `internal/dispatch/service/context` (trims before comparing and names both
  conflicting aliases); identical values are accepted. Field descriptions state
  that the filter applies with every service selector (`service_id`,
  `workload_id`, or `service_name`), not only `service_name`.
- **Repository tool decision table**: `get_repo_summary` for counts and
  languages, `get_repo_context` for relationships, consumers, and API surface,
  `get_repo_story` for a narrative with sections and drilldowns, and
  `get_repo_working_context` for a strictly bounded (`<10 KB`) working context
  safe on hub repositories.
- **Rendering and edge cases**: selector contract text and field descriptions
  live in `scripts/seed/render.py` (`SELECTOR_CONTRACT_SENTENCES` and
  `SELECTOR_FIELD_DESCRIPTIONS`) and are pinned by
  `TestSelectorPrecedenceContractText` and `TestRepoFilterFieldDescriptions`. A
  non-handle `service_id` is dropped from the query
  (`canonicalWorkloadIdentifier`), and a plain name in `workload_id` goes into
  the path only.

## Edge credential admission

The edge door check classifies credentials by shape and does not admit them on
its own.

- A dotted Bearer credential is treated as a JWT attempt and verified at the
  door.
- A dotless Bearer (Eshu personal and scoped tokens) and any non-Bearer scheme
  forward as a `fwd:` principal. Before serving `initialize`, `tools/list`,
  `ping`, or the `GET /sse` session mint, the edge asks core to admit the
  credential. Core still re-admits `tools/call` on every dispatch.
- The admission probe is `GET /api/v0/capabilities?limit=1` with the caller's
  `Authorization` header verbatim. `200` admits; `401` relays with core's
  `WWW-Authenticate` (or the edge challenge when core sends none); `403` relays
  without a challenge; any other status, timeout, or transport failure fails
  closed with a retryable `503`.
- Decisions are cached by canonical principal hash: `30s` for an admit, `10s`
  for a denial, never for a `503`, with at most `4096` entries (a full cache
  evicts the entry closest to expiry). A revoked credential can keep reaching
  locally served methods for up to the admit TTL; `tools/call` is re-admitted
  by core every time. The shared key and edge-verified JWTs never probe.
- The admission cache folds scheme case and whitespace around the scheme and
  secret (matching `go/internal/query/auth.go`, except that the edge trims the
  whole header first), while the probe forwards the raw header verbatim. A
  spelling core would reject can therefore ride a sibling spelling's cached
  decision for up to the TTL; the caller must already hold the secret.
- **Operator constraint**: core treats exactly three non-empty dot-separated
  segments as a JWT and falls through to token registries for other shapes,
  whereas the edge treats any dotted Bearer as a JWT attempt. Tokens in
  `ESHU_SCOPED_TOKENS_FILE` must be dotless.
- `/healthz` reports `admission` counters (`admitted`, `denied`, `unavailable`,
  `cache_hit`). Edge denial logs carry core's message, `iss`, and `outcome`
  keys plus `method` and `path`.

### Admission latency

`go test ./internal/mcpserver -run '^$' -bench AdmissionRequest -benchtime=200x -count=5`
drives `ping` behind the production admission middleware against a fake core
with a fixed 5ms probe delay (arm64 Linux, 16 cores). Ranges over five runs:

| Path | Per request | Core probes per request |
| --- | --- | --- |
| Cache hit (inside the 30s admit TTL) | 6.4-7.9 microseconds | 0 |
| No cache (every request probes) | 5.24-5.31 ms | 1 |

The uncached range reflects the 5ms fake-core delay plus roughly 0.24-0.31 ms
of loopback round trip and timer slack; the cache-hit row is the middleware
cost.

## SSE session bound

`GET /sse` mints a session, a buffered channel, and a handler goroutine that
live until the client disconnects. Each principal may hold at most `32`
concurrent sessions (`ESHU_MCP_MAX_SSE_SESSIONS_PER_PRINCIPAL` overrides it; a
malformed or non-positive value fails startup).

- The key is the principal bound to the session for `POST /mcp/message`
  mismatch checks: an opaque credential hash, or `shared` for the deployment
  key. Every caller behind the shared key shares one allowance; raise the cap
  for a team sharing a key.
- Forwarded principals are canonicalized on both the verifier and no-verifier
  paths: scheme lowercased, surrounding whitespace on scheme and secret
  trimmed, secret kept case-sensitive. The edge trims the whole header before
  splitting on the first space (core splits the raw header), so leading
  non-ASCII whitespace (such as an NBSP before a space) can fold onto the
  trimmed principal; core still refuses that spelling on dispatch and the
  process ceiling bounds the effect.
- A process-wide ceiling (default `2048`, `ESHU_MCP_MAX_SSE_SESSIONS_TOTAL`)
  backs the per-principal cap across distinct credentials. When transport auth
  is off (loopback escape hatch), every session shares the empty-principal
  allowance.
- Over either bound, `GET /sse` answers HTTP `429` with `Retry-After: 5`,
  JSON-RPC error code `-32002`, and neutral body
  `too many open sessions; close one or retry shortly` before writing stream
  headers. Slot acquisition happens in the same critical section as session
  insertion and releases on connection close.
- **Client behavior**: `EventSource`-style clients may treat a non-200 response
  as fatal instead of honoring `Retry-After`, and a slot held by a dead peer
  releases only when its handler returns (failed write, keepalive, or context
  cancel). Size `ESHU_MCP_MAX_SSE_SESSIONS_PER_PRINCIPAL` above concurrent
  clients plus reconnect overlap.
- `/healthz` reports `sse.active` and `sse.rejected`. Refusal logs carry
  `outcome` `sse_session_cap_reached` or `sse_session_ceiling_reached` and the
  limit, never the principal.

## Required-argument wire shape

Deliberate edge-contract refinements over raw core schemas so invalid calls
return the canonical `mcp_router_invalid_arguments` envelope instead of plain
`HTTP 400` or `<arg> is required` text.

- **Unconditional single requirements**: `find_blast_radius` requires
  `target_type` and `compose_replatforming_plan` requires `scope_kind` in their
  declared schemas. Remaining `anyOf` and conditional anchor groups cannot be
  expressed as top-level `anyOf`/`oneOf` (forbidden by the OpenAI MCP contract)
  and live in tool descriptions as the edge contract, pinned by
  `TestDeliberateSelectorContractText` and
  `TestResolveRouteRefusesMissingSelector`.
- **Structured selector refusals**: multi-selector and single-selector route
  refusals (including `routes_status.go`, `routes_repository_files.go`, and
  the named-missing arm of the empty-path guard) return
  `*routecontract.MissingSelectorError`, which both direct `tools/call` and
  routed `call_tool` render as `mcp_router_invalid_arguments` with
  `details.tool` and `details.fields` via `ToolErrorResultForCall`.
  Empty-list fallbacks and relationships format errors remain plain text.
- **Capped invalid-arguments echo**: schema-invalid responses omit full
  `input_schema` and `example` bodies and return `field_errors`,
  alphabetical `argument_names` (capped at `50`), and a `schema_hint` pointing
  at `find_tool` (`TestCallInvalidArgumentsEchoIsCapped`,
  `TestSchemaArgumentNamesCapsAndSorts`).
- **Closed-world validation**: `ValidateArguments` enforces explicit
  `additionalProperties: false` on both routed `call_tool` and direct
  `tools/call` (`TestDirectCallValidatesArguments`). At `228` target tools:
  - All `3` router tools (`find_tool`, `call_tool`, `batch_call_tools`)
    declare `additionalProperties: false`.
  - `22` target tools declare `additionalProperties: false`:
    `trace_repo_to_infrastructure`, `list_deployment_config_inventory`,
    `list_toxic_exposure_combinations`, `investigate_host_blast_radius`,
    `list_security_findings`, `count_security_findings`,
    `correlate_cve_end_to_end`, `get_devsecops_posture`,
    `rank_remediation_actions`, `count_compute_posture`,
    `list_compute_posture`, `get_security_remediation_progress`,
    `count_trusted_advisor_checks`, `list_trusted_advisor_checks`,
    `list_trusted_advisor_resources`, `get_repo_working_context`,
    `get_ecosystem_dependency_graph`, `get_security_findings_coverage`,
    `get_security_cloudtrail_activity`, `list_cloud_resource_types`,
    `list_cloud_resource_relationships`, and `list_security_group_rules`.
  - `3` whole-map pass-through tools declare `additionalProperties: true`:
    `explain_dependency_path`, `get_file_lines`, and
    `list_runtime_version_declarations`.
  - The remaining `203` target tools omit `additionalProperties` (open-world
    tolerance) pending full closure; route-read key coverage is pinned by
    `internal/dispatch.TestSchemaVsHandlerContractParity`.

## Active parity caveats and known gaps

- **Trailing empty `object_id` on `get_kubernetes_topology`**: mirrored from
  upstream, `rejectEmptyPathSegment` catches `//` rather than a trailing empty
  segment, so `object_id: ""` resolves to `GET /api/v0/kubernetes/topology/`
  (pinned by `TestKubernetesTopologyEmptyObjectIDKnownGap` in
  `internal/dispatch/kubernetes_live_test.go`). An absent `object_id` is
  refused by schema `required`. Optional `limit` (`integer`, `minimum: 1`,
  `default: 25`) is forwarded verbatim via `setOptionalRawQuery` when supplied
  (omitted when absent/nil/blank so core's default of `25` applies).
- **Canonical envelope wrapping on non-envelope 2xx JSON objects**: when core
  answers HTTP 2xx with a JSON object lacking `{data, truth, error}` (such as
  status/readiness/admin endpoints), `internal/dispatch` wraps it as
  `{data: <object>, truth: null, error: null}` without fabricating truth
  metadata while keeping tool-specific status summaries intact.
- **MCP `2025-06-18` `structuredContent` invariant**: because `2025-06-18`
  advertises `outputSchema` requiring `{data, truth, error}`, sessionful and
  stateless `2025-06-18` requests default to single-copy `structured` shape
  (unless explicitly opted out or overridden) so `ResourceOnly` fallback never
  drops `structuredContent`. Legacy `2024-11-05` clients retain `ResourceOnly`
  fallback.
- **Adaptive budget recovery**: `get_collector_readiness` and
  `get_repository_stats` are eligible for whole-row dossier trimming;
  `search_documentation` and `get_ecosystem_dependency_graph` retry with a
  halved `limit` against core (never fabricating opaque cursors) on raw
  over-budget (`>256 KiB`) or post-read over-budget (`>64 KiB`) responses; and
  over-budget recovery hints skip `"use evidence_detail=handles"` when
  `evidence_detail=handles` is already active.
- **Omitted `rank_cursor` on `search_file_content`**: intentionally omitted
  from the input schema because it is an unsupported refusal path; the route
  still forwards it so core returns HTTP 400 `rank_cursor_unsupported` with
  reason `file_search`.
- **Single-segment path escaping on `list_cloud_resource_relationships`**:
  `id` is escaped with `url.PathEscape` (`/` -> `%2F`, `:` stays literal,
  pinned by `TestParity144RelationshipWireEscapingAndPassthrough`), and an
  empty `id` fails closed with `MissingSelectorError`.
- **Opaque-cursor budget fail-closed behavior**: tools paging by an opaque or
  server-issued cursor stay out of `knownListToolSpecs` (including
  `list_kubernetes_resources`, `get_ecosystem_dependency_graph`,
  `list_relationship_edges`, supply-chain read-model lists, and cloud-catalog
  tools `list_cloud_resource_types`, `list_cloud_resource_relationships`,
  `list_security_group_rules`) so an over-budget response fails closed with
  `mcp_response_over_budget` instead of trimming rows and fabricating a
  cursor. `list_cloud_resources` supports keyset-aware budget trimming and
  adaptive limit halving.
- **Appendix order delta**: post-pin tools at positions `173-227` stay in their
  shipped positions (including `[179]=trace_repo_to_infrastructure`,
  `[180]=list_deployment_config_inventory`, which core registered in the
  reverse order) until the next full core reseed reconciles `tool_order`.

## NOT_CHECKED

Live MCP calls against deployed artifacts, QA EKS proof, concurrent
retry/duplicate/ordering/cancellation proof, and production acceptance. The
in-tree implementation stays until that acceptance.
