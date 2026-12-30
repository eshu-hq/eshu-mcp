# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#13588 (analyze_code_relationships entity_id).

Syncs the MCP schema and sweep-resolution contract for `analyze_code_relationships`:

- `analyze_code_relationships`: updates `inputSchema.properties.entity_id.description`
  to document that exact `entity_id` is forwarded on relationship-story query types
  (`find_callers`, `find_callees`, `find_all_callers`, `find_all_callees`,
  `find_cross_repo_callers`, `find_cross_repo_callees`, `find_importers`,
  `find_cross_repo_importers`, `class_hierarchy`, `cross_repo_class_hierarchy`,
  `overrides`, `cross_repo_overrides`) as well as route query types, matching the
  tool description and `internal/dispatch/relationships/code_routes.go`.
- `sweep_resolutions.json`: adds `"entity_id": ""` to the `analyze_code_relationships`
  `find_callers` story sweep body so `TestRoutesMatchSeed` and
  `TestResolveSweepMatchesSeed` stay byte-identical with dispatch.

Every mutation is conditional on its exact pre-overlay state (or absence),
so re-running over already-updated or future upstream seed facts is a no-op.
"""

ANALYZE_CODE_RELATIONSHIPS_TOOL = "analyze_code_relationships"

PRE_13588_ENTITY_ID_DESC = (
    "Optional exact code entity ID for who_modifies, module_deps, variable_scope, "
    "find_complexity, find_functions_by_argument, and find_functions_by_decorator "
    "queries; takes precedence over target, which those query types resolve as an "
    "entity name."
)
POST_13588_ENTITY_ID_DESC = (
    "Optional exact code entity ID for relationship-story (find_callers, "
    "find_callees, find_all_callers, find_all_callees, find_cross_repo_callers, "
    "find_cross_repo_callees, find_importers, find_cross_repo_importers, "
    "class_hierarchy, cross_repo_class_hierarchy, overrides, cross_repo_overrides) "
    "and route (who_modifies, module_deps, variable_scope, find_complexity, "
    "find_functions_by_argument, find_functions_by_decorator) queries; takes "
    "precedence over target when provided."
)


def apply_contract_parity_13588(definitions):
    """Apply #13588 schema description update for analyze_code_relationships.entity_id."""
    applied = []
    for tool in definitions.get("registry_tools", []):
        if not isinstance(tool, dict) or tool.get("name") != ANALYZE_CODE_RELATIONSHIPS_TOOL:
            continue
        props = tool.setdefault("inputSchema", {}).setdefault("properties", {})
        entity_prop = props.get("entity_id")
        if isinstance(entity_prop, dict) and entity_prop.get("description") == PRE_13588_ENTITY_ID_DESC:
            entity_prop["description"] = POST_13588_ENTITY_ID_DESC
            applied.append((ANALYZE_CODE_RELATIONSHIPS_TOOL, "property_description", "entity_id"))
        break
    return applied


def apply_sweep_parity_13588(resolutions):
    """Add entity_id to analyze_code_relationships story sweep resolution body."""
    applied = []
    rows = resolutions.get(ANALYZE_CODE_RELATIONSHIPS_TOOL)
    if not isinstance(rows, list):
        return applied
    for row in rows:
        if not isinstance(row, dict):
            continue
        body = row.get("body")
        if (
            row.get("path") == "/api/v0/code/relationships/story"
            and isinstance(body, dict)
            and "entity_id" not in body
        ):
            args = row.get("arguments")
            entity_id = ""
            if isinstance(args, dict) and isinstance(args.get("entity_id"), str):
                entity_id = args["entity_id"]
            body["entity_id"] = entity_id
            applied.append((ANALYZE_CODE_RELATIONSHIPS_TOOL, "sweep", row.get("label", "default")))
    return applied
