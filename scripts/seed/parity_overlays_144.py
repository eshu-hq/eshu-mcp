# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#144.

Syncs the core MCP tool contracts merged between eshu c31b0a1dedcc and
2d6bff996b into the served MCP contract:

- `count_cloud_resources` (eshu#13059, `GET /api/v0/cloud/resources/summary`):
  adds `service_kind` to the `group_by` enum, adds the `include_catalog`
  boolean (default `false`), and aligns the description with core.
- Appends three read-only closed-world tools (225 -> 228):
  - `list_cloud_resource_types` -> `GET /api/v0/cloud/resource-types`
    (eshu#13059)
  - `list_cloud_resource_relationships` ->
    `GET /api/v0/cloud/resources/{id}/relationships` (eshu#13062)
  - `list_security_group_rules` -> `GET /api/v0/cloud/security-groups/rules`
    (eshu#13061)

New tool descriptions and property specs are verbatim copies of core
`go/internal/mcp/cloud/resource_tools.go` and
`go/internal/mcp/security/sg_rules_tools.go` at 2d6bff996b. The served
schemas add the universal `fields` projection property and close the
top-level object (`additionalProperties: false`), matching the other
appended eshu-mcp parity tools.

Every mutation is conditional on its exact pre-overlay state (or absence), so
re-running over already-updated or future upstream seed facts is a no-op.
"""

import copy

from parity_overlays_135 import UNIVERSAL_FIELDS_PROPERTY
from parity_overlays_141 import (
    COUNT_CLOUD_RESOURCES_TOOL,
    POST_141_COUNT_CLOUD_RESOURCES_DESC,
)

LIST_CLOUD_RESOURCE_TYPES_TOOL = "list_cloud_resource_types"
LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL = "list_cloud_resource_relationships"
LIST_SECURITY_GROUP_RULES_TOOL = "list_security_group_rules"

TOOL_NAMES = (
    LIST_CLOUD_RESOURCE_TYPES_TOOL,
    LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL,
    LIST_SECURITY_GROUP_RULES_TOOL,
)

PRE_144_COUNT_CLOUD_RESOURCES_DESC = POST_141_COUNT_CLOUD_RESOURCES_DESC
POST_144_COUNT_CLOUD_RESOURCES_DESC = (
    "Return grouped counts of cloud provider resources via GET /api/v0/cloud/resources/summary without paging individual rows. "
    "Supports group_by in {resource_type (default), provider, service_kind, account_id, region, management_origin} and optional filters provider, resource_type, region, account_id, service_kind, state, management_origin, owning_repo_id, attributes, attribute_prefix, and q. "
    "With include_catalog=true and group_by resource_type, service_kind, or provider, supported-type catalog zero-count entries merge over the full observed group set before paging."
)

PRE_144_GROUP_BY_PROPERTY = {
    "default": "resource_type",
    "description": "Grouping dimension: resource_type (default), provider, account_id, region, or management_origin.",
    "enum": ["resource_type", "provider", "account_id", "region", "management_origin"],
    "type": "string",
}
POST_144_GROUP_BY_PROPERTY = {
    "default": "resource_type",
    "description": "Grouping dimension: resource_type (default), provider, service_kind, account_id, region, or management_origin.",
    "enum": ["resource_type", "provider", "service_kind", "account_id", "region", "management_origin"],
    "type": "string",
}

COUNT_CLOUD_RESOURCES_NEW_PROPERTIES = {
    "include_catalog": {
        "default": False,
        "description": "Merge supported-type catalog zero-count entries (resource_type, service_kind, or provider groupings only).",
        "type": "boolean",
    },
}

PRE_144_COUNT_CLOUD_RESOURCES_INTENTS = [
    "count cloud resources",
    "cloud resource summary by type account region",
    "how many ec2 rds s3 resources",
    "cloud resources grouped by management origin",
]
POST_144_COUNT_CLOUD_RESOURCES_INTENTS = [
    *PRE_144_COUNT_CLOUD_RESOURCES_INTENTS,
    "count cloud resources by service kind",
]

EXPOSURE_CLASSES = [
    "public_any",
    "public_specific",
    "rfc1918",
    "link_local",
    "private_other",
    "unknown",
]

DEFINITIONS = {
    LIST_CLOUD_RESOURCE_TYPES_TOOL: {
        "description": (
            "List supported cloud resource types merged with observed active counts via GET /api/v0/cloud/resource-types (bounded, filterable, keyset-paged). "
            "Returns every catalog-listed (provider, service_kind, resource_type) triple with its grant-enforced observed count and supported flag, plus grouped rollups by provider and service_kind. "
            "With include_catalog=false, only observed non-zero types are returned. "
            "Follow next_cursor.after_provider, next_cursor.after_service_kind, and next_cursor.after_resource_type to page."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Cloud account, project, or subscription identifier filter for observed counts.",
                    "type": "string",
                },
                "after_provider": {
                    "description": "Keyset continuation cursor: provider from the previous page's next_cursor. Must be paired with after_service_kind and after_resource_type.",
                    "type": "string",
                },
                "after_resource_type": {
                    "description": "Keyset continuation cursor: resource_type from the previous page's next_cursor.",
                    "type": "string",
                },
                "after_service_kind": {
                    "description": "Keyset continuation cursor: service_kind from the previous page's next_cursor.",
                    "type": "string",
                },
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "include_catalog": {
                    "default": True,
                    "description": "Merge supported-type catalog zero-count entries over the observed set.",
                    "type": "boolean",
                },
                "limit": {
                    "default": 100,
                    "description": "Maximum types to return per page.",
                    "maximum": 500,
                    "minimum": 1,
                    "type": "integer",
                },
                "management_origin": {
                    "description": "IaC management origin filter for observed counts: declared, applied, or observed.",
                    "enum": ["declared", "applied", "observed"],
                    "type": "string",
                },
                "project_id": {
                    "description": "GCP project ID filter (binds provider=gcp and account_id=project_id).",
                    "type": "string",
                },
                "provider": {
                    "description": "Cloud collector provider filter (for example aws, cloudflare).",
                    "type": "string",
                },
                "region": {
                    "description": "Cloud region filter for observed counts (for example us-east-1).",
                    "type": "string",
                },
                "service_kind": {
                    "description": "Collector service kind filter (for example ec2, dns, waf).",
                    "type": "string",
                },
                "subscription_id": {
                    "description": "Azure subscription ID filter (binds provider=azure and account_id=subscription_id).",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": LIST_CLOUD_RESOURCE_TYPES_TOOL,
        "title": "List Cloud Resource Types",
    },
    LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL: {
        "description": (
            "List bounded, keyset-paginated 1-hop inbound and outbound graph relationships for a cloud resource anchored by canonical uid, arn, or resource_id via GET /api/v0/cloud/resources/{id}/relationships. "
            "Filter by direction (inbound, outbound, both), relationship_type (case-insensitive, e.g. ALLOWS_INGRESS, ALLOWS_EGRESS, CAN_PERFORM, AWS_ec2_network_interface_uses_security_group), target_type (e.g. aws_ec2_security_group, SecurityGroupRule, aws_iam_role, IAMWildcardScope), and optional account_id. "
            "Emits only allowlisted non-secret edge and neighbor attributes; private CIDRs and redacted CidrBlock UIDs are omitted in favor of exposure_class."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {
                    "description": "Optional cloud account ID to disambiguate bare resource_id lookups.",
                    "type": "string",
                },
                "cursor": {
                    "description": "Opaque keyset continuation cursor from the previous page's next_cursor.",
                    "type": "string",
                },
                "direction": {
                    "default": "both",
                    "description": "Traversal direction relative to the target resource: inbound, outbound, or both (default).",
                    "enum": ["inbound", "outbound", "both"],
                    "type": "string",
                },
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "id": {
                    "description": "Cloud resource identifier (canonical uid, arn, or provider resource_id).",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum relationships to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "relationship_type": {
                    "description": "Optional relationship verb filter (case-insensitive, e.g. ALLOWS_INGRESS, CAN_PERFORM, AWS_ec2_network_interface_uses_security_group).",
                    "type": "string",
                },
                "target_type": {
                    "description": "Optional neighbor resource_type or graph label filter (case-insensitive, e.g. aws_ec2_security_group, SecurityGroupRule, aws_iam_role).",
                    "type": "string",
                },
            },
            "required": ["id"],
            "type": "object",
        },
        "name": LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL,
        "title": "List Cloud Resource Relationships",
    },
    LIST_SECURITY_GROUP_RULES_TOOL: {
        "description": (
            "List structured AWS security-group ingress/egress rules with public-exposure classification via GET /api/v0/cloud/security-groups/rules. "
            "Supports account_id, region, vpc_id, security_group_id, security_group_name, direction, protocol, port-range, peer_kind, public_only/is_public and exposure_class filters with bounded deterministic pagination (limit default 50, max 200). "
            "Private CIDRs are redacted; only public CIDRs are returned raw alongside cidr_scope/exposure_class and is_public."
        ),
        "inputSchema": {
            "additionalProperties": False,
            "properties": {
                "account_id": {"description": "Optional AWS account ID filter.", "type": "string"},
                "cidr_scope": {
                    "description": "Alias for exposure_class.",
                    "enum": list(EXPOSURE_CLASSES),
                    "type": "string",
                },
                "cursor": {
                    "description": "Optional opaque keyset pagination cursor (next_cursor) returned by a prior page.",
                    "type": "string",
                },
                "direction": {
                    "description": "Optional rule direction filter.",
                    "enum": ["ingress", "egress"],
                    "type": "string",
                },
                "exposure_class": {
                    "description": "Optional CIDR exposure class filter.",
                    "enum": list(EXPOSURE_CLASSES),
                    "type": "string",
                },
                "fields": copy.deepcopy(UNIVERSAL_FIELDS_PROPERTY),
                "is_public": {"description": "Optional public-exposure filter.", "type": "boolean"},
                "limit": {
                    "default": 50,
                    "description": "Maximum rules returned per page (1..200, default 50).",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "peer_kind": {
                    "description": "Optional peer kind filter.",
                    "enum": ["cidr", "security_group", "prefix_list"],
                    "type": "string",
                },
                "port": {
                    "description": "Optional port matched against the rule from_port..to_port range or all-ports rules.",
                    "maximum": 65535,
                    "minimum": 0,
                    "type": "integer",
                },
                "protocol": {
                    "description": "Optional IP protocol filter (for example tcp, udp, -1).",
                    "type": "string",
                },
                "public_only": {
                    "description": "When true, return only publicly exposed CIDR rules.",
                    "type": "boolean",
                },
                "region": {"description": "Optional AWS region filter.", "type": "string"},
                "security_group_id": {
                    "description": "Optional security group ID (sg-*) or UID filter.",
                    "type": "string",
                },
                "security_group_name": {
                    "description": "Optional security group name filter.",
                    "type": "string",
                },
                "vpc_id": {
                    "description": "Optional VPC ID filter (resolved via the security-group-in-VPC edge).",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": LIST_SECURITY_GROUP_RULES_TOOL,
        "title": "List Security Group Rules",
    },
}

EXAMPLES = {
    LIST_CLOUD_RESOURCE_TYPES_TOOL: {},
    LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL: {},
    LIST_SECURITY_GROUP_RULES_TOOL: {},
}

ROUTER_CATALOG = {
    LIST_CLOUD_RESOURCE_TYPES_TOOL: {
        "canonical": False,
        "cost": "low",
        "intents": [
            "list supported cloud resource types",
            "which cloud resource types does eshu support",
            "cloud resource type catalog with observed counts",
            "supported aws and cloudflare service kinds",
        ],
    },
    LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "cloud resource relationships",
            "what is connected to this cloud resource",
            "inbound and outbound relationships for aws resource arn",
            "which network interfaces use this security group",
            "what can this iam role perform",
        ],
    },
    LIST_SECURITY_GROUP_RULES_TOOL: {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list security group rules",
            "security groups open to the internet",
            "which security groups allow port 22 from anywhere",
            "public ingress rules by port and cidr exposure",
        ],
    },
}

SWEEP_ROWS = {
    LIST_CLOUD_RESOURCE_TYPES_TOOL: {
        "arguments": {
            "limit": 5,
            "provider": "aws",
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/cloud/resource-types",
        "query": {
            "limit": "5",
            "provider": "aws",
        },
    },
    LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL: {
        "arguments": {
            "direction": "both",
            "id": "aws:123456789012:us-east-1:aws_ec2_security_group:sg-demo",
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/cloud/resources/aws:123456789012:us-east-1:aws_ec2_security_group:sg-demo/relationships",
        "query": {
            "direction": "both",
            "limit": "5",
        },
    },
    LIST_SECURITY_GROUP_RULES_TOOL: {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/cloud/security-groups/rules",
        "query": {
            "limit": "5",
        },
    },
}


def apply_contract_parity_144(definitions):
    """Apply #144 count_cloud_resources catalog grouping and the three new cloud/security tools."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    count = by_name.get(COUNT_CLOUD_RESOURCES_TOOL)
    if count is not None:
        if count.get("description") == PRE_144_COUNT_CLOUD_RESOURCES_DESC:
            count["description"] = POST_144_COUNT_CLOUD_RESOURCES_DESC
            applied.append((COUNT_CLOUD_RESOURCES_TOOL, "description", "144_catalog_grouping"))
        props = count.setdefault("inputSchema", {}).setdefault("properties", {})
        if props.get("group_by") == PRE_144_GROUP_BY_PROPERTY:
            props["group_by"] = copy.deepcopy(POST_144_GROUP_BY_PROPERTY)
            applied.append((COUNT_CLOUD_RESOURCES_TOOL, "property", "group_by"))
        for key, spec in sorted(COUNT_CLOUD_RESOURCES_NEW_PROPERTIES.items()):
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append((COUNT_CLOUD_RESOURCES_TOOL, "property", key))
        cat_row = router_catalog.get(COUNT_CLOUD_RESOURCES_TOOL)
        if isinstance(cat_row, dict) and cat_row.get("intents") == PRE_144_COUNT_CLOUD_RESOURCES_INTENTS:
            cat_row["intents"] = list(POST_144_COUNT_CLOUD_RESOURCES_INTENTS)
            applied.append((COUNT_CLOUD_RESOURCES_TOOL, "router_catalog", "intents"))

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

    return applied


def apply_sweep_parity_144(resolutions):
    """Add the #144 default sweep rows when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
