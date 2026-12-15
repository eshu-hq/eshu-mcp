#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#135 core parity overlay.

Covers #12758 (64 KiB budget & universal fields), #12760/#12786
(list_collectors pagination), and #12756/#12505 (list_security_findings &
count_security_findings filters/pagination). strip_135_overlay is the root of
the strip chain so all prior reproduction tests strip #135 before re-rendering.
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
import parity_overlays_135 as overlay  # noqa: E402
from test_render_136 import strip_136_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_135_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #136 and #135 overlays stripped."""
    if sweep_doc is None:
        defs = strip_136_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_136_overlay(defs_doc, sweep_doc)
    for section in ("registry_tools", "router_tools"):
        for tool in defs.get(section, []):
            if not isinstance(tool, dict):
                continue
            props = tool.get("inputSchema", {}).get("properties")
            if isinstance(props, dict):
                props.pop("fields", None)
    for tool in defs.get("router_tools", []):
        if (
            isinstance(tool, dict)
            and tool.get("name") == overlay.BATCH_CALL_TOOL_NAME
            and tool.get("description") == overlay.POST_135_BATCH_CALL_DESC
        ):
            tool["description"] = overlay.PRE_135_BATCH_CALL_DESC
    for tool in defs.get("registry_tools", []):
        name = tool.get("name")
        props = tool.get("inputSchema", {}).get("properties", {})
        if name == overlay.LIST_COLLECTORS_TOOL:
            for key in overlay.LIST_COLLECTORS_NEW_PROPERTIES:
                props.pop(key, None)
        elif name == overlay.LIST_SECURITY_FINDINGS_TOOL:
            if tool.get("description") == overlay.POST_135_LIST_SECURITY_DESC:
                tool["description"] = overlay.PRE_135_LIST_SECURITY_DESC
            for key in overlay.LIST_SECURITY_FINDINGS_NEW_PROPERTIES:
                props.pop(key, None)
        elif name == overlay.COUNT_SECURITY_FINDINGS_TOOL:
            if tool.get("description") == overlay.POST_135_COUNT_SECURITY_DESC:
                tool["description"] = overlay.PRE_135_COUNT_SECURITY_DESC
            for key in overlay.COUNT_SECURITY_FINDINGS_NEW_PROPERTIES:
                props.pop(key, None)

    if sweep_doc is None:
        return defs

    sweep = copy.deepcopy(sweep_doc)
    for row in sweep.get(overlay.LIST_COLLECTORS_TOOL, []):
        if (
            isinstance(row, dict)
            and row.get("path") == "/api/v0/status/collectors"
            and row.get("arguments") == {}
            and row.get("query") == overlay.LIST_COLLECTORS_DEFAULT_QUERY
        ):
            row.pop("query", None)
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


class Render135Test(unittest.TestCase):
    """#135 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_135_parity_from_pre_135_seed_facts(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["dispatch_bounds"]["default_response_byte_budget"], 65536)
        pre_defs, pre_sweep = strip_135_overlay(defs_doc, sweep_doc)
        pre_tools = copy.deepcopy(tools_doc)
        pre_tools["dispatch_bounds"]["default_response_byte_budget"] = 262144
        pre_tools["registry"]["tool_order"] = [t["name"] for t in pre_defs["registry_tools"]]
        pre_tools["registry"]["tool_count"] = len(pre_tools["registry"]["tool_order"])
        pre_tools["source"]["census_count_constant"] = pre_tools["registry"]["tool_count"]

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(pre_tools, indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-135-seed-facts.json"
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
            self.assertIn("contract parity (#135) applications: 239", run.stdout)
            self.assertIn("sweep parity (#135) applications: 1", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        # Already-applied contracts are a no-op.
        self.assertEqual(render.apply_contract_parity_135(copy.deepcopy(defs_doc)), [])
        self.assertEqual(render.apply_sweep_parity_135(copy.deepcopy(sweep_doc)), [])

        # Every registry and router tool carries the canonical fields property.
        for section in ("registry_tools", "router_tools"):
            for tool in defs_doc[section]:
                props = tool["inputSchema"]["properties"]
                self.assertEqual(props.get("fields"), overlay.UNIVERSAL_FIELDS_PROPERTY, tool["name"])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        collectors_props = by_name["list_collectors"]["inputSchema"]["properties"]
        self.assertEqual(
            (collectors_props["limit"]["minimum"], collectors_props["limit"]["maximum"], collectors_props["limit"]["default"]),
            (1, 500, 100),
        )
        self.assertEqual((collectors_props["offset"]["minimum"], collectors_props["offset"]["default"]), (0, 0))

        findings_props = by_name["list_security_findings"]["inputSchema"]["properties"]
        for key in ("since", "finding_type", "q", "sort", "fields"):
            self.assertIn(key, findings_props)
            self.assertNotIn("maxLength", findings_props[key])
        self.assertEqual(findings_props["since"]["format"], "date-time")
        self.assertEqual(findings_props["sort"]["enum"], ["severity", "last_seen_desc", "event_count_desc"])
        self.assertEqual(findings_props["sort"]["default"], "severity")

        summary_props = by_name["count_security_findings"]["inputSchema"]["properties"]
        for key in ("limit", "offset", "since", "finding_type", "fields"):
            self.assertIn(key, summary_props)
            self.assertNotIn("maxLength", summary_props[key])
        self.assertEqual(
            (summary_props["limit"]["minimum"], summary_props["limit"]["maximum"], summary_props["limit"]["default"]),
            (1, 200, 50),
        )
        self.assertEqual(
            (summary_props["offset"]["minimum"], summary_props["offset"]["maximum"], summary_props["offset"]["default"]),
            (0, 10000, 0),
        )


if __name__ == "__main__":
    unittest.main()
