# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#135.

Syncs core #12758, #12760, #12756, #12786, and #12505 into the served MCP
contract:

- #12758: injects the universal `fields` (`[]string`, `maxItems: 64`)
  sparse-fieldset projection property into every tool in `registry_tools` and
  `router_tools` (and lowers `tools.json`'s `default_response_byte_budget` to
  65536 in `render.py`).
- #12760 & #12786 (`list_collectors`, `GET /api/v0/status/collectors`): exposes
  `limit` (`1..500`, default `100`) and `offset` (`>= 0`, default `0`) and
  updates the default sweep row query to `{"limit": "100", "offset": "0"}`.
- #12505 (`list_security_findings`, `GET /api/v0/security/findings`): exposes
  `finding_type`, `since` (RFC 3339 date-time on `last_seen_at`), `q`, and
  `sort` (`severity|last_seen_desc|event_count_desc`, default `severity`).
- #12756 & #12505 (`count_security_findings`,
  `GET /api/v0/security/findings/summary`): exposes `finding_type`, `since`,
  `limit` (`1..200`, default `50`), and `offset` (`0..10000`, default `0`).

Every mutation is conditional on its exact pre-overlay state (or absence), so
re-running over already-updated or future upstream seed facts is a no-op.
"""

import copy

from parity_overlays_110 import (
    BATCH_CALL_TOOL_DEFINITION,
    BATCH_CALL_TOOL_NAME,
)
from parity_overlays_12631 import (
    COUNT_SECURITY_FINDINGS_TOOL,
    LIST_SECURITY_FINDINGS_TOOL,
    POST_12631_COUNT_DESC,
    POST_12631_LIST_DESC,
)

LIST_COLLECTORS_TOOL = "list_collectors"

UNIVERSAL_FIELDS_PROPERTY = {
    "description": (
        "Optional dot-path field names to include in each returned item "
        "(pagination and truth metadata are always preserved)."
    ),
    "items": {"type": "string"},
    "maxItems": 64,
    "type": "array",
}

LIST_COLLECTORS_NEW_PROPERTIES = {
    "limit": {
        "default": 100,
        "description": "Maximum number of collector rows to return (1-500).",
        "maximum": 500,
        "minimum": 1,
        "type": "integer",
    },
    "offset": {
        "default": 0,
        "description": "Number of collector rows to skip for paging.",
        "minimum": 0,
        "type": "integer",
    },
}

LIST_SECURITY_FINDINGS_NEW_PROPERTIES = {
    "finding_type": {
        "description": "Optional exact finding_type filter.",
        "type": "string",
    },
    "q": {
        "description": (
            "Optional case-insensitive substring filter across title, "
            "finding_type, cve_id, and finding_id."
        ),
        "type": "string",
    },
    "since": {
        "description": (
            "Optional RFC 3339 lower bound matching findings with "
            "last_seen_at >= since."
        ),
        "format": "date-time",
        "type": "string",
    },
    "sort": {
        "default": "severity",
        "description": (
            "Deterministic sort order (severity, last_seen_desc, "
            "event_count_desc)."
        ),
        "enum": ["severity", "last_seen_desc", "event_count_desc"],
        "type": "string",
    },
}

COUNT_SECURITY_FINDINGS_NEW_PROPERTIES = {
    "finding_type": {
        "description": "Optional exact finding_type filter.",
        "type": "string",
    },
    "limit": {
        "default": 50,
        "description": "Maximum grouped buckets returned per page (1..200, default 50).",
        "maximum": 200,
        "minimum": 1,
        "type": "integer",
    },
    "offset": {
        "default": 0,
        "description": "Zero-based group pagination offset (0..10000, default 0).",
        "maximum": 10000,
        "minimum": 0,
        "type": "integer",
    },
    "since": {
        "description": (
            "Optional RFC 3339 lower bound matching findings with "
            "last_seen_at >= since."
        ),
        "format": "date-time",
        "type": "string",
    },
}

PRE_135_LIST_SECURITY_DESC = POST_12631_LIST_DESC
POST_135_LIST_SECURITY_DESC = POST_12631_LIST_DESC.replace(
    "category (threat|posture|vulnerability|health), severity ",
    "category (threat|posture|vulnerability|health), finding_type, since (RFC 3339 on last_seen_at), q, sort (severity|last_seen_desc|event_count_desc, default severity), severity ",
    1,
)

PRE_135_COUNT_SECURITY_DESC = POST_12631_COUNT_DESC
POST_135_COUNT_SECURITY_DESC = POST_12631_COUNT_DESC.replace(
    "category, severity, status, exploit_available, fix_available, deduped_only)",
    "category, finding_type, since, severity, status, exploit_available, fix_available, deduped_only) with bounded limit (1..200, default 50) and offset (0..10000) group pagination",
    1,
)

PRE_135_BATCH_CALL_DESC = BATCH_CALL_TOOL_DEFINITION["description"]
POST_135_BATCH_CALL_DESC = PRE_135_BATCH_CALL_DESC.replace(
    "and enforces the aggregate 256 KiB response byte budget.",
    "and enforces the aggregate response byte budget (64 KiB by default, configurable via ESHU_MCP_RESPONSE_BYTE_BUDGET).",
    1,
)

LIST_COLLECTORS_DEFAULT_QUERY = {
    "limit": "100",
    "offset": "0",
}


def apply_contract_parity_135(definitions):
    """Apply #135 pagination, security-finding filters, and universal fields projection."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }

    collectors = by_name.get(LIST_COLLECTORS_TOOL)
    if collectors is not None:
        props = collectors.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in sorted(LIST_COLLECTORS_NEW_PROPERTIES.items()):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append((LIST_COLLECTORS_TOOL, "property", key))

    findings = by_name.get(LIST_SECURITY_FINDINGS_TOOL)
    if findings is not None:
        if findings.get("description") == PRE_135_LIST_SECURITY_DESC:
            findings["description"] = POST_135_LIST_SECURITY_DESC
            applied.append((LIST_SECURITY_FINDINGS_TOOL, "description", "135_security_filters"))
        props = findings.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in sorted(LIST_SECURITY_FINDINGS_NEW_PROPERTIES.items()):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append((LIST_SECURITY_FINDINGS_TOOL, "property", key))

    summary = by_name.get(COUNT_SECURITY_FINDINGS_TOOL)
    if summary is not None:
        if summary.get("description") == PRE_135_COUNT_SECURITY_DESC:
            summary["description"] = POST_135_COUNT_SECURITY_DESC
            applied.append((COUNT_SECURITY_FINDINGS_TOOL, "description", "135_summary_paging_filters"))
        props = summary.setdefault("inputSchema", {}).setdefault("properties", {})
        for key, spec in sorted(COUNT_SECURITY_FINDINGS_NEW_PROPERTIES.items()):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append((COUNT_SECURITY_FINDINGS_TOOL, "property", key))

    for tool in definitions.get("router_tools", []):
        if (
            isinstance(tool, dict)
            and tool.get("name") == BATCH_CALL_TOOL_NAME
            and tool.get("description") == PRE_135_BATCH_CALL_DESC
        ):
            tool["description"] = POST_135_BATCH_CALL_DESC
            applied.append((BATCH_CALL_TOOL_NAME, "description", "135_batch_budget"))

    for section in ("registry_tools", "router_tools"):
        tools = definitions.get(section)
        if not isinstance(tools, list):
            continue
        for tool in tools:
            if not isinstance(tool, dict):
                continue
            schema = tool.get("inputSchema")
            if not isinstance(schema, dict) or schema.get("type") != "object":
                continue
            props = schema.setdefault("properties", {})
            if "fields" not in props:
                props["fields"] = copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY)
                applied.append((tool.get("name", "<unnamed>"), "property", "fields"))

    return applied


def apply_sweep_parity_135(resolutions):
    """Update list_collectors default sweep row with limit=100, offset=0."""
    applied = []
    for row in resolutions.get(LIST_COLLECTORS_TOOL, []):
        if (
            isinstance(row, dict)
            and row.get("path") == "/api/v0/status/collectors"
            and row.get("arguments") == {}
            and "query" not in row
        ):
            row["query"] = copy.deepcopy(LIST_COLLECTORS_DEFAULT_QUERY)
            applied.append((LIST_COLLECTORS_TOOL, "sweep", "limit=100,offset=0"))
    return applied
