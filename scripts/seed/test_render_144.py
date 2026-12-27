#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#144 cloud catalog, relationship, and
security-group rule parity overlay.

strip_144_overlay chains strip_914_overlay (the later overlay) so every prior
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
import parity_overlays_144 as overlay  # noqa: E402
from test_render_914 import strip_914_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]
NEW_TOOLS = overlay.TOOL_NAMES


def strip_144_overlay(defs_doc, sweep_doc=None):
    """Return copies of served docs with the #914 and #144 overlays removed."""
    if sweep_doc is None:
        defs = strip_914_overlay(defs_doc)
    else:
        defs, sweep_doc = strip_914_overlay(defs_doc, sweep_doc)
    defs = copy.deepcopy(defs)
    defs["registry_tools"] = [
        tool for tool in defs.get("registry_tools", []) if tool.get("name") not in NEW_TOOLS
    ]
    for name in NEW_TOOLS:
        defs.get("examples", {}).pop(name, None)
        defs.get("router_catalog", {}).pop(name, None)

    for tool in defs.get("registry_tools", []):
        if tool.get("name") != overlay.COUNT_CLOUD_RESOURCES_TOOL:
            continue
        if tool.get("description") == overlay.POST_144_COUNT_CLOUD_RESOURCES_DESC:
            tool["description"] = overlay.PRE_144_COUNT_CLOUD_RESOURCES_DESC
        props = tool.get("inputSchema", {}).get("properties", {})
        if props.get("group_by") == overlay.POST_144_GROUP_BY_PROPERTY:
            props["group_by"] = copy.deepcopy(overlay.PRE_144_GROUP_BY_PROPERTY)
        for key in overlay.COUNT_CLOUD_RESOURCES_NEW_PROPERTIES:
            props.pop(key, None)

    cat_row = defs.get("router_catalog", {}).get(overlay.COUNT_CLOUD_RESOURCES_TOOL)
    if isinstance(cat_row, dict) and cat_row.get("intents") == overlay.POST_144_COUNT_CLOUD_RESOURCES_INTENTS:
        cat_row["intents"] = list(overlay.PRE_144_COUNT_CLOUD_RESOURCES_INTENTS)

    if sweep_doc is None:
        return defs
    sweep = {
        name: copy.deepcopy(rows) for name, rows in sweep_doc.items() if name not in NEW_TOOLS
    }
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


class Render144Test(unittest.TestCase):
    """#144 overlay: byte-identical reproduction, idempotency, and schema invariants."""

    def test_render_cli_reproduces_144_parity_from_pre_144_seed_facts(self):
        (tools_src, tools_doc), (defs_src, defs_doc), (sweep_src, sweep_doc) = _load_served()

        self.assertEqual(tools_doc["registry"]["tool_count"], 230)
        self.assertEqual(tools_doc["registry"]["tool_order"][225:228], list(NEW_TOOLS))

        pre_defs, pre_sweep = strip_144_overlay(defs_doc, sweep_doc)
        self.assertEqual(len(pre_defs["registry_tools"]), 225)
        for name in NEW_TOOLS:
            self.assertNotIn(name, pre_sweep)
        pre_tools = copy.deepcopy(tools_doc)
        pre_tools["registry"]["tool_order"] = [t["name"] for t in pre_defs["registry_tools"]]
        pre_tools["registry"]["tool_count"] = 225
        pre_tools["source"]["census_count_constant"] = 225

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                json.dumps(pre_tools, indent=2) + "\n", encoding="utf-8"
            )
            facts_path = tmp_path / "pre-144-seed-facts.json"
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
            # 4 count_cloud_resources mutations (description, group_by,
            # include_catalog, router intents) + 3 tools x (definition,
            # example, router_catalog row).
            self.assertIn("contract parity (#144) applications: 13", run.stdout)
            self.assertIn("sweep parity (#144) applications: 3", run.stdout)
            self.assertEqual((contract_dir / "tools.json").read_bytes(), tools_src.read_bytes())
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())
            self.assertEqual((dispatch_dir / "sweep_resolutions.json").read_bytes(), sweep_src.read_bytes())

            # Re-running over already-rendered outputs stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((contract_dir / "tool_definitions.json").read_bytes(), defs_src.read_bytes())

    def test_overlay_is_idempotent_and_validates_schema_invariants(self):
        _, (_, defs_doc), (_, sweep_doc) = _load_served()

        # Already-applied contracts are a no-op.
        self.assertEqual(render.apply_contract_parity_144(copy.deepcopy(defs_doc)), [])
        self.assertEqual(render.apply_sweep_parity_144(copy.deepcopy(sweep_doc)), [])

        by_name = {tool["name"]: tool for tool in defs_doc["registry_tools"]}
        for name in NEW_TOOLS:
            tool = by_name[name]
            schema = tool["inputSchema"]
            self.assertEqual(schema["type"], "object", name)
            self.assertIs(schema["additionalProperties"], False, name)
            self.assertNotIn("anyOf", schema, name)
            self.assertNotIn("oneOf", schema, name)
            self.assertTrue(tool.get("title", "").strip(), name)
            self.assertIn("fields", schema["properties"], name)
            for prop_name, prop_spec in schema["properties"].items():
                self.assertNotIn("maxLength", prop_spec, f"{name}.{prop_name}")
            self.assertIn(name, defs_doc["router_catalog"], name)
            self.assertEqual(defs_doc["examples"][name], {}, name)

        types_tool = by_name[overlay.LIST_CLOUD_RESOURCE_TYPES_TOOL]
        self.assertEqual(types_tool["inputSchema"]["required"], [])
        types_props = types_tool["inputSchema"]["properties"]
        self.assertIs(types_props["include_catalog"]["default"], True)
        self.assertEqual(
            (types_props["limit"]["minimum"], types_props["limit"]["maximum"], types_props["limit"]["default"]),
            (1, 500, 100),
        )
        self.assertEqual(types_props["management_origin"]["enum"], ["declared", "applied", "observed"])
        self.assertIn("GET /api/v0/cloud/resource-types", types_tool["description"])

        rel_tool = by_name[overlay.LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL]
        self.assertEqual(rel_tool["inputSchema"]["required"], ["id"])
        rel_props = rel_tool["inputSchema"]["properties"]
        self.assertEqual(rel_props["direction"]["enum"], ["inbound", "outbound", "both"])
        self.assertEqual(rel_props["direction"]["default"], "both")
        self.assertEqual(
            (rel_props["limit"]["minimum"], rel_props["limit"]["maximum"], rel_props["limit"]["default"]),
            (1, 200, 50),
        )
        self.assertIn("private CIDRs and redacted CidrBlock UIDs are omitted", rel_tool["description"])

        sg_tool = by_name[overlay.LIST_SECURITY_GROUP_RULES_TOOL]
        self.assertEqual(sg_tool["inputSchema"]["required"], [])
        sg_props = sg_tool["inputSchema"]["properties"]
        self.assertEqual(sg_props["exposure_class"]["enum"], overlay.EXPOSURE_CLASSES)
        self.assertEqual(sg_props["cidr_scope"]["enum"], overlay.EXPOSURE_CLASSES)
        self.assertEqual(sg_props["peer_kind"]["enum"], ["cidr", "security_group", "prefix_list"])
        self.assertEqual(sg_props["direction"]["enum"], ["ingress", "egress"])
        self.assertEqual((sg_props["port"]["minimum"], sg_props["port"]["maximum"]), (0, 65535))
        self.assertIn("Private CIDRs are redacted", sg_tool["description"])

        count_tool = by_name[overlay.COUNT_CLOUD_RESOURCES_TOOL]
        self.assertEqual(count_tool["description"], overlay.POST_144_COUNT_CLOUD_RESOURCES_DESC)
        count_props = count_tool["inputSchema"]["properties"]
        self.assertEqual(count_props["group_by"], overlay.POST_144_GROUP_BY_PROPERTY)
        self.assertIs(count_props["include_catalog"]["default"], False)
        self.assertEqual(count_props["include_catalog"]["type"], "boolean")

        # The uid-shaped sweep id needs no escaping (":" is a legal path
        # character), and the forwarded limit is the sweep argument.
        rel_row = sweep_doc[overlay.LIST_CLOUD_RESOURCE_RELATIONSHIPS_TOOL][0]
        self.assertEqual(
            rel_row["path"],
            "/api/v0/cloud/resources/aws:123456789012:us-east-1:aws_ec2_security_group:sg-demo/relationships",
        )
        self.assertEqual(rel_row["query"], {"direction": "both", "limit": "5"})

    def test_overlay_skips_unexpected_pre_state(self):
        """A drifted count_cloud_resources description or group_by is left untouched."""
        _, (_, defs_doc), _ = _load_served()
        pre_defs = strip_144_overlay(defs_doc)
        drifted = copy.deepcopy(pre_defs)
        for tool in drifted["registry_tools"]:
            if tool["name"] == overlay.COUNT_CLOUD_RESOURCES_TOOL:
                tool["description"] = "drifted upstream description"
                tool["inputSchema"]["properties"]["group_by"]["enum"] = ["resource_type"]
        applied = render.apply_contract_parity_144(drifted)
        labels = {(name, kind, detail) for name, kind, detail in applied}
        self.assertNotIn((overlay.COUNT_CLOUD_RESOURCES_TOOL, "description", "144_catalog_grouping"), labels)
        self.assertNotIn((overlay.COUNT_CLOUD_RESOURCES_TOOL, "property", "group_by"), labels)
        self.assertIn((overlay.COUNT_CLOUD_RESOURCES_TOOL, "property", "include_catalog"), labels)
        by_name = {tool["name"]: tool for tool in drifted["registry_tools"]}
        self.assertEqual(by_name[overlay.COUNT_CLOUD_RESOURCES_TOOL]["description"], "drifted upstream description")


if __name__ == "__main__":
    unittest.main()
