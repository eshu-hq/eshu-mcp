# Per-tool route-read census

Companion to the closed-world argument-validation change and the route-read
audit that first mapped every route read. This page records the route-read
census and the coverage claim the closed-world change depends on.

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

The validator honors `additionalProperties: false` and declares it on the
router pair, so this claim is the compatibility proof that closing those
schemas cannot refuse a key the route needs. Among the 223 target tools,
`trace_repo_to_infrastructure`, `list_deployment_config_inventory`,
`list_toxic_exposure_combinations`, `investigate_host_blast_radius`,
`list_security_findings`, the four DevSecOps tools, the six security posture,
remediation progress, and Trusted Advisor tools, `get_repo_working_context`,
and `get_ecosystem_dependency_graph` also declare
`additionalProperties: false` (so undeclared argument keys fail edge schema
validation before reaching core), the 3 pass-through tools carry explicit
`additionalProperties: true`, and the remaining 203 target tools (including
the three live Kubernetes tools, the seven observability and PagerDuty fleet
tools, `resolve_resource_owners`, and `count_ssm_host_inventory`, open-world
upstream) do not yet declare `additionalProperties: false` (they keep
open-world tolerance ahead of the follow-up closure); all route-read gaps are
now resolved in the table below.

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

## Route-read audit (223/223)

Every one of the 223 registered tools was read against its route (the 173
from the original audit, the three cloud/IaC resource tools at the base
extraction commit `21101490ed`, the three DNS/Terraform catalog tools,
`trace_repo_to_infrastructure`, `list_deployment_config_inventory`,
`list_toxic_exposure_combinations` + `investigate_host_blast_radius`,
`list_security_findings`, `list_kubernetes_resources` +
`count_kubernetes_resources` + `get_kubernetes_topology`,
`count_security_findings` + `correlate_cve_end_to_end` +
`get_devsecops_posture` + `rank_remediation_actions`,
`list_observability_dashboards` + `list_observability_rules` +
`list_observability_signals` + `list_incidents` + `list_pagerduty_services`
+ `list_escalation_policies` + `get_oncall_schedule`,
`resolve_resource_owners` alongside the bulk `list_codeowners_ownership`
keys, `count_compute_posture` + `list_compute_posture` +
`get_security_remediation_progress` + `count_trusted_advisor_checks` +
`list_trusted_advisor_checks` + `list_trusted_advisor_resources` +
`count_ssm_host_inventory` alongside the `list_ssm_host_inventory`
platform/EOL filters, `get_repo_working_context`,
`get_ecosystem_dependency_graph`, and the eleven supply-chain parity tools
(`list_container_images`, `list_package_dependency_chains`,
`list_dependencies`, `list_repository_manifest_dependencies`,
`list_advisories`, `get_vulnerability_detail`, `list_sbom_components`,
`list_code_scanning_alerts`, `list_secret_scanning_alerts`,
`list_ci_cd_runs`, and `list_ci_cd_deployments`, each forwarding exactly
its declared keys), and the four vault, work-item, and documentation parity
tools (`list_vault_inventory`, `list_work_items`, `get_work_item_detail`,
and `search_documentation`) plus the filter additions on seven existing
tools (`list_secrets_iam_identity_trust_chains`,
`list_secrets_iam_secret_access_paths`, `list_cloud_resource_inventory`,
`list_cloud_resources`, `count_cloud_resources`, `list_documentation_facts`,
and `list_documentation_findings`), each forwarding exactly its declared
keys (pinned by
`internal/dispatch.TestSchemaVsHandlerContractParity`), which introduce
zero undeclared route reads — pinned directly against the dispatcher filter
lists and resolved request maps by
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
`internal/dispatch.TestSchemaVsHandlerContractParity`). Five categories in
the original 173 read a key the served schema did not declare; each was
split into a declare-or-remove follow-up. Status after the consolidated
reseed (`f4b9d8b903` + `d93a18781c`) and the advisory-evidence and
search-selector contract parity updates:

| Category | Tools | Route-read keys | Follow-up | Status |
| --- | --- | --- | --- | --- |
| `resolve_entity` deprecated alias | `resolve_entity` | `name` | deprecated alias removed | merged |
| incident/run fallbacks | `get_incident_context`, `list_ci_cd_run_correlations` | `incident_id`, `run_id` | fallbacks removed | merged |
| dead-code decorator filter | `analyze_code_relationships` | `exclude_decorated_with` | dead filter removed | merged |
| search selectors | `search_file_content`, `search_entity_content` | `query`, `repo_id` (plus `group_by`, `order` on `search_file_content`; `rank_cursor` on `search_entity_content`) | selectors declared (core + satellite) | merged; declared |
| advisory evidence detail projection | `list_advisory_evidence` | `detail` (`limit` default 10) | key declared | declared |
| whole-map pass-throughs | `explain_dependency_path`, `get_file_lines`, `list_runtime_version_declarations` | (every key, verbatim; `additionalProperties: true`) | pass-throughs marked | merged |

Note on `rank_cursor`: on `search_file_content`, `rank_cursor` is
**intentionally undeclared** in the schema because file search does not
support relevance-walk cursors; the route forwards a supplied `rank_cursor`
so core answers HTTP 400 `rank_cursor_unsupported` (reason `file_search`),
not because it is a valid call parameter. Under future closed-world
validation, rejecting an undeclared `rank_cursor` on `search_file_content`
is the intended behavior, while `search_entity_content` keeps `rank_cursor`
declared.

With all five follow-ups landed, every working route read is
schema-declared (including the `detail` key on `list_advisory_evidence`
and `group_by`/`order` keys on `search_file_content`, pinned by
`TestAdvisoryEvidenceDeclaresDetailAndLimit10` and
`TestSearchFileContentDeclaresGroupByAndOrder`) and the 3 pass-through tools
explicitly declare `additionalProperties: true`. Among the 223 target tools,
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
