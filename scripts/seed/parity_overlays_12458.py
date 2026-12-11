# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12458 (Wave 3 security posture, remediation progress, Trusted Advisor, and SSM EOL).

Mirrors upstream MCP changes from eshu-hq/eshu#12453 / Wave 3 eshu-hq/eshu#12458:

1. Upgrades `list_ssm_host_inventory` (`GET /api/v0/cloud/ssm-host-inventory`)
   description and inputSchema verbatim from
   `go/internal/mcp/cloud/ssm_host_inventory_tools.go` to add `platform_name`,
   `platform_version`, and `eol_only` filters plus OS EOL classification text.
2. Appends the seven Wave 3 tools verbatim from
   `go/internal/mcp/security/{compute_posture_tools.go,remediation_progress_tools.go,trusted_advisor_tools.go}`
   and `go/internal/mcp/cloud/ssm_host_inventory_tools.go`:
   - `count_compute_posture`             -> `GET /api/v0/security/compute-posture/summary`
   - `list_compute_posture`              -> `GET /api/v0/security/compute-posture`
   - `get_security_remediation_progress` -> `GET /api/v0/security/remediation/progress`
   - `count_trusted_advisor_checks`      -> `GET /api/v0/security/trusted-advisor/checks/summary`
   - `list_trusted_advisor_checks`       -> `GET /api/v0/security/trusted-advisor/checks`
   - `list_trusted_advisor_resources`    -> `GET /api/v0/security/trusted-advisor/resources`
   - `count_ssm_host_inventory`          -> `GET /api/v0/cloud/ssm-host-inventory/summary`
   with curated empty examples, upstream `router_catalog` rows verbatim from
   `go/internal/ask/catalog/annotations_intents_iac_drift.go` and
   `annotations_tools.go`, and default GET sweep rows verbatim from
   `go/internal/mcp/testdata/catalog_sweep_args.json`.

Every mutation is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

SSM_LIST_TOOL = "list_ssm_host_inventory"

COUNT_COMPUTE_POSTURE_TOOL = "count_compute_posture"
LIST_COMPUTE_POSTURE_TOOL = "list_compute_posture"
GET_REMEDIATION_PROGRESS_TOOL = "get_security_remediation_progress"
COUNT_TA_CHECKS_TOOL = "count_trusted_advisor_checks"
LIST_TA_CHECKS_TOOL = "list_trusted_advisor_checks"
LIST_TA_RESOURCES_TOOL = "list_trusted_advisor_resources"
COUNT_SSM_TOOL = "count_ssm_host_inventory"

NEW_TOOL_NAMES = (
    COUNT_COMPUTE_POSTURE_TOOL,
    LIST_COMPUTE_POSTURE_TOOL,
    GET_REMEDIATION_PROGRESS_TOOL,
    COUNT_TA_CHECKS_TOOL,
    LIST_TA_CHECKS_TOOL,
    LIST_TA_RESOURCES_TOOL,
    COUNT_SSM_TOOL,
)

PRE_12458_SSM_DESC = (
    "List admitted SSM host inventory observations with capture status by bounded "
    "instance, account, region, and status filters. Returns committed allowlisted "
    "application rows and platform observations per EC2 managed host with a "
    "read-time status overlay (successful, partial, stale, unknown). Statuses "
    "partial/stale/unknown preserve the prior generation's rows; the response "
    "never synthesizes vulnerability or supply-chain findings. Unsupported on "
    "lightweight local and authoritative runtimes (graph-backed reads)."
)

POST_12458_SSM_DESC = (
    "List admitted SSM host inventory observations with capture status and OS EOL "
    "classification by bounded instance, account, region, status, platform_name, "
    "platform_version, and eol_only filters. Returns committed allowlisted "
    "application rows and platform observations per EC2 managed host with a "
    "read-time status overlay (successful, partial, stale, unknown) and OS EOL "
    "status. Statuses partial/stale/unknown preserve the prior generation's rows; "
    "the response never synthesizes vulnerability or supply-chain findings. "
    "Unsupported on lightweight local and authoritative runtimes (graph-backed reads)."
)

PRE_12458_SSM_SCHEMA = {
    "properties": {
        "account_id": {
            "description": "Exact AWS account id filter.",
            "type": "string",
        },
        "cursor": {
            "description": "Continuation cursor: non-negative integer host offset from the previous page's next_cursor",
            "type": "string",
        },
        "instance_id": {
            "description": "Exact EC2 managed node instance id filter.",
            "type": "string",
        },
        "limit": {
            "default": 10,
            "maximum": 100,
            "minimum": 1,
            "type": "integer",
        },
        "region": {
            "description": "Exact AWS region filter.",
            "type": "string",
        },
        "status": {
            "description": "Read-time capture status filter: successful, partial, stale, or unknown. Applies after host paging, so a filtered page may be short.",
            "enum": ["successful", "partial", "stale", "unknown"],
            "type": "string",
        },
    },
    "required": [],
    "type": "object",
}

POST_12458_SSM_SCHEMA = {
    "properties": {
        "account_id": {
            "description": "Exact AWS account id filter.",
            "type": "string",
        },
        "cursor": {
            "description": "Continuation cursor: non-negative integer host offset from the previous page's next_cursor",
            "type": "string",
        },
        "eol_only": {
            "description": "When true, return only hosts classified end-of-life. Evaluated before host paging over the bounded host scan window.",
            "type": "boolean",
        },
        "instance_id": {
            "description": "Exact EC2 managed node instance id filter.",
            "type": "string",
        },
        "limit": {
            "default": 10,
            "maximum": 100,
            "minimum": 1,
            "type": "integer",
        },
        "platform_name": {
            "description": "Optional case-insensitive OS platform name filter (for example, Ubuntu, Amazon Linux, CentOS). Evaluated before host paging over the bounded host scan window.",
            "type": "string",
        },
        "platform_version": {
            "description": "Optional OS platform version exact or prefix filter (for example, 20.04, 2023, 7). Evaluated before host paging over the bounded host scan window.",
            "type": "string",
        },
        "region": {
            "description": "Exact AWS region filter.",
            "type": "string",
        },
        "status": {
            "description": "Read-time capture status filter: successful, partial, stale, or unknown. Applies after host paging, so a filtered page may be short.",
            "enum": ["successful", "partial", "stale", "unknown"],
            "type": "string",
        },
    },
    "required": [],
    "type": "object",
}


def _compute_posture_shared_props():
    return {
        "account_id": {
            "description": "Optional cloud account ID filter.",
            "type": "string",
        },
        "env": {
            "description": "Optional account environment classification filter (PROD, NON-PROD, UNKNOWN).",
            "enum": ["PROD", "NON-PROD", "UNKNOWN"],
            "type": "string",
        },
        "eol_only": {
            "description": "When true, restrict to end-of-life OS resources.",
            "type": "boolean",
        },
        "exposure_tier": {
            "description": "Optional internet exposure tier filter.",
            "type": "string",
        },
        "fix_available": {
            "description": "When set, filter by whether resources have available patches/fixes.",
            "type": "boolean",
        },
        "has_public_exploit": {
            "description": "When set, filter by whether resources have findings with public exploits.",
            "type": "boolean",
        },
        "image_digest": {
            "description": "Optional OCI image sha256 digest filter.",
            "type": "string",
        },
        "platform": {
            "description": "Optional OS platform filter.",
            "type": "string",
        },
        "region": {
            "description": "Optional cloud region filter.",
            "type": "string",
        },
        "resource_type": {
            "description": "Optional compute resource type filter (for example, AWS_EC2_INSTANCE, AWS_ECR_CONTAINER_IMAGE).",
            "type": "string",
        },
        "scan_status": {
            "description": "Optional scanner coverage status filter.",
            "enum": ["ACTIVE", "INACTIVE", "UNSUPPORTED", "SUSPENDED", "TRUNCATED", "UNKNOWN"],
            "type": "string",
        },
    }


def _compute_posture_summary_props():
    props = _compute_posture_shared_props()
    props["group_by"] = {
        "description": "Optional rollup grouping dimension (platform, account_id, env, resource_type, exposure_tier, eol_status).",
        "enum": ["platform", "account_id", "env", "resource_type", "exposure_tier", "eol_status"],
        "type": "string",
    }
    props["limit"] = {
        "default": 50,
        "description": "Maximum grouped buckets returned (1..200, default 50).",
        "maximum": 200,
        "minimum": 1,
        "type": "integer",
    }
    return props


def _compute_posture_list_props():
    props = _compute_posture_shared_props()
    props["limit"] = {
        "default": 25,
        "description": "Maximum compute posture rows returned per page (1..100, default 25).",
        "maximum": 100,
        "minimum": 1,
        "type": "integer",
    }
    props["offset"] = {
        "default": 0,
        "description": "Zero-based pagination offset.",
        "minimum": 0,
        "type": "integer",
    }
    return props


def _ta_check_shared_props():
    return {
        "account_id": {
            "description": "Optional AWS account ID filter.",
            "type": "string",
        },
        "aws_service": {
            "description": "Optional AWS service filter.",
            "type": "string",
        },
        "category": {
            "description": "Optional Trusted Advisor category filter.",
            "type": "string",
        },
        "check_id": {
            "description": "Optional Trusted Advisor check ID filter.",
            "type": "string",
        },
        "source": {
            "description": "Optional recommendation source filter.",
            "enum": [
                "ta_check",
                "security_hub",
                "rds",
                "well_architected",
                "compute_optimizer",
                "cost_optimization_hub",
                "other",
            ],
            "type": "string",
        },
        "status": {
            "description": "Optional check status filter (ERROR, WARNING, OK).",
            "enum": ["ERROR", "WARNING", "OK"],
            "type": "string",
        },
    }


def _ta_summary_props():
    props = _ta_check_shared_props()
    props["group_by"] = {
        "description": "Optional grouping dimension (status, source, account_id, aws_service, category).",
        "enum": ["status", "source", "account_id", "aws_service", "category"],
        "type": "string",
    }
    props["limit"] = {
        "default": 50,
        "description": "Maximum grouped buckets returned (1..200, default 50).",
        "maximum": 200,
        "minimum": 1,
        "type": "integer",
    }
    return props


def _ta_list_checks_props():
    props = _ta_check_shared_props()
    props["limit"] = {
        "default": 25,
        "description": "Maximum checks returned per page (1..100, default 25).",
        "maximum": 100,
        "minimum": 1,
        "type": "integer",
    }
    props["offset"] = {
        "default": 0,
        "description": "Zero-based pagination offset.",
        "minimum": 0,
        "type": "integer",
    }
    return props


DEFINITIONS = {
    COUNT_COMPUTE_POSTURE_TOOL: {
        "description": (
            "Summarize fleet compute vulnerability posture, OS EOL counts, and patchability breakdowns "
            "via GET /api/v0/security/compute-posture/summary. "
            "Supports account_id, env, region, resource_type, platform, eol_only, exposure_tier, "
            "has_public_exploit, fix_available, image_digest, scan_status, and group_by "
            "(platform|account_id|env|resource_type|exposure_tier|eol_status). "
            "Prefer this rollup before paging list_compute_posture."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": _compute_posture_summary_props(),
            "required": [],
            "type": "object",
        },
        "name": COUNT_COMPUTE_POSTURE_TOOL,
    },
    LIST_COMPUTE_POSTURE_TOOL: {
        "description": (
            "List bounded per-resource fleet compute vulnerability posture rows via "
            "GET /api/v0/security/compute-posture. "
            "Supports account_id, env, region, resource_type, platform, eol_only, exposure_tier, "
            "has_public_exploit, fix_available, image_digest, scan_status, limit (1..100, default 25), "
            "and offset pagination, enriched with account environment/alias and optional ECR runtime exposure."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": _compute_posture_list_props(),
            "required": [],
            "type": "object",
        },
        "name": LIST_COMPUTE_POSTURE_TOOL,
    },
    GET_REMEDIATION_PROGRESS_TOOL: {
        "description": (
            "Evaluate scan-lapse-safe longitudinal vulnerability remediation progress and automated "
            "Jira ticket verification verdicts via GET /api/v0/security/remediation/progress. "
            "Classifies baseline-vs-current deltas into four mutually exclusive buckets "
            "(patched_on_active_resource, closed_resource_replaced_or_retired, "
            "closed_scan_stopped_unverified, newly_introduced) and surfaces scan_lapse_warnings, "
            "ticket_verdicts, unticketed_exposures, and truth.omissions."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Optional cloud account ID filter.",
                    "type": "string",
                },
                "baseline_date": {
                    "description": "Optional explicit baseline snapshot date (YYYY-MM-DD).",
                    "type": "string",
                },
                "baseline_window_days": {
                    "description": "Optional lookback window in days when baseline_date is omitted (1..365, default 30).",
                    "maximum": 365,
                    "minimum": 1,
                    "type": "integer",
                },
                "current_date": {
                    "description": "Optional comparison snapshot date (YYYY-MM-DD); defaults to live current state.",
                    "type": "string",
                },
                "cve_id": {
                    "description": "Optional CVE identifier filter.",
                    "type": "string",
                },
                "max_deltas": {
                    "default": 100,
                    "description": "Maximum finding delta rows returned (1..500, default 100).",
                    "maximum": 500,
                    "minimum": 1,
                    "type": "integer",
                },
                "max_tickets": {
                    "default": 100,
                    "description": "Maximum ticket verification verdicts and unticketed exposures returned (1..500, default 100).",
                    "maximum": 500,
                    "minimum": 1,
                    "type": "integer",
                },
                "project_key": {
                    "description": "Optional Jira project key filter.",
                    "type": "string",
                },
                "region": {
                    "description": "Optional cloud region filter.",
                    "type": "string",
                },
                "resource_type": {
                    "description": "Optional compute resource type filter.",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": GET_REMEDIATION_PROGRESS_TOOL,
    },
    COUNT_TA_CHECKS_TOOL: {
        "description": (
            "Summarize AWS Trusted Advisor checks and affected resource totals via "
            "GET /api/v0/security/trusted-advisor/checks/summary. "
            "Supports account_id, check_id, status, source, aws_service, category, and group_by "
            "(status|source|account_id|aws_service|category). "
            "Prefer this rollup before paging list_trusted_advisor_checks or list_trusted_advisor_resources."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": _ta_summary_props(),
            "required": [],
            "type": "object",
        },
        "name": COUNT_TA_CHECKS_TOOL,
    },
    LIST_TA_CHECKS_TOOL: {
        "description": (
            "List bounded AWS Trusted Advisor checks via GET /api/v0/security/trusted-advisor/checks "
            "in deterministic order. "
            "Supports account_id, check_id, status, source, aws_service, category, "
            "limit (1..100, default 25), and offset pagination."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": _ta_list_checks_props(),
            "required": [],
            "type": "object",
        },
        "name": LIST_TA_CHECKS_TOOL,
    },
    LIST_TA_RESOURCES_TOOL: {
        "description": (
            "List bounded AWS Trusted Advisor flagged resources via "
            "GET /api/v0/security/trusted-advisor/resources in deterministic order. "
            "Supports account_id, check_id, status, target_resource_id, resource_arn, "
            "include_excluded (default false), limit (1..100, default 25), and offset pagination."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Optional AWS account ID filter.",
                    "type": "string",
                },
                "check_id": {
                    "description": "Optional Trusted Advisor check ID filter.",
                    "type": "string",
                },
                "include_excluded": {
                    "default": False,
                    "description": "When true, include resources marked excluded in Trusted Advisor.",
                    "type": "boolean",
                },
                "limit": {
                    "default": 25,
                    "description": "Maximum resources returned per page (1..100, default 25).",
                    "maximum": 100,
                    "minimum": 1,
                    "type": "integer",
                },
                "offset": {
                    "default": 0,
                    "description": "Zero-based pagination offset.",
                    "minimum": 0,
                    "type": "integer",
                },
                "resource_arn": {
                    "description": "Optional target AWS resource ARN filter.",
                    "type": "string",
                },
                "status": {
                    "description": "Optional flagged resource status filter (ERROR, WARNING, OK).",
                    "enum": ["ERROR", "WARNING", "OK"],
                    "type": "string",
                },
                "target_resource_id": {
                    "description": "Optional target AWS resource ID filter.",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": LIST_TA_RESOURCES_TOOL,
    },
    COUNT_SSM_TOOL: {
        "description": (
            "Summarize SSM managed host OS and EOL counts with optional group_by "
            "(platform_name|platform_version|account_id|region|status|eol_status) via "
            "GET /api/v0/cloud/ssm-host-inventory/summary. Supports instance_id, account_id, "
            "region, status, platform_name, platform_version, and eol_only filters. "
            "Prefer this rollup before paging list_ssm_host_inventory. "
            "Unsupported on lightweight local and authoritative runtimes."
        ),
        "inputSchema": {
            "properties": {
                "account_id": {
                    "description": "Exact AWS account id filter.",
                    "type": "string",
                },
                "eol_only": {
                    "description": "When true, restrict counts to end-of-life OS hosts.",
                    "type": "boolean",
                },
                "group_by": {
                    "description": "Optional rollup grouping dimension.",
                    "enum": [
                        "platform_name",
                        "platform_version",
                        "account_id",
                        "region",
                        "status",
                        "eol_status",
                    ],
                    "type": "string",
                },
                "instance_id": {
                    "description": "Exact EC2 managed node instance id filter.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum grouped buckets returned (1..200, default 50).",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "platform_name": {
                    "description": "Optional case-insensitive OS platform name filter.",
                    "type": "string",
                },
                "platform_version": {
                    "description": "Optional OS platform version exact or prefix filter.",
                    "type": "string",
                },
                "region": {
                    "description": "Exact AWS region filter.",
                    "type": "string",
                },
                "status": {
                    "description": "Read-time capture status filter.",
                    "enum": ["successful", "partial", "stale", "unknown"],
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": COUNT_SSM_TOOL,
    },
}

ROUTER_CATALOG = {
    COUNT_COMPUTE_POSTURE_TOOL: {
        "canonical": True,
        "cost": "low",
        "intents": [
            "count compute posture",
            "fleet os eol counts",
            "how many instances run end of life os",
            "patchability breakdown fix available",
            "compute vulnerability posture rollup",
        ],
    },
    LIST_COMPUTE_POSTURE_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list compute posture",
            "per resource ec2 ecr vulnerability posture",
            "compute resources with public exploit and fix available",
            "end of life ec2 hosts",
        ],
    },
    GET_REMEDIATION_PROGRESS_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "security remediation progress",
            "longitudinal vulnerability diff baseline vs current",
            "jira remediation ticket verification verdicts",
            "scan lapse unverified closures",
            "unticketed critical exposures",
        ],
    },
    COUNT_TA_CHECKS_TOOL: {
        "canonical": True,
        "cost": "low",
        "intents": [
            "count trusted advisor checks",
            "aws trusted advisor summary by status service account",
            "how many trusted advisor error warning checks",
        ],
    },
    LIST_TA_CHECKS_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list trusted advisor checks",
            "aws trusted advisor recommendations",
            "trusted advisor security checks",
        ],
    },
    LIST_TA_RESOURCES_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list trusted advisor flagged resources",
            "resources flagged by trusted advisor check",
            "trusted advisor affected resources",
        ],
    },
    COUNT_SSM_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "count ssm host inventory",
            "ssm managed host os and eol counts",
            "count ssm hosts running eol os",
            "ssm host inventory summary by platform",
        ],
    },
}

SWEEP_ROWS = {
    COUNT_COMPUTE_POSTURE_TOOL: {
        "arguments": {"group_by": "platform", "limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/compute-posture/summary",
        "query": {"group_by": "platform", "limit": "5"},
    },
    LIST_COMPUTE_POSTURE_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/compute-posture",
        "query": {"limit": "5"},
    },
    GET_REMEDIATION_PROGRESS_TOOL: {
        "arguments": {"max_deltas": 5, "max_tickets": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/remediation/progress",
        "query": {"max_deltas": "5", "max_tickets": "5"},
    },
    COUNT_TA_CHECKS_TOOL: {
        "arguments": {"group_by": "status", "limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/trusted-advisor/checks/summary",
        "query": {"group_by": "status", "limit": "5"},
    },
    LIST_TA_CHECKS_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/trusted-advisor/checks",
        "query": {"limit": "5"},
    },
    LIST_TA_RESOURCES_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/trusted-advisor/resources",
        "query": {"limit": "5"},
    },
    COUNT_SSM_TOOL: {
        "arguments": {"group_by": "platform_name", "limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/cloud/ssm-host-inventory/summary",
        "query": {"group_by": "platform_name", "limit": "5"},
    },
}


def apply_contract_parity_12458(definitions):
    """Apply #12458 SSM EOL upgrade and append the seven Wave 3 security/SSM tools."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    ssm_tool = by_name.get(SSM_LIST_TOOL)
    if ssm_tool is not None:
        if ssm_tool.get("description") == PRE_12458_SSM_DESC:
            ssm_tool["description"] = POST_12458_SSM_DESC
            applied.append((SSM_LIST_TOOL, "description", "12458_ssm_eol_filters"))
        if ssm_tool.get("inputSchema") == PRE_12458_SSM_SCHEMA:
            ssm_tool["inputSchema"] = copy.deepcopy(POST_12458_SSM_SCHEMA)
            applied.append((SSM_LIST_TOOL, "inputSchema", "12458_ssm_eol_filters"))

    for name in NEW_TOOL_NAMES:
        if name in by_name:
            continue
        registry_tools.append(copy.deepcopy(DEFINITIONS[name]))
        applied.append((name, "registry_tool", "appended"))
        if name not in examples:
            examples[name] = {}
            applied.append((name, "example", "added"))
        if name not in router_catalog:
            router_catalog[name] = copy.deepcopy(ROUTER_CATALOG[name])
            applied.append((name, "router_catalog", "added"))

    return applied


def apply_sweep_parity_12458(resolutions):
    """Add the #12458 default sweep rows when absent."""
    applied = []
    for name in NEW_TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
