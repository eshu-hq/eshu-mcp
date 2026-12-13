# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for Wave C query parity.

Covers `eshu-hq/eshu#12709`, `eshu-hq/eshu#12710`, and `eshu-hq/eshu#12711`
(all Part of `eshu-hq/eshu#12639`):

- `#12709` (`list_relationship_edges`, `POST /api/v0/relationships/edges`):
  adds optional `cursor` (opaque keyset pagination cursor returned as
  `next_cursor` from a previous page), rewrites the paging sentence to the
  `truncated`/`has_more`/`next_cursor` contract, documents repository-level
  `DEPENDS_ON` parity alongside workloads plus the `SATISFIED_BY` and
  `READS_REMOTE_STATE` verbs, and extends the `verb` examples. `verb` carries
  no closed enum in the served contract, so no enum changes.
- `#12710` (`list_indexed_repositories`, `GET /api/v0/repositories`): adds
  optional `org` (organization/owner prefix filter) and optional
  `include_stubs` (boolean, default `false`), and updates the tool
  description to document default stub exclusion.
- `#12711` (`get_ecosystem_dependency_graph`,
  `GET /api/v0/ecosystem/dependency-graph`): adds optional `org`, optional
  `include_stubs` (boolean, default `false`), optional `verbs` (array of up
  to 16 closed-enum relationship verbs), and optional `exclude_tools` (array
  of up to 32 `source_tool` extractor tokens), and updates the tool
  description to document the filters and `edges_truncated`.

Keeps `additionalProperties: false` on the closed ecosystem schema,
`required: []` where served, no top-level `anyOf`/`oneOf`, and no unsupported
`maxLength` keyword. Every mutation is conditional on its exact pre-overlay
state, so re-running over already-updated or future upstream seed facts is a
no-op.
"""

import copy

from parity_overlays_12697 import (
    ECOSYSTEM_DEP_GRAPH_TOOL,
    NEW_12697_PROPERTIES,
    POST_12697_DESC,
    POST_12697_SCOPE_DESC,
)

RELATIONSHIP_EDGES_TOOL = "list_relationship_edges"
INDEXED_REPOS_TOOL = "list_indexed_repositories"

PRE_RELATIONSHIP_EDGES_DESC = (
    "List a bounded slice of concrete typed graph edges for one relationship "
    "verb, each with source/target endpoints, evidence, and optional "
    "source_tool label. verb is required; source_tool narrows results to "
    "edges stamped by that tool (Tier-2 cross-repo verbs only \u2014 Tier-1 "
    "self-labeling and Tier-3 code verbs always return an empty slice for any "
    "source_tool filter). limit defaults to 50 and is capped at 200. "
    "truncated is set when more edges exist beyond the returned slice."
)

PRE_RELATIONSHIP_EDGES_VERB_DESC = (
    "Relationship verb from the catalog (e.g. DEPENDS_ON, DEPLOYS_FROM, "
    "USES_MODULE). Case-insensitive; normalized to upper-case."
)

PRE_RELATIONSHIP_EDGES_PROPS = frozenset({"limit", "source_tool", "verb"})

POST_RELATIONSHIP_EDGES_DESC = (
    "List a bounded slice of concrete typed graph edges for one relationship "
    "verb, each with source/target endpoints, evidence, and optional "
    "source_tool label. verb is required; source_tool narrows results to "
    "edges stamped by that tool (Tier-2 cross-repo verbs only \u2014 Tier-1 "
    "self-labeling and Tier-3 code verbs always return an empty slice for any "
    "source_tool filter). limit defaults to 50 and is capped at 200. "
    "truncated and has_more are set when more edges exist beyond the returned "
    "slice; pass next_cursor as cursor to read the next page. DEPENDS_ON "
    "spans both repository-level and workload-level source anchors; "
    "SATISFIED_BY and READS_REMOTE_STATE verbs are also served."
)

POST_RELATIONSHIP_EDGES_VERB_DESC = (
    "Relationship verb from the catalog (e.g. DEPENDS_ON, DEPLOYS_FROM, "
    "SATISFIED_BY, READS_REMOTE_STATE, USES_MODULE). Case-insensitive; "
    "normalized to upper-case."
)

NEW_12709_PROPERTIES = {
    "cursor": {
        "description": (
            "Opaque next_cursor token from the preceding page to continue "
            "keyset pagination for the same verb and source_tool."
        ),
        "type": "string",
    },
}

PRE_INDEXED_REPOS_DESC = (
    "List a bounded page of indexed repositories. For an exact "
    "indexed-repository count, use the authoritative total field, which is "
    "independent of page size; count is only the number of rows in the "
    "current page. Omit the name filter for the full inventory count: with "
    "name present total counts the filtered set. This tool is discovery "
    "(finding candidates from a partial name), not resolution: first hit is "
    "not identity, drill down with get_repository_stats. Full rows are for "
    "small limits; request compact (the default) for large pages such as "
    "limit=500. Cite list_indexed_repositories.total as the evidence source."
)

PRE_INDEXED_REPOS_PROPS = frozenset({"limit", "name", "offset", "projection"})

POST_INDEXED_REPOS_DESC = (
    "List a bounded page of indexed repositories. Unindexed stub and "
    "empty-name placeholder nodes are excluded by default; set "
    "include_stubs=true only for diagnostic inspection. For an exact "
    "indexed-repository count, use the authoritative total field, which is "
    "independent of page size; count is only the number of rows in the "
    "current page. Omit the name and org filters for the full inventory "
    "count: with name or org present total counts the filtered set. This tool "
    "is discovery (finding candidates from a partial name or organization), "
    "not resolution: first hit is not identity, drill down with "
    "get_repository_stats. Full rows are for small limits; request compact "
    "(the default) for large pages such as limit=500. Cite "
    "list_indexed_repositories.total as the evidence source."
)

NEW_12710_PROPERTIES = {
    "include_stubs": {
        "default": False,
        "description": (
            "When true, include unindexed stub and empty-name placeholder "
            "Repository nodes for diagnostic callers. Defaults to false "
            "(canonically indexed and retired named repositories only)."
        ),
        "type": "boolean",
    },
    "org": {
        "description": (
            "Optional case-insensitive organization/owner prefix filter "
            "matched against repo_slug (org/...) or remote_url before count "
            "and page. Empty or whitespace-only means absent. At most 200 "
            "characters."
        ),
        "type": "string",
    },
}

PRE_WAVE_C_ECOSYSTEM_DESC = POST_12697_DESC
PRE_WAVE_C_ECOSYSTEM_SCOPE_DESC = POST_12697_SCOPE_DESC
PRE_WAVE_C_ECOSYSTEM_PROPS = frozenset(
    {"scope", "match", "include_summaries"} | set(NEW_12697_PROPERTIES.keys())
)

POST_WAVE_C_ECOSYSTEM_DESC = (
    PRE_WAVE_C_ECOSYSTEM_DESC
    + " Optional org (organization/owner prefix) and include_stubs filters "
    + "scope the repository set before count and page (unindexed stub and "
    + "empty-name nodes stay excluded unless include_stubs is true); optional "
    + "verbs restricts returned edges to specific relationship verbs and "
    + "exclude_tools drops edges stamped by the named source_tool extractors. "
    + "edges_truncated is present and true only when an edge cap cut this "
    + "page's edge set."
)

NEW_12711_PROPERTIES = {
    "exclude_tools": {
        "description": (
            "Optional list of up to 32 source_tool extractor tokens whose "
            "edges are excluded (for example [\"kustomize\", \"helm\"])."
        ),
        "items": {"type": "string"},
        "maxItems": 32,
        "type": "array",
    },
    "include_stubs": {
        "default": False,
        "description": (
            "When true, include unindexed stub and empty-name placeholder "
            "repository nodes for diagnostic callers. Defaults to false "
            "(canonically indexed and retired named repositories only)."
        ),
        "type": "boolean",
    },
    "org": {
        "description": (
            "Optional case-insensitive organization/owner prefix filter "
            "matched against repo_slug (org/...) or remote_url before count "
            "and page. Empty or whitespace-only means absent. At most 200 "
            "characters."
        ),
        "type": "string",
    },
    "verbs": {
        "description": (
            "Optional list of up to 16 relationship verbs restricting "
            "returned edges to those verbs (for example [\"DEPENDS_ON\", "
            "\"SATISFIED_BY\"])."
        ),
        "items": {
            "enum": [
                "DEPENDS_ON",
                "DEPLOYS_FROM",
                "DISCOVERS_CONFIG_IN",
                "PROVISIONS_DEPENDENCY_FOR",
                "READS_CONFIG_FROM",
                "SATISFIED_BY",
                "USES_MODULE",
            ],
            "type": "string",
        },
        "maxItems": 16,
        "type": "array",
    },
}


def _tool_by_name(definitions, name):
    for tool in definitions.get("registry_tools", []):
        if isinstance(tool, dict) and tool.get("name") == name:
            return tool
    return None


def _apply_12709(definitions):
    """Apply #12709 cursor paging and verb parity to list_relationship_edges."""
    applied = []
    tool = _tool_by_name(definitions, RELATIONSHIP_EDGES_TOOL)
    if tool is None:
        return applied
    schema = tool.get("inputSchema")
    if not isinstance(schema, dict):
        return applied
    props = schema.get("properties")
    if not isinstance(props, dict):
        return applied

    # Pass future upstream definitions through untouched once they diverge from
    # the exact pre-#12709 3-property contract.
    is_pre_12709 = (
        tool.get("description") == PRE_RELATIONSHIP_EDGES_DESC
        and set(props.keys()) == set(PRE_RELATIONSHIP_EDGES_PROPS)
        and isinstance(props.get("verb"), dict)
        and props["verb"].get("description") == PRE_RELATIONSHIP_EDGES_VERB_DESC
        and schema.get("required") == ["verb"]
    )
    if not is_pre_12709:
        return applied

    tool["description"] = POST_RELATIONSHIP_EDGES_DESC
    applied.append((RELATIONSHIP_EDGES_TOOL, "description", "12709_cursor_and_verb_parity"))

    props["verb"]["description"] = POST_RELATIONSHIP_EDGES_VERB_DESC
    applied.append((RELATIONSHIP_EDGES_TOOL, "property_description", "verb"))

    for key, spec in sorted(NEW_12709_PROPERTIES.items()):
        props[key] = copy.deepcopy(spec)
        applied.append((RELATIONSHIP_EDGES_TOOL, "property", key))

    return applied


def _apply_12710(definitions):
    """Apply #12710 org and include_stubs to list_indexed_repositories."""
    applied = []
    tool = _tool_by_name(definitions, INDEXED_REPOS_TOOL)
    if tool is None:
        return applied
    schema = tool.get("inputSchema")
    if not isinstance(schema, dict):
        return applied
    props = schema.get("properties")
    if not isinstance(props, dict):
        return applied

    # Pass future upstream definitions through untouched once they diverge from
    # the exact pre-#12710 4-property contract.
    is_pre_12710 = (
        tool.get("description") == PRE_INDEXED_REPOS_DESC
        and set(props.keys()) == set(PRE_INDEXED_REPOS_PROPS)
        and schema.get("required") == []
    )
    if not is_pre_12710:
        return applied

    tool["description"] = POST_INDEXED_REPOS_DESC
    applied.append((INDEXED_REPOS_TOOL, "description", "12710_org_and_stub_filter"))

    for key, spec in sorted(NEW_12710_PROPERTIES.items()):
        props[key] = copy.deepcopy(spec)
        applied.append((INDEXED_REPOS_TOOL, "property", key))

    return applied


def _apply_12711(definitions):
    """Apply #12711 org, stub, verb, and extractor filters to get_ecosystem_dependency_graph."""
    applied = []
    tool = _tool_by_name(definitions, ECOSYSTEM_DEP_GRAPH_TOOL)
    if tool is None:
        return applied
    schema = tool.get("inputSchema")
    if not isinstance(schema, dict):
        return applied
    props = schema.get("properties")
    if not isinstance(props, dict):
        return applied

    # Pass future upstream definitions through untouched once they diverge from
    # the exact post-#12697 6-property contract.
    is_pre_wave_c = (
        tool.get("description") == PRE_WAVE_C_ECOSYSTEM_DESC
        and set(props.keys()) == set(PRE_WAVE_C_ECOSYSTEM_PROPS)
        and isinstance(props.get("scope"), dict)
        and props["scope"].get("description") == PRE_WAVE_C_ECOSYSTEM_SCOPE_DESC
    )
    if not is_pre_wave_c:
        return applied

    tool["description"] = POST_WAVE_C_ECOSYSTEM_DESC
    applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "description", "12711_graph_filters"))

    for key, spec in sorted(NEW_12711_PROPERTIES.items()):
        props[key] = copy.deepcopy(spec)
        applied.append((ECOSYSTEM_DEP_GRAPH_TOOL, "property", key))

    return applied


def apply_contract_parity_wave_c(definitions):
    """Apply Wave C query parity (#12709, #12710, #12711) to served definitions."""
    applied = []
    applied.extend(_apply_12709(definitions))
    applied.extend(_apply_12710(definitions))
    applied.extend(_apply_12711(definitions))
    return applied
