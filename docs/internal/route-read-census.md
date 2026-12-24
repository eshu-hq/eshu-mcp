# Per-tool route-read census

Companion to eshu-hq/eshu-mcp#86 (closed-world argument validation) and the
eshu-hq/eshu-mcp#73 audit that first mapped every route read. This page
records the route-read census and the coverage claim the closed-world change
depends on.

## What "route-read key" means

A tool's route builder reads its arguments through the dispatch helpers
(`str`, `intOr`, `boolOr`, `stringSlice`, `objectSlice`, `intString`, and the
`routecontract.Arguments` methods `String`, `IntOr`, `BoolOr`,
`OptionalFloat`, `StringSlice`). A key is "route-read" when one of these
helpers is called with that key for that tool, or when the route forwards the
whole argument map verbatim (a pass-through).

## Coverage claim

> Every schema that declares `additionalProperties: false` covers the keys its
> route reads.

`#86` honors `additionalProperties: false` in the validator and declares it on
the router pair, so this claim is the compatibility proof that closing those
schemas cannot refuse a key the route needs. Among the 223 target tools,
`trace_repo_to_infrastructure` (`eshu-hq/eshu#12222`),
`list_deployment_config_inventory` (`eshu-hq/eshu#12308`),
`list_toxic_exposure_combinations` (`eshu-hq/eshu#12306`),
`investigate_host_blast_radius` (`eshu-hq/eshu#12306`),
`list_security_findings` (`eshu-hq/eshu#12406` / `eshu-hq/eshu-mcp#103`),
the four `eshu-hq/eshu-mcp#106` DevSecOps tools, the six `eshu-hq/eshu#12458`
security posture, remediation progress, and Trusted Advisor tools,
`get_repo_working_context` (`eshu-hq/eshu#12645`), and
`get_ecosystem_dependency_graph` (`eshu-hq/eshu#12675`) also
declare `additionalProperties: false` (so undeclared argument keys fail edge
schema validation before reaching core), the 3 pass-through tools (`#80`) carry
explicit `additionalProperties: true`, and the remaining 203 target tools
(including the three `eshu-hq/eshu#12232` live Kubernetes tools, the seven
`eshu-hq/eshu#12237` observability & PagerDuty fleet tools,
`resolve_resource_owners` from `eshu-hq/eshu#12463`, and
`count_ssm_host_inventory` from `eshu-hq/eshu#12458`, open-world
upstream) do not yet declare `additionalProperties: false` (they keep
open-world tolerance ahead of the follow-up closure); all route-read gaps (`#76`–`#80`) are now
resolved in the table below.

## Closed schemas

| Tool | Route-read keys | Declared |
| --- | --- | --- |
| `find_tool` | `intent`, `anchors`, `limit` | yes |
| `call_tool` | `name`, `arguments` | yes |
| `trace_repo_to_infrastructure` | `repo_id`, `provider`, `account_id`, `region`, `resource_type`, `environment`, `include_dns`, `limit`, `cursor` | yes |
| `list_deployment_config_inventory` | `repo_id`, `service_id`, `service_name`, `config_kind`, `provider`, `jndi_name`, `host`, `limit`, `cursor` (whole-map forward to strict POST decoder) | yes |
| `list_toxic_exposure_combinations` | `account`, `environment`, `min_factors`, `severity`, `limit`, `offset` | yes |
| `investigate_host_blast_radius` | `uid`, `arn`, `instance_id`, `hostname`, `limit` | yes |
| `list_security_findings` | `account_id`, `region`, `source_service`, `category`, `severity`, `status`, `resource`, `limit`, `offset` | yes |
| `count_compute_posture` | `account_id`, `env`, `region`, `resource_type`, `platform`, `eol_only`, `exposure_tier`, `has_public_exploit`, `fix_available`, `image_digest`, `scan_status`, `group_by`, `limit` | yes |
| `list_compute_posture` | `account_id`, `env`, `region`, `resource_type`, `platform`, `eol_only`, `exposure_tier`, `has_public_exploit`, `fix_available`, `image_digest`, `scan_status`, `limit`, `offset` | yes |
| `get_security_remediation_progress` | `account_id`, `region`, `resource_type`, `cve_id`, `project_key`, `baseline_date`, `baseline_window_days`, `current_date`, `max_deltas`, `max_tickets` | yes |
| `count_trusted_advisor_checks` | `account_id`, `check_id`, `status`, `source`, `aws_service`, `category`, `group_by`, `limit` | yes |
| `list_trusted_advisor_checks` | `account_id`, `check_id`, `status`, `source`, `aws_service`, `category`, `limit`, `offset` | yes |
| `list_trusted_advisor_resources` | `account_id`, `check_id`, `status`, `target_resource_id`, `resource_arn`, `include_excluded`, `limit`, `offset` | yes |
| `get_repo_working_context` | `repo_id`, `environment` | yes |
| `get_ecosystem_dependency_graph` | `scope`, `match`, `include_summaries`, `include_edges`, `limit`, `cursor`, `org`, `include_stubs`, `verbs`, `exclude_tools` | yes |

Pinned by `TestRouterPairCoversRouteReadKeys` in `closed_world_schema_test.go`,
`TestTraceRepoToInfrastructureCoversRouteReadKeys` in
`route_read_keys_test.go`,
`internal/dispatch.TestTraceRepoToInfrastructureRouteForwardedKeysDeclaredInSchema`,
`TestDeploymentConfigInventoryCoversRouteReadKeys` in
`deploy_config_route_keys_test.go`,
`internal/dispatch.TestDeploymentConfigInventoryRouteForwardedKeysDeclaredInSchema`,
`TestToxicCombinationsCoversRouteReadKeys`,
`TestHostBlastRadiusCoversRouteReadKeys`, and
`TestSecurityFindingsCoversRouteReadKeys` in
`security_and_host_blast_route_keys_test.go`,
`internal/dispatch.TestToxicAndHostBlastRouteForwardedKeysDeclaredInSchema`, and
`internal/dispatch.TestSecurityFindingsRouteForwardedKeysDeclaredInSchema`.

## Route-read audit (223/223, from eshu-hq/eshu-mcp#73 + eshu-hq/eshu#12223 + #12224 + #12225 + #12222 + #12308 + #12306 + #12406 + #12232 + eshu-hq/eshu-mcp#106 + eshu-hq/eshu#12237 + eshu-hq/eshu#12459 + eshu-hq/eshu#12458 + eshu-hq/eshu#12645 + eshu-hq/eshu#12675 + eshu-hq/eshu#12259 + eshu-hq/eshu#12264)

Every one of the 223 registered tools was read against its route (the 173
from the `#73` audit, the three cloud/IaC resource tools added in
`eshu-hq/eshu#12223` at `21101490ed`, the three DNS/Terraform catalog
tools added in `eshu-hq/eshu#12224` and `eshu-hq/eshu#12225`,
`trace_repo_to_infrastructure` added in `eshu-hq/eshu#12222`,
`list_deployment_config_inventory` added in `eshu-hq/eshu#12308`,
`list_toxic_exposure_combinations` + `investigate_host_blast_radius` added in
`eshu-hq/eshu#12306` / `#12396`, `list_security_findings` added in
`eshu-hq/eshu#12406` / `eshu-hq/eshu-mcp#103`, and
`list_kubernetes_resources` + `count_kubernetes_resources` +
`get_kubernetes_topology` added in `eshu-hq/eshu#12232` / `#12426`, and
`count_security_findings` + `correlate_cve_end_to_end` +
`get_devsecops_posture` + `rank_remediation_actions` added in
`eshu-hq/eshu-mcp#106`, and `list_observability_dashboards` +
`list_observability_rules` + `list_observability_signals` + `list_incidents` +
`list_pagerduty_services` + `list_escalation_policies` + `get_oncall_schedule`
added in `eshu-hq/eshu#12237`, `resolve_resource_owners` added in
`eshu-hq/eshu#12463` alongside the `#12460` bulk `list_codeowners_ownership`
keys, and `count_compute_posture` + `list_compute_posture` +
`get_security_remediation_progress` + `count_trusted_advisor_checks` +
`list_trusted_advisor_checks` + `list_trusted_advisor_resources` +
`count_ssm_host_inventory` added in `eshu-hq/eshu#12458` alongside the
`list_ssm_host_inventory` platform/EOL filters, `get_repo_working_context`
added in `eshu-hq/eshu#12645`, `get_ecosystem_dependency_graph` added in
`eshu-hq/eshu#12675`, and the eleven supply-chain parity tools added in
`eshu-hq/eshu#12259` (`list_container_images`,
`list_package_dependency_chains`, `list_dependencies`,
`list_repository_manifest_dependencies`, `list_advisories`,
`get_vulnerability_detail`, `list_sbom_components`,
`list_code_scanning_alerts`, `list_secret_scanning_alerts`,
`list_ci_cd_runs`, and `list_ci_cd_deployments`, each forwarding exactly its
declared keys), and the four Goal 5 Wave 3B tools added in
`eshu-hq/eshu#12264` (`list_vault_inventory`, `list_work_items`,
`get_work_item_detail`, and `search_documentation`) plus the `#12264` filter
additions on seven existing tools (`list_secrets_iam_identity_trust_chains`,
`list_secrets_iam_secret_access_paths`, `list_cloud_resource_inventory`,
`list_cloud_resources`, `count_cloud_resources`, `list_documentation_facts`,
and `list_documentation_findings`), each forwarding exactly its declared keys
(pinned by `internal/dispatch.TestSchemaVsHandlerContractParity`),
which
introduce zero undeclared route reads — pinned directly against the dispatcher
filter lists and resolved request maps by
`internal/dispatch.TestCloudAndIaCResourceRouteForwardedKeysDeclaredInSchema`,
`TestCloudAndIaCResourceToolsCoverRouteReadKeys`,
`internal/dispatch.TestDNSAndTerraformCatalogRouteForwardedKeysDeclaredInSchema`,
`TestDNSAndTerraformCatalogToolsCoverRouteReadKeys`,
`internal/dispatch.TestTraceRepoToInfrastructureRouteForwardedKeysDeclaredInSchema`,
`TestTraceRepoToInfrastructureCoversRouteReadKeys`,
`internal/dispatch.TestDeploymentConfigInventoryRouteForwardedKeysDeclaredInSchema`,
`TestDeploymentConfigInventoryCoversRouteReadKeys`,
`internal/dispatch.TestToxicAndHostBlastRouteForwardedKeysDeclaredInSchema`,
`TestToxicCombinationsCoversRouteReadKeys`,
`TestHostBlastRadiusCoversRouteReadKeys`,
`internal/dispatch.TestSecurityFindingsRouteForwardedKeysDeclaredInSchema`,
`TestSecurityFindingsCoversRouteReadKeys`,
`internal/dispatch.TestKubernetesLiveRouteKeysDeclaredInSchema`,
`TestKubernetesLiveToolsMirrorSourceSchemas`,
`TestDevSecOps106NewToolsCoverRouteReadKeys`, and
`internal/dispatch.TestSchemaVsHandlerContractParity`). Five
categories in the original 173 read a key the served schema did not declare;
each was split into a declare-or-remove follow-up. Status after the
consolidated reseed (`f4b9d8b903`, `eshu-hq/eshu#12242` + `d93a18781c`) and the
`#12312`/`#12314` contract parity updates (`eshu-hq/eshu#12319`):

| Category | Tools | Route-read keys | Follow-up | Status |
| --- | --- | --- | --- | --- |
| `resolve_entity` deprecated alias | `resolve_entity` | `name` | eshu-hq/eshu-mcp#76 | merged |
| incident/run fallbacks | `get_incident_context`, `list_ci_cd_run_correlations` | `incident_id`, `run_id` | eshu-hq/eshu-mcp#77 | merged |
| dead-code decorator filter | `analyze_code_relationships` | `exclude_decorated_with` | eshu-hq/eshu-mcp#78 | merged |
| search selectors | `search_file_content`, `search_entity_content` | `query`, `repo_id` (plus `group_by`, `order` on `search_file_content`; `rank_cursor` on `search_entity_content`) | eshu-hq/eshu-mcp#79, eshu-hq/eshu#12314 | merged (#79); declared (#12314) |
| advisory evidence detail projection | `list_advisory_evidence` | `detail` (`limit` default 10) | eshu-hq/eshu#12312 | declared |
| whole-map pass-throughs | `explain_dependency_path`, `get_file_lines`, `list_runtime_version_declarations` | (every key, verbatim; `additionalProperties: true`) | eshu-hq/eshu-mcp#80 | merged |

Note on `rank_cursor`: on `search_file_content`, `rank_cursor` is
**intentionally undeclared** in the schema because file search does not
support relevance-walk cursors; the route forwards a supplied `rank_cursor`
so core answers HTTP 400 `rank_cursor_unsupported` (reason `file_search`),
not because it is a valid call parameter. Under future closed-world
validation, rejecting an undeclared `rank_cursor` on `search_file_content`
is the intended behavior, while `search_entity_content` keeps `rank_cursor`
declared.

With `#76`, `#77`, `#78`, `#79`, and `#80` landed, every working route read is
schema-declared (including the `#12312` `detail` key on `list_advisory_evidence`
and `#12314` `group_by`/`order` keys on `search_file_content`, pinned by
`TestAdvisoryEvidenceDeclaresDetailAndLimit10` and
`TestSearchFileContentDeclaresGroupByAndOrder`) and the 3 pass-through tools
explicitly declare
`additionalProperties: true`. Among the 223 target tools,
`trace_repo_to_infrastructure`, `list_deployment_config_inventory`,
`list_toxic_exposure_combinations`, `investigate_host_blast_radius`,
`list_security_findings`, `count_security_findings`,
`correlate_cve_end_to_end`, `get_devsecops_posture`,
`rank_remediation_actions`, `count_compute_posture`, `list_compute_posture`,
`get_security_remediation_progress`, `count_trusted_advisor_checks`,
`list_trusted_advisor_checks`, `list_trusted_advisor_resources`,
`get_repo_working_context`, and `get_ecosystem_dependency_graph`
already declare `additionalProperties: false`
(rejecting undeclared keys at edge schema validation before reaching core),
while the remaining 203 non-pass-through target tools still stay open-world
(`additionalProperties` omitted) until the follow-up closure adds
`additionalProperties: false` to them, so a misspelled selector such as
`service` for `service_name` still reaches the route refusal until then.
