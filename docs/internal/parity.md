# Parity

> Moved to `docs/internal/` during the public-launch docs cleanup. Historical entries below name the location the file had at the time of that reseed.


Refs `eshu-hq/eshu#8873`. Seed-time parity proof for the versioned
tool-contract surface.

## Method

Verbatim artifacts are compared byte-for-byte against the source commit with
`cmp` and `sha256sum`. The derived registry surface is compared
name-by-name and position-by-position against the live source census with an
independent re-extraction (the check script parses the source file again
instead of trusting the seed script's memory).

## Results (reseed, 2026-11-13: source `93f481e3d2`, 173 tools, fix-07 part C)

- `docs/source/CUTOVER_OWNERSHIP.md` is byte-identical to
  `go/cmd/api/CUTOVER_OWNERSHIP.md` at
  `93f481e3d261cb5b126d765834b4d688b67693b3`:
  `cmp` exited 0 and both files hash to
  `ed6909ca4169804a120a14674842c11c111176a32d4ae92a832d9b88a874cf72`.
- `contracts/tool-registry/v1/tools.json`: source census count 173, dest
  count 173, order byte-identical to the source census. First tool
  `find_code`; the former appendix pair `list_service_api_endpoints` and
  `list_service_downstream_consumers` now sits at positions 117-118 in
  source registration order, and the tail is
  `list_runtime_version_declarations`, `search_dockerfile_installs`,
  `search_php_configuration`, `list_ssm_host_inventory`. All 173 names
  unique. Census count constant still matches the source commit.
- `contracts/tool-registry/v1/tool_definitions.json` gains the
  `router_catalog` section: 173 rows keyed by tool name, every cost in
  `low/moderate/high`, 34 canonical marks, every row carrying a non-empty
  intent list of at most 7 phrases. The `eshu-hq/eshu-mcp#61` edge
  contract (2 required-field additions, 34 selector sentences, 2 example
  keys) is re-applied by `render.py` onto the verbatim facts, so the
  generated file never needs hand edits. Batched core-side entry changes
  in the same pin: `advisory_retracted` suppression state on the three
  supply-chain impact tools, new `service_id`/`workload_id`/`environment`
  group-by dimensions on `get_supply_chain_impact_inventory`, and
  description refreshes on `list_collectors` and
  `list_runtime_version_declarations`.
- Envelope MIME `application/eshu.envelope+json`, dispatch timeout `30s`,
  response budget 65536 bytes, router limits 5/10: equal to the source
  census pins.

The prior seed (2026-10-29, source `9922b49`, 173 tools with the
`#10477`/`#10535` pair tail-appended ahead of census) is superseded: the
pair now rides in source registration order, the census constant is 173,
and the ownership map follows the in-tree server move to `go/cmd/api`.

Run `python3 scripts/check-parity.py` to re-verify the in-repo invariants.
Cross-repo byte-parity re-verification needs the source checkout; the
commands are recorded above.

## Declare reseed (eshu-hq/eshu-mcp#77)

Per the arbiter ruling on #73, closed-world validation stays held until
every known working key is declared-or-removed in core schema source. This
reseed declares the incident/run fallback pair and keeps both route reads:

- `get_incident_context` gains optional `incident_id` (older spelling; the
  route falls back to it when `provider_incident_id` is absent, empty, or
  wrong-typed). Required stays `["provider_incident_id"]`.
- `list_ci_cd_run_correlations` gains optional `run_id` (older spelling;
  the listing route falls back to it and echoes it under its own key).
  No required keys.

Re-rendered at the merged eshu content `dd63fcfe4d` (PR eshu-hq/eshu#10703).
Census stays 173 with byte-identical tool order and tail; the sweep now
carries current core behavior (evidence_detail handles defaults,
external_only) alongside the new alias rows; the ownership map is
byte-identical (`ed6909ca…`, `cmp` clean); envelope, dispatch, and router
pins unchanged.
Proof: `python3 scripts/check-parity.py`, `go test ./...`, and the new
`TestIncidentAndRunFallbackKeysDeclared` plus the route-keeps-reads pins
in `internal/dispatch` and `internal/dispatch/cicd`.

## Closed-world schema readiness reseed (eshu-hq/eshu-mcp#76, #78, #79, #80)

Consolidated reseed from `eshu` commit `f4b9d8b903` (`eshu-hq/eshu#12242`
plus already-landed `#80` `d93a18781c`), clearing the four remaining
route-read declare/pass-through follow-ups ahead of target-tool schema
closure:

- **`#76` (`resolve_entity`)**: declares optional string property `name`
  (deprecated override for `query`), keeps `required: ["query"]` and no
  `anyOf`. The route keeps preferring non-empty `name` over `query`.
- **`#78` (`analyze_code_relationships`)**: declares optional string-array
  property `exclude_decorated_with` used by `query_type: "dead_code"`, keeps
  `required: ["query_type"]`. The `dead_code` route keeps forwarding
  `exclude_decorated_with`.
- **`#79` (`search_file_content`, `search_entity_content`)**: both declare
  optional string properties `query` and `repo_id`, keeping
  `required: ["pattern"]` and no `anyOf`. `search_file_content`
  **intentionally omits `rank_cursor`** because it is an unsupported refusal
  path (the route forwards `rank_cursor` so core answers HTTP 400
  `rank_cursor_unsupported` with reason `file_search`), not a working key;
  `search_entity_content` keeps `rank_cursor` declared. Both routes keep
  `query` > `pattern` precedence, `repo_id` single-repo fallback when
  `repo_ids` is empty, and `rank_cursor` forwarding.
- **`#80` (whole-map pass-throughs)**: `explain_dependency_path`,
  `get_file_lines`, and `list_runtime_version_declarations` carry top-level
  `additionalProperties: true` so they remain open when target schemas close.

Reseed details:
- Ownership map relocated from `go/cmd/api/CUTOVER_OWNERSHIP.md` to
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` (following
  `eshu-hq/eshu#11578`); `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim
  (`db5add882ff86aeb2e23c913eabe71982e33848025bc2d845bf9022b8720b3e1`).
- Census stays 173 with byte-identical tool order, `sweep_resolutions.json`
  unchanged, `router_catalog` unchanged, and envelope/dispatch/router pins
  unchanged.
- `scripts/seed/render.py` adds `apply_router_closed_world` to preserve
  `additionalProperties: false` on `router_tools` (`find_tool`, `call_tool`,
  from `eshu-hq/eshu-mcp#86` / `c6daae1`) without overriding any target-tool
  properties.
- `internal/router/testdata/catalog_seeding_goldens.json` updates the 4
  BM25 cells shifted by upstream description/property updates (`resolve_entity`
  name-first lookup, `find_dead_iac`, `get_relationship_evidence`,
  supply-chain descriptions).
- Pinned by `TestRegistryReseedClosedWorldSchemas`,
  `TestResolveEntityDeclaresNameFallback`,
  `TestAnalyzeCodeRelationshipsDeclaresExcludeDecoratedWith`,
  `TestContentSearchDeclaresQueryAndRepoID`,
  `TestPassThroughToolsDeclareOpenWorld`,
  `TestPassThroughToolsAcceptExtraKeys`, `TestRouteKeepsEntityNameFallback`,
  `TestResolveRouteKeepsEntityNameFallback`,
  `TestCodeRouteKeepsDeadCodeExcludeDecoratedWith`, and
  `TestRouteKeepsContentSearchSelectors`.

## Cloud and IaC resource readback tools reseed (`eshu-hq/eshu#12223`)

Reseed from pre-merge `eshu` branch commit
`21101490edc904cc23f932a26ce32d2215a62ccd` (`eshu-hq/eshu#12223`, part of
`eshu-hq/eshu#12228`), landed ahead of `#12223` so B-7 `golden-corpus-gate`
can pin the released `eshu-mcp` tag (matching `#65`/`#68`/`#81`; re-pin to the
`#12223` merge commit once `#12223` lands on `eshu` `main`), adding three
read-only tools at positions 173–175 in source registration order
(173 -> 176 tools):

- **`list_cloud_resources`** -> `GET /api/v0/cloud/resources` (bounded,
  filterable, keyset-paged cloud provider resources with IaC ownership metadata
  and allowlisted per-type attributes; default `limit=50`).
- **`count_cloud_resources`** -> `GET /api/v0/cloud/resources/summary`
  (grouped counts by `resource_type` default, `account_id`, `region`, or
  `management_origin`; default `limit=100`).
- **`list_iac_resources`** -> `GET /api/v0/iac/resources` (bounded
  Terraform/IaC resources, modules, data sources, state resources, and backends
  with optional `include_facets` and keyset pagination; default `limit=50`).

Reseed details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at `21101490ed` (adding
  `GET /api/v0/cloud/resources/summary`, SHA-256
  `665648e782190674e29ad4c7112fec99f6c56b9c6cdd4951fe5b880a37a3f968`).
- `contracts/tool-registry/v1/tools.json`,
  `contracts/tool-registry/v1/tool_definitions.json`, and
  `internal/dispatch/testdata/sweep_resolutions.json` re-rendered
  deterministically via `scripts/seed/render.py` (byte-identical on re-run);
  `internal/dispatch/testdata/sweep_args.json` gains the three matching sweep
  rows.
- `internal/router/testdata/catalog_seeding_goldens.json` updates 2 BM25 cells
  shifted by the 173 -> 176 corpus size (`search file content` catalog-free
  positions 2/3 and `search semantic context` seeded position 5).
- All 33 route-read keys across the three new tools (12 on
  `list_cloud_resources`, 11 on `count_cloud_resources`, 10 on
  `list_iac_resources`) are declared in their input schemas with zero
  undeclared reads (`internal/dispatch.TestCloudAndIaCResourceRouteForwardedKeysDeclaredInSchema`
  and `TestCloudAndIaCResourceToolsCoverRouteReadKeys`).
- Pinned by `TestRegistryReseedCloudAndIaCResources`,
  `TestCloudAndIaCResourceRouteResolution`,
  `TestCloudAndIaCResourceDispatchToCore`,
  `TestDirectCallCloudAndIaCResourcesValid`,
  `TestDirectCallCloudAndIaCResourcesRejectsInvalid`,
  `TestCallCloudAndIaCResourcesValidAndInvalid`, and
  `TestFindToolDiscoversCloudAndIaCResources`.

## Multi-cloud DNS and Terraform catalog tools reseed (`eshu-hq/eshu#12224`, `eshu-hq/eshu#12225`)

Wave 3 reseed on top of `eshu` base commit
`21101490edc904cc23f932a26ce32d2215a62ccd` (`eshu-hq/eshu#12223`), appending
three read-only tools from pre-merge branches `eshu-hq/eshu#12224`
(`0bff732b5fc47dce69f61eaa445d8220a3596cb6`) and `eshu-hq/eshu#12225`
(`5ce5003548383a6e7460e686dead9e5490fb515b`) at positions 176–178
(176 -> 179 tools; re-pin to the `eshu` `main` merge commit once `#12224` and
`#12225` land):

- **`list_dns_records`** -> `GET /api/v0/cloud/dns-records` (bounded,
  filterable, keyset-paged active-generation multi-cloud DNS records across
  AWS Route53, GCP Cloud DNS, Azure DNS, and — via the `#12303` overlay below —
  Cloudflare DNS; default `limit=50`, max `200`).
- **`list_terraform_providers`** -> `GET /api/v0/terraform/providers` (bounded,
  filterable active-generation Terraform provider declarations across
  lockfiles, `required_providers`, provider blocks, and applied state bindings
  with version-skew filters and grouped rollups; default `limit=50`, max `200`).
- **`list_terraform_modules`** -> `GET /api/v0/terraform/modules` (bounded,
  filterable active-generation Terraform and Terragrunt module declarations
  with normalized source classification, semver comparison, grouped rollups,
  and keyset pagination; default `limit=50`, max `200`).

Reseed details:
- `docs/source/CUTOVER_OWNERSHIP.md` adds `GET /api/v0/cloud/dns-records`,
  `GET /api/v0/terraform/modules`, and `GET /api/v0/terraform/providers`
  (SHA-256 `0eecc859d466d4d362c7f2ec9e63f167d21c142165ab0a582ab61359c9dbce99`).
- `contracts/tool-registry/v1/tools.json`,
  `contracts/tool-registry/v1/tool_definitions.json`, and
  `internal/dispatch/testdata/sweep_resolutions.json` re-rendered
  deterministically via `scripts/seed/render.py` (byte-identical on re-run);
  `internal/dispatch/testdata/sweep_args.json` gains the three matching sweep
  rows.
- All three route builders forward present non-empty scalar values verbatim
  so wrong-typed or non-integral query parameters fail loudly at core with
  HTTP 400 instead of being silently dropped or truncated.
- All 25 route-read keys across the three new tools (10 on
  `list_dns_records`, 8 on `list_terraform_providers`, 7 on
  `list_terraform_modules`) are declared in their input schemas with zero
  undeclared reads (`internal/dispatch.TestDNSAndTerraformCatalogRouteForwardedKeysDeclaredInSchema`
  and `TestDNSAndTerraformCatalogToolsCoverRouteReadKeys`).
- Pinned by `TestRegistryReseedDNSAndTerraformCatalog`,
  `TestDNSAndTerraformCatalogRouteResolution`,
  `TestDNSAndTerraformCatalogDispatchToCore`,
  `TestDirectCallDNSAndTerraformCatalogValid`,
  `TestDirectCallDNSAndTerraformCatalogRejectsInvalid`,
  `TestCallDNSAndTerraformCatalogValidAndInvalid`, and
  `TestFindToolDiscoversDNSAndTerraformCatalog`.

## Repository deployed-infrastructure trace tool reseed (`eshu-hq/eshu#12222`)

Wave 4 reseed on top of Wave 3 (`eshu-hq/eshu#12224`, `eshu-hq/eshu#12225`)
and `eshu` base commit `21101490edc904cc23f932a26ce32d2215a62ccd`
(`eshu-hq/eshu#12223`), appending one read-only tool from pre-merge branch
`eshu-hq/eshu#12222` (`2dd82cf213ee8e698f1e97802df207d290f442da`) at position
179 (179 -> 180 tools; re-pin to the `eshu` `main` merge commit once `#12222`
lands):

- **`trace_repo_to_infrastructure`** ->
  `GET /api/v0/repositories/{repo_id}/deployed-infrastructure` (bounded,
  filterable, keyset-paged live deployed `CloudResource`,
  `TerraformStateResource`, and `DNSRecord` infrastructure linked to a
  repository via IaC ownership, container image provenance, workload usage,
  and DNS hops; requires `repo_id`, optional `provider`, `account_id`,
  `region`, `resource_type`, `environment`, `include_dns` default `true`,
  `limit` 1..200 default `50`, and `cursor`).

Reseed details:
- `docs/source/CUTOVER_OWNERSHIP.md` adds
  `GET /api/v0/repositories/{repo_id}/deployed-infrastructure`
  (SHA-256 `fe3c66c9182ab34351b3e1a0ecd8a5b015f54ad7b90d73102e9072649f92f881`).
- `contracts/tool-registry/v1/tools.json`,
  `contracts/tool-registry/v1/tool_definitions.json`, and
  `internal/dispatch/testdata/sweep_resolutions.json` re-rendered
  deterministically via `scripts/seed/render.py` (byte-identical on re-run);
  `internal/dispatch/testdata/sweep_args.json` gains the matching sweep row.
- Edge validation (`internal/router/validate.go`, enforced on both direct
  `tools/call` and routed `call_tool`) rejects missing `repo_id`, wrong-typed,
  non-integral, out-of-range (`limit` outside `1..200`), and undeclared
  arguments (`additionalProperties: false`) with `mcp_router_invalid_arguments`
  before any request reaches core.
- Optional `null` filter values are treated as absent and skipped by both the
  edge validator and the dispatcher; empty or whitespace-only string filters are
  also skipped by `setVerbatimQueryArg` (matching
  `internal/dispatch/routes_cloud_inventory.go`).
- `traceRepoToInfrastructureRoute` in
  `internal/dispatch/routes_repositories.go` URL-escapes `{repo_id}` and uses
  `setVerbatimQueryArg` so present non-empty string/scalar values that reach
  dispatch directly (including `include_dns=false` and any wrong-typed or
  non-integral values bypassing edge validation) are forwarded verbatim without
  silent dropping or truncation.
- `internal/router/testdata/catalog_seeding_goldens.json` keeps all 14 pinned
  golden queries unchanged (`0` pinned-golden shifts across `catalog_free_top5`
  and `seeded_top5`), while adding the 180th tool naturally shifts BM25
  document frequencies across unpinned catalog-free intents.
- All 9 route-read keys (`repo_id` path segment plus 8 query parameters) are
  declared in the closed-world (`additionalProperties: false`) input schema
  with zero undeclared reads
  (`internal/dispatch.TestTraceRepoToInfrastructureRouteForwardedKeysDeclaredInSchema`
  and `TestTraceRepoToInfrastructureCoversRouteReadKeys`).
- Pinned by `TestRegistryReseedDeployedInfrastructure`,
  `TestTraceRepoToInfrastructureRouteResolution`,
  `TestTraceRepoToInfrastructureDispatchToCore`,
  `TestDirectCallTraceRepoToInfrastructureValid`,
  `TestDirectCallTraceRepoToInfrastructureRejectsInvalid`,
  `TestTraceRepoToInfrastructureSkipsNilAndEmptyOptionalFilters`,
  `TestCallTraceRepoToInfrastructureValidAndInvalid`, and
  `TestFindToolDiscoversTraceRepoToInfrastructure`.

## Tool contract parity (`eshu-hq/eshu#12312`, `#12314`, `#12315`, `#12303`)

Contract and dispatcher parity updates across existing tools (tool count
stays 180; `tools.json`, `CUTOVER_OWNERSHIP.md`, and `router_catalog` are
unchanged). Because `tools.json` and `tool_definitions.json` remain pinned to
the `21101490ed` seed commit, `scripts/seed/render.py` re-applies these four
post-`21101490ed` overlays (`scripts/seed/parity_overlays.py`:
`apply_contract_parity_12319` and `apply_contract_parity_12303` ahead of
`apply_edge_contract`, plus `apply_sweep_parity_12319` and
`apply_sweep_parity_12303`) so re-rendering from
`21101490ed` seed facts reproduces `tool_definitions.json` and
`sweep_resolutions.json` byte-for-byte (pinned by `scripts/seed/test_render.py`):

- **`#12312` (`list_advisory_evidence`, `eshu` `main` `7962545e5c`, PR `#12331`)**:
  `internal/dispatch/supply/chain/evidence/routes.go` forwards `detail`
  (`summary` | `handles` | `full`, defaulting to `summary` when absent, empty,
  whitespace-only, or non-string, and forwarding any non-blank value verbatim
  so core validates it) and lowers the MCP default `limit` from `50` to `10`.
  `contracts/tool-registry/v1/tool_definitions.json` adds the `detail` schema
  property, updates `limit.default` to `10`, and updates the description while
  retaining the `#61` selector sentence via `scripts/seed/render.py`.
  `internal/dispatch/testdata/sweep_resolutions.json` carries
  `"detail": "summary"` on the `list_advisory_evidence` row.
- **`#12314` (`search_file_content`, `eshu` `main` `a6962da317`, PR `#12337`)**:
  `internal/dispatch/content/routes.go` forwards non-empty `group_by` and
  `order` verbatim in the `POST /api/v0/content/files/search` body and applies
  MCP default `limit=50` when `group_by == "repo_id"` and `limit` is omitted
  (keeping default `limit=10` otherwise and preserving explicit `limit`).
  `contracts/tool-registry/v1/tool_definitions.json` declares optional
  `group_by` (`enum: ["repo_id"]`) and `order`
  (`enum: ["ordered", "unordered"]`, `default: "ordered"`) and updates the
  description while keeping `required: ["pattern"]` and `rank_cursor` omitted.
- **`#12315` (`resolve_entity`, `eshu` `main` `b0ace498de`, PR `#12334`)**:
  `internal/dispatch/entity/resolution/routes.go` keeps forwarding explicit
  `type` (including `type="cloud_resource"`) and omitting `type` for global
  multi-kind lookups. `contracts/tool-registry/v1/tool_definitions.json`
  updates the tool description and `type` property description to document
  `cloud_resource` and `find_infra_resources`.
- `internal/router/testdata/catalog_seeding_goldens.json` updates 5 BM25
  ranking lists across 4 golden intents shifted by the lengthened
  `resolve_entity` and `search_file_content` descriptions (`search file
  content` catalog-free and seeded, `get file content` seeded, `search semantic
  context` catalog-free, and `get file lines` catalog-free).
- Pinned by `TestAdvisoryEvidenceDeclaresDetailAndLimit10`,
  `TestSearchFileContentDeclaresGroupByAndOrder`,
  `TestResolveEntitySchemaDocumentsCloudResource`,
  `TestRouteDefaultsAndForwardsAdvisoryEvidenceDetailAndLimit`,
  `TestSearchFileContentForwardsGroupByAndOrderWithGroupByDefaultLimit50`,
  `TestResolveEntityCloudResourceAndGlobalDispatch`, and
  `TestDirectCallParity12319ValidAndInvalid`.

- **`#12303` (`list_cloud_resource_inventory` & `list_dns_records`, pre-merge `eshu-hq/eshu#12303`, `eshu-hq/eshu-mcp#100`)**:
  `contracts/tool-registry/v1/tool_definitions.json` adds `"cloudflare"` to
  `inputSchema.properties.provider.enum` and updates the tool, `provider`, and
  `account_id` descriptions on both `list_cloud_resource_inventory` and
  `list_dns_records` via `scripts/seed/parity_overlays.py`
  (`apply_contract_parity_12303`), matching `go/internal/mcp/cloud/inventory_tools.go`
  and `go/internal/mcp/cloud/dns_record_tools.go` in `eshu-hq/eshu#12303`
  byte-for-byte. `internal/dispatch/testdata/sweep_args.json` and
  `internal/dispatch/testdata/sweep_resolutions.json` add Cloudflare provider
  sweep cases (`provider=cloudflare&account_id=cf-acct-1&limit=5` for
  `list_cloud_resource_inventory` and `provider=cloudflare&limit=5` for
  `list_dns_records`);
  `internal/router/testdata/catalog_seeding_goldens.json` records the single
  rank-4/rank-5 BM25 tie-order swap on `"get file content"` caused by the
  updated descriptions.
- Byte-for-byte reproduction from the independent frozen pre-`#12303` (`b3f62e2`)
  entries in `scripts/seed/testdata/pre_12303_affected_tools.json` is pinned by
  `test_render_cli_reproduces_12303_parity_from_pre_12303_seed_facts` and
  `test_apply_parity_12303_overlays_are_idempotent_and_passthrough_future`.
- Runtime schema, route-forwarding, and direct/routed validation are pinned by
  `TestCloudflareProviderEnumContract`,
  `TestCloudflareProviderRouteResolution`,
  `TestCloudflareProviderDispatchToCore`, and the Cloudflare subtests in
  `TestDirectCallDNSAndTerraformCatalogValid` and
  `TestCallDNSAndTerraformCatalogValidAndInvalid`.

## Deployment config inventory reseed (`eshu-hq/eshu#12308`)

Appendix reseed from `eshu` `main` `961e790315` (PR `#12357`, checked at
`fe7412f880ed`), appending one read-only tool at 0-based position 180
(`180 -> 181` tools while preserving shipped `v0.2.18`
`trace_repo_to_infrastructure` at position 179; note that `eshu` `main`
at `fe7412f880ed` orders `[179]=list_deployment_config_inventory` and
`[180]=trace_repo_to_infrastructure` because `#12308` merged before
`#12222` in core, and this `[179..180]` appendix order delta will
reconcile automatically on the next full `fe7412f880ed` reseed):

- **`list_deployment_config_inventory`** ->
  `POST /api/v0/deployment-config/query` (metadata-only structural inventory
  extracted from Java deployment XML, Java `.properties`, and Jinja2
  XML/`.properties` server templates: datasources, JNDI resources,
  servlet/framework declarations, and secret references; optional `repo_id`,
  `service_id`, `service_name`, `config_kind`, `provider`, `jndi_name`, `host`,
  `limit` 1..200 default `50`, and `cursor`; `additionalProperties: false`
  with zero required fields).
- **`#12309` / `#12310` check (`fe7412f880ed`)**: verified that neither
  `eshu-hq/eshu#12309` (`242286309b`) nor `eshu-hq/eshu#12310` (`a92ded871f`,
  `05d9d79db7`, `e3ceb3cfde`) changed MCP tool descriptions, enums, or
  parameters on `list_runtime_version_declarations` or
  `list_supply_chain_impact_findings` (any upstream differences on those two
  tools at `fe7412f880ed` stem from unrelated upstream PRs `#12278`, `#12350`,
  and `#10737`).

Reseed details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at `fe7412f880ed` (adding
  `POST /api/v0/deployment-config/query`, SHA-256
  `d514bade14c52cf235c495f2c60b1545e5f2f4483ff98bcf6ff2a23abcdf96a1`).
- `contracts/tool-registry/v1/tools.json`,
  `contracts/tool-registry/v1/tool_definitions.json`, and
  `internal/dispatch/testdata/sweep_resolutions.json` are deterministically
  rendered via `scripts/seed/render.py` (`apply_contract_parity_12308` and
  `apply_sweep_parity_12308` in `scripts/seed/parity_overlays.py`),
  reproducing all three committed artifacts byte-for-byte from the independent
  frozen pre-`#12308` (`cf112b8`) snapshot in
  `scripts/seed/testdata/pre_12308_affected_tools.json` and remaining
  idempotent (`test_render_cli_reproduces_12308_parity_from_pre_12308_seed_facts`
  and `test_apply_parity_12308_overlays_are_idempotent_and_passthrough_future`).
  `internal/dispatch/testdata/sweep_args.json` gains the matching default
  sweep row (`limit: 5`).
- `internal/dispatch/deploy/config/routes.go` (wired into
  `internal/dispatch/routes_repositories.go` via `deployConfigRoute`) mirrors
  `go/internal/mcp/deploy/config/routes.go` byte-for-byte (modulo package name
  and import path), copying the
  argument map untouched to `POST /api/v0/deployment-config/query` so core's
  strict JSON decoder (`DisallowUnknownFields`) validates filters, while edge
  validation (`internal/router/validate.go`, enforced on both direct
  `tools/call` and routed `call_tool`) rejects undeclared properties
  (`additionalProperties: false`), invalid `config_kind` enum values, wrong
  scalar types, and out-of-range `limit` (`1..200`) with
  `mcp_router_invalid_arguments` before any request reaches core.
- `internal/router/testdata/catalog_seeding_goldens.json` updates 1 golden
  intent shifted by the 180 -> 181 BM25 corpus adjustment (`"search semantic
  context"` swaps ranks 4/5 in `catalog_free_top5` and updates rank 5 in
  `seeded_top5`).
- All 9 schema-declared body keys are verified against the live dispatcher and
  contract (`TestDeploymentConfigInventoryCoversRouteReadKeys` and
  `internal/dispatch.TestDeploymentConfigInventoryRouteForwardedKeysDeclaredInSchema`).
- Pinned by `TestRegistryReseedDeploymentConfigInventory`,
  `TestRouteForwardsArgumentsToDeploymentConfigQuery`, `TestRouteMatchesSeed`,
  `TestDeploymentConfigInventoryRouteResolution`,
  `TestDeploymentConfigInventoryDispatchToCore`,
  `TestCallDeploymentConfigInventoryValidAndInvalid`,
  `TestFindToolDiscoversDeploymentConfigInventory`,
  `TestDirectCallDeploymentConfigInventoryValid`,
  `TestDirectCallDeploymentConfigInventoryRejectsInvalid`, and
  `TestDeploymentConfigInventoryNilOptionalFilters`.

## Toxic exposure combinations and host blast radius reseed (`eshu-hq/eshu#12306`)

Appendix reseed from `eshu` `main` `b6c9244e4a0b` (PR `#12396`), appending two
read-only tools at 0-based positions 181 and 182 (`181 -> 183` tools while
preserving shipped `trace_repo_to_infrastructure` at 179 and
`list_deployment_config_inventory` at 180; the `[179..180]` upstream order
delta disclosed above remains until the next full core reseed):

- **`list_toxic_exposure_combinations`** ->
  `GET /api/v0/security/toxic-combinations` (pre-materialized toxic exposure
  combination findings across EC2 hosts; optional `account`, `environment`,
  `min_factors` 1..20, `severity` `critical|high|medium|low`, `limit` 1..100
  default `25`, and `offset` >= 0 default `0`; `additionalProperties: false`
  with zero required fields).
- **`investigate_host_blast_radius`** ->
  `POST /api/v0/impact/host-blast-radius` (six-domain EC2 host security
  blast-radius dossier covering ingress edge, host posture & CVEs, IAM blast
  radius, VPC lateral reachability, code/IaC ownership, and forensic log
  locations; optional selectors `uid`, `arn`, `instance_id`, `hostname` with
  deliberate edge-contract selector sentence `"Provide at least one selector
  (uid, arn, instance_id, or hostname)."` and `limit` 1..50 default `25`;
  `additionalProperties: false` with zero required fields).

Reseed details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at `b6c9244e4a0b` (adding
  `GET /api/v0/security/toxic-combinations` and
  `POST /api/v0/impact/host-blast-radius`, SHA-256
  `0773135b395079246e68881a33228b6975a0c97a73daad1834c223e3123f08bd`).
- `contracts/tool-registry/v1/tools.json`,
  `contracts/tool-registry/v1/tool_definitions.json`, and
  `internal/dispatch/testdata/sweep_resolutions.json` are deterministically
  rendered via `scripts/seed/render.py` (`apply_contract_parity_12306` and
  `apply_sweep_parity_12306` in `scripts/seed/parity_overlays.py`),
  reproducing all three committed artifacts byte-for-byte from the independent
  frozen pre-`#12306` (`8555b1f`) snapshot in
  `scripts/seed/testdata/pre_12306_affected_tools.json` and remaining
  idempotent (`test_render_cli_reproduces_12306_parity_from_pre_12306_seed_facts`
  and `test_apply_parity_12306_overlays_are_idempotent_and_passthrough_future`).
  `internal/dispatch/testdata/sweep_args.json` gains default sweep rows for
  both tools (`limit: 5` and `instance_id: "$RESOURCE", limit: 5`).
- `internal/dispatch/security/{names.go,routes.go}` (adapted via
  `securityRoute` in `internal/dispatch/routes_security.go`, wired in
  `internal/dispatch/resolve.go`) mirrors `go/internal/mcp/security/routes.go`
  verbatim, forwarding every present non-nil filter argument verbatim as query
  parameters (`account`, `environment`, `min_factors`, `severity`, `limit`,
  `offset`).
- `internal/dispatch/impact/routes.go` adds `hostBlastRadiusRequest`
  mirroring `go/internal/mcp/impact/routes.go` verbatim, copying only present
  non-nil body fields (`uid`, `arn`, `instance_id`, `hostname`, `limit` with
  integral `float64` coerced to `int`).
- `internal/router/testdata/catalog_seeding_goldens.json` updates 1 golden
  cell shifted by the 181 -> 183 BM25 corpus adjustment (`"analyze pre change
  impact"` `catalog_free_top5` rank 5 moves from
  `list_security_alert_reconciliations` to `plan_developer_change`; all 14
  `seeded_top5` rankings stay unchanged).
- All 6 query keys on `list_toxic_exposure_combinations` and 5 body keys on
  `investigate_host_blast_radius` are verified 1:1 against the live dispatcher
  and schema (`TestToxicCombinationsCoversRouteReadKeys`,
  `TestHostBlastRadiusCoversRouteReadKeys`, and
  `internal/dispatch.TestToxicAndHostBlastRouteForwardedKeysDeclaredInSchema`).
- Pinned by `TestRegistryReseedToxicCombinationsAndHostBlastRadius`,
  `TestRouteOwnsListToxicExposureCombinations`,
  `TestRouteForwardsBadValuesVerbatimAndSkipsNil`,
  `TestRouteOwnsInvestigateHostBlastRadius`,
  `TestToxicCombinationsRouteResolution`, `TestHostBlastRadiusRouteResolution`,
  `TestToxicCombinationsAndHostBlastRadiusDispatchToCore`,
  `TestCallToxicCombinationsAndHostBlastRadiusValidAndInvalid`,
  `TestFindToolDiscoversToxicCombinationsAndHostBlastRadius`, and
  `TestDirectAndRoutedToxicCombinationsAndHostBlastRadius`.

## Cloud security findings and seven-domain host blast radius reseed (`eshu-hq/eshu#12406`, `eshu-hq/eshu-mcp#103`)

Appendix reseed from `eshu-hq/eshu#12406` (`9759df51a618`), appending one
read-only tool at 0-based position 183 (`183 -> 184` tools) and expanding
`investigate_host_blast_radius` to seven domains (`active_security_findings`):

- **`list_security_findings`** -> `GET /api/v0/security/findings`
  (materialized cloud security findings coalesced across GuardDuty, Security
  Hub, Inspector2, and AWS Config; optional `account_id`, `region`,
  `source_service`, `category`, `severity`
  `CRITICAL|HIGH|MEDIUM|LOW|INFORMATIONAL`, `status` `ACTIVE|ARCHIVED|ALL`
  default `ACTIVE`, `resource`, `limit` 1..200 default `50`, and `offset` >= 0
  default `0`; `additionalProperties: false`, zero required fields, no
  unsupported `maxLength` keywords).
- **`investigate_host_blast_radius`** -> description updated verbatim from
  `go/internal/mcp/impact/tools.go` to reflect the seven-domain blast radius
  including `active_security_findings` (request body schema unchanged).

Reseed details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at `9759df51a618` (adding
  `GET /api/v0/security/findings`, SHA-256
  `5df6a854ef6bd5da6e22a13f001bc4e6a4fe40e4f4769c3dcefe63b26ea89933`).
- `contracts/tool-registry/v1/tools.json`,
  `contracts/tool-registry/v1/tool_definitions.json`, and
  `internal/dispatch/testdata/sweep_resolutions.json` are deterministically
  rendered via `scripts/seed/render.py` (`apply_contract_parity_12405` and
  `apply_sweep_parity_12405` in `scripts/seed/parity_overlays.py`),
  reproducing all three committed artifacts byte-for-byte from the independent
  frozen pre-`#12405` (`b211ec8`) snapshot in
  `scripts/seed/testdata/pre_12405_affected_tools.json` and remaining
  idempotent (`test_render_cli_reproduces_12405_parity_from_pre_12405_seed_facts`
  and `test_apply_parity_12405_overlays_are_idempotent_and_passthrough_future`).
  `internal/dispatch/testdata/sweep_args.json` gains a default sweep row for
  `list_security_findings` (`limit: 5`).
- `internal/dispatch/security/{names.go,routes.go}` routes
  `list_security_findings` to `GET /api/v0/security/findings`, forwarding every
  present non-nil value of the 9 schema-declared filter parameters verbatim.
- `internal/router/testdata/catalog_seeding_goldens.json` keeps all 14
  `catalog_free_top5` and `seeded_top5` rankings unchanged under the 183 -> 184
  corpus adjustment.
- All 9 query keys on `list_security_findings` are verified 1:1 against the
  live dispatcher and schema (`TestSecurityFindingsCoversRouteReadKeys` and
  `internal/dispatch.TestSecurityFindingsRouteForwardedKeysDeclaredInSchema`).
- Pinned by `TestRegistryReseedCloudSecurityFindings`,
  `TestRouteOwnsListSecurityFindings`, `TestSecurityFindingsRouteResolution`,
  `TestSecurityFindingsDispatchEnvelopesAndBudget`,
  `TestCallSecurityFindingsValidAndInvalid`,
  `TestFindToolDiscoversSecurityFindings`, and
  `TestDirectAndRoutedSecurityFindings`.

## Live Kubernetes object reads reseed (`eshu-hq/eshu#12232`, `eshu-hq/eshu#12426`)

Appendix reseed from `eshu-hq/eshu#12232` (`4d6507d663`, PR `#12425`),
appending three read-only tools at 0-based positions 184-186 (`184 -> 187`
tools) after `list_security_findings`. Upstream registers them right after
`list_kubernetes_correlations`; like every post-pin appendix, the satellite
keeps shipped positions stable and appends until the next full reseed
reconciles `tool_order`:

- **`list_kubernetes_resources`** -> `GET /api/v0/kubernetes/resources`
  (optional `cluster_id`, `namespace`, `kind`, `q`, `label`, `image_ref`,
  `service_account`, `node_name`, `workload_id`, `environment`, `repo_id`,
  opaque `cursor`, and `limit` 1..200 default `50`).
- **`count_kubernetes_resources`** -> `GET /api/v0/kubernetes/resources/summary`
  (the same filters plus required `group_by`
  `cluster|namespace|kind|environment|node_instance_type`, and `limit` 1..200
  default `50` buckets).
- **`get_kubernetes_topology`** -> `GET /api/v0/kubernetes/topology/{object_id}`
  (required `object_id`, path-escaped with `url.PathEscape` because live object
  IDs carry `/`; optional `cluster_id`).

Reseed details:
- Definitions, descriptions, and router intents are verbatim from
  `go/internal/mcp/kubernetes/live_tools.go` and
  `go/internal/ask/catalog/annotations_intents_iac_drift.go` at `4d6507d663`;
  the schemas stay open-world (no `additionalProperties`), matching upstream.
  Router rows are `cost: moderate`, non-canonical.
- `internal/dispatch/kubernetes/live_routes.go` is a verbatim port of
  `go/internal/mcp/kubernetes/live_routes.go`. Every optional filter, `cursor`,
  `group_by`, and topology `cluster_id` is sent only when non-empty: an omitted,
  null, or empty value never reaches core as `key=` (the `#12232` R1 invariant;
  core answers an empty `label=` with 400). Pinned at the route
  (`TestRouteLiveToolsOmitUnsetFilters`, `TestRouteLiveToolsOmitEmptyAndNilFilters`)
  and on the wire against a stub core's raw query and escaped path
  (`internal/dispatch.TestKubernetesLiveDispatchWireQuery`,
  `internal/mcpserver.TestKubernetesLiveToolsServe`).
- `list_kubernetes_resources` pages with an opaque server cursor, so it stays
  out of `knownListToolSpecs`: an over-budget page fails closed to
  `mcp_response_over_budget` instead of trimming rows, and a truncated page
  summary points at `next_cursor`
  (`internal/dispatch.TestKubernetesLiveTruncatedPageSummaryAndBudget`).
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at `4d6507d663` (adding the
  three routes, SHA-256
  `7f3068c15ba91a87bb03817b59d661e9295b87c5ca7c4be407bb6cbb890801eb`).
- `contracts/tool-registry/v1/tools.json`,
  `contracts/tool-registry/v1/tool_definitions.json`, and
  `internal/dispatch/testdata/sweep_resolutions.json` are rendered via
  `scripts/seed/render.py` (`apply_contract_parity_12426` and
  `apply_sweep_parity_12426` in `scripts/seed/parity_overlays_12426.py`),
  reproducing all three byte-for-byte from the frozen pre-`#12426` (`d5a98f4`)
  snapshot in `scripts/seed/testdata/pre_12426_affected_tools.json`
  (`scripts/seed/test_render_12426.py`). `internal/dispatch/testdata/sweep_args.json`
  gains the three upstream `catalog_sweep_args.json` default cases.
- `internal/router/testdata/catalog_seeding_goldens.json` keeps all 14
  `catalog_free_top5` and `seeded_top5` rankings unchanged under the
  184 -> 187 corpus adjustment.
- find_tool ranks each tool top-5 for Kubernetes, EKS, pod, deployment,
  service, ingress, topology, and CRD phrasing and with the existing
  `workload_id` and `repo_id` anchors, using upstream intents only
  (`TestFindToolDiscoversKubernetesLiveTools`); no find_tool anchor key was
  added.
- Known gap, mirrored from upstream: an empty `object_id` passes the shared
  `rejectEmptyPathSegment` guard (it catches `//`, not a trailing empty
  segment), so `get_kubernetes_topology` with `object_id: ""` reaches core as
  `GET /api/v0/kubernetes/topology/`. An absent `object_id` is refused by the
  schema's `required` before dispatch.
- Pinned by `TestRegistryReseedKubernetesLive`,
  `TestKubernetesLiveToolsMirrorSourceSchemas`,
  `TestKubernetesLiveToolsRouterCatalog`,
  `TestKubernetesLiveToolsAdvertiseReadOnlyAndOutputSchema`, and the tests named
  above.

## DevSecOps summary, CVE correlation, posture, remediation, and filter parity (`eshu-hq/eshu-mcp#106`, Wave 2-B of `eshu-hq/eshu#12415`)

Appendix overlay appending four closed-world read-only DevSecOps tools at
0-based positions 187-190 (`187 -> 191` tools) after `get_kubernetes_topology`:

- **`count_security_findings`** -> `GET /api/v0/security/findings/summary`
  (grouped counts by `account_id`, `source_service`, `severity`, `finding_type`,
  `resource_type`, or `category`, with full filter parity including
  `exploit_available`, `fix_available`, and `deduped_only`).
- **`correlate_cve_end_to_end`** -> `GET /api/v0/security/cve/{cve_id}/correlation`
  (required `cve_id` validated against `^[Cc][Vv][Ee]-[0-9]{4}-[0-9]{4,}$` and
  path-escaped with `url.PathEscape`; no query parameters).
- **`get_devsecops_posture`** -> `GET /api/v0/security/posture`
  (optional `account_id` and `environment`).
- **`rank_remediation_actions`** -> `GET /api/v0/security/remediation/top-actions`
  (optional `limit` 1..50 default `10`, `account_id`, and `environment`).

Existing tool parity upgrades:
- `list_security_findings`: exposes `exploit_available`, `fix_available`, and
  `deduped_only` booleans.
- `list_supply_chain_impact_findings`: exposes `kev`, `reachability`
  (`reachable|unreachable|unknown`, matching `#12350`), and `detail`
  (`handles|summary|full`, default `full`).
- `count_supply_chain_impact_findings` and `get_supply_chain_impact_inventory`:
  expose `kev` and `reachability`, and `get_supply_chain_impact_inventory` adds
  `cve_id` and `package_id` to `group_by.enum`.
- `trace_repo_to_infrastructure`: exposes `include_security_findings` (boolean,
  default `false`).
- `count_cloud_resources`: adds `provider` to `group_by.enum` (`#12419`).

Overlay, validation, and summary details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim with the four security
  routes (SHA-256
  `01aa2f1e6e7beb5fc2bc48f8b1ec6fba7c3d8c7c25d3900675a7f09e1044ac5c`).
- `scripts/seed/parity_overlays_106.py` + `scripts/seed/render.py` reproduce
  `tools.json`, `tool_definitions.json`, and `sweep_resolutions.json`
  byte-for-byte from the frozen pre-`#106` (`73bd9c4`) snapshot in
  `scripts/seed/testdata/pre_106_affected_tools.json`
  (`scripts/seed/test_render_106.py`).
- All four new tools have dedicated bounded summarizers in
  `internal/dispatch/summaries_security.go`, stay outside `knownListToolSpecs`
  (non-paged rollups/dossiers), advertise read-only annotations (`#107`), and
  project `outputSchema` on `2025-06-18` (`#112`).
- `find_unmanaged_resources` and `list_security_alert_reconciliations` enforce
  their multi-selector anchor contracts at dispatch time with
  `routecontract.MissingSelectorError` + inline `schema_hint` while keeping
  top-level `anyOf`/`oneOf` absent per the OpenAI MCP contract.
- `internal/router/testdata/catalog_seeding_goldens.json` adjusts slot 5 of
  `plan developer change` from `investigate_service` to `find_change_surface`
  under the 187 -> 191 BM25 corpus update; all other 13 goldens stay unchanged.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `TestDevSecOps106NewToolsCoverRouteReadKeys`,
  `TestDevSecOps106ExistingToolFilterParity`,
  `internal/dispatch.TestSchemaVsHandlerContractParity`,
  `internal/dispatch.TestDevSecOps106DispatchAndSummaries`,
  `internal/router_test.TestSeverityCaseInsensitiveCanonicalizationAcrossSecurityAndSupplyChain`,
  and `internal/mcpserver.TestDevSecOps106WireSeverityCanonicalizationAndSelectorRefusals`.

## Fleet Observability & PagerDuty APIs (`eshu-hq/eshu#12237`, Wave 3 of `eshu-hq/eshu#12238`)

Appendix overlay appending seven read-only fleet tools at 0-based positions
191-197 (`191 -> 198` tools) after `rank_remediation_actions`:

- **`list_observability_dashboards`** -> `GET /api/v0/observability/dashboards`
- **`list_observability_rules`** -> `GET /api/v0/observability/rules`
- **`list_observability_signals`** -> `GET /api/v0/observability/signals`
- **`list_incidents`** -> `GET /api/v0/incidents`
- **`list_pagerduty_services`** -> `GET /api/v0/incidents/services`
- **`list_escalation_policies`** -> `GET /api/v0/incidents/escalation-policies`
- **`get_oncall_schedule`** -> `GET /api/v0/incidents/oncall`

Overlay, validation, and golden details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim with the seven routes
  (SHA-256 `b5aea3c879be0fa52d2688e35f2c346e5eb3e9b8dbeb7e3e1932389929e7dc33`).
- `scripts/seed/parity_overlays_12237.py` + `scripts/seed/render.py` reproduce
  `tools.json`, `tool_definitions.json`, and `sweep_resolutions.json`
  byte-for-byte from pre-`#12237` (191-tool) seed facts
  (`scripts/seed/test_render_12237.py`).
- Dedicated dispatch routes live in
  `internal/dispatch/observability/assets/routes.go` and
  `internal/dispatch/routes_incident_fleet.go`, with bounded summaries in
  `internal/dispatch/summaries_observability_incident.go` and full 198-tool
  bijection sweep coverage in `internal/dispatch/testdata/sweep_args.json` +
  `internal/dispatch/resolve_test.go`.
- `scripts/seed/parity_overlays_110.py` adds `"pagerduty": "PagerDuty"` and
  `"oncall": "On-Call"` to `TITLE_ACRONYMS` so titles render as
  `List PagerDuty Services` and `Get On-Call Schedule`.
- `internal/router/testdata/catalog_seeding_goldens.json` reflects the
  `191 -> 198` BM25 corpus update: `"which team is responsible for a service"`
  ranks the new PagerDuty service/escalation/incident/on-call ownership tools
  alongside `get_service_story` / `investigate_service` (accepted as expected
  for on-call and service-ownership triage), while `"search file content"` and
  `"search semantic context"` adjust slots 2-5 slightly under updated IDF
  weights; the remaining 11 goldens stay unchanged.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `internal/dispatch/observability/assets.TestRouteSelectsExpectedPathsAndQueryFilters`,
  `internal/dispatch.TestIncidentFleetRouteAndSummaries`, and
  `internal/dispatch.TestResolveSweepMatchesSeed`.

## Resource Ownership & CODEOWNERS Bulk Parity (`eshu-hq/eshu#12459`: `#12460` + `#12463`)

Appendix overlay updating `list_codeowners_ownership` (`#12460`) and appending
`resolve_resource_owners` (`#12463`) at 0-based position 198 (`198 -> 199`
tools) after `get_oncall_schedule`:

- **`list_codeowners_ownership`** -> `GET /api/v0/codeowners/ownership`:
  makes `repository_id` optional for bounded cursor-paginated bulk reads, adds
  `repository_ids` (`maxItems: 100`, no `minItems`, empty-list `","` sentinel),
  `owner_ref`, and `after_repository_id` query parameters alongside the existing
  single-repository keyset cursor keys, and updates the description for catch-all
  `*`/`/*` co-owner precedence and `default_owners`.
- **`resolve_resource_owners`** -> `POST /api/v0/ownership/resolve`:
  resolves 1..100 cloud resources or repository selectors (`resources: string[]`,
  `maxItems: 100`, no `minItems`, `required: ["resources"]`) to owning Git
  repositories and CODEOWNERS defaults/overrides in one bounded batch call.
- **`trace_resource_to_code`** (`#12461`): verified upstream `643c5c8c4c`
  changed backend anchor resolution only, with zero MCP schema or route changes.

Overlay, validation, and golden details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim with
  `POST /api/v0/ownership/resolve`
  (SHA-256 `2d5cb17e824d5e00b24064f2f8a377d6d915a45c40f59a522507dd121c1f1f0f`).
- `scripts/seed/parity_overlays_12459.py` + `scripts/seed/render.py` reproduce
  `tools.json`, `tool_definitions.json`, and `sweep_resolutions.json`
  byte-for-byte from pre-`#12459` (198-tool) seed facts
  (`scripts/seed/test_render_12459.py`).
- Dedicated dispatch routes live in `internal/dispatch/ownership/routes.go` and
  `internal/dispatch/code/owners/routes.go`, with bounded summary formatting in
  `internal/dispatch/summaries_ownership.go` and full 199-tool bijection sweep
  coverage in `internal/dispatch/testdata/sweep_args.json` +
  `internal/dispatch/resolve_test.go`.
- `internal/router/testdata/catalog_seeding_goldens.json` reflects the
  `198 -> 199` BM25 corpus update: `"who owns this repository"` ranks
  `resolve_resource_owners` at slot 3 alongside `trace_resource_to_code` and
  `list_codeowners_ownership`, and `"find owners of unmanaged resources"` ranks
  `resolve_resource_owners` at slot 5; all other 12 seeded goldens and all 14
  catalog-free goldens stay unchanged.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `internal/dispatch/ownership.TestRouteMapsResolveResourceOwners`,
  `internal/dispatch/code/owners.TestRouteMapsBulkFiltersAndEmptySelectorSentinel`,
  `internal/dispatch.TestOwnership12459RoutesAndSummaries`,
  `internal/router.TestOwnership12459SchemaBoundsAndExamples`, and
  `internal/dispatch.TestResolveSweepMatchesSeed`.

## Wave 3 Fleet Compute Posture, Remediation Progress, Trusted Advisor & SSM EOL Parity (`eshu-hq/eshu#12453` / `#12458`)

Appendix overlay upgrading `list_ssm_host_inventory` with `platform_name`,
`platform_version`, and `eol_only` filters and appending seven Wave 3 security
posture, remediation progress, Trusted Advisor, and SSM EOL tools at 0-based
positions 199..205 (`199 -> 206` tools) after `resolve_resource_owners`:

- **`count_compute_posture`** -> `GET /api/v0/security/compute-posture/summary`:
  fleet compute vulnerability posture, OS EOL counts, and patchability rollups
  (`group_by`: `platform|account_id|env|resource_type|exposure_tier|eol_status`,
  `additionalProperties: false`).
- **`list_compute_posture`** -> `GET /api/v0/security/compute-posture`:
  bounded per-resource fleet compute vulnerability posture rows with offset
  pagination (`limit` 1..100 default 25, `offset` >= 0, `additionalProperties: false`).
- **`get_security_remediation_progress`** -> `GET /api/v0/security/remediation/progress`:
  scan-lapse-safe longitudinal vulnerability remediation diffs across four
  mutually exclusive buckets plus automated Jira ticket verification verdicts
  and unticketed exposures (`additionalProperties: false`).
- **`count_trusted_advisor_checks`** -> `GET /api/v0/security/trusted-advisor/checks/summary`:
  AWS Trusted Advisor check totals and grouped rollups (`group_by`:
  `status|source|account_id|aws_service|category`, `additionalProperties: false`).
- **`list_trusted_advisor_checks`** -> `GET /api/v0/security/trusted-advisor/checks`:
  bounded AWS Trusted Advisor checks in deterministic order (`limit` 1..100
  default 25, `offset` >= 0, `additionalProperties: false`).
- **`list_trusted_advisor_resources`** -> `GET /api/v0/security/trusted-advisor/resources`:
  bounded AWS Trusted Advisor flagged resources with `include_excluded` filter
  (`limit` 1..100 default 25, `offset` >= 0, `additionalProperties: false`).
- **`count_ssm_host_inventory`** -> `GET /api/v0/cloud/ssm-host-inventory/summary`:
  bounded SSM managed host OS/EOL rollup counts (`group_by`:
  `platform_name|platform_version|account_id|region|status|eol_status`, open-world
  upstream).
- **`list_ssm_host_inventory`** -> `GET /api/v0/cloud/ssm-host-inventory`:
  adds optional `platform_name`, `platform_version`, and `eol_only` query filters
  and OS EOL classification text verbatim from upstream.

Overlay, validation, and golden details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from upstream
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` (adding the seven Wave 3 routes
  alongside the already-merged `#12505` Wave 2 HTTP routes; SHA-256
  `4dd83bd64e939728c639d9cd75f6669d14fcbff81f548028ad9efd3050674122`).
- `scripts/seed/parity_overlays_12458.py` + `scripts/seed/render.py` reproduce
  `tools.json`, `tool_definitions.json`, and `sweep_resolutions.json`
  byte-for-byte from pre-`#12458` (199-tool) seed facts
  (`scripts/seed/test_render_12458.py`).
- Security dispatch routes live in `internal/dispatch/security/{names.go,routes.go}`
  and SSM inventory/summary routes in `internal/dispatch/routes_cloud_inventory.go`,
  with bounded summary formatters in `internal/dispatch/summaries_security_posture.go`,
  offset budget paging specs in `internal/dispatch/budget_paging_specs.go`,
  over-budget recovery hints in `internal/dispatch/budget_recovery.go`,
  collector readiness entries in `internal/router/readiness_map.go`, and full
  206-tool bijection sweep coverage in `internal/dispatch/testdata/sweep_args.json`
  + `internal/dispatch/resolve_test.go`.
- `internal/router/testdata/catalog_seeding_goldens.json`: all 14 seeded and 14
  catalog-free goldens remain unchanged under the `199 -> 206` BM25 corpus update.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `internal/dispatch/security.TestRouteWave3SecurityPostureAndTrustedAdvisor`,
  `internal/dispatch.TestSecurityPosture12458DispatchAndSummaries`,
  `internal/dispatch.TestSchemaVsHandlerContractParity`,
  `internal/router.TestSecurityPosture12458SchemasTitlesAndReadiness`, and
  `internal/dispatch.TestResolveSweepMatchesSeed`.

## Wave 2-B Repository Working Context Parity (`eshu-hq/eshu#12639` / `#12645`)

Appendix overlay appending `get_repo_working_context` at 0-based position 206
(`206 -> 207` tools) after `count_ssm_host_inventory`:

- **`get_repo_working_context`** -> `GET /api/v0/repositories/{repo_id}/working-context`:
  strictly bounded (`<10 KB`) working context for one repository (capability
  `platform_impact.context_overview`, safe even on hub repositories). Accepts
  required `repo_id` and optional `environment` (canonical alias filter narrowing
  only the `environments` section; relationship sections,
  `reverse_dependents_count`, and `risk_signals` remain repository-wide;
  `additionalProperties: false`, no top-level `anyOf`/`oneOf`, no `maxLength`).
  Returns `repo`, `filters`, `gitops_controllers`, `platform_providers`,
  `ci_cd_dependencies`, `package_and_tf_deps`, `other_relationships_count`,
  `environments`, `reverse_dependents_count`, `reverse_dependents_sample`,
  `risk_tier`, `risk_signals`, and `budget`.

Overlay, validation, and golden details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from upstream
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` (adding
  `GET /api/v0/repositories/{repo_id}/working-context`; SHA-256
  `422218043d28124697ef3248db517b35273bbf474eb165119c8f678266471233`).
- `scripts/seed/parity_overlays_12645.py` + `scripts/seed/render.py` reproduce
  `tools.json`, `tool_definitions.json`, and `sweep_resolutions.json`
  byte-for-byte from pre-`#12645` (206-tool) seed facts
  (`scripts/seed/test_render_12645.py`).
- Route dispatch lives in `internal/dispatch/routes_repositories.go`
  (`repoWorkingContextRoute`), compact summary formatter in
  `internal/dispatch/summaries.go` + `internal/dispatch/summaries_domain.go`
  (`summarizeRepoWorkingContext`), over-budget recovery hints in
  `internal/dispatch/budget_recovery.go` (leading `overBudgetSuggestedTools` for
  `get_repo_story` and `get_repo_context`), collector readiness mapping in
  `internal/router/readiness_map.go` (`kindsGit`), and full 207-tool bijection
  sweep coverage in `internal/dispatch/testdata/sweep_args.json` +
  `internal/dispatch/resolve_test.go`.
- `internal/router/testdata/catalog_seeding_goldens.json`: under the `206 -> 207`
  BM25 corpus update, `get_repo_working_context` enters slot 5 of seeded
  `"get repo story"` and slot 4 of catalog-free `"get repo story"`, and
  catalog-free `"search semantic context"` swaps slots 4 and 5; all other 13
  seeded and 12 catalog-free goldens remain unchanged.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `TestRepoWorkingContextCoversRouteReadKeys`,
  `internal/dispatch.TestRepoWorkingContextRouteResolution`,
  `internal/dispatch.TestRepoWorkingContextDispatchAndSummary`,
  `internal/dispatch.TestRepoWorkingContextRouteForwardedKeysDeclaredInSchema`,
  `internal/dispatch.TestSchemaVsHandlerContractParity`,
  `internal/dispatch.TestOverBudgetRecoveryHintForDossierTools`,
  `internal/router_test.TestWorkingContext12645SchemaTitleReadinessAndRanking`,
  and `internal/dispatch.TestResolveSweepMatchesSeed`.

## Security findings coverage omissions description parity (`eshu-hq/eshu#12631`)

Description-only contract parity overlay updating `list_security_findings`
(`GET /api/v0/security/findings`) and `count_security_findings`
(`GET /api/v0/security/findings/summary`) to document warning-backed
active-generation AWS `aws_warning` coverage inspection (tool count stays 207
at landing; `tools.json`, `CUTOVER_OWNERSHIP.md`, input schemas, routes,
`router_catalog`, and `sweep_resolutions.json` are unchanged):

- **`list_security_findings`** and **`count_security_findings`**: document that
  both endpoints perform warning-backed active-generation AWS `aws_warning`
  coverage inspection for GuardDuty, Security Hub, and Inspector v2 only (not
  AWS Config), scoped by caller grants and `account_id`, `region`, and
  `source_service` filters. `truth.omissions` reports source-service-scoped
  `coverage.unread` (active scopes that did not read a finding service, e.g.
  `ClaimBudgetExhausted` with empty effect or `Load`, `loader-failed`,
  whole-service `service_skipped`, `*-findings-unavailable`, or
  `*-account-status-unavailable`; downgrading `truth.freshness.state` from
  `fresh` to `stale` with cause `missing_collector_completion`),
  `coverage.capped` (configured finding caps or finding-list pagination
  caps/cycles: `pagination-cap-truncated` or `pagination-token-cycle`,
  emission-stream-gated for Inspector v2; counts are lower bounds),
  `coverage.not_subscribed` (unsubscribed source service on active scopes,
  distinguishing unsubscribed from zero findings, even when `total_findings` is
  zero on `count_security_findings`), `coverage.scopes_truncated` /
  `coverage.warnings_truncated` (inspection bounds hit), and `coverage`
  (non-fatal coverage store error, downgrading `fresh` to `stale`). Because
  coverage omissions are warning-backed, scopes without an active generation or
  without matching `aws_warning` facts emit no coverage omission, Inspector v2
  `DISABLED` accounts and zero-detector GuardDuty regions emit no warning and
  are not reported as `coverage.not_subscribed`, count-aggregation metadata
  warnings (`ListFindingAggregations`) are excluded, and with Security Hub
  cross-region aggregation enabled, warnings are recorded on the aggregator
  region scope, so filtering only by a linked region does not surface them.
- `scripts/seed/parity_overlays_12631.py` + `scripts/seed/render.py` reproduce
  `contracts/tool-registry/v1/tool_definitions.json` byte-for-byte from
  pre-`#12631` seed facts and pass future upstream rewording through untouched
  (`scripts/seed/test_render_12631.py`, imported by
  `scripts/seed/test_render.py`).
- `internal/router/testdata/catalog_seeding_goldens.json`: all 14 `seeded_top5`
  rankings and 12 of 14 `catalog_free_top5` rankings remain unchanged;
  `"get file content"` swaps `catalog_free_top5` ranks 4/5
  (`get_file_lines` <-> `search_file_content`) and
  `"search semantic context"` swaps `catalog_free_top5` ranks 3/4
  (`get_entity_context` <-> `search_file_content`) due to the BM25 corpus
  average-document-length adjustment from the expanded description wording.
- Pinned by `TestSecurityFindingsCoversRouteReadKeys`,
  `TestDevSecOps106NewToolsCoverRouteReadKeys/count_security_findings`, and
  `Render12631Test`.

## Wave 2-D Ecosystem Dependency Graph Parity (`eshu-hq/eshu#12639` / `#12675` / `#12697`)

Appendix overlay appending `get_ecosystem_dependency_graph` at 0-based position
207 (`207 -> 208` tools) after `get_repo_working_context` (`#12675`), upgraded
in `#12697` with keyset pagination, compact `include_edges` projection,
tightened `platform` scope wording, and a tool-specific over-budget recovery
hint:

- **`get_ecosystem_dependency_graph`** -> `GET /api/v0/ecosystem/dependency-graph`:
  bounded ecosystem dependency graph across indexed repositories
  (capability `platform_impact.context_overview`). Accepts optional `scope`
  (`platform` | `connected` | `all`, default `connected`), optional `match`
  (array of up to 32 glob strings matched against repository name or
  `repo_slug`, comma-joined into `?match=` when non-empty, fail-closed on
  non-string or empty elements), optional `include_summaries` (boolean,
  default `true`, forwarded as `"true"` / `"false"` when explicitly set),
  optional `include_edges` (boolean, default `true`, omitting verbose per-edge
  `edges[]` objects when `false` while keeping compact `dependencies[]`),
  optional `limit` (integer `1..500`, default `200`), and optional `cursor`
  (opaque keyset continuation cursor from `data.next_cursor`;
  `additionalProperties: false`, `required: []`, no top-level `anyOf`/`oneOf`,
  no `maxLength`). Returns `org`, `generated_at`, `scope`, `total_count`,
  `total_repos`, `has_more`, `truncated`, optional `next_cursor`, and
  `repositories` (each carrying `id`, `name`, `repo_slug`, optional
  `file_count`/`entity_count`/`languages`/`entity_types`, sorted `dependencies`,
  and optional outgoing verified cross-repo `edges` including `target_id` and
  Crossplane `SATISFIED_BY`).

Overlay, validation, and golden details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from upstream
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` (SHA-256
  `422218043d28124697ef3248db517b35273bbf474eb165119c8f678266471233`).
- `scripts/seed/parity_overlays_12675.py`, `scripts/seed/parity_overlays_12697.py`,
  and `scripts/seed/render.py` reproduce `tools.json`, `tool_definitions.json`,
  and `sweep_resolutions.json` byte-for-byte from pre-`#12675` (207-tool) and
  pre-`#12697` seed facts (`scripts/seed/test_render_12675.py`,
  `scripts/seed/test_render_12697.py`).
- Route dispatch lives in `internal/dispatch/routes_ecosystem.go`
  (`ecosystemDependencyGraphRoute`), bounded summary formatter in
  `internal/dispatch/summaries.go` + `internal/dispatch/summaries_domain.go`
  (`summarizeEcosystemDependencyGraph`), tool-specific over-budget
  `recovery_hint` in `internal/dispatch/budget_recovery.go` (while opaque
  keyset pagination stays excluded from `knownListToolSpecs` so over-budget
  pages fail closed without fabricating cursors), collector readiness mapping in
  `internal/router/readiness_map.go` (`kindsGit`), and full 208-tool bijection
  sweep coverage in `internal/dispatch/testdata/sweep_args.json` +
  `internal/dispatch/resolve_test.go`.
- `internal/router/testdata/catalog_seeding_goldens.json`: under the `207 -> 208`
  BM25 corpus update (rebased onto `#12631`), catalog-free `"get file content"`
  swaps slots 4 and 5 (`get_file_lines`, `search_file_content`); all 14 seeded
  goldens and all other 13 catalog-free goldens remain unchanged, and `#12697`
  leaves `catalog_seeding_goldens.json` unchanged.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `TestEcosystemDependencyGraphCoversRouteReadKeys`,
  `internal/dispatch.TestEcosystemDependencyGraphRouteResolution`,
  `internal/dispatch.TestEcosystemDependencyGraphDispatchAndSummary`,
  `internal/dispatch.TestEcosystemDependencyGraphOverBudgetFailsClosedWithToolSpecificHint`,
  `internal/dispatch.TestEcosystemDependencyGraphRouteForwardedKeysDeclaredInSchema`,
  `internal/dispatch.TestSchemaVsHandlerContractParity`,
  `internal/router_test.TestEcosystemDependencyGraph12675SchemaTitleReadinessAndRanking`,
  and `internal/dispatch.TestResolveSweepMatchesSeed`.

## Wave C Query Parity (`eshu-hq/eshu#12639` / `#12709` / `#12710` / `#12711`)

Contract and dispatcher parity updates across three existing tools (tool count
stays 208; `tools.json`, `CUTOVER_OWNERSHIP.md` (no new routes, query/body
parameters only), and `router_catalog` are unchanged, and
`sweep_resolutions.json` is unchanged because every existing sweep row still
resolves byte-identically). `scripts/seed/render.py` re-applies the Wave C
overlay (`scripts/seed/parity_overlays_wave_c.py`:
`apply_contract_parity_wave_c`, 11 applications) so re-rendering from
pre-Wave C seed facts reproduces `tool_definitions.json` byte-for-byte
(pinned by `scripts/seed/test_render_wave_c.py`, including idempotency and
future-facts passthrough):

- **`#12709` (`list_relationship_edges`, `eshu` pre-merge branch `t3/aa67b40c`
  `3e525aa899` + `1fd96e88f5`)**: `contracts/tool-registry/v1/tool_definitions.json`
  adds optional string `cursor` ("Opaque next_cursor token from the preceding
  page to continue keyset pagination for the same verb and source_tool.",
  verbatim upstream), rewrites the paging sentence to the
  `truncated`/`has_more`/`next_cursor` contract (verbatim upstream), documents
  repository-level `DEPENDS_ON` parity alongside workloads plus the
  `SATISFIED_BY` and `READS_REMOTE_STATE` verbs (from the upstream OpenAPI
  contract), and extends the `verb` examples with `SATISFIED_BY` and
  `READS_REMOTE_STATE` (mirroring upstream OpenAPI). `verb` carries no closed
  enum in the served contract, so no enum changes. `required` stays `["verb"]`.
  `internal/dispatch/relationships/edge_routes.go` forwards a present
  non-empty string `cursor` verbatim in the `POST /api/v0/relationships/edges`
  body (absent, null, and empty cursors are omitted per the satellite cursor
  convention; a present non-string cursor fails closed with
  `cursor must be a string`, mirroring upstream). `list_relationship_edges`
  stays out of `knownListToolSpecs`: the cursor is an opaque server token, so
  over-budget pages fail closed instead of minting cursors. The new
  satellite-side `summarizeRelationshipEdges` (`internal/dispatch/summaries.go`
  + `internal/dispatch/summaries_domain.go`) surfaces the verb, edge count,
  `source_tool`, and the `truncated` / `next_cursor` continuation (upstream
  core has no dedicated edges summarizer; the generic envelope summary cannot
  recognize the `edges` row shape).
- **`#12710` (`list_indexed_repositories`, `eshu` pre-merge branch `t3/58a88fbb`
  `1ed1adab13` + `951c4561dc`)**: `tool_definitions.json` adds optional string
  `org` and optional boolean `include_stubs` (default `false`), and updates the
  tool description to document default stub exclusion — all verbatim upstream.
  `internal/dispatch/routes_repositories.go` forwards trimmed non-empty `org`
  and explicit `include_stubs` (`"true"`/`"false"`, omitted when absent or
  null) as query parameters to `GET /api/v0/repositories`.
- **`#12711` (`get_ecosystem_dependency_graph`)**: `tool_definitions.json` adds
  optional string `org`, optional boolean `include_stubs` (default `false`),
  optional `verbs` (array of up to 16 closed-enum relationship verbs), and
  optional `exclude_tools` (array of up to 32 `source_tool` extractor tokens),
  keeping `additionalProperties: false`, `required: []`, no top-level
  `anyOf`/`oneOf`, and no `maxLength`. The tool description documents the new
  filters and `edges_truncated`. Upstream core has no MCP tool for this
  endpoint, so the MCP wording is authored satellite-side from the core HTTP
  contract (the `#12631` precedent). `internal/dispatch/routes_ecosystem.go`
  forwards `org`/`include_stubs` verbatim and comma-joins non-empty `verbs`
  and `exclude_tools` arrays (`[]string` and `[]any`, fail-closed on
  wrong-typed or empty elements via the generalized
  `joinEcosystemStringListArg`; `match` error strings are unchanged).
  `summarizeEcosystemDependencyGraph` appends `edges_truncated` only when the
  response carries it as true, distinguishing a capped edge set from an
  ordinary `has_more` page.

Overlay, validation, and golden details:
- Older seed tests chain the Wave C strip (`strip_wave_c_overlay` at the head
  of `strip_12237_overlay`, plus `strip_12697_overlay(strip_wave_c_overlay())`
  in `test_render_12697.py`) so their historical pre-states reconstruct
  exactly; `test_render_12675.py` and `test_render_12697.py` assert the
  downstream Wave C applications (5 and 11). The `pre_12319` untouched-definitions
  hash is re-pinned (`d08b99bd…`); the untouched-sweep hash is unchanged.
- `internal/router/testdata/catalog_seeding_goldens.json` updates 1
  catalog-free cell shifted by the lengthened tool descriptions (`"get file
  content"` swaps ranks 4/5 to `search_file_content`, `get_file_lines`); all
  14 seeded goldens and the other 13 catalog-free goldens are unchanged.
- Pinned by `TestRelationshipEdgesDeclaresCursorAndVerbParity`,
  `TestIndexedRepositoriesDeclaresOrgAndIncludeStubs`,
  `TestWaveCEcosystemDescriptionDocumentsFilters`,
  `TestEcosystemDependencyGraphCoversRouteReadKeys` (now 10 properties),
  `internal/dispatch/relationships.TestEdgeRouteForwardsCursorAndRejectsNonStringCursor`,
  `internal/dispatch.TestIndexedRepositoriesRouteForwardsOrgAndIncludeStubs`,
  `internal/dispatch.TestEcosystemDependencyGraphWaveCFiltersRouteResolution`,
  `internal/dispatch.TestEcosystemDependencyGraphWaveCFiltersRejectBadElements`,
  `internal/dispatch.TestEcosystemDependencyGraphSummarySurfacesEdgesTruncated`,
  `internal/dispatch.TestRelationshipEdgesSummarySurfacesCursorPaging`,
  `internal/dispatch.TestEcosystemDependencyGraphRouteForwardedKeysDeclaredInSchema`,
  `internal/dispatch.TestSchemaVsHandlerContractParity`,
  `internal/router_test.TestWaveCQueryParityValidation`, and
  `internal/dispatch.TestResolveSweepMatchesSeed`.

## Supply-Chain MCP Parity (`eshu-hq/eshu#12259`)

Appendix overlay appending eleven tools at 0-based positions 208-218
(`208 -> 219` tools) after `get_ecosystem_dependency_graph`, in upstream
`ReadOnlyTools` order (`eshu` pre-merge branch at `e1135c5fca`). Definitions,
examples, router catalog rows (cost, canonical flag, intents), and default
sweep rows are the verbatim output of the upstream seed emitter at that
commit; titles come from the `#110` humanizer.

Parity wrappers over HTTP routes that already existed:

- **`list_container_images`** -> `GET /api/v0/images`: graph-backed OCI
  image inventory; optional `digest`, `repository_id`, `tag`, `limit`
  (`1..200`, default `50`), `offset` (default `0`).
- **`list_package_dependency_chains`** ->
  `GET /api/v0/package-registry/dependency-chains`: required `repository_id`,
  keyset `after_correlation_id`, `limit`.
- **`list_dependencies`** -> `GET /api/v0/dependencies`: `direction`
  (`forward` | `reverse`), `package` (required by the handler for `reverse`),
  `ecosystem`, paired keyset `after_name` / `after_edge`, `limit`.
- **`list_repository_manifest_dependencies`** ->
  `GET /api/v0/repository/manifest-dependencies`: required `repository_id`,
  boolean `include_dev_dependencies` (forwarded only when set to a boolean),
  paired keyset `after_observed_at` / `after_fact_id`, `limit`.
- **`list_advisories`** -> `GET /api/v0/supply-chain/advisories`: `severity`,
  `ecosystem`, `q`, three-state boolean `kev` (omitted when unset, explicit
  `false` forwarded), numeric `after_cvss` with `after_advisory_key`, `limit`.
  A non-boolean `kev` is refused twice: the edge schema rejects it with
  `mcp_router_invalid_arguments` on both `call_tool` and direct `tools/call`,
  and the route builder returns `kev must be a boolean` before any core call
  (mirroring upstream `optionalBool`).
- **`get_vulnerability_detail`** ->
  `GET /api/v0/supply-chain/vulnerabilities/{advisory_id}`: required
  `advisory_id`, path-escaped as one segment.

Migration 497/498 current-state read-model search tools:

- **`list_sbom_components`** -> `GET /api/v0/supply-chain/sbom-components`
  (`sbom_components_current`).
- **`list_code_scanning_alerts`** ->
  `GET /api/v0/supply-chain/code-scanning/alerts`
  (`security_scanning_alerts_current`, metadata only).
- **`list_secret_scanning_alerts`** ->
  `GET /api/v0/supply-chain/secret-scanning/alerts`: strictly metadata-only.
  The filters are classifications (`state`, `secret_type` as a detector
  pattern id, `validity`, `resolution`, `provider`, `repository_id`,
  `scope_id`); the handler returns no raw secret, matched snippet, SARIF
  message, or free-text comment, and the satellite summary echoes only the
  count and the first `secret_type`.
- **`list_ci_cd_runs`** -> `GET /api/v0/ci-cd/runs` (`cicd_runs_current`).
- **`list_ci_cd_deployments`** -> `GET /api/v0/ci-cd/deployments`
  (`cicd_deployments_current`).

The four read-model listing tools page with an opaque filter-bound `cursor`.
None of the eleven tools joins `knownListToolSpecs`, so an over-budget page
fails closed instead of fabricating a continuation.

Existing tools verified unchanged:

- `list_supply_chain_impact_findings`, `count_supply_chain_impact_findings`,
  and `get_supply_chain_impact_inventory` already declare boolean `kev` and
  the `reachable` | `unreachable` | `unknown` `reachability` enum and forward
  both (`internal/dispatch/supply/chain/impact/routes.go`, kev three-state,
  reachability omitted when empty). The edge schema rejects a non-boolean
  `kev` and an out-of-enum `reachability` before dispatch.
- `get_service_story` passes the upstream `supply_chain_posture` section
  through untouched (the secret-scanning block stays `metadata_only: true`),
  and its summary does not echo posture content.
- `investigate_resource` and `trace_resource_to_code` forward
  `ContainerImage`, `Package`, `SBOMDocument`, and `AdvisoryGroup` anchors
  verbatim through `resource_id` / `query` and `start`; upstream resolves them
  through the default selector label set, and the upstream MCP schema keeps
  the `resource_type` enum unchanged, so the satellite does too. Core's
  `supply_chain_context` section passes through untouched.

Overlay, validation, and golden details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from upstream
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at `e1135c5fca` (SHA-256
  `ee827fc00437accc02a055e5b78fdb0d34ceefbf78cff37bd4e51bf802a7766b`; adds the
  five read-model routes and the `GET /api/v0/ecosystem/dependency-graph` row).
- `scripts/seed/parity_overlays_12259.py` and `scripts/seed/render.py`
  reproduce `tools.json`, `tool_definitions.json`, and
  `sweep_resolutions.json` byte-for-byte from pre-`#12259` (208-tool) seed
  facts (`scripts/seed/test_render_12259.py`); `strip_12259_overlay` is
  chained into `strip_12675_overlay`, and the pre-`#12319` untouched-region
  hashes are re-pinned for the new tail.
- Route dispatch: `internal/dispatch/container/image/routes.go`,
  `internal/dispatch/package/registry/routes.go`,
  `internal/dispatch/cicd/routes.go`, and the new
  `internal/dispatch/supply/chain/readmodel` package (adapted in
  `internal/dispatch/routes_supply_chain.go`, which propagates the typed
  route error). Summaries in `internal/dispatch/summaries.go` and
  `internal/dispatch/summaries_supply_chain.go`. Collector readiness in
  `internal/router/readiness_map.go` (`oci_registry`, `package_registry`,
  `git`, `vulnerability_intelligence`, `sbom_attestation`, `security_alert`,
  `ci_cd_run`).
- `internal/router/testdata/catalog_seeding_goldens.json`: under the
  `208 -> 219` BM25 corpus update, seeded `"search file content"` swaps slots
  4/5 (`resolve_entity` <-> `search_entity_content`), seeded
  `"get file content"` replaces slot 5 `resolve_entity` with `get_file_lines`,
  and catalog-free `"get file content"` swaps slots 4/5 (`search_file_content`
  <-> `get_file_lines`). No new tool enters any golden top 5.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `TestSupplyChain12259SchemasMatchUpstreamCensus`,
  `TestSupplyChain12259TypedFilters`,
  `internal/dispatch.TestSupplyChain12259ResolveRoutes`,
  `internal/dispatch.TestListAdvisoriesRejectsNonBooleanKEVThroughDispatch`,
  `internal/dispatch.TestServiceStoryDispatchPreservesSupplyChainPosture`,
  `internal/dispatch.TestResourceTraceToolsForwardSupplyChainAnchors`,
  `internal/dispatch.TestSupplyChain12259Summaries`,
  `internal/dispatch.TestSchemaVsHandlerContractParity`,
  `internal/dispatch.TestResolveSweepMatchesSeed`,
  `internal/dispatch/supply/chain/readmodel` route tests,
  `internal/router.TestCallSupplyChain12259ValidAndInvalid`,
  `internal/router_test.TestFindToolDiscoversSupplyChain12259Tools`, and
  `Render12259Test`.

## Goal 5 Wave 3B MCP Parity (`eshu-hq/eshu#12264`, PR `#12830`)

Appendix overlay appending four tools at 0-based positions 219-222
(`219 -> 223` tools) after `list_ci_cd_deployments`, in upstream
`ReadOnlyTools` order (`eshu/main` merge commit
`dabf57564bb7e3415a5b1db1487d9668d99fd208`), and adding filter parity across
seven existing tools. Definitions, examples, router catalog rows (cost,
canonical flag, intents), and default sweep rows are verbatim from
`dabf57564bb7`; titles come from the `#110` humanizer.

New 1:1 read-model and search tools:

- **`list_vault_inventory`** -> `GET /api/v0/vault/inventory`
  (`vault_inventory_current`): optional `scope_id` (required for scoped
  tokens), `vault_cluster_id`, `namespace`, closed-enum `entity_kind`,
  `mount_path`, `role_name`, `policy_name`, `kv_path`, `capability`, `cursor`,
  and `limit` (`1..200`, default `50`; non-positive limits forwarded verbatim
  so core rejects them with HTTP 400). Never exposes secret values, tokens,
  leases, credentials, raw IAM ARNs, or ServiceAccount names; summary renders
  structural `entity_key` only.
- **`list_work_items`** -> `GET /api/v0/work-items` (`work_items_current`):
  optional `scope_id`, `provider`, `project_key`, `status`, `issue_type`,
  `priority`, `epic_key`, `sprint_name`, `sprint_state`, `label`, `component`,
  `linked_repository_id`, `q`, `cursor`, and `limit` (`1..200`, default `50`;
  non-positive limits forwarded verbatim). Never returns assignee or reporter
  identity.
- **`get_work_item_detail`** -> `GET /api/v0/work-items/{work_item_key}`
  (`work_items_current`): required `work_item_key` (path-escaped), optional
  `scope_id`, `provider`. Blank keys and reserved sibling route `"evidence"`
  (case-insensitive) fail closed before dispatch with
  `*routecontract.MissingSelectorError` (`mcp_router_invalid_arguments`)
  keeping upstream's exact refusal text.
- **`search_documentation`** -> `GET /api/v0/documentation/search`: optional
  `q`, `source_system`, `space_key`, `document_class`, `fact_kind`, `scope_id`,
  `generation_id`, `repo`, `target_kind`, `target_id`, `service_id`,
  `source_id`, `document_id`, `section_id`, `updated_since`, `cursor`, and
  `limit` (`1..200`, default `50`; non-positive limits forwarded verbatim).

Filter parity on existing tools:

- **`list_secrets_iam_identity_trust_chains`** and
  **`list_secrets_iam_secret_access_paths`**: added optional `vault_role`,
  `vault_mount`, `vault_policy`, `kv_path`, and `capability` filters (omitted
  when empty so existing default queries stay unchanged) and updated both
  required-selector edge-contract sentences to include the structural Vault
  selectors (`vault_role`, `vault_mount`, `vault_policy`, `kv_path`;
  `capability` remains filter-only).
- **`list_cloud_resource_inventory`**: added optional `resource_type`,
  `region`, and `q` filters.
- **`list_cloud_resources`** and **`count_cloud_resources`**: added optional
  `project_id` and `subscription_id` filters. (`count_cloud_resources.offset`
  is synced in the `#141` Wave 12 overlay below; the uniform core-side `fields`
  projection property remains deferred to the `#12740` full core reseed.)
- **`list_documentation_facts`** and **`list_documentation_findings`**: added
  optional `source_system`, `space_key`, and `document_class` filters, and
  switched `limit` forwarding to `intString(args, "limit", 50)` so non-positive
  limits are forwarded verbatim for HTTP 400 validation.
- **`get_service_story`**, **`investigate_resource`**, and
  **`trace_resource_to_code`**: upstream `#12264` wired Jira work items,
  Confluence runbooks, Vault withholding, and Knowledge/Vault anchor types
  purely in the core query layer with no MCP tool schema or route changes, so
  the satellite passes them through untouched.

Overlay, validation, and golden details:
- `docs/source/CUTOVER_OWNERSHIP.md` synced verbatim from upstream
  `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at `dabf57564bb7` (SHA-256
  `945fd4b11eb68d85006585ceb06b31c51728c2e26a2385833a881bd89e97db78`; adds the
  four `#12264` routes plus intermediate core routes
  `GET /api/v0/repositories/by-language/count` and
  `POST /api/v0/auth/setup/complete`).
- `scripts/seed/parity_overlays_12264.py` and `scripts/seed/render.py`
  reproduce `tools.json`, `tool_definitions.json`, and
  `sweep_resolutions.json` byte-for-byte from pre-`#12264` (219-tool) seed
  facts (`scripts/seed/test_render_12264.py`); `strip_12264_overlay` is
  chained into `strip_12259_overlay`, and the pre-`#12319` untouched-region
  hashes are re-pinned.
- Route dispatch: `internal/dispatch/access/posture/routes.go`,
  `internal/dispatch/routes_cloud_inventory.go`,
  `internal/dispatch/routes_documentation.go`,
  `internal/dispatch/routes_work_item.go`, and `internal/dispatch/resolve.go`.
  Summaries in `internal/dispatch/summaries.go` and
  `internal/dispatch/summaries_knowledge_vault.go`. Collector readiness in
  `internal/router/readiness_map.go` (`vault_live`, `jira`, `documentation`).
- `internal/router/testdata/catalog_seeding_goldens.json`: under the
  `219 -> 223` BM25 corpus update, `"how do BT leads work"` ranks
  `get_work_item_detail` and `list_work_items` alongside
  `list_work_item_evidence` in both seeded and catalog-free top 5, seeded
  `"search file content"` moves `resolve_entity`/`list_repository_files` to
  slots 4-5, catalog-free `"who owns this repository"` swaps slots 3-4, and
  `"search semantic context"` surfaces `search_documentation` at slot 3
  (catalog-free) and swaps slots 3-4 (seeded); all remaining goldens stay
  unchanged.
- Pinned by `TestRegistryReseedKnowledgeVault12264`,
  `TestKnowledgeVault12264SchemasMatchUpstreamCensus`,
  `TestKnowledgeVault12264EnumAndLimitBounds`,
  `internal/dispatch/access/posture.TestRouteVaultInventoryAndVaultFilters`,
  `internal/dispatch.TestKnowledgeVault12264RoutingAndFilterParity`,
  `internal/dispatch.TestKnowledgeVault12264EdgeCasesF11`,
  `internal/dispatch.TestKnowledgeVault12264Summaries`,
  `internal/dispatch.TestSchemaVsHandlerContractParity`,
  `internal/dispatch.TestResolveSweepMatchesSeed`,
  `internal/router.TestCallKnowledgeVault12264ValidAndInvalid`,
  `internal/router_test.TestFindToolDiscoversKnowledgeVault12264Tools`, and
  `Render12264Test`.

## Security triage parity (eshu-hq/eshu-mcp#136, Wave 3 of eshu-hq/eshu#12859)

Syncs Wave 2 core security triage APIs and `#12858` bounded CloudTrail activity
reads (`223 -> 225` tools) via `scripts/seed/parity_overlays_136.py`:

- `list_security_findings` (`GET /api/v0/security/findings`): exposes and
  forwards `until`, `first_seen_since`, `first_seen_until`, `remote_ip`,
  `principal_arn`, `access_key_id`, `role_session_name`, `include_samples`
  (default `false`), `paged`, and `view` (`compact|full`, default `full`),
  preserving `actor_summary`, `is_sample`, `paged`, `incident_count`, and
  `linked_incidents`.
- `count_security_findings` (`GET /api/v0/security/findings/summary`): exposes
  and forwards `until`, `first_seen_since`, `first_seen_until`, `remote_ip`,
  `principal_arn`, `access_key_id`, `role_session_name`, `include_samples`, and
  `sort` (`count_desc|critical_desc|key_asc`, default `count_desc`).
- `get_incident_context` (`GET /api/v0/incidents/{id}/context`): documents and
  passes through `linked_security_findings` and includes the linked finding
  count in `summarizeIncidentContext` when non-empty.
- Appends two closed-world read-only tools at positions 223-224:
  - `get_security_findings_coverage` -> `GET /api/v0/security/findings/coverage`
  - `get_security_cloudtrail_activity` -> `GET /api/v0/security/cloudtrail/activity`
    (stored active-generation PostgreSQL summaries; never executes live AWS API calls)
- Adds `"summaries"` to `internal/fields.collectionKeys` so universal `fields`
  projection and generic `resultpage` offset auto-paging apply to
  `get_security_cloudtrail_activity` alongside `rows` on
  `get_security_findings_coverage`.
- Expands `router_catalog` intents and pins BM25 ranking in
  `internal/router/parity_136_discovery_test.go`, schema parity in
  `parity_136_schema_test.go`, dispatch/budget parity in
  `internal/dispatch/parity_136_test.go` and
  `internal/dispatch/security/route_136_test.go`, and deterministic re-render
  reproduction in `scripts/seed/test_render_136.py`.

## Selector precedence and decision table (eshu-hq/eshu-mcp#75)

The tool descriptions now state, per family, which selector wins and when to
use one repo tool over another. No tool is removed or renamed. The arbiter
ruling (#75) is "reject conflicting selectors; identical or agreeing values
are accepted; keep first-wins only where it is already pinned":

- **Service selectors** (`get_service_story`, `list_service_api_endpoints`,
  `list_service_downstream_consumers`, `get_service_intelligence_report`):
  `service_id` > `workload_id` > `service_name`, first-wins — already pinned
  by `TestListServiceAPIEndpointsSelectorPrecedence` and
  `TestListServiceDownstreamConsumersSelectorPrecedence`, so it is documented
  in place, not changed. `investigate_service`: `service_id` > `service_name`.
- **Repository filter** (`repo`, `repository_id`, `repo_id`): the three are
  aliases for one filter and are now refused when conflicting
  (`serviceStoryRepositorySelector` returns an error naming both), accepted
  when identical. This was previously silent first-wins, documented nowhere;
  it is now a RED/GREEN-pinned route refusal in
  `internal/dispatch/service/context`.
- **Repo filter applicability**: the `repo`/`repository_id`/`repo_id` field
  descriptions said "used with service_name"; they now say the filter applies
  with every service selector (`service_id`, `workload_id`, or `service_name`).
- **Decision table**: `get_repo_summary` for counts and languages,
  `get_repo_context` for relationships, consumers, and API surface,
  `get_repo_story` for a narrative with sections and drilldowns. The sentence
  is appended to the three repo tool descriptions and the five service-family
  descriptions.

Description changes land in `scripts/seed/render.py` (the
`SELECTOR_CONTRACT_SENTENCES` and `SELECTOR_FIELD_DESCRIPTIONS` tables), then
re-render at the unchanged source commit `dd63fcfe4d`, so no hand edits. The
sentences are pinned by `TestSelectorPrecedenceContractText` and the field
wording by `TestRepoFilterFieldDescriptions`, in the style of the #61
`TestDeliberateSelectorContractText`. `TestResolveRouteRefusesMissingSelector`
is unchanged (the refusal table has no repo-conflict rows).

Edge cases noted: a non-handle `service_id` is dropped from the query
(`canonicalWorkloadIdentifier`); a plain name in `workload_id` goes into the
path only; the repo-filter conflict check trims both aliases before comparing.

Proof: `python3 scripts/check-parity.py`, `go test ./internal/dispatch/...`,
`go test .`, `go vet ./...`, and the new pins above.

## Edge credential admission (eshu-hq/eshu-mcp#48, #50)

The edge door check classifies credentials by shape and does not admit them.

- A dotted Bearer credential is a JWT attempt and is verified at the door.
- A dotless Bearer (Eshu personal and scoped tokens) and any non-Bearer scheme
  forward as a `fwd:` principal. The edge then asks core to admit it before it
  serves `initialize`, `tools/list`, `ping`, or the `GET /sse` session mint,
  which is what core does for every method (eshu-hq/eshu-mcp#50, the owner
  ruling on #27). Core still admits `tools/call` on dispatch.
- The admission probe is `GET /api/v0/capabilities?limit=1` with the caller's
  `Authorization` header verbatim. It is authenticated, carries no tenant data,
  and core lets every credential class it accepts call it. A 200 admits; a 401
  is relayed with core's `WWW-Authenticate` (the edge's own challenge when core
  sent none); a 403 is relayed as a 403 without a challenge; any other status,
  a timeout, or no answer fails closed with a retryable 503. Decisions are
  cached by credential hash: 30 seconds for an admit, 10 seconds for a denial,
  never for a 503, and at most 4096 entries; a full cache evicts the entry
  closest to expiry, so a repeated credential still costs one probe per TTL.
  A revoked credential can keep reaching
  the locally served methods for up to the admit TTL; `tools/call` is
  re-admitted by core every time. The shared key and an edge-verified JWT never
  probe.
- `/healthz` reports `admission` counters (`admitted`, `denied`, `unavailable`,
  `cache_hit`) so an operator can tell a core outage from a denial storm.
- The admission-cache key is the canonical principal, so spellings that fold
  (scheme case, whitespace around the scheme and secret) share one cached
  decision, while the probe forwards the caller's header verbatim. A spelling
  core would treat differently could therefore ride a sibling spelling's cached
  decision for up to the TTL. The fold follows core's bearer parsing
  (`go/internal/query/auth.go`: first space, `TrimSpace` on both parts) except
  that the edge trims the whole header first (see the leading-whitespace note
  under the forwarded-principal bullet), and a
  caller must already hold the secret; core's tolerance for other variants
  beyond that parser is unverified.
- Operator constraint: core treats exactly three non-empty dot-separated
  segments as a JWT; any other shape falls through to its token registries.
  The edge treats any dotted Bearer as a JWT attempt. A token in
  `ESHU_SCOPED_TOKENS_FILE` that contains a dot is therefore refused at the
  edge, although core would accept it unless it has the three-segment JWT
  shape. Use dotless tokens.
- The edge denial log line carries the same message and `iss` and `outcome`
  keys as core's `deny()` line, plus `method` and `path`. The E2E scraper
  matches on the message and `outcome`.

### Admission latency (eshu-hq/eshu-mcp#50)

`go test ./internal/mcpserver -run '^$' -bench AdmissionRequest -benchtime=200x -count=5`
drives `ping` behind the production admission middleware against a fake core
whose probe takes a fixed 5ms (arm64 Linux, 16 cores). Ranges over five runs:

| Path | Per request | Core probes per request |
| --- | --- | --- |
| Cache hit (inside the 30s admit TTL) | 6.4-7.9 microseconds | 0 |
| No cache (every request probes) | 5.24-5.31 ms | 1 |

The uncached time is the 5ms fake-core delay plus roughly 0.24-0.31 ms of
loopback HTTP round trip and `time.Sleep` timer slack in the benchmark harness;
it is not an estimate of edge middleware cost (the cache-hit row is the
middleware cost). The cache removes the probe from every request after the
first inside the TTL. The ratio scales with real core latency; rerun the
benchmark with `admissionProbeDelay` set to a measured value to size it for a
deployment.

## SSE session bound (eshu-hq/eshu-mcp#50)

`GET /sse` mints a session, a buffered channel, and a handler goroutine that
live until the client disconnects. Each principal may hold at most
`32` concurrent sessions (`ESHU_MCP_MAX_SSE_SESSIONS_PER_PRINCIPAL` overrides
it; a malformed or non-positive value fails the boot).

- The key is the principal the session already binds to for the
  `POST /mcp/message` mismatch check: an opaque credential hash, or `shared`
  for the deployment key. The shared key is one principal, so every caller
  behind it shares one allowance; raise the cap for a team on a shared key.
- Forwarded principals are canonical: the scheme is lowercased and the secret's
  surrounding whitespace dropped before hashing, on both the verifier and
  no-verifier paths, so `Bearer x`, `bearer x`, and `Bearer  x` are one
  principal and one allowance. The cut matches core's bearer parsing (first
  space, then `strings.TrimSpace` on scheme and secret), so whitespace glued to
  the scheme (`Bearer\t x`) folds too; a separator-free form core refuses
  (`Bearer\tx`) never passes admission. The secret stays case-sensitive. The
  shared key is matched with the same case-insensitive scheme on both paths.
  One difference from core: the edge trims the whole header before cutting,
  while core cuts the raw header. A header with leading non-ASCII whitespace,
  such as an NBSP followed by a space before the scheme, can therefore be keyed
  as the same principal as its trimmed sibling. The caller must already hold
  the secret, core still refuses that spelling on dispatch, and the process
  ceiling bounds the effect.
- A process-wide ceiling (default 2048, `ESHU_MCP_MAX_SSE_SESSIONS_TOTAL`)
  backs the per-principal cap for what it cannot see: many distinct valid
  credentials, or a spelling the edge keys differently from core. Over the
  ceiling the answer is the same 429 with the same neutral body (`too many open
  sessions; close one or retry shortly`).
- With transport auth off (the loopback escape hatch) every session has an
  empty principal and shares one anonymous allowance, so that mode is bounded
  too.
- A request over the cap gets `429` with `Retry-After: 5` and a JSON-RPC
  error, code `-32002`, before any stream header is written. The slot is
  taken in the same critical section that inserts the session and returned
  when the connection closes, so concurrent mints cannot pass the cap and a
  reconnecting client frees its own stale slot.
- Client behavior: an `EventSource`-style client may treat a non-200 as fatal
  and not honor `Retry-After`, so a refused client may not retry on its own.
  A slot held by a dead peer frees only when its handler returns (the next
  failed write or keepalive, or context cancel), so a reconnect storm can
  briefly consume slots against the cap. Operators behind a shared key should
  raise the cap (`ESHU_MCP_MAX_SSE_SESSIONS_PER_PRINCIPAL`) above their
  expected concurrent clients plus reconnect overlap.
- `/healthz` reports `sse.active` (live sessions) and `sse.rejected`
  (refusals since start, both bounds counted together). The refusal log line
  carries `outcome` `sse_session_cap_reached` (principal at its cap) or
  `sse_session_ceiling_reached` (process ceiling) and the limit, never the
  principal.

## Required-argument wire shape (eshu-hq/eshu-mcp#61)

Deliberate divergence from the source census, not a parity break. The
source schemas omit arguments core handlers unconditionally require, and
the destination forwards the omission: core answers those calls with a
plain-text HTTP 400 (`{"error","detail"}`, never the canonical envelope),
which the dispatcher renders as `HTTP 400: ...` text, while route-level
refusals render as plain `<arg> is required` text. Neither reaches the
canonical `mcp_router_invalid_arguments` envelope, which only router-side
schema validation produces.

- Unconditional single requirements now live in the declared schemas, so
  `call_tool` answers the envelope without dispatching: `find_blast_radius`
  requires `target_type` (core `impact/blast_radius.go` rejects an empty
  one), and `compose_replatforming_plan` requires `scope_kind` (core
  `replatforming_plan_handler.go` rejects a missing or unsupported one and
  the OpenAPI spec lists it schema-level `required`). No other tool has a
  schema-level core requirement its schema omits: every remaining gap is an
  anyOf anchor group the schema cannot express (the OpenAI MCP contract
  test forbids a top-level anyOf/oneOf), a conditional target, or a
  dispatcher-defaulted limit the handler never sees missing.
- The anyOf and conditional requirements live in the tool descriptions as
  the edge contract (e.g. "Provide scope_id or account_id"), proved
  against the handler refusal texts in `go/internal/query` at the source
  commit and pinned by `TestDeliberateSelectorContractText`; the
  route-builder refusals are pinned by
  `TestResolveRouteRefusesMissingSelector`, and the envelope by the
  `call_tool` tests in `internal/router/call_invalid_arguments_test.go`.

### Missing-selector structured refusal (eshu-hq/eshu-mcp#73, slice 1)

Deliberate divergence from the plain-text rendering above. Six tools whose
schemas deliberately stay open (the `get_repo_summary` repo_id/repo_name
pair and the service selector groups) pass the schema gate and previously
fell through to the plain-text route refusal. Those refusals now carry
`routecontract.MissingSelectorError` (tool plus selector fields in route
precedence order) and render the canonical
`mcp_router_invalid_arguments` envelope with `details.tool` and
`details.fields`, on both the direct `tools/call` and routed `call_tool`
paths, which share `ToolErrorResultForCall`. Refusal texts are
byte-identical, so `TestResolveRouteRefusesMissingSelector` still holds;
the envelope is pinned by `TestRouteRefusalRendersInvalidArguments` and
`TestCallSelectorRefusalIsInvalidArguments`.

### Typed single-selector refusals (eshu-hq/eshu-mcp#73, slice 2)

The remaining single-selector route refusals — the explicit checks in
`routes_status.go` and `routes_repository_files.go`, and the named-missing
arm of the shared empty-path-segment guard — carry
`routecontract.MissingSelectorError` with byte-identical texts, so both
`tools/call` paths render the structured envelope; pinned by the extended
`selectorRefusalCases` table and `TestDirectSelectorRefusalIsInvalidArguments`.
The empty-list fallback arm and the relationships format errors stay plain
text: with no missing schema-required argument there is no field list to name.

### Capped invalid-arguments echo (eshu-hq/eshu-mcp#73, slice 3)

The `mcp_router_invalid_arguments` envelope a schema-invalid `call_tool`
answers no longer echoes the full `input_schema` and curated `example` —
up to several kilobytes for the supply-chain impact tools, as the issue
measured. The details now carry the failing `field_errors` plus
`argument_names` (the schema's declared argument names, alphabetical and
capped at 50) and a `schema_hint` that points the caller at `find_tool`
for the full schema and example. `find_tool` already returns each
candidate's `inputSchema` and `example`, so nothing is lost: the echo only
moves the full-schema source off the error path. Pinned by
`TestCallInvalidArgumentsEchoIsCapped` and
`TestSchemaArgumentNamesCapsAndSorts`.

Closed-world validation (eshu-hq/eshu-mcp#86) now honors an explicit
`additionalProperties: false`: a key the schema does not declare is rejected
with an `additionalProperties` field error naming it, so a `call_tool` wrapper
typo fails validation instead of dispatching into a route refusal. The router
pair (`find_tool`, `call_tool`), `trace_repo_to_infrastructure`,
`list_deployment_config_inventory`, `list_toxic_exposure_combinations`,
`investigate_host_blast_radius`, `list_security_findings`,
`count_security_findings`, `correlate_cve_end_to_end`, `get_devsecops_posture`,
`rank_remediation_actions`, `count_compute_posture`, `list_compute_posture`,
`get_security_remediation_progress`, `count_trusted_advisor_checks`,
`list_trusted_advisor_checks`, `list_trusted_advisor_resources`,
`get_repo_working_context`, and `get_ecosystem_dependency_graph` (17 of the
223 target tools) declare `additionalProperties: false`, so undeclared argument
keys on those tools fail edge schema validation before reaching dispatch or
core. Following the declare-or-remove follow-ups (#76, #78, #79, #80) landed in
the reseed above, the 3 whole-map pass-through tools declare
`additionalProperties: true`, while the remaining 203 target tools keep
open-world tolerance (`additionalProperties` omitted) until a follow-up adds
`additionalProperties: false`, so a misspelled target selector such as
`service` for `service_name` still reaches the route refusal for now. The per-tool route-read audit behind the eventual full close (the `resolve_entity`
`name` alias, `incident_id`/`run_id` fallbacks, `dead_code`
`exclude_decorated_with` filter, `search_*` `query`/`repo_id`/`rank_cursor`
selectors, and the three whole-map pass-through routes) is recorded in
`docs/route-read-census.md`.

The direct `tools/call` path now validates with the same `ValidateArguments`
the router applies to a `call_tool` target, so a schema-invalid direct call
answers the same `mcp_router_invalid_arguments` result naming the field
instead of reaching the route or core; pinned by
`TestDirectCallValidatesArguments`.

## Wave 12 content, cloud attribute, keyset budget, and CI/CD parity (`eshu-hq/eshu-mcp#141`)

Synced the merged Wave 1–2 core contracts (`eshu#12974`, `#12975`, `#12976`,
part of `eshu#12979`) via the deterministic `scripts/seed/parity_overlays_141.py`
overlay without changing tool count (225) or sweep rows:

- **`search_file_content`** (`eshu#12975`): adds optional `include_lockfiles`
  (boolean, default `false`), `language`, and `path_prefix`, forwards raw
  `include_lockfiles` without coercing omitted values, and documents source-only
  partial-index lockfile exclusion on unscoped `group_by`/`unordered` calls.
- **`search_entity_content`** (`eshu#12975`): adds optional `order`
  (`ordered`/`unordered`), `budget_ms` (`100..10000`), and `include_lockfiles`
  (boolean, default `false`), aligns both description and `limit.description`
  with the 65,536-byte (64 KiB) default reply cap, and fails closed on
  `order="unordered"` in both post-read budget paging and raw-budget retry.
- **`list_cloud_resources`** and **`count_cloud_resources`** (`eshu#12976`):
  adds `attributes` and `attribute_prefix` object filters, raises `q` to
  `minLength: 3` with allowlisted attribute coverage, adds
  `count_cloud_resources.offset` (`0..10000`), enables keyset-aware 64 KiB
  budget trimming for `list_cloud_resources` (pre-projection cursor snapshot,
  re-minted `next_cursor`/`next_args`/`recommended_next_calls`, fail-closed on
  oversized row or missing `after_id`), and enables adaptive raw-budget limit
  halving for `list_cloud_resources`.
- **`list_ci_cd_deployments`** (`eshu#12974`): aligns the `provider` example
  with `github_actions` and documents `collector_readiness`,
  `deployment_coverage`, and `list_ci_cd_runs` recommended-next-call hints on
  anchored empty first pages.
- **`internal/router/testdata/catalog_seeding_goldens.json`**: the `#141`
  description and property updates on the five tools shift BM25 term statistics
  for the `"get file content"` intent, moving `seeded_top5` slot 5 from
  `get_file_lines` to `resolve_entity`; all other golden cells remain unchanged.

## Cloud catalog, relationship, and security-group rule parity (`eshu-hq/eshu-mcp#144`)

Syncs every MCP tool change in core `c31b0a1dedcc..2d6bff996b`
(`eshu#13059`, `#13061`, `#13062`; `225 -> 228` tools) via the deterministic
`scripts/seed/parity_overlays_144.py` overlay. New descriptions and property
specs are verbatim copies of core `go/internal/mcp/cloud/resource_tools.go` and
`go/internal/mcp/security/sg_rules_tools.go` at `2d6bff996b`; the served
schemas add the universal `fields` property and close the top-level object
(`additionalProperties: false`), like the other appended parity tools. No other
core MCP tool changed in that range.

- **`count_cloud_resources`** (`eshu#13059`,
  `GET /api/v0/cloud/resources/summary`): adds `service_kind` to the `group_by`
  enum, adds `include_catalog` (boolean, default `false`; forwarded only when
  present, so core keeps its default), aligns the description with core, and
  adds the `"count cloud resources by service kind"` router intent.
- Appends three closed-world read-only tools at positions 225-227:
  - **`list_cloud_resource_types`** -> `GET /api/v0/cloud/resource-types`
    (`eshu#13059`): supported-type catalog merged with observed counts;
    forwards the provider/service_kind/region/account/origin filters, a present
    `include_catalog` (core default `true`), `limit` (default `100`), and the
    `after_provider`/`after_service_kind`/`after_resource_type` keyset triple.
  - **`list_cloud_resource_relationships`** ->
    `GET /api/v0/cloud/resources/{id}/relationships` (`eshu#13062`): the
    required `id` is escaped with `url.PathEscape` as one path segment, so an
    ARN such as `arn:aws:iam::123456789012:role/app-role` reaches core as
    `.../arn:aws:iam::123456789012:role%2Fapp-role/relationships` (`:` stays
    literal), proven byte-for-byte on the wire by
    `TestParity144RelationshipWireEscapingAndPassthrough`. An empty `id` is
    refused before any request with `MissingSelectorError` naming `id`.
    `limit` defaults to `50` when absent, matching core.
  - **`list_security_group_rules`** -> `GET /api/v0/cloud/security-groups/rules`
    (`eshu#13061`): forwards present keys from core's `sgRulesKeys` allowlist
    verbatim (no default keys), so wrong-typed values fail loudly at HTTP.
- Adds `"relationships"` and `"resource_types"` to
  `internal/fields.collectionKeys` so universal `fields` projection reaches
  their rows (`rules` was already listed). `next_cursor`, rollups, and the
  relationship anchor are kept.
- Budget: all three tools continue by an opaque or keyset `next_cursor`, so the
  generic offset proof in `internal/resultpage` refuses them and an over-budget
  response fails closed with `mcp_response_over_budget` instead of a trimmed
  page whose cursor would skip the dropped rows. Pinned by
  `TestParity144KeysetResponsesFailClosedOverBudget`. Core adds no new budget
  handling for these tools in the synced range.
- Text summaries (`summaries_cloud_relationships.go`) report counts,
  inbound/outbound split, public-rule counts, and the caller's anchor only; they
  never echo CIDRs or attributes, and a truncated page without a cursor (core
  scan cap) is reported as having no continuation.
- Readiness (`toolCollectorKinds`): the two cloud tools map to the multi-cloud
  kinds; `list_security_group_rules` maps to `aws`.
- Tests: `parity_144_schema_test.go`, `internal/dispatch/parity_144_test.go`,
  `internal/dispatch/parity_144_budget_test.go`,
  `internal/dispatch/security/route_144_test.go`,
  `internal/router/parity_144_discovery_test.go`, the schema-vs-handler audit in
  `internal/dispatch/schema_handler_parity_test.go`, and deterministic re-render
  reproduction in `scripts/seed/test_render_144.py` (now the root of the
  strip chain).
- **`internal/router/testdata/catalog_seeding_goldens.json`**: the three new
  tool documents and the `count_cloud_resources` description change BM25 corpus
  statistics, swapping two adjacent `catalog_free_top5` cells: `find_code` and
  `list_changed_since_poisoned_links` (slots 3-4) for `"who owns this
  repository"`, and `get_repo_working_context` and `get_service_story` (slots
  3-4) for `"get repo story"`. Every `seeded_top5` cell is unchanged.

## NOT_CHECKED

Live MCP calls against deployed artifacts, QA EKS proof, concurrent
retry/duplicate/ordering/cancellation proof, and production acceptance. The
in-tree implementation stays until that acceptance.
