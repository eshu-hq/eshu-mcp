# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#191 (get_kubernetes_topology limit).

Syncs the MCP schema contract for `get_kubernetes_topology`:

- `get_kubernetes_topology`: adds the optional `limit` integer property
  (minimum 1, default 25) so callers can pass a valid per-section limit
  without the route silently dropping it back to the server default of 25.

Every mutation is conditional on its exact pre-overlay state (or absence),
so re-running over already-updated or future upstream seed facts is a no-op.
"""

import copy

GET_KUBERNETES_TOPOLOGY_TOOL = "get_kubernetes_topology"

GET_KUBERNETES_TOPOLOGY_LIMIT_PROPERTY = {
    "default": 25,
    "description": "Maximum items to return per topology section (optional; omit for the server default of 25).",
    "minimum": 1,
    "type": "integer",
}


def apply_contract_parity_191(definitions):
    """Apply #191 optional limit schema update to get_kubernetes_topology."""
    applied = []
    for tool in definitions.get("registry_tools", []):
        if not isinstance(tool, dict) or tool.get("name") != GET_KUBERNETES_TOPOLOGY_TOOL:
            continue
        props = tool.setdefault("inputSchema", {}).setdefault("properties", {})
        if "limit" not in props:
            props["limit"] = copy.deepcopy(GET_KUBERNETES_TOPOLOGY_LIMIT_PROPERTY)
            applied.append((GET_KUBERNETES_TOPOLOGY_TOOL, "property", "limit"))
        break
    return applied
