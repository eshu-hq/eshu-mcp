#!/usr/bin/env python3
"""Render eshu-mcp versioned contracts from source seed facts.

Reads seed-facts.json (emitted by TestZZEmitSeedFacts in
go/internal/mcp/emit_seed_test.go inside the source checkout at the pinned
commit) and renders, deterministically:

- contracts/tool-registry/v1/tools.json (re-seeded registry section)
- contracts/tool-registry/v1/tool_definitions.json (served definitions,
  plus the router_catalog section starting with the part-C reseed)
- internal/dispatch/testdata/sweep_resolutions.json (resolution expectations)

JSON keys sort recursively so re-runs are byte-stable. Lists that are
order-contractual (tool_order, registry_tools, router_tools) keep source
registration order and are never sorted. The router_catalog map is keyed by
tool name, so it goes through sort_deep like every other map; intent
phrase order inside each row is source order and is never sorted.

Run the emitter from the source checkout first:

    ESHU_SEED_OUT=<dir> go test ./internal/mcp -run TestZZEmitSeedFacts -count=1

run from the source go/ directory at the pinned commit, then render with
--facts <dir>/seed-facts.json --commit <pin> --ownership-sha256 <sha256 of
go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md at the pin> --root <this checkout>.

Usage:
    python3 scripts/seed/render.py \
        --facts /tmp/eshu-mcp-seed/seed-facts.json \
        --commit 21101490edc904cc23f932a26ce32d2215a62ccd \
        --ownership-sha256 <sha256 of source CUTOVER_OWNERSHIP.md> \
        --root .
"""

import argparse
import copy
import json
import sys

from parity_overlays import (
    apply_contract_parity_12303,
    apply_contract_parity_12306,
    apply_contract_parity_12308,
    apply_contract_parity_12319,
    apply_contract_parity_12405,
    apply_sweep_parity_12303,
    apply_sweep_parity_12306,
    apply_sweep_parity_12308,
    apply_sweep_parity_12319,
    apply_sweep_parity_12405,
)
from parity_overlays_12426 import (
    apply_contract_parity_12426,
    apply_sweep_parity_12426,
)
from parity_overlays_106 import (
    apply_contract_parity_106,
    apply_sweep_parity_106,
)
from parity_overlays_12237 import (
    apply_contract_parity_12237,
    apply_sweep_parity_12237,
)
from parity_overlays_12459 import (
    apply_contract_parity_12459,
    apply_sweep_parity_12459,
)
from parity_overlays_12458 import (
    apply_contract_parity_12458,
    apply_sweep_parity_12458,
)
from parity_overlays_12645 import (
    apply_contract_parity_12645,
    apply_sweep_parity_12645,
)
from parity_overlays_12631 import (
    apply_contract_parity_12631,
)
from parity_overlays_12675 import (
    apply_contract_parity_12675,
    apply_sweep_parity_12675,
)
from parity_overlays_12697 import (
    apply_contract_parity_12697,
)
from parity_overlays_110 import (
    apply_contract_parity_110,
)
from parity_overlays_wave_c import (
    apply_contract_parity_wave_c,
)
from parity_overlays_12259 import (
    apply_contract_parity_12259,
    apply_sweep_parity_12259,
)
from parity_overlays_12264 import (
    apply_contract_parity_12264,
    apply_sweep_parity_12264,
)
from parity_overlays_135 import (
    apply_contract_parity_135,
    apply_sweep_parity_135,
)
from parity_overlays_136 import (
    apply_contract_parity_136,
    apply_sweep_parity_136,
)
from parity_overlays_141 import (
    apply_contract_parity_141,
)
from parity_overlays_144 import (
    apply_contract_parity_144,
    apply_sweep_parity_144,
)
from parity_overlays_914 import (
    apply_contract_parity_914,
    apply_sweep_parity_914,
)
from parity_overlays_13462 import (
    apply_contract_parity_13462,
    apply_sweep_parity_13462,
)
from parity_overlays_13588 import (
    apply_contract_parity_13588,
    apply_sweep_parity_13588,
)
from parity_overlays_185 import (
    apply_contract_parity_185,
)
from parity_overlays_13812 import (
    apply_contract_parity_13812,
    apply_sweep_parity_13812,
)
from parity_overlays_191 import (
    apply_contract_parity_191,
)

# Deliberate edge contract (eshu-hq/eshu-mcp#61): unconditional core
# requirements the source schemas omit, plus the selector sentences that
# moved into tool descriptions as the edge contract. The reseed renders
# source facts verbatim, which would silently revert this fix, so the
# renderer re-applies it below. Each entry applies only when missing, so a
# future source that adopts a sentence or requirement is never doubled.
EDGE_CONTRACT_REQUIRED = {
    "compose_replatforming_plan": ["scope_kind"],
    "find_blast_radius": ["target_type"],
}

EDGE_CONTRACT_SENTENCES = {
    "analyze_code_relationships": [
        "Story query types require target or entity_id; route query types "
        "require target as the entity name (or entity_id); call_chain "
        "requires a start->end target or start_entity_id and end_entity_id; "
        "dead_code scans without one; calls missing the required selector "
        "are rejected.",
    ],
    "analyze_pre_change_impact": [
        "Provide changed_paths with repo_id, changes with repo_id, target, "
        "service_name, or topic; calls with none are rejected.",
    ],
    "explain_supply_chain_impact": [
        "Provide finding_id, or advisory_id/cve_id plus one of package_id, "
        "repository_id, subject_digest, image_ref, workload_id, or "
        "service_id; calls with none are rejected.",
    ],
    "export_cloud_runtime_drift_packet": [
        "Provide scope_id, account_id, project_id, or subscription_id; "
        "calls with none are rejected.",
    ],
    "find_blast_radius": [
        "target and target_type are both required.",
    ],
    "find_change_surface": [
        "Provide the target to analyze; target is required.",
    ],
    "find_dead_iac": [
        "Provide repo_id or repo_ids; calls with neither are rejected.",
    ],
    "find_function_call_chain": [
        "Provide start or start_entity_id, and end or end_entity_id; calls "
        "missing either pair are rejected.",
    ],
    "find_unmanaged_resources": [
        "Provide scope_id or account_id; calls with neither are rejected.",
    ],
    "get_sbom_attestation_attachment_inventory": [
        "Provide at least one of subject_digest, document_id, "
        "document_digest, repository_id, workload_id, or service_id; calls "
        "with none are rejected.",
    ],
    "investigate_change_surface": [
        "Provide at least one of target, service_name, workload_id, "
        "resource_id, module_id, topic, query, or changed_paths with "
        "repo_id; calls with none are rejected.",
    ],
    "investigate_contract_impact": [
        "Provide at least one of provider_repo_id, consumer_repo_id, "
        "repo_id, topic, or service_name; calls with none are rejected.",
    ],
    "list_advisory_evidence": [
        "Provide at least one of cve_id, advisory_id, package_id, "
        "repository_id, service_id, or workload_id; calls with none are "
        "rejected.",
    ],
    "list_ci_cd_run_correlations": [
        "Provide at least one of scope_id, repository_id, commit_sha, "
        "provider_run_id, artifact_digest, image_ref, or environment; calls "
        "with none are rejected.",
    ],
    "list_cloud_runtime_drift_findings": [
        "Provide scope_id, account_id, project_id, or subscription_id; "
        "calls with none are rejected.",
    ],
    "list_container_image_identities": [
        "Provide at least one of digest, image_ref, source_repository_id, "
        "repository_id, or outcome; calls with none are rejected.",
    ],
    "list_kubernetes_correlations": [
        "Provide at least one of scope_id, cluster_id, workload_object_id, "
        "namespace, image_ref, or source_digest; calls with none are "
        "rejected.",
    ],
    "list_observability_coverage_correlations": [
        "Provide at least one of scope_id, provider, coverage_signal, "
        "observability_object_ref, target_uid, or target_service_ref; "
        "calls with none are rejected.",
    ],
    "list_package_registry_correlations": [
        "Provide package_id or repository_id; calls with neither are "
        "rejected.",
    ],
    "list_package_registry_dependencies": [
        "Provide package_id or version_id; calls with neither are rejected.",
    ],
    "list_package_registry_packages": [
        "Provide package_id or ecosystem; ecosystem is required when name is "
        "provided; calls with neither are rejected.",
    ],
    "list_sbom_attestation_attachments": [
        "Provide at least one of subject_digest, document_id, "
        "document_digest, repository_id, workload_id, or service_id; calls "
        "with none are rejected.",
    ],
    "list_secrets_iam_identity_trust_chains": [
        "Provide at least one of scope_id, chain_id, workload_object_id, "
        "service_account_join_key, iam_role_fingerprint, vault_role, "
        "vault_mount, vault_policy, or kv_path; capability is filter-only; "
        "calls with none are rejected.",
    ],
    "list_secrets_iam_posture_gaps": [
        "Provide at least one of scope_id, gap_id, or "
        "service_account_join_key; calls with none are rejected.",
    ],
    "list_secrets_iam_privilege_posture_observations": [
        "Provide scope_id or observation_id; calls with neither are "
        "rejected.",
    ],
    "list_secrets_iam_secret_access_paths": [
        "Provide at least one of scope_id, path_id, chain_id, "
        "vault_mount_join_key, vault_role, vault_mount, vault_policy, or "
        "kv_path; capability is filter-only; calls with none are rejected.",
    ],
    "list_security_alert_reconciliations": [
        "Provide at least one of repository_id, provider, package_id, "
        "cve_id, or ghsa_id; provider_state and reconciliation_status are "
        "filters only; calls with none are rejected.",
    ],
    "list_semantic_code_hints": [
        "Provide at least one of scope_id, repo, provider_profile_id, "
        "source, subject, status, freshness, or fact_id; calls with none "
        "are rejected.",
    ],
    "list_semantic_documentation_observations": [
        "Provide at least one of scope_id, repo, provider_profile_id, "
        "source, subject, status, freshness, or fact_id; calls with none "
        "are rejected.",
    ],
    "list_service_catalog_correlations": [
        "Provide at least one of scope_id, entity_ref, repository_id, "
        "service_id, workload_id, or owner_ref; calls with none are "
        "rejected.",
    ],
    "list_supply_chain_impact_findings": [
        "Provide at least one of cve_id, advisory_id, package_id, "
        "repository_id, subject_digest, image_ref, impact_status, "
        "ecosystem, workload_id, service_id, environment, severity, "
        "priority_bucket, or min_priority_score above zero; calls with none "
        "are rejected.",
    ],
    "list_work_item_evidence": [
        "Provide at least one of scope_id, project_key, work_item_key, "
        "provider_work_item_id, external_url, url_fingerprint, or "
        "observed_after; calls with none are rejected.",
    ],
    "plan_developer_change": [
        "Provide changed_paths with repo_id, changes with repo_id, target, "
        "service_name, or topic; calls with none are rejected.",
    ],
    "search_php_configuration": [
        "Supply a non-empty directive or mode; other requests are rejected.",
    ],
}

EDGE_CONTRACT_EXAMPLES = {
    "compose_replatforming_plan": {
        "account_id": "<account_id>",
        "scope_kind": "account",
    },
    "find_blast_radius": {
        "target_type": "repository",
    },
}

# eshu-hq/eshu-mcp#75: selector precedence and the repo/service decision
# table. The source tool and field descriptions predate the selector
# documentation, so the renderer re-applies this text below. Sentences append
# only when absent (a source that later adopts one is never doubled); the
# repo-filter field descriptions are replaced wholesale because the source
# says "used with service_name", which is wrong for a filter applied to every
# service selector.
DECISION_TABLE_SENTENCE = (
    "Choose by need: get_repo_summary for counts and languages, "
    "get_repo_context for relationships, consumers, and API surface, or "
    "get_repo_story for a narrative with sections and drilldowns."
)

REPO_FILTER_SENTENCE = (
    "The repository filter repo, repository_id, or repo_id applies with "
    "every service selector (service_id, workload_id, or service_name); "
    "give at most one, and conflicting values are rejected."
)

SELECTOR_CONTRACT_SENTENCES = {
    "get_repo_summary": [DECISION_TABLE_SENTENCE],
    "get_repo_context": [DECISION_TABLE_SENTENCE],
    "get_repo_story": [DECISION_TABLE_SENTENCE],
    "get_service_story": [REPO_FILTER_SENTENCE, DECISION_TABLE_SENTENCE],
    "get_service_intelligence_report": [REPO_FILTER_SENTENCE, DECISION_TABLE_SENTENCE],
    "list_service_api_endpoints": [REPO_FILTER_SENTENCE, DECISION_TABLE_SENTENCE],
    "list_service_downstream_consumers": [REPO_FILTER_SENTENCE, DECISION_TABLE_SENTENCE],
    "investigate_service": [REPO_FILTER_SENTENCE, DECISION_TABLE_SENTENCE],
}

SELECTOR_FIELD_DESCRIPTIONS = {
    "repo": "Optional repository selector that applies with every service selector (service_id, workload_id, or service_name). It separates only services in different repositories. Give at most one of repo, repository_id, or repo_id; conflicting values are rejected.",
    "repository_id": "Alias for repo. Applies with every service selector (service_id, workload_id, or service_name). Give at most one of repo, repository_id, or repo_id; conflicting values are rejected.",
    "repo_id": "Alias for repo. Applies with every service selector (service_id, workload_id, or service_name). Give at most one of repo, repository_id, or repo_id; conflicting values are rejected.",
}

SELECTOR_FIELD_TOOLS = [
    "get_service_story",
    "get_service_intelligence_report",
    "list_service_api_endpoints",
    "list_service_downstream_consumers",
    "investigate_service",
]


def apply_edge_contract(definitions):
    """Re-apply the eshu-hq/eshu-mcp#61 edge contract onto verbatim facts.

    Returns the list of (tool, kind, detail) applications made. Every entry
    is conditional on absence, so re-running over already-diverged facts is
    a no-op and a source that later adopts a sentence is never doubled.
    """
    applied = []
    by_name = {tool["name"]: tool for tool in definitions["registry_tools"]}
    for name, fields in EDGE_CONTRACT_REQUIRED.items():
        schema = by_name[name]["inputSchema"]
        required = schema.setdefault("required", [])
        for field in fields:
            if field not in required:
                required.append(field)
                applied.append((name, "required", field))
    for name, sentences in EDGE_CONTRACT_SENTENCES.items():
        tool = by_name[name]
        for sentence in sentences:
            if sentence not in tool["description"]:
                tool["description"] = tool["description"].rstrip() + " " + sentence
                applied.append((name, "description", sentence[:60]))
    for name, keys in EDGE_CONTRACT_EXAMPLES.items():
        example = definitions["examples"].setdefault(name, {})
        for key, value in keys.items():
            if key not in example:
                example[key] = value
                applied.append((name, "example", key))
    return applied


def apply_selector_contract(definitions):
    """Re-apply the eshu-hq/eshu-mcp#75 selector contract onto verbatim facts.

    Returns the list of (tool, kind, detail) applications made. Sentences
    append only when absent (so a future source that adopts one is never
    doubled); the repo-filter field descriptions are replaced wholesale.
    """
    applied = []
    by_name = {tool["name"]: tool for tool in definitions["registry_tools"]}
    for name, sentences in SELECTOR_CONTRACT_SENTENCES.items():
        tool = by_name[name]
        for sentence in sentences:
            if sentence not in tool["description"]:
                tool["description"] = tool["description"].rstrip() + " " + sentence
                applied.append((name, "description", sentence[:60]))
    for name in SELECTOR_FIELD_TOOLS:
        tool = by_name[name]
        properties = tool["inputSchema"].setdefault("properties", {})
        for field, description in SELECTOR_FIELD_DESCRIPTIONS.items():
            if field not in properties:
                applied.append((name, "field-missing", field))
                continue
            if properties[field].get("description") != description:
                properties[field]["description"] = description
                applied.append((name, "field", field))
    return applied


ROUTER_SECURITY_CLOUD_ANCHORS = {
    "account_id": {
        "description": "Cloud account id (for example an AWS account id).",
        "type": "string",
    },
    "arn": {
        "description": "Cloud resource ARN.",
        "type": "string",
    },
    "cve_id": {
        "description": "Vulnerability CVE identifier (for example CVE-2024-1234).",
        "type": "string",
    },
    "image_digest": {
        "description": "Container image or artifact digest (for example sha256:...).",
        "type": "string",
    },
    "instance_id": {
        "description": "Compute instance id (for example an EC2 instance id).",
        "type": "string",
    },
    "package_id": {
        "description": "Package identifier.",
        "type": "string",
    },
}


def apply_router_closed_world(definitions):
    """Re-apply the eshu-hq/eshu-mcp#86 closed-world marker on router_tools.

    find_tool and call_tool closed their top-level schemas in satellite PR #89
    (c6daae1) ahead of the source router_pair definition. Applying only when
    absent keeps a future source adoption idempotent.
    """
    applied = []
    for tool in definitions["router_tools"]:
        schema = tool["inputSchema"]
        if "additionalProperties" not in schema:
            schema["additionalProperties"] = False
            applied.append((tool["name"], "additionalProperties", False))
    return applied


def apply_router_security_cloud_anchors(definitions):
    """Re-apply the eshu-hq/eshu-mcp#107 security/cloud anchors on find_tool.

    Adds cve_id, account_id, arn, instance_id, package_id, and image_digest to
    find_tool.inputSchema.properties.anchors.properties when absent so
    re-rendering from older source seed facts reproduces the served schema and
    future upstream adoption stays idempotent.
    """
    applied = []
    for tool in definitions.get("router_tools", []):
        if tool.get("name") != "find_tool":
            continue
        anchors = (
            tool.get("inputSchema", {})
            .get("properties", {})
            .get("anchors")
        )
        if not isinstance(anchors, dict):
            continue
        props = anchors.setdefault("properties", {})
        for key, spec in ROUTER_SECURITY_CLOUD_ANCHORS.items():
            if key not in props:
                props[key] = copy.deepcopy(spec)
                applied.append(("find_tool", "anchor", key))
    return applied


ROUTER_FIND_TOOL_NAME_PROPERTY = {
    "description": "Exact registered tool name to inspect directly, returning its full inputSchema and example without intent ranking. Provide either name or intent.",
    "type": "string",
}


def apply_router_find_tool_exact_name(definitions):
    """Re-apply the eshu-hq/eshu-mcp#109 exact-name lookup contract on find_tool.

    Adds optional `name` property to find_tool.inputSchema.properties and
    relaxes `required` from ["intent"] to [] (without introducing top-level
    anyOf) so find_tool(name="...") passes schema validation while Go enforces
    at least one of name or intent. Idempotent on re-run.
    """
    applied = []
    for tool in definitions.get("router_tools", []):
        if tool.get("name") != "find_tool":
            continue
        schema = tool.get("inputSchema")
        if not isinstance(schema, dict):
            continue
        props = schema.setdefault("properties", {})
        if "name" not in props:
            props["name"] = copy.deepcopy(ROUTER_FIND_TOOL_NAME_PROPERTY)
            applied.append(("find_tool", "property", "name"))
        if schema.get("required") == ["intent"]:
            schema["required"] = []
            applied.append(("find_tool", "required", []))
    return applied


def sort_deep(value):
    if isinstance(value, dict):
        return {key: sort_deep(value[key]) for key in sorted(value)}
    if isinstance(value, list):
        return [sort_deep(item) for item in value]
    return value


def dump(path, value):
    with open(path, "w", encoding="utf-8") as handle:
        json.dump(value, handle, indent=2)
        handle.write("\n")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--facts", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--ownership-sha256", required=True)
    parser.add_argument("--root", required=True)
    args = parser.parse_args()

    with open(args.facts, encoding="utf-8") as handle:
        facts = json.load(handle)

    registry = facts["registry"]
    names = [tool["name"] for tool in registry]
    if len(names) != len(set(names)):
        sys.exit("duplicate tool names in seed facts")
    if names[0] != "find_code":
        sys.exit(f"first tool is {names[0]!r}, want 'find_code'")

    tools_path = (
        f"{args.root}/contracts/tool-registry/v1/tools.json"
    )
    with open(tools_path, encoding="utf-8") as handle:
        tools_doc = json.load(handle)

    def render_tool(tool):
        entry = {
            "name": tool["name"],
            "description": tool["description"],
            "inputSchema": sort_deep(tool["input_schema"]),
        }
        if isinstance(tool.get("title"), str) and tool["title"].strip():
            entry["title"] = tool["title"]
        return entry

    consts = facts["source_constants"]
    definitions = {
        "contract_version": "v1",
        "source": {
            "repo": "github.com/eshu-hq/eshu",
            "commit": args.commit,
            "census_test": "go/internal/mcp/tool_registry_census_test.go",
            "schema_census_test": "go/internal/mcp/tool_registry_schema_census_test.go",
            "note": "Served definitions are 21101490ed seed facts plus documented post-pin #12312/#12314/#12315/#12303/#12308/#12306/#12405/#12426/#106/#110/#12237/#12459/#12458/#12645/#12631/#12675/#12697/#12709/#12710/#12711/#12259/#12264/#135/#136/#141/#144/#914/#13462/#13588/#185/#13812/#191 overlays; tools/list serves registry_tools in order.",
            "bounds": {
                "content_search_max_offset": consts["content_search_max_offset"],
                "envelope_mime": consts["envelope_mime"],
                "protocol_versions": consts["protocol_versions"],
            },
        },
        "registry_tools": [render_tool(tool) for tool in registry],
        "router_tools": [render_tool(tool) for tool in facts["router_pair"]],
        "examples": {name: facts["examples"][name] for name in names},
        "core_router_names": facts["core_router_names"],
        "production_hidden": sorted(facts["production_hidden"]),
        "router_catalog": {
            name: facts["router_catalog"][name] for name in names
        },
    }
    parity_applied = apply_contract_parity_12319(definitions)
    parity_12303_applied = apply_contract_parity_12303(definitions)
    parity_12308_applied = apply_contract_parity_12308(definitions)
    parity_12306_applied = apply_contract_parity_12306(definitions)
    parity_12405_applied = apply_contract_parity_12405(definitions)
    parity_12426_applied = apply_contract_parity_12426(definitions)
    parity_106_applied = apply_contract_parity_106(definitions)
    parity_12237_applied = apply_contract_parity_12237(definitions)
    parity_12459_applied = apply_contract_parity_12459(definitions)
    parity_12458_applied = apply_contract_parity_12458(definitions)
    parity_12645_applied = apply_contract_parity_12645(definitions)
    parity_12631_applied = apply_contract_parity_12631(definitions)
    parity_12675_applied = apply_contract_parity_12675(definitions)
    parity_12697_applied = apply_contract_parity_12697(definitions)
    parity_wave_c_applied = apply_contract_parity_wave_c(definitions)
    parity_12259_applied = apply_contract_parity_12259(definitions)
    parity_12264_applied = apply_contract_parity_12264(definitions)
    applied = apply_edge_contract(definitions)
    selector_applied = apply_selector_contract(definitions)
    router_applied = apply_router_closed_world(definitions)
    router_anchors_applied = apply_router_security_cloud_anchors(definitions)
    router_find_name_applied = apply_router_find_tool_exact_name(definitions)
    parity_110_applied = apply_contract_parity_110(definitions)
    parity_135_applied = apply_contract_parity_135(definitions)
    parity_136_applied = apply_contract_parity_136(definitions)
    parity_141_applied = apply_contract_parity_141(definitions)
    parity_144_applied = apply_contract_parity_144(definitions)
    parity_914_applied = apply_contract_parity_914(definitions)
    parity_13462_applied = apply_contract_parity_13462(definitions)
    parity_13588_applied = apply_contract_parity_13588(definitions)
    parity_185_applied = apply_contract_parity_185(definitions)
    parity_13812_applied = apply_contract_parity_13812(definitions)
    parity_191_applied = apply_contract_parity_191(definitions)

    final_names = [tool["name"] for tool in definitions["registry_tools"]]
    if len(final_names) != len(set(final_names)):
        sys.exit("duplicate tool names after contract parity overlays")

    tools_doc["source"] = {
        "repo": "github.com/eshu-hq/eshu",
        "commit": args.commit,
        "census_test": "go/internal/mcp/tool_registry_census_test.go",
        "census_count_constant": len(final_names),
        "ownership_map": "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md",
        "ownership_map_sha256": args.ownership_sha256,
        "note": "Tool order is part of the contract and must stay byte-stable with the source census.",
    }
    tools_doc["registry"] = {"tool_count": len(final_names), "tool_order": final_names}
    if isinstance(tools_doc.get("router_surface"), dict):
        tools_doc["router_surface"] = {
            "find_tool": "find_tool",
            "call_tool": "call_tool",
            "batch_call_tools": "batch_call_tools",
            "default_limit": 5,
            "max_limit": 10,
            "max_batch_calls": 5,
            "note": (
                "Router tools are intercepted before dispatch; pinned by "
                "TestRouterSurfaceMatchesContract and scripts/check-parity.py."
            ),
        }
    if isinstance(tools_doc.get("dispatch_bounds"), dict):
        tools_doc["dispatch_bounds"]["default_response_byte_budget"] = 65536
    # tools.json keeps its existing key order; only the reseeded sections
    # change. sort_deep would reorder the top-level contract keys.
    dump(tools_path, tools_doc)

    dump(
        f"{args.root}/contracts/tool-registry/v1/tool_definitions.json",
        sort_deep(definitions),
    )

    resolutions = {
        name: [
            {key: row[key] for key in sorted(row)}
            for row in rows
        ]
        for name, rows in sorted(facts["resolutions"].items())
    }
    sweep_parity_applied = apply_sweep_parity_12319(resolutions)
    sweep_parity_12303_applied = apply_sweep_parity_12303(resolutions)
    sweep_parity_12308_applied = apply_sweep_parity_12308(resolutions)
    sweep_parity_12306_applied = apply_sweep_parity_12306(resolutions)
    sweep_parity_12405_applied = apply_sweep_parity_12405(resolutions)
    sweep_parity_12426_applied = apply_sweep_parity_12426(resolutions)
    sweep_parity_106_applied = apply_sweep_parity_106(resolutions)
    sweep_parity_12237_applied = apply_sweep_parity_12237(resolutions)
    sweep_parity_12459_applied = apply_sweep_parity_12459(resolutions)
    sweep_parity_12458_applied = apply_sweep_parity_12458(resolutions)
    sweep_parity_12645_applied = apply_sweep_parity_12645(resolutions)
    sweep_parity_12675_applied = apply_sweep_parity_12675(resolutions)
    sweep_parity_12259_applied = apply_sweep_parity_12259(resolutions)
    sweep_parity_12264_applied = apply_sweep_parity_12264(resolutions)
    sweep_parity_135_applied = apply_sweep_parity_135(resolutions)
    sweep_parity_136_applied = apply_sweep_parity_136(resolutions)
    sweep_parity_144_applied = apply_sweep_parity_144(resolutions)
    sweep_parity_914_applied = apply_sweep_parity_914(resolutions)
    sweep_parity_13462_applied = apply_sweep_parity_13462(resolutions)
    sweep_parity_13588_applied = apply_sweep_parity_13588(resolutions)
    sweep_parity_13812_applied = apply_sweep_parity_13812(resolutions)
    dump(
        f"{args.root}/internal/dispatch/testdata/sweep_resolutions.json",
        sort_deep(resolutions),
    )

    print(f"registry tools: {len(final_names)}")
    print(f"router tools: {len(definitions['router_tools'])}")
    print(f"resolution tools: {len(resolutions)}")
    print(f"core router names: {len(definitions['core_router_names'])}")
    print(f"production hidden: {sorted(facts['production_hidden'])}")
    print(f"router catalog rows: {len(definitions['router_catalog'])}")
    print(f"contract parity (#12319) applications: {len(parity_applied)}")
    print(f"contract parity (#12303) applications: {len(parity_12303_applied)}")
    print(f"contract parity (#12308) applications: {len(parity_12308_applied)}")
    print(f"contract parity (#12306) applications: {len(parity_12306_applied)}")
    print(f"contract parity (#12405) applications: {len(parity_12405_applied)}")
    print(f"contract parity (#12426) applications: {len(parity_12426_applied)}")
    print(f"contract parity (#106) applications: {len(parity_106_applied)}")
    print(f"contract parity (#12237) applications: {len(parity_12237_applied)}")
    print(f"contract parity (#12459) applications: {len(parity_12459_applied)}")
    print(f"contract parity (#12458) applications: {len(parity_12458_applied)}")
    print(f"contract parity (#12645) applications: {len(parity_12645_applied)}")
    print(f"contract parity (#12631) applications: {len(parity_12631_applied)}")
    print(f"contract parity (#12675) applications: {len(parity_12675_applied)}")
    print(f"contract parity (#12697) applications: {len(parity_12697_applied)}")
    print(f"contract parity (#12709/#12710/#12711) applications: {len(parity_wave_c_applied)}")
    print(f"contract parity (#12259) applications: {len(parity_12259_applied)}")
    print(f"contract parity (#12264) applications: {len(parity_12264_applied)}")
    print(f"sweep parity (#12319) applications: {len(sweep_parity_applied)}")
    print(f"sweep parity (#12303) applications: {len(sweep_parity_12303_applied)}")
    print(f"sweep parity (#12308) applications: {len(sweep_parity_12308_applied)}")
    print(f"sweep parity (#12306) applications: {len(sweep_parity_12306_applied)}")
    print(f"sweep parity (#12405) applications: {len(sweep_parity_12405_applied)}")
    print(f"sweep parity (#12426) applications: {len(sweep_parity_12426_applied)}")
    print(f"sweep parity (#106) applications: {len(sweep_parity_106_applied)}")
    print(f"sweep parity (#12237) applications: {len(sweep_parity_12237_applied)}")
    print(f"sweep parity (#12459) applications: {len(sweep_parity_12459_applied)}")
    print(f"sweep parity (#12458) applications: {len(sweep_parity_12458_applied)}")
    print(f"sweep parity (#12645) applications: {len(sweep_parity_12645_applied)}")
    print(f"sweep parity (#12675) applications: {len(sweep_parity_12675_applied)}")
    print(f"sweep parity (#12259) applications: {len(sweep_parity_12259_applied)}")
    print(f"sweep parity (#12264) applications: {len(sweep_parity_12264_applied)}")
    print(f"edge contract applications: {len(applied)}")
    print(f"selector contract applications: {len(selector_applied)}")
    print(f"router closed-world applications: {len(router_applied)}")
    print(f"router security/cloud anchor applications: {len(router_anchors_applied)}")
    print(f"router find_tool exact-name applications: {len(router_find_name_applied)}")
    print(f"contract parity (#110) applications: {len(parity_110_applied)}")
    print(f"contract parity (#135) applications: {len(parity_135_applied)}")
    print(f"sweep parity (#135) applications: {len(sweep_parity_135_applied)}")
    print(f"contract parity (#136) applications: {len(parity_136_applied)}")
    print(f"sweep parity (#136) applications: {len(sweep_parity_136_applied)}")
    print(f"contract parity (#141) applications: {len(parity_141_applied)}")
    print(f"contract parity (#144) applications: {len(parity_144_applied)}")
    print(f"sweep parity (#144) applications: {len(sweep_parity_144_applied)}")
    print(f"contract parity (#914) applications: {len(parity_914_applied)}")
    print(f"sweep parity (#914) applications: {len(sweep_parity_914_applied)}")
    print(f"contract parity (#13462) applications: {len(parity_13462_applied)}")
    print(f"sweep parity (#13462) applications: {len(sweep_parity_13462_applied)}")
    print(f"contract parity (#13588) applications: {len(parity_13588_applied)}")
    print(f"sweep parity (#13588) applications: {len(sweep_parity_13588_applied)}")
    print(f"contract parity (#185) applications: {len(parity_185_applied)}")
    print(f"contract parity (#13812) applications: {len(parity_13812_applied)}")
    print(f"sweep parity (#13812) applications: {len(sweep_parity_13812_applied)}")
    print(f"contract parity (#191) applications: {len(parity_191_applied)}")


if __name__ == "__main__":
    main()
