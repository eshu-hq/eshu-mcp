#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#185 find_change_surface target_type parity overlay.

strip_185_overlay chains strip_13812_overlay (the later overlay) so every prior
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
import parity_overlays_185 as overlay  # noqa: E402
from test_render_13812 import strip_13812_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_185_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #13812 and #185 overlays removed."""
    if sweep_doc is None:
        defs = strip_13812_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_13812_overlay(defs_doc, sweep_doc)
    for tool in defs.get("registry_tools", []):
        if tool.get("name") == overlay.FIND_CHANGE_SURFACE_TOOL:
            props = tool.get("inputSchema", {}).get("properties", {})
            props.pop("target_type", None)
            break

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


def _load_served():
    tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
    defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
    sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
    return (
        (tools_src, json.loads(tools_src.read_text(encoding="utf-8"))),
        (defs_src, json.loads(defs_src.read_text(encoding="utf-8"))),
        (sweep_src, json.loads(sweep_src.read_text(encoding="utf-8"))),
    )


class Render185Test(unittest.TestCase):
    """#185 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_185_parity_from_pre_185_seed_facts(self):
        (tools_src, tools_doc), (defs_src, defs_doc), (sweep_src, sweep_doc) = _load_served()

        pre_defs, pre_sweep = strip_185_overlay(defs_doc, sweep_doc)
        pre_tool = next(
            tool for tool in pre_defs["registry_tools"]
            if tool["name"] == overlay.FIND_CHANGE_SURFACE_TOOL
        )
        self.assertNotIn("target_type", pre_tool["inputSchema"]["properties"])

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                tools_src.read_text(encoding="utf-8"), encoding="utf-8"
            )
            facts_path = tmp_path / "pre-185-seed-facts.json"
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
            self.assertIn("contract parity (#185) applications: 1", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        _, (_, defs_doc), _ = _load_served()

        self.assertEqual(render.apply_contract_parity_185(copy.deepcopy(defs_doc)), [])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        tool = by_name[overlay.FIND_CHANGE_SURFACE_TOOL]
        inv = by_name["investigate_change_surface"]
        self.assertEqual(tool["inputSchema"]["required"], ["target"])
        self.assertEqual(
            tool["inputSchema"]["properties"]["target_type"],
            inv["inputSchema"]["properties"]["target_type"],
        )


if __name__ == "__main__":
    unittest.main()
