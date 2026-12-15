# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu-mcp#110 (Wave 2-C of eshu#12415).

Applies three idempotent contract enhancements to tool_definitions.json:

1. Appends `batch_call_tools` to `router_tools` with a closed-world schema
   (`additionalProperties: false`, zero top-level `anyOf`/`oneOf`, `calls` array
   bounded to 1..5 items).
2. Updates `core_router_names` from the legacy code-only defaults to the
   flagship code and DevSecOps entry tools named in eshu-mcp#110.
3. Populates clean, acronym-aware human-readable `title` fields on every tool
   in `registry_tools` and `router_tools` when absent or empty.

Every change is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

BATCH_CALL_TOOL_NAME = "batch_call_tools"

BATCH_CALL_TOOL_DEFINITION = {
    "description": (
        "Run 1 to 5 read-only Eshu tools concurrently in one bounded batch and return "
        "per-call results in input order with partial failure isolation. Arguments for "
        "each call are canonicalized and validated against the target tool's input "
        "schema first. Cannot call find_tool, call_tool, batch_call_tools, or ask, "
        "and enforces the aggregate 256 KiB response byte budget."
    ),
    "inputSchema": {
        "additionalProperties": False,
        "properties": {
            "calls": {
                "description": "Ordered list of 1 to 5 read-only tool calls to execute concurrently.",
                "items": {
                    "additionalProperties": False,
                    "properties": {
                        "arguments": {
                            "description": "Arguments for the named tool, matching its input schema. Defaults to an empty object when omitted.",
                            "type": "object",
                        },
                        "name": {
                            "description": "Registered tool name to execute.",
                            "type": "string",
                        },
                    },
                    "required": ["name"],
                    "type": "object",
                },
                "maxItems": 5,
                "minItems": 1,
                "type": "array",
            }
        },
        "required": ["calls"],
        "type": "object",
    },
    "name": BATCH_CALL_TOOL_NAME,
    "title": "Batch Call Tools",
}

PRE_110_CORE_ROUTER_NAMES = [
    "search_file_content",
    "get_service_context",
    "get_file_content",
    "find_cross_repo_dead_code",
    "search_semantic_context",
    "investigate_dead_code",
    "plan_developer_change",
    "get_file_lines",
    "analyze_pre_change_impact",
    "get_repo_story",
]

CORE_ROUTER_NAMES_110 = [
    "find_code",
    "search_file_content",
    "get_repo_story",
    "get_index_status",
    "count_supply_chain_impact_findings",
    "trace_repo_to_infrastructure",
    "investigate_host_blast_radius",
    "count_security_findings",
    "correlate_cve_end_to_end",
    "get_devsecops_posture",
]

# Multi-token phrases replaced in order before single-token capitalization.
TITLE_PHRASES = (
    (("end", "to", "end"), "End-to-End"),
    (("ci", "cd"), "CI/CD"),
    (("pre", "change"), "Pre-Change"),
    (("cross", "repo"), "Cross-Repo"),
)

# Domain acronyms and proper-cased technical terms.
TITLE_ACRONYMS = {
    "api": "API",
    "aws": "AWS",
    "cfg": "CFG",
    "cloudtrail": "CloudTrail",
    "codeowners": "CODEOWNERS",
    "cve": "CVE",
    "devsecops": "DevSecOps",
    "dns": "DNS",
    "dockerfile": "Dockerfile",
    "ecr": "ECR",
    "gcp": "GCP",
    "iac": "IaC",
    "iam": "IAM",
    "k8s": "K8s",
    "kev": "KEV",
    "mcp": "MCP",
    "oci": "OCI",
    "oncall": "On-Call",
    "pagerduty": "PagerDuty",
    "pdg": "PDG",
    "php": "PHP",
    "sbom": "SBOM",
    "ssm": "SSM",
}

MINOR_WORDS = {"by", "to"}


def humanize_tool_title(name):
    """Turn a snake_case tool name into an acronym-aware human-readable title."""
    tokens = [tok for tok in name.strip().split("_") if tok]
    if not tokens:
        return ""
    words = []
    i = 0
    n = len(tokens)
    while i < n:
        matched = False
        for seq, replacement in TITLE_PHRASES:
            seq_len = len(seq)
            if tuple(tokens[i : i + seq_len]) == seq:
                words.append(replacement)
                i += seq_len
                matched = True
                break
        if matched:
            continue
        tok = tokens[i]
        lower = tok.lower()
        if lower in TITLE_ACRONYMS:
            words.append(TITLE_ACRONYMS[lower])
        elif lower in MINOR_WORDS and 0 < i < n - 1:
            words.append(lower)
        else:
            words.append(lower.capitalize())
        i += 1
    return " ".join(words)


def apply_contract_parity_110(definitions):
    """Apply eshu-mcp#110 batch_call_tools, DevSecOps core_router_names, and tool titles."""
    applied = []

    router_tools = definitions.get("router_tools")
    if isinstance(router_tools, list):
        router_names = {
            tool.get("name")
            for tool in router_tools
            if isinstance(tool, dict) and isinstance(tool.get("name"), str)
        }
        if BATCH_CALL_TOOL_NAME not in router_names:
            router_tools.append(copy.deepcopy(BATCH_CALL_TOOL_DEFINITION))
            applied.append((BATCH_CALL_TOOL_NAME, "router_tool", "appended"))

    if definitions.get("core_router_names") == PRE_110_CORE_ROUTER_NAMES:
        definitions["core_router_names"] = list(CORE_ROUTER_NAMES_110)
        applied.append(("core_router_names", "updated", "110_devsecops_defaults"))

    for section in ("registry_tools", "router_tools"):
        tools = definitions.get(section)
        if not isinstance(tools, list):
            continue
        for tool in tools:
            if not isinstance(tool, dict):
                continue
            name = tool.get("name")
            if not isinstance(name, str) or not name.strip():
                continue
            existing = tool.get("title")
            if isinstance(existing, str) and existing.strip():
                continue
            title = humanize_tool_title(name)
            tool["title"] = title
            applied.append((name, "title", title))

    return applied
