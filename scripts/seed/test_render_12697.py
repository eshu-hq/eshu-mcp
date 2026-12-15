#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#12697 (Part of eshu#12639) get_ecosystem_dependency_graph pagination overlay.

Kept out of test_render.py (file-size budget). test_render.py imports
Render12697Test so the contract-parity workflow executes these cases; this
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
import parity_overlays_12697 as overlay  # noqa: E402
from test_render_wave_c import strip_wave_c_overlay  # noqa: E402
from test_render_135 import strip_135_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_12697_overlay(defs_doc):
    """Return a copy of defs_doc with the #12697 pagination/include_edges overlay reverted to #12675."""
    defs = strip_135_overlay(defs_doc)
    for tool in defs.get("registry_tools", []):
        if tool.get("name") != overlay.ECOSYSTEM_DEP_GRAPH_TOOL:
            continue
        tool["description"] = overlay.PRE_12697_DESC
        props = tool.get("inputSchema", {}).get("properties", {})
        for key in overlay.NEW_12697_PROPERTIES:
            props.pop(key, None)
        if isinstance(props.get("scope"), dict):
            props["scope"]["description"] = overlay.PRE_12697_SCOPE_DESC
    return defs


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


class Render12697Test(unittest.TestCase):
    """#12697 overlay: byte-identical reproduction, idempotency, schema bounds, and passthrough."""

    def test_render_cli_reproduces_12697_parity_from_pre_12697_seed_facts(self):
        """render.py reproduces committed contracts from pre-#12697 (#12675) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 223)
        pre_defs = strip_12697_overlay(strip_wave_c_overlay(defs_doc))

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                tools_src.read_text(encoding="utf-8"), encoding="utf-8"
            )
            facts_path = tmp_path / "pre-12697-seed-facts.json"
            facts_path.write_text(json.dumps(_seed_facts(pre_defs, sweep_doc)), encoding="utf-8")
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
            self.assertIn("contract parity (#12697) applications: 5", run.stdout)
            self.assertIn("contract parity (#12709/#12710/#12711) applications: 11", run.stdout)
            self.assertEqual(
                (contract_dir / "tools.json").read_bytes(),
                tools_src.read_bytes(),
            )
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_bytes(),
                defs_src.read_bytes(),
            )
            self.assertEqual(
                (dispatch_dir / "sweep_resolutions.json").read_bytes(),
                sweep_src.read_bytes(),
            )

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_bytes(),
                defs_src.read_bytes(),
            )

    def test_overlay_is_idempotent_closed_world_and_passes_future_facts_through(self):
        defs = {
            "registry_tools": [copy.deepcopy(overlay.PRE_12697_DEFINITION)],
        }
        first = render.apply_contract_parity_12697(defs)
        self.assertEqual(len(first), 5)
        self.assertEqual(render.apply_contract_parity_12697(defs), [])

        tool = defs["registry_tools"][0]
        self.assertEqual(tool["description"], overlay.POST_12697_DESC)
        schema = tool["inputSchema"]
        self.assertIs(schema["additionalProperties"], False)
        self.assertEqual(schema["required"], [])
        self.assertNotIn("anyOf", schema)
        self.assertNotIn("oneOf", schema)
        self.assertEqual(
            set(schema["properties"].keys()),
            {"scope", "match", "include_summaries", "include_edges", "limit", "cursor"},
        )
        self.assertEqual(
            schema["properties"]["limit"],
            {
                "default": 200,
                "description": "Maximum repositories to return per page (1..500, default 200).",
                "maximum": 500,
                "minimum": 1,
                "type": "integer",
            },
        )
        self.assertEqual(schema["properties"]["cursor"]["type"], "string")
        self.assertEqual(schema["properties"]["include_edges"]["type"], "boolean")
        self.assertIs(schema["properties"]["include_edges"]["default"], True)
        expected_compact_phrase = (
            "omits verbose per-edge objects while preserving dependencies[] to reduce payload size"
        )
        self.assertIn(expected_compact_phrase, tool["description"])
        self.assertIn(
            expected_compact_phrase,
            schema["properties"]["include_edges"]["description"],
        )
        for text in (
            tool["description"],
            schema["properties"]["include_edges"]["description"],
        ):
            self.assertNotIn("256 KiB", text)
            self.assertNotIn("256 KB", text)
        for prop_schema in schema["properties"].values():
            self.assertNotIn("maxLength", prop_schema)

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
        }
        snapshot = copy.deepcopy(future)
        self.assertEqual(render.apply_contract_parity_12697(future), [])
        self.assertEqual(future, snapshot)


if __name__ == "__main__":
    unittest.main()
