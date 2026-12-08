# Provenance

Refs `eshu-hq/eshu#8873`, part of `eshu-hq/eshu#6707`.

## Source

- Repository: `github.com/eshu-hq/eshu`.
- Commit: `21101490edc904cc23f932a26ce32d2215a62ccd`
  (Wave 2 base `eshu-hq/eshu#12223`) plus Wave 3 pre-merge appendix branches
  `eshu-hq/eshu#12224` (`0bff732b5fc47dce69f61eaa445d8220a3596cb6`, adding
  `list_dns_records`) and `eshu-hq/eshu#12225`
  (`5ce5003548383a6e7460e686dead9e5490fb515b`, adding `list_terraform_providers`
  and `list_terraform_modules`) plus Wave 4 pre-merge appendix branch
  `eshu-hq/eshu#12222` (`2dd82cf213ee8e698f1e97802df207d290f442da`, adding
  `trace_repo_to_infrastructure`), plus the `#12308` appendix
  (`961e7903157d8d84823bf6ba94981e576566af8f`, checked at `fe7412f880ed`,
  adding `list_deployment_config_inventory`), bringing the served registry from
  180 to 181 tools. Landed ahead of a full `fe7412f880ed` reseed so core
  parity stays isolated to Epic `#12318`; re-pin to the `eshu` `main` merge
  commit on the next full reseed.
  Prior seeds served 180 tools (Wave 4 `#12222`) and 179 tools (Wave 3 `#12224`/`#12225`).
- Ownership map: `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` (relocated from
  `go/cmd/api` in `eshu-hq/eshu#11578`, originally moved from
  `go/cmd/mcp-server` after `eshu-hq/eshu#9679`; the satellite keeps a
  verbatim copy).
- Destination plan (preparation only, nothing pushed by it):
  `docs/internal/evidence/8873-eshu-mcp-destination-plan.md` in the source
  tree.

Note: the served contract pins 181 tools (`census_count_constant = 181`,
combining the 176 tools at `21101490ed`, the three Wave 3 tools from
`eshu#12224` and `eshu#12225`, the Wave 4 tool `trace_repo_to_infrastructure`
from `eshu#12222`, and `list_deployment_config_inventory` from `eshu#12308`).
The former appendix tools (`search_php_configuration`,
`list_ssm_host_inventory` from `#9670`; `list_service_api_endpoints`
from `#10477`; `list_service_downstream_consumers` from `#10535`) are
now in-census rows; the `#10477`/`#10535` pair sits at positions
117-118 in source registration order, and `tool_order` follows the
source census byte-for-byte through index 178 (`#12224`/`#12225`). At
the tail (`[179..180]`), `eshu` `main` at `fe7412f880ed` registers
`list_deployment_config_inventory` at 179 before
`trace_repo_to_infrastructure` at 180 (because `#12308` merged before
`#12222` in core), whereas this pre-reseed appendix keeps shipped
`v0.2.18` position 179 (`trace_repo_to_infrastructure`) stable and
appends `list_deployment_config_inventory` at 180 until the next full
reseed from `eshu` `main` reconciles `tool_order`. A set/order move is
a contract-version matter — reported on `eshu-hq/eshu#10609`, not
conflated with this reseed. The part-C reseed additionally renders the
`router_catalog`
section from the part-B seed facts (`TestZZEmitSeedFacts` in
`go/internal/mcp/emit_seed_test.go`).

Appendix (#9670): the source census appended two tools after the reseed —
`search_php_configuration` (`go/internal/mcp/tools_content.go`,
route `POST /api/v0/content/php-config/search`) and
`list_ssm_host_inventory` (`go/internal/mcp/cloud/ssm_host_inventory_tools.go`,
route `GET /api/v0/cloud/ssm-host-inventory`). Both are ported here verbatim
(descriptions, input schemas, and routes verified against in-tree
`origin/main` at `b1748fc0b1b65d8f2ee29fbd58bbf5b2251d6a84`), in census order,
bringing the contract to the full 171-tool pre-extraction set.

Appendix (#10477, `eshu-hq/eshu-mcp#65`): the `drive/10477-service-paging`
branch adds `list_service_api_endpoints`
(`go/internal/mcp/service/context_tools.go`, route
`GET /api/v0/services/{service_name}/api-surface/endpoints`) plus the
`downstream_read_limit` bound on `get_service_story`/`get_service_context`,
ahead of its source census landing. It is ported here verbatim (description,
input schema, selector precedence, and opt-in `limit`/`offset` forwarding
verified against the drive branch) as entry 172, so the source commit and
census count stay pinned at `9922b49`/171 while the served registry is 172.

Appendix (#10535): the `drive/10535-consumer-list-tool` branch adds
`list_service_downstream_consumers`
(`go/internal/mcp/service/context_tools.go`, route
`GET /api/v0/services/{service_name}/downstream-consumers`) with the
keyset `limit`/`after_repository`/`after_repo_id` page parameters, ahead of
its source census landing. It is ported here verbatim (description, input
schema, selector precedence, and opt-in `limit`/cursor forwarding verified
against the drive branch) as entry 173, so the source commit and census
count stay pinned at `9922b49`/171 while the served registry is 173.

Appendix (#12303, `eshu-hq/eshu-mcp#100`): ahead of `eshu-hq/eshu#12303`
merging into `eshu` `main`, the Cloudflare provider parity overlay
(`apply_contract_parity_12303` in `scripts/seed/parity_overlays.py`) adds
`"cloudflare"` to the closed `provider` enum and updates the tool, `provider`,
and `account_id` descriptions on `list_cloud_resource_inventory`
(`go/internal/mcp/cloud/inventory_tools.go`) and `list_dns_records`
(`go/internal/mcp/cloud/dns_record_tools.go`), plus matching Cloudflare
provider rows in `internal/dispatch/testdata/sweep_{args,resolutions}.json`.
The source base commit (`21101490ed`), `CUTOVER_OWNERSHIP.md`, and census tool
count (`180`) stay unchanged; byte-for-byte re-render from independent frozen
pre-`#12303` (`b3f62e2`) entries is pinned in `scripts/seed/test_render.py`.

Appendix (#12308): `eshu` `main` `961e790315` (PR `#12357`, verified at
`fe7412f880ed`) adds `list_deployment_config_inventory`
(`go/internal/mcp/deploy/config/tools.go` and `routes.go`, route
`POST /api/v0/deployment-config/query`). It is mirrored here verbatim and
re-applied over pre-`#12308` seed facts via `apply_contract_parity_12308` and
`apply_sweep_parity_12308` in `scripts/seed/parity_overlays.py` as entry 181
(0-based index 180, appended after `trace_repo_to_infrastructure` at 179).
In `eshu` `main` (`fe7412f880ed`), `list_deployment_config_inventory` sits at
179 before `trace_repo_to_infrastructure` at 180 because `#12308` merged
before `#12222`; this appendix keeps the shipped `v0.2.18` position 179
stable until the next full `fe7412f880ed` reseed reconciles `tool_order`
(`apply_contract_parity_12308` passes upstream order through untouched on
future reseeds). The source base commit stays pinned at `21101490ed` while
`tools.json` and `tool_definitions.json` serve 181 tools and
`CUTOVER_OWNERSHIP.md` adds `POST /api/v0/deployment-config/query`.
Byte-for-byte re-render from independent frozen pre-`#12308` (`cf112b8`) seed
facts is pinned in `scripts/seed/test_render.py`.

## File mapping

| This file | Source | Class |
| --- | --- | --- |
| `docs/source/CUTOVER_OWNERSHIP.md` | `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at the source commit | Verbatim copy; byte-parity proven in `docs/parity.md` |
| `contracts/tool-registry/v1/tools.json` | `censusToolNames` in `go/internal/mcp/tool_registry_census_test.go`, plus router/dispatch/envelope pins from the same file | Derived surface; order and count proven equal in `docs/parity.md` |
| `contracts/shared-shapes/v1/SHARED_SHAPES.md` | `go/internal/mcp/result/shape/shape.go`, `go/internal/mcp/contract/tool/contract.go`, `go/internal/mcp/contract/route/contract.go`, `go/internal/query/envelope_aliases.go` | References with hashes; no Go code moved |

## Hashes (source commit)

- `CUTOVER_OWNERSHIP.md`:
  `d514bade14c52cf235c495f2c60b1545e5f2f4483ff98bcf6ff2a23abcdf96a1`
  (prior seeds: `fe3c66c9182ab34351b3e1a0ecd8a5b015f54ad7b90d73102e9072649f92f881`
  at Wave 4 `#12222`,
  `0eecc859d466d4d362c7f2ec9e63f167d21c142165ab0a582ab61359c9dbce99`
  at Wave 3 `#12224`/`#12225`, `665648e782190674e29ad4c7112fec99f6c56b9c6cdd4951fe5b880a37a3f968`
  at `21101490ed`, `db5add882ff86aeb2e23c913eabe71982e33848025bc2d845bf9022b8720b3e1`
  at `f4b9d8b903`, `ed6909ca4169804a120a14674842c11c111176a32d4ae92a832d9b88a874cf72`
  at `dd63fcfe4d`/`93f481e3d2`, `1daf8a6d7637981a8db8d08485fad77561c4749bbd794d3c9671d79bfe7a85df`
  at `9922b49`)
- `result/shape/shape.go`:
  `e2ca3bf593694d87aaa3207b5236f199f4ba42b2537ab3a199658d83140fd82b`
- `contract/tool/contract.go`:
  `f77e1f42a63662b033248487f8f58b1e5f4bcd0c24bbf130041be5497e3be64a`
- `contract/route/contract.go`:
  `a146745325224caebce0409606bf49d09b370169780608c47fa917cf14d6e416`
- `query/envelope_aliases.go`:
  `f955532fbe87540d0e6650266728781ce2bb7587ad2da8ff908458046990ec84`

SHA-256 was chosen because it is the preimage-resistant checksum the
destination plan already implies for artifact provenance. Recompute with
`sha256sum` against the source branch checkout (or the `eshu` `main` merge
commit once `#12223` lands and is re-pinned) to re-verify.
