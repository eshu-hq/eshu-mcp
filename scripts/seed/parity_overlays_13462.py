# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#13462 (MCP query fixes).

Syncs three MCP tool schema and sweep-resolution fixes:

- `trace_deployment_chain`: adds optional `workload_id` and `service_id`
  string properties, relaxes `required` from `["service_name"]` to `[]`
  (no top-level `anyOf`/`oneOf`; multi-selector enforcement lives in
  `internal/dispatch/resolve.go`), and documents the selector contract in
  the description.
- `trace_resource_to_code`: lowers `max_depth` default from `8` to `3`
  (with `maximum: 20`) and updates the default sweep resolution body from
  `max_depth: 8` to `max_depth: 3`.
- `count_kubernetes_resources`: adds optional `offset` integer property
  (`minimum: 0`, `maximum: 10000`, `default: 0`) matching the forwarded
  `offset` query parameter.

Every mutation is conditional on its exact pre-overlay state (or absence),
so re-running over already-updated or future upstream seed facts is a no-op.
"""

import copy

TRACE_DEPLOYMENT_CHAIN_TOOL = "trace_deployment_chain"
TRACE_RESOURCE_TO_CODE_TOOL = "trace_resource_to_code"
COUNT_KUBERNETES_RESOURCES_TOOL = "count_kubernetes_resources"

PRE_13462_TRACE_DEPLOYMENT_CHAIN_DESC = (
    "Trace the full deployment chain for a service across ArgoCD Applications and ApplicationSets."
)
POST_13462_TRACE_DEPLOYMENT_CHAIN_DESC = (
    PRE_13462_TRACE_DEPLOYMENT_CHAIN_DESC
    + " Provide at least one of service_name, workload_id, or service_id; calls with none are rejected."
)

TRACE_DEPLOYMENT_CHAIN_NEW_PROPERTIES = {
    "service_id": {
        "description": "Canonical service ID to trace when service_name is not used.",
        "type": "string",
    },
    "workload_id": {
        "description": "Canonical workload ID to trace when service_name is not used.",
        "type": "string",
    },
}

PRE_13462_MAX_DEPTH_PROPERTY = {
    "default": 8,
    "description": "Maximum traversal depth",
    "type": "integer",
}
POST_13462_MAX_DEPTH_PROPERTY = {
    "default": 3,
    "description": "Maximum traversal depth",
    "maximum": 20,
    "type": "integer",
}

COUNT_KUBERNETES_OFFSET_PROPERTY = {
    "default": 0,
    "description": "Zero-based bucket offset for deterministic pagination (0..10000, default 0).",
    "maximum": 10000,
    "minimum": 0,
    "type": "integer",
}


def apply_contract_parity_13462(definitions):
    """Apply #13462 schema updates for trace_deployment_chain, trace_resource_to_code, and count_kubernetes_resources."""
    applied = []
    by_name = {
        tool["name"]: tool
        for tool in definitions.get("registry_tools", [])
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }

    deploy_tool = by_name.get(TRACE_DEPLOYMENT_CHAIN_TOOL)
    if deploy_tool is not None:
        if deploy_tool.get("description") == PRE_13462_TRACE_DEPLOYMENT_CHAIN_DESC:
            deploy_tool["description"] = POST_13462_TRACE_DEPLOYMENT_CHAIN_DESC
            applied.append((TRACE_DEPLOYMENT_CHAIN_TOOL, "description", "13462_selectors"))
        schema = deploy_tool.setdefault("inputSchema", {})
        props = schema.setdefault("properties", {})
        for key, spec in sorted(TRACE_DEPLOYMENT_CHAIN_NEW_PROPERTIES.items()):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append((TRACE_DEPLOYMENT_CHAIN_TOOL, "property", key))
        if schema.get("required") == ["service_name"]:
            schema["required"] = []
            applied.append((TRACE_DEPLOYMENT_CHAIN_TOOL, "required", []))

    trace_tool = by_name.get(TRACE_RESOURCE_TO_CODE_TOOL)
    if trace_tool is not None:
        props = trace_tool.setdefault("inputSchema", {}).setdefault("properties", {})
        if props.get("max_depth") == PRE_13462_MAX_DEPTH_PROPERTY:
            props["max_depth"] = copy.deepcopy(POST_13462_MAX_DEPTH_PROPERTY)
            applied.append((TRACE_RESOURCE_TO_CODE_TOOL, "property", "max_depth"))

    k8s_count_tool = by_name.get(COUNT_KUBERNETES_RESOURCES_TOOL)
    if k8s_count_tool is not None:
        props = k8s_count_tool.setdefault("inputSchema", {}).setdefault("properties", {})
        if "offset" not in props:
            props["offset"] = copy.deepcopy(COUNT_KUBERNETES_OFFSET_PROPERTY)
            applied.append((COUNT_KUBERNETES_RESOURCES_TOOL, "property", "offset"))

    return applied


def apply_sweep_parity_13462(resolutions):
    """Update trace_resource_to_code default sweep resolution max_depth from 8 to 3."""
    applied = []
    rows = resolutions.get(TRACE_RESOURCE_TO_CODE_TOOL)
    if not isinstance(rows, list):
        return applied
    for row in rows:
        if not isinstance(row, dict):
            continue
        args = row.get("arguments")
        body = row.get("body")
        if (
            isinstance(args, dict)
            and "max_depth" not in args
            and isinstance(body, dict)
            and body.get("max_depth") == 8
        ):
            body["max_depth"] = 3
            applied.append((TRACE_RESOURCE_TO_CODE_TOOL, "sweep", row.get("label", "default")))
    return applied
