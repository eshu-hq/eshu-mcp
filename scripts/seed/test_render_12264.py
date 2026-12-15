#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#12264 Goal 5 Wave 3B MCP parity overlay.

Kept out of test_render.py (file-size budget). test_render.py imports
Render12264Test so the contract-parity workflow executes these cases; this
module also runs alone. strip_12264_overlay is the root of the append-order
strip chain: test_render_12259.strip_12259_overlay calls it first, so every
older reproduction test removes the #12264 overlay before re-rendering.
"""

import copy
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import parity_overlays_12264 as overlay  # noqa: E402
from test_render_135 import strip_135_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.TOOL_NAMES


def strip_12264_overlay(defs_doc, sweep_doc):
    """Return copies of served docs with the #12264 overlay removed."""
    defs, sweep_doc = strip_135_overlay(defs_doc, sweep_doc)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    for tool in defs["registry_tools"]:
        added = overlay.EXISTING_TOOL_PROPERTY_ADDITIONS.get(tool.get("name"))
        if added:
            props = tool.get("inputSchema", {}).get("properties")
            if isinstance(props, dict):
                for prop_name in added:
                    props.pop(prop_name, None)
        sentence_update = overlay.EXISTING_TOOL_SELECTOR_SENTENCE_UPDATES.get(tool.get("name"))
        if sentence_update and isinstance(tool.get("description"), str):
            old_sentence, new_sentence = sentence_update
            tool["description"] = tool["description"].replace(new_sentence, old_sentence, 1)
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


class Render12264Test(unittest.TestCase):
    """#12264 overlay: byte-identical reproduction, idempotency, and invariants."""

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

    def test_render_cli_reproduces_12264_parity_from_pre_12264_seed_facts(self):
        """render.py reproduces committed contracts from pre-#12264 (219-tool) facts."""
        tools_src, defs_src, sweep_src, tools_doc, defs_doc, sweep_doc = self._load()

        self.assertEqual(tools_doc["registry"]["tool_count"], 225)
        self.assertEqual(tools_doc["registry"]["tool_order"][219:223], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_12264_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 219)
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
            facts_path = tmp_path / "pre-12264-seed-facts.json"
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
            self.assertIn("contract parity (#12264) applications: 37", run.stdout)
            self.assertIn("sweep parity (#12264) applications: 4", run.stdout)
            self.assertIn("contract parity (#110) applications: 4", run.stdout)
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
        first = overlay.apply_contract_parity_12264(defs)
        self.assertEqual(len(first), len(NEW_TOOLS) * 3)
        self.assertEqual([tool["name"] for tool in defs["registry_tools"]], list(NEW_TOOLS))
        self.assertEqual(overlay.apply_contract_parity_12264(defs), [])

        sweep = {}
        self.assertEqual(len(overlay.apply_sweep_parity_12264(sweep)), len(NEW_TOOLS))
        self.assertEqual(overlay.apply_sweep_parity_12264(sweep), [])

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
        self.assertEqual(overlay.apply_contract_parity_12264(future), [])
        self.assertEqual(future, snapshot)

    def test_served_contract_invariants(self):
        """Served #12264 rows keep upstream bounds, selectors, non-secret rules, and filters."""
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

        self.assertEqual(
            by_name["get_work_item_detail"]["inputSchema"]["required"], ["work_item_key"]
        )
        self.assertEqual(
            defs_doc["examples"]["get_work_item_detail"], {"work_item_key": "<work_item_key>"}
        )
        self.assertEqual(
            by_name["list_vault_inventory"]["inputSchema"]["properties"]["entity_kind"]["enum"],
            [
                "auth_mount",
                "auth_role",
                "acl_policy",
                "secret_engine_mount",
                "kv_metadata",
                "identity_entity",
                "identity_alias",
                "identity_group",
            ],
        )
        self.assertIn("Never exposes secret values", by_name["list_vault_inventory"]["description"])
        self.assertIn(
            "Assignee and reporter identity are never returned",
            by_name["list_work_items"]["description"],
        )
        self.assertIn(
            "Assignee and reporter identity are never returned",
            by_name["get_work_item_detail"]["description"],
        )
        self.assertEqual(defs_doc["router_catalog"]["get_work_item_detail"]["cost"], "low")
        for name in NEW_TOOLS:
            self.assertIs(defs_doc["router_catalog"][name]["canonical"], False, name)

        for tool_name, expected_props in overlay.EXISTING_TOOL_PROPERTY_ADDITIONS.items():
            props = by_name[tool_name]["inputSchema"]["properties"]
            for prop_name in expected_props:
                self.assertIn(prop_name, props, f"{tool_name}.{prop_name}")

        for tool_name, (_, new_sentence) in overlay.EXISTING_TOOL_SELECTOR_SENTENCE_UPDATES.items():
            self.assertIn(new_sentence, by_name[tool_name]["description"], tool_name)


if __name__ == "__main__":
    unittest.main()
