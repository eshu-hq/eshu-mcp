# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12459 (#12460 + #12463).

Mirrors two upstream MCP changes from epic eshu-hq/eshu#12459:

1. #12460 (`list_codeowners_ownership` -> `GET /api/v0/codeowners/ownership`):
   upgrades the description and inputSchema verbatim from
   `go/internal/mcp/code/owners/tools.go` (optional `repository_id`, bulk
   reads via `repository_ids` maxItems 100 / `owner_ref` /
   `after_repository_id`, catch-all `*`/`/*` co-owner precedence, and
   `default_owners`), removes `required: ["repository_id"]`, updates the
   curated example to `{}` (matching upstream `router.ExampleArguments`), and
   extends the default sweep query map to all 8 keys.
2. #12463 (`resolve_resource_owners` -> `POST /api/v0/ownership/resolve`):
   appends the batch resource-to-repository-and-CODEOWNERS resolution tool
   definition verbatim from `go/internal/mcp/ownership/tools.go`, its
   `{"resources": []}` example, its `router_catalog` row verbatim from
   `go/internal/ask/catalog/annotations_intents_iac_drift.go` and
   `annotations_tools.go`, and its default POST sweep row.

Every mutation is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

CODEOWNERS_TOOL = "list_codeowners_ownership"
RESOLVE_OWNERS_TOOL = "resolve_resource_owners"

NEW_TOOL_NAMES = (RESOLVE_OWNERS_TOOL,)

PRE_12459_CODEOWNERS_DESC = (
    "List a repository's CODEOWNERS rule-to-owner declarations (issue #5419 Phase 4) "
    "from the Phase 3 DECLARES_CODEOWNER graph edges, plus an effective_owner resolved "
    "by manifest-vs-codeowners precedence: a service-catalog manifest declaration with "
    "an exact or derived reducer outcome wins; otherwise the CODEOWNERS last-match-wins "
    "rule (the highest order_index rule) applies; otherwise effective_owner is empty."
)

POST_12459_CODEOWNERS_DESC = (
    "List CODEOWNERS rule-to-owner declarations from Phase 3 DECLARES_CODEOWNER graph "
    "edges. When repository_id (canonical ID, repository name, or org/repo slug) is "
    "supplied, returns that repository's keyset-paged rules plus effective_owner and "
    "default_owners resolved by manifest-vs-codeowners precedence (exact/derived "
    "service-catalog manifest wins; otherwise highest-order_index catch-all '*' or '/*' "
    "rule wins over narrower path overrides with all co-owners returned; falling back to "
    "the highest-order_index path rule only when no catch-all exists). When repository_id "
    "is omitted, performs a bounded cursor-paginated bulk read across repositories "
    "(optionally filtered by repository_ids and/or owner_ref)."
)

PRE_12459_CODEOWNERS_SCHEMA = {
    "properties": {
        "after_order_index": {
            "description": (
                "Keyset cursor order_index component from a prior next_cursor. "
                "Must be sent with after_pattern and after_ref."
            ),
            "type": "integer",
        },
        "after_pattern": {
            "description": (
                "Keyset cursor pattern component from a prior next_cursor. "
                "Must be sent with after_order_index and after_ref."
            ),
            "type": "string",
        },
        "after_ref": {
            "description": (
                "Keyset cursor owner_ref component from a prior next_cursor. "
                "Must be sent with after_order_index and after_pattern."
            ),
            "type": "string",
        },
        "limit": {
            "default": 50,
            "description": "Maximum ownership rows to return.",
            "maximum": 200,
            "minimum": 1,
            "type": "integer",
        },
        "repository_id": {
            "description": "Repository to anchor the read on.",
            "type": "string",
        },
    },
    "required": ["repository_id"],
    "type": "object",
}

POST_12459_CODEOWNERS_SCHEMA = {
    "properties": {
        "after_order_index": {
            "description": (
                "Single-repository keyset cursor order_index component from a prior "
                "next_cursor. Must be sent with after_pattern and after_ref when "
                "repository_id is set."
            ),
            "type": "integer",
        },
        "after_pattern": {
            "description": (
                "Single-repository keyset cursor pattern component from a prior "
                "next_cursor. Must be sent with after_order_index and after_ref when "
                "repository_id is set."
            ),
            "type": "string",
        },
        "after_ref": {
            "description": (
                "Single-repository keyset cursor owner_ref component from a prior "
                "next_cursor. Must be sent with after_order_index and after_pattern "
                "when repository_id is set."
            ),
            "type": "string",
        },
        "after_repository_id": {
            "description": (
                "Bulk-mode keyset cursor repository_id component from a prior "
                "next_cursor. Used only when repository_id is omitted."
            ),
            "type": "string",
        },
        "limit": {
            "default": 50,
            "description": (
                "Maximum ownership rows (single-repository mode) or repository "
                "summaries (bulk mode) to return."
            ),
            "maximum": 200,
            "minimum": 1,
            "type": "integer",
        },
        "owner_ref": {
            "description": (
                "Optional CodeownerTeam owner ref filter (for example @org/team) "
                "anchored on the CodeownerTeam.ref index for bulk reads. Cannot be "
                "combined with repository_id."
            ),
            "type": "string",
        },
        "repository_id": {
            "description": (
                "Optional repository selector (canonical ID, repository name, or "
                "org/repo slug) for a single-repository rule listing. Omit for "
                "bounded bulk reads."
            ),
            "type": "string",
        },
        "repository_ids": {
            "description": (
                "Optional list of repository selectors (canonical IDs, names, or "
                "org/repo slugs) for a bounded bulk CODEOWNERS summary read "
                "(max 100). Cannot be combined with repository_id."
            ),
            "items": {
                "type": "string",
            },
            "maxItems": 100,
            "type": "array",
        },
    },
    "type": "object",
}

PRE_12459_CODEOWNERS_EXAMPLE = {"repository_id": "<repository_id>"}

PRE_12459_CODEOWNERS_SWEEP_QUERY = {
    "after_order_index": "",
    "after_pattern": "",
    "after_ref": "",
    "limit": "5",
    "repository_id": "$REPO",
}

POST_12459_CODEOWNERS_SWEEP_QUERY = {
    "after_order_index": "",
    "after_pattern": "",
    "after_ref": "",
    "after_repository_id": "",
    "limit": "5",
    "owner_ref": "",
    "repository_id": "$REPO",
    "repository_ids": "",
}

RESOLVE_OWNERS_DEFINITION = {
    "description": (
        "Resolve 1 to 100 cloud resources (ARNs, CloudResource or OciRegistryRepository "
        "UIDs, ECR repository names, Lambda function names) or repository selectors "
        "(canonical IDs, names, or org/repo slugs) to their owning Git repositories and "
        "CODEOWNERS defaults/overrides in one bounded batch call. Strictly prefers exact "
        "provenance (Terraform state match/backend, owning_repo_id, BUILT_FROM, exact "
        "service catalog, direct repository match) over derived ownership "
        "(DERIVED_OWNED_BY, derived service catalog), fails closed as ambiguous with "
        "sorted bounded candidates on ties, and enforces scoped repository grants "
        "without cross-tenant leakage."
    ),
    "inputSchema": {
        "properties": {
            "resources": {
                "description": (
                    "1 to 100 resource selectors (AWS ARN, CloudResource/"
                    "OciRegistryRepository UID, ECR repository name, Lambda function "
                    "name, or repository ID/name/org-repo slug) to resolve in input "
                    "order."
                ),
                "items": {
                    "type": "string",
                },
                "maxItems": 100,
                "type": "array",
            },
        },
        "required": ["resources"],
        "type": "object",
    },
    "name": RESOLVE_OWNERS_TOOL,
}

RESOLVE_OWNERS_EXAMPLE = {"resources": []}

RESOLVE_OWNERS_ROUTER_CATALOG = {
    "canonical": False,
    "cost": "moderate",
    "intents": [
        "resolve resource owners",
        "who owns these ecr repositories or lambdas",
        "batch map cloud resources to repositories and codeowners",
        "vulnerability finding resource owners",
    ],
}

RESOLVE_OWNERS_SWEEP_ROW = {
    "arguments": {
        "resources": [
            "arn:aws:ecr:us-east-1:123456789012:repository/orders-api",
        ],
    },
    "body": {
        "resources": [
            "arn:aws:ecr:us-east-1:123456789012:repository/orders-api",
        ],
    },
    "label": "default",
    "method": "POST",
    "path": "/api/v0/ownership/resolve",
}


def apply_contract_parity_12459(definitions):
    """Apply #12460 CODEOWNERS bulk upgrade and append #12463 resolve_resource_owners."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    codeowners = by_name.get(CODEOWNERS_TOOL)
    if codeowners is not None:
        if codeowners.get("description") == PRE_12459_CODEOWNERS_DESC:
            codeowners["description"] = POST_12459_CODEOWNERS_DESC
            applied.append((CODEOWNERS_TOOL, "description", "12460_bulk_codeowners"))
        if codeowners.get("inputSchema") == PRE_12459_CODEOWNERS_SCHEMA:
            codeowners["inputSchema"] = copy.deepcopy(POST_12459_CODEOWNERS_SCHEMA)
            applied.append((CODEOWNERS_TOOL, "inputSchema", "12460_bulk_codeowners"))
        if examples.get(CODEOWNERS_TOOL) == PRE_12459_CODEOWNERS_EXAMPLE:
            examples[CODEOWNERS_TOOL] = {}
            applied.append((CODEOWNERS_TOOL, "example", "12460_optional_repo"))

    if RESOLVE_OWNERS_TOOL not in by_name:
        registry_tools.append(copy.deepcopy(RESOLVE_OWNERS_DEFINITION))
        applied.append((RESOLVE_OWNERS_TOOL, "registry_tool", "appended"))
        if RESOLVE_OWNERS_TOOL not in examples:
            examples[RESOLVE_OWNERS_TOOL] = copy.deepcopy(RESOLVE_OWNERS_EXAMPLE)
            applied.append((RESOLVE_OWNERS_TOOL, "example", "added"))
        if RESOLVE_OWNERS_TOOL not in router_catalog:
            router_catalog[RESOLVE_OWNERS_TOOL] = copy.deepcopy(RESOLVE_OWNERS_ROUTER_CATALOG)
            applied.append((RESOLVE_OWNERS_TOOL, "router_catalog", "added"))

    return applied


def apply_sweep_parity_12459(resolutions):
    """Update #12460 list_codeowners_ownership sweep query and add #12463 resolve_resource_owners."""
    applied = []
    co_rows = resolutions.get(CODEOWNERS_TOOL)
    if isinstance(co_rows, list) and co_rows:
        row = co_rows[0]
        if isinstance(row, dict) and row.get("query") == PRE_12459_CODEOWNERS_SWEEP_QUERY:
            row["query"] = copy.deepcopy(POST_12459_CODEOWNERS_SWEEP_QUERY)
            applied.append((CODEOWNERS_TOOL, "sweep_query", "12460_8_keys"))

    existing = resolutions.get(RESOLVE_OWNERS_TOOL)
    if not (isinstance(existing, list) and existing):
        resolutions[RESOLVE_OWNERS_TOOL] = [copy.deepcopy(RESOLVE_OWNERS_SWEEP_ROW)]
        applied.append((RESOLVE_OWNERS_TOOL, "sweep", RESOLVE_OWNERS_SWEEP_ROW["label"]))

    return applied
