# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#13812.

Registers the two read-only correlation rule-pack tools backed by eshu-api
(230 -> 232 tools):

- `list_rule_packs` -> `GET /api/v0/rule-packs`
- `describe_rule_pack` -> `GET /api/v0/rule-packs/{name}`

Both input schemas are closed-world (`additionalProperties: false`, zero
top-level `anyOf`/`oneOf`) and include the universal `fields` projection
property. They are the first registry tools to declare an `outputSchema`. It
describes the whole `{data, truth, error}` structuredContent envelope, because
MCP clients validate structuredContent against it, and follows three rules:

- `data` is nullable and no data key is required, since error envelopes carry
  null data and `fields` projection removes keys.
- Members whose element shape the wire contract leaves open (grants, inputs,
  rules, decision counts) accept an array or an object.
- Descriptions are omitted so 2025-06-18 tools/list stays inside its pinned
  outputSchema byte ceiling.

Every mutation is conditional on absence, so re-running over already-updated or
future upstream seed facts is a no-op.
"""

import copy

from parity_overlays_135 import UNIVERSAL_FIELDS_PROPERTY

LIST_RULE_PACKS_TOOL = "list_rule_packs"
DESCRIBE_RULE_PACK_TOOL = "describe_rule_pack"

TOOL_NAMES = (
    LIST_RULE_PACKS_TOOL,
    DESCRIBE_RULE_PACK_TOOL,
)

_NULLABLE_OBJECT = {"type": ["object", "null"]}
_NULLABLE_STRING = {"type": ["string", "null"]}
_OPEN_COLLECTION = {"type": ["array", "object", "null"]}

RULE_PACK_SUMMARY_PROPERTIES = {
    "description": {"type": "string"},
    "domain": {"type": "string"},
    "evidence_source": {"type": "string"},
    "granted_outputs": _OPEN_COLLECTION,
    "name": {"type": "string"},
    "pack_digest": {"type": "string"},
    "provenance_prefix": {"type": "string"},
    "registered_at": _NULLABLE_STRING,
    "retired_at": _NULLABLE_STRING,
    "source": {"type": "string"},
    "status": {"type": "string"},
    "updated_at": _NULLABLE_STRING,
    "version": {"type": "string"},
    "worker_lane": {"type": "string"},
}

RULE_PACK_DETAIL_PROPERTIES = {
    **RULE_PACK_SUMMARY_PROPERTIES,
    "created_at": _NULLABLE_STRING,
    "decision_counts": _OPEN_COLLECTION,
    "grants": _OPEN_COLLECTION,
    "inputs": _OPEN_COLLECTION,
    "readiness_phase": {"type": "string"},
    "rule_count": {"type": "integer"},
    "rules": _OPEN_COLLECTION,
}


def _envelope_output_schema(data_properties):
    return {
        "properties": {
            "data": {"properties": data_properties, "type": ["object", "null"]},
            "error": _NULLABLE_OBJECT,
            "truth": _NULLABLE_OBJECT,
        },
        "required": ["data", "truth", "error"],
        "type": "object",
    }


DEFINITIONS = {
    LIST_RULE_PACKS_TOOL: {
        "description": (
            "List registered correlation-pack/v1 rule packs via GET /api/v0/rule-packs, with each pack's reducer domain, source, version, pack_digest, "
            "evidence_source, worker_lane, provenance_prefix, granted_outputs, and lifecycle status. "
            "Filter by source, domain, or status; page with limit (default 100, max 500) and offset, passing next_offset as offset. "
            "Use describe_rule_pack for one pack's inputs, grants, and rules."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "domain": {
                    "description": "Optional reducer domain filter.",
                    "type": "string",
                },
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "limit": {
                    "default": 100,
                    "description": "Maximum rule packs to return per page (1-500).",
                    "maximum": 500,
                    "minimum": 1,
                    "type": "integer",
                },
                "offset": {
                    "default": 0,
                    "description": "Number of rule packs to skip for paging.",
                    "minimum": 0,
                    "type": "integer",
                },
                "source": {
                    "description": "Optional pack source filter (for example embedded, bundled, or external).",
                    "type": "string",
                },
                "status": {
                    "description": "Optional lifecycle status filter (for example active, retired, or decommissioned).",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": LIST_RULE_PACKS_TOOL,
        "outputSchema": _envelope_output_schema(
            {
                "count": {"type": "integer"},
                "limit": {"type": "integer"},
                "next_offset": {"type": ["integer", "null"]},
                "offset": {"type": "integer"},
                "pagination": _NULLABLE_OBJECT,
                "rule_packs": {
                    "items": {
                        "properties": RULE_PACK_SUMMARY_PROPERTIES,
                        "type": "object",
                    },
                    "type": "array",
                },
                "total_count": {"type": "integer"},
                "truncated": {"type": "boolean"},
            }
        ),
        "title": "List Rule Packs",
    },
    DESCRIBE_RULE_PACK_TOOL: {
        "description": (
            "Describe one correlation-pack/v1 rule pack by name via GET /api/v0/rule-packs/{name}: its inputs, grants, rules, decision counts, "
            "readiness_phase, version, pack_digest, and lifecycle status. Requires name. "
            "Use it to explain the rule_pack provenance reported on a relationship, edge, or citation."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "name": {
                    "description": "Rule pack name, as returned by list_rule_packs or a rule_pack provenance block.",
                    "type": "string",
                },
            },
            "required": ["name"],
            "type": "object",
        },
        "name": DESCRIBE_RULE_PACK_TOOL,
        "outputSchema": _envelope_output_schema(RULE_PACK_DETAIL_PROPERTIES),
        "title": "Describe Rule Pack",
    },
}

EXAMPLES = {
    LIST_RULE_PACKS_TOOL: {"limit": 100},
    DESCRIBE_RULE_PACK_TOOL: {"name": "<rule_pack_name>"},
}

ROUTER_CATALOG = {
    LIST_RULE_PACKS_TOOL: {
        "canonical": False,
        "cost": "low",
        "intents": [
            "list correlation rule packs",
            "active correlation DSL packs",
            "bundled and external rule packs by status",
            "which rule packs are registered for a reducer domain",
        ],
    },
    DESCRIBE_RULE_PACK_TOOL: {
        "canonical": False,
        "cost": "low",
        "intents": [
            "describe a correlation rule pack",
            "rule pack inputs grants and rules",
            "rule pack decision counts and digest",
            "explain rule_pack provenance on an edge",
        ],
    },
}

SWEEP_ROWS = {
    LIST_RULE_PACKS_TOOL: {
        "arguments": {"limit": 5, "source": "bundled", "status": "active"},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/rule-packs",
        "query": {"limit": "5", "offset": "0", "source": "bundled", "status": "active"},
    },
    DESCRIBE_RULE_PACK_TOOL: {
        "arguments": {"name": "s3_external_principal_grant"},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/rule-packs/s3_external_principal_grant",
    },
}


def apply_contract_parity_13812(definitions):
    """Apply the #13812 rule-pack tools (list_rule_packs, describe_rule_pack)."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    for name in TOOL_NAMES:
        existing = by_name.get(name)
        if existing is not None:
            # Seed facts carry no output schema, so a source that adopts the
            # tool upstream would otherwise drop the served one.
            if "outputSchema" not in existing:
                existing["outputSchema"] = copy.deepcopy(DEFINITIONS[name]["outputSchema"])
                applied.append((name, "outputSchema", "added"))
            continue
        registry_tools.append(copy.deepcopy(DEFINITIONS[name]))
        applied.append((name, "registry_tool", "appended"))
        if name not in examples:
            examples[name] = copy.deepcopy(EXAMPLES[name])
            applied.append((name, "example", "added"))
        if name not in router_catalog:
            router_catalog[name] = copy.deepcopy(ROUTER_CATALOG[name])
            applied.append((name, "router_catalog", "added"))

    return applied


def apply_sweep_parity_13812(resolutions):
    """Add the #13812 default sweep rows when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
