#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#12459 (#12460 + #12463) ownership overlay.

Kept out of test_render.py (file-size budget). test_render.py imports
Render12459Test so the contract-parity workflow executes these cases; this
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
import parity_overlays_12459 as overlay  # noqa: E402
from test_render_12458 import strip_12458_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.NEW_TOOL_NAMES


def strip_12459_overlay(defs_doc, sweep_doc):
    """Return copies of served docs with the #12458 and #12459 overlays removed."""
    defs, sweep_doc = strip_12458_overlay(defs_doc, sweep_doc)
    rebuilt_tools = []
    for tool in defs.get("registry_tools", []):
        name = tool.get("name")
        if name in NEW_TOOLS:
            continue
        if name == overlay.CODEOWNERS_TOOL:
            restored = copy.deepcopy(tool)
            restored["description"] = overlay.PRE_12459_CODEOWNERS_DESC
            restored["inputSchema"] = copy.deepcopy(overlay.PRE_12459_CODEOWNERS_SCHEMA)
            rebuilt_tools.append(restored)
        else:
            rebuilt_tools.append(tool)
    defs["registry_tools"] = rebuilt_tools
    examples = defs.get("examples", {})
    if overlay.CODEOWNERS_TOOL in examples:
        examples[overlay.CODEOWNERS_TOOL] = copy.deepcopy(overlay.PRE_12459_CODEOWNERS_EXAMPLE)
    for name in NEW_TOOLS:
        examples.pop(name, None)
        defs.get("router_catalog", {}).pop(name, None)

    sweep = {}
    for name, rows in sweep_doc.items():
        if name in NEW_TOOLS:
            continue
        if name == overlay.CODEOWNERS_TOOL and isinstance(rows, list) and rows:
            restored_rows = copy.deepcopy(rows)
            restored_rows[0]["query"] = copy.deepcopy(overlay.PRE_12459_CODEOWNERS_SWEEP_QUERY)
            sweep[name] = restored_rows
        else:
            sweep[name] = copy.deepcopy(rows)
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


class Render12459Test(unittest.TestCase):
    """#12459 overlay: byte-identical reproduction, idempotency, and passthrough."""

    def test_render_cli_reproduces_12459_parity_from_pre_12459_seed_facts(self):
        """render.py reproduces committed contracts from pre-#12459 (198-tool) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 206)
        self.assertEqual(tools_doc["registry"]["tool_order"][198:199], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_12459_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 198)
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
            facts_path = tmp_path / "pre-12459-seed-facts.json"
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
            self.assertIn("contract parity (#12459) applications: 6", run.stdout)
            self.assertIn("sweep parity (#12459) applications: 2", run.stdout)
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

    def test_overlay_is_idempotent_and_passes_future_facts_through(self):
        defs = {
            "registry_tools": [
                {
                    "name": overlay.CODEOWNERS_TOOL,
                    "description": overlay.PRE_12459_CODEOWNERS_DESC,
                    "inputSchema": copy.deepcopy(overlay.PRE_12459_CODEOWNERS_SCHEMA),
                }
            ],
            "examples": {
                overlay.CODEOWNERS_TOOL: copy.deepcopy(overlay.PRE_12459_CODEOWNERS_EXAMPLE),
            },
            "router_catalog": {},
        }
        first = overlay.apply_contract_parity_12459(defs)
        self.assertEqual(len(first), 6)
        self.assertEqual(overlay.apply_contract_parity_12459(defs), [])

        sweep = {
            overlay.CODEOWNERS_TOOL: [
                {
                    "label": "default",
                    "method": "GET",
                    "path": "/api/v0/codeowners/ownership",
                    "query": copy.deepcopy(overlay.PRE_12459_CODEOWNERS_SWEEP_QUERY),
                }
            ]
        }
        first_sweep = overlay.apply_sweep_parity_12459(sweep)
        self.assertEqual(len(first_sweep), 2)
        self.assertEqual(overlay.apply_sweep_parity_12459(sweep), [])

        # Future upstream rewording of list_codeowners_ownership passes through untouched.
        future = {
            "registry_tools": [
                {
                    "name": overlay.CODEOWNERS_TOOL,
                    "description": "Future upstream description.",
                    "inputSchema": {"type": "object", "properties": {}},
                },
                {
                    "name": overlay.RESOLVE_OWNERS_TOOL,
                    "description": "Future upstream resolve description.",
                    "inputSchema": {"type": "object", "properties": {}},
                },
            ],
            "examples": {
                overlay.CODEOWNERS_TOOL: {"owner_ref": "@acme/team"},
                overlay.RESOLVE_OWNERS_TOOL: {"resources": ["repo-1"]},
            },
            "router_catalog": {
                overlay.RESOLVE_OWNERS_TOOL: {"canonical": False, "cost": "moderate", "intents": ["custom"]},
            },
        }
        self.assertEqual(overlay.apply_contract_parity_12459(future), [])


if __name__ == "__main__":
    unittest.main()
