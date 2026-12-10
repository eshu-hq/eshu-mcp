#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#106 DevSecOps & schema-parity overlay.

Kept out of test_render.py (already past the file-size budget). test_render.py
imports Render106Test so the contract-parity workflow, which runs only
test_render.py, still executes these cases; this module also runs alone.
"""

import copy
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import render  # noqa: E402
import parity_overlays_106 as overlay  # noqa: E402
from test_render_110 import strip_110_overlay  # noqa: E402
from test_render_12237 import strip_12237_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
PRE_106_FIXTURE_PATH = (
    Path(__file__).resolve().parent / "testdata" / "pre_106_affected_tools.json"
)
NEW_TOOLS = overlay.NEW_TOOL_NAMES


def _canonical_json_sha256(value):
    canonical = json.dumps(value, sort_keys=True, separators=(",", ":")).encode("utf-8")
    return hashlib.sha256(canonical).hexdigest()


def strip_106_overlay(defs_doc, sweep_doc, fixture=None):
    """Return copies of served docs with #110/#106 overlays removed and 6 existing tools restored."""
    if fixture is None:
        fixture = json.loads(PRE_106_FIXTURE_PATH.read_text(encoding="utf-8"))
    pre_existing = fixture["affected_existing_tools"]
    defs, sweep_doc = strip_12237_overlay(defs_doc, sweep_doc)
    defs = strip_110_overlay(defs)
    defs["source"].pop("note", None)
    rebuilt_tools = []
    for tool in defs["registry_tools"]:
        name = tool["name"]
        if name in NEW_TOOLS:
            continue
        if name in pre_existing:
            rebuilt_tools.append(copy.deepcopy(pre_existing[name]))
        else:
            rebuilt_tools.append(tool)
    defs["registry_tools"] = rebuilt_tools
    for name in NEW_TOOLS:
        defs["examples"].pop(name, None)
        defs["router_catalog"].pop(name, None)
    sweep = {name: rows for name, rows in sweep_doc.items() if name not in NEW_TOOLS}
    return defs, sweep


def _seed_facts(defs_doc, sweep_doc):
    """Build render.py seed facts from served docs (prior overlays then no-op)."""

    def tool_facts(tools):
        return [
            {"name": t["name"], "description": t["description"], "input_schema": copy.deepcopy(t["inputSchema"])}
            for t in tools
        ]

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


class Render106Test(unittest.TestCase):
    """#106 overlay: byte-identical reproduction, idempotency, and passthrough."""

    def test_render_cli_reproduces_106_parity_from_pre_106_seed_facts(self):
        """render.py reproduces committed tools.json, tool_definitions.json, and sweep_resolutions.json from pre-#106 (73bd9c4) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture = json.loads(PRE_106_FIXTURE_PATH.read_text(encoding="utf-8"))

        self.assertEqual(fixture["source_commit"], "73bd9c4")
        self.assertEqual(fixture["tools_json"]["registry"]["tool_count"], 187)
        self.assertEqual(fixture["tools_json"]["registry"]["tool_order"][-1], "get_kubernetes_topology")
        self.assertEqual(tools_doc["registry"]["tool_order"][:187], fixture["tools_json"]["registry"]["tool_order"])
        self.assertEqual(tools_doc["registry"]["tool_order"][187:191], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_106_overlay(defs_doc, sweep_doc, fixture)
        self.assertEqual(_canonical_json_sha256(pre_defs), fixture["untouched_187_definitions_sha256"])
        self.assertEqual(_canonical_json_sha256(pre_sweep), fixture["untouched_187_sweep_sha256"])

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(fixture["tools_json"], indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-106-seed-facts.json"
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
            self.assertIn("contract parity (#106) applications: 31", run.stdout)
            self.assertIn("sweep parity (#106) applications: 4", run.stdout)

            outputs = {
                "tools.json": (contract_dir / "tools.json", tools_src),
                "tool_definitions.json": (contract_dir / "tool_definitions.json", defs_src),
                "sweep_resolutions.json": (dispatch_dir / "sweep_resolutions.json", sweep_src),
            }
            for label, (rendered, committed) in outputs.items():
                self.assertEqual(rendered.read_bytes(), committed.read_bytes(), f"{label} drifted from committed copy")

            subprocess.run(cmd, check=True, capture_output=True, text=True)
            for label, (rendered, committed) in outputs.items():
                self.assertEqual(rendered.read_bytes(), committed.read_bytes(), f"{label} drifted on re-run")

    def test_apply_parity_106_overlays_are_idempotent_and_passthrough_future(self):
        """The #106 overlays apply once, declare closed-world schemas with no anyOf, and leave future entries untouched."""
        fixture = json.loads(PRE_106_FIXTURE_PATH.read_text(encoding="utf-8"))
        defs = {
            "registry_tools": [copy.deepcopy(t) for t in fixture["affected_existing_tools"].values()],
            "examples": {},
            "router_catalog": {},
        }
        applied = render.apply_contract_parity_106(defs)
        self.assertEqual(len(applied), 31)
        by_name = {t["name"]: t for t in defs["registry_tools"]}
        for name in NEW_TOOLS:
            self.assertIn(name, by_name)
            schema = by_name[name]["inputSchema"]
            self.assertIs(schema["additionalProperties"], False)
            self.assertNotIn("anyOf", schema)
            self.assertNotIn("oneOf", schema)
        self.assertEqual(by_name["correlate_cve_end_to_end"]["inputSchema"]["required"], ["cve_id"])
        self.assertEqual(defs["examples"]["correlate_cve_end_to_end"], {"cve_id": "CVE-2024-3094"})
        self.assertIn("provider", by_name["count_cloud_resources"]["inputSchema"]["properties"]["group_by"]["enum"])
        self.assertIn("cve_id", by_name["get_supply_chain_impact_inventory"]["inputSchema"]["properties"]["group_by"]["enum"])
        self.assertIn("package_id", by_name["get_supply_chain_impact_inventory"]["inputSchema"]["properties"]["group_by"]["enum"])
        self.assertIn("include_security_findings", by_name["trace_repo_to_infrastructure"]["inputSchema"]["properties"])
        self.assertEqual(render.apply_contract_parity_106(defs), [])

        sweep = {}
        self.assertEqual(len(render.apply_sweep_parity_106(sweep)), 4)
        self.assertEqual(render.apply_sweep_parity_106(sweep), [])

        future_defs = {
            "registry_tools": [
                {"name": name, "description": "Future upstream wording.", "inputSchema": {"type": "object", "properties": {}}}
                for name in NEW_TOOLS
            ],
            "examples": {name: {"future": "x"} for name in NEW_TOOLS},
            "router_catalog": {name: {"canonical": True, "cost": "low", "intents": ["future"]} for name in NEW_TOOLS},
        }
        snapshot_defs = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_106(future_defs), [])
        self.assertEqual(future_defs, snapshot_defs)

        future_sweep = {
            name: [{"label": "default", "method": "GET", "path": "/future", "arguments": {}, "body": None}]
            for name in NEW_TOOLS
        }
        snapshot_sweep = copy.deepcopy(future_sweep)
        self.assertEqual(render.apply_sweep_parity_106(future_sweep), [])
        self.assertEqual(future_sweep, snapshot_sweep)


if __name__ == "__main__":
    unittest.main()
