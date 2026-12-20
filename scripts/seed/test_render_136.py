#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#136 Wave 3 security triage parity overlay.

strip_136_overlay chains strip_141_overlay (the later overlay) so every
prior reproduction test removes both overlays before re-rendering.
"""

import copy
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import render  # noqa: E402
import parity_overlays_136 as overlay  # noqa: E402
from test_render_141 import strip_141_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.TOOL_NAMES


def strip_136_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #136 overlay removed."""
    if sweep_doc is None:
        defs = strip_141_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_141_overlay(defs_doc, sweep_doc)
    defs = copy.deepcopy(defs)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    for name in NEW_TOOLS:
        defs.get("examples", {}).pop(name, None)
        defs.get("router_catalog", {}).pop(name, None)

    for tool in defs.get("registry_tools", []):
        name = tool.get("name")
        props = tool.get("inputSchema", {}).get("properties", {})
        if name == overlay.LIST_SECURITY_FINDINGS_TOOL:
            if tool.get("description") == overlay.POST_136_LIST_SECURITY_DESC:
                tool["description"] = overlay.PRE_136_LIST_SECURITY_DESC
            for key in overlay.LIST_SECURITY_FINDINGS_NEW_PROPERTIES:
                props.pop(key, None)
        elif name == overlay.COUNT_SECURITY_FINDINGS_TOOL:
            if tool.get("description") == overlay.POST_136_COUNT_SECURITY_DESC:
                tool["description"] = overlay.PRE_136_COUNT_SECURITY_DESC
            for key in overlay.COUNT_SECURITY_FINDINGS_NEW_PROPERTIES:
                props.pop(key, None)
        elif name == overlay.GET_INCIDENT_CONTEXT_TOOL:
            if tool.get("description") == overlay.POST_136_INCIDENT_CONTEXT_DESC:
                tool["description"] = overlay.PRE_136_INCIDENT_CONTEXT_DESC

    catalog = defs.get("router_catalog", {})
    findings_cat = catalog.get(overlay.LIST_SECURITY_FINDINGS_TOOL)
    if isinstance(findings_cat, dict) and findings_cat.get("intents") == overlay.POST_136_LIST_SECURITY_INTENTS:
        findings_cat["intents"] = list(overlay.PRE_136_LIST_SECURITY_INTENTS)
    incident_cat = catalog.get(overlay.GET_INCIDENT_CONTEXT_TOOL)
    if isinstance(incident_cat, dict) and incident_cat.get("intents") == overlay.POST_136_INCIDENT_CONTEXT_INTENTS:
        incident_cat["intents"] = list(overlay.PRE_136_INCIDENT_CONTEXT_INTENTS)

    if sweep_doc is None:
        return defs

    sweep = {
        name: copy.deepcopy(rows) for name, rows in sweep_doc.items() if name not in NEW_TOOLS
    }
    return defs, sweep


def _seed_facts(defs_doc, sweep_doc):
    def tool_facts(tools):
        out = []
        for tool in tools:
            row = {
                "name": tool["name"],
                "description": tool["description"],
                "input_schema": copy.deepcopy(tool["inputSchema"]),
            }
            if isinstance(tool.get("title"), str) and tool["title"].strip():
                row["title"] = tool["title"]
            out.append(row)
        return out

    return {
        "source_constants": defs_doc["source"]["bounds"],
        "registry": tool_facts(defs_doc["registry_tools"]),
        "router_pair": tool_facts(defs_doc["router_tools"]),
        "examples": defs_doc["examples"],
        "core_router_names": defs_doc["core_router_names"],
        "production_hidden": defs_doc["production_hidden"],
        "router_catalog": defs_doc["router_catalog"],
        "resolutions": sweep_doc,
    }


class Render136Test(unittest.TestCase):
    """#136 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_136_parity_from_pre_136_seed_facts(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 228)
        self.assertEqual(tools_doc["registry"]["tool_order"][223:225], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_136_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 223)
        pre_tools = copy.deepcopy(tools_doc)
        pre_tools["registry"]["tool_order"] = [
            name for name in tools_doc["registry"]["tool_order"] if name not in NEW_TOOLS
        ]
        pre_tools["registry"]["tool_count"] = 223
        pre_tools["source"]["census_count_constant"] = 223

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(pre_tools, indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-136-seed-facts.json"
            facts_path.write_text(json.dumps(_seed_facts(pre_defs, pre_sweep)), encoding="utf-8")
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
            run = subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertIn("contract parity (#136) applications: 30", run.stdout)
            self.assertIn("sweep parity (#136) applications: 2", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        # Already-applied contracts are a no-op.
        self.assertEqual(render.apply_contract_parity_136(copy.deepcopy(defs_doc)), [])
        self.assertEqual(render.apply_sweep_parity_136(copy.deepcopy(sweep_doc)), [])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        for name in NEW_TOOLS:
            tool = by_name[name]
            schema = tool["inputSchema"]
            self.assertEqual(schema["type"], "object", name)
            self.assertIs(schema["additionalProperties"], False, name)
            self.assertEqual(schema["required"], [], name)
            self.assertNotIn("anyOf", schema, name)
            self.assertNotIn("oneOf", schema, name)
            self.assertTrue(tool.get("title", "").strip(), name)
            self.assertIn("fields", schema["properties"], name)
            for prop_name, prop_spec in schema["properties"].items():
                self.assertNotIn("maxLength", prop_spec, f"{name}.{prop_name}")

        cov = by_name[overlay.FINDINGS_COVERAGE_TOOL]
        self.assertEqual(cov["title"], "Get Security Findings Coverage")
        cov_props = cov["inputSchema"]["properties"]
        self.assertEqual(
            cov_props["source_service"]["enum"],
            ["guardduty", "securityhub", "inspector2", "config"],
        )
        self.assertEqual(
            cov_props["status"]["enum"],
            ["covered", "unread", "capped", "not_subscribed", "failed"],
        )

        ct = by_name[overlay.CLOUDTRAIL_ACTIVITY_TOOL]
        self.assertEqual(ct["title"], "Get Security CloudTrail Activity")
        self.assertIn("never executes live AWS API calls", ct["description"])
        ct_props = ct["inputSchema"]["properties"]
        self.assertEqual(ct_props["anchor_kind"]["enum"], ["access_key_id", "principal_arn"])
        self.assertEqual(
            (ct_props["limit"]["minimum"], ct_props["limit"]["maximum"], ct_props["limit"]["default"]),
            (1, 100, 25),
        )

        incident = by_name[overlay.GET_INCIDENT_CONTEXT_TOOL]
        self.assertIn("linked_security_findings", incident["description"])


if __name__ == "__main__":
    unittest.main()
