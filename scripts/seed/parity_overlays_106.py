# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#106 (Wave 2-B of eshu#12415).

Appends the four DevSecOps summary, CVE correlation, executive posture, and
remediation ranking tools at registration positions 187..190 (after
get_kubernetes_topology):

- count_security_findings  -> GET /api/v0/security/findings/summary
- correlate_cve_end_to_end -> GET /api/v0/security/cve/{cve_id}/correlation
- get_devsecops_posture    -> GET /api/v0/security/posture
- rank_remediation_actions -> GET /api/v0/security/remediation/top-actions

And upgrades six existing tools with Wave 0/1 & #12350/#12419 backend filter
and grouping parity:

- list_security_findings: exploit_available, fix_available, deduped_only
- list_supply_chain_impact_findings: kev, reachability, detail
- count_supply_chain_impact_findings: kev, reachability
- get_supply_chain_impact_inventory: kev, reachability, group_by += cve_id, package_id
- trace_repo_to_infrastructure: include_security_findings
- count_cloud_resources: group_by += provider

Every entry is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

COUNT_SECURITY_FINDINGS_TOOL = "count_security_findings"
CORRELATE_CVE_TOOL = "correlate_cve_end_to_end"
DEVSECOPS_POSTURE_TOOL = "get_devsecops_posture"
RANK_REMEDIATION_TOOL = "rank_remediation_actions"

NEW_TOOL_NAMES = (
    COUNT_SECURITY_FINDINGS_TOOL,
    CORRELATE_CVE_TOOL,
    DEVSECOPS_POSTURE_TOOL,
    RANK_REMEDIATION_TOOL,
)

SECURITY_FINDINGS_BOOL_PROPERTIES = {
    "deduped_only": {
        "description": "Optional filter restricting to findings coalesced across multiple security tools (true keeps only cross-tool deduped findings).",
        "type": "boolean",
    },
    "exploit_available": {
        "description": "Optional filter matching explicit exploit_available boolean equality (unpopulated findings are excluded).",
        "type": "boolean",
    },
    "fix_available": {
        "description": "Optional filter matching explicit fix_available boolean equality (unpopulated findings are excluded).",
        "type": "boolean",
    },
}

LIST_SECURITY_FINDINGS_PRE_106_DESC = (
    "List materialized cloud security findings coalesced across GuardDuty, Security Hub, "
    "Inspector2, and AWS Config via GET /api/v0/security/findings. Supports optional "
    "filters account_id, region, source_service, category "
    "(threat|posture|vulnerability|health), severity "
    "(CRITICAL|HIGH|MEDIUM|LOW|INFORMATIONAL), status (ACTIVE|ARCHIVED|ALL, default "
    "ACTIVE), resource (linked CloudResource ARN, resource ID, or UID), limit (1..200, "
    "default 50), and offset pagination. Returns deterministic findings sorted by "
    "severity rank, recency, and UID with linked affected_resources and truth.omissions "
    "for absent or truncated results."
)

LIST_SECURITY_FINDINGS_106_DESC = (
    "List materialized cloud security findings coalesced across GuardDuty, Security Hub, "
    "Inspector2, and AWS Config via GET /api/v0/security/findings. Supports optional "
    "filters account_id, region, source_service, category "
    "(threat|posture|vulnerability|health), severity "
    "(CRITICAL|HIGH|MEDIUM|LOW|INFORMATIONAL), status (ACTIVE|ARCHIVED|ALL, default "
    "ACTIVE), exploit_available, fix_available, deduped_only, resource (linked "
    "CloudResource ARN, resource ID, or UID), limit (1..200, default 50), and offset "
    "pagination. Returns deterministic findings sorted by severity rank, recency, and "
    "UID with linked affected_resources and truth.omissions for absent or truncated "
    "results."
)

SUPPLY_CHAIN_LIST_KEV_PROPERTY = {
    "description": "Known-exploited rank filter on the picked finding row. true narrows the page to known-exploited findings, false excludes them; omitted disables the filter. Never satisfies the scope anchor on its own.",
    "type": "boolean",
}

SUPPLY_CHAIN_LIST_REACHABILITY_PROPERTY = {
    "description": "Coarse reachability rank filter on the picked finding row: reachable admits only proven-reachable findings, unreachable only proven-uncalled findings, unknown everything else. Omitted disables the filter.",
    "enum": ["reachable", "unreachable", "unknown"],
    "type": "string",
}

SUPPLY_CHAIN_LIST_DETAIL_PROPERTY = {
    "default": "full",
    "description": "Response detail projection mode: handles (~1 KiB/row core identifiers, repository name, package, CVE, severity, status), summary (omits bulky evidence/trace arrays), or full (default, unmodified finding rows). Non-full modes disclose omitted sections in truth.omissions.",
    "enum": ["handles", "summary", "full"],
    "type": "string",
}

SUPPLY_CHAIN_COUNT_KEV_PROPERTY = {
    "description": "Known-exploited rank filter on the picked finding row. true narrows the totals to known-exploited findings, false excludes them; omitted disables the filter.",
    "type": "boolean",
}

SUPPLY_CHAIN_COUNT_REACHABILITY_PROPERTY = {
    "description": "Coarse reachability rank filter on the picked finding row: reachable admits only proven-reachable findings, unreachable only proven-uncalled findings, unknown everything else. Omitted disables the filter.",
    "enum": ["reachable", "unreachable", "unknown"],
    "type": "string",
}

SUPPLY_CHAIN_INVENTORY_KEV_PROPERTY = {
    "description": "Known-exploited rank filter on the picked finding row, applied before grouping. true narrows the buckets to known-exploited findings, false excludes them; omitted disables the filter. Not supported with the service_id, workload_id, or environment groupings.",
    "type": "boolean",
}

SUPPLY_CHAIN_INVENTORY_REACHABILITY_PROPERTY = {
    "description": "Coarse reachability rank filter on the picked finding row, applied before grouping: reachable admits only proven-reachable findings, unreachable only proven-uncalled findings, unknown everything else. Omitted disables the filter. Not supported with the service_id, workload_id, or environment groupings.",
    "enum": ["reachable", "unreachable", "unknown"],
    "type": "string",
}

SUPPLY_CHAIN_INVENTORY_PRE_106_DESC = (
    "Return a paginated grouped count of reducer-owned vulnerability impact findings along one dimension "
    "(impact_status, priority_bucket, severity, repository_id, ecosystem, service_id, workload_id, environment). "
    "Replaces the page-and-iterate caller pattern for ecosystem-level inventory questions. The service_id, "
    "workload_id, and environment dimensions resolve at read time, count a multi-service finding in every group, "
    "and add per-bucket completeness plus distinct_findings, the distinct finding count over the whole filtered "
    "set (equal to the count tool total_findings; an unscoped call can lag it while the winners read model is "
    "stale, an unscoped call with image_ref reads the per-support read model, and an unscoped call with the "
    "default precise profile reads the winners read model plus a supplement of the best precise copy of each "
    "finding whose canonical copy is not precise; a scoped-token call is served from the per-support read model, "
    "which serves both filters and agrees under a scope-id grant), ordered by max_priority_score, count, then "
    "value; compose them with a filter such as group_by=environment with service_id."
)

SUPPLY_CHAIN_INVENTORY_106_DESC = (
    "Return a paginated grouped count of reducer-owned vulnerability impact findings along one dimension "
    "(impact_status, priority_bucket, severity, repository_id, ecosystem, cve_id, package_id, service_id, "
    "workload_id, environment). Replaces the page-and-iterate caller pattern for ecosystem-level inventory "
    "questions. The service_id, workload_id, and environment dimensions resolve at read time, count a "
    "multi-service finding in every group, and add per-bucket completeness plus distinct_findings, the distinct "
    "finding count over the whole filtered set (equal to the count tool total_findings; an unscoped call can lag "
    "it while the winners read model is stale, an unscoped call with image_ref reads the per-support read model, "
    "and an unscoped call with the default precise profile reads the winners read model plus a supplement of the "
    "best precise copy of each finding whose canonical copy is not precise; a scoped-token call is served from "
    "the per-support read model, which serves both filters and agrees under a scope-id grant), ordered by "
    "max_priority_score, count, then value; compose them with a filter such as group_by=environment with "
    "service_id."
)

SUPPLY_CHAIN_INVENTORY_PRE_106_GROUP_BY_DESC = (
    "Grouping dimension. impact_status (default) groups by reducer status; priority_bucket groups by triage "
    "bucket; severity groups by CVSS severity bucket; repository_id groups by repository; ecosystem groups by "
    "package ecosystem; service_id, workload_id, and environment group by the runtime service, workload, or "
    "deployment environment each finding resolves to. A finding with two services counts in both service "
    "buckets, so bucket counts can sum above distinct_findings. Those three dimensions return per-bucket "
    "completeness (complete, partial, unattributed, read_model_unavailable) and an unattributed bucket (value "
    "empty, unattributed true) for findings with no resolved group; the unattributed bucket is never complete. "
    "They answer 503 when the grouped read model is not available (for example, when "
    "ESHU_SUPPLY_CHAIN_IMPACT_WINNERS_READ is explicitly disabled or before the winners read model is "
    "populated), for an unscoped call with image_ref or profile=precise (the default profile), and for a "
    "scoped-token call while the per-support read model is not ready."
)

SUPPLY_CHAIN_INVENTORY_106_GROUP_BY_DESC = (
    "Grouping dimension. impact_status (default) groups by reducer status; priority_bucket groups by triage "
    "bucket; severity groups by CVSS severity bucket; repository_id groups by repository; ecosystem groups by "
    "package ecosystem; cve_id groups by CVE identifier; package_id groups by affected package identity; "
    "service_id, workload_id, and environment group by the runtime service, workload, or deployment environment "
    "each finding resolves to. A finding with two services counts in both service buckets, so bucket counts can "
    "sum above distinct_findings. Those three dimensions return per-bucket completeness (complete, partial, "
    "unattributed, read_model_unavailable) and an unattributed bucket (value empty, unattributed true) for "
    "findings with no resolved group; the unattributed bucket is never complete. They answer 503 when the "
    "grouped read model is not available (for example, when ESHU_SUPPLY_CHAIN_IMPACT_WINNERS_READ is explicitly "
    "disabled or before the winners read model is populated), for an unscoped call with image_ref or "
    "profile=precise (the default profile), and for a scoped-token call while the per-support read model is not "
    "ready."
)

SUPPLY_CHAIN_INVENTORY_PRE_106_GROUP_BY_ENUM = [
    "impact_status",
    "priority_bucket",
    "severity",
    "repository_id",
    "ecosystem",
    "service_id",
    "workload_id",
    "environment",
]

SUPPLY_CHAIN_INVENTORY_106_GROUP_BY_ENUM = [
    "impact_status",
    "priority_bucket",
    "severity",
    "repository_id",
    "ecosystem",
    "cve_id",
    "package_id",
    "service_id",
    "workload_id",
    "environment",
]

TRACE_REPO_PRE_106_DESC = (
    "Trace live deployed CloudResource, TerraformStateResource, and DNSRecord infrastructure owned by, "
    "provisioned by, built from, or consumed by a repository via "
    "GET /api/v0/repositories/{repo_id}/deployed-infrastructure. Covers IaC ownership (MATCHES_STATE, "
    "TRACKS_STATE, APPLIED_AS, owning_repo_id), runtime container image provenance (BUILT_FROM, RUNS_IMAGE, "
    "AWS_lambda_function_uses_image, USES), workload instance usage (DEFINES, INSTANCE_OF, USES), and DNS hops "
    "(ROUTES_TO, IN_ZONE, owning_repo_id). Supports provider, account_id, region, resource_type, environment, "
    "include_dns (default true), limit (1..200, default 50), and keyset cursor pagination."
)

TRACE_REPO_106_DESC = (
    "Trace live deployed CloudResource, TerraformStateResource, and DNSRecord infrastructure owned by, "
    "provisioned by, built from, or consumed by a repository via "
    "GET /api/v0/repositories/{repo_id}/deployed-infrastructure. Covers IaC ownership (MATCHES_STATE, "
    "TRACKS_STATE, APPLIED_AS, owning_repo_id), runtime container image provenance (BUILT_FROM, RUNS_IMAGE, "
    "AWS_lambda_function_uses_image, USES), workload instance usage (DEFINES, INSTANCE_OF, USES), and DNS hops "
    "(ROUTES_TO, IN_ZONE, owning_repo_id). Supports provider, account_id, region, resource_type, environment, "
    "include_dns (default true), include_security_findings (default false), limit (1..200, default 50), and "
    "keyset cursor pagination."
)

TRACE_REPO_INCLUDE_SECURITY_FINDINGS_PROPERTY = {
    "default": False,
    "description": "When true, attaches active CloudSecurityFinding and ToxicCombinationFinding summaries to each CloudResource on the returned page. Defaults to false (zero extra queries).",
    "type": "boolean",
}

COUNT_CLOUD_RESOURCES_PRE_106_DESC = (
    "Return grouped counts of cloud provider resources via GET /api/v0/cloud/resources/summary without paging "
    "individual rows. Supports group_by in {resource_type (default), account_id, region, management_origin} and "
    "optional filters provider, resource_type, region, account_id, service_kind, state, management_origin, "
    "owning_repo_id, and q."
)

COUNT_CLOUD_RESOURCES_106_DESC = (
    "Return grouped counts of cloud provider resources via GET /api/v0/cloud/resources/summary without paging "
    "individual rows. Supports group_by in {resource_type (default), provider, account_id, region, "
    "management_origin} and optional filters provider, resource_type, region, account_id, service_kind, state, "
    "management_origin, owning_repo_id, and q."
)

COUNT_CLOUD_RESOURCES_PRE_106_GROUP_BY_DESC = (
    "Grouping dimension: resource_type (default), account_id, region, or management_origin."
)

COUNT_CLOUD_RESOURCES_106_GROUP_BY_DESC = (
    "Grouping dimension: resource_type (default), provider, account_id, region, or management_origin."
)

COUNT_CLOUD_RESOURCES_PRE_106_GROUP_BY_ENUM = [
    "resource_type",
    "account_id",
    "region",
    "management_origin",
]

COUNT_CLOUD_RESOURCES_106_GROUP_BY_ENUM = [
    "resource_type",
    "provider",
    "account_id",
    "region",
    "management_origin",
]


def _count_security_findings_definition():
    props = {
        "account_id": {
            "description": "Optional cloud account ID filter.",
            "type": "string",
        },
        "category": {
            "description": "Optional finding category filter (threat, posture, vulnerability, health).",
            "type": "string",
        },
        "group_by": {
            "default": "account_id",
            "description": "Grouping dimension for aggregated cloud security finding counts.",
            "enum": [
                "account_id",
                "source_service",
                "severity",
                "finding_type",
                "resource_type",
                "category",
            ],
            "type": "string",
        },
        "region": {
            "description": "Optional cloud region filter (e.g. us-east-1).",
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
    }
    for key, spec in SECURITY_FINDINGS_BOOL_PROPERTIES.items():
        props[key] = copy.deepcopy(spec)
    return {
        "description": (
            "Summarize materialized cloud security findings grouped by account_id (default), "
            "source_service, severity, finding_type, resource_type, or category via "
            "GET /api/v0/security/findings/summary without paging individual rows. Supports full "
            "filter parity with list_security_findings (account_id, region, source_service, "
            "category, severity, status, exploit_available, fix_available, deduped_only) and "
            "returns per-group severity breakdowns plus exploit_available, fix_available, and "
            "cross_tool_deduped totals with honest truth.omissions."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": props,
            "required": [],
            "type": "object",
        },
        "name": COUNT_SECURITY_FINDINGS_TOOL,
    }


def _correlate_cve_definition():
    return {
        "description": (
            "Correlate a single CVE end-to-end across NVD/OSV/GHSA/KEV/EPSS advisory metadata, "
            "supply-chain code impact with hydrated repository names, provider security alerts, "
            "container images and SBOM/attestation attachments, active cloud security findings "
            "(including Inspector2 findings), and overlapping toxic combination hosts via "
            "GET /api/v0/security/cve/{cve_id}/correlation. Surfaces absent cross-domain links "
            "explicitly in missing_bridges and truth.omissions without fabricating bridges."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "cve_id": {
                    "description": "CVE identifier to correlate (for example CVE-2024-3094; case-insensitive, normalized uppercase).",
                    "pattern": "^[Cc][Vv][Ee]-[0-9]{4}-[0-9]{4,}$",
                    "type": "string",
                },
            },
            "required": ["cve_id"],
            "type": "object",
        },
        "name": CORRELATE_CVE_TOOL,
    }


def _devsecops_posture_definition():
    return {
        "description": (
            "Summarize composite executive DevSecOps security posture across code supply-chain "
            "impact, cloud security findings, toxic combination hosts, hardcoded secret "
            "candidates, aggregate collector fleet readiness, and honest cross-domain correlation "
            "coverage percentages via GET /api/v0/security/posture. Optionally filter by "
            "account_id or environment."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Optional cloud account ID filter narrowing cloud_findings and toxic_hosts.",
                    "type": "string",
                },
                "environment": {
                    "description": "Optional deployment environment filter.",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": DEVSECOPS_POSTURE_TOOL,
    }


def _rank_remediation_definition():
    return {
        "description": (
            "Deterministically rank top concrete DevSecOps remediation actions across code and "
            "cloud via GET /api/v0/security/remediation/top-actions by combined risk and "
            "blast-radius reduction across supply-chain dependency upgrades, toxic host posture "
            "controls, cloud posture findings, and hardcoded secret remediation. Returns "
            "transparent additive score_breakdown and bounded evidence_handles."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Optional cloud account ID filter.",
                    "type": "string",
                },
                "environment": {
                    "description": "Optional deployment environment filter.",
                    "type": "string",
                },
                "limit": {
                    "default": 10,
                    "description": "Maximum ranked remediation actions to return (1..50, default 10).",
                    "maximum": 50,
                    "minimum": 1,
                    "type": "integer",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": RANK_REMEDIATION_TOOL,
    }


NEW_DEFINITIONS = {
    COUNT_SECURITY_FINDINGS_TOOL: _count_security_findings_definition(),
    CORRELATE_CVE_TOOL: _correlate_cve_definition(),
    DEVSECOPS_POSTURE_TOOL: _devsecops_posture_definition(),
    RANK_REMEDIATION_TOOL: _rank_remediation_definition(),
}

NEW_EXAMPLES = {
    COUNT_SECURITY_FINDINGS_TOOL: {"group_by": "severity"},
    CORRELATE_CVE_TOOL: {"cve_id": "CVE-2024-3094"},
    DEVSECOPS_POSTURE_TOOL: {},
    RANK_REMEDIATION_TOOL: {"limit": 10},
}

NEW_ROUTER_CATALOG = {
    COUNT_SECURITY_FINDINGS_TOOL: {
        "canonical": True,
        "cost": "low",
        "intents": [
            "count cloud security findings by severity or account",
            "summarize guardduty securityhub inspector2 findings",
            "cloud security findings summary breakdown",
            "how many active cloud security findings exist",
        ],
    },
    CORRELATE_CVE_TOOL: {
        "canonical": True,
        "cost": "moderate",
        "intents": [
            "correlate cve end to end across code and cloud",
            "trace cve from advisory to containers and cloud findings",
            "full cve blast radius across repos alerts sboms and hosts",
            "end to end cve correlation bundle",
        ],
    },
    DEVSECOPS_POSTURE_TOOL: {
        "canonical": True,
        "cost": "moderate",
        "intents": [
            "devsecops security posture overview",
            "executive security posture scorecard across code and cloud",
            "overall security posture secrets toxic hosts and collectors",
            "correlation coverage scorecard and security summary",
        ],
    },
    RANK_REMEDIATION_TOOL: {
        "canonical": True,
        "cost": "moderate",
        "intents": [
            "rank top security remediation actions",
            "what should we fix first across code and cloud",
            "prioritized remediation plan by blast radius reduction",
            "highest impact dependency upgrade and cloud posture fixes",
        ],
    },
}

SWEEP_ROWS = {
    COUNT_SECURITY_FINDINGS_TOOL: {
        "arguments": {"group_by": "severity"},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/findings/summary",
        "query": {"group_by": "severity"},
    },
    CORRELATE_CVE_TOOL: {
        "arguments": {"cve_id": "CVE-2024-3094"},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/cve/CVE-2024-3094/correlation",
    },
    DEVSECOPS_POSTURE_TOOL: {
        "arguments": {},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/posture",
        "query": {},
    },
    RANK_REMEDIATION_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/remediation/top-actions",
        "query": {"limit": "5"},
    },
}


def _apply_existing_filter_upgrades(by_name):
    applied = []

    findings = by_name.get("list_security_findings")
    if findings is not None:
        if findings.get("description") == LIST_SECURITY_FINDINGS_PRE_106_DESC:
            findings["description"] = LIST_SECURITY_FINDINGS_106_DESC
            applied.append(("list_security_findings", "description", "106_filters"))
        props = findings.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in SECURITY_FINDINGS_BOOL_PROPERTIES.items():
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append(("list_security_findings", "property", key))

    sc_list = by_name.get("list_supply_chain_impact_findings")
    if sc_list is not None:
        props = sc_list.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in (
            ("kev", SUPPLY_CHAIN_LIST_KEV_PROPERTY),
            ("reachability", SUPPLY_CHAIN_LIST_REACHABILITY_PROPERTY),
            ("detail", SUPPLY_CHAIN_LIST_DETAIL_PROPERTY),
        ):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append(("list_supply_chain_impact_findings", "property", key))

    sc_count = by_name.get("count_supply_chain_impact_findings")
    if sc_count is not None:
        props = sc_count.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in (
            ("kev", SUPPLY_CHAIN_COUNT_KEV_PROPERTY),
            ("reachability", SUPPLY_CHAIN_COUNT_REACHABILITY_PROPERTY),
        ):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append(("count_supply_chain_impact_findings", "property", key))

    sc_inv = by_name.get("get_supply_chain_impact_inventory")
    if sc_inv is not None:
        if sc_inv.get("description") == SUPPLY_CHAIN_INVENTORY_PRE_106_DESC:
            sc_inv["description"] = SUPPLY_CHAIN_INVENTORY_106_DESC
            applied.append(("get_supply_chain_impact_inventory", "description", "cve_package_group_by"))
        props = sc_inv.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in (
            ("kev", SUPPLY_CHAIN_INVENTORY_KEV_PROPERTY),
            ("reachability", SUPPLY_CHAIN_INVENTORY_REACHABILITY_PROPERTY),
        ):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append(("get_supply_chain_impact_inventory", "property", key))
        group_by = props.get("group_by")
        if isinstance(group_by, dict):
            if group_by.get("enum") == SUPPLY_CHAIN_INVENTORY_PRE_106_GROUP_BY_ENUM:
                group_by["enum"] = list(SUPPLY_CHAIN_INVENTORY_106_GROUP_BY_ENUM)
                applied.append(("get_supply_chain_impact_inventory", "enum", "cve_id,package_id"))
            if group_by.get("description") == SUPPLY_CHAIN_INVENTORY_PRE_106_GROUP_BY_DESC:
                group_by["description"] = SUPPLY_CHAIN_INVENTORY_106_GROUP_BY_DESC
                applied.append(("get_supply_chain_impact_inventory", "field", "group_by"))

    trace_repo = by_name.get("trace_repo_to_infrastructure")
    if trace_repo is not None:
        if trace_repo.get("description") == TRACE_REPO_PRE_106_DESC:
            trace_repo["description"] = TRACE_REPO_106_DESC
            applied.append(("trace_repo_to_infrastructure", "description", "include_security_findings"))
        props = trace_repo.setdefault("inputSchema", {}).setdefault("properties", {})
        if "include_security_findings" not in props:
            props["include_security_findings"] = copy.deepcopy(
                TRACE_REPO_INCLUDE_SECURITY_FINDINGS_PROPERTY
            )
            applied.append(("trace_repo_to_infrastructure", "property", "include_security_findings"))

    count_cloud = by_name.get("count_cloud_resources")
    if count_cloud is not None:
        if count_cloud.get("description") == COUNT_CLOUD_RESOURCES_PRE_106_DESC:
            count_cloud["description"] = COUNT_CLOUD_RESOURCES_106_DESC
            applied.append(("count_cloud_resources", "description", "provider_group_by"))
        props = count_cloud.setdefault("inputSchema", {}).setdefault("properties", {})
        group_by = props.get("group_by")
        if isinstance(group_by, dict):
            if group_by.get("enum") == COUNT_CLOUD_RESOURCES_PRE_106_GROUP_BY_ENUM:
                group_by["enum"] = list(COUNT_CLOUD_RESOURCES_106_GROUP_BY_ENUM)
                applied.append(("count_cloud_resources", "enum", "provider"))
            if group_by.get("description") == COUNT_CLOUD_RESOURCES_PRE_106_GROUP_BY_DESC:
                group_by["description"] = COUNT_CLOUD_RESOURCES_106_GROUP_BY_DESC
                applied.append(("count_cloud_resources", "field", "group_by"))

    return applied


def apply_contract_parity_106(definitions):
    """Apply eshu-mcp#106 four new DevSecOps tools and six existing filter/grouping upgrades."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }

    applied.extend(_apply_existing_filter_upgrades(by_name))

    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})
    for name in NEW_TOOL_NAMES:
        if name in by_name:
            continue
        registry_tools.append(copy.deepcopy(NEW_DEFINITIONS[name]))
        applied.append((name, "registry_tool", "appended"))
        if name not in examples:
            examples[name] = copy.deepcopy(NEW_EXAMPLES[name])
            applied.append((name, "example", "added"))
        if name not in router_catalog:
            router_catalog[name] = copy.deepcopy(NEW_ROUTER_CATALOG[name])
            applied.append((name, "router_catalog", "added"))

    return applied


def apply_sweep_parity_106(resolutions):
    """Add default sweep rows for the four #106 DevSecOps tools when absent."""
    applied = []
    for name in NEW_TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
