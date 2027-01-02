#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#13812 rule-pack tools parity overlay.

strip_13812_overlay chains strip_191_overlay (the later overlay) so every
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
import parity_overlays_13812 as overlay  # noqa: E402
from test_render_191 import strip_191_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.TOOL_NAMES


def strip_13812_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #191 and #13812 overlays removed."""
    if sweep_doc is None:
        defs = strip_191_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_191_overlay(defs_doc, sweep_doc)
    defs = copy.deepcopy(defs)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    for name in NEW_TOOLS:
        defs.get("examples", {}).pop(name, None)
        defs.get("router_catalog", {}).pop(name, None)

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


class Render13812Test(unittest.TestCase):
    """#13812 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def _assert_render_reproduces_served(self, seed_defs, seed_sweep, contract_count, sweep_count):
        (tools_src, tools_doc), (defs_src, _), (sweep_src, _) = _load_served()
        seed_tools = copy.deepcopy(tools_doc)
        seed_tools["registry"]["tool_order"] = [t["name"] for t in seed_defs["registry_tools"]]
        seed_tools["registry"]["tool_count"] = len(seed_defs["registry_tools"])
        seed_tools["source"]["census_count_constant"] = len(seed_defs["registry_tools"])

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(seed_tools, indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "seed-facts.json"
            facts_path.write_text(json.dumps(_seed_facts(seed_defs, seed_sweep)), encoding="utf-8")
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
            # The second pass renders over already-rendered outputs.
            for _ in range(2):
                run = subprocess.run(cmd, check=True, capture_output=True, text=True)
                self.assertIn(
                    f"contract parity (#13812) applications: {contract_count}\n", run.stdout
                )
                self.assertIn(f"sweep parity (#13812) applications: {sweep_count}\n", run.stdout)
                self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
                self.assertEqual(
                    (contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes()
                )
                self.assertEqual(
                    (dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes()
                )

    def test_render_cli_reproduces_13812_parity_from_pre_13812_seed_facts(self):
        (_, tools_doc), (_, defs_doc), (_, sweep_doc) = _load_served()
        self.assertEqual(tools_doc["registry"]["tool_count"], 232)
        self.assertEqual(tools_doc["registry"]["tool_order"][230:], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_13812_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 230)
        for name in NEW_TOOLS:
            self.assertNotIn(name, pre_sweep)
        # 2 tools x (definition, example, router_catalog row) = 6.
        self._assert_render_reproduces_served(pre_defs, pre_sweep, 6, 2)

    def test_render_cli_keeps_output_schema_when_source_adopts_the_tools(self):
        """Seed facts carry no output schema; the overlay restores it on adopted tools."""
        _, (_, defs_doc), (_, sweep_doc) = _load_served()
        self._assert_render_reproduces_served(defs_doc, sweep_doc, 2, 0)

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        _, (_, defs_doc), (_, sweep_doc) = _load_served()

        self.assertEqual(render.apply_contract_parity_13812(copy.deepcopy(defs_doc)), [])
        self.assertEqual(render.apply_sweep_parity_13812(copy.deepcopy(sweep_doc)), [])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        want_required = {"list_rule_packs": [], "describe_rule_pack": ["name"]}
        want_examples = {
            "list_rule_packs": {"limit": 100},
            "describe_rule_pack": {"name": "<rule_pack_name>"},
        }
        for name in NEW_TOOLS:
            tool = by_name[name]
            schema = tool["inputSchema"]
            self.assertEqual(schema["type"], "object", name)
            self.assertIs(schema["additionalProperties"], False, name)
            self.assertNotIn("anyOf", schema, name)
            self.assertNotIn("oneOf", schema, name)
            self.assertEqual(schema["required"], want_required[name], name)
            self.assertEqual(
                schema["properties"]["fields"], overlay.UNIVERSAL_FIELDS_PROPERTY, name
            )
            self.assertTrue(tool.get("title", "").strip(), name)
            self.assertEqual(tool["outputSchema"]["required"], ["data", "truth", "error"], name)
            self.assertEqual(defs_doc["examples"][name], want_examples[name], name)
            row = defs_doc["router_catalog"][name]
            self.assertEqual(row["cost"], "low", name)
            self.assertTrue(3 <= len(row["intents"]) <= 5, name)
            self.assertNotIn(name, defs_doc["core_router_names"])


if __name__ == "__main__":
    unittest.main()
