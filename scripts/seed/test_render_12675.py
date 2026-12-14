#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#12675 (Wave 2-D of eshu#12639) get_ecosystem_dependency_graph overlay.

Kept out of test_render.py (file-size budget). test_render.py imports
Render12675Test so the contract-parity workflow executes these cases; this
module also runs alone.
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
import parity_overlays_12675 as overlay  # noqa: E402
from test_render_12259 import strip_12259_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.NEW_TOOL_NAMES


def strip_12675_overlay(defs_doc, sweep_doc):
    """Return copies of served docs with the #12259 and #12675 overlays removed."""
    defs, sweep_doc = strip_12259_overlay(defs_doc, sweep_doc)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    examples = defs.get("examples", {})
    router_catalog = defs.get("router_catalog", {})
    for name in NEW_TOOLS:
        examples.pop(name, None)
        router_catalog.pop(name, None)

    sweep = {
        name: copy.deepcopy(rows)
        for name, rows in sweep_doc.items()
        if name not in NEW_TOOLS
    }
    return defs, sweep


def _seed_facts(defs_doc, sweep_doc):
    """Build render.py seed facts from served docs."""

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


class Render12675Test(unittest.TestCase):
    """#12675 overlay: byte-identical reproduction, idempotency, schema bounds, and passthrough."""

    def test_render_cli_reproduces_12675_parity_from_pre_12675_seed_facts(self):
        """render.py reproduces committed contracts from pre-#12675 (207-tool) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 223)
        self.assertEqual(tools_doc["registry"]["tool_order"][207:208], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_12675_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 207)
        pre_tools_doc = copy.deepcopy(tools_doc)
        pre_tools_doc["registry"]["tool_order"] = [
            name for name in tools_doc["registry"]["tool_order"] if name not in NEW_TOOLS
        ]
        pre_tools_doc["registry"]["tool_count"] = len(pre_tools_doc["registry"]["tool_order"])
        pre_tools_doc["source"]["census_count_constant"] = pre_tools_doc["registry"]["tool_count"]

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(pre_tools_doc, indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-12675-seed-facts.json"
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
            self.assertIn("contract parity (#12675) applications: 3", run.stdout)
            self.assertIn("contract parity (#12697) applications: 5", run.stdout)
            self.assertIn("contract parity (#12709/#12710/#12711) applications: 5", run.stdout)
            self.assertIn("sweep parity (#12675) applications: 1", run.stdout)
            self.assertEqual(
                (contract_dir / "tools.json").read_text(encoding="utf-8"),
                tools_src.read_text(encoding="utf-8"),
            )
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_text(encoding="utf-8"),
                defs_src.read_text(encoding="utf-8"),
            )
            self.assertEqual(
                (dispatch_dir / "sweep_resolutions.json").read_text(encoding="utf-8"),
                sweep_src.read_text(encoding="utf-8"),
            )

            # Re-rendering over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_text(encoding="utf-8"),
                defs_src.read_text(encoding="utf-8"),
            )

    def test_overlay_is_idempotent_closed_world_and_passes_future_facts_through(self):
        defs = {
            "registry_tools": [],
            "examples": {},
            "router_catalog": {},
        }
        first = overlay.apply_contract_parity_12675(defs)
        self.assertEqual(len(first), 3)
        self.assertEqual(overlay.apply_contract_parity_12675(defs), [])

        tool = defs["registry_tools"][0]
        self.assertEqual(tool["name"], overlay.ECOSYSTEM_DEP_GRAPH_TOOL)
        schema = tool["inputSchema"]
        self.assertIs(schema["additionalProperties"], False)
        self.assertEqual(schema["required"], [])
        self.assertEqual(
            set(schema["properties"].keys()),
            {"scope", "match", "include_summaries"},
        )
        self.assertNotIn("anyOf", schema)
        self.assertNotIn("oneOf", schema)
        self.assertEqual(
            schema["properties"]["scope"]["enum"],
            ["platform", "connected", "all"],
        )
        self.assertEqual(schema["properties"]["scope"]["default"], "connected")
        self.assertEqual(schema["properties"]["match"]["type"], "array")
        self.assertEqual(schema["properties"]["match"]["items"]["type"], "string")
        self.assertEqual(schema["properties"]["match"]["maxItems"], 32)
        self.assertEqual(schema["properties"]["include_summaries"]["type"], "boolean")
        self.assertIs(schema["properties"]["include_summaries"]["default"], True)
        for prop_schema in schema["properties"].values():
            self.assertNotIn("maxLength", prop_schema)

        sweep = {}
        first_sweep = overlay.apply_sweep_parity_12675(sweep)
        self.assertEqual(len(first_sweep), 1)
        self.assertEqual(
            sweep[overlay.ECOSYSTEM_DEP_GRAPH_TOOL][0]["path"],
            "/api/v0/ecosystem/dependency-graph",
        )
        self.assertEqual(overlay.apply_sweep_parity_12675(sweep), [])

        # Future upstream definition passes through untouched.
        future = {
            "registry_tools": [
                {
                    "name": overlay.ECOSYSTEM_DEP_GRAPH_TOOL,
                    "description": "Future upstream ecosystem dependency graph description.",
                    "inputSchema": {
                        "type": "object",
                        "additionalProperties": False,
                        "properties": {"scope": {"type": "string"}},
                        "required": [],
                    },
                }
            ],
            "examples": {overlay.ECOSYSTEM_DEP_GRAPH_TOOL: {"scope": "all"}},
            "router_catalog": {
                overlay.ECOSYSTEM_DEP_GRAPH_TOOL: {
                    "canonical": True,
                    "cost": "low",
                    "intents": ["custom"],
                }
            },
        }
        snapshot = copy.deepcopy(future)
        self.assertEqual(overlay.apply_contract_parity_12675(future), [])
        self.assertEqual(future, snapshot)


if __name__ == "__main__":
    unittest.main()
