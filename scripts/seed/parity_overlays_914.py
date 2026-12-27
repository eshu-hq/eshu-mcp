# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-api#914 / eshu#13400.

Registers the two hosted authoritative code-graph MCP tools backed by eshu-api
(228 -> 230 tools) and promotes both into core_router_names (10 -> 12):

- `detect_changes` -> `POST /api/v0/code/detect-changes`
  (capability `codegraph.detect_changes`)
- `get_repo_map` -> `POST /api/v0/code/repo-map`
  (capability `codegraph.get_repo_map`)

Both schemas are closed-world (`additionalProperties: false`, zero top-level
`anyOf`/`oneOf`), require `repo_id`, include the universal `fields` projection
property, and match the canonical parameter names, types, defaults, and bounds
in `eshu-sdk/wirecontract/codegraph` and `eshu-api/openapi/paths/code/codegraph.go`.

Every mutation is conditional on its exact pre-overlay state (or absence), so
re-running over already-updated or future upstream seed facts is a no-op.
"""

import copy

from parity_overlays_110 import CORE_ROUTER_NAMES_110
from parity_overlays_135 import UNIVERSAL_FIELDS_PROPERTY

DETECT_CHANGES_TOOL = "detect_changes"
GET_REPO_MAP_TOOL = "get_repo_map"

TOOL_NAMES = (
    DETECT_CHANGES_TOOL,
    GET_REPO_MAP_TOOL,
)

PRE_914_CORE_ROUTER_NAMES = list(CORE_ROUTER_NAMES_110)
CORE_ROUTER_NAMES_914 = [
    *CORE_ROUTER_NAMES_110,
    DETECT_CHANGES_TOOL,
    GET_REPO_MAP_TOOL,
]

CHANGED_FILE_STATUSES = [
    "added",
    "modified",
    "deleted",
    "renamed",
    "untracked",
]

DEFINITIONS = {
    DETECT_CHANGES_TOOL: {
        "description": (
            "Compute bounded code-change blast radius over the authoritative Neo4j code graph via POST /api/v0/code/detect-changes. "
            "Attributes changed files and 1-based inclusive line ranges to enclosing graph symbols, traverses bounded upstream CALLS callers (1 <= max_depth <= 6), "
            "and returns affected test symbols, cross-repository callers, affected services, and deterministic risk classification using canonical wirecontract/codegraph types. "
            "Requires repo_id."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "base_ref": {
                    "description": "Optional base git ref echoed in the response.",
                    "type": "string",
                },
                "changed_files": {
                    "description": "Changed file paths, statuses, and 1-based inclusive line ranges.",
                    "items": {
                        "additionalProperties": False,
                        "properties": {
                            "path": {
                                "description": "Repository-relative path of the changed file.",
                                "minLength": 1,
                                "type": "string",
                            },
                            "ranges": {
                                "description": "1-based inclusive changed line ranges within the file.",
                                "items": {
                                    "additionalProperties": False,
                                    "properties": {
                                        "end": {
                                            "description": "1-based inclusive ending line number.",
                                            "minimum": 1,
                                            "type": "integer",
                                        },
                                        "start": {
                                            "description": "1-based inclusive starting line number.",
                                            "minimum": 1,
                                            "type": "integer",
                                        },
                                    },
                                    "required": ["start", "end"],
                                    "type": "object",
                                },
                                "type": "array",
                            },
                            "status": {
                                "description": "Git change status of the file.",
                                "enum": list(CHANGED_FILE_STATUSES),
                                "type": "string",
                            },
                        },
                        "required": ["path", "status", "ranges"],
                        "type": "object",
                    },
                    "type": "array",
                },
                "commit_range": {
                    "description": "Optional commit range identifier.",
                    "type": "string",
                },
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "include_untracked": {
                    "default": False,
                    "description": "Whether untracked files were included.",
                    "type": "boolean",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum changed symbol impact entries returned per page (1-200).",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "max_callers_per_symbol": {
                    "default": 15,
                    "description": "Maximum production callers returned per changed symbol (1-50).",
                    "maximum": 50,
                    "minimum": 1,
                    "type": "integer",
                },
                "max_depth": {
                    "default": 3,
                    "description": "Maximum upstream CALLS traversal depth (1-6).",
                    "maximum": 6,
                    "minimum": 1,
                    "type": "integer",
                },
                "offset": {
                    "default": 0,
                    "description": "Zero-based pagination offset (0-10000).",
                    "maximum": 10000,
                    "minimum": 0,
                    "type": "integer",
                },
                "repo_id": {
                    "description": "Repository selector (canonical ID, name, slug, or path).",
                    "type": "string",
                },
                "staged": {
                    "default": False,
                    "description": "Whether the diff represents staged changes.",
                    "type": "boolean",
                },
            },
            "required": ["repo_id"],
            "type": "object",
        },
        "name": DETECT_CHANGES_TOOL,
        "title": "Detect Changes",
    },
    GET_REPO_MAP_TOOL: {
        "description": (
            "Build a compact architectural repository map over the authoritative Neo4j code graph via POST /api/v0/code/repo-map. "
            "Ranks top hub symbols by incoming fan-in and groups symbols and import edges into cohesive module clusters while strictly enforcing the <= max_bytes (<= 6000 byte) marshaled ResponseEnvelope ceiling using canonical wirecontract/codegraph types. "
            "Requires repo_id."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "max_bytes": {
                    "default": 6000,
                    "description": "Hard upper bound on marshaled ResponseEnvelope byte size (512-6000).",
                    "maximum": 6000,
                    "minimum": 512,
                    "type": "integer",
                },
                "max_clusters": {
                    "default": 15,
                    "description": "Maximum cohesive module clusters to include before byte-budget trimming (1-100).",
                    "maximum": 100,
                    "minimum": 1,
                    "type": "integer",
                },
                "max_hubs": {
                    "default": 20,
                    "description": "Maximum ranked hub symbols to include before byte-budget trimming (1-100).",
                    "maximum": 100,
                    "minimum": 1,
                    "type": "integer",
                },
                "repo_id": {
                    "description": "Repository selector (canonical ID, name, slug, or path).",
                    "type": "string",
                },
            },
            "required": ["repo_id"],
            "type": "object",
        },
        "name": GET_REPO_MAP_TOOL,
        "title": "Get Repo Map",
    },
}

EXAMPLES = {
    DETECT_CHANGES_TOOL: {
        "repo_id": "<repo_id>",
    },
    GET_REPO_MAP_TOOL: {
        "repo_id": "<repo_id>",
    },
}

ROUTER_CATALOG = {
    DETECT_CHANGES_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "detect code change blast radius from diff",
            "which tests and callers are affected by changed files",
            "diff impact analysis changed symbols callers and risk",
            "git diff change impact and upstream callers",
        ],
    },
    GET_REPO_MAP_TOOL: {
        "canonical": False,
        "cost": "low",
        "intents": [
            "get architectural repository map of top hubs and module clusters",
            "compact repo map of hub symbols and modules",
            "top fan-in hub symbols and cohesive module clusters in repo",
            "codebase map under 6000 bytes",
        ],
    },
}

SWEEP_ROWS = {
    DETECT_CHANGES_TOOL: {
        "arguments": {
            "base_ref": "origin/main",
            "limit": 10,
            "max_depth": 3,
            "repo_id": "eshu-hq/eshu",
        },
        "body": {
            "base_ref": "origin/main",
            "include_untracked": False,
            "limit": 10,
            "max_callers_per_symbol": 15,
            "max_depth": 3,
            "offset": 0,
            "repo_id": "eshu-hq/eshu",
            "staged": False,
        },
        "label": "default",
        "method": "POST",
        "path": "/api/v0/code/detect-changes",
    },
    GET_REPO_MAP_TOOL: {
        "arguments": {
            "max_bytes": 4096,
            "max_clusters": 10,
            "max_hubs": 10,
            "repo_id": "eshu-hq/eshu",
        },
        "body": {
            "max_bytes": 4096,
            "max_clusters": 10,
            "max_hubs": 10,
            "repo_id": "eshu-hq/eshu",
        },
        "label": "default",
        "method": "POST",
        "path": "/api/v0/code/repo-map",
    },
}


def apply_contract_parity_914(definitions):
    """Apply #914 hosted codegraph tools (detect_changes, get_repo_map) and core_router promotion."""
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

    if definitions.get("core_router_names") == PRE_914_CORE_ROUTER_NAMES:
        definitions["core_router_names"] = list(CORE_ROUTER_NAMES_914)
        applied.append(("core_router_names", "updated", "914_codegraph_defaults"))

    return applied


def apply_sweep_parity_914(resolutions):
    """Add the #914 default sweep rows when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
