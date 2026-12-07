# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlays (eshu-hq/eshu#12319).

Re-applies the upstream eshu main contract updates that landed after the
pinned 21101490ed seed commit so re-rendering from 21101490ed seed facts
reproduces the committed tool_definitions.json and sweep_resolutions.json
byte-for-byte without dropping them:

- #12312 (list_advisory_evidence, eshu main 7962545e5c, PR #12331):
  declares detail (summary|handles|full), sets limit.default=10, appends
  the detail/limit summary sentence before the #61 selector sentence, and
  adds detail="summary" to the sweep resolution query.
- #12314 (search_file_content, eshu main a6962da317, PR #12337):
  declares group_by (enum ["repo_id"]) and order (enum ["ordered",
  "unordered"], default "ordered") and updates the opening description.
- #12315 (resolve_entity, eshu main b0ace498de, PR #12334):
  updates the tool description and type field description to document
  cloud_resource and find_infra_resources.

Every entry is conditional on the pre-#12319 state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

ADVISORY_EVIDENCE_PRE_12312_DESC = (
    "List source-only advisory evidence by CVE, advisory, package, repository, "
    "service, or workload. Repository/service/workload scopes derive advisory "
    "anchors from reducer-owned impact findings only; provider-alert-only rows "
    "are not promoted into owned vulnerability truth."
)

ADVISORY_EVIDENCE_12312_SENTENCE = (
    "Defaults to detail=summary (canonical IDs, counts, source/EPSS/KEV "
    "rollups, and disagreements) and limit=10; request detail=handles for "
    "bounded projected lists or detail=full for complete source records."
)

ADVISORY_EVIDENCE_DETAIL_PROPERTY = {
    "default": "summary",
    "description": (
        "Response detail projection: summary (default) returns canonical IDs, "
        "counts, source/EPSS/KEV rollups, and disagreements without bulky "
        "nested arrays; handles adds full EPSS/KEV, projected source handles, "
        "and 20-item-capped package/product/reference/fact handles; full "
        "returns complete EvidenceRow payloads."
    ),
    "enum": ["summary", "handles", "full"],
    "type": "string",
}

SEARCH_FILE_CONTENT_PRE_12314_PREFIX = (
    "Search indexed file content across repositories (substring match, "
    "ordered by repository then path)."
)

SEARCH_FILE_CONTENT_12314_PREFIX = (
    "Search indexed file content across repositories (substring match, "
    "ordered by repository then path by default). Pass group_by=\"repo_id\" "
    "(default limit 50, requires a trigram when unscoped) to prefilter and "
    "rank matching repositories by match_count before drilling into specific "
    "repo_ids, or pass order=\"unordered\" for a fast bounded trigram scan "
    "when deterministic order and cursor pagination are not needed."
)

SEARCH_FILE_CONTENT_GROUP_BY_PROPERTY = {
    "description": (
        "Optional aggregation mode. Use \"repo_id\" to prefilter matching "
        "repositories ordered by match_count DESC, repo_id ASC (default limit "
        "50) without returning file rows. Refused with cursor, "
        "order=\"unordered\", or unscoped non-trigram patterns."
    ),
    "enum": ["repo_id"],
    "type": "string",
}

SEARCH_FILE_CONTENT_ORDER_PROPERTY = {
    "default": "ordered",
    "description": (
        "Result ordering mode. \"ordered\" (default) keeps deterministic "
        "repo_id, relative_path order and cursor resume. \"unordered\" uses a "
        "fast bounded trigram scan with unspecified order; refused with "
        "cursor, offset > 0, or group_by=\"repo_id\"."
    ),
    "enum": ["ordered", "unordered"],
    "type": "string",
}

RESOLVE_ENTITY_PRE_12315_DESC = (
    "Resolve an exact case-sensitive entity name. Omitting type (and repo_id) "
    "runs a global search across every kind by exact name (repository, "
    "workload, package, and content entity) and returns one ranked list where "
    "each match carries its kind, canonical id, and next selector; names under "
    "3 characters are refused. A supplied type narrows the global lookup to "
    "that index. Repository, directory, and file types require repo_id. "
    "Canonical content-entity IDs keep their dedicated exact path."
)

RESOLVE_ENTITY_12315_DESC = (
    "Resolve an exact case-sensitive entity name (or exact/prefix "
    "cloud_resource identifier such as name, resource_id, ARN, or UID). "
    "Omitting type (and repo_id) runs a global search across every kind "
    "(repository, workload, package, cloud_resource, and content entity) and "
    "returns one ranked list where each match carries its kind, canonical id, "
    "and next selector; names under 3 characters are refused. A supplied type "
    "narrows the global lookup to that index (workload and cloud_resource use "
    "their authoritative graph paths). Use resolve_entity to turn a known "
    "name, ARN, or ID into a canonical handle; use find_infra_resources for "
    "broader free-text or filtered cloud/IaC inventory searches. Repository, "
    "directory, and file types require repo_id. Canonical content-entity IDs "
    "keep their dedicated exact path."
)

RESOLVE_ENTITY_PRE_12315_TYPE_DESC = (
    "Single entity type. Optional: omit it (with no repo_id) to search every "
    "kind by exact name; workload keeps its authoritative graph path."
)

RESOLVE_ENTITY_12315_TYPE_DESC = (
    "Single entity type (for example function, class, workload, or "
    "cloud_resource). Optional: omit it (with no repo_id) to search every "
    "kind; workload and cloud_resource use their authoritative graph paths."
)


PRE_12312_ADVISORY_SWEEP_QUERY_KEYS = frozenset({
    "advisory_id",
    "after_advisory_key",
    "cve_id",
    "limit",
    "package_id",
    "repository_id",
    "service_id",
    "source",
    "workload_id",
})


def apply_contract_parity_12319(definitions):
    """Re-apply post-21101490ed #12312/#12314/#12315 tool schema parity.

    Runs ahead of apply_edge_contract so the #61 selector sentence appends
    after the #12312 detail/limit sentence on list_advisory_evidence. Every
    overlay is gated strictly on the exact pre-#12319 seed text so future
    upstream rewordings pass through untouched.
    """
    applied = []
    by_name = {tool["name"]: tool for tool in definitions["registry_tools"]}

    advisory = by_name.get("list_advisory_evidence")
    if advisory is not None:
        if (
            ADVISORY_EVIDENCE_12312_SENTENCE not in advisory["description"]
            and ADVISORY_EVIDENCE_PRE_12312_DESC in advisory["description"]
        ):
            advisory["description"] = advisory["description"].replace(
                ADVISORY_EVIDENCE_PRE_12312_DESC,
                ADVISORY_EVIDENCE_PRE_12312_DESC + " " + ADVISORY_EVIDENCE_12312_SENTENCE,
                1,
            )
            applied.append(("list_advisory_evidence", "description", "detail=summary"))
            props = advisory["inputSchema"].setdefault("properties", {})
            if "detail" not in props:
                props["detail"] = copy.deepcopy(ADVISORY_EVIDENCE_DETAIL_PROPERTY)
                applied.append(("list_advisory_evidence", "property", "detail"))
            if isinstance(props.get("limit"), dict) and props["limit"].get("default") == 50:
                props["limit"]["default"] = 10
                applied.append(("list_advisory_evidence", "default", "limit=10"))

    search = by_name.get("search_file_content")
    if search is not None:
        if search["description"].startswith(SEARCH_FILE_CONTENT_PRE_12314_PREFIX):
            search["description"] = (
                SEARCH_FILE_CONTENT_12314_PREFIX
                + search["description"][len(SEARCH_FILE_CONTENT_PRE_12314_PREFIX):]
            )
            applied.append(("search_file_content", "description", "group_by/order"))
            props = search["inputSchema"].setdefault("properties", {})
            if "group_by" not in props:
                props["group_by"] = copy.deepcopy(SEARCH_FILE_CONTENT_GROUP_BY_PROPERTY)
                applied.append(("search_file_content", "property", "group_by"))
            if "order" not in props:
                props["order"] = copy.deepcopy(SEARCH_FILE_CONTENT_ORDER_PROPERTY)
                applied.append(("search_file_content", "property", "order"))

    resolve = by_name.get("resolve_entity")
    if resolve is not None:
        if resolve["description"] == RESOLVE_ENTITY_PRE_12315_DESC:
            resolve["description"] = RESOLVE_ENTITY_12315_DESC
            applied.append(("resolve_entity", "description", "cloud_resource"))
        props = resolve["inputSchema"].setdefault("properties", {})
        type_prop = props.get("type")
        if (
            isinstance(type_prop, dict)
            and type_prop.get("description") == RESOLVE_ENTITY_PRE_12315_TYPE_DESC
        ):
            type_prop["description"] = RESOLVE_ENTITY_12315_TYPE_DESC
            applied.append(("resolve_entity", "field", "type"))

    return applied


def apply_sweep_parity_12319(resolutions):
    """Re-apply #12312 detail=summary default onto exact pre-#12312 advisory sweep rows."""
    applied = []
    for row in resolutions.get("list_advisory_evidence", []):
        query = row.get("query")
        if (
            row.get("path") == "/api/v0/supply-chain/advisories/evidence"
            and isinstance(query, dict)
            and set(query.keys()) == PRE_12312_ADVISORY_SWEEP_QUERY_KEYS
        ):
            query["detail"] = "summary"
            applied.append(("list_advisory_evidence", "query", "detail=summary"))
    return applied
