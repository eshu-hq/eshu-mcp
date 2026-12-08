# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlays (#12319, #12303, #12308, #12306, #12405).

Re-applies the upstream eshu main contract updates that landed after the
pinned 21101490ed seed commit so re-rendering from pre-overlay seed facts
reproduces the committed tools.json, tool_definitions.json, and
sweep_resolutions.json byte-for-byte without dropping them:

- #12312 (list_advisory_evidence, eshu main 7962545e5c, PR #12331):
  declares detail (summary|handles|full), sets limit.default=10, appends
  the detail/limit summary sentence before the #61 selector sentence, and
  adds detail="summary" to the sweep resolution query.
- #12314 (search_file_content, eshu main a6962da317, PR #12337):
  declares group_by (enum ["repo_id"]) and order (enum ["ordered",
  "unordered"], default "ordered") and updates the opening description.
- #12315 (resolve_entity, eshu main b0ace498de, PR #12334):
  updates the tool description and type field description to document
  cloud_resource and find_infra_resources.
- #12303 (list_cloud_resource_inventory, list_dns_records, eshu-mcp#100):
  adds "cloudflare" to the provider enum and mirrors descriptions/sweeps.
- #12308 (list_deployment_config_inventory, eshu main 961e790315, PR #12357):
  appends tool 181, its definition/router_catalog, and its default sweep row.
- #12306 (list_toxic_exposure_combinations, investigate_host_blast_radius,
  eshu main b6c9244e4a, PR #12396): appends tools 182-183, their
  definitions/router_catalog entries, and their default sweep rows.
- #12405 (list_security_findings and seven-domain investigate_host_blast_radius,
  eshu-hq/eshu#12406 at 9759df51a618): appends tool 184 (list_security_findings),
  its definition/router_catalog entry and default sweep row, and updates
  investigate_host_blast_radius description to include active_security_findings.

Every entry is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

ADVISORY_EVIDENCE_PRE_12312_DESC = (
    "List source-only advisory evidence by CVE, advisory, package, repository, "
    "service, or workload. Repository/service/workload scopes derive advisory "
    "anchors from reducer-owned impact findings only; provider-alert-only rows "
    "are not promoted into owned vulnerability truth."
)

ADVISORY_EVIDENCE_EDGE_SENTENCE = (
    "Provide at least one of cve_id, advisory_id, package_id, repository_id, "
    "service_id, or workload_id; calls with none are rejected."
)

ADVISORY_EVIDENCE_PRE_12312_DESC_WITH_EDGE = (
    ADVISORY_EVIDENCE_PRE_12312_DESC + " " + ADVISORY_EVIDENCE_EDGE_SENTENCE
)

ADVISORY_EVIDENCE_12312_SENTENCE = (
    "Defaults to detail=summary (canonical IDs, counts, source/EPSS/KEV "
    "rollups, and disagreements) and limit=10; request detail=handles for "
    "bounded projected lists or detail=full for complete source records."
)

ADVISORY_EVIDENCE_12312_DESC = (
    ADVISORY_EVIDENCE_PRE_12312_DESC + " " + ADVISORY_EVIDENCE_12312_SENTENCE
)

ADVISORY_EVIDENCE_12312_DESC_WITH_EDGE = (
    ADVISORY_EVIDENCE_12312_DESC + " " + ADVISORY_EVIDENCE_EDGE_SENTENCE
)

ADVISORY_EVIDENCE_DETAIL_PROPERTY = {
    "default": "summary",
    "description": (
        "Response detail projection: summary (default) returns canonical IDs, "
        "counts, source/EPSS/KEV rollups, and disagreements without bulky "
        "nested arrays; handles adds full EPSS/KEV, projected source handles, "
        "and 20-item-capped package/product/reference/fact handles; full "
        "returns complete EvidenceRow payloads."
    ),
    "enum": ["summary", "handles", "full"],
    "type": "string",
}

SEARCH_FILE_CONTENT_PRE_12314_PREFIX = (
    "Search indexed file content across repositories (substring match, "
    "ordered by repository then path)."
)

SEARCH_FILE_CONTENT_12314_PREFIX = (
    "Search indexed file content across repositories (substring match, "
    "ordered by repository then path by default). Pass group_by=\"repo_id\" "
    "(default limit 50, requires a trigram when unscoped) to prefilter and "
    "rank matching repositories by match_count before drilling into specific "
    "repo_ids, or pass order=\"unordered\" for a fast bounded trigram scan "
    "when deterministic order and cursor pagination are not needed."
)

SEARCH_FILE_CONTENT_PRE_12314_TAIL = (
    " A call with no repo_ids runs inside a work budget (2000 ms by default): "
    "when the budget ends before the page is proven complete, the reply is still "
    "a success with truncated=true, truth.level=partial, and a partial object "
    "(reason, rows_scanned_in_order, rows_matched, cursor, budget_ms, elapsed_ms, "
    "overrun_ms, progressed, hint). The rows returned are an ordered prefix of "
    "the exact answer. To continue, pass partial.cursor as cursor and offset = "
    "max(0, offset - rows_matched), but only while partial.progressed is true: "
    "progressed=false means the call scanned nothing inside the budget and "
    "resuming repeats the same request, so scope with repo_ids, raise budget_ms "
    "for this request (100..10000), or stop, and bound any resume loop. Omitted "
    "budget_ms uses the configured server budget; budget_ms on scoped searches "
    "is refused. To get an exact answer, add repo_ids to scope the search; find "
    "candidate repositories first with `list_indexed_repositories` (`name` filter). "
    "Search rows carry match_snippet (a bounded excerpt around the first match; "
    "it may start or end mid-token) and match_line (the 1-based line: exact or "
    "absent, never approximate); either field is absent when its derivation does "
    "not apply. Use get_file_lines for wider context. documents_not_searched "
    "names how many documents no completed statement read on an unscoped reply "
    "(0 on an exact page; -1 when the count itself was cancelled and the number "
    "is unknown, never zero); documents_not_searched_state labels it in-band as "
    "exact, partial, or unknown. Scoped searches and search_entity_content carry "
    "neither field. A file is indexed only if it matched a parser-registry name, "
    "prefix, extension, or documentation format, or is a .gitmodules or "
    "CODEOWNERS file. Dotfiles are not hidden: .eslintrc.js and "
    ".github/workflows/ci.yml are indexed; extensionless names with no registry "
    "entry, such as .env, are not. A file not found may simply not be indexed, "
    "or may be gitignored, in .eshuignore, in a default-pruned directory (for "
    "example node_modules, vendor, dist, or build; the full set is under Default "
    "skips in the .eshuignore reference, eshuignore.md#default-skips), have an "
    "ignored extension, be generated, or be a symlink whose target fails "
    "admission (it leaves the repository, sits in a skipped path, dangles or "
    "loops, or is a different file kind)."
)

SEARCH_FILE_CONTENT_PRE_12314_DESC = (
    SEARCH_FILE_CONTENT_PRE_12314_PREFIX + SEARCH_FILE_CONTENT_PRE_12314_TAIL
)

SEARCH_FILE_CONTENT_12314_DESC = (
    SEARCH_FILE_CONTENT_12314_PREFIX + SEARCH_FILE_CONTENT_PRE_12314_TAIL
)

SEARCH_FILE_CONTENT_GROUP_BY_PROPERTY = {
    "description": (
        "Optional aggregation mode. Use \"repo_id\" to prefilter matching "
        "repositories ordered by match_count DESC, repo_id ASC (default limit "
        "50) without returning file rows. Refused with cursor, "
        "order=\"unordered\", or unscoped non-trigram patterns."
    ),
    "enum": ["repo_id"],
    "type": "string",
}

SEARCH_FILE_CONTENT_ORDER_PROPERTY = {
    "default": "ordered",
    "description": (
        "Result ordering mode. \"ordered\" (default) keeps deterministic "
        "repo_id, relative_path order and cursor resume. \"unordered\" uses a "
        "fast bounded trigram scan with unspecified order; refused with "
        "cursor, offset > 0, or group_by=\"repo_id\"."
    ),
    "enum": ["ordered", "unordered"],
    "type": "string",
}

RESOLVE_ENTITY_PRE_12315_DESC = (
    "Resolve an exact case-sensitive entity name. Omitting type (and repo_id) "
    "runs a global search across every kind by exact name (repository, "
    "workload, package, and content entity) and returns one ranked list where "
    "each match carries its kind, canonical id, and next selector; names under "
    "3 characters are refused. A supplied type narrows the global lookup to "
    "that index. Repository, directory, and file types require repo_id. "
    "Canonical content-entity IDs keep their dedicated exact path."
)

RESOLVE_ENTITY_12315_DESC = (
    "Resolve an exact case-sensitive entity name (or exact/prefix "
    "cloud_resource identifier such as name, resource_id, ARN, or UID). "
    "Omitting type (and repo_id) runs a global search across every kind "
    "(repository, workload, package, cloud_resource, and content entity) and "
    "returns one ranked list where each match carries its kind, canonical id, "
    "and next selector; names under 3 characters are refused. A supplied type "
    "narrows the global lookup to that index (workload and cloud_resource use "
    "their authoritative graph paths). Use resolve_entity to turn a known "
    "name, ARN, or ID into a canonical handle; use find_infra_resources for "
    "broader free-text or filtered cloud/IaC inventory searches. Repository, "
    "directory, and file types require repo_id. Canonical content-entity IDs "
    "keep their dedicated exact path."
)

RESOLVE_ENTITY_PRE_12315_TYPE_DESC = (
    "Single entity type. Optional: omit it (with no repo_id) to search every "
    "kind by exact name; workload keeps its authoritative graph path."
)

RESOLVE_ENTITY_12315_TYPE_DESC = (
    "Single entity type (for example function, class, workload, or "
    "cloud_resource). Optional: omit it (with no repo_id) to search every "
    "kind; workload and cloud_resource use their authoritative graph paths."
)


PRE_12312_ADVISORY_SWEEP_QUERY_KEYS = frozenset({
    "advisory_id",
    "after_advisory_key",
    "cve_id",
    "limit",
    "package_id",
    "repository_id",
    "service_id",
    "source",
    "workload_id",
})


def apply_contract_parity_12319(definitions):
    """Re-apply post-21101490ed #12312/#12314/#12315 tool schema parity.

    Runs ahead of apply_edge_contract so the #61 selector sentence appends
    after the #12312 detail/limit sentence on list_advisory_evidence. Every
    overlay is gated strictly on the exact pre-#12319 seed text so future
    upstream rewordings pass through untouched.
    """
    applied = []
    by_name = {tool["name"]: tool for tool in definitions["registry_tools"]}

    advisory = by_name.get("list_advisory_evidence")
    if advisory is not None:
        advisory_desc = advisory["description"]
        if advisory_desc == ADVISORY_EVIDENCE_PRE_12312_DESC:
            advisory["description"] = ADVISORY_EVIDENCE_12312_DESC
            matched_advisory = True
        elif advisory_desc == ADVISORY_EVIDENCE_PRE_12312_DESC_WITH_EDGE:
            advisory["description"] = ADVISORY_EVIDENCE_12312_DESC_WITH_EDGE
            matched_advisory = True
        else:
            matched_advisory = False
        if matched_advisory:
            applied.append(("list_advisory_evidence", "description", "detail=summary"))
            props = advisory["inputSchema"].setdefault("properties", {})
            if "detail" not in props:
                props["detail"] = copy.deepcopy(ADVISORY_EVIDENCE_DETAIL_PROPERTY)
                applied.append(("list_advisory_evidence", "property", "detail"))
            if isinstance(props.get("limit"), dict) and props["limit"].get("default") == 50:
                props["limit"]["default"] = 10
                applied.append(("list_advisory_evidence", "default", "limit=10"))

    search = by_name.get("search_file_content")
    if search is not None:
        if search["description"] == SEARCH_FILE_CONTENT_PRE_12314_DESC:
            search["description"] = SEARCH_FILE_CONTENT_12314_DESC
            applied.append(("search_file_content", "description", "group_by/order"))
            props = search["inputSchema"].setdefault("properties", {})
            if "group_by" not in props:
                props["group_by"] = copy.deepcopy(SEARCH_FILE_CONTENT_GROUP_BY_PROPERTY)
                applied.append(("search_file_content", "property", "group_by"))
            if "order" not in props:
                props["order"] = copy.deepcopy(SEARCH_FILE_CONTENT_ORDER_PROPERTY)
                applied.append(("search_file_content", "property", "order"))

    resolve = by_name.get("resolve_entity")
    if resolve is not None:
        if resolve["description"] == RESOLVE_ENTITY_PRE_12315_DESC:
            resolve["description"] = RESOLVE_ENTITY_12315_DESC
            applied.append(("resolve_entity", "description", "cloud_resource"))
        props = resolve["inputSchema"].setdefault("properties", {})
        type_prop = props.get("type")
        if (
            isinstance(type_prop, dict)
            and type_prop.get("description") == RESOLVE_ENTITY_PRE_12315_TYPE_DESC
        ):
            type_prop["description"] = RESOLVE_ENTITY_12315_TYPE_DESC
            applied.append(("resolve_entity", "field", "type"))

    return applied


def apply_sweep_parity_12319(resolutions):
    """Re-apply #12312 detail=summary default onto exact pre-#12312 advisory sweep rows."""
    applied = []
    for row in resolutions.get("list_advisory_evidence", []):
        query = row.get("query")
        if (
            row.get("path") == "/api/v0/supply-chain/advisories/evidence"
            and isinstance(query, dict)
            and set(query.keys()) == PRE_12312_ADVISORY_SWEEP_QUERY_KEYS
        ):
            query["detail"] = "summary"
            applied.append(("list_advisory_evidence", "query", "detail=summary"))
    return applied


CLOUD_INVENTORY_PRE_12303_DESC = (
    "List canonical multi-cloud resource identities (reducer_cloud_resource_identity) by bounded provider, "
    "scope, and management_origin filters. Returns provider, normalized identity, management_origin, "
    "per-layer evidence flags, provider-neutral source state, optional keyed tag fingerprints, optional "
    "bounded identity-policy evidence, and optional sanitized freshness evidence. Unsupported on lightweight "
    "local runtime. account_id/project_id/subscription_id are provider-SPECIFIC aliases (account_id->aws, "
    "project_id->gcp, subscription_id->azure): all three resolve against one shared canonical key with no "
    "per-provider disambiguation, so a numeric value (an AWS account id and a GCP project number can be the "
    "identical decimal string) could otherwise match the wrong provider's resource. Each alias REQUIRES its "
    "matching provider exactly; omitting provider, or supplying a mismatched provider (e.g. provider=gcp "
    "with account_id), is rejected as invalid_argument. When an account_id/project_id/subscription_id-filtered "
    "call returns zero resources, check the response's warning_flags array before concluding the account does "
    "not exist: account_alias_rollout_gap means a canonical row in the same provider/access scope predates "
    "the account_id rollout (it will resolve once that scope's next collector sync re-admits it, so zero rows "
    "does NOT prove no such account), and account_alias_rollout_gap_check_failed means that disambiguation "
    "check itself could not run. warning_flags is absent when the check ran and found no such gap -- a genuine "
    "no-such-account result -- and is never present for a scope_id-filtered or unfiltered call, or any call "
    "that already returned resources."
)

CLOUD_INVENTORY_12303_DESC = (
    "List canonical multi-cloud resource identities (reducer_cloud_resource_identity) by bounded provider, "
    "scope, and management_origin filters. Returns provider, normalized identity, management_origin, "
    "per-layer evidence flags, provider-neutral source state, optional keyed tag fingerprints, optional "
    "bounded identity-policy evidence, and optional sanitized freshness evidence. Unsupported on lightweight "
    "local runtime. account_id/project_id/subscription_id are provider-SPECIFIC aliases (account_id->aws or "
    "cloudflare, project_id->gcp, subscription_id->azure): all three resolve against one shared canonical key "
    "with no per-provider disambiguation, so a numeric value could otherwise match the wrong provider's "
    "resource. Each alias REQUIRES its matching provider; omitting provider, or supplying a mismatched provider "
    "(e.g. provider=gcp with account_id), is rejected as invalid_argument. When an "
    "account_id/project_id/subscription_id-filtered call returns zero resources, check the response's "
    "warning_flags array before concluding the account does not exist."
)

CLOUD_INVENTORY_PRE_12303_PROVIDER_DESC = (
    "Cloud provider filter: aws, gcp, or azure. REQUIRED alongside account_id/project_id/subscription_id, "
    "and must match the alias used (account_id->aws, project_id->gcp, subscription_id->azure)."
)

CLOUD_INVENTORY_12303_PROVIDER_DESC = (
    "Cloud provider filter: aws, gcp, azure, or cloudflare. REQUIRED alongside "
    "account_id/project_id/subscription_id, and must match the alias used (account_id->aws or cloudflare, "
    "project_id->gcp, subscription_id->azure)."
)

CLOUD_INVENTORY_PRE_12303_ACCOUNT_DESC = (
    "Raw AWS account number. Requires provider=aws exactly (rejected with any other provider value). Matches "
    "every canonical resource whose admitting source fact carried this account_id, which can span multiple "
    "region/service partitions (scope ids)."
)

CLOUD_INVENTORY_12303_ACCOUNT_DESC = (
    "Raw AWS or Cloudflare account identifier. Requires provider=aws or provider=cloudflare (rejected with "
    "any other provider value). Matches every canonical resource whose admitting source fact carried this "
    "account_id."
)

DNS_RECORDS_PRE_12303_DESC = (
    "List materialized active-generation multi-cloud DNS records across AWS Route53 (raw), GCP Cloud DNS "
    "(fingerprinted), and Azure DNS (fingerprinted) from dns_records_current. Filterable by provider (aws, "
    "gcp, azure), account_id, hosted_zone_id, hosted_zone_name, record_name, record_type, target, or "
    "owning_repo_id. Results are deterministically ordered by normalized_record_name, record_type, "
    "hosted_zone_id, record_uid with bounded keyset pagination (default limit 50, max 200; pass next_cursor "
    "as cursor). Includes zone_cloud_resource_uid and exact unique target_cloud_resource_uid when uniquely "
    "resolved (omitted when unresolved or ambiguous). Use for DNS-to-cloud routing discovery rather than raw "
    "zone-wide dumps when filters are known."
)

DNS_RECORDS_12303_DESC = (
    "List materialized active-generation multi-cloud DNS records across AWS Route53 (raw), GCP Cloud DNS "
    "(fingerprinted), Azure DNS (fingerprinted), and Cloudflare DNS (raw or redacted) from "
    "dns_records_current. Filterable by provider (aws, gcp, azure, cloudflare), account_id, hosted_zone_id, "
    "hosted_zone_name, record_name, record_type, target, or owning_repo_id. Results are deterministically "
    "ordered by normalized_record_name, record_type, hosted_zone_id, record_uid with bounded keyset "
    "pagination (default limit 50, max 200; pass next_cursor as cursor). Includes zone_cloud_resource_uid "
    "and exact unique target_cloud_resource_uid when uniquely resolved (omitted when unresolved or ambiguous). "
    "Use for DNS-to-cloud routing discovery rather than raw zone-wide dumps when filters are known."
)

DNS_RECORDS_PRE_12303_PROVIDER_DESC = "Filter by cloud provider: aws, gcp, or azure."
DNS_RECORDS_12303_PROVIDER_DESC = "Filter by cloud provider: aws, gcp, azure, or cloudflare."
DNS_RECORDS_PRE_12303_ACCOUNT_DESC = "Filter by AWS account id, GCP project id, or Azure subscription id."
DNS_RECORDS_12303_ACCOUNT_DESC = "Filter by AWS or Cloudflare account id, GCP project id, or Azure subscription id."


def apply_contract_parity_12303(definitions):
    """Re-apply post-21101490ed #12303 Cloudflare provider enum & description parity."""
    applied = []
    by_name = {tool["name"]: tool for tool in definitions["registry_tools"]}

    inv = by_name.get("list_cloud_resource_inventory")
    if inv is not None:
        if inv.get("description") == CLOUD_INVENTORY_PRE_12303_DESC:
            inv["description"] = CLOUD_INVENTORY_12303_DESC
            applied.append(("list_cloud_resource_inventory", "description", "cloudflare"))
        props = inv.get("inputSchema", {}).get("properties", {})
        provider_prop = props.get("provider")
        if isinstance(provider_prop, dict) and provider_prop.get("enum") == ["aws", "gcp", "azure"]:
            provider_prop["enum"] = ["aws", "gcp", "azure", "cloudflare"]
            applied.append(("list_cloud_resource_inventory", "enum", "cloudflare"))
        if isinstance(provider_prop, dict) and provider_prop.get("description") == CLOUD_INVENTORY_PRE_12303_PROVIDER_DESC:
            provider_prop["description"] = CLOUD_INVENTORY_12303_PROVIDER_DESC
            applied.append(("list_cloud_resource_inventory", "field", "provider"))
        acct_prop = props.get("account_id")
        if isinstance(acct_prop, dict) and acct_prop.get("description") == CLOUD_INVENTORY_PRE_12303_ACCOUNT_DESC:
            acct_prop["description"] = CLOUD_INVENTORY_12303_ACCOUNT_DESC
            applied.append(("list_cloud_resource_inventory", "field", "account_id"))

    dns = by_name.get("list_dns_records")
    if dns is not None:
        if dns.get("description") == DNS_RECORDS_PRE_12303_DESC:
            dns["description"] = DNS_RECORDS_12303_DESC
            applied.append(("list_dns_records", "description", "cloudflare"))
        props = dns.get("inputSchema", {}).get("properties", {})
        provider_prop = props.get("provider")
        if isinstance(provider_prop, dict) and provider_prop.get("enum") == ["aws", "gcp", "azure"]:
            provider_prop["enum"] = ["aws", "gcp", "azure", "cloudflare"]
            applied.append(("list_dns_records", "enum", "cloudflare"))
        if isinstance(provider_prop, dict) and provider_prop.get("description") == DNS_RECORDS_PRE_12303_PROVIDER_DESC:
            provider_prop["description"] = DNS_RECORDS_12303_PROVIDER_DESC
            applied.append(("list_dns_records", "field", "provider"))
        acct_prop = props.get("account_id")
        if isinstance(acct_prop, dict) and acct_prop.get("description") == DNS_RECORDS_PRE_12303_ACCOUNT_DESC:
            acct_prop["description"] = DNS_RECORDS_12303_ACCOUNT_DESC
            applied.append(("list_dns_records", "field", "account_id"))

    return applied


SWEEP_PARITY_12303_ROWS = {
    "list_cloud_resource_inventory": {
        "arguments": {
            "account_id": "cf-acct-1",
            "limit": 5,
            "provider": "cloudflare",
        },
        "body": None,
        "label": "cloudflare_account",
        "method": "GET",
        "path": "/api/v0/cloud/inventory",
        "query": {
            "account_id": "cf-acct-1",
            "limit": "5",
            "provider": "cloudflare",
        },
    },
    "list_dns_records": {
        "arguments": {
            "limit": 5,
            "provider": "cloudflare",
        },
        "body": None,
        "label": "cloudflare",
        "method": "GET",
        "path": "/api/v0/cloud/dns-records",
        "query": {
            "limit": "5",
            "provider": "cloudflare",
        },
    },
}


def apply_sweep_parity_12303(resolutions):
    """Re-apply #12303 Cloudflare sweep rows when missing from pre-#12303 resolutions."""
    applied = []
    for tool_name, expected_row in SWEEP_PARITY_12303_ROWS.items():
        rows = resolutions.get(tool_name)
        if not isinstance(rows, list) or not rows:
            continue
        if not any(isinstance(r, dict) and r.get("path") == expected_row["path"] for r in rows):
            continue
        if any(isinstance(r, dict) and r.get("label") == expected_row["label"] for r in rows):
            continue
        rows.append(copy.deepcopy(expected_row))
        applied.append((tool_name, "sweep", expected_row["label"]))
    return applied


DEPLOYMENT_CONFIG_TOOL_NAME = "list_deployment_config_inventory"

DEPLOYMENT_CONFIG_DEFINITION = {
    "description": (
        "List non-secret structural metadata extracted from Java deployment "
        "XML (WEB-INF/web.xml, context.xml, server.xml, components.xml, "
        "pages.xml), Java .properties, and Jinja2 XML/.properties server "
        "templates: datasources, JNDI resources, servlet/framework "
        "declarations, and secret references. Scope optionally with repo_id, "
        "service_id, or service_name; filter by config_kind, provider, "
        "jndi_name, or host. Rows are ordered deterministically by "
        "(repo_id, relative_path, start_line, entity_id); pass next_cursor as "
        "cursor when truncated is true. Literal secret values and "
        "source_cache bodies are unconditionally withheld."
    ),
    "inputSchema": {
        "additionalProperties": False,
        "properties": {
            "config_kind": {
                "description": "Optional deployment configuration entity kind.",
                "enum": [
                    "datasource",
                    "jndi_resource",
                    "servlet_declaration",
                    "secret_reference",
                ],
                "type": "string",
            },
            "cursor": {
                "description": "Opaque next_cursor from a prior truncated page.",
                "type": "string",
            },
            "host": {
                "description": "Optional exact datasource or resource hostname filter.",
                "type": "string",
            },
            "jndi_name": {
                "description": "Optional exact JNDI name filter.",
                "type": "string",
            },
            "limit": {
                "default": 50,
                "description": "Maximum entities to return (default 50, max 200).",
                "maximum": 200,
                "minimum": 1,
                "type": "integer",
            },
            "provider": {
                "description": (
                    "Optional secret reference provider filter (vault, "
                    "ansible_vault, ssm, env, jasypt, placeholder, "
                    "properties_placeholder, or future providers)."
                ),
                "type": "string",
            },
            "repo_id": {
                "description": "Repository id or selector (resolved within caller grants).",
                "type": "string",
            },
            "service_id": {
                "description": "Workload or service node id resolved via Neo4j to owning repositories.",
                "type": "string",
            },
            "service_name": {
                "description": "Workload or service name resolved via Neo4j to owning repositories.",
                "type": "string",
            },
        },
        "type": "object",
    },
    "name": DEPLOYMENT_CONFIG_TOOL_NAME,
}

DEPLOYMENT_CONFIG_EXAMPLE = {}

DEPLOYMENT_CONFIG_ROUTER_CATALOG = {
    "canonical": False,
    "cost": "moderate",
    "intents": [
        "list datasources in deployment config",
        "find jndi resources across services",
        "servlet declarations in web xml",
        "secret references in java properties and jinja2 templates",
    ],
}

SWEEP_PARITY_12308_ROW = {
    "arguments": {
        "limit": 5,
    },
    "body": {
        "limit": 5,
    },
    "label": "default",
    "method": "POST",
    "path": "/api/v0/deployment-config/query",
}


def apply_contract_parity_12308(definitions):
    """Append the #12308 list_deployment_config_inventory definition when absent."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    names = {
        tool["name"]
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    if DEPLOYMENT_CONFIG_TOOL_NAME not in names:
        registry_tools.append(copy.deepcopy(DEPLOYMENT_CONFIG_DEFINITION))
        applied.append((DEPLOYMENT_CONFIG_TOOL_NAME, "registry_tool", "appended"))
        examples = definitions.setdefault("examples", {})
        if DEPLOYMENT_CONFIG_TOOL_NAME not in examples:
            examples[DEPLOYMENT_CONFIG_TOOL_NAME] = copy.deepcopy(DEPLOYMENT_CONFIG_EXAMPLE)
            applied.append((DEPLOYMENT_CONFIG_TOOL_NAME, "example", "added"))
        router_catalog = definitions.setdefault("router_catalog", {})
        if DEPLOYMENT_CONFIG_TOOL_NAME not in router_catalog:
            router_catalog[DEPLOYMENT_CONFIG_TOOL_NAME] = copy.deepcopy(
                DEPLOYMENT_CONFIG_ROUTER_CATALOG
            )
            applied.append((DEPLOYMENT_CONFIG_TOOL_NAME, "router_catalog", "added"))
    return applied


def apply_sweep_parity_12308(resolutions):
    """Add the #12308 list_deployment_config_inventory sweep row when absent."""
    rows = resolutions.get(DEPLOYMENT_CONFIG_TOOL_NAME)
    if isinstance(rows, list) and rows:
        return []
    resolutions[DEPLOYMENT_CONFIG_TOOL_NAME] = [copy.deepcopy(SWEEP_PARITY_12308_ROW)]
    return [(DEPLOYMENT_CONFIG_TOOL_NAME, "sweep", SWEEP_PARITY_12308_ROW["label"])]


TOXIC_COMBINATIONS_TOOL_NAME = "list_toxic_exposure_combinations"
HOST_BLAST_RADIUS_TOOL_NAME = "investigate_host_blast_radius"

PARITY_12306_ENTRIES = [
    {
        "name": TOXIC_COMBINATIONS_TOOL_NAME,
        "definition": {
            "description": (
                "List pre-materialized toxic exposure combination findings across EC2 hosts via "
                "GET /api/v0/security/toxic-combinations. Supports account, environment, "
                "min_factors (1..20), severity (critical|high|medium|low), limit (1..100, default 25), "
                "and offset pagination. Returns ranked findings with active factor breakdowns, host "
                "identity, and truth.omissions for absent optional collectors (ssm, code_or_iac, "
                "wafv2_or_cloudflare)."
            ),
            "inputSchema": {
                "additionalProperties": False,
                "properties": {
                    "account": {
                        "description": "Optional AWS account ID filter.",
                        "type": "string",
                    },
                    "environment": {
                        "description": "Optional deployment environment filter.",
                        "type": "string",
                    },
                    "limit": {
                        "default": 25,
                        "description": "Maximum findings returned per page (1..100, default 25).",
                        "maximum": 100,
                        "minimum": 1,
                        "type": "integer",
                    },
                    "min_factors": {
                        "description": "Optional minimum active factor count threshold (1..20).",
                        "maximum": 20,
                        "minimum": 1,
                        "type": "integer",
                    },
                    "offset": {
                        "default": 0,
                        "description": "Zero-based pagination offset.",
                        "minimum": 0,
                        "type": "integer",
                    },
                    "severity": {
                        "description": "Optional severity filter (critical, high, medium, low).",
                        "enum": ["critical", "high", "medium", "low"],
                        "type": "string",
                    },
                },
                "required": [],
                "type": "object",
            },
            "name": TOXIC_COMBINATIONS_TOOL_NAME,
        },
        "example": {},
        "router_catalog": {
            "canonical": True,
            "cost": "moderate",
            "intents": [
                "toxic exposure combinations",
                "ec2 internet exposed imds wildcard findings",
                "host security risk findings",
                "toxic combination attack paths",
            ],
        },
        "sweep": {
            "arguments": {"limit": 5},
            "body": None,
            "label": "default",
            "method": "GET",
            "path": "/api/v0/security/toxic-combinations",
            "query": {"limit": "5"},
        },
    },
    {
        "name": HOST_BLAST_RADIUS_TOOL_NAME,
        "definition": {
            "description": (
                "Investigate a bounded six-domain security blast radius for an EC2 host via "
                "POST /api/v0/impact/host-blast-radius. Provide at least one selector (uid, arn, "
                "instance_id, or hostname). Covers ingress_edge, host_posture_and_cves (IMDS, SSM, "
                "EOL, CVEs, toxic findings), iam_blast_radius, vpc_lateral_reachability, "
                "code_and_iac_ownership (authoritative separated from heuristic_tag_candidates), and "
                "forensic_log_locations."
            ),
            "inputSchema": {
                "additionalProperties": False,
                "properties": {
                    "arn": {
                        "description": "AWS EC2 host ARN.",
                        "type": "string",
                    },
                    "hostname": {
                        "description": "Host display name (CloudResource.name).",
                        "type": "string",
                    },
                    "instance_id": {
                        "description": "EC2 instance ID (CloudResource.resource_id).",
                        "type": "string",
                    },
                    "limit": {
                        "default": 25,
                        "description": "Bounded item limit per triage section (1..50, default 25).",
                        "maximum": 50,
                        "minimum": 1,
                        "type": "integer",
                    },
                    "uid": {
                        "description": "Canonical CloudResource host UID (highest selector priority).",
                        "type": "string",
                    },
                },
                "required": [],
                "type": "object",
            },
            "name": HOST_BLAST_RADIUS_TOOL_NAME,
        },
        "example": {},
        "router_catalog": {
            "canonical": False,
            "cost": "high",
            "intents": [
                "host blast radius dossier",
                "ec2 host security triage",
                "iam escalation and lateral reachability for instance",
                "forensic log locations for ec2 host",
            ],
        },
        "sweep": {
            "arguments": {"instance_id": "$RESOURCE", "limit": 5},
            "body": {"instance_id": "$RESOURCE", "limit": 5},
            "label": "default",
            "method": "POST",
            "path": "/api/v0/impact/host-blast-radius",
        },
    },
]


def apply_contract_parity_12306(definitions):
    """Append #12306 toxic-combination and host blast-radius definitions when absent."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    names = {
        tool["name"]
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})
    for entry in PARITY_12306_ENTRIES:
        name = entry["name"]
        if name not in names:
            registry_tools.append(copy.deepcopy(entry["definition"]))
            names.add(name)
            applied.append((name, "registry_tool", "appended"))
            if name not in examples:
                examples[name] = copy.deepcopy(entry["example"])
                applied.append((name, "example", "added"))
            if name not in router_catalog:
                router_catalog[name] = copy.deepcopy(entry["router_catalog"])
                applied.append((name, "router_catalog", "added"))
    return applied


def apply_sweep_parity_12306(resolutions):
    """Add #12306 toxic-combination and host blast-radius sweep rows when absent."""
    applied = []
    for entry in PARITY_12306_ENTRIES:
        name = entry["name"]
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(entry["sweep"])]
        applied.append((name, "sweep", entry["sweep"]["label"]))
    return applied


SECURITY_FINDINGS_TOOL_NAME = "list_security_findings"

HOST_BLAST_RADIUS_PRE_12405_DESC = (
    "Investigate a bounded six-domain security blast radius for an EC2 host via "
    "POST /api/v0/impact/host-blast-radius. Provide at least one selector (uid, arn, "
    "instance_id, or hostname). Covers ingress_edge, host_posture_and_cves (IMDS, SSM, "
    "EOL, CVEs, toxic findings), iam_blast_radius, vpc_lateral_reachability, "
    "code_and_iac_ownership (authoritative separated from heuristic_tag_candidates), and "
    "forensic_log_locations."
)

HOST_BLAST_RADIUS_12405_DESC = (
    "Investigate a bounded seven-domain security blast radius for an EC2 host via "
    "POST /api/v0/impact/host-blast-radius. Provide at least one selector (uid, arn, "
    "instance_id, or hostname). Covers ingress_edge, host_posture_and_cves (IMDS, SSM, "
    "EOL, CVEs, toxic findings), iam_blast_radius, vpc_lateral_reachability, "
    "code_and_iac_ownership (authoritative separated from heuristic_tag_candidates), "
    "forensic_log_locations, and active_security_findings."
)

SECURITY_FINDINGS_DEFINITION = {
    "description": (
        "List materialized cloud security findings coalesced across GuardDuty, Security Hub, "
        "Inspector2, and AWS Config via GET /api/v0/security/findings. Supports optional "
        "filters account_id, region, source_service, category "
        "(threat|posture|vulnerability|health), severity "
        "(CRITICAL|HIGH|MEDIUM|LOW|INFORMATIONAL), status (ACTIVE|ARCHIVED|ALL, default "
        "ACTIVE), resource (linked CloudResource ARN, resource ID, or UID), limit (1..200, "
        "default 50), and offset pagination. Returns deterministic findings sorted by "
        "severity rank, recency, and UID with linked affected_resources and truth.omissions "
        "for absent or truncated results."
    ),
    "inputSchema": {
        "additionalProperties": False,
        "properties": {
            "account_id": {
                "description": "Optional AWS account ID filter.",
                "type": "string",
            },
            "category": {
                "description": "Optional finding category filter (threat, posture, vulnerability, health).",
                "type": "string",
            },
            "limit": {
                "default": 50,
                "description": "Maximum findings returned per page (1..200, default 50).",
                "maximum": 200,
                "minimum": 1,
                "type": "integer",
            },
            "offset": {
                "default": 0,
                "description": "Zero-based pagination offset.",
                "minimum": 0,
                "type": "integer",
            },
            "region": {
                "description": "Optional AWS region filter (e.g. us-east-1).",
                "type": "string",
            },
            "resource": {
                "description": "Optional affected resource filter matching linked CloudResource ARN, resource ID, or UID.",
                "type": "string",
            },
            "severity": {
                "description": "Optional uppercase severity filter.",
                "enum": ["CRITICAL", "HIGH", "MEDIUM", "LOW", "INFORMATIONAL"],
                "type": "string",
            },
            "source_service": {
                "description": "Optional source service filter (e.g. guardduty, securityhub, inspector2, config), matched against primary and coalesced sources.",
                "type": "string",
            },
            "status": {
                "default": "ACTIVE",
                "description": "Optional finding record state filter (defaults to ACTIVE).",
                "enum": ["ACTIVE", "ARCHIVED", "ALL"],
                "type": "string",
            },
        },
        "required": [],
        "type": "object",
    },
    "name": SECURITY_FINDINGS_TOOL_NAME,
}

SECURITY_FINDINGS_EXAMPLE = {}

SECURITY_FINDINGS_ROUTER_CATALOG = {
    "canonical": True,
    "cost": "moderate",
    "intents": [
        "list cloud security findings",
        "guardduty securityhub inspector2 config findings",
        "active cloud security threats and vulnerabilities",
        "security findings affecting aws resource or account",
    ],
}

SWEEP_PARITY_12405_ROW = {
    "arguments": {"limit": 5},
    "body": None,
    "label": "default",
    "method": "GET",
    "path": "/api/v0/security/findings",
    "query": {"limit": "5"},
}


def apply_contract_parity_12405(definitions):
    """Apply #12405 list_security_findings append and seven-domain host blast-radius wording."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }

    host = by_name.get(HOST_BLAST_RADIUS_TOOL_NAME)
    if host is not None and host.get("description") == HOST_BLAST_RADIUS_PRE_12405_DESC:
        host["description"] = HOST_BLAST_RADIUS_12405_DESC
        applied.append((HOST_BLAST_RADIUS_TOOL_NAME, "description", "active_security_findings"))

    if SECURITY_FINDINGS_TOOL_NAME not in by_name:
        registry_tools.append(copy.deepcopy(SECURITY_FINDINGS_DEFINITION))
        applied.append((SECURITY_FINDINGS_TOOL_NAME, "registry_tool", "appended"))
        examples = definitions.setdefault("examples", {})
        if SECURITY_FINDINGS_TOOL_NAME not in examples:
            examples[SECURITY_FINDINGS_TOOL_NAME] = copy.deepcopy(SECURITY_FINDINGS_EXAMPLE)
            applied.append((SECURITY_FINDINGS_TOOL_NAME, "example", "added"))
        router_catalog = definitions.setdefault("router_catalog", {})
        if SECURITY_FINDINGS_TOOL_NAME not in router_catalog:
            router_catalog[SECURITY_FINDINGS_TOOL_NAME] = copy.deepcopy(
                SECURITY_FINDINGS_ROUTER_CATALOG
            )
            applied.append((SECURITY_FINDINGS_TOOL_NAME, "router_catalog", "added"))
    return applied


def apply_sweep_parity_12405(resolutions):
    """Add the #12405 list_security_findings sweep row when absent."""
    rows = resolutions.get(SECURITY_FINDINGS_TOOL_NAME)
    if isinstance(rows, list) and rows:
        return []
    resolutions[SECURITY_FINDINGS_TOOL_NAME] = [copy.deepcopy(SWEEP_PARITY_12405_ROW)]
    return [(SECURITY_FINDINGS_TOOL_NAME, "sweep", SWEEP_PARITY_12405_ROW["label"])]
