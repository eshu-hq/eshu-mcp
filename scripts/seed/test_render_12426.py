#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the #12426 live Kubernetes overlay.

Kept out of test_render.py (already past the file-size budget). test_render.py
imports Render12426Test so the contract-parity workflow, which runs only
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
import parity_overlays_12426 as overlay  # noqa: E402
from test_render_106 import strip_106_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
PRE_12426_FIXTURE_PATH = (
    Path(__file__).resolve().parent / "testdata" / "pre_12426_affected_tools.json"
)
NEW_TOOLS = (
    "list_kubernetes_resources",
    "count_kubernetes_resources",
    "get_kubernetes_topology",
)


def _canonical_json_sha256(value):
    canonical = json.dumps(value, sort_keys=True, separators=(",", ":")).encode("utf-8")
    return hashlib.sha256(canonical).hexdigest()


def _strip_new_tools(defs_doc, sweep_doc):
    """Return copies of the served docs with the #12426 tools and source.note removed."""
    defs = copy.deepcopy(defs_doc)
    defs["source"].pop("note", None)
    defs["registry_tools"] = [t for t in defs["registry_tools"] if t["name"] not in NEW_TOOLS]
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


class Render12426Test(unittest.TestCase):
    """#12426 overlay: byte-identical reproduction, idempotency, and passthrough."""

    def test_render_cli_reproduces_12426_parity_from_pre_12426_seed_facts(self):
        """render.py reproduces committed tools.json, tool_definitions.json, and sweep_resolutions.json from pre-#12426 (d5a98f4) facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))
        fixture = json.loads(PRE_12426_FIXTURE_PATH.read_text(encoding="utf-8"))

        self.assertEqual(fixture["source_commit"], "d5a98f4")
        self.assertEqual(fixture["tools_json"]["registry"]["tool_count"], 184)
        self.assertEqual(fixture["tools_json"]["registry"]["tool_order"][-1], "list_security_findings")
        self.assertEqual(tools_doc["registry"]["tool_order"][:184], fixture["tools_json"]["registry"]["tool_order"])
        self.assertEqual(tools_doc["registry"]["tool_order"][184:187], list(NEW_TOOLS))

        pre_106_defs, pre_106_sweep = strip_106_overlay(defs_doc, sweep_doc)
        pre_defs, pre_sweep = _strip_new_tools(pre_106_defs, pre_106_sweep)
        self.assertEqual(_canonical_json_sha256(pre_defs), fixture["untouched_184_definitions_sha256"])
        self.assertEqual(_canonical_json_sha256(pre_sweep), fixture["untouched_184_sweep_sha256"])

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(fixture["tools_json"], indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-12426-seed-facts.json"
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
            self.assertIn("contract parity (#12426) applications: 9", run.stdout)
            self.assertIn("sweep parity (#12426) applications: 3", run.stdout)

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

    def test_apply_parity_12426_overlays_are_idempotent_and_passthrough_future(self):
        """The #12426 overlays append once, stay open-world, and leave existing/future entries untouched."""
        defs = {"registry_tools": [], "examples": {}, "router_catalog": {}}
        applied = render.apply_contract_parity_12426(defs)
        self.assertEqual(len(applied), 9)
        self.assertEqual([t["name"] for t in defs["registry_tools"]], list(NEW_TOOLS))
        by_name = {t["name"]: t for t in defs["registry_tools"]}
        for tool in by_name.values():
            self.assertNotIn("additionalProperties", tool["inputSchema"])
        self.assertNotIn("required", by_name["list_kubernetes_resources"]["inputSchema"])
        self.assertEqual(by_name["count_kubernetes_resources"]["inputSchema"]["required"], ["group_by"])
        self.assertEqual(by_name["get_kubernetes_topology"]["inputSchema"]["required"], ["object_id"])
        for name in NEW_TOOLS:
            self.assertEqual(defs["router_catalog"][name]["intents"], overlay.UPSTREAM_INTENTS[name])
        self.assertEqual(render.apply_contract_parity_12426(defs), [])

        sweep = {}
        self.assertEqual(len(render.apply_sweep_parity_12426(sweep)), 3)
        self.assertEqual(sweep["get_kubernetes_topology"][0]["query"], {})
        self.assertEqual(render.apply_sweep_parity_12426(sweep), [])

        future_defs = {
            "registry_tools": [
                {"name": name, "description": "Future upstream wording.", "inputSchema": {"type": "object", "properties": {}}}
                for name in NEW_TOOLS
            ],
            "examples": {name: {"future": "x"} for name in NEW_TOOLS},
            "router_catalog": {name: {"canonical": True, "cost": "low", "intents": ["future"]} for name in NEW_TOOLS},
        }
        snapshot_defs = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_12426(future_defs), [])
        self.assertEqual(future_defs, snapshot_defs)

        future_sweep = {
            name: [{"label": "default", "method": "GET", "path": "/future", "arguments": {}, "body": None, "query": {}}]
            for name in NEW_TOOLS
        }
        snapshot_sweep = copy.deepcopy(future_sweep)
        self.assertEqual(render.apply_sweep_parity_12426(future_sweep), [])
        self.assertEqual(future_sweep, snapshot_sweep)


if __name__ == "__main__":
    unittest.main()
