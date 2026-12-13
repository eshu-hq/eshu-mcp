# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12697 (Part of eshu#12639).

Upgrades `get_ecosystem_dependency_graph` (`GET /api/v0/ecosystem/dependency-graph`):

- Adds optional closed-world properties `limit` (integer, minimum 1, maximum
  500, default 200), `cursor` (opaque keyset continuation cursor from
  `data.next_cursor`), and `include_edges` (boolean, default `true`, omitting
  verbose per-edge `edges[]` objects when `false` while preserving compact
  `dependencies[]`). Keeps `additionalProperties: false`, `required: []`, no
  top-level `anyOf`/`oneOf`, and no unsupported `maxLength` keyword.
- Updates `description` and `scope.description` to reflect tightened
  data-driven `platform` scope classification, `(name, id)` keyset pagination
  (`limit`, `cursor`, `next_cursor`, `has_more`, `total_count`, `total_repos`),
  and compact `include_edges: false` projection.

Every mutation is conditional on its exact pre-overlay state, so re-running
over already-updated or future upstream seed facts is a no-op.
"""

import copy

from parity_overlays_12675 import (
    ECOSYSTEM_DEP_GRAPH_DEFINITION as PRE_12697_DEFINITION,
    ECOSYSTEM_DEP_GRAPH_TOOL,
)

PRE_12697_DESC = PRE_12697_DEFINITION["description"]
PRE_12697_SCOPE_DESC = PRE_12697_DEFINITION["inputSchema"]["properties"]["scope"][
    "description"
]

POST_12697_DESC = (
    "Get the bounded ecosystem dependency graph across indexed repositories "
    "with deterministic (name, id) keyset pagination and compact projection "
    "controls. Returns repositories in the requested scope (connected by "
    "default for repositories with at least one verified cross-repo edge, "
    "platform for genuine data-driven platform/GitOps/IaC/Crossplane/shared-automation "
    "repositories - excluding consumer app repos that only carry K8s/Kustomize/HelmValues "
    "overlays or ArgoCD/Kustomize deployment targets - or all indexed "
    "repositories visible to the caller), each with canonical id, sorted "
    "dependencies, optional outgoing verified cross-repo edges (including "
    "target_id and Crossplane SATISFIED_BY; omitted when include_edges is "
    "false), and by default a compact content summary (file_count, "
    "entity_count, sorted languages, and top entity_types) loaded in one "
    "batch read. Supports optional match glob patterns (up to 32, matched "
    "against repository name or repo_slug), include_summaries (default true), "
    "include_edges (default true; set false to omit verbose edges[] while "
    "keeping compact dependencies[] so full-org graph sync fits under 256 KiB), "
    "limit (1..500, default 200), and opaque keyset cursor (returning "
    "next_cursor, has_more, truncated, total_count, and total_repos). Scoped "
    "tokens see only repositories and edges whose endpoints are inside the "
    "caller's grant."
)

POST_12697_SCOPE_DESC = (
    "Repository scope: connected returns indexed repositories with at least "
    "one verified cross-repo edge (default), platform returns genuine "
    "data-driven platform/GitOps/IaC/Crossplane/shared-automation repositories "
    "(Crossplane XRD/Composition, ArgoCD hubs, Terraform/Terragrunt stacks and "
    "modules, Helm charts, and shared workflow/chart providers, excluding "
    "consumer app overlay targets), all returns every indexed repository "
    "visible to the caller."
)

NEW_12697_PROPERTIES = {
    "cursor": {
        "description": (
            "Opaque keyset continuation cursor returned in data.next_cursor "
            "from a previous page."
        ),
        "type": "string",
    },
    "include_edges": {
        "default": True,
        "description": (
            "When true (default), each repository includes verbose per-edge "
            "edges[] objects alongside dependencies[]. When false, edges[] is "
            "omitted while preserving compact dependencies[] so large scopes "
            "fit comfortably under the 256 KiB MCP response budget."
        ),
        "type": "boolean",
    },
    "limit": {
        "default": 200,
        "description": (
            "Maximum repositories to return per page (1..500, default 200)."
        ),
        "maximum": 500,
        "minimum": 1,
        "type": "integer",
    },
}


def apply_contract_parity_12697(definitions):
    """Apply #12697 pagination, include_edges, and tightened platform scope to get_ecosystem_dependency_graph."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    tool = by_name.get(ECOSYSTEM_DEP_GRAPH_TOOL)
    if tool is None:
        return applied

    schema = tool.get("inputSchema")
    if not isinstance(schema, dict):
        return applied
    props = schema.get("properties")
    if not isinstance(props, dict):
        return applied

    # Pass future upstream definitions through untouched once they diverge from
    # the exact pre-#12697 3-property contract.
    is_pre_12697 = (
        tool.get("description") == PRE_12697_DESC
        and set(props.keys()) == {"scope", "match", "include_summaries"}
        and isinstance(props.get("scope"), dict)
        and props["scope"].get("description") == PRE_12697_SCOPE_DESC
    )
    if not is_pre_12697:
        return applied

    tool["description"] = POST_12697_DESC
    applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "description", "12697_pagination_and_platform_scope"))

    props["scope"]["description"] = POST_12697_SCOPE_DESC
    applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "property_description", "scope"))

    for key, spec in sorted(NEW_12697_PROPERTIES.items()):
        props[key] = copy.deepcopy(spec)
        applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "property", key))

    return applied
