#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-api#914 hosted codegraph parity overlay.

strip_914_overlay chains strip_13462_overlay (the later overlay) so every prior
reproduction test removes both overlays before re-rendering.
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
import parity_overlays_914 as overlay  # noqa: E402
from test_render_13462 import strip_13462_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.TOOL_NAMES


def strip_914_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #13462 and #914 overlays removed."""
    if sweep_doc is None:
        defs = strip_13462_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_13462_overlay(defs_doc, sweep_doc)
    defs = copy.deepcopy(defs)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    for name in NEW_TOOLS:
        defs.get("examples", {}).pop(name, None)
        defs.get("router_catalog", {}).pop(name, None)
    if defs.get("core_router_names") == overlay.CORE_ROUTER_NAMES_914:
        defs["core_router_names"] = list(overlay.PRE_914_CORE_ROUTER_NAMES)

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


def _load_served():
    tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
    defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
    sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
    return (
        (tools_src, json.loads(tools_src.read_text(encoding="utf-8"))),
        (defs_src, json.loads(defs_src.read_text(encoding="utf-8"))),
        (sweep_src, json.loads(sweep_src.read_text(encoding="utf-8"))),
    )


class Render914Test(unittest.TestCase):
    """#914 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_914_parity_from_pre_914_seed_facts(self):
        (tools_src, tools_doc), (defs_src, defs_doc), (sweep_src, sweep_doc) = _load_served()

        self.assertEqual(tools_doc["registry"]["tool_count"], 232)
        self.assertEqual(tools_doc["registry"]["tool_order"][228:230], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_914_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 228)
        self.assertEqual(pre_defs["core_router_names"], overlay.PRE_914_CORE_ROUTER_NAMES)
        for name in NEW_TOOLS:
            self.assertNotIn(name, pre_sweep)
        pre_tools = copy.deepcopy(tools_doc)
        pre_tools["registry"]["tool_order"] = [t["name"] for t in pre_defs["registry_tools"]]
        pre_tools["registry"]["tool_count"] = 228
        pre_tools["source"]["census_count_constant"] = 228

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(pre_tools, indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-914-seed-facts.json"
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
            # 2 tools x (definition, example, router_catalog row) + core_router_names update = 7.
            self.assertIn("contract parity (#914) applications: 7", run.stdout)
            self.assertIn("sweep parity (#914) applications: 2", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        _, (_, defs_doc), (_, sweep_doc) = _load_served()

        self.assertEqual(render.apply_contract_parity_914(copy.deepcopy(defs_doc)), [])
        self.assertEqual(render.apply_sweep_parity_914(copy.deepcopy(sweep_doc)), [])
        self.assertEqual(defs_doc["core_router_names"], overlay.CORE_ROUTER_NAMES_914)

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        for name in NEW_TOOLS:
            tool = by_name[name]
            schema = tool["inputSchema"]
            self.assertEqual(schema["type"], "object", name)
            self.assertIs(schema["additionalProperties"], False, name)
            self.assertNotIn("anyOf", schema, name)
            self.assertNotIn("oneOf", schema, name)
            self.assertEqual(schema["required"], ["repo_id"], name)
            self.assertTrue(tool.get("title", "").strip(), name)
            self.assertIn("fields", schema["properties"], name)
            for prop_name, prop_spec in schema["properties"].items():
                self.assertNotIn("maxLength", prop_spec, f"{name}.{prop_name}")
            self.assertIn(name, defs_doc["router_catalog"], name)
            self.assertEqual(defs_doc["examples"][name], {"repo_id": "<repo_id>"}, name)


if __name__ == "__main__":
    unittest.main()
