#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#141 Wave 12 parity overlay.

strip_141_overlay chains strip_144_overlay (the later overlay) so every prior
reproduction test removes both overlays before re-rendering. The #141 overlay
adds no tools and no sweep rows.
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
import parity_overlays_141 as overlay  # noqa: E402
from test_render_144 import strip_144_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_141_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #144 and #141 overlays removed."""
    if sweep_doc is None:
        defs = strip_144_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_144_overlay(defs_doc, sweep_doc)
    defs = copy.deepcopy(defs)

    for tool in defs.get("registry_tools", []):
        name = tool.get("name")
        props = tool.get("inputSchema", {}).get("properties", {})
        if name == overlay.SEARCH_FILE_CONTENT_TOOL:
            if tool.get("description") == overlay.POST_141_SEARCH_FILE_CONTENT_DESC:
                tool["description"] = overlay.PRE_141_SEARCH_FILE_CONTENT_DESC
            for key in overlay.SEARCH_FILE_CONTENT_NEW_PROPERTIES:
                props.pop(key, None)
        elif name == overlay.SEARCH_ENTITY_CONTENT_TOOL:
            if tool.get("description") == overlay.POST_141_SEARCH_ENTITY_CONTENT_DESC:
                tool["description"] = overlay.PRE_141_SEARCH_ENTITY_CONTENT_DESC
            for key in overlay.SEARCH_ENTITY_CONTENT_NEW_PROPERTIES:
                props.pop(key, None)
            if props.get("limit") == overlay.POST_141_ENTITY_LIMIT_PROPERTY:
                props["limit"] = copy.deepcopy(overlay.PRE_141_ENTITY_LIMIT_PROPERTY)
        elif name == overlay.LIST_CLOUD_RESOURCES_TOOL:
            if tool.get("description") == overlay.POST_141_LIST_CLOUD_RESOURCES_DESC:
                tool["description"] = overlay.PRE_141_LIST_CLOUD_RESOURCES_DESC
            for key in overlay.CLOUD_ATTRIBUTE_PROPERTIES:
                props.pop(key, None)
            if props.get("q") == overlay.POST_141_CLOUD_Q_PROPERTY:
                props["q"] = copy.deepcopy(overlay.PRE_141_CLOUD_Q_PROPERTY)
        elif name == overlay.COUNT_CLOUD_RESOURCES_TOOL:
            if tool.get("description") == overlay.POST_141_COUNT_CLOUD_RESOURCES_DESC:
                tool["description"] = overlay.PRE_141_COUNT_CLOUD_RESOURCES_DESC
            for key in overlay.COUNT_CLOUD_RESOURCES_NEW_PROPERTIES:
                props.pop(key, None)
            if props.get("q") == overlay.POST_141_CLOUD_Q_PROPERTY:
                props["q"] = copy.deepcopy(overlay.PRE_141_CLOUD_Q_PROPERTY)
        elif name == overlay.LIST_CI_CD_DEPLOYMENTS_TOOL:
            if tool.get("description") == overlay.POST_141_LIST_CI_CD_DEPLOYMENTS_DESC:
                tool["description"] = overlay.PRE_141_LIST_CI_CD_DEPLOYMENTS_DESC
            if props.get("provider") == overlay.POST_141_PROVIDER_PROPERTY:
                props["provider"] = copy.deepcopy(overlay.PRE_141_PROVIDER_PROPERTY)

    if sweep_doc is None:
        return defs
    return defs, copy.deepcopy(sweep_doc)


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


class Render141Test(unittest.TestCase):
    """#141 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_141_parity_from_pre_141_seed_facts(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 228)

        pre_defs, pre_sweep = strip_141_overlay(defs_doc, sweep_doc)
        pre_tools = copy.deepcopy(tools_doc)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(pre_tools, indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-141-seed-facts.json"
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
            self.assertIn("contract parity (#141) applications: 20", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))

        # Already-applied contracts are a no-op.
        self.assertEqual(render.apply_contract_parity_141(copy.deepcopy(defs_doc)), [])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}

        file_props = by_name[overlay.SEARCH_FILE_CONTENT_TOOL]["inputSchema"]["properties"]
        self.assertIs(file_props["include_lockfiles"]["default"], False)
        self.assertEqual(file_props["include_lockfiles"]["type"], "boolean")
        self.assertEqual(file_props["language"]["type"], "string")
        self.assertEqual(file_props["path_prefix"]["type"], "string")
        self.assertIn(
            "pass include_lockfiles=true to search them",
            by_name[overlay.SEARCH_FILE_CONTENT_TOOL]["description"],
        )

        entity_tool = by_name[overlay.SEARCH_ENTITY_CONTENT_TOOL]
        self.assertIn("65,536 bytes (64 KiB) by default", entity_tool["description"])
        entity_props = entity_tool["inputSchema"]["properties"]
        self.assertIn("65,536-byte", entity_props["limit"]["description"])
        self.assertNotIn("262,144-byte", entity_props["limit"]["description"])
        self.assertEqual(entity_props["order"]["enum"], ["ordered", "unordered"])
        self.assertEqual(entity_props["order"]["default"], "ordered")
        self.assertIs(entity_props["include_lockfiles"]["default"], False)
        self.assertEqual(
            (entity_props["budget_ms"]["minimum"], entity_props["budget_ms"]["maximum"]),
            (100, 10000),
        )

        for name in (overlay.LIST_CLOUD_RESOURCES_TOOL, overlay.COUNT_CLOUD_RESOURCES_TOOL):
            props = by_name[name]["inputSchema"]["properties"]
            self.assertEqual(props["attributes"]["type"], "object", name)
            self.assertEqual(props["attribute_prefix"]["type"], "object", name)
            self.assertEqual(props["q"]["minLength"], 3, name)
            self.assertIn("allowlisted attribute values", props["q"]["description"], name)
        count_props = by_name[overlay.COUNT_CLOUD_RESOURCES_TOOL]["inputSchema"]["properties"]
        self.assertEqual(count_props["offset"]["maximum"], 10000)

        dep = by_name[overlay.LIST_CI_CD_DEPLOYMENTS_TOOL]
        self.assertIn("github_actions", dep["inputSchema"]["properties"]["provider"]["description"])
        self.assertIn("collector_readiness", dep["description"])
        self.assertIn("deployment_coverage", dep["description"])


if __name__ == "__main__":
    unittest.main()
