#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the Wave C query parity overlay (eshu#12709, eshu#12710,
eshu#12711; all Part of eshu#12639).

Kept out of test_render.py (file-size budget). test_render.py imports
RenderWaveCTest so the contract-parity workflow executes these cases; this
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
import parity_overlays_wave_c as overlay  # noqa: E402
from test_render_135 import strip_135_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_wave_c_overlay(defs_doc):
    """Return a copy of defs_doc with the Wave C overlay reverted to pre-#12709/#12710/#12711."""
    defs = strip_135_overlay(defs_doc)
    for tool in defs.get("registry_tools", []):
        name = tool.get("name")
        props = tool.get("inputSchema", {}).get("properties", {})
        if name == overlay.RELATIONSHIP_EDGES_TOOL:
            tool["description"] = overlay.PRE_RELATIONSHIP_EDGES_DESC
            for key in overlay.NEW_12709_PROPERTIES:
                props.pop(key, None)
            if isinstance(props.get("verb"), dict):
                props["verb"]["description"] = overlay.PRE_RELATIONSHIP_EDGES_VERB_DESC
        elif name == overlay.INDEXED_REPOS_TOOL:
            tool["description"] = overlay.PRE_INDEXED_REPOS_DESC
            for key in overlay.NEW_12710_PROPERTIES:
                props.pop(key, None)
        elif name == overlay.ECOSYSTEM_DEP_GRAPH_TOOL:
            tool["description"] = overlay.PRE_WAVE_C_ECOSYSTEM_DESC
            for key in overlay.NEW_12711_PROPERTIES:
                props.pop(key, None)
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


class RenderWaveCTest(unittest.TestCase):
    """Wave C overlay: byte-identical reproduction, idempotency, schema bounds, and passthrough."""

    def test_render_cli_reproduces_wave_c_parity_from_pre_wave_c_seed_facts(self):
        """render.py reproduces committed contracts from pre-Wave C facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 228)
        pre_defs = strip_wave_c_overlay(defs_doc)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                tools_src.read_text(encoding="utf-8"), encoding="utf-8"
            )
            facts_path = tmp_path / "pre-wave-c-seed-facts.json"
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
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        pre_defs = strip_wave_c_overlay(defs_doc)
        by_name = {tool["name"]: tool for tool in pre_defs["registry_tools"]}
        defs = {
            "registry_tools": [
                by_name[overlay.RELATIONSHIP_EDGES_TOOL],
                by_name[overlay.INDEXED_REPOS_TOOL],
                by_name[overlay.ECOSYSTEM_DEP_GRAPH_TOOL],
            ],
        }
        first = render.apply_contract_parity_wave_c(defs)
        self.assertEqual(len(first), 11)
        self.assertEqual(render.apply_contract_parity_wave_c(defs), [])

        by_post = {tool["name"]: tool for tool in defs["registry_tools"]}

        edges = by_post[overlay.RELATIONSHIP_EDGES_TOOL]
        self.assertEqual(edges["description"], overlay.POST_RELATIONSHIP_EDGES_DESC)
        edges_schema = edges["inputSchema"]
        self.assertNotIn("anyOf", edges_schema)
        self.assertNotIn("oneOf", edges_schema)
        self.assertEqual(edges_schema["required"], ["verb"])
        self.assertEqual(
            set(edges_schema["properties"].keys()),
            {"verb", "source_tool", "limit", "cursor"},
        )
        self.assertNotIn("enum", edges_schema["properties"]["verb"])
        self.assertEqual(edges_schema["properties"]["cursor"]["type"], "string")
        for fragment in (
            "truncated and has_more are set",
            "pass next_cursor as cursor",
            "DEPENDS_ON",
            "SATISFIED_BY",
            "READS_REMOTE_STATE",
        ):
            self.assertIn(fragment, edges["description"])
        self.assertIn("SATISFIED_BY", edges_schema["properties"]["verb"]["description"])
        self.assertIn("READS_REMOTE_STATE", edges_schema["properties"]["verb"]["description"])
        for prop_schema in edges_schema["properties"].values():
            self.assertNotIn("maxLength", prop_schema)

        repos = by_post[overlay.INDEXED_REPOS_TOOL]
        self.assertEqual(repos["description"], overlay.POST_INDEXED_REPOS_DESC)
        repos_schema = repos["inputSchema"]
        self.assertNotIn("anyOf", repos_schema)
        self.assertNotIn("oneOf", repos_schema)
        self.assertEqual(repos_schema["required"], [])
        self.assertEqual(
            set(repos_schema["properties"].keys()),
            {"limit", "name", "offset", "projection", "org", "include_stubs"},
        )
        self.assertEqual(repos_schema["properties"]["org"]["type"], "string")
        self.assertEqual(repos_schema["properties"]["include_stubs"]["type"], "boolean")
        self.assertIs(repos_schema["properties"]["include_stubs"]["default"], False)
        for prop_schema in repos_schema["properties"].values():
            self.assertNotIn("maxLength", prop_schema)

        graph = by_post[overlay.ECOSYSTEM_DEP_GRAPH_TOOL]
        self.assertEqual(graph["description"], overlay.POST_WAVE_C_ECOSYSTEM_DESC)
        graph_schema = graph["inputSchema"]
        self.assertIs(graph_schema["additionalProperties"], False)
        self.assertEqual(graph_schema["required"], [])
        self.assertNotIn("anyOf", graph_schema)
        self.assertNotIn("oneOf", graph_schema)
        self.assertEqual(
            set(graph_schema["properties"].keys()),
            {
                "scope",
                "match",
                "include_summaries",
                "include_edges",
                "limit",
                "cursor",
                "org",
                "include_stubs",
                "verbs",
                "exclude_tools",
            },
        )
        self.assertEqual(graph_schema["properties"]["org"]["type"], "string")
        self.assertEqual(graph_schema["properties"]["include_stubs"]["type"], "boolean")
        self.assertIs(graph_schema["properties"]["include_stubs"]["default"], False)
        self.assertEqual(
            graph_schema["properties"]["verbs"],
            {
                "description": (
                    "Optional list of up to 16 relationship verbs restricting "
                    "returned edges to those verbs (for example "
                    "[\"DEPENDS_ON\", \"SATISFIED_BY\"])."
                ),
                "items": {
                    "enum": [
                        "DEPENDS_ON",
                        "DEPLOYS_FROM",
                        "DISCOVERS_CONFIG_IN",
                        "PROVISIONS_DEPENDENCY_FOR",
                        "READS_CONFIG_FROM",
                        "SATISFIED_BY",
                        "USES_MODULE",
                    ],
                    "type": "string",
                },
                "maxItems": 16,
                "type": "array",
            },
        )
        self.assertEqual(
            graph_schema["properties"]["exclude_tools"],
            {
                "description": (
                    "Optional list of up to 32 source_tool extractor tokens "
                    "whose edges are excluded (for example [\"kustomize\", "
                    "\"helm\"])."
                ),
                "items": {"type": "string"},
                "maxItems": 32,
                "type": "array",
            },
        )
        for fragment in ("edges_truncated", "exclude_tools", "include_stubs"):
            self.assertIn(fragment, graph["description"])
        for prop_schema in graph_schema["properties"].values():
            self.assertNotIn("maxLength", prop_schema)

        future = {
            "registry_tools": [
                {
                    "name": overlay.RELATIONSHIP_EDGES_TOOL,
                    "description": "Future upstream relationship edges description.",
                    "inputSchema": {
                        "type": "object",
                        "properties": {"verb": {"type": "string"}},
                        "required": ["verb"],
                    },
                },
                {
                    "name": overlay.INDEXED_REPOS_TOOL,
                    "description": "Future upstream indexed repositories description.",
                    "inputSchema": {
                        "type": "object",
                        "properties": {"limit": {"type": "integer"}},
                        "required": [],
                    },
                },
                {
                    "name": overlay.ECOSYSTEM_DEP_GRAPH_TOOL,
                    "description": "Future upstream ecosystem dependency graph description.",
                    "inputSchema": {
                        "type": "object",
                        "additionalProperties": False,
                        "properties": {"scope": {"type": "string"}},
                        "required": [],
                    },
                },
            ],
        }
        snapshot = copy.deepcopy(future)
        self.assertEqual(render.apply_contract_parity_wave_c(future), [])
        self.assertEqual(future, snapshot)


if __name__ == "__main__":
    unittest.main()
