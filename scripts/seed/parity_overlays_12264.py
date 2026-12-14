# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12264 (Wave 3B Goal 5 MCP parity).

Mirrors the upstream MCP changes landed at eshu#12264 (PR #12830, commit
dabf57564bb7e3415a5b1db1487d9668d99fd208):

1. Appends four 1:1 read-model/search tools in upstream ReadOnlyTools order:
   - list_vault_inventory -> GET /api/v0/vault/inventory
   - list_work_items      -> GET /api/v0/work-items
   - get_work_item_detail -> GET /api/v0/work-items/{work_item_key}
   - search_documentation -> GET /api/v0/documentation/search
2. Adds new filter properties to seven existing tools verbatim from upstream:
   - list_secrets_iam_identity_trust_chains: vault_role, vault_mount,
     vault_policy, kv_path, capability
   - list_secrets_iam_secret_access_paths: vault_role, vault_mount,
     vault_policy, kv_path, capability
   - list_cloud_resource_inventory: resource_type, region, q
   - list_cloud_resources: project_id, subscription_id
   - count_cloud_resources: project_id, subscription_id
   - list_documentation_facts: source_system, space_key, document_class
   - list_documentation_findings: source_system, space_key, document_class

Definitions, examples, router catalog rows (cost, canonical flag, intents),
and default sweep rows are verbatim from eshu at dabf57564bb7:
go/internal/mcp/access/posture/tools.go,
go/internal/mcp/tools_work_item.go,
go/internal/mcp/documentation/tools.go,
go/internal/mcp/cloud/{inventory_tools,resource_tools}.go,
go/internal/ask/catalog/annotations_{tools,intents_iac_drift,intents_supply}.go,
and go/internal/mcp/testdata/catalog_sweep_args.json.
Titles come from the #110 humanizer like every other tool. Every mutation is
conditional on its pre-overlay state, so re-running over already-updated or
future upstream seed facts is a no-op.
"""

import copy

TOOL_NAMES = (
    "list_vault_inventory",
    "list_work_items",
    "get_work_item_detail",
    "search_documentation",
)

DEFINITIONS = {
    "get_work_item_detail": {
        "description": "Get one Jira work item detail record from work_items_current by work_item_key (including linked repositories, sanitized external links, issue links, subtasks, labels, components, and epic/parent hierarchy). Assignee and reporter identity are never returned.",
        "inputSchema": {
            "properties": {
                "provider": {
                    "description": "Optional provider qualifier (for example jira).",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Optional scope qualifier when the same key exists in multiple scopes.",
                    "type": "string",
                },
                "work_item_key": {
                    "description": "Work-item key such as PLAT-101.",
                    "type": "string",
                },
            },
            "required": ["work_item_key"],
            "type": "object",
        },
        "name": "get_work_item_detail",
    },
    "list_vault_inventory": {
        "description": "List bounded, cursor-paged HashiCorp Vault structural inventory objects (auth mounts, auth roles, ACL policies, secret engine mounts, KV metadata paths, and identity entities/aliases/groups) from vault_inventory_current. Never exposes secret values, tokens, leases, credentials, raw IAM ARNs, or ServiceAccount names.",
        "inputSchema": {
            "properties": {
                "capability": {
                    "description": "Optional Vault ACL capability filter (for example read, list).",
                    "type": "string",
                },
                "cursor": {
                    "description": "Opaque continuation cursor from the previous page's next_cursor.",
                    "type": "string",
                },
                "entity_kind": {
                    "description": "Optional Vault structural entity kind filter.",
                    "enum": [
                        "auth_mount",
                        "auth_role",
                        "acl_policy",
                        "secret_engine_mount",
                        "kv_metadata",
                        "identity_entity",
                        "identity_alias",
                        "identity_group",
                    ],
                    "type": "string",
                },
                "kv_path": {
                    "description": "Optional Vault KV metadata path filter.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum rows to return (1-200).",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "mount_path": {
                    "description": "Optional Vault mount path filter.",
                    "type": "string",
                },
                "namespace": {
                    "description": "Optional Vault namespace filter.",
                    "type": "string",
                },
                "policy_name": {
                    "description": "Optional Vault ACL policy name filter.",
                    "type": "string",
                },
                "role_name": {
                    "description": "Optional Vault auth role name filter.",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Vault collector scope ID (required for scoped tokens).",
                    "type": "string",
                },
                "vault_cluster_id": {
                    "description": "Optional Vault cluster identifier filter.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_vault_inventory",
    },
    "list_work_items": {
        "description": "List bounded, cursor-paged Jira work items from the indexed work_items_current read model by project, status, issue type, priority, epic, sprint, label, component, linked repository, or full-text search query. Assignee and reporter identity are never returned.",
        "inputSchema": {
            "properties": {
                "component": {
                    "description": "Optional exact component filter.",
                    "type": "string",
                },
                "cursor": {
                    "description": "Opaque continuation cursor from the previous page's next_cursor.",
                    "type": "string",
                },
                "epic_key": {
                    "description": "Optional parent epic work-item key filter.",
                    "type": "string",
                },
                "issue_type": {
                    "description": "Optional issue type filter (for example Epic, Story, Bug).",
                    "type": "string",
                },
                "label": {
                    "description": "Optional exact label filter.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum work items to return (1-200).",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "linked_repository_id": {
                    "description": "Optional canonical linked repository id filter.",
                    "type": "string",
                },
                "priority": {
                    "description": "Optional priority filter.",
                    "type": "string",
                },
                "project_key": {
                    "description": "Optional Jira project key filter.",
                    "type": "string",
                },
                "provider": {
                    "description": "Optional work-item provider filter (for example jira).",
                    "type": "string",
                },
                "q": {
                    "description": "Optional full-text search over summary and work_item_key.",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Optional Jira collector scope id.",
                    "type": "string",
                },
                "sprint_name": {
                    "description": "Optional sprint name filter.",
                    "type": "string",
                },
                "sprint_state": {
                    "description": "Optional sprint state filter (for example active, closed).",
                    "type": "string",
                },
                "status": {
                    "description": "Optional workflow status filter.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_work_items",
    },
    "search_documentation": {
        "description": "Search collected documentation documents and sections (Confluence runbooks, ADRs, architecture docs, git docs) with bounded pagination and optional source_system, space_key, document_class, repository, or service filters.",
        "inputSchema": {
            "properties": {
                "cursor": {
                    "type": "string",
                },
                "document_class": {
                    "description": "Optional document class filter (for example runbook, adr, architecture, general).",
                    "type": "string",
                },
                "document_id": {
                    "type": "string",
                },
                "fact_kind": {
                    "description": "Optional documentation fact kind or shorthand (source, document, section, link, entity_mention, claim_candidate).",
                    "type": "string",
                },
                "generation_id": {
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "q": {
                    "description": "Case-insensitive search text over document title, section heading, section content, source display name, and target URI.",
                    "type": "string",
                },
                "repo": {
                    "type": "string",
                },
                "scope_id": {
                    "type": "string",
                },
                "section_id": {
                    "type": "string",
                },
                "service_id": {
                    "type": "string",
                },
                "source_id": {
                    "type": "string",
                },
                "source_system": {
                    "description": "Optional documentation source system filter (for example confluence or git).",
                    "type": "string",
                },
                "space_key": {
                    "description": "Optional Confluence space or documentation project key filter.",
                    "type": "string",
                },
                "target_id": {
                    "type": "string",
                },
                "target_kind": {
                    "type": "string",
                },
                "updated_since": {
                    "description": "Only return documentation observed at or after this RFC3339 timestamp.",
                    "type": "string",
                },
            },
            "required": [],
            "type": "object",
        },
        "name": "search_documentation",
    },
}

EXAMPLES = {
    "get_work_item_detail": {
        "work_item_key": "<work_item_key>",
    },
    "list_vault_inventory": {},
    "list_work_items": {},
    "search_documentation": {},
}

ROUTER_CATALOG = {
    "get_work_item_detail": {
        "canonical": False,
        "cost": "low",
        "intents": [
            "get jira work item detail",
            "inspect jira issue by key",
            "jira ticket links and subtasks",
            "work item hierarchy",
        ],
    },
    "list_vault_inventory": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "vault inventory",
            "vault auth roles and policies",
            "vault kv metadata paths",
            "vault mounts and capabilities",
        ],
    },
    "list_work_items": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list jira work items",
            "search jira tickets",
            "work items by epic or sprint",
            "issues linked to repository",
        ],
    },
    "search_documentation": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "search documentation",
            "find confluence runbook",
            "search adr docs",
            "documentation by space or class",
        ],
    },
}

SWEEP_ROWS = {
    "get_work_item_detail": {
        "arguments": {
            "work_item_key": "PLAT-1",
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/work-items/PLAT-1",
        "query": {},
    },
    "list_vault_inventory": {
        "arguments": {
            "limit": 5,
            "scope_id": "scope:vault:default",
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/vault/inventory",
        "query": {
            "limit": "5",
            "scope_id": "scope:vault:default",
        },
    },
    "list_work_items": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/work-items",
        "query": {
            "limit": "5",
        },
    },
    "search_documentation": {
        "arguments": {
            "limit": 5,
            "q": "runbook",
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/documentation/search",
        "query": {
            "limit": "5",
            "q": "runbook",
        },
    },
}

EXISTING_TOOL_PROPERTY_ADDITIONS = {
    "list_secrets_iam_identity_trust_chains": {
        "capability": {
            "description": "Optional Vault ACL capability filter (for example read, list).",
            "type": "string",
        },
        "kv_path": {
            "description": "Optional structural Vault KV metadata path filter.",
            "type": "string",
        },
        "vault_mount": {
            "description": "Optional structural Vault auth mount path filter.",
            "type": "string",
        },
        "vault_policy": {
            "description": "Optional structural Vault ACL policy name filter.",
            "type": "string",
        },
        "vault_role": {
            "description": "Optional structural Vault auth role name filter.",
            "type": "string",
        },
    },
    "list_secrets_iam_secret_access_paths": {
        "capability": {
            "description": "Optional Vault ACL capability filter (for example read, list).",
            "type": "string",
        },
        "kv_path": {
            "description": "Optional structural Vault KV metadata path filter.",
            "type": "string",
        },
        "vault_mount": {
            "description": "Optional structural Vault secret engine mount path filter.",
            "type": "string",
        },
        "vault_policy": {
            "description": "Optional structural Vault ACL policy name filter.",
            "type": "string",
        },
        "vault_role": {
            "description": "Optional structural Vault auth role name filter.",
            "type": "string",
        },
    },
    "list_cloud_resource_inventory": {
        "q": {
            "description": "Optional case-insensitive substring search over cloud_resource_uid, resource_type, provider, account_id, region/location, and name.",
            "type": "string",
        },
        "region": {
            "description": "Optional cloud region or GCP location filter (for example us-central1, us-east-1).",
            "type": "string",
        },
        "resource_type": {
            "description": "Optional canonical cloud resource type filter (for example gcp_cloud_run_service, aws_s3_bucket).",
            "type": "string",
        },
    },
    "list_cloud_resources": {
        "project_id": {
            "description": "GCP project ID filter (binds provider=gcp and account_id=project_id).",
            "type": "string",
        },
        "subscription_id": {
            "description": "Azure subscription ID filter (binds provider=azure and account_id=subscription_id).",
            "type": "string",
        },
    },
    "count_cloud_resources": {
        "project_id": {
            "description": "GCP project ID filter (binds provider=gcp and account_id=project_id).",
            "type": "string",
        },
        "subscription_id": {
            "description": "Azure subscription ID filter (binds provider=azure and account_id=subscription_id).",
            "type": "string",
        },
    },
    "list_documentation_facts": {
        "document_class": {
            "description": "Optional document class filter (for example runbook, adr, architecture, general).",
            "type": "string",
        },
        "source_system": {
            "description": "Optional documentation source system filter (for example confluence or git).",
            "type": "string",
        },
        "space_key": {
            "description": "Optional Confluence space or documentation project key filter.",
            "type": "string",
        },
    },
    "list_documentation_findings": {
        "document_class": {
            "description": "Optional document class filter (for example runbook, adr, architecture, general).",
            "type": "string",
        },
        "source_system": {
            "description": "Optional documentation source system filter (for example confluence or git).",
            "type": "string",
        },
        "space_key": {
            "description": "Optional Confluence space or documentation project key filter.",
            "type": "string",
        },
    },
}


EXISTING_TOOL_SELECTOR_SENTENCE_UPDATES = {
    "list_secrets_iam_identity_trust_chains": (
        "Provide at least one of scope_id, chain_id, workload_object_id, "
        "service_account_join_key, or iam_role_fingerprint; calls with none "
        "are rejected.",
        "Provide at least one of scope_id, chain_id, workload_object_id, "
        "service_account_join_key, iam_role_fingerprint, vault_role, "
        "vault_mount, vault_policy, or kv_path; capability is filter-only; "
        "calls with none are rejected.",
    ),
    "list_secrets_iam_secret_access_paths": (
        "Provide at least one of scope_id, path_id, chain_id, or "
        "vault_mount_join_key; calls with none are rejected.",
        "Provide at least one of scope_id, path_id, chain_id, "
        "vault_mount_join_key, vault_role, vault_mount, vault_policy, or "
        "kv_path; capability is filter-only; calls with none are rejected.",
    ),
}


def apply_contract_parity_12264(definitions):
    """Apply #12264 new tools, filter property additions, and Vault selector sentences when absent."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    for tool_name, new_props in EXISTING_TOOL_PROPERTY_ADDITIONS.items():
        tool = by_name.get(tool_name)
        if not isinstance(tool, dict):
            continue
        schema = tool.get("inputSchema")
        if not isinstance(schema, dict):
            continue
        props = schema.get("properties")
        if not isinstance(props, dict):
            continue
        for prop_name, prop_schema in new_props.items():
            if prop_name in props:
                continue
            props[prop_name] = copy.deepcopy(prop_schema)
            applied.append((tool_name, "property", prop_name))

    for tool_name, (old_sentence, new_sentence) in EXISTING_TOOL_SELECTOR_SENTENCE_UPDATES.items():
        tool = by_name.get(tool_name)
        if not isinstance(tool, dict):
            continue
        desc = tool.get("description")
        if not isinstance(desc, str):
            continue
        if old_sentence in desc and new_sentence not in desc:
            tool["description"] = desc.replace(old_sentence, new_sentence, 1)
            applied.append((tool_name, "description", "selector_sentence"))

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


def apply_sweep_parity_12264(resolutions):
    """Add the #12264 default sweep rows when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
