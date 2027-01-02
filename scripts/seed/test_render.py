#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Unit tests for scripts/seed/render.py (idempotency and edge contracts)."""

import copy
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import render  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
PRE_12319_FIXTURE_PATH = (
    Path(__file__).resolve().parent / "testdata" / "pre_12319_affected_tools.json"
)
PRE_12303_FIXTURE_PATH = (
    Path(__file__).resolve().parent / "testdata" / "pre_12303_affected_tools.json"
)
PRE_12308_FIXTURE_PATH = (
    Path(__file__).resolve().parent / "testdata" / "pre_12308_affected_tools.json"
)
PRE_12306_FIXTURE_PATH = (
    Path(__file__).resolve().parent / "testdata" / "pre_12306_affected_tools.json"
)
PRE_12405_FIXTURE_PATH = (
    Path(__file__).resolve().parent / "testdata" / "pre_12405_affected_tools.json"
)
AFFECTED_12319_TOOLS = (
    "list_advisory_evidence",
    "search_file_content",
    "resolve_entity",
)
AFFECTED_12303_TOOLS = (
    "list_cloud_resource_inventory",
    "list_dns_records",
)
AFFECTED_12306_TOOLS = (
    "list_toxic_exposure_combinations",
    "investigate_host_blast_radius",
)
AFFECTED_12405_NEW_TOOLS = ("list_security_findings",)
AFFECTED_12426_NEW_TOOLS = (
    "list_kubernetes_resources",
    "count_kubernetes_resources",
    "get_kubernetes_topology",
)
AFFECTED_106_NEW_TOOLS = (
    "count_security_findings",
    "correlate_cve_end_to_end",
    "get_devsecops_posture",
    "rank_remediation_actions",
)
EXPECTED_SOURCE_NOTE = (
    "Served definitions are 21101490ed seed facts plus documented post-pin "
    "#12312/#12314/#12315/#12303/#12308/#12306/#12405/#12426/#106/#110/#12237/#12459/#12458/#12645/#12631/#12675/#12697/#12709/#12710/#12711/#12259/#12264/#135/#136/#141/#144/#914/#13462/#13588/#185/#13812/#191 overlays; tools/list serves registry_tools in order."
)


def _load_pre_12319_fixture():
    return json.loads(PRE_12319_FIXTURE_PATH.read_text(encoding="utf-8"))


def _load_pre_12303_fixture():
    return json.loads(PRE_12303_FIXTURE_PATH.read_text(encoding="utf-8"))


def _load_pre_12308_fixture():
    return json.loads(PRE_12308_FIXTURE_PATH.read_text(encoding="utf-8"))


def _load_pre_12306_fixture():
    return json.loads(PRE_12306_FIXTURE_PATH.read_text(encoding="utf-8"))


def _load_pre_12405_fixture():
    return json.loads(PRE_12405_FIXTURE_PATH.read_text(encoding="utf-8"))


def _canonical_json_sha256(value):
    canonical = json.dumps(value, sort_keys=True, separators=(",", ":")).encode("utf-8")
    return hashlib.sha256(canonical).hexdigest()


def _strip_107_router_anchors(defs_doc):
    """Remove the 6 eshu-mcp#107 security/cloud anchors from find_tool in place."""
    for tool in defs_doc.get("router_tools", []):
        if tool.get("name") != "find_tool":
            continue
        anchor_props = (
            tool.get("inputSchema", {})
            .get("properties", {})
            .get("anchors", {})
            .get("properties")
        )
        if isinstance(anchor_props, dict):
            for key in render.ROUTER_SECURITY_CLOUD_ANCHORS:
                anchor_props.pop(key, None)


def _strip_109_find_tool_name(defs_doc):
    """Remove the eshu-mcp#109 exact-name overlay from find_tool in place."""
    for tool in defs_doc.get("router_tools", []):
        if tool.get("name") != "find_tool":
            continue
        schema = tool.get("inputSchema")
        if not isinstance(schema, dict):
            continue
        props = schema.get("properties")
        if isinstance(props, dict):
            props.pop("name", None)
        if schema.get("required") == []:
            schema["required"] = ["intent"]


def _untouched_definitions_sha256(defs_doc):
    """SHA-256 of every tool_definitions.json region outside the 3 #12319 tools and source.note."""
    untouched = copy.deepcopy(defs_doc)
    source = untouched.get("source")
    if isinstance(source, dict):
        source.pop("note", None)
    untouched["registry_tools"] = [
        {"name": tool["name"]}
        if isinstance(tool, dict) and tool.get("name") in AFFECTED_12319_TOOLS
        else tool
        for tool in untouched.get("registry_tools", [])
    ]
    return _canonical_json_sha256(untouched)


def _untouched_sweep_sha256(sweep_doc):
    """SHA-256 of every sweep_resolutions.json entry other than list_advisory_evidence."""
    untouched = {
        name: value
        for name, value in sweep_doc.items()
        if name != "list_advisory_evidence"
    }
    return _canonical_json_sha256(untouched)


def _build_pre_12319_seed_facts(defs_doc, sweep_doc, fixture, strip_advisory_edge_sentence=False):
    """Build seed facts substituting the 3 #12319 tools from the independent ef32760 fixture."""
    fixture_tools = fixture["registry_tools"]
    fixture_sweep = fixture["sweep_resolutions"]

    raw_registry = []
    for tool in defs_doc["registry_tools"]:
        name = tool["name"]
        src = fixture_tools[name] if name in fixture_tools else tool
        desc = src["description"]
        if strip_advisory_edge_sentence and name == "list_advisory_evidence":
            for sentence in render.EDGE_CONTRACT_SENTENCES["list_advisory_evidence"]:
                desc = desc.replace(" " + sentence, "")
        raw_registry.append(
            {
                "name": src["name"],
                "description": desc,
                "input_schema": copy.deepcopy(src["inputSchema"]),
            }
        )

    raw_router_pair = []
    for tool in defs_doc["router_tools"]:
        schema = copy.deepcopy(tool["inputSchema"])
        schema.pop("additionalProperties", None)
        if tool["name"] == "find_tool":
            anchor_props = schema.get("properties", {}).get("anchors", {}).get("properties")
            if isinstance(anchor_props, dict):
                for key in render.ROUTER_SECURITY_CLOUD_ANCHORS:
                    anchor_props.pop(key, None)
            props = schema.get("properties")
            if isinstance(props, dict):
                props.pop("name", None)
            if schema.get("required") == []:
                schema["required"] = ["intent"]
        raw_router_pair.append(
            {
                "name": tool["name"],
                "description": tool["description"],
                "input_schema": schema,
            }
        )

    raw_resolutions = copy.deepcopy(sweep_doc)
    for name in AFFECTED_12319_TOOLS:
        raw_resolutions[name] = copy.deepcopy(fixture_sweep[name])

    return {
        "source_constants": defs_doc["source"]["bounds"],
        "registry": raw_registry,
        "router_pair": raw_router_pair,
        "examples": defs_doc["examples"],
        "core_router_names": defs_doc["core_router_names"],
        "production_hidden": defs_doc["production_hidden"],
        "router_catalog": defs_doc["router_catalog"],
        "resolutions": raw_resolutions,
    }


def _compare_affected_parity(rendered_defs, served_defs, rendered_sweep, served_sweep, fixture):
    """Compare source.note, all 3 #12319 tools, and untouched ef32760 regions."""
    mismatches = []

    expected_defs_sha = fixture["untouched_definitions_sha256"]
    served_defs_sha = _untouched_definitions_sha256(served_defs)
    rendered_defs_sha = _untouched_definitions_sha256(rendered_defs)
    if served_defs_sha != expected_defs_sha:
        mismatches.append(
            f"served tool_definitions.json untouched_definitions_sha256 mismatch: "
            f"{served_defs_sha} != {expected_defs_sha}"
        )
    if rendered_defs_sha != expected_defs_sha:
        mismatches.append(
            f"rendered tool_definitions.json untouched_definitions_sha256 mismatch: "
            f"{rendered_defs_sha} != {expected_defs_sha}"
        )

    expected_sweep_sha = fixture["untouched_sweep_sha256"]
    served_sweep_sha = _untouched_sweep_sha256(served_sweep)
    rendered_sweep_sha = _untouched_sweep_sha256(rendered_sweep)
    if served_sweep_sha != expected_sweep_sha:
        mismatches.append(
            f"served sweep_resolutions.json untouched_sweep_sha256 mismatch: "
            f"{served_sweep_sha} != {expected_sweep_sha}"
        )
    if rendered_sweep_sha != expected_sweep_sha:
        mismatches.append(
            f"rendered sweep_resolutions.json untouched_sweep_sha256 mismatch: "
            f"{rendered_sweep_sha} != {expected_sweep_sha}"
        )

    rendered_note = rendered_defs.get("source", {}).get("note")
    served_note = served_defs.get("source", {}).get("note")
    if rendered_note != EXPECTED_SOURCE_NOTE:
        mismatches.append(f"rendered source.note mismatch: {rendered_note!r}")
    if served_note != rendered_note:
        mismatches.append(f"served source.note mismatch: {served_note!r} != {rendered_note!r}")

    rendered_by_name = {tool["name"]: tool for tool in rendered_defs["registry_tools"]}
    served_by_name = {tool["name"]: tool for tool in served_defs["registry_tools"]}
    for name in AFFECTED_12319_TOOLS:
        if rendered_by_name.get(name) != served_by_name.get(name):
            mismatches.append(f"tool_definitions.json mismatch for {name}")
        if rendered_sweep.get(name) != served_sweep.get(name):
            mismatches.append(f"sweep_resolutions.json mismatch for {name}")

    return mismatches


def _render_from_pre_12319_fixture(
    tools_src, defs_doc, sweep_doc, fixture, tmp_path, strip_advisory_edge_sentence=False
):
    tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
    facts = _build_pre_12319_seed_facts(
        defs_doc,
        sweep_doc,
        fixture,
        strip_advisory_edge_sentence=strip_advisory_edge_sentence,
    )

    contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
    dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
    contract_dir.mkdir(parents=True, exist_ok=True)
    dispatch_dir.mkdir(parents=True, exist_ok=True)
    shutil.copy2(tools_src, contract_dir / "tools.json")

    facts_path = tmp_path / "pre-12319-facts.json"
    facts_path.write_text(json.dumps(facts), encoding="utf-8")

    cmd = [
        sys.executable,
        "-B",
        str(Path(__file__).resolve().parent / "render.py"),
        "--facts",
        str(facts_path),
        "--commit",
        tools_doc["source"]["commit"],
        "--ownership-sha256",
        tools_doc["source"]["ownership_map_sha256"],
        "--root",
        str(tmp_path),
    ]
    subprocess.run(cmd, check=True, capture_output=True, text=True)

    rendered_tools = (tmp_path / "contracts/tool-registry/v1/tools.json").read_bytes()
    rendered_defs = (tmp_path / "contracts/tool-registry/v1/tool_definitions.json").read_bytes()
    rendered_sweep = (tmp_path / "internal/dispatch/testdata/sweep_resolutions.json").read_bytes()
    return cmd, rendered_tools, rendered_defs, rendered_sweep


class RenderTest(unittest.TestCase):
    def test_apply_router_closed_world_sets_and_stays_idempotent(self):
        definitions = {
            "router_tools": [
                {"name": "find_tool", "inputSchema": {"type": "object", "properties": {}}},
                {"name": "call_tool", "inputSchema": {"type": "object", "properties": {}}},
            ]
        }
        first = render.apply_router_closed_world(definitions)
        self.assertEqual(len(first), 2)
        for tool in definitions["router_tools"]:
            self.assertIs(tool["inputSchema"]["additionalProperties"], False)

        second = render.apply_router_closed_world(definitions)
        self.assertEqual(second, [])

    def test_apply_router_security_cloud_anchors_sets_and_stays_idempotent(self):
        definitions = {
            "router_tools": [
                {
                    "name": "find_tool",
                    "inputSchema": {
                        "type": "object",
                        "properties": {
                            "anchors": {
                                "type": "object",
                                "properties": {
                                    "environment": {"type": "string", "description": "Environment name."},
                                    "repo_id": {"type": "string", "description": "Repository id."},
                                    "service_id": {"type": "string", "description": "Service id."},
                                    "workload_id": {"type": "string", "description": "Workload id."},
                                },
                            }
                        },
                    },
                },
                {"name": "call_tool", "inputSchema": {"type": "object", "properties": {}}},
            ]
        }
        first = render.apply_router_security_cloud_anchors(definitions)
        self.assertEqual(len(first), 6)
        props = definitions["router_tools"][0]["inputSchema"]["properties"]["anchors"]["properties"]
        for key in render.ROUTER_SECURITY_CLOUD_ANCHORS:
            self.assertIn(key, props)
            self.assertEqual(props[key]["type"], "string")

        # Idempotent on re-run and preserves any future upstream description override.
        self.assertEqual(render.apply_router_security_cloud_anchors(definitions), [])
        props["cve_id"]["description"] = "Future upstream CVE wording."
        self.assertEqual(render.apply_router_security_cloud_anchors(definitions), [])
        self.assertEqual(props["cve_id"]["description"], "Future upstream CVE wording.")

    def test_apply_router_find_tool_exact_name_sets_and_stays_idempotent(self):
        definitions = {
            "router_tools": [
                {
                    "name": "find_tool",
                    "inputSchema": {
                        "type": "object",
                        "properties": {"intent": {"type": "string"}},
                        "required": ["intent"],
                    },
                },
                {"name": "call_tool", "inputSchema": {"type": "object", "properties": {}, "required": ["name", "arguments"]}},
            ]
        }
        first = render.apply_router_find_tool_exact_name(definitions)
        self.assertEqual(len(first), 2)
        schema = definitions["router_tools"][0]["inputSchema"]
        self.assertIn("name", schema["properties"])
        self.assertEqual(schema["properties"]["name"]["type"], "string")
        self.assertEqual(schema["required"], [])
        self.assertNotIn("anyOf", schema)

        # Idempotent on re-run and preserves future upstream description.
        self.assertEqual(render.apply_router_find_tool_exact_name(definitions), [])
        schema["properties"]["name"]["description"] = "Future upstream name wording."
        self.assertEqual(render.apply_router_find_tool_exact_name(definitions), [])
        self.assertEqual(schema["properties"]["name"]["description"], "Future upstream name wording.")

    def test_render_cli_idempotent_and_rejects_duplicate_tools(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))

        # Strip router_tools additionalProperties and #107 anchors to simulate raw seed facts.
        raw_router_pair = []
        for tool in defs_doc["router_tools"]:
            schema = copy.deepcopy(tool["inputSchema"])
            schema.pop("additionalProperties", None)
            if tool["name"] == "find_tool":
                anchor_props = schema.get("properties", {}).get("anchors", {}).get("properties")
                if isinstance(anchor_props, dict):
                    for key in render.ROUTER_SECURITY_CLOUD_ANCHORS:
                        anchor_props.pop(key, None)
            raw_router_pair.append(
                {
                    "name": tool["name"],
                    "description": tool["description"],
                    "input_schema": schema,
                }
            )

        facts = {
            "source_constants": defs_doc["source"]["bounds"],
            "registry": [
                {
                    "name": tool["name"],
                    "description": tool["description"],
                    "input_schema": tool["inputSchema"],
                }
                for tool in defs_doc["registry_tools"]
            ],
            "router_pair": raw_router_pair,
            "examples": defs_doc["examples"],
            "core_router_names": defs_doc["core_router_names"],
            "production_hidden": defs_doc["production_hidden"],
            "router_catalog": defs_doc["router_catalog"],
            "resolutions": {
                name: [{"label": "ok", "method": "GET", "path": "/"}]
                for name in tools_doc["registry"]["tool_order"]
            },
        }

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            shutil.copy2(tools_src, contract_dir / "tools.json")

            facts_path = tmp_path / "seed-facts.json"
            facts_path.write_text(json.dumps(facts), encoding="utf-8")

            cmd = [
                sys.executable,
                "-B",
                str(Path(__file__).resolve().parent / "render.py"),
                "--facts",
                str(facts_path),
                "--commit",
                "deadbeef" * 5,
                "--ownership-sha256",
                "cafebabe" * 8,
                "--root",
                str(tmp_path),
            ]
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            run1 = {
                p: (tmp_path / p).read_bytes()
                for p in (
                    "contracts/tool-registry/v1/tools.json",
                    "contracts/tool-registry/v1/tool_definitions.json",
                    "internal/dispatch/testdata/sweep_resolutions.json",
                )
            }
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            for p, first_bytes in run1.items():
                self.assertEqual((tmp_path / p).read_bytes(), first_bytes, f"{p} drifted on re-run")

            rendered_tools = json.loads(run1["contracts/tool-registry/v1/tools.json"])
            self.assertEqual(
                rendered_tools["source"]["ownership_map"],
                "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md",
            )
            self.assertEqual(rendered_tools["registry"]["tool_count"], 232)
            self.assertEqual(
                rendered_tools["registry"]["tool_order"][-56:],
                [
                    "list_dns_records",
                    "list_terraform_providers",
                    "list_terraform_modules",
                    "trace_repo_to_infrastructure",
                    "list_deployment_config_inventory",
                    "list_toxic_exposure_combinations",
                    "investigate_host_blast_radius",
                    "list_security_findings",
                    "list_kubernetes_resources",
                    "count_kubernetes_resources",
                    "get_kubernetes_topology",
                    "count_security_findings",
                    "correlate_cve_end_to_end",
                    "get_devsecops_posture",
                    "rank_remediation_actions",
                    "list_observability_dashboards",
                    "list_observability_rules",
                    "list_observability_signals",
                    "list_incidents",
                    "list_pagerduty_services",
                    "list_escalation_policies",
                    "get_oncall_schedule",
                    "resolve_resource_owners",
                    "count_compute_posture",
                    "list_compute_posture",
                    "get_security_remediation_progress",
                    "count_trusted_advisor_checks",
                    "list_trusted_advisor_checks",
                    "list_trusted_advisor_resources",
                    "count_ssm_host_inventory",
                    "get_repo_working_context",
                    "get_ecosystem_dependency_graph",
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
                    "list_vault_inventory",
                    "list_work_items",
                    "get_work_item_detail",
                    "search_documentation",
                    "get_security_findings_coverage",
                    "get_security_cloudtrail_activity",
                    "list_cloud_resource_types",
                    "list_cloud_resource_relationships",
                    "list_security_group_rules",
                    "detect_changes",
                    "get_repo_map",
                    "list_rule_packs",
                    "describe_rule_pack",
                ],
            )
            rendered_defs = json.loads(run1["contracts/tool-registry/v1/tool_definitions.json"])
            for tool in rendered_defs["router_tools"]:
                self.assertIs(tool["inputSchema"]["additionalProperties"], False)
                if tool["name"] == "find_tool":
                    anchor_props = tool["inputSchema"]["properties"]["anchors"]["properties"]
                    for key in render.ROUTER_SECURITY_CLOUD_ANCHORS:
                        self.assertIn(key, anchor_props)
                    self.assertIn("name", tool["inputSchema"]["properties"])
                    self.assertEqual(tool["inputSchema"]["required"], [])

            bad_facts = dict(facts)
            bad_facts["registry"] = list(facts["registry"]) + [facts["registry"][0]]
            bad_path = tmp_path / "bad-facts.json"
            bad_path.write_text(json.dumps(bad_facts), encoding="utf-8")
            bad_cmd = list(cmd)
            bad_cmd[bad_cmd.index("--facts") + 1] = str(bad_path)
            proc = subprocess.run(bad_cmd, capture_output=True, text=True)
            self.assertNotEqual(proc.returncode, 0)

    def test_render_cli_reproduces_12319_parity_from_pre_12319_seed_facts(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture = _load_pre_12319_fixture()

        self.assertEqual(fixture["source_commit"], "ef32760")
        self.assertEqual(set(fixture["registry_tools"].keys()), set(AFFECTED_12319_TOOLS))
        self.assertEqual(set(fixture["sweep_resolutions"].keys()), set(AFFECTED_12319_TOOLS))
        self.assertEqual(len(fixture["untouched_definitions_sha256"]), 64)
        self.assertEqual(len(fixture["untouched_sweep_sha256"]), 64)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            cmd, rendered_tools, rendered_defs, rendered_sweep = _render_from_pre_12319_fixture(
                tools_src, defs_doc, sweep_doc, fixture, tmp_path
            )

            parsed_defs = json.loads(rendered_defs)
            parsed_sweep = json.loads(rendered_sweep)

            mismatches = _compare_affected_parity(
                parsed_defs, defs_doc, parsed_sweep, sweep_doc, fixture
            )
            self.assertEqual(mismatches, [], f"affected parity mismatches: {mismatches}")

            self.assertEqual(rendered_tools, tools_src.read_bytes(), "tools.json drifted from committed copy")
            self.assertEqual(rendered_defs, defs_src.read_bytes(), "tool_definitions.json drifted from committed copy")
            self.assertEqual(rendered_sweep, sweep_src.read_bytes(), "sweep_resolutions.json drifted from committed copy")

            self.assertEqual(parsed_defs["source"]["note"], EXPECTED_SOURCE_NOTE)
            self.assertEqual(defs_doc["source"]["note"], EXPECTED_SOURCE_NOTE)

            by_name = {tool["name"]: tool for tool in parsed_defs["registry_tools"]}
            committed_by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
            for name in AFFECTED_12319_TOOLS:
                self.assertEqual(by_name[name], committed_by_name[name], f"{name} definition drifted")
                self.assertEqual(parsed_sweep[name], sweep_doc[name], f"{name} sweep resolution drifted")

            advisory = by_name["list_advisory_evidence"]
            self.assertIn("detail", advisory["inputSchema"]["properties"])
            self.assertEqual(advisory["inputSchema"]["properties"]["detail"]["enum"], ["summary", "handles", "full"])
            self.assertEqual(advisory["inputSchema"]["properties"]["limit"]["default"], 10)
            self.assertIn("detail=summary", advisory["description"])
            self.assertIn("Provide at least one of cve_id", advisory["description"])

            search = by_name["search_file_content"]
            self.assertEqual(search["inputSchema"]["properties"]["group_by"]["enum"], ["repo_id"])
            self.assertEqual(search["inputSchema"]["properties"]["order"]["enum"], ["ordered", "unordered"])
            self.assertEqual(search["inputSchema"]["properties"]["order"]["default"], "ordered")
            self.assertIn('group_by="repo_id"', search["description"])

            resolve = by_name["resolve_entity"]
            self.assertIn("cloud_resource", resolve["description"])
            self.assertIn("find_infra_resources", resolve["description"])
            self.assertIn("cloud_resource", resolve["inputSchema"]["properties"]["type"]["description"])

            self.assertEqual(parsed_sweep["list_advisory_evidence"][0]["query"]["detail"], "summary")

            # Re-rendering over the already-rendered outputs is byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((tmp_path / "contracts/tool-registry/v1/tools.json").read_bytes(), rendered_tools)
            self.assertEqual((tmp_path / "contracts/tool-registry/v1/tool_definitions.json").read_bytes(), rendered_defs)
            self.assertEqual((tmp_path / "internal/dispatch/testdata/sweep_resolutions.json").read_bytes(), rendered_sweep)

        # Raw pre-#61 seed facts (without the #61 selector sentence on list_advisory_evidence)
        # also reproduce the exact same byte-identical tool_definitions.json.
        with tempfile.TemporaryDirectory() as tmp_raw:
            _, _, rendered_defs_raw, rendered_sweep_raw = _render_from_pre_12319_fixture(
                tools_src,
                defs_doc,
                sweep_doc,
                fixture,
                Path(tmp_raw),
                strip_advisory_edge_sentence=True,
            )
            self.assertEqual(rendered_defs_raw, defs_src.read_bytes())
            self.assertEqual(rendered_sweep_raw, sweep_src.read_bytes())

    def test_parity_comparator_rejects_pass_through_mutation(self):
        """RED/GREEN guard: mutating any pass-through field on a served artifact must fail."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture = _load_pre_12319_fixture()

        with tempfile.TemporaryDirectory() as tmp:
            _, _, rendered_defs_bytes, rendered_sweep_bytes = _render_from_pre_12319_fixture(
                tools_src, defs_doc, sweep_doc, fixture, Path(tmp)
            )

        rendered_defs = json.loads(rendered_defs_bytes)
        rendered_sweep = json.loads(rendered_sweep_bytes)

        # GREEN: committed served artifacts match rendered output from independent ef32760 fixture.
        self.assertEqual(
            _compare_affected_parity(rendered_defs, defs_doc, rendered_sweep, sweep_doc, fixture),
            [],
        )

        # RED 1: hand-editing a pass-through tail of search_file_content's description fails.
        mutated_defs = copy.deepcopy(defs_doc)
        for tool in mutated_defs["registry_tools"]:
            if tool["name"] == "search_file_content":
                tool["description"] += " HAND-EDITED-TAIL-SENTENCE."
                break
        mismatches = _compare_affected_parity(
            rendered_defs, mutated_defs, rendered_sweep, sweep_doc, fixture
        )
        self.assertTrue(
            any("search_file_content" in item for item in mismatches),
            f"expected search_file_content mismatch, got {mismatches!r}",
        )

        # RED 2: mutating source.note in the served artifact fails.
        mutated_note_defs = copy.deepcopy(defs_doc)
        mutated_note_defs["source"]["note"] = "Served definitions are verbatim source facts."
        note_mismatches = _compare_affected_parity(
            rendered_defs, mutated_note_defs, rendered_sweep, sweep_doc, fixture
        )
        self.assertTrue(
            any("source.note" in item for item in note_mismatches),
            f"expected source.note mismatch, got {note_mismatches!r}",
        )

        # RED 3: mutating a pass-through field in sweep_resolutions.json fails.
        mutated_sweep = copy.deepcopy(sweep_doc)
        mutated_sweep["list_advisory_evidence"][0]["query"]["limit"] = "99"
        sweep_mismatches = _compare_affected_parity(
            rendered_defs, defs_doc, rendered_sweep, mutated_sweep, fixture
        )
        self.assertTrue(
            any("list_advisory_evidence" in item for item in sweep_mismatches),
            f"expected list_advisory_evidence sweep mismatch, got {sweep_mismatches!r}",
        )

        # RED 4: hand-editing an untouched pass-through tool (search_entity_content) fails
        # the independent ef32760 untouched_definitions_sha256 pin.
        mutated_passthrough_defs = copy.deepcopy(defs_doc)
        for tool in mutated_passthrough_defs["registry_tools"]:
            if tool["name"] == "search_entity_content":
                tool["description"] += " HAND-EDITED-PASSTHROUGH-SENTENCE."
                break
        passthrough_mismatches = _compare_affected_parity(
            rendered_defs, mutated_passthrough_defs, rendered_sweep, sweep_doc, fixture
        )
        self.assertTrue(
            any("untouched_definitions_sha256" in item for item in passthrough_mismatches),
            f"expected untouched_definitions_sha256 mismatch, got {passthrough_mismatches!r}",
        )

        # RED 5: hand-editing an untouched pass-through sweep entry fails
        # the independent ef32760 untouched_sweep_sha256 pin.
        mutated_passthrough_sweep = copy.deepcopy(sweep_doc)
        mutated_passthrough_sweep["search_entity_content"][0]["body"]["limit"] = 99
        passthrough_sweep_mismatches = _compare_affected_parity(
            rendered_defs, defs_doc, rendered_sweep, mutated_passthrough_sweep, fixture
        )
        self.assertTrue(
            any("untouched_sweep_sha256" in item for item in passthrough_sweep_mismatches),
            f"expected untouched_sweep_sha256 mismatch, got {passthrough_sweep_mismatches!r}",
        )

    def test_apply_parity_12319_overlays_are_idempotent(self):
        fixture = _load_pre_12319_fixture()
        definitions = {
            "registry_tools": [
                copy.deepcopy(fixture["registry_tools"][name])
                for name in AFFECTED_12319_TOOLS
            ]
        }
        resolutions = copy.deepcopy(fixture["sweep_resolutions"])

        first_defs = render.apply_contract_parity_12319(definitions)
        self.assertEqual(len(first_defs), 8)
        self.assertEqual(render.apply_contract_parity_12319(definitions), [])

        first_sweep = render.apply_sweep_parity_12319(resolutions)
        self.assertEqual(len(first_sweep), 1)
        self.assertEqual(render.apply_sweep_parity_12319(resolutions), [])

    def test_apply_parity_12319_overlays_leave_reworded_future_facts_untouched(self):
        future_defs = {
            "registry_tools": [
                {
                    "name": "list_advisory_evidence",
                    "description": "Future eshu wording for advisory evidence (rewritten by a later upstream commit).",
                    "inputSchema": {"type": "object", "properties": {"limit": {"type": "integer", "default": 50}}},
                },
                {
                    "name": "search_file_content",
                    "description": "Future eshu wording for file content search.",
                    "inputSchema": {"type": "object", "properties": {}},
                },
                {
                    "name": "resolve_entity",
                    "description": "Future eshu wording for entity resolution.",
                    "inputSchema": {"type": "object", "properties": {"type": {"type": "string", "description": "Future type wording."}}},
                },
            ]
        }
        snapshot_defs = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_12319(future_defs), [])
        self.assertEqual(future_defs, snapshot_defs)

        future_sweep = {
            "list_advisory_evidence": [
                {
                    "path": "/api/v0/supply-chain/advisories/evidence",
                    "query": {"repository_id": "$REPO", "limit": "5", "future_param": "1"},
                }
            ]
        }
        snapshot_sweep = copy.deepcopy(future_sweep)
        self.assertEqual(render.apply_sweep_parity_12319(future_sweep), [])
        self.assertEqual(future_sweep, snapshot_sweep)

    def test_apply_parity_12319_overlays_leave_marker_retained_future_facts_untouched(self):
        """Future rewordings that keep the pre-#12319 opening/marker text must pass through untouched."""
        fixture = _load_pre_12319_fixture()
        advisory_pre_raw = fixture["registry_tools"]["list_advisory_evidence"]["description"].replace(
            " " + render.EDGE_CONTRACT_SENTENCES["list_advisory_evidence"][0], ""
        )
        search_pre_opening = (
            "Search indexed file content across repositories (substring match, "
            "ordered by repository then path)."
        )
        future_defs = {
            "registry_tools": [
                {
                    "name": "list_advisory_evidence",
                    "description": advisory_pre_raw + " Future upstream sentence defaulting to detail=brief and limit=25.",
                    "inputSchema": {
                        "type": "object",
                        "properties": {
                            "detail": {"type": "string", "enum": ["brief"]},
                            "limit": {"type": "integer", "default": 25},
                        },
                    },
                },
                {
                    "name": "search_file_content",
                    "description": search_pre_opening + " Future upstream search wording with a new tail.",
                    "inputSchema": {"type": "object", "properties": {}},
                },
            ]
        }
        # Also test a second case where list_advisory_evidence retains the full edge-appended
        # pre-#12319 description plus an extra future sentence.
        future_defs_with_edge_tail = {
            "registry_tools": [
                {
                    "name": "list_advisory_evidence",
                    "description": fixture["registry_tools"]["list_advisory_evidence"]["description"] + " Extra future note.",
                    "inputSchema": {"type": "object", "properties": {"limit": {"type": "integer", "default": 50}}},
                },
            ]
        }
        snapshot_defs = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_12319(future_defs), [])
        self.assertEqual(future_defs, snapshot_defs)

        snapshot_edge_tail = copy.deepcopy(future_defs_with_edge_tail)
        self.assertEqual(render.apply_contract_parity_12319(future_defs_with_edge_tail), [])
        self.assertEqual(future_defs_with_edge_tail, snapshot_edge_tail)

    def test_render_cli_reproduces_12303_parity_from_pre_12303_seed_facts(self):
        """render.py reproduces committed tool_definitions.json from independent pre-#12303 (b3f62e2) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture_12303 = _load_pre_12303_fixture()
        fixture_12319 = _load_pre_12319_fixture()

        self.assertEqual(fixture_12303["source_commit"], "b3f62e2")
        self.assertEqual(set(fixture_12303["registry_tools"].keys()), set(AFFECTED_12303_TOOLS))
        self.assertEqual(set(fixture_12303["sweep_resolutions"].keys()), set(AFFECTED_12303_TOOLS))

        # Build pre-#12303 seed facts from the independent frozen b3f62e2 entries (plus pre-#12319 entries)
        # so render.py must apply BOTH #12319 and #12303 contract + sweep overlays to reproduce the committed files.
        facts = _build_pre_12319_seed_facts(defs_doc, sweep_doc, fixture_12319)
        pre_12303_tools = fixture_12303["registry_tools"]
        for entry in facts["registry"]:
            name = entry["name"]
            if name in pre_12303_tools:
                src = pre_12303_tools[name]
                entry["description"] = src["description"]
                entry["input_schema"] = copy.deepcopy(src["inputSchema"])
        for name, pre_rows in fixture_12303["sweep_resolutions"].items():
            facts["resolutions"][name] = copy.deepcopy(pre_rows)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            shutil.copy2(tools_src, contract_dir / "tools.json")

            facts_path = tmp_path / "pre-12303-seed-facts.json"
            facts_path.write_text(json.dumps(facts), encoding="utf-8")

            cmd = [
                sys.executable,
                "-B",
                str(Path(__file__).resolve().parent / "render.py"),
                "--facts",
                str(facts_path),
                "--commit",
                defs_doc["source"]["commit"],
                "--ownership-sha256",
                tools_doc["source"]["ownership_map_sha256"],
                "--root",
                str(tmp_path),
            ]
            subprocess.run(cmd, check=True, capture_output=True, text=True)

            rendered_defs = (contract_dir / "tool_definitions.json").read_bytes()
            rendered_sweep = (dispatch_dir / "sweep_resolutions.json").read_bytes()
            self.assertEqual(
                rendered_defs,
                defs_src.read_bytes(),
                "tool_definitions.json drifted when re-rendered from independent pre-#12303 (b3f62e2) facts",
            )
            self.assertEqual(
                rendered_sweep,
                sweep_src.read_bytes(),
                "sweep_resolutions.json drifted when re-rendered from independent pre-#12303 (b3f62e2) facts",
            )
            parsed = json.loads(rendered_defs)
            by_name = {tool["name"]: tool for tool in parsed["registry_tools"]}
            for name in AFFECTED_12303_TOOLS:
                props = by_name[name]["inputSchema"]["properties"]
                self.assertEqual(props["provider"]["enum"], ["aws", "gcp", "azure", "cloudflare"])
                self.assertIn("Cloudflare", props["account_id"]["description"])

    def test_apply_parity_12303_overlays_are_idempotent_and_passthrough_future(self):
        """apply_contract_parity_12303 and apply_sweep_parity_12303 upgrade frozen b3f62e2 data once and leave future data untouched."""
        fixture = _load_pre_12303_fixture()
        defs = {
            "registry_tools": [
                copy.deepcopy(fixture["registry_tools"][name])
                for name in AFFECTED_12303_TOOLS
            ]
        }
        applied = render.apply_contract_parity_12303(defs)
        self.assertEqual(len(applied), 8)
        self.assertEqual(render.apply_contract_parity_12303(defs), [])

        sweep = copy.deepcopy(fixture["sweep_resolutions"])
        sweep_applied = render.apply_sweep_parity_12303(sweep)
        self.assertEqual(len(sweep_applied), 2)
        self.assertEqual(render.apply_sweep_parity_12303(sweep), [])

        future_defs = {
            "registry_tools": [
                {
                    "name": "list_cloud_resource_inventory",
                    "description": "Future upstream inventory wording.",
                    "inputSchema": {
                        "type": "object",
                        "properties": {
                            "provider": {"type": "string", "enum": ["aws", "gcp", "azure", "cloudflare", "oci"]},
                            "account_id": {"type": "string", "description": "Future account wording."},
                        },
                    },
                },
                {
                    "name": "list_dns_records",
                    "description": "Future upstream DNS wording.",
                    "inputSchema": {
                        "type": "object",
                        "properties": {
                            "provider": {"type": "string", "enum": ["aws", "gcp", "azure", "cloudflare", "oci"]},
                            "account_id": {"type": "string", "description": "Future DNS account wording."},
                        },
                    },
                },
            ]
        }
        snapshot = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_12303(future_defs), [])
        self.assertEqual(future_defs, snapshot)

    def test_render_cli_reproduces_12308_parity_from_pre_12308_seed_facts(self):
        """render.py reproduces committed tools.json, tool_definitions.json, and sweep_resolutions.json from independent pre-#12308 (cf112b8) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture_12308 = _load_pre_12308_fixture()
        fixture_12303 = _load_pre_12303_fixture()
        fixture_12319 = _load_pre_12319_fixture()

        self.assertEqual(fixture_12308["source_commit"], "cf112b8")
        self.assertEqual(fixture_12308["tools_json"]["registry"]["tool_count"], 180)
        self.assertEqual(
            fixture_12308["tools_json"]["registry"]["tool_order"][-1],
            "trace_repo_to_infrastructure",
        )

        pre_180_defs, pre_180_sweep = strip_106_overlay(defs_doc, sweep_doc)
        _strip_107_router_anchors(pre_180_defs)
        _strip_109_find_tool_name(pre_180_defs)
        excluded_post_180 = {
            "list_deployment_config_inventory",
            *AFFECTED_12306_TOOLS,
            *AFFECTED_12405_NEW_TOOLS,
            *AFFECTED_12426_NEW_TOOLS,
        }
        pre_180_defs["registry_tools"] = [
            t for t in pre_180_defs["registry_tools"] if t["name"] not in excluded_post_180
        ]
        for excluded_name in excluded_post_180:
            pre_180_defs["examples"].pop(excluded_name, None)
            pre_180_defs["router_catalog"].pop(excluded_name, None)
        self.assertEqual(
            _canonical_json_sha256(pre_180_defs),
            fixture_12308["untouched_180_definitions_sha256"],
        )

        for excluded_name in excluded_post_180:
            pre_180_sweep.pop(excluded_name, None)
        self.assertEqual(
            _canonical_json_sha256(pre_180_sweep),
            fixture_12308["untouched_180_sweep_sha256"],
        )

        # Build combined pre-#12319 + pre-#12303 + pre-#12308 180-tool seed facts
        # so render.py must apply all documented overlays onto the frozen cf112b8
        # tools.json snapshot to reproduce all three committed artifacts byte-for-byte.
        facts = _build_pre_12319_seed_facts(pre_180_defs, pre_180_sweep, fixture_12319)
        pre_12303_tools = fixture_12303["registry_tools"]
        for entry in facts["registry"]:
            name = entry["name"]
            if name in pre_12303_tools:
                src = pre_12303_tools[name]
                entry["description"] = src["description"]
                entry["input_schema"] = copy.deepcopy(src["inputSchema"])
        for name, pre_rows in fixture_12303["sweep_resolutions"].items():
            facts["resolutions"][name] = copy.deepcopy(pre_rows)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(fixture_12308["tools_json"], indent=2) + "\n",
                encoding="utf-8",
            )

            facts_path = tmp_path / "pre-12308-seed-facts.json"
            facts_path.write_text(json.dumps(facts), encoding="utf-8")

            cmd = [
                sys.executable,
                "-B",
                str(Path(__file__).resolve().parent / "render.py"),
                "--facts",
                str(facts_path),
                "--commit",
                tools_doc["source"]["commit"],
                "--ownership-sha256",
                tools_doc["source"]["ownership_map_sha256"],
                "--root",
                str(tmp_path),
            ]
            subprocess.run(cmd, check=True, capture_output=True, text=True)

            rendered_tools = (contract_dir / "tools.json").read_bytes()
            rendered_defs = (contract_dir / "tool_definitions.json").read_bytes()
            rendered_sweep = (dispatch_dir / "sweep_resolutions.json").read_bytes()
            self.assertEqual(rendered_tools, tools_src.read_bytes(), "tools.json drifted from committed copy")
            self.assertEqual(rendered_defs, defs_src.read_bytes(), "tool_definitions.json drifted from committed copy")
            self.assertEqual(rendered_sweep, sweep_src.read_bytes(), "sweep_resolutions.json drifted from committed copy")

            # Re-rendering over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), rendered_tools)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), rendered_defs)
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), rendered_sweep)

            # Negative guard: mutating the rendered definition fails byte-equality.
            mutated_defs = json.loads(rendered_defs)
            mutated_defs["registry_tools"][-1]["description"] += " HAND-EDITED."
            self.assertNotEqual(
                json.dumps(mutated_defs, indent=2).encode("utf-8") + b"\n",
                defs_src.read_bytes(),
            )

    def test_apply_parity_12308_overlays_are_idempotent_and_passthrough_future(self):
        """apply_contract_parity_12308 and apply_sweep_parity_12308 append once and leave existing/future entries untouched."""
        defs = {
            "registry_tools": [{"name": "trace_repo_to_infrastructure", "description": "trace", "inputSchema": {"type": "object"}}],
            "examples": {"trace_repo_to_infrastructure": {"repo_id": "<repo_id>"}},
            "router_catalog": {"trace_repo_to_infrastructure": {"canonical": False, "cost": "moderate", "intents": ["trace"]}},
        }
        applied = render.apply_contract_parity_12308(defs)
        self.assertEqual(len(applied), 3)
        self.assertEqual(len(defs["registry_tools"]), 2)
        self.assertEqual(defs["registry_tools"][-1]["name"], "list_deployment_config_inventory")
        self.assertIs(defs["registry_tools"][-1]["inputSchema"]["additionalProperties"], False)
        self.assertEqual(render.apply_contract_parity_12308(defs), [])

        sweep = {}
        sweep_applied = render.apply_sweep_parity_12308(sweep)
        self.assertEqual(len(sweep_applied), 1)
        self.assertEqual(sweep["list_deployment_config_inventory"][0]["path"], "/api/v0/deployment-config/query")
        self.assertEqual(render.apply_sweep_parity_12308(sweep), [])

        future_defs = {
            "registry_tools": [
                {
                    "name": "list_deployment_config_inventory",
                    "description": "Future upstream deployment config wording.",
                    "inputSchema": {"type": "object", "additionalProperties": False, "properties": {"future_filter": {"type": "string"}}},
                },
                {
                    "name": "trace_repo_to_infrastructure",
                    "description": "Future upstream trace wording.",
                    "inputSchema": {"type": "object"},
                },
            ],
            "examples": {"list_deployment_config_inventory": {"future_filter": "x"}},
            "router_catalog": {"list_deployment_config_inventory": {"canonical": False, "cost": "low", "intents": ["future"]}},
        }
        snapshot_defs = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_12308(future_defs), [])
        self.assertEqual(future_defs, snapshot_defs)

        future_sweep = {
            "list_deployment_config_inventory": [
                {
                    "label": "default",
                    "method": "POST",
                    "path": "/api/v0/deployment-config/query",
                    "arguments": {"limit": 10},
                    "body": {"limit": 10},
                }
            ]
        }
        snapshot_sweep = copy.deepcopy(future_sweep)
        self.assertEqual(render.apply_sweep_parity_12308(future_sweep), [])
        self.assertEqual(future_sweep, snapshot_sweep)

    def test_render_cli_reproduces_12306_parity_from_pre_12306_seed_facts(self):
        """render.py reproduces committed tools.json, tool_definitions.json, and sweep_resolutions.json from independent pre-#12306 (8555b1f) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture_12306 = _load_pre_12306_fixture()
        fixture_12303 = _load_pre_12303_fixture()
        fixture_12319 = _load_pre_12319_fixture()

        self.assertEqual(fixture_12306["source_commit"], "8555b1f")
        self.assertEqual(fixture_12306["tools_json"]["registry"]["tool_count"], 181)
        self.assertEqual(
            fixture_12306["tools_json"]["registry"]["tool_order"][-1],
            "list_deployment_config_inventory",
        )

        pre_181_defs, pre_181_sweep = strip_106_overlay(defs_doc, sweep_doc)
        _strip_107_router_anchors(pre_181_defs)
        _strip_109_find_tool_name(pre_181_defs)
        excluded_post_181 = {*AFFECTED_12306_TOOLS, *AFFECTED_12405_NEW_TOOLS, *AFFECTED_12426_NEW_TOOLS}
        pre_181_defs["registry_tools"] = [
            t for t in pre_181_defs["registry_tools"] if t["name"] not in excluded_post_181
        ]
        for name in excluded_post_181:
            pre_181_defs["examples"].pop(name, None)
            pre_181_defs["router_catalog"].pop(name, None)
        self.assertEqual(
            _canonical_json_sha256(pre_181_defs),
            fixture_12306["untouched_181_definitions_sha256"],
        )

        for name in excluded_post_181:
            pre_181_sweep.pop(name, None)
        self.assertEqual(
            _canonical_json_sha256(pre_181_sweep),
            fixture_12306["untouched_181_sweep_sha256"],
        )

        facts = _build_pre_12319_seed_facts(pre_181_defs, pre_181_sweep, fixture_12319)
        pre_12303_tools = fixture_12303["registry_tools"]
        for entry in facts["registry"]:
            name = entry["name"]
            if name in pre_12303_tools:
                src = pre_12303_tools[name]
                entry["description"] = src["description"]
                entry["input_schema"] = copy.deepcopy(src["inputSchema"])
        for name, pre_rows in fixture_12303["sweep_resolutions"].items():
            facts["resolutions"][name] = copy.deepcopy(pre_rows)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(fixture_12306["tools_json"], indent=2) + "\n",
                encoding="utf-8",
            )

            facts_path = tmp_path / "pre-12306-seed-facts.json"
            facts_path.write_text(json.dumps(facts), encoding="utf-8")

            cmd = [
                sys.executable,
                "-B",
                str(Path(__file__).resolve().parent / "render.py"),
                "--facts",
                str(facts_path),
                "--commit",
                tools_doc["source"]["commit"],
                "--ownership-sha256",
                tools_doc["source"]["ownership_map_sha256"],
                "--root",
                str(tmp_path),
            ]
            subprocess.run(cmd, check=True, capture_output=True, text=True)

            rendered_tools = (contract_dir / "tools.json").read_bytes()
            rendered_defs = (contract_dir / "tool_definitions.json").read_bytes()
            rendered_sweep = (dispatch_dir / "sweep_resolutions.json").read_bytes()
            self.assertEqual(rendered_tools, tools_src.read_bytes(), "tools.json drifted from committed copy")
            self.assertEqual(rendered_defs, defs_src.read_bytes(), "tool_definitions.json drifted from committed copy")
            self.assertEqual(rendered_sweep, sweep_src.read_bytes(), "sweep_resolutions.json drifted from committed copy")

            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), rendered_tools)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), rendered_defs)
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), rendered_sweep)

    def test_apply_parity_12306_overlays_are_idempotent_and_passthrough_future(self):
        """apply_contract_parity_12306 and apply_sweep_parity_12306 append once and leave existing/future entries untouched."""
        defs = {
            "registry_tools": [{"name": "list_deployment_config_inventory", "description": "deploy", "inputSchema": {"type": "object"}}],
            "examples": {"list_deployment_config_inventory": {}},
            "router_catalog": {"list_deployment_config_inventory": {"canonical": False, "cost": "moderate", "intents": ["deploy"]}},
        }
        applied = render.apply_contract_parity_12306(defs)
        self.assertEqual(len(applied), 6)
        self.assertEqual(len(defs["registry_tools"]), 3)
        self.assertEqual(defs["registry_tools"][-2]["name"], "list_toxic_exposure_combinations")
        self.assertEqual(defs["registry_tools"][-1]["name"], "investigate_host_blast_radius")
        self.assertIs(defs["registry_tools"][-2]["inputSchema"]["additionalProperties"], False)
        self.assertIs(defs["registry_tools"][-1]["inputSchema"]["additionalProperties"], False)
        self.assertEqual(render.apply_contract_parity_12306(defs), [])

        sweep = {}
        sweep_applied = render.apply_sweep_parity_12306(sweep)
        self.assertEqual(len(sweep_applied), 2)
        self.assertEqual(sweep["list_toxic_exposure_combinations"][0]["path"], "/api/v0/security/toxic-combinations")
        self.assertEqual(sweep["investigate_host_blast_radius"][0]["path"], "/api/v0/impact/host-blast-radius")
        self.assertEqual(render.apply_sweep_parity_12306(sweep), [])

        future_defs = {
            "registry_tools": [
                {
                    "name": "list_toxic_exposure_combinations",
                    "description": "Future upstream toxic combinations wording.",
                    "inputSchema": {"type": "object", "additionalProperties": False, "properties": {"future_filter": {"type": "string"}}},
                },
                {
                    "name": "investigate_host_blast_radius",
                    "description": "Future upstream host blast radius wording.",
                    "inputSchema": {"type": "object", "additionalProperties": False, "properties": {"future_host": {"type": "string"}}},
                },
            ],
            "examples": {
                "list_toxic_exposure_combinations": {"future_filter": "x"},
                "investigate_host_blast_radius": {"future_host": "y"},
            },
            "router_catalog": {
                "list_toxic_exposure_combinations": {"canonical": True, "cost": "low", "intents": ["future"]},
                "investigate_host_blast_radius": {"canonical": False, "cost": "high", "intents": ["future"]},
            },
        }
        snapshot_defs = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_12306(future_defs), [])
        self.assertEqual(future_defs, snapshot_defs)

        future_sweep = {
            "list_toxic_exposure_combinations": [
                {"label": "default", "method": "GET", "path": "/api/v0/security/toxic-combinations", "arguments": {"limit": 10}, "body": None, "query": {"limit": "10"}}
            ],
            "investigate_host_blast_radius": [
                {"label": "default", "method": "POST", "path": "/api/v0/impact/host-blast-radius", "arguments": {"limit": 10}, "body": {"limit": 10}}
            ],
        }
        snapshot_sweep = copy.deepcopy(future_sweep)
        self.assertEqual(render.apply_sweep_parity_12306(future_sweep), [])
        self.assertEqual(future_sweep, snapshot_sweep)

    def test_render_cli_reproduces_12405_parity_from_pre_12405_seed_facts(self):
        """render.py reproduces committed tools.json, tool_definitions.json, and sweep_resolutions.json from independent pre-#12405 (b211ec8) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture_12405 = _load_pre_12405_fixture()
        fixture_12303 = _load_pre_12303_fixture()
        fixture_12319 = _load_pre_12319_fixture()

        self.assertEqual(fixture_12405["source_commit"], "b211ec8")
        self.assertEqual(fixture_12405["tools_json"]["registry"]["tool_count"], 183)
        self.assertEqual(
            fixture_12405["tools_json"]["registry"]["tool_order"][-1],
            "investigate_host_blast_radius",
        )

        excluded_post_183 = {*AFFECTED_12405_NEW_TOOLS, *AFFECTED_12426_NEW_TOOLS}
        untouched_183_defs, pre_183_sweep = strip_106_overlay(defs_doc, sweep_doc)
        _strip_107_router_anchors(untouched_183_defs)
        _strip_109_find_tool_name(untouched_183_defs)
        untouched_183_defs["registry_tools"] = [
            {"name": t["name"]} if t["name"] == "investigate_host_blast_radius" else t
            for t in untouched_183_defs["registry_tools"]
            if t["name"] not in excluded_post_183
        ]
        for name in excluded_post_183:
            untouched_183_defs["examples"].pop(name, None)
            untouched_183_defs["router_catalog"].pop(name, None)
        self.assertEqual(
            _canonical_json_sha256(untouched_183_defs),
            fixture_12405["untouched_183_definitions_sha256"],
        )

        for name in excluded_post_183:
            pre_183_sweep.pop(name, None)
        self.assertEqual(
            _canonical_json_sha256(pre_183_sweep),
            fixture_12405["untouched_183_sweep_sha256"],
        )

        pre_183_defs, _ = strip_106_overlay(defs_doc, sweep_doc)
        pre_host = fixture_12405["registry_tools"]["investigate_host_blast_radius"]
        pre_183_defs["registry_tools"] = [
            copy.deepcopy(pre_host) if t["name"] == "investigate_host_blast_radius" else t
            for t in pre_183_defs["registry_tools"]
            if t["name"] not in excluded_post_183
        ]
        for name in excluded_post_183:
            pre_183_defs["examples"].pop(name, None)
            pre_183_defs["router_catalog"].pop(name, None)

        facts = _build_pre_12319_seed_facts(pre_183_defs, pre_183_sweep, fixture_12319)
        pre_12303_tools = fixture_12303["registry_tools"]
        for entry in facts["registry"]:
            name = entry["name"]
            if name in pre_12303_tools:
                src = pre_12303_tools[name]
                entry["description"] = src["description"]
                entry["input_schema"] = copy.deepcopy(src["inputSchema"])
        for name, pre_rows in fixture_12303["sweep_resolutions"].items():
            facts["resolutions"][name] = copy.deepcopy(pre_rows)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(fixture_12405["tools_json"], indent=2) + "\n",
                encoding="utf-8",
            )

            facts_path = tmp_path / "pre-12405-seed-facts.json"
            facts_path.write_text(json.dumps(facts), encoding="utf-8")

            cmd = [
                sys.executable,
                "-B",
                str(Path(__file__).resolve().parent / "render.py"),
                "--facts",
                str(facts_path),
                "--commit",
                tools_doc["source"]["commit"],
                "--ownership-sha256",
                tools_doc["source"]["ownership_map_sha256"],
                "--root",
                str(tmp_path),
            ]
            subprocess.run(cmd, check=True, capture_output=True, text=True)

            rendered_tools = (contract_dir / "tools.json").read_bytes()
            rendered_defs = (contract_dir / "tool_definitions.json").read_bytes()
            rendered_sweep = (dispatch_dir / "sweep_resolutions.json").read_bytes()
            self.assertEqual(rendered_tools, tools_src.read_bytes(), "tools.json drifted from committed copy")
            self.assertEqual(rendered_defs, defs_src.read_bytes(), "tool_definitions.json drifted from committed copy")
            self.assertEqual(rendered_sweep, sweep_src.read_bytes(), "sweep_resolutions.json drifted from committed copy")

            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), rendered_tools)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), rendered_defs)
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), rendered_sweep)

    def test_apply_parity_12405_overlays_are_idempotent_and_passthrough_future(self):
        """apply_contract_parity_12405 and apply_sweep_parity_12405 upgrade once and leave existing/future entries untouched."""
        fixture = _load_pre_12405_fixture()
        defs = {
            "registry_tools": [
                copy.deepcopy(fixture["registry_tools"]["investigate_host_blast_radius"])
            ],
            "examples": {"investigate_host_blast_radius": {}},
            "router_catalog": {
                "investigate_host_blast_radius": {
                    "canonical": False,
                    "cost": "high",
                    "intents": ["host blast radius dossier"],
                }
            },
        }
        applied = render.apply_contract_parity_12405(defs)
        self.assertEqual(len(applied), 4)
        self.assertEqual(len(defs["registry_tools"]), 2)
        self.assertIn("seven-domain", defs["registry_tools"][0]["description"])
        self.assertIn("active_security_findings", defs["registry_tools"][0]["description"])
        self.assertEqual(defs["registry_tools"][-1]["name"], "list_security_findings")
        self.assertIs(defs["registry_tools"][-1]["inputSchema"]["additionalProperties"], False)
        for prop_schema in defs["registry_tools"][-1]["inputSchema"]["properties"].values():
            self.assertNotIn("maxLength", prop_schema)
        self.assertEqual(render.apply_contract_parity_12405(defs), [])

        sweep = {}
        sweep_applied = render.apply_sweep_parity_12405(sweep)
        self.assertEqual(len(sweep_applied), 1)
        self.assertEqual(sweep["list_security_findings"][0]["path"], "/api/v0/security/findings")
        self.assertEqual(render.apply_sweep_parity_12405(sweep), [])

        future_defs = {
            "registry_tools": [
                {
                    "name": "investigate_host_blast_radius",
                    "description": "Future upstream eight-domain host blast radius wording.",
                    "inputSchema": {"type": "object", "additionalProperties": False, "properties": {}},
                },
                {
                    "name": "list_security_findings",
                    "description": "Future upstream security findings wording.",
                    "inputSchema": {"type": "object", "additionalProperties": False, "properties": {"future_filter": {"type": "string"}}},
                },
            ],
            "examples": {"list_security_findings": {"future_filter": "x"}},
            "router_catalog": {"list_security_findings": {"canonical": True, "cost": "low", "intents": ["future"]}},
        }
        snapshot_defs = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_12405(future_defs), [])
        self.assertEqual(future_defs, snapshot_defs)

        future_sweep = {
            "list_security_findings": [
                {"label": "default", "method": "GET", "path": "/api/v0/security/findings", "arguments": {"limit": 10}, "body": None, "query": {"limit": "10"}}
            ],
        }
        snapshot_sweep = copy.deepcopy(future_sweep)
        self.assertEqual(render.apply_sweep_parity_12405(future_sweep), [])
        self.assertEqual(future_sweep, snapshot_sweep)


# The #12426, #106, and #110 cases live in sibling modules (file-size budget);
# importing the classes here keeps them in the contract-parity workflow, which
# runs this file.
from test_render_106 import Render106Test, strip_106_overlay  # noqa: E402,F401
from test_render_110 import Render110Test, strip_110_overlay  # noqa: E402,F401
from test_render_12237 import Render12237Test, strip_12237_overlay  # noqa: E402,F401
from test_render_12426 import Render12426Test  # noqa: E402,F401
from test_render_12458 import Render12458Test, strip_12458_overlay  # noqa: E402,F401
from test_render_12459 import Render12459Test, strip_12459_overlay  # noqa: E402,F401
from test_render_12645 import Render12645Test, strip_12645_overlay  # noqa: E402,F401
from test_render_12631 import Render12631Test, strip_12631_overlay  # noqa: E402,F401
from test_render_12675 import Render12675Test, strip_12675_overlay  # noqa: E402,F401
from test_render_12259 import Render12259Test, strip_12259_overlay  # noqa: E402,F401
from test_render_12264 import Render12264Test, strip_12264_overlay  # noqa: E402,F401
from test_render_12697 import Render12697Test, strip_12697_overlay  # noqa: E402,F401
from test_render_wave_c import RenderWaveCTest, strip_wave_c_overlay  # noqa: E402,F401
from test_render_135 import Render135Test, strip_135_overlay  # noqa: E402,F401
from test_render_136 import Render136Test, strip_136_overlay  # noqa: E402,F401
from test_render_144 import Render144Test, strip_144_overlay  # noqa: E402,F401
from test_render_914 import Render914Test, strip_914_overlay  # noqa: E402,F401
from test_render_13462 import Render13462Test, strip_13462_overlay  # noqa: E402,F401
from test_render_13588 import Render13588Test, strip_13588_overlay  # noqa: E402,F401
from test_render_185 import Render185Test, strip_185_overlay  # noqa: E402,F401
from test_render_13812 import Render13812Test, strip_13812_overlay  # noqa: E402,F401
from test_render_191 import Render191Test, strip_191_overlay  # noqa: E402,F401
from test_render_141 import Render141Test, strip_141_overlay  # noqa: E402,F401


if __name__ == "__main__":
    unittest.main()
