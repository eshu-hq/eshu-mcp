#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#13462 MCP query fixes parity overlay.

strip_13462_overlay chains strip_13588_overlay (the later overlay) so every prior
reproduction test removes both overlays before re-rendering.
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
import parity_overlays_13462 as overlay  # noqa: E402
from test_render_13588 import strip_13588_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_13462_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #13588 and #13462 overlays removed."""
    if sweep_doc is None:
        defs = strip_13588_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_13588_overlay(defs_doc, sweep_doc)
    defs = copy.deepcopy(defs)
    for tool in defs.get("registry_tools", []):
        name = tool.get("name")
        if name == overlay.TRACE_DEPLOYMENT_CHAIN_TOOL:
            if tool.get("description") == overlay.POST_13462_TRACE_DEPLOYMENT_CHAIN_DESC:
                tool["description"] = overlay.PRE_13462_TRACE_DEPLOYMENT_CHAIN_DESC
            schema = tool.get("inputSchema", {})
            props = schema.get("properties", {})
            for key in overlay.TRACE_DEPLOYMENT_CHAIN_NEW_PROPERTIES:
                props.pop(key, None)
            if schema.get("required") == []:
                schema["required"] = ["service_name"]
        elif name == overlay.TRACE_RESOURCE_TO_CODE_TOOL:
            props = tool.get("inputSchema", {}).get("properties", {})
            if props.get("max_depth") == overlay.POST_13462_MAX_DEPTH_PROPERTY:
                props["max_depth"] = copy.deepcopy(overlay.PRE_13462_MAX_DEPTH_PROPERTY)
        elif name == overlay.COUNT_KUBERNETES_RESOURCES_TOOL:
            props = tool.get("inputSchema", {}).get("properties", {})
            props.pop("offset", None)

    if sweep_doc is None:
        return defs

    sweep = copy.deepcopy(sweep_doc)
    for row in sweep.get(overlay.TRACE_RESOURCE_TO_CODE_TOOL, []):
        if (
            isinstance(row, dict)
            and isinstance(row.get("arguments"), dict)
            and "max_depth" not in row["arguments"]
            and isinstance(row.get("body"), dict)
            and row["body"].get("max_depth") == 3
        ):
            row["body"]["max_depth"] = 8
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


class Render13462Test(unittest.TestCase):
    """#13462 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_13462_parity_from_pre_13462_seed_facts(self):
        (tools_src, tools_doc), (defs_src, defs_doc), (sweep_src, sweep_doc) = _load_served()

        pre_defs, pre_sweep = strip_13462_overlay(defs_doc, sweep_doc)
        self.assertEqual(
            pre_sweep[overlay.TRACE_RESOURCE_TO_CODE_TOOL][0]["body"]["max_depth"], 8
        )

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                tools_src.read_text(encoding="utf-8"), encoding="utf-8"
            )
            facts_path = tmp_path / "pre-13462-seed-facts.json"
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
            # trace_deployment_chain: description + workload_id + service_id + required = 4
            # trace_resource_to_code: max_depth = 1
            # count_kubernetes_resources: offset = 1
            # total = 6
            self.assertIn("contract parity (#13462) applications: 6", run.stdout)
            self.assertIn("sweep parity (#13462) applications: 1", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        _, (_, defs_doc), (_, sweep_doc) = _load_served()

        self.assertEqual(render.apply_contract_parity_13462(copy.deepcopy(defs_doc)), [])
        self.assertEqual(render.apply_sweep_parity_13462(copy.deepcopy(sweep_doc)), [])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}

        deploy = by_name[overlay.TRACE_DEPLOYMENT_CHAIN_TOOL]
        deploy_schema = deploy["inputSchema"]
        self.assertEqual(deploy_schema["required"], [])
        self.assertNotIn("anyOf", deploy_schema)
        self.assertNotIn("oneOf", deploy_schema)
        self.assertEqual(deploy_schema["properties"]["workload_id"]["type"], "string")
        self.assertEqual(deploy_schema["properties"]["service_id"]["type"], "string")
        self.assertIn("service_name, workload_id, or service_id", deploy["description"])

        trace = by_name[overlay.TRACE_RESOURCE_TO_CODE_TOOL]
        self.assertEqual(
            trace["inputSchema"]["properties"]["max_depth"],
            overlay.POST_13462_MAX_DEPTH_PROPERTY,
        )
        self.assertEqual(
            sweep_doc[overlay.TRACE_RESOURCE_TO_CODE_TOOL][0]["body"]["max_depth"], 3
        )

        k8s_count = by_name[overlay.COUNT_KUBERNETES_RESOURCES_TOOL]
        self.assertEqual(
            k8s_count["inputSchema"]["properties"]["offset"],
            overlay.COUNT_KUBERNETES_OFFSET_PROPERTY,
        )


if __name__ == "__main__":
    unittest.main()
