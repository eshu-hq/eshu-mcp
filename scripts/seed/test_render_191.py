#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#191 get_kubernetes_topology limit parity overlay.

strip_191_overlay is the root of the strip chain: strip_13812_overlay calls it
first, so every prior reproduction test removes the #191 overlay before
re-rendering.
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
import parity_overlays_191 as overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_191_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #191 overlay removed."""
    defs = copy.deepcopy(defs_doc)
    for tool in defs.get("registry_tools", []):
        if tool.get("name") == overlay.GET_KUBERNETES_TOPOLOGY_TOOL:
            props = tool.get("inputSchema", {}).get("properties", {})
            props.pop("limit", None)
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


class Render191Test(unittest.TestCase):
    """#191 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_191_parity_from_pre_191_seed_facts(self):
        (tools_src, tools_doc), (defs_src, defs_doc), (sweep_src, sweep_doc) = _load_served()

        pre_defs, pre_sweep = strip_191_overlay(defs_doc, sweep_doc)
        pre_tool = next(
            tool for tool in pre_defs["registry_tools"]
            if tool["name"] == overlay.GET_KUBERNETES_TOPOLOGY_TOOL
        )
        self.assertNotIn("limit", pre_tool["inputSchema"]["properties"])

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                tools_src.read_text(encoding="utf-8"), encoding="utf-8"
            )
            facts_path = tmp_path / "pre-191-seed-facts.json"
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
            self.assertIn("contract parity (#191) applications: 1", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        _, (_, defs_doc), _ = _load_served()

        self.assertEqual(render.apply_contract_parity_191(copy.deepcopy(defs_doc)), [])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        tool = by_name[overlay.GET_KUBERNETES_TOPOLOGY_TOOL]
        self.assertEqual(tool["inputSchema"]["required"], ["object_id"])
        self.assertEqual(
            tool["inputSchema"]["properties"]["limit"],
            overlay.GET_KUBERNETES_TOPOLOGY_LIMIT_PROPERTY,
        )


if __name__ == "__main__":
    unittest.main()
