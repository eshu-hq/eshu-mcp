# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#141 (Wave 12 of eshu#12979).

Syncs the merged core Wave 1-2 contracts into the served MCP schemas:

- `search_file_content` (eshu#12975): adds `include_lockfiles` (boolean,
  default false), `language`, and `path_prefix`, and documents the
  lockfile exclusion on unscoped grouped/unordered calls.
- `search_entity_content` (eshu#12975): adds `order`, `budget_ms`, and
  `include_lockfiles` (boolean, default false), and aligns the reply cap
  sentence with the core 64 KiB dispatch budget.
- `list_cloud_resources` / `count_cloud_resources` (eshu#12976): adds
  `attributes` and `attribute_prefix` object filters, expands `q` to
  allowlisted attribute values (minimum 3 characters), and adds the
  summary `offset` group paging property.
- `list_ci_cd_deployments` (eshu#12974): aligns the provider example with
  `github_actions` and documents collector_readiness, deployment_coverage,
  and list_ci_cd_runs recommended-next-call hints on anchored pages.

Every mutation is conditional on its exact pre-overlay state (or absence),
so re-running over already-updated or future upstream seed facts is a no-op.
No tools are added or removed, so no sweep rows change.
"""

import copy

SEARCH_FILE_CONTENT_TOOL = "search_file_content"
SEARCH_ENTITY_CONTENT_TOOL = "search_entity_content"
LIST_CLOUD_RESOURCES_TOOL = "list_cloud_resources"
COUNT_CLOUD_RESOURCES_TOOL = "count_cloud_resources"
LIST_CI_CD_DEPLOYMENTS_TOOL = "list_ci_cd_deployments"

PRE_141_SEARCH_FILE_CONTENT_DESC = (
    'Search indexed file content across repositories (substring match, ordered by repository then path by default). '
    'Pass group_by="repo_id" (default limit 50, requires a trigram when unscoped) to prefilter and rank matching repositories by match_count before drilling into specific repo_ids, '
    'or pass order="unordered" for a fast bounded trigram scan when deterministic order and cursor pagination are not needed. '
    'A call with no repo_ids runs inside a work budget (2000 ms by default): when the budget ends before the page is proven complete, the reply is still a success with truncated=true, truth.level=partial, and a partial object (reason, rows_scanned_in_order, rows_matched, cursor, budget_ms, elapsed_ms, overrun_ms, progressed, hint). '
    'The rows returned are an ordered prefix of the exact answer. '
    'To continue, pass partial.cursor as cursor and offset = max(0, offset - rows_matched), but only while partial.progressed is true: progressed=false means the call scanned nothing inside the budget and resuming repeats the same request, so scope with repo_ids, raise budget_ms for this request (100..10000), or stop, and bound any resume loop. '
    'Omitted budget_ms uses the configured server budget; budget_ms on scoped searches is refused. '
    'To get an exact answer, add repo_ids to scope the search; find candidate repositories first with `list_indexed_repositories` (`name` filter). '
    'Search rows carry match_snippet (a bounded excerpt around the first match; it may start or end mid-token) and match_line (the 1-based line: exact or absent, never approximate); either field is absent when its derivation does not apply. '
    'Use get_file_lines for wider context. '
    'documents_not_searched names how many documents no completed statement read on an unscoped reply (0 on an exact page; -1 when the count itself was cancelled and the number is unknown, never zero); documents_not_searched_state labels it in-band as exact, partial, or unknown. '
    'Scoped searches and search_entity_content carry neither field. '
    'A file is indexed only if it matched a parser-registry name, prefix, extension, or documentation format, or is a .gitmodules or CODEOWNERS file. '
    'Dotfiles are not hidden: .eslintrc.js and .github/workflows/ci.yml are indexed; extensionless names with no registry entry, such as .env, are not. '
    'A file not found may simply not be indexed, or may be gitignored, in .eshuignore, in a default-pruned directory (for example node_modules, vendor, dist, or build; the full set is under Default skips in the .eshuignore reference, eshuignore.md#default-skips), have an ignored extension, be generated, or be a symlink whose target fails admission (it leaves the repository, sits in a skipped path, dangles or loops, or is a different file kind).'
)

POST_141_SEARCH_FILE_CONTENT_DESC = PRE_141_SEARCH_FILE_CONTENT_DESC.replace(
    "carry neither field. A file is indexed only if",
    'carry neither field. Unscoped group_by and order="unordered" calls exclude lockfiles and files over 262144 bytes by default (truth.omissions says so); pass include_lockfiles=true to search them, and language or path_prefix to narrow unscoped or grouped calls. A file is indexed only if',
    1,
)

PRE_141_SEARCH_ENTITY_CONTENT_DESC = (
    "Search cached entity source snippets across repositories (default 10 rows). "
    "Each row's source_cache is clipped to 4,096 bytes and a clipped row carries source_cache_clipped; the response reports source_cache_clip_bytes and source_cache_clipped_rows. "
    "A docstring is clipped to 512 bytes the same way (docstring_clipped, docstring_total_bytes, docstring_clip_bytes, docstring_clipped_rows). "
    "Use get_entity_content with the row's entity_id for the full body and docstring. "
    "A call with no repo_ids runs inside a work budget (2000 ms by default): when the budget ends before the page is proven complete, the reply is still a success with truncated=true, truth.level=partial, and a partial object (reason, rows_scanned_in_order, rows_matched, cursor, budget_ms, elapsed_ms, overrun_ms, progressed, hint). "
    "The rows returned are an ordered prefix of the exact answer. "
    "To continue, pass partial.cursor as cursor and offset = max(0, offset - rows_matched), but only while partial.progressed is true: progressed=false means the call scanned nothing inside the budget and resuming repeats the same request, so scope with repo_ids, ask the operator to raise the server budget, or stop, and bound any resume loop. "
    "To get an exact answer, add repo_ids to scope the search; find candidate repositories first with `list_indexed_repositories` (`name` filter). "
    "A reply is capped at 262,144 bytes (256 KiB). "
    "Rows carry up to several KiB each, so a limit near 200 can exceed the cap: the reply is then a page of whole rows with truncated=true, budget_page, and next_offset; pass next_offset as offset to read the remainder. "
    "A reply can carry both partial and next_offset when the cap trimmed a partial page. "
    "Then page with next_offset first, keeping the same cursor; follow partial.cursor only from a reply without budget_page, because partial.rows_matched also counts the rows the cap trimmed and resuming from partial.cursor would skip them. "
    "A budget_page without next_offset has reached the 10,000 offset cap: repeat the call with a limit no larger than budget_page.rows_returned."
)

POST_141_SEARCH_ENTITY_CONTENT_DESC = PRE_141_SEARCH_ENTITY_CONTENT_DESC.replace(
    "capped at 262,144 bytes (256 KiB)",
    "capped at 65,536 bytes (64 KiB) by default",
    1,
)

PRE_141_ENTITY_LIMIT_PROPERTY = {
    "default": 10,
    "description": "Maximum search results to return; the 262,144-byte reply cap can return fewer rows with next_offset",
    "maximum": 200,
    "minimum": 1,
    "type": "integer",
}
POST_141_ENTITY_LIMIT_PROPERTY = {
    "default": 10,
    "description": "Maximum search results to return; the 65,536-byte reply cap can return fewer rows with next_offset",
    "maximum": 200,
    "minimum": 1,
    "type": "integer",
}

PRE_141_LIST_CLOUD_RESOURCES_DESC = (
    "List cloud provider resources from the authoritative graph and active Postgres facts (bounded, filterable, keyset-paged via GET /api/v0/cloud/resources). "
    "Filter by provider, resource_type (e.g. aws_ec2_instance, aws_rds_db_instance, aws_s3_bucket, aws_ecs_service, aws_lambda_function), region, account_id, service_kind, state, management_origin (declared/applied/observed), owning_repo_id, or free-text q. "
    "Returns IaC ownership metadata (management_origin, owning_repo_id, terraform_state_address) and non-secret allowlisted per-type attributes (EC2: instance_type/vpc_id/ami_id/subnet_id; RDS: engine/engine_version/vpc_id/multi_az; S3: versioning_status/block_public_access_all/encryption; ECS: cluster_arn/launch_type/task_definition_arn; Lambda: runtime/package_type/vpc_id/image_uri). "
    "Follow next_cursor.after_resource_type and next_cursor.after_id to page."
)

POST_141_LIST_CLOUD_RESOURCES_DESC = PRE_141_LIST_CLOUD_RESOURCES_DESC.replace(
    "owning_repo_id, or free-text q.",
    'owning_repo_id, attributes (exact non-secret allowlisted attribute containment, e.g. {"runtime": "nodejs26.x"}), attribute_prefix (case-insensitive prefix match on allowlisted attributes, e.g. {"runtime": "nodejs26"}), or free-text q (matches scalar fields and allowlisted attribute values).',
    1,
)

PRE_141_COUNT_CLOUD_RESOURCES_DESC = (
    "Return grouped counts of cloud provider resources via GET /api/v0/cloud/resources/summary without paging individual rows. "
    "Supports group_by in {resource_type (default), provider, account_id, region, management_origin} and optional filters provider, resource_type, region, account_id, service_kind, state, management_origin, owning_repo_id, and q."
)

POST_141_COUNT_CLOUD_RESOURCES_DESC = PRE_141_COUNT_CLOUD_RESOURCES_DESC.replace(
    "owning_repo_id, and q.",
    "owning_repo_id, attributes, attribute_prefix, and q.",
    1,
)

PRE_141_LIST_CI_CD_DEPLOYMENTS_DESC = (
    "List current-state CI/CD deployments from the indexed cicd_deployments_current read model, ordered newest first by provider_created_at then (scope_id, provider, deployment_id) with cursor pagination. "
    "Filter by repository_id, environment, commit_sha, branch, status, provider, or scope_id."
)

POST_141_LIST_CI_CD_DEPLOYMENTS_DESC = PRE_141_LIST_CI_CD_DEPLOYMENTS_DESC + (
    " Rows are provider Deployments API objects only: workflows that deploy through a CLI step without a GitHub environment never appear here, so use list_ci_cd_runs for workflow-run deploy evidence. "
    "An empty first page anchored by repository_id or scope_id carries collector_readiness, a deployment_coverage block (whether workflow runs exist and active collector warnings such as deployment_permission_denied), and a list_ci_cd_runs recommended_next_calls entry when the anchor has workflow runs."
)

PRE_141_CLOUD_Q_PROPERTY = {
    "description": "Case-insensitive substring search across name, id, arn, resource_type, service_name, service_kind, region, account_id, and state.",
    "type": "string",
}
POST_141_CLOUD_Q_PROPERTY = {
    "description": "Case-insensitive substring search (minimum 3 characters) across name, id, arn, resource_type, service_name, service_kind, region, account_id, state, and allowlisted attribute values.",
    "minLength": 3,
    "type": "string",
}

PRE_141_PROVIDER_PROPERTY = {
    "description": "Optional CI/CD provider filter such as github.",
    "type": "string",
}
POST_141_PROVIDER_PROPERTY = {
    "description": "Optional CI/CD provider filter such as github_actions (the provider token ci.deployment_event facts carry).",
    "type": "string",
}

SEARCH_FILE_CONTENT_NEW_PROPERTIES = {
    "include_lockfiles": {
        "default": False,
        "description": 'Unscoped fast paths (group_by and order="unordered") exclude lockfiles and files over 262144 bytes by default through a source-only partial index, disclosed in truth.omissions. Pass true to search them through the full index (slower on lockfile-heavy corpora). Explicit false is the default on every shape and is a no-op without a truth.omissions entry where nothing is excluded.',
        "type": "boolean",
    },
    "language": {
        "description": 'Optional exact stored-language filter (for example "go") for unscoped and grouped file search.',
        "type": "string",
    },
    "path_prefix": {
        "description": 'Optional relative_path prefix filter (for example "src/") for unscoped and grouped file search.',
        "type": "string",
    },
}

SEARCH_ENTITY_CONTENT_NEW_PROPERTIES = {
    "budget_ms": {
        "description": "Optional per-request work budget in milliseconds for an entity search with no repository filter; omitted uses the configured server budget. Refused on scoped searches.",
        "maximum": 10000,
        "minimum": 100,
        "type": "integer",
    },
    "include_lockfiles": {
        "default": False,
        "description": "Unscoped entity search excludes lockfile entity rows (for example package-lock.json variables) by default through a partial index, disclosed in truth.omissions. Pass true to search them through the full index. Explicit false is the default on every shape and is a no-op without a truth.omissions entry on scoped and rank_cursor searches.",
        "type": "boolean",
    },
    "order": {
        "default": "ordered",
        "description": 'Result ordering mode. "unordered" uses a fast bounded trigram scan with unspecified order on unscoped search; refused with cursor, offset > 0, or rank_cursor.',
        "enum": ["ordered", "unordered"],
        "type": "string",
    },
}

CLOUD_ATTRIBUTE_PROPERTIES = {
    "attributes": {
        "description": 'Exact non-secret allowlisted attribute containment filter (for example {"runtime": "nodejs26.x"} or {"multi_az": true}).',
        "type": "object",
    },
    "attribute_prefix": {
        "description": 'Case-insensitive prefix filter over allowlisted non-secret attribute keys (for example {"runtime": "nodejs26"}).',
        "type": "object",
    },
}

COUNT_CLOUD_RESOURCES_NEW_PROPERTIES = {
    **CLOUD_ATTRIBUTE_PROPERTIES,
    "offset": {
        "default": 0,
        "description": "Zero-based group offset for deterministic continuation (0..10000, default 0).",
        "maximum": 10000,
        "minimum": 0,
        "type": "integer",
    },
}


def _apply_description(tool, pre, post, applied, label):
    if tool.get("description") == pre:
        tool["description"] = post
        applied.append((label, "description", "141_wave12"))


def _add_properties(tool, new_properties, applied, label):
    props = tool.setdefault("inputSchema", {}).setdefault("properties", {})
    for key, spec in sorted(new_properties.items()):
        if key not in props:
            props[key] = copy.deepcopy(spec)
            applied.append((label, "property", key))


def _replace_property(tool, key, pre, post, applied, label):
    props = tool.setdefault("inputSchema", {}).setdefault("properties", {})
    if props.get(key) == pre:
        props[key] = copy.deepcopy(post)
        applied.append((label, "property", key))


def apply_contract_parity_141(definitions):
    """Apply #141 Wave 12 content-search, cloud-attribute, and CI/CD schema parity."""
    applied = []
    by_name = {
        tool["name"]: tool
        for tool in definitions.get("registry_tools", [])
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }

    tool = by_name.get(SEARCH_FILE_CONTENT_TOOL)
    if tool is not None:
        _apply_description(tool, PRE_141_SEARCH_FILE_CONTENT_DESC,
                           POST_141_SEARCH_FILE_CONTENT_DESC, applied,
                           SEARCH_FILE_CONTENT_TOOL)
        _add_properties(tool, SEARCH_FILE_CONTENT_NEW_PROPERTIES, applied,
                        SEARCH_FILE_CONTENT_TOOL)

    tool = by_name.get(SEARCH_ENTITY_CONTENT_TOOL)
    if tool is not None:
        _apply_description(tool, PRE_141_SEARCH_ENTITY_CONTENT_DESC,
                           POST_141_SEARCH_ENTITY_CONTENT_DESC, applied,
                           SEARCH_ENTITY_CONTENT_TOOL)
        _add_properties(tool, SEARCH_ENTITY_CONTENT_NEW_PROPERTIES, applied,
                        SEARCH_ENTITY_CONTENT_TOOL)
        _replace_property(tool, "limit", PRE_141_ENTITY_LIMIT_PROPERTY,
                          POST_141_ENTITY_LIMIT_PROPERTY, applied,
                          SEARCH_ENTITY_CONTENT_TOOL)

    tool = by_name.get(LIST_CLOUD_RESOURCES_TOOL)
    if tool is not None:
        _apply_description(tool, PRE_141_LIST_CLOUD_RESOURCES_DESC,
                           POST_141_LIST_CLOUD_RESOURCES_DESC, applied,
                           LIST_CLOUD_RESOURCES_TOOL)
        _add_properties(tool, CLOUD_ATTRIBUTE_PROPERTIES, applied,
                        LIST_CLOUD_RESOURCES_TOOL)
        _replace_property(tool, "q", PRE_141_CLOUD_Q_PROPERTY,
                          POST_141_CLOUD_Q_PROPERTY, applied,
                          LIST_CLOUD_RESOURCES_TOOL)

    tool = by_name.get(COUNT_CLOUD_RESOURCES_TOOL)
    if tool is not None:
        _apply_description(tool, PRE_141_COUNT_CLOUD_RESOURCES_DESC,
                           POST_141_COUNT_CLOUD_RESOURCES_DESC, applied,
                           COUNT_CLOUD_RESOURCES_TOOL)
        _add_properties(tool, COUNT_CLOUD_RESOURCES_NEW_PROPERTIES, applied,
                        COUNT_CLOUD_RESOURCES_TOOL)
        _replace_property(tool, "q", PRE_141_CLOUD_Q_PROPERTY,
                          POST_141_CLOUD_Q_PROPERTY, applied,
                          COUNT_CLOUD_RESOURCES_TOOL)

    tool = by_name.get(LIST_CI_CD_DEPLOYMENTS_TOOL)
    if tool is not None:
        _apply_description(tool, PRE_141_LIST_CI_CD_DEPLOYMENTS_DESC,
                           POST_141_LIST_CI_CD_DEPLOYMENTS_DESC, applied,
                           LIST_CI_CD_DEPLOYMENTS_TOOL)
        _replace_property(tool, "provider", PRE_141_PROVIDER_PROPERTY,
                          POST_141_PROVIDER_PROPERTY, applied,
                          LIST_CI_CD_DEPLOYMENTS_TOOL)

    return applied
