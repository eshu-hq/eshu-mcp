# Provenance

> Moved to `docs/internal/` during the public-launch docs cleanup. Historical entries below name the location the file had at the time of that reseed.

## Source

- Repository: `github.com/eshu-hq/eshu`.
- Commit: `21101490edc904cc23f932a26ce32d2215a62ccd`
  (base extraction) plus pre-merge appendix branches
  `0bff732b5fc47dce69f61eaa445d8220a3596cb6` (adding
  `list_dns_records`) and `5ce5003548383a6e7460e686dead9e5490fb515b`
  (adding `list_terraform_providers`
  and `list_terraform_modules`) plus the pre-merge appendix branch
  `2dd82cf213ee8e698f1e97802df207d290f442da` (adding
  `trace_repo_to_infrastructure`), plus the deployment-config appendix
  (`961e7903157d8d84823bf6ba94981e576566af8f`, checked at `fe7412f880ed`,
  adding `list_deployment_config_inventory`), plus the toxic-combination
  appendix (`b6c9244e4a0b24addf8c15f62a288ac1d8c10c3b`, adding
  `list_toxic_exposure_combinations` and `investigate_host_blast_radius`),
  plus the security-findings appendix (`9759df51a618`, adding
  `list_security_findings` and updating `investigate_host_blast_radius` to
  seven domains with `active_security_findings`), plus the live-Kubernetes
  appendix (`4d6507d663`, adding
  `list_kubernetes_resources`, `count_kubernetes_resources`, and
  `get_kubernetes_topology`), plus the DevSecOps appendix (adding
  `count_security_findings`, `correlate_cve_end_to_end`,
  `get_devsecops_posture`, and `rank_remediation_actions` plus
  filter/grouping parity on six existing tools), plus the observability and
  PagerDuty fleet appendix (adding `list_observability_dashboards`,
  `list_observability_rules`, `list_observability_signals`, `list_incidents`,
  `list_pagerduty_services`, `list_escalation_policies`, and
  `get_oncall_schedule`), plus the ownership appendix (bulk
  `list_codeowners_ownership` reads plus `resolve_resource_owners`), plus
  the security posture, remediation progress, Trusted Advisor, and SSM EOL
  appendix (upgrading `list_ssm_host_inventory` and adding
  `count_compute_posture`, `list_compute_posture`,
  `get_security_remediation_progress`, `count_trusted_advisor_checks`,
  `list_trusted_advisor_checks`, `list_trusted_advisor_resources`, and
  `count_ssm_host_inventory`), the repository working-context appendix
  (adding `get_repo_working_context`), plus the security-findings coverage
  wording overlay documenting `list_security_findings` and
  `count_security_findings` coverage omissions and freshness downgrades,
  plus the ecosystem dependency graph appendix (adding
  `get_ecosystem_dependency_graph` with keyset pagination and compact
  `include_edges` projection), bringing the served registry from 207 to
  208 tools, plus the query parity overlay (upgrading
  `list_relationship_edges`, `list_indexed_repositories`, and
  `get_ecosystem_dependency_graph` with no tool-count change at 208 tools),
  plus the supply-chain parity appendix (eleven tools:
  `list_container_images`, `list_package_dependency_chains`,
  `list_dependencies`, `list_repository_manifest_dependencies`,
  `list_advisories`, `get_vulnerability_detail`, `list_sbom_components`,
  `list_code_scanning_alerts`, `list_secret_scanning_alerts`,
  `list_ci_cd_runs`, and `list_ci_cd_deployments`), bringing the served
  registry from 208 to 219 tools, plus the vault, work-item, and
  documentation parity appendix (adding four tools —
  `list_vault_inventory`, `list_work_items`, `get_work_item_detail`, and
  `search_documentation` — plus Vault, cloud, and documentation filter
  parity on seven existing tools), bringing the served registry from 219
  to 223 tools. Landed ahead of a full core reseed so parity stays
  isolated to the dependency-graph, query-parity, supply-chain, and
  vault/work-item/documentation overlays; re-pin to the core `main` merge
  commit on the next full reseed.
  Prior seeds served 219 tools (supply-chain), 208 tools
  (dependency-graph/query-parity), 207 tools (working-context/coverage
  wording), 206 tools (security-posture), 199 tools (ownership), 198 tools
  (observability), 191 tools (DevSecOps), 187 tools (live-Kubernetes), 184
  tools (security-findings), 183 tools (toxic-combination), 181 tools
  (deployment-config), 180 tools (deployed-infrastructure trace), and 179
  tools (DNS/Terraform catalog).
- Ownership map: `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` (relocated from
  `go/cmd/api` in the core history; the satellite keeps a verbatim copy).
- Destination plan (preparation only, nothing pushed by it):
  `docs/internal/evidence/8873-eshu-mcp-destination-plan.md` in the source
  tree.

Note: the served contract pins 223 tools (`census_count_constant = 223`,
combining the 176 tools at `21101490ed`, the three DNS/Terraform catalog
tools, the deployed-infrastructure trace tool
`trace_repo_to_infrastructure`, `list_deployment_config_inventory`
(deployment-config appendix), `list_toxic_exposure_combinations` +
`investigate_host_blast_radius` (toxic-combination appendix),
`list_security_findings` (security-findings appendix), the three live
Kubernetes tools, the four DevSecOps tools, the seven observability and
PagerDuty fleet tools, `resolve_resource_owners` (ownership appendix), the
seven security posture, remediation progress, Trusted Advisor, and SSM EOL
tools, `get_repo_working_context` (working-context appendix),
`get_ecosystem_dependency_graph` (dependency-graph appendix), the eleven
supply-chain parity tools, and the four vault/work-item/documentation
tools). The former appendix tools (`search_php_configuration`,
`list_ssm_host_inventory` from the PHP/SSM appendix;
`list_service_api_endpoints` from the service-endpoints appendix;
`list_service_downstream_consumers` from the service-consumers appendix)
are now in-census rows; the service-endpoints/service-consumers pair sits
at positions 117-118 in source registration order, and `tool_order`
follows the source census byte-for-byte through index 178 (DNS/Terraform
catalog). At the tail (`[179..180]`), core `main` at `fe7412f880ed`
registers `list_deployment_config_inventory` at 179 before
`trace_repo_to_infrastructure` at 180 (because the deployment-config change
merged before the deployed-infrastructure trace in core), whereas this
pre-reseed appendix keeps shipped `v0.2.18` position 179
(`trace_repo_to_infrastructure`) stable and appends
`list_deployment_config_inventory` at 180 until the next full reseed from
core `main` reconciles `tool_order`. A set/order move is a
contract-version matter tracked separately, not conflated with this
reseed. The part-C reseed additionally renders the `router_catalog`
section from the part-B seed facts (`TestZZEmitSeedFacts` in
`go/internal/mcp/emit_seed_test.go`).

Appendix (PHP configuration and SSM host inventory): the source census
appended two tools after the reseed — `search_php_configuration`
(`go/internal/mcp/tools_content.go`, route
`POST /api/v0/content/php-config/search`) and `list_ssm_host_inventory`
(`go/internal/mcp/cloud/ssm_host_inventory_tools.go`, route
`GET /api/v0/cloud/ssm-host-inventory`). Both are ported here verbatim
(descriptions, input schemas, and routes verified against in-tree
`origin/main` at `b1748fc0b1b65d8f2ee29fbd58bbf5b2251d6a84`), in census
order, bringing the contract to the full 171-tool pre-extraction set.

Appendix (service API endpoints): the the service-paging branch branch
adds `list_service_api_endpoints`
(`go/internal/mcp/service/context_tools.go`, route
`GET /api/v0/services/{service_name}/api-surface/endpoints`) plus the
`downstream_read_limit` bound on `get_service_story`/`get_service_context`,
ahead of its source census landing. It is ported here verbatim
(description, input schema, selector precedence, and opt-in
`limit`/`offset` forwarding verified against the drive branch) as entry
172, so the source commit and census count stay pinned at `9922b49`/171
while the served registry is 172.

Appendix (service downstream consumers): the
the consumer-list-tool branch branch adds
`list_service_downstream_consumers`
(`go/internal/mcp/service/context_tools.go`, route
`GET /api/v0/services/{service_name}/downstream-consumers`) with the
keyset `limit`/`after_repository`/`after_repo_id` page parameters, ahead
of its source census landing. It is ported here verbatim (description,
input schema, selector precedence, and opt-in `limit`/cursor forwarding
verified against the drive branch) as entry 173, so the source commit and
census count stay pinned at `9922b49`/171 while the served registry is
173.

Appendix (Cloudflare provider parity): ahead of the Cloudflare change
merging into core `main`, the Cloudflare provider parity overlay
(`apply_contract_parity_12303` in `scripts/seed/parity_overlays.py`) adds
`"cloudflare"` to the closed `provider` enum and updates the tool,
`provider`, and `account_id` descriptions on
`list_cloud_resource_inventory` (`go/internal/mcp/cloud/inventory_tools.go`)
and `list_dns_records` (`go/internal/mcp/cloud/dns_record_tools.go`), plus
matching Cloudflare provider rows in
`internal/dispatch/testdata/sweep_{args,resolutions}.json`. The source base
commit (`21101490ed`), `CUTOVER_OWNERSHIP.md`, and census tool count
(`180`) stay unchanged; byte-for-byte re-render from independent frozen
pre-Cloudflare (`b3f62e2`) entries is pinned in
`scripts/seed/test_render.py`.

Appendix (deployment-config inventory): upstream `main` `961e790315`
(verified at `fe7412f880ed`) adds `list_deployment_config_inventory`
(`go/internal/mcp/deploy/config/tools.go` and `routes.go`, route
`POST /api/v0/deployment-config/query`). It is mirrored here verbatim and
re-applied over pre-deploy-config seed facts via
`apply_contract_parity_12308` and `apply_sweep_parity_12308` in
`scripts/seed/parity_overlays.py` as entry 181 (0-based index 180,
appended after `trace_repo_to_infrastructure` at 179). In core `main`
(`fe7412f880ed`), `list_deployment_config_inventory` sits at 179 before
`trace_repo_to_infrastructure` at 180 because the deployment-config change
merged before the deployed-infrastructure trace; this appendix keeps the
shipped `v0.2.18` position 179 stable until the next full `fe7412f880ed`
reseed reconciles `tool_order` (`apply_contract_parity_12308` passes
upstream order through untouched on future reseeds). The source base commit
stays pinned at `21101490ed` while `tools.json` and `tool_definitions.json`
serve 181 tools and `CUTOVER_OWNERSHIP.md` adds
`POST /api/v0/deployment-config/query`. Byte-for-byte re-render from
independent frozen pre-deploy-config (`cf112b8`) seed facts is pinned in
`scripts/seed/test_render.py`.

Appendix (toxic combinations and host blast radius): upstream `main`
`b6c9244e4a0b` adds `list_toxic_exposure_combinations`
(`go/internal/mcp/security/tools.go` and `routes.go`, route
`GET /api/v0/security/toxic-combinations`) and
`investigate_host_blast_radius` (`go/internal/mcp/impact/tools.go` and
`routes.go`, route `POST /api/v0/impact/host-blast-radius`). Both are
mirrored verbatim from the `b6c9244e4a0b` seed facts and re-applied over
pre-toxic-blast seed facts via `apply_contract_parity_12306` and
`apply_sweep_parity_12306` in `scripts/seed/parity_overlays.py` as entries
182 and 183 (0-based indices 181 and 182, appended after
`list_deployment_config_inventory` at 180). The source base commit stays
pinned at `21101490ed` while `tools.json` and `tool_definitions.json`
serve 183 tools and `CUTOVER_OWNERSHIP.md` adds
`GET /api/v0/security/toxic-combinations` and
`POST /api/v0/impact/host-blast-radius`. Byte-for-byte re-render from
independent frozen pre-toxic-blast (`8555b1f`) seed facts is pinned in
`scripts/seed/test_render.py`.

Appendix (security findings): upstream (`9759df51a618`) adds
`GET /api/v0/security/findings`
(`go/internal/query/security/findings_cypher.go` and
`go/internal/query/openapi/paths/security/findings.go`) and expands
`investigate_host_blast_radius` (`go/internal/mcp/impact/tools.go`) to a
seven-domain dossier including `active_security_findings`. The satellite
serves `list_security_findings` via `apply_contract_parity_12405` and
`apply_sweep_parity_12405` in `scripts/seed/parity_overlays.py` as entry
184 (0-based index 183, appended after `investigate_host_blast_radius` at
182) and updates the `investigate_host_blast_radius` description verbatim.
The source base commit stays pinned at `21101490ed` while `tools.json` and
`tool_definitions.json` serve 184 tools and `CUTOVER_OWNERSHIP.md` adds
`GET /api/v0/security/findings`. Byte-for-byte re-render from independent
frozen pre-sec-findings (`b211ec8`) seed facts is pinned in
`scripts/seed/test_render.py`.

Appendix (live Kubernetes reads): upstream (`4d6507d663`) adds the live
Kubernetes object reads `GET /api/v0/kubernetes/resources`,
`GET /api/v0/kubernetes/resources/summary`, and
`GET /api/v0/kubernetes/topology/{object_id}`
(`go/internal/query/kubernetes/resources_handler.go` and
`topology_handler.go`) and their MCP tools
(`go/internal/mcp/kubernetes/live_tools.go` and `live_routes.go`). The
satellite serves `list_kubernetes_resources`,
`count_kubernetes_resources`, and `get_kubernetes_topology` via
`apply_contract_parity_12426` and `apply_sweep_parity_12426` in
`scripts/seed/parity_overlays_12426.py` as entries 185-187 (0-based indexes
184-186, appended after `list_security_findings` at 183; upstream registers
them after `list_kubernetes_correlations`, which the next full reseed
reconciles). Definitions and router intents are verbatim from `4d6507d663`,
including the open-world schemas, and the routes in
`internal/dispatch/kubernetes/live_routes.go` are ported verbatim. The
source base commit stays pinned at `21101490ed` while `tools.json` and
`tool_definitions.json` serve 187 tools and `CUTOVER_OWNERSHIP.md` adds the
three routes. Byte-for-byte re-render from frozen pre-k8s-live (`d5a98f4`)
seed facts is pinned in `scripts/seed/test_render_12426.py`, which
`scripts/seed/test_render.py` imports so the contract-parity workflow runs
it.

Appendix (DevSecOps): the DevSecOps appendix adds the four endpoints
`GET /api/v0/security/findings/summary`,
`GET /api/v0/security/cve/{cve_id}/correlation`,
`GET /api/v0/security/posture`, and
`GET /api/v0/security/remediation/top-actions` along with filter/grouping
upgrades on six existing tools. The satellite serves
`count_security_findings`, `correlate_cve_end_to_end`,
`get_devsecops_posture`, and `rank_remediation_actions` via
`apply_contract_parity_106` and `apply_sweep_parity_106` in
`scripts/seed/parity_overlays_106.py` as entries 188-191 (0-based indexes
187-190, appended after `get_kubernetes_topology`). `tools.json` and
`tool_definitions.json` serve 191 tools and `CUTOVER_OWNERSHIP.md` adds the
four routes. Byte-for-byte re-render from frozen pre-DevSecOps (`73bd9c4`)
seed facts is pinned in `scripts/seed/test_render_106.py`, imported by
`scripts/seed/test_render.py`.

Appendix (observability and PagerDuty fleet): the observability appendix
adds the seven endpoints `GET /api/v0/observability/dashboards`,
`GET /api/v0/observability/rules`, `GET /api/v0/observability/signals`,
`GET /api/v0/incidents`, `GET /api/v0/incidents/services`,
`GET /api/v0/incidents/escalation-policies`, and
`GET /api/v0/incidents/oncall`. The satellite serves
`list_observability_dashboards`, `list_observability_rules`,
`list_observability_signals`, `list_incidents`, `list_pagerduty_services`,
`list_escalation_policies`, and `get_oncall_schedule` via
`apply_contract_parity_12237` and `apply_sweep_parity_12237` in
`scripts/seed/parity_overlays_12237.py` as entries 192-198 (0-based indexes
191-197, appended after `rank_remediation_actions`). `tools.json` and
`tool_definitions.json` serve 198 tools and `CUTOVER_OWNERSHIP.md` adds the
seven routes. Byte-for-byte re-render from pre-observability (191-tool)
seed facts is pinned in `scripts/seed/test_render_12237.py`, imported by
`scripts/seed/test_render.py`.

Appendix (ownership resolution): upstream upgrades
`list_codeowners_ownership` (`GET /api/v0/codeowners/ownership`) with
optional `repository_id`, `repository_ids`, `owner_ref`, and
`after_repository_id` bulk reads, and adds `POST /api/v0/ownership/resolve`
(`resolve_resource_owners`). The satellite applies both via
`apply_contract_parity_12459` and `apply_sweep_parity_12459` in
`scripts/seed/parity_overlays_12459.py`, appending
`resolve_resource_owners` as entry 199 (0-based index 198, after
`get_oncall_schedule`). `tools.json` and `tool_definitions.json` serve 199
tools and `CUTOVER_OWNERSHIP.md` adds `POST /api/v0/ownership/resolve`.
Byte-for-byte re-render from pre-ownership (198-tool) seed facts is pinned
in `scripts/seed/test_render_12459.py`, imported by
`scripts/seed/test_render.py`.

Appendix (security posture, Trusted Advisor, and SSM EOL): the appendix
upgrades `list_ssm_host_inventory` (`GET /api/v0/cloud/ssm-host-inventory`)
with `platform_name`, `platform_version`, and `eol_only` filters and adds
the seven endpoints `GET /api/v0/security/compute-posture/summary`,
`GET /api/v0/security/compute-posture`,
`GET /api/v0/security/remediation/progress`,
`GET /api/v0/security/trusted-advisor/checks/summary`,
`GET /api/v0/security/trusted-advisor/checks`,
`GET /api/v0/security/trusted-advisor/resources`, and
`GET /api/v0/cloud/ssm-host-inventory/summary`. The satellite applies both
via `apply_contract_parity_12458` and `apply_sweep_parity_12458` in
`scripts/seed/parity_overlays_12458.py`, appending
`count_compute_posture`, `list_compute_posture`,
`get_security_remediation_progress`, `count_trusted_advisor_checks`,
`list_trusted_advisor_checks`, `list_trusted_advisor_resources`, and
`count_ssm_host_inventory` as entries 200-206 (0-based indexes 199-205,
after `resolve_resource_owners`). `tools.json` and `tool_definitions.json`
serve 206 tools and `CUTOVER_OWNERSHIP.md` is synced verbatim from
upstream. Byte-for-byte re-render from pre-compute-posture (199-tool) seed
facts is pinned in `scripts/seed/test_render_12458.py`, imported by
`scripts/seed/test_render.py`.

Appendix (repository working context): the working-context appendix adds
`GET /api/v0/repositories/{repo_id}/working-context` (bounded `<10 KB`
repository working context, capability `platform_impact.context_overview`).
The satellite applies it via `apply_contract_parity_12645` and
`apply_sweep_parity_12645` in `scripts/seed/parity_overlays_12645.py`,
appending `get_repo_working_context` as entry 207 (0-based index 206,
after `count_ssm_host_inventory`). Byte-for-byte re-render from
pre-working-context (206-tool) seed facts is pinned in
`scripts/seed/test_render_12645.py`, imported by
`scripts/seed/test_render.py`.

Appendix (ecosystem dependency graph): the dependency-graph appendix adds
`GET /api/v0/ecosystem/dependency-graph` (bounded ecosystem dependency
graph with `scope`, `match`, `include_summaries`, `include_edges`,
`limit`, and `cursor`, capability `platform_impact.context_overview`). The
satellite applies it via `apply_contract_parity_12675` and
`apply_sweep_parity_12675` in `scripts/seed/parity_overlays_12675.py` plus
`apply_contract_parity_12697` in
`scripts/seed/parity_overlays_12697.py`, appending
`get_ecosystem_dependency_graph` as entry 208 (0-based index 207, after
`get_repo_working_context`). `tools.json` and `tool_definitions.json`
serve 208 tools and `CUTOVER_OWNERSHIP.md` is synced verbatim from
upstream. Byte-for-byte re-render from pre-dependency-graph (207-tool)
seed facts is pinned in `scripts/seed/test_render_12675.py` and
`scripts/seed/test_render_12697.py`, imported by
`scripts/seed/test_render.py`.

Appendix (security-findings coverage wording): upstream updates
`GET /api/v0/security/findings` and
`GET /api/v0/security/findings/summary` (along with their OpenAPI route
descriptions and `go/internal/query/security` package docs) to perform
warning-backed active-generation AWS `aws_warning` coverage inspection for
GuardDuty, Security Hub, and Inspector v2 only (not AWS Config), scoped by
caller grants and `account_id`/`region`/`source_service` filters, emitting
source-service-scoped `truth.omissions` (`coverage.unread`,
`coverage.capped`, `coverage.not_subscribed`, `coverage.scopes_truncated`,
`coverage.warnings_truncated`, and `coverage`) and downgrading `fresh` to
`stale` on unread scopes (`missing_collector_completion`) or non-fatal
coverage read errors. The satellite authors the matching MCP tool
description wording from that contract on `list_security_findings` and
`count_security_findings` via `apply_contract_parity_12631` in
`scripts/seed/parity_overlays_12631.py`. The source base commit
(`21101490ed`), `CUTOVER_OWNERSHIP.md`, tool count (`207`), schemas, and
sweep resolutions stay unchanged; byte-for-byte re-render from
pre-coverage-wording seed facts is pinned in
`scripts/seed/test_render_12631.py`, imported by
`scripts/seed/test_render.py`.

Appendix (query parity overlay): the query parity overlay upgrades three
existing query tools without adding routes. The relationship-edges change
(pre-merge branch the schema-and-routing sync branch, `3e525aa899` + `1fd96e88f5`) adds keyset
cursor pagination to `POST /api/v0/relationships/edges` and extends the
served verbs (repository-level `DEPENDS_ON` alongside workloads, plus
`SATISFIED_BY` and `READS_REMOTE_STATE`); the repositories change
(pre-merge branch the workflow-read sync branch, `1ed1adab13` + `951c4561dc`) adds `org`
and `include_stubs` to `GET /api/v0/repositories`; the dependency-graph
change adds `org`, `include_stubs`, `verbs`, and `exclude_tools` to
`GET /api/v0/ecosystem/dependency-graph` with the `edges_truncated`
capped-edge signal. The satellite applies all three via
`apply_contract_parity_wave_c` in
`scripts/seed/parity_overlays_wave_c.py` (relationship-edges/repositories
wording verbatim from their upstream branches; dependency-graph wording
authored satellite-side from the core HTTP contract since upstream core has
no MCP tool for the endpoint). The source base commit (`21101490ed`),
`CUTOVER_OWNERSHIP.md`, tool count (`208`), `tools.json`, and sweep
resolutions stay unchanged; byte-for-byte re-render from pre-query-parity
seed facts is pinned in `scripts/seed/test_render_wave_c.py`, imported by
`scripts/seed/test_render.py`.

Appendix (supply-chain parity): upstream (pre-merge branch at `e1135c5fca`)
registers eleven MCP tools upstream, appended to `ReadOnlyTools` in this
order: `list_container_images` (`GET /api/v0/images`),
`list_package_dependency_chains`
(`GET /api/v0/package-registry/dependency-chains`), `list_dependencies`
(`GET /api/v0/dependencies`),
`list_repository_manifest_dependencies`
(`GET /api/v0/repository/manifest-dependencies`), `list_advisories`
(`GET /api/v0/supply-chain/advisories`), `get_vulnerability_detail`
(`GET /api/v0/supply-chain/vulnerabilities/{advisory_id}`),
`list_sbom_components` (`GET /api/v0/supply-chain/sbom-components`),
`list_code_scanning_alerts`
(`GET /api/v0/supply-chain/code-scanning/alerts`),
`list_secret_scanning_alerts`
(`GET /api/v0/supply-chain/secret-scanning/alerts`, strictly
metadata-only), `list_ci_cd_runs` (`GET /api/v0/ci-cd/runs`), and
`list_ci_cd_deployments` (`GET /api/v0/ci-cd/deployments`). The first six
wrap HTTP routes that already existed; the last five read the migration
497/498 current-state read models. The satellite applies them via
`apply_contract_parity_12259` and `apply_sweep_parity_12259` in
`scripts/seed/parity_overlays_12259.py`, whose definitions, examples,
router catalog rows, and default sweep rows are the verbatim output of the
upstream seed emitter (`ESHU_SEED_OUT=<dir> go test ./internal/mcp -run
TestZZEmitSeedFacts`) run at `e1135c5fca`. The tools occupy entries 209-219
(0-based 208-218, after `get_ecosystem_dependency_graph`). `tools.json`
and `tool_definitions.json` serve 219 tools, and `CUTOVER_OWNERSHIP.md` is
synced verbatim from `e1135c5fca` (it adds the five read-model rows plus
the `GET /api/v0/ecosystem/dependency-graph` row the earlier sync missed;
SHA-256
`ee827fc00437accc02a055e5b78fdb0d34ceefbf78cff37bd4e51bf802a7766b`). The
source base commit (`21101490ed`) is unchanged. Byte-for-byte re-render
from pre-supply-chain (208-tool) seed facts is pinned in
`scripts/seed/test_render_12259.py`, imported by
`scripts/seed/test_render.py`; its `strip_12259_overlay` is chained into
`strip_12675_overlay`, so every older reproduction test strips the eleven
tools before it re-renders.

Appendix (vault, work-item, and documentation parity): upstream (merged core
`main` commit `dabf57564bb7e3415a5b1db1487d9668d99fd208`) registers four
1:1 MCP tools upstream, appended to `ReadOnlyTools` in this order:
`list_vault_inventory` (`GET /api/v0/vault/inventory`), `list_work_items`
(`GET /api/v0/work-items`), `get_work_item_detail`
(`GET /api/v0/work-items/{work_item_key}`), and `search_documentation`
(`GET /api/v0/documentation/search`), and adds filter parameters across
seven existing tools (`list_secrets_iam_identity_trust_chains` and
`list_secrets_iam_secret_access_paths`: `vault_role`, `vault_mount`,
`vault_policy`, `kv_path`, `capability`; `list_cloud_resource_inventory`:
`resource_type`, `region`, `q`; `list_cloud_resources` and
`count_cloud_resources`: `project_id`, `subscription_id`;
`list_documentation_facts` and `list_documentation_findings`:
`source_system`, `space_key`, `document_class`). The satellite applies them
via `apply_contract_parity_12264` and `apply_sweep_parity_12264` in
`scripts/seed/parity_overlays_12264.py` with definitions, examples, router
catalog rows, and default sweep rows verbatim from `dabf57564bb7`. The
four new tools occupy entries 220-223 (0-based 219-222, after
`list_ci_cd_deployments`). `tools.json` and `tool_definitions.json` serve
223 tools, and `CUTOVER_OWNERSHIP.md` is synced verbatim from `dabf57564bb7`
(adding the four vault/work-item read routes plus intermediate core routes
`GET /api/v0/repositories/by-language/count` and
`POST /api/v0/auth/setup/complete`; SHA-256
`945fd4b11eb68d85006585ceb06b31c51728c2e26a2385833a881bd89e97db78`). The
source base commit (`21101490ed`) is unchanged. Byte-for-byte re-render
from pre-vault-workdocs (219-tool) seed facts is pinned in
`scripts/seed/test_render_12264.py`, imported by
`scripts/seed/test_render.py`; its `strip_12264_overlay` is chained into
`strip_12259_overlay`, so every older reproduction test strips the
vault/work-item overlay before re-rendering.

## File mapping

| This file | Source | Class |
| --- | --- | --- |
| `docs/internal/source/CUTOVER_OWNERSHIP.md` | `go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md` at the source commit | Verbatim copy; byte-parity proven in `docs/internal/parity.md` |
| `contracts/tool-registry/v1/tools.json` | `censusToolNames` in `go/internal/mcp/tool_registry_census_test.go`, plus router/dispatch/envelope pins from the same file | Derived surface; order and count proven equal in `docs/parity.md` |
| `contracts/shared-shapes/v1/SHARED_SHAPES.md` | `go/internal/mcp/result/shape/shape.go`, `go/internal/mcp/contract/tool/contract.go`, `go/internal/mcp/contract/route/contract.go`, `go/internal/query/envelope_aliases.go` | References with hashes; no Go code moved |

## Hashes (source commit)

- `CUTOVER_OWNERSHIP.md`:
  `78194dd44405557de9298c329fecfb1f41249f4f9dbc0128395cd27e8d080807`
  (prior pins, newest first: `945fd4b11eb68d85006585ceb06b31c51728c2e26a2385833a881bd89e97db78`
  for vault/work-item/documentation, `ee827fc00437accc02a055e5b78fdb0d34ceefbf78cff37bd4e51bf802a7766b`
  for supply-chain, `422218043d28124697ef3248db517b35273bbf474eb165119c8f678266471233`
  for dependency-graph/working-context, `4dd83bd64e939728c639d9cd75f6669d14fcbff81f548028ad9efd3050674122`
  for security-posture, `2d5cb17e824d5e00b24064f2f8a377d6d915a45c40f59a522507dd121c1f1f0f`
  for ownership, `b5aea3c879be0fa52d2688e35f2c346e5eb3e9b8dbeb7e3e1932389929e7dc33`
  for observability, `01aa2f1e6e7beb5fc2bc48f8b1ec6fba7c3d8c7c25d3900675a7f09e1044ac5c`
  for DevSecOps, `7f3068c15ba91a87bb03817b59d661e9295b87c5ca7c4be407bb6cbb890801eb`
  for live-Kubernetes, `5df6a854ef6bd5da6e22a13f001bc4e6a4fe40e4f4769c3dcefe63b26ea89933`
  at security-findings,
  `0773135b395079246e68881a33228b6975a0c97a73daad1834c223e3123f08bd`
  at toxic-combination,
  `d514bade14c52cf235c495f2c60b1545e5f2f4483ff98bcf6ff2a23abcdf96a1`
  at deployment-config,
  `fe3c66c9182ab34351b3e1a0ecd8a5b015f54ad7b90d73102e9072649f92f881`
  at deployed-infrastructure trace,
  `0eecc859d466d4d362c7f2ec9e63f167d21c142165ab0a582ab61359c9dbce99`
  at DNS/Terraform catalog, `665648e782190674e29ad4c7112fec99f6c56b9c6cdd4951fe5b880a37a3f968`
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
`sha256sum` against the source branch checkout (or the core `main` merge
commit on the next full reseed) to re-verify.
