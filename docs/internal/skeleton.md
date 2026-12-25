# Walking skeleton (Refs `eshu-hq/eshu#9498`, part of `eshu-hq/eshu#6707`)

The destination builds, tests, and ships as its own module. It serves the
pinned 223-tool registry and reaches core truth only through versioned HTTP
read contracts. Tool dispatch, the router, the Streamable HTTP and legacy
HTTP/SSE transports, and edge
credential handling are landed: this is the full read path, proven by the
independent build, test, and image steps.

## What is here

- `go.mod`: module `github.com/eshu-hq/eshu-mcp`, stdlib only. No import of
  core implementation packages exists anywhere in this tree.
- `doc.go`, `registry.go`: the served registry, embedded from
  `contracts/tool-registry/v1/tools.json`. Names and order are contractual;
  drift fails the build. A load failure fails startup fast instead of
  serving an empty contract.
- `internal/readcontract/`: the versioned HTTP client seam. Pinned bounds
  are `DefaultTimeout` 30s, `DefaultResponseByteBudget` 262144 bytes, and
  the `application/eshu.envelope+json` Accept header. Live reads are capped
  by the budget on the wire, and client construction validates its bounds.
  The bearer token travels only in the Authorization header and is never
  logged.
- `internal/dispatch/`: the 31 ported tool families plus the response
  budget, envelope rendering, and sweep-verified route resolutions.
- `internal/router/`: request validation, surface advertisement, and the
  `call_tool`/`find_tool` engine with the catalog-free lexical ranker
  (`internal/router/rank`, built from the versioned registry tools alone;
  a nil ranker still answers ranker-unavailable).
- `internal/mcpserver/`: the HTTP transports — Streamable HTTP `2025-06-18`
  (`POST /mcp` and `DELETE /mcp`, `MCP-Protocol-Version`, `Mcp-Session-Id`,
  `outputSchema`, `notifications/progress`) alongside legacy `2024-11-05`
  (`GET /sse`, `POST /mcp/message`) plus `GET /health` — with edge auth that
  refuses credential-less callers
  and otherwise forwards the caller credential verbatim to core, plus the
  RFC 9728 OAuth discovery document and 401 challenge when
  `ESHU_AUTH_RESOURCE_URI` and `ESHU_AUTH_AUTHORIZATION_SERVERS` are set.
- `cmd/eshu-mcp/`: the binary. It exposes `GET /healthz` (contract
  version, tool count, core origin) plus the transport routes.
  `--core-base-url` is required. The edge credential posture folds the
  same three knobs as the in-tree server (`ESHU_API_KEY`,
  `ESHU_SCOPED_TOKENS_FILE`, `ESHU_AUTH_RESOURCE_URI`); the key never
  appears in process flags, and every dispatch forwards the caller
  credential to core for admission.
- `Dockerfile`: multi-stage build, digest-pinned non-root runtime, no shell.

## Proof (local, this increment)

- `go build ./...`, `go test ./... -count=1`, and the race suite pass.
- `GET /healthz` answers the contract version, 223 tools, and the
  core origin from the built binary; unknown paths answer 404.
- `python3 scripts/check-parity.py` passes: 223 tools, first `find_code`,
  tail the four Goal 5 Wave 3B parity tools (`eshu-hq/eshu#12264`:
  `list_vault_inventory`, `list_work_items`, `get_work_item_detail`, and
  `search_documentation`) appended after the eleven supply-chain parity tools
  (`eshu-hq/eshu#12259`, from
  `list_container_images` through `list_ci_cd_deployments`), which follow
  `get_ecosystem_dependency_graph` (`eshu-hq/eshu#12675` / `#12639`), which
  follows `get_repo_working_context` (`eshu-hq/eshu#12645`),
  Wave 3 security posture/Trusted Advisor/SSM EOL tools (`eshu-hq/eshu#12458`),
  `resolve_resource_owners` (`eshu-hq/eshu#12459`), observability & PagerDuty
  fleet tools (`eshu-hq/eshu#12237`), `count_security_findings` +
  `correlate_cve_end_to_end` + `get_devsecops_posture` +
  `rank_remediation_actions` (`eshu-hq/eshu-mcp#106`),
  `list_kubernetes_resources` + `count_kubernetes_resources` +
  `get_kubernetes_topology` (`eshu-hq/eshu#12232` / `#12426`),
  `list_security_findings` (`eshu-hq/eshu#12406` /
  `eshu-hq/eshu-mcp#103`), `list_toxic_exposure_combinations`
  and `investigate_host_blast_radius` (`eshu-hq/eshu#12306` / `#12396`),
  `list_deployment_config_inventory` (`eshu-hq/eshu#12308`),
  `trace_repo_to_infrastructure` (`eshu-hq/eshu#12222`),
  `list_dns_records` + `list_terraform_providers` +
  `list_terraform_modules` (`eshu-hq/eshu#12224`, `eshu-hq/eshu#12225`),
  and `list_cloud_resources` + `count_cloud_resources` +
  `list_iac_resources` (`eshu-hq/eshu#12223`), base source commit `21101490ed`.

## NOT_CHECKED

The release lane has cut `v0.2.7` and `v0.2.9` (auto-tag, then a dispatched
release run) and `v0.2.8` (a human tag push), each with Trivy, provenance, SBOM and
`verify-published` green; `docs/release.md` Status records the run ids and
digests. QA deployment from the destination artifact is DONE (`0.2.9`
serving 1/1 against `http://eshu:8080`); parity re-proof against the live
core path is DONE for transport, auth gates, hostile shapes, and router
find/call (log on `eshu-hq/eshu#9498`, 2026-11-03), with the
router-surface/ranker delta open per `eshu-hq/eshu#9521`; rollback is
REHEARSED (edge to 0 and back to 1, same log). Tool dispatch and
authentication against live core are DONE (same log). The arbiter's
version-pair and shared-shape-publisher decisions are DECIDED (record on
`eshu-hq/eshu#9498`; `README.md` Compatibility). Still open: concurrency
proofs, owner production acceptance, and ratifying the in-tree removal
(`cf357fcf47` removed `go/cmd/mcp-server` before acceptance).
