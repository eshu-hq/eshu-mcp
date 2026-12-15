# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#136 (Wave 3 of eshu#12859).

Syncs core Wave 2 security triage APIs into the served MCP contract:

- `list_security_findings` (`GET /api/v0/security/findings`): exposes `until`,
  `first_seen_since`, `first_seen_until`, `remote_ip`, `principal_arn`,
  `access_key_id`, `role_session_name`, `include_samples` (default `false`),
  `paged`, and `view` (`compact|full`, default `full`), documents
  `actor_summary`, `is_sample`, `paged`, `incident_count`, and
  `linked_incidents`, and expands `router_catalog` intents for actor/IP/access
  key/PagerDuty triage.
- `count_security_findings` (`GET /api/v0/security/findings/summary`): exposes
  `until`, `first_seen_since`, `first_seen_until`, `remote_ip`, `principal_arn`,
  `access_key_id`, `role_session_name`, `include_samples` (default `false`),
  and `sort` (`count_desc|critical_desc|key_asc`, default `count_desc`).
- `get_incident_context` (`GET /api/v0/incidents/{id}/context`): documents
  `linked_security_findings` (`:CloudSecurityFinding` triggers via
  `TRIGGERED_BY_FINDING`) and expands `router_catalog` intents for
  finding-to-incident triage.
- Appends two read-only closed-world tools (223 -> 225):
  - `get_security_findings_coverage` -> `GET /api/v0/security/findings/coverage`
  - `get_security_cloudtrail_activity` -> `GET /api/v0/security/cloudtrail/activity`

Every mutation is conditional on its exact pre-overlay state (or absence), so
re-running over already-updated or future upstream seed facts is a no-op.
"""

import copy

from parity_overlays_135 import (
    COUNT_SECURITY_FINDINGS_TOOL,
    LIST_SECURITY_FINDINGS_TOOL,
    POST_135_COUNT_SECURITY_DESC,
    POST_135_LIST_SECURITY_DESC,
    UNIVERSAL_FIELDS_PROPERTY,
)

GET_INCIDENT_CONTEXT_TOOL = "get_incident_context"
FINDINGS_COVERAGE_TOOL = "get_security_findings_coverage"
CLOUDTRAIL_ACTIVITY_TOOL = "get_security_cloudtrail_activity"

TOOL_NAMES = (
    FINDINGS_COVERAGE_TOOL,
    CLOUDTRAIL_ACTIVITY_TOOL,
)

SHARED_SECURITY_NEW_PROPERTIES = {
    "access_key_id": {
        "description": "Optional exact actor public access key ID filter matching f.actor_access_key_id.",
        "type": "string",
    },
    "first_seen_since": {
        "description": "Optional RFC 3339 inclusive lower bound matching findings with first_seen_at >= first_seen_since.",
        "format": "date-time",
        "type": "string",
    },
    "first_seen_until": {
        "description": "Optional RFC 3339 inclusive upper bound matching findings with first_seen_at <= first_seen_until.",
        "format": "date-time",
        "type": "string",
    },
    "include_samples": {
        "default": False,
        "description": "Include provider-generated synthetic sample findings (f.is_sample = true). Defaults to false, keeping unpopulated NULL and explicit false findings.",
        "type": "boolean",
    },
    "principal_arn": {
        "description": "Optional exact actor principal ARN filter matching f.actor_principal_arn.",
        "type": "string",
    },
    "remote_ip": {
        "description": "Optional exact actor remote IP filter matching f.actor_remote_ip.",
        "type": "string",
    },
    "role_session_name": {
        "description": "Optional exact actor role session name filter matching f.actor_role_session_name.",
        "type": "string",
    },
    "until": {
        "description": "Optional RFC 3339 inclusive upper bound matching findings with last_seen_at <= until.",
        "format": "date-time",
        "type": "string",
    },
}

LIST_SECURITY_FINDINGS_NEW_PROPERTIES = {
    **SHARED_SECURITY_NEW_PROPERTIES,
    "paged": {
        "description": "Optional PagerDuty linkage filter over (:Incident)-[:TRIGGERED_BY_FINDING]->(finding): true keeps findings that paged, false keeps findings that never paged.",
        "type": "boolean",
    },
    "view": {
        "default": "full",
        "description": "Response projection view: compact clears bulky per-finding fields (affected_resources, console_url, finding_arn, dedup_key) while keeping triage fields; full (default) returns every field.",
        "enum": ["compact", "full"],
        "type": "string",
    },
}

COUNT_SECURITY_FINDINGS_NEW_PROPERTIES = {
    **SHARED_SECURITY_NEW_PROPERTIES,
    "sort": {
        "default": "count_desc",
        "description": "Group ordering: count_desc (default), critical_desc (critical count, then count), or key_asc.",
        "enum": ["count_desc", "critical_desc", "key_asc"],
        "type": "string",
    },
}

PRE_136_LIST_SECURITY_DESC = POST_135_LIST_SECURITY_DESC
POST_136_LIST_SECURITY_DESC = (
    POST_135_LIST_SECURITY_DESC.replace(
        "finding_type, since (RFC 3339 on last_seen_at), q, sort (severity|last_seen_desc|event_count_desc, default severity), severity ",
        "finding_type, since, until (RFC 3339 bounds on last_seen_at), first_seen_since, first_seen_until (RFC 3339 bounds on first_seen_at), remote_ip, principal_arn, access_key_id, role_session_name, include_samples (default false), paged, view (compact|full, default full), q, sort (severity|last_seen_desc|event_count_desc, default severity), severity ",
        1,
    ).replace(
        "with linked affected_resources and truth.omissions",
        "with actor_summary (principal_id, role_session_name, user_name, access_key_id, remote_ip), is_sample, paged, incident_count, linked_incidents, affected_resources, and truth.omissions",
        1,
    )
)

PRE_136_COUNT_SECURITY_DESC = POST_135_COUNT_SECURITY_DESC
POST_136_COUNT_SECURITY_DESC = POST_135_COUNT_SECURITY_DESC.replace(
    "category, finding_type, since, severity, status, exploit_available, fix_available, deduped_only)",
    "category, finding_type, since, until, first_seen_since, first_seen_until, remote_ip, principal_arn, access_key_id, role_session_name, include_samples, sort (count_desc|critical_desc|key_asc, default count_desc), severity, status, exploit_available, fix_available, deduped_only)",
    1,
)

PRE_136_INCIDENT_CONTEXT_DESC = (
    "Get a bounded incident context packet from collected incident evidence, "
    "including explicit missing slots plus intended/applied/live PagerDuty "
    "routing and deployable, runtime, image, build, commit, PR, and work-item "
    "slots only when provider or reducer evidence proves them."
)
POST_136_INCIDENT_CONTEXT_DESC = (
    PRE_136_INCIDENT_CONTEXT_DESC
    + " Also returns linked_security_findings when CloudSecurityFinding nodes "
    "triggered the incident through TRIGGERED_BY_FINDING."
)

PRE_136_LIST_SECURITY_INTENTS = [
    "list cloud security findings",
    "guardduty securityhub inspector2 config findings",
    "active cloud security threats and vulnerabilities",
    "security findings affecting aws resource or account",
]
POST_136_LIST_SECURITY_INTENTS = [
    *PRE_136_LIST_SECURITY_INTENTS,
    "findings from remote ip address",
    "who used access key in security findings",
    "did guardduty finding page pagerduty",
    "security findings by principal arn or role session",
]

PRE_136_INCIDENT_CONTEXT_INTENTS = [
    "incident context",
    "who is on call for service",
    "pagerduty routing for service",
    "what changed before incident",
    "incident evidence packet",
]
POST_136_INCIDENT_CONTEXT_INTENTS = [
    *PRE_136_INCIDENT_CONTEXT_INTENTS,
    "did guardduty finding page pagerduty",
    "linked cloud security findings for incident",
]

DEFINITIONS = {
    FINDINGS_COVERAGE_TOOL: {
        "description": (
            "Read the bounded, grant-scoped per-(account_id, region, source_service) "
            "AWS security scan coverage matrix via GET /api/v0/security/findings/coverage "
            "across guardduty, securityhub, inspector2, and config. Distinguishes "
            "scanned-and-empty regions (coverage_state=covered, attempt_outcome=succeeded) "
            "from capped, not_subscribed, unread, and failed scopes with deterministic "
            "precedence and pre-pagination rollup summary counts."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Optional AWS account ID filter.",
                    "type": "string",
                },
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "limit": {
                    "default": 50,
                    "description": "Maximum coverage rows returned per page (1..200, default 50).",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "offset": {
                    "default": 0,
                    "description": "Zero-based pagination offset (0..10000, default 0).",
                    "maximum": 10000,
                    "minimum": 0,
                    "type": "integer",
                },
                "region": {
                    "description": "Optional AWS region filter.",
                    "type": "string",
                },
                "source_service": {
                    "description": "Optional AWS security source service filter.",
                    "enum": ["guardduty", "securityhub", "inspector2", "config"],
                    "type": "string",
                },
                "status": {
                    "description": "Optional classified coverage_state filter.",
                    "enum": ["covered", "unread", "capped", "not_subscribed", "failed"],
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": FINDINGS_COVERAGE_TOOL,
        "title": "Get Security Findings Coverage",
    },
    CLOUDTRAIL_ACTIVITY_TOOL: {
        "description": (
            "Read stored, bounded, finding-anchored AWS CloudTrail activity summaries "
            "from active-generation PostgreSQL facts via GET /api/v0/security/cloudtrail/activity "
            "(read-only Postgres query; never executes live AWS API calls). Supports optional "
            "filters finding_uid, account_id, region, anchor_kind (access_key_id|principal_arn), "
            "and anchor_value with offset pagination (limit 1..100, default 25). Returns strictly "
            "redacted CloudTrail event tuples or status=NOT_OBSERVED with reason=permission_denied "
            "or uncollected."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Optional AWS account ID filter.",
                    "type": "string",
                },
                "anchor_kind": {
                    "description": "Optional actor anchor kind filter.",
                    "enum": ["access_key_id", "principal_arn"],
                    "type": "string",
                },
                "anchor_value": {
                    "description": "Optional actor anchor value filter (access key ID or principal ARN).",
                    "type": "string",
                },
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "finding_uid": {
                    "description": "Optional GuardDuty anchor finding UID filter.",
                    "type": "string",
                },
                "limit": {
                    "default": 25,
                    "description": "Maximum activity summaries returned per page (1..100, default 25).",
                    "maximum": 100,
                    "minimum": 1,
                    "type": "integer",
                },
                "offset": {
                    "default": 0,
                    "description": "Zero-based pagination offset (0..10000, default 0).",
                    "maximum": 10000,
                    "minimum": 0,
                    "type": "integer",
                },
                "region": {
                    "description": "Optional AWS region filter.",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": CLOUDTRAIL_ACTIVITY_TOOL,
        "title": "Get Security CloudTrail Activity",
    },
}

EXAMPLES = {
    FINDINGS_COVERAGE_TOOL: {},
    CLOUDTRAIL_ACTIVITY_TOOL: {},
}

ROUTER_CATALOG = {
    FINDINGS_COVERAGE_TOOL: {
        "canonical": False,
        "cost": "low",
        "intents": [
            "which aws regions are scanned by guardduty",
            "aws security scan coverage matrix by account and region",
            "guardduty securityhub inspector2 config coverage status",
            "security findings coverage gaps capped unread not subscribed",
        ],
    },
    CLOUDTRAIL_ACTIVITY_TOOL: {
        "canonical": False,
        "cost": "low",
        "intents": [
            "cloudtrail activity for guardduty finding",
            "who used access key in cloudtrail",
            "cloudtrail events by access key or principal arn",
            "finding anchored aws cloudtrail activity summary",
        ],
    },
}

SWEEP_ROWS = {
    FINDINGS_COVERAGE_TOOL: {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/findings/coverage",
        "query": {
            "limit": "5",
        },
    },
    CLOUDTRAIL_ACTIVITY_TOOL: {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/security/cloudtrail/activity",
        "query": {
            "limit": "5",
        },
    },
}


def apply_contract_parity_136(definitions):
    """Apply #136 security triage filters, incident context linkage docs, and coverage/CloudTrail tools."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    findings = by_name.get(LIST_SECURITY_FINDINGS_TOOL)
    if findings is not None:
        if findings.get("description") == PRE_136_LIST_SECURITY_DESC:
            findings["description"] = POST_136_LIST_SECURITY_DESC
            applied.append((LIST_SECURITY_FINDINGS_TOOL, "description", "136_security_triage"))
        props = findings.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in sorted(LIST_SECURITY_FINDINGS_NEW_PROPERTIES.items()):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append((LIST_SECURITY_FINDINGS_TOOL, "property", key))
        cat_row = router_catalog.get(LIST_SECURITY_FINDINGS_TOOL)
        if isinstance(cat_row, dict) and cat_row.get("intents") == PRE_136_LIST_SECURITY_INTENTS:
            cat_row["intents"] = list(POST_136_LIST_SECURITY_INTENTS)
            applied.append((LIST_SECURITY_FINDINGS_TOOL, "router_catalog", "intents"))

    summary = by_name.get(COUNT_SECURITY_FINDINGS_TOOL)
    if summary is not None:
        if summary.get("description") == PRE_136_COUNT_SECURITY_DESC:
            summary["description"] = POST_136_COUNT_SECURITY_DESC
            applied.append((COUNT_SECURITY_FINDINGS_TOOL, "description", "136_security_triage"))
        props = summary.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in sorted(COUNT_SECURITY_FINDINGS_NEW_PROPERTIES.items()):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append((COUNT_SECURITY_FINDINGS_TOOL, "property", key))

    incident = by_name.get(GET_INCIDENT_CONTEXT_TOOL)
    if incident is not None:
        if incident.get("description") == PRE_136_INCIDENT_CONTEXT_DESC:
            incident["description"] = POST_136_INCIDENT_CONTEXT_DESC
            applied.append((GET_INCIDENT_CONTEXT_TOOL, "description", "136_linked_security_findings"))
        cat_row = router_catalog.get(GET_INCIDENT_CONTEXT_TOOL)
        if isinstance(cat_row, dict) and cat_row.get("intents") == PRE_136_INCIDENT_CONTEXT_INTENTS:
            cat_row["intents"] = list(POST_136_INCIDENT_CONTEXT_INTENTS)
            applied.append((GET_INCIDENT_CONTEXT_TOOL, "router_catalog", "intents"))

    for name in TOOL_NAMES:
        if name in by_name:
            continue
        registry_tools.append(copy.deepcopy(DEFINITIONS[name]))
        by_name[name] = registry_tools[-1]
        applied.append((name, "registry_tool", "appended"))
        if name not in examples:
            examples[name] = copy.deepcopy(EXAMPLES[name])
            applied.append((name, "example", "added"))
        if name not in router_catalog:
            router_catalog[name] = copy.deepcopy(ROUTER_CATALOG[name])
            applied.append((name, "router_catalog", "added"))

    return applied


def apply_sweep_parity_136(resolutions):
    """Add the #136 default sweep rows when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
