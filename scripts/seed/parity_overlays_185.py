# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#185 (find_change_surface target_type).

Syncs the MCP schema contract for `find_change_surface`:

- `find_change_surface`: adds the optional `target_type` string property with
  the exact resolver enum shared by `investigate_change_surface` (`service`,
  `workload`, `workload_instance`, `repository`, `resource`, `cloud_resource`,
  `terraform_module`, `module`), keeping `required: ["target"]` and the
  existing tool description intact.

Every mutation is conditional on its exact pre-overlay state (or absence),
so re-running over already-updated or future upstream seed facts is a no-op.
"""

import copy

FIND_CHANGE_SURFACE_TOOL = "find_change_surface"

FIND_CHANGE_SURFACE_TARGET_TYPE_PROPERTY = {
    "description": "Optional target kind used to choose the exact resolver shape.",
    "enum": [
        "service",
        "workload",
        "workload_instance",
        "repository",
        "resource",
        "cloud_resource",
        "terraform_module",
        "module",
    ],
    "type": "string",
}


def apply_contract_parity_185(definitions):
    """Apply #185 optional target_type schema update to find_change_surface."""
    applied = []
    for tool in definitions.get("registry_tools", []):
        if not isinstance(tool, dict) or tool.get("name") != FIND_CHANGE_SURFACE_TOOL:
            continue
        props = tool.setdefault("inputSchema", {}).setdefault("properties", {})
        if "target_type" not in props:
            props["target_type"] = copy.deepcopy(FIND_CHANGE_SURFACE_TARGET_TYPE_PROPERTY)
            applied.append((FIND_CHANGE_SURFACE_TOOL, "property", "target_type"))
        break
    return applied
