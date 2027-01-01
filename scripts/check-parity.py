#!/usr/bin/env python3
"""In-repo parity invariants for the v1 tool-contract surface.

Verifies what can be checked without the source checkout:
tool count, uniqueness, envelope/dispatch/router pins, the
verbatim ownership-map copy still hashing to the provenance pin, and
the seeded router_catalog section (every ordered tool has a row with
a closed-set cost, at least one canonical mark exists overall, and
intents are non-empty lists of at most 8 phrases).

The router_catalog validators also run as negative controls against
in-memory mutated copies (one deleted row, one corrupted cost); a
control that fails to trip is a broken check, so the script exits
nonzero. Exit nonzero on any mismatch.
"""
import copy
import hashlib
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FAILURES = []

SOURCE_COMMIT = "21101490edc904cc23f932a26ce32d2215a62ccd"
OWNERSHIP_SHA256 = "78194dd44405557de9298c329fecfb1f41249f4f9dbc0128395cd27e8d080807"
COST_SET = {"low", "moderate", "high"}


def check(cond, msg, sink=None):
    if sink is None:
        print(("ok  " if cond else "FAIL") + " " + msg)
        sink = FAILURES
    if not cond:
        sink.append(msg)


def check_catalog(doc, order, label, sink=None):
    """Router-catalog invariants; label names the copy under test."""
    catalog = doc.get("router_catalog")
    check(isinstance(catalog, dict), f"{label}: router_catalog section present", sink)
    if not isinstance(catalog, dict):
        return
    missing = [name for name in order if name not in catalog]
    check(not missing, f"{label}: every ordered tool has a catalog row", sink)
    if missing and sink is None:
        print(f"    missing: {missing[:5]}")
    bad_cost = sorted(
        name for name, row in catalog.items()
        if not isinstance(row, dict) or row.get("cost") not in COST_SET
    )
    check(not bad_cost, f"{label}: every catalog row has a closed-set cost", sink)
    if bad_cost and sink is None:
        print(f"    bad cost: {bad_cost[:5]}")
    canonical = sorted(
        name for name, row in catalog.items()
        if isinstance(row, dict) and row.get("canonical") is True
    )
    check(len(canonical) >= 1, f"{label}: at least one canonical mark exists", sink)
    bad_intents = sorted(
        name for name, row in catalog.items()
        if not isinstance(row, dict)
        or not isinstance(row.get("intents"), list)
        or not row["intents"]
        or len(row["intents"]) > 8
        or not all(isinstance(p, str) and p for p in row["intents"])
    )
    check(
        not bad_intents,
        f"{label}: every catalog row has a non-empty intent list of at most 8",
        sink,
    )
    if bad_intents and sink is None:
        print(f"    bad intents: {bad_intents[:5]}")


def check_titles(doc, label, sink=None):
    """Tool-title invariants: every registry and router tool carries a non-empty title."""
    for section in ("registry_tools", "router_tools"):
        tools = doc.get(section)
        check(isinstance(tools, list) and bool(tools), f"{label}: {section} section present", sink)
        if not isinstance(tools, list):
            continue
        missing_titles = sorted(
            tool.get("name", "<unnamed>")
            for tool in tools
            if not isinstance(tool, dict)
            or not isinstance(tool.get("title"), str)
            or not tool["title"].strip()
        )
        check(
            not missing_titles,
            f"{label}: every tool in {section} has a non-empty title",
            sink,
        )
        if missing_titles and sink is None:
            print(f"    missing titles in {section}: {missing_titles[:5]}")


def check_fields(doc, label, sink=None):
    """Universal fields-projection invariants: every tool declares the fields array property."""
    for section in ("registry_tools", "router_tools"):
        tools = doc.get(section)
        if not isinstance(tools, list):
            continue
        missing_fields = sorted(
            tool.get("name", "<unnamed>")
            for tool in tools
            if not isinstance(tool, dict)
            or not isinstance(tool.get("inputSchema"), dict)
            or not isinstance(tool["inputSchema"].get("properties"), dict)
            or not isinstance(tool["inputSchema"]["properties"].get("fields"), dict)
            or tool["inputSchema"]["properties"]["fields"].get("type") != "array"
        )
        check(
            not missing_fields,
            f"{label}: every tool in {section} declares universal fields property",
            sink,
        )
        if missing_fields and sink is None:
            print(f"    missing fields in {section}: {missing_fields[:5]}")


def load_router_tools_constants(router_tools_path):
    """Parse router tool names and limit constants from internal/router/tools.go."""
    text = router_tools_path.read_text(encoding="utf-8")
    consts = {}
    for name in ("FindToolName", "CallToolName", "BatchCallToolName"):
        match = re.search(rf'^\s*{name}\s*=\s*"([^"]+)"', text, re.MULTILINE)
        if match:
            consts[name] = match.group(1)
    for name in ("DefaultLimit", "MaxLimit", "MaxBatchCalls"):
        match = re.search(rf'^\s*{name}\s*=\s*(\d+)', text, re.MULTILINE)
        if match:
            consts[name] = int(match.group(1))
    return consts


def check_router_surface(tools_doc, defs_doc, router_consts, label, sink=None):
    """Router-surface invariants: tools.json matches internal/router/tools.go and router_tools."""
    surface = tools_doc.get("router_surface")
    check(isinstance(surface, dict), f"{label}: router_surface section present", sink)
    if not isinstance(surface, dict):
        return

    expected_names = [
        router_consts.get("FindToolName"),
        router_consts.get("CallToolName"),
        router_consts.get("BatchCallToolName"),
    ]
    surface_names = [
        surface.get("find_tool"),
        surface.get("call_tool"),
        surface.get("batch_call_tools"),
    ]
    check(
        all(isinstance(n, str) and bool(n) for n in expected_names)
        and surface_names == expected_names,
        f"{label}: router_surface tool names match internal/router/tools.go",
        sink,
    )
    check(
        surface.get("default_limit") == router_consts.get("DefaultLimit")
        and surface.get("max_limit") == router_consts.get("MaxLimit")
        and surface.get("max_batch_calls") == router_consts.get("MaxBatchCalls"),
        f"{label}: router_surface limits match internal/router/tools.go",
        sink,
    )
    note = surface.get("note", "")
    check(
        isinstance(note, str)
        and "TestToolRegistryCensusRouterSurface" not in note
        and "TestRouterSurfaceMatchesContract" in note,
        f"{label}: router_surface note references live TestRouterSurfaceMatchesContract",
        sink,
    )

    router_tools = defs_doc.get("router_tools")
    if isinstance(router_tools, list):
        def_names = [
            tool.get("name") for tool in router_tools if isinstance(tool, dict)
        ]
        check(
            def_names == surface_names,
            f"{label}: router_surface tool names match tool_definitions.json router_tools",
            sink,
        )
        batch_tool = next(
            (
                tool
                for tool in router_tools
                if isinstance(tool, dict) and tool.get("name") == surface.get("batch_call_tools")
            ),
            None,
        )
        batch_max_items = (
            batch_tool.get("inputSchema", {})
            .get("properties", {})
            .get("calls", {})
            .get("maxItems")
            if isinstance(batch_tool, dict)
            else None
        )
        check(
            batch_max_items == surface.get("max_batch_calls"),
            f"{label}: router_surface max_batch_calls matches batch_call_tools calls.maxItems",
            sink,
        )


def main():
    tools_path = ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
    doc = json.loads(tools_path.read_text())
    order = doc["registry"]["tool_order"]
    check(doc["contract_version"] == "v1", "contract version is v1")
    check(doc["registry"]["tool_count"] == 232, "registry count is 232")
    check(len(order) == 232, "tool_order has 232 entries")
    check(len(set(order)) == len(order), "tool names are unique")
    check(order[0] == "find_code", "first tool is find_code")
    check(
        order[169:173] == ["list_runtime_version_declarations", "search_dockerfile_installs", "search_php_configuration", "list_ssm_host_inventory"],
        "prior census tail stays at positions 169-172",
    )
    check(
        order[173:176] == ["list_cloud_resources", "count_cloud_resources", "list_iac_resources"],
        "Wave 2 #12223 cloud/IaC resource tools stay at positions 173-175",
    )
    check(
        order[176:179] == ["list_dns_records", "list_terraform_providers", "list_terraform_modules"],
        "Wave 3 #12224/#12225 DNS and Terraform catalog tools stay at positions 176-178",
    )
    check(
        order[179] == "trace_repo_to_infrastructure",
        "Wave 4 #12222 deployed-infrastructure trace tool stays at position 179",
    )
    check(
        order[180] == "list_deployment_config_inventory",
        "#12308 deployment-config inventory tool stays at position 180",
    )
    check(
        order[181:183] == ["list_toxic_exposure_combinations", "investigate_host_blast_radius"],
        "#12306 toxic-combination and host blast-radius tools stay at positions 181-182",
    )
    check(
        order[183] == "list_security_findings",
        "#12405 cloud security findings tool stays at position 183",
    )
    check(
        order[184:187] == ["list_kubernetes_resources", "count_kubernetes_resources", "get_kubernetes_topology"],
        "#12426 live Kubernetes tools stay at positions 184-186",
    )
    check(
        order[187:191] == ["count_security_findings", "correlate_cve_end_to_end", "get_devsecops_posture", "rank_remediation_actions"],
        "#106 DevSecOps tools stay at positions 187-190",
    )
    check(
        order[191:198] == [
            "list_observability_dashboards",
            "list_observability_rules",
            "list_observability_signals",
            "list_incidents",
            "list_pagerduty_services",
            "list_escalation_policies",
            "get_oncall_schedule",
        ],
        "#12237 observability & PagerDuty fleet tools stay at positions 191-197",
    )
    check(
        order[198] == "resolve_resource_owners",
        "#12459/#12463 resolve_resource_owners batch tool stays at position 198",
    )
    check(
        order[199:206] == [
            "count_compute_posture",
            "list_compute_posture",
            "get_security_remediation_progress",
            "count_trusted_advisor_checks",
            "list_trusted_advisor_checks",
            "list_trusted_advisor_resources",
            "count_ssm_host_inventory",
        ],
        "#12458 Wave 3 security posture, remediation progress, Trusted Advisor, and SSM EOL tools stay at positions 199-205",
    )
    check(
        order[206] == "get_repo_working_context",
        "#12645 get_repo_working_context stays at position 206",
    )
    check(
        order[207] == "get_ecosystem_dependency_graph",
        "#12675 get_ecosystem_dependency_graph stays at position 207",
    )
    check(
        order[208:219] == [
            "list_container_images",
            "list_package_dependency_chains",
            "list_dependencies",
            "list_repository_manifest_dependencies",
            "list_advisories",
            "get_vulnerability_detail",
            "list_sbom_components",
            "list_code_scanning_alerts",
            "list_secret_scanning_alerts",
            "list_ci_cd_runs",
            "list_ci_cd_deployments",
        ],
        "#12259 supply-chain parity tools stay at positions 208-218",
    )
    check(
        order[219:223] == [
            "list_vault_inventory",
            "list_work_items",
            "get_work_item_detail",
            "search_documentation",
        ],
        "#12264 Goal 5 parity tools stay at positions 219-222",
    )
    check(
        order[223:225] == [
            "get_security_findings_coverage",
            "get_security_cloudtrail_activity",
        ],
        "#136 Wave 3 security triage parity tools stay at positions 223-224",
    )
    check(
        order[225:228] == [
            "list_cloud_resource_types",
            "list_cloud_resource_relationships",
            "list_security_group_rules",
        ],
        "#144 cloud catalog, relationship, and security-group rule parity tools stay at positions 225-227",
    )
    check(
        order[228:230] == [
            "detect_changes",
            "get_repo_map",
        ],
        "#914 hosted codegraph parity tools stay at positions 228-229",
    )
    check(
        order[230:] == [
            "list_rule_packs",
            "describe_rule_pack",
        ],
        "tail tools are the two #13812 rule-pack tools at positions 230-231",
    )
    check(
        order[117:119] == ["list_service_api_endpoints", "list_service_downstream_consumers"],
        "list_service_api_endpoints and list_service_downstream_consumers sit at positions 117-118 per the source census",
    )
    check(
        doc["source"]["census_count_constant"] == 232,
        "census count constant is 232",
    )
    check(
        doc["source"]["commit"] == SOURCE_COMMIT,
        "source commit is eshu#12223 content 21101490ed",
    )
    check(
        doc["source"]["ownership_map"] == "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md",
        "ownership map path is go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md (in-tree server relocated from go/cmd/api)",
    )
    check(
        doc["envelope"]["mime_type"] == "application/eshu.envelope+json",
        "envelope MIME is application/eshu.envelope+json",
    )
    check(
        doc["dispatch_bounds"]["default_timeout"] == "30s",
        "dispatch timeout is 30s",
    )
    check(
        doc["dispatch_bounds"]["default_response_byte_budget"] == 65536,
        "response budget is 65536",
    )
    check(
        doc["router_surface"]["default_limit"] == 5
        and doc["router_surface"]["max_limit"] == 10
        and doc["router_surface"]["max_batch_calls"] == 5,
        "router limits are 5/10 and max_batch_calls is 5",
    )

    src_copy = ROOT / "docs" / "internal" / "source" / "CUTOVER_OWNERSHIP.md"
    digest = hashlib.sha256(src_copy.read_bytes()).hexdigest()
    check(
        digest == doc["source"]["ownership_map_sha256"],
        "verbatim ownership map matches provenance hash",
    )
    check(
        digest == OWNERSHIP_SHA256,
        "verbatim ownership map matches #12264 reseed hash",
    )

    defs_path = ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
    defs = json.loads(defs_path.read_text())
    router_consts = load_router_tools_constants(ROOT / "internal" / "router" / "tools.go")
    check(defs["contract_version"] == "v1", "definitions contract is v1")
    check_router_surface(doc, defs, router_consts, "seeded contract")
    check_catalog(defs, order, "seeded contract")
    check_titles(defs, "seeded contract")
    check_fields(defs, "seeded contract")

    # Seeded-violation negative controls: the same validators must FAIL on
    # a temp copy with one row deleted, one corrupted cost, and one missing title.
    # A control that stays green means the validator is blind, so the
    # script fails closed. Without a seeded section there is nothing to
    # mutate; the missing-section failure above already covers that.
    if not isinstance(defs.get("router_catalog"), dict):
        print("seeded-violation controls skipped: no router_catalog section")
        print(f"{len(FAILURES)} failure(s)", file=sys.stderr)
        return 1
    doomed = copy.deepcopy(defs)
    doomed["router_catalog"].pop(order[0])
    doomed_failures = []
    check_catalog(doomed, order, "deleted-row control", doomed_failures)
    spoiled = copy.deepcopy(defs)
    spoiled["router_catalog"][order[1]]["cost"] = "priceless"
    spoiled_failures = []
    check_catalog(spoiled, order, "corrupt-cost control", spoiled_failures)
    untitled_reg = copy.deepcopy(defs)
    untitled_reg["registry_tools"][0].pop("title", None)
    untitled_reg_failures = []
    check_titles(untitled_reg, "untitled-registry control", untitled_reg_failures)
    untitled_router = copy.deepcopy(defs)
    untitled_router["router_tools"][0]["title"] = "   "
    untitled_router_failures = []
    check_titles(untitled_router, "untitled-router control", untitled_router_failures)
    unfielded_reg = copy.deepcopy(defs)
    unfielded_reg["registry_tools"][0]["inputSchema"]["properties"].pop("fields", None)
    unfielded_reg_failures = []
    check_fields(unfielded_reg, "unfielded-registry control", unfielded_reg_failures)
    missing_batch_surface = copy.deepcopy(doc)
    missing_batch_surface["router_surface"].pop("batch_call_tools", None)
    missing_batch_surface_failures = []
    check_router_surface(
        missing_batch_surface,
        defs,
        router_consts,
        "missing-batch-router-surface control",
        missing_batch_surface_failures,
    )
    drifted_batch_limit = copy.deepcopy(doc)
    drifted_batch_limit["router_surface"]["max_batch_calls"] = 99
    drifted_batch_limit_failures = []
    check_router_surface(
        drifted_batch_limit,
        defs,
        router_consts,
        "drifted-batch-limit control",
        drifted_batch_limit_failures,
    )
    check(
        bool(doomed_failures)
        and bool(spoiled_failures)
        and bool(untitled_reg_failures)
        and bool(untitled_router_failures)
        and bool(unfielded_reg_failures)
        and bool(missing_batch_surface_failures)
        and bool(drifted_batch_limit_failures),
        "seeded-violation controls trip (deleted row, corrupt cost, missing titles, missing fields, router surface drift)",
    )
    if not doomed_failures:
        print("    control broken: deleted row stayed green")
    if not spoiled_failures:
        print("    control broken: corrupt cost stayed green")
    if not untitled_reg_failures:
        print("    control broken: untitled registry tool stayed green")
    if not untitled_router_failures:
        print("    control broken: untitled router tool stayed green")

    if FAILURES:
        print(f"{len(FAILURES)} failure(s)", file=sys.stderr)
        return 1
    print("all parity checks passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
