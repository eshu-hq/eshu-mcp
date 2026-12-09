# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for #12426 (live Kubernetes reads).

Mirrors the three live Kubernetes object tools upstream eshu serves since
eshu-hq/eshu#12232 (eshu main 4d6507d663, PR #12425):

- list_kubernetes_resources  -> GET /api/v0/kubernetes/resources
- count_kubernetes_resources -> GET /api/v0/kubernetes/resources/summary
- get_kubernetes_topology    -> GET /api/v0/kubernetes/topology/{object_id}

Definitions (descriptions and input schemas) are verbatim from
go/internal/mcp/kubernetes/live_tools.go at 4d6507d663, including the
open-world schemas (upstream declares no additionalProperties on them).
Router catalog rows carry upstream's cost (moderate), non-canonical flag,
and intents verbatim from go/internal/ask/catalog/annotations_intents_iac_drift.go
at 4d6507d663; internal/router/kubernetes_live_discovery_test.go proves they
already rank these tools top-5 for EKS, pod, deployment, service, ingress,
topology, and CRD phrasing, so no local intent divergence is needed.
Sweep rows are the upstream catalog_sweep_args.json default cases resolved
through the ported routes.

The tools append at registration positions 184..186 (after
list_security_findings) rather than upstream's census slots after
list_kubernetes_correlations, matching how every post-pin tool has landed.
Every entry is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

LIST_TOOL_NAME = "list_kubernetes_resources"
COUNT_TOOL_NAME = "count_kubernetes_resources"
TOPOLOGY_TOOL_NAME = "get_kubernetes_topology"
TOOL_NAMES = (LIST_TOOL_NAME, COUNT_TOOL_NAME, TOPOLOGY_TOOL_NAME)


def _str(description):
    return {"description": description, "type": "string"}


def _live_filter_properties():
    return {
        "cluster_id": _str("Cluster ID of the live objects."),
        "namespace": _str("Kubernetes namespace."),
        "kind": _str("Kubernetes kind such as Deployment, Pod, Service, or Ingress."),
        "q": _str("Case-insensitive substring of the object name; at least 3 characters."),
        "label": _str("One label selector in key=value form."),
        "image_ref": _str("Container image reference the object runs."),
        "service_account": _str("Service account the object runs as."),
        "node_name": _str("Node the object is scheduled on."),
        "workload_id": _str("Owning workload object ID."),
        "environment": _str("Environment the cluster belongs to."),
        "repo_id": _str(
            "Repository whose GitOps applications deploy the objects; resolved through the graph."
        ),
    }


def _live_limit_property(description):
    return {
        "default": 50,
        "description": description,
        "maximum": 200,
        "minimum": 1,
        "type": "integer",
    }


def _list_definition():
    props = _live_filter_properties()
    props["cursor"] = _str("next_cursor from a truncated page; only valid with the same filters.")
    props["limit"] = _live_limit_property("Maximum live objects to return.")
    return {
        "description": (
            "List live Kubernetes objects observed by the live collector, filtered by cluster, "
            "namespace, kind, name substring, label, image, service account, node, workload, "
            "environment, or deploying repository. Pages with an opaque cursor."
        ),
        "inputSchema": {"properties": props, "type": "object"},
        "name": LIST_TOOL_NAME,
    }


def _count_definition():
    props = _live_filter_properties()
    props["group_by"] = {
        "description": "Column to count live objects by.",
        "enum": ["cluster", "namespace", "kind", "environment", "node_instance_type"],
        "type": "string",
    }
    props["limit"] = _live_limit_property("Maximum buckets to return.")
    return {
        "description": (
            "Count live Kubernetes objects grouped by cluster, namespace, kind, environment, or "
            "node instance type, with freshness from the latest observation."
        ),
        "inputSchema": {"properties": props, "required": ["group_by"], "type": "object"},
        "name": COUNT_TOOL_NAME,
    }


def _topology_definition():
    return {
        "description": (
            "Get the bounded graph neighborhood of one live Kubernetes object: namespace, "
            "ownership, exposure, storage, secrets, and GitOps sections, each capped and "
            "grant-filtered."
        ),
        "inputSchema": {
            "properties": {
                "cluster_id": _str(
                    "Cluster ID; required when the object ID exists in more than one cluster."
                ),
                "object_id": _str("Live object ID emitted by the Kubernetes live collector."),
            },
            "required": ["object_id"],
            "type": "object",
        },
        "name": TOPOLOGY_TOOL_NAME,
    }


DEFINITIONS = {
    LIST_TOOL_NAME: _list_definition(),
    COUNT_TOOL_NAME: _count_definition(),
    TOPOLOGY_TOOL_NAME: _topology_definition(),
}

UPSTREAM_INTENTS = {
    LIST_TOOL_NAME: [
        "list live kubernetes objects",
        "pods on node",
        "live kubernetes resources in namespace",
        "what is running in the cluster",
    ],
    COUNT_TOOL_NAME: [
        "count kubernetes objects by kind",
        "how many pods per namespace",
        "kubernetes inventory summary",
    ],
    TOPOLOGY_TOOL_NAME: [
        "kubernetes object topology",
        "what does this pod connect to",
        "service ingress and secrets for a workload",
    ],
}

ROUTER_CATALOG = {
    name: {
        "canonical": False,
        "cost": "moderate",
        "intents": list(UPSTREAM_INTENTS[name]),
    }
    for name in TOOL_NAMES
}

SWEEP_ROWS = {
    LIST_TOOL_NAME: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/kubernetes/resources",
        "query": {"limit": "5"},
    },
    COUNT_TOOL_NAME: {
        "arguments": {"group_by": "kind", "limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/kubernetes/resources/summary",
        "query": {"group_by": "kind", "limit": "5"},
    },
    TOPOLOGY_TOOL_NAME: {
        "arguments": {"object_id": "sweep-missing-object"},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/kubernetes/topology/sweep-missing-object",
        "query": {},
    },
}


def apply_contract_parity_12426(definitions):
    """Append the three #12426 live Kubernetes tools, examples, and catalog rows when absent."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    present = {
        tool["name"]
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})
    for name in TOOL_NAMES:
        if name in present:
            continue
        registry_tools.append(copy.deepcopy(DEFINITIONS[name]))
        applied.append((name, "registry_tool", "appended"))
        if name not in examples:
            examples[name] = {}
            applied.append((name, "example", "added"))
        if name not in router_catalog:
            router_catalog[name] = copy.deepcopy(ROUTER_CATALOG[name])
            applied.append((name, "router_catalog", "added"))
    return applied


def apply_sweep_parity_12426(resolutions):
    """Add the #12426 default sweep rows for the three live Kubernetes tools when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
