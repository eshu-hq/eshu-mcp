#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#12237 observability & PagerDuty fleet overlay.

Kept out of test_render.py (file-size budget). test_render.py imports
Render12237Test so the contract-parity workflow executes these cases; this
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
import parity_overlays_12237 as overlay  # noqa: E402
from test_render_12459 import strip_12459_overlay  # noqa: E402
from test_render_wave_c import strip_wave_c_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.TOOL_NAMES


def strip_12237_overlay(defs_doc, sweep_doc):
    """Return copies of served docs with the #12459 and #12237 overlays removed."""
    defs, sweep_doc = strip_12459_overlay(strip_wave_c_overlay(defs_doc), sweep_doc)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    for name in NEW_TOOLS:
        defs.get("examples", {}).pop(name, None)
        defs.get("router_catalog", {}).pop(name, None)
    sweep = {name: rows for name, rows in sweep_doc.items() if name not in NEW_TOOLS}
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


class Render12237Test(unittest.TestCase):
    """#12237 overlay: byte-identical reproduction, idempotency, and passthrough."""

    def test_render_cli_reproduces_12237_parity_from_pre_12237_seed_facts(self):
        """render.py reproduces committed contracts from pre-#12237 (191-tool) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 223)
        self.assertEqual(tools_doc["registry"]["tool_order"][191:198], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_12237_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 191)
        pre_tools_doc = copy.deepcopy(tools_doc)
        pre_tools_doc["registry"]["tool_order"] = [
            tool["name"] for tool in pre_defs["registry_tools"]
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
            facts_path = tmp_path / "pre-12237-seed-facts.json"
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
            self.assertIn("contract parity (#12237) applications: 21", run.stdout)
            self.assertIn("sweep parity (#12237) applications: 7", run.stdout)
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

    def test_overlay_is_idempotent(self):
        defs = {"registry_tools": [], "examples": {}, "router_catalog": {}}
        first = overlay.apply_contract_parity_12237(defs)
        self.assertEqual(len(first), len(NEW_TOOLS) * 3)
        self.assertEqual(overlay.apply_contract_parity_12237(defs), [])

        sweep = {}
        first_sweep = overlay.apply_sweep_parity_12237(sweep)
        self.assertEqual(len(first_sweep), len(NEW_TOOLS))
        self.assertEqual(overlay.apply_sweep_parity_12237(sweep), [])


if __name__ == "__main__":
    unittest.main()
