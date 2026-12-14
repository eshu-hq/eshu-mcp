#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#12259 supply-chain MCP parity overlay.

Kept out of test_render.py (file-size budget). test_render.py imports
Render12259Test so the contract-parity workflow executes these cases; this
module also runs alone. strip_12259_overlay is the root of the append-order
strip chain: test_render_12675.strip_12675_overlay calls it first, so every
older reproduction test removes the eleven #12259 tools before re-rendering.
"""

import copy
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import parity_overlays_12259 as overlay  # noqa: E402
from test_render_12264 import strip_12264_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.TOOL_NAMES

# Upstream eshu#12259 metadata-only invariant: no secret-scanning filter may
# carry a secret value, snippet, SARIF message, or free-text comment.
FORBIDDEN_SECRET_FIELDS = (
    "secret",
    "raw_secret",
    "secret_value",
    "snippet",
    "match",
    "sarif_message",
    "message",
    "comment",
    "dismissed_comment",
    "resolution_comment",
)


def strip_12259_overlay(defs_doc, sweep_doc):
    """Return copies of served docs with the #12264 and #12259 overlays removed."""
    defs, sweep_doc = strip_12264_overlay(defs_doc, sweep_doc)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    for name in NEW_TOOLS:
        defs.get("examples", {}).pop(name, None)
        defs.get("router_catalog", {}).pop(name, None)
    sweep = {
        name: copy.deepcopy(rows) for name, rows in sweep_doc.items() if name not in NEW_TOOLS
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


class Render12259Test(unittest.TestCase):
    """#12259 overlay: byte-identical reproduction, idempotency, and invariants."""

    def _load(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        return (
            tools_src,
            defs_src,
            sweep_src,
            json.loads(tools_src.read_text(encoding="utf-8")),
            json.loads(defs_src.read_text(encoding="utf-8")),
            json.loads(sweep_src.read_text(encoding="utf-8")),
        )

    def test_render_cli_reproduces_12259_parity_from_pre_12259_seed_facts(self):
        """render.py reproduces committed contracts from pre-#12259 (208-tool) facts."""
        tools_src, defs_src, sweep_src, tools_doc, defs_doc, sweep_doc = self._load()

        self.assertEqual(tools_doc["registry"]["tool_count"], 223)
        self.assertEqual(tools_doc["registry"]["tool_order"][208:219], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_12259_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 208)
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
            facts_path = tmp_path / "pre-12259-seed-facts.json"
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
            self.assertIn("contract parity (#12259) applications: 33", run.stdout)
            self.assertIn("sweep parity (#12259) applications: 11", run.stdout)
            self.assertIn("contract parity (#12264) applications: 37", run.stdout)
            self.assertIn("sweep parity (#12264) applications: 4", run.stdout)
            self.assertIn("contract parity (#110) applications: 15", run.stdout)
            for path, src in (
                (contract_dir / "tools.json", tools_src),
                (contract_dir / "tool_definitions.json", defs_src),
                (dispatch_dir / "sweep_resolutions.json", sweep_src),
            ):
                self.assertEqual(path.read_text(encoding="utf-8"), src.read_text(encoding="utf-8"))

            # Re-rendering over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_text(encoding="utf-8"),
                defs_src.read_text(encoding="utf-8"),
            )

    def test_overlay_is_idempotent_and_passes_future_facts_through(self):
        defs = {"registry_tools": [], "examples": {}, "router_catalog": {}}
        first = overlay.apply_contract_parity_12259(defs)
        self.assertEqual(len(first), len(NEW_TOOLS) * 3)
        self.assertEqual([tool["name"] for tool in defs["registry_tools"]], list(NEW_TOOLS))
        self.assertEqual(overlay.apply_contract_parity_12259(defs), [])

        sweep = {}
        self.assertEqual(len(overlay.apply_sweep_parity_12259(sweep)), len(NEW_TOOLS))
        self.assertEqual(overlay.apply_sweep_parity_12259(sweep), [])

        future = {
            "registry_tools": [
                {"name": name, "description": "future", "inputSchema": {"type": "object"}}
                for name in NEW_TOOLS
            ],
            "examples": {name: {"x": 1} for name in NEW_TOOLS},
            "router_catalog": {
                name: {"canonical": True, "cost": "low", "intents": ["custom"]} for name in NEW_TOOLS
            },
        }
        snapshot = copy.deepcopy(future)
        self.assertEqual(overlay.apply_contract_parity_12259(future), [])
        self.assertEqual(future, snapshot)

    def test_served_contract_invariants(self):
        """Served #12259 rows keep upstream bounds, selectors, and metadata-only filters."""
        _, _, _, _, defs_doc, sweep_doc = self._load()
        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        for name in NEW_TOOLS:
            tool = by_name[name]
            schema = tool["inputSchema"]
            self.assertEqual(schema["type"], "object", name)
            self.assertNotIn("anyOf", schema, name)
            self.assertNotIn("oneOf", schema, name)
            self.assertTrue(tool.get("title", "").strip(), name)
            limit = schema["properties"].get("limit")
            if limit is not None:
                self.assertEqual(
                    (limit["minimum"], limit["maximum"], limit["default"]), (1, 200, 50), name
                )
            self.assertEqual(len(sweep_doc[name]), 1, name)
            self.assertEqual(sweep_doc[name][0]["method"], "GET", name)

        self.assertEqual(by_name["list_advisories"]["inputSchema"]["properties"]["kev"]["type"], "boolean")
        for name, required in (
            ("get_vulnerability_detail", ["advisory_id"]),
            ("list_package_dependency_chains", ["repository_id"]),
            ("list_repository_manifest_dependencies", ["repository_id"]),
        ):
            self.assertEqual(by_name[name]["inputSchema"]["required"], required, name)
            self.assertEqual(defs_doc["examples"][name], {required[0]: f"<{required[0]}>"}, name)
        self.assertEqual(
            by_name["list_dependencies"]["inputSchema"]["properties"]["direction"]["enum"],
            ["forward", "reverse"],
        )
        secret = by_name["list_secret_scanning_alerts"]
        self.assertIn("Never returns raw secrets", secret["description"])
        for field in FORBIDDEN_SECRET_FIELDS:
            self.assertNotIn(field, secret["inputSchema"]["properties"])
        self.assertEqual(defs_doc["router_catalog"]["get_vulnerability_detail"]["cost"], "low")
        for name in NEW_TOOLS:
            self.assertIs(defs_doc["router_catalog"][name]["canonical"], False, name)


if __name__ == "__main__":
    unittest.main()
