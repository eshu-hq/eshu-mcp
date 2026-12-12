# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12675 (Wave 2-D of eshu#12639).

Appends `get_ecosystem_dependency_graph` (`GET /api/v0/ecosystem/dependency-graph`)
at 0-based position 207 (207 -> 208 tools) after `get_repo_working_context`:

- Closed-world inputSchema (`additionalProperties: false`, `required: []`) with
  optional `scope` (`platform` | `connected` | `all`, default `connected`),
  optional `match` (array of up to 32 glob strings), and optional
  `include_summaries` (boolean, default `true`). No top-level `anyOf`/`oneOf`
  and no unsupported `maxLength` keyword.
- Curated example (`{"scope": "connected", "include_summaries": True}`),
  low-cost `router_catalog` row, and default GET sweep resolution row.

Every mutation is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

ECOSYSTEM_DEP_GRAPH_TOOL = "get_ecosystem_dependency_graph"

NEW_TOOL_NAMES = (ECOSYSTEM_DEP_GRAPH_TOOL,)

ECOSYSTEM_DEP_GRAPH_DEFINITION = {
    "description": (
        "Get the bounded, single-call ecosystem dependency graph across indexed "
        "repositories. Returns repositories in the requested scope (connected by "
        "default for repositories with at least one verified cross-repo edge, "
        "platform for data-driven GitOps/IaC/Crossplane repositories, or all "
        "indexed repositories visible to the caller), each with its outgoing "
        "verified cross-repo edges (including Crossplane SATISFIED_BY), sorted "
        "dependencies, and by default a compact content summary (file_count, "
        "entity_count, sorted languages, and top entity_types) loaded in one "
        "batch read. Supports optional match glob patterns (up to 32, matched "
        "against repository name or repo_slug) and include_summaries (true by "
        "default; false omits summary fields). Useful for offline dependency "
        "graph sync, architecture overviews, and cross-repo dependency analysis "
        "in one call. Scoped tokens see only repositories and edges whose "
        "endpoints are inside the caller's grant; truncated is true when a "
        "bounded repository or edge cap cuts the result."
    ),
    "inputSchema": {
        "additionalProperties": False,
        "properties": {
            "include_summaries": {
                "default": True,
                "description": (
                    "When true (default), each repository carries file_count, "
                    "entity_count, sorted languages, and top entity_types from "
                    "one bounded batch summary read. When false, summary fields "
                    "are omitted."
                ),
                "type": "boolean",
            },
            "match": {
                "description": (
                    "Optional list of up to 32 glob patterns matched against "
                    "repository name or repo_slug (for example "
                    '["terraform-stack-*", "api-node-*"]).'
                ),
                "items": {
                    "type": "string",
                },
                "maxItems": 32,
                "type": "array",
            },
            "scope": {
                "default": "connected",
                "description": (
                    "Repository scope: connected returns indexed repositories "
                    "with at least one verified cross-repo edge (default), "
                    "platform returns data-driven platform/GitOps/IaC/Crossplane "
                    "repositories, all returns every indexed repository visible "
                    "to the caller."
                ),
                "enum": ["platform", "connected", "all"],
                "type": "string",
            },
        },
        "required": [],
        "type": "object",
    },
    "name": ECOSYSTEM_DEP_GRAPH_TOOL,
}

ECOSYSTEM_DEP_GRAPH_EXAMPLE = {
    "include_summaries": True,
    "scope": "connected",
}

ECOSYSTEM_DEP_GRAPH_ROUTER_CATALOG = {
    "canonical": False,
    "cost": "low",
    "intents": [
        "ecosystem dependency graph",
        "cross-repo dependency graph",
        "offline sync ecosystem dependency graph",
        "single-call cross-repo graph and repository summaries",
        "platform repository dependency graph",
    ],
}

ECOSYSTEM_DEP_GRAPH_SWEEP_ROW = {
    "arguments": {},
    "body": None,
    "label": "default",
    "method": "GET",
    "path": "/api/v0/ecosystem/dependency-graph",
    "query": {},
}


def apply_contract_parity_12675(definitions):
    """Append #12675 get_ecosystem_dependency_graph definition, example, and router_catalog row."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    if ECOSYSTEM_DEP_GRAPH_TOOL not in by_name:
        registry_tools.append(copy.deepcopy(ECOSYSTEM_DEP_GRAPH_DEFINITION))
        applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "registry_tool", "appended"))
        if ECOSYSTEM_DEP_GRAPH_TOOL not in examples:
            examples[ECOSYSTEM_DEP_GRAPH_TOOL] = copy.deepcopy(
                ECOSYSTEM_DEP_GRAPH_EXAMPLE
            )
            applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "example", "added"))
        if ECOSYSTEM_DEP_GRAPH_TOOL not in router_catalog:
            router_catalog[ECOSYSTEM_DEP_GRAPH_TOOL] = copy.deepcopy(
                ECOSYSTEM_DEP_GRAPH_ROUTER_CATALOG
            )
            applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "router_catalog", "added"))

    return applied


def apply_sweep_parity_12675(resolutions):
    """Add #12675 get_ecosystem_dependency_graph sweep resolution row when absent."""
    applied = []
    existing = resolutions.get(ECOSYSTEM_DEP_GRAPH_TOOL)
    if not (isinstance(existing, list) and existing):
        resolutions[ECOSYSTEM_DEP_GRAPH_TOOL] = [
            copy.deepcopy(ECOSYSTEM_DEP_GRAPH_SWEEP_ROW)
        ]
        applied.append(
            (ECOSYSTEM_DEP_GRAPH_TOOL, "sweep", ECOSYSTEM_DEP_GRAPH_SWEEP_ROW["label"])
        )
    return applied
