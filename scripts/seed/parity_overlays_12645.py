# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12645 (Wave 2-B of eshu#12639).

Appends `get_repo_working_context` (`GET /api/v0/repositories/{repo_id}/working-context`)
at 0-based position 206 (206 -> 207 tools) after the #12458 Wave 3 tools:

- Closed-world inputSchema (`additionalProperties: false`) with required `repo_id`
  and optional `environment` (canonical alias filter narrowing only the environments
  section). No top-level `anyOf`/`oneOf` and no unsupported `maxLength` keyword.
- Curated example (`{"repo_id": "<repo_id>"}`), low-cost `router_catalog` row, and
  default GET sweep resolution row.

Every mutation is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

WORKING_CONTEXT_TOOL = "get_repo_working_context"

NEW_TOOL_NAMES = (WORKING_CONTEXT_TOOL,)

WORKING_CONTEXT_DEFINITION = {
    "description": (
        "Get a strictly bounded (<10 KB) working context for one repository, safe even for "
        "hub repositories with hundreds of dependents. Returns the repository's GitOps "
        "controllers, Crossplane platform providers and consumers, CI/CD dependencies, "
        "package and Terraform dependencies, other_relationships_count, canonical "
        "environments, reverse_dependents_count with sample, deterministic change-impact "
        "risk_tier (low, medium, high, critical) with risk_signals, and budget metadata. "
        "Accepts a repository selector (canonical ID, name, repo slug, or indexed path). "
        "Optional environment narrows only the environments section (accepting canonical "
        "aliases such as production->prod); relationship sections, reverse_dependents_count, "
        "and risk_signals stay repository-wide. Prefer this over get_repo_story or "
        "get_repo_context when inspecting hub repositories or needing compact blast-radius "
        "and relationship context."
    ),
    "inputSchema": {
        "additionalProperties": False,
        "properties": {
            "environment": {
                "description": (
                    "Optional environment filter (at most 128 characters), resolved through "
                    "the canonical environment alias contract (for example production -> prod). "
                    "Narrows only the environments section; relationship sections, "
                    "reverse_dependents_count, and risk_signals stay repository-wide."
                ),
                "type": "string",
            },
            "repo_id": {
                "description": (
                    "Repository selector: canonical ID, name, repo slug, or indexed path."
                ),
                "type": "string",
            },
        },
        "required": ["repo_id"],
        "type": "object",
    },
    "name": WORKING_CONTEXT_TOOL,
}

WORKING_CONTEXT_EXAMPLE = {
    "repo_id": "<repo_id>",
}

WORKING_CONTEXT_ROUTER_CATALOG = {
    "canonical": False,
    "cost": "low",
    "intents": [
        "repository working context",
        "bounded repo context for hub repository",
        "repo gitops controllers platform providers ci cd dependencies",
        "repository risk tier and reverse dependents",
        "compact repository blast radius overview",
    ],
}

WORKING_CONTEXT_SWEEP_ROW = {
    "arguments": {
        "repo_id": "$REPO",
    },
    "body": None,
    "label": "default",
    "method": "GET",
    "path": "/api/v0/repositories/$REPO/working-context",
    "query": {},
}


def apply_contract_parity_12645(definitions):
    """Append #12645 get_repo_working_context definition, example, and router_catalog row."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})

    if WORKING_CONTEXT_TOOL not in by_name:
        registry_tools.append(copy.deepcopy(WORKING_CONTEXT_DEFINITION))
        applied.append((WORKING_CONTEXT_TOOL, "registry_tool", "appended"))
        if WORKING_CONTEXT_TOOL not in examples:
            examples[WORKING_CONTEXT_TOOL] = copy.deepcopy(WORKING_CONTEXT_EXAMPLE)
            applied.append((WORKING_CONTEXT_TOOL, "example", "added"))
        if WORKING_CONTEXT_TOOL not in router_catalog:
            router_catalog[WORKING_CONTEXT_TOOL] = copy.deepcopy(
                WORKING_CONTEXT_ROUTER_CATALOG
            )
            applied.append((WORKING_CONTEXT_TOOL, "router_catalog", "added"))

    return applied


def apply_sweep_parity_12645(resolutions):
    """Add #12645 get_repo_working_context sweep resolution row when absent."""
    applied = []
    existing = resolutions.get(WORKING_CONTEXT_TOOL)
    if not (isinstance(existing, list) and existing):
        resolutions[WORKING_CONTEXT_TOOL] = [copy.deepcopy(WORKING_CONTEXT_SWEEP_ROW)]
        applied.append((WORKING_CONTEXT_TOOL, "sweep", WORKING_CONTEXT_SWEEP_ROW["label"]))
    return applied
