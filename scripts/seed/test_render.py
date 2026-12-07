#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Unit tests for scripts/seed/render.py (idempotency and edge contracts)."""

import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import render  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


class RenderTest(unittest.TestCase):
    def test_apply_router_closed_world_sets_and_stays_idempotent(self):
        definitions = {
            "router_tools": [
                {"name": "find_tool", "inputSchema": {"type": "object", "properties": {}}},
                {"name": "call_tool", "inputSchema": {"type": "object", "properties": {}}},
            ]
        }
        first = render.apply_router_closed_world(definitions)
        self.assertEqual(len(first), 2)
        for tool in definitions["router_tools"]:
            self.assertIs(tool["inputSchema"]["additionalProperties"], False)

        second = render.apply_router_closed_world(definitions)
        self.assertEqual(second, [])

    def test_render_cli_idempotent_and_rejects_duplicate_tools(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))

        # Strip router_tools additionalProperties to simulate raw seed facts.
        raw_router_pair = []
        for tool in defs_doc["router_tools"]:
            schema = dict(tool["inputSchema"])
            schema.pop("additionalProperties", None)
            raw_router_pair.append(
                {
                    "name": tool["name"],
                    "description": tool["description"],
                    "input_schema": schema,
                }
            )

        facts = {
            "source_constants": defs_doc["source"]["bounds"],
            "registry": [
                {
                    "name": tool["name"],
                    "description": tool["description"],
                    "input_schema": tool["inputSchema"],
                }
                for tool in defs_doc["registry_tools"]
            ],
            "router_pair": raw_router_pair,
            "examples": defs_doc["examples"],
            "core_router_names": defs_doc["core_router_names"],
            "production_hidden": defs_doc["production_hidden"],
            "router_catalog": defs_doc["router_catalog"],
            "resolutions": {
                name: [{"label": "ok", "method": "GET", "path": "/"}]
                for name in tools_doc["registry"]["tool_order"]
            },
        }

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            shutil.copy2(tools_src, contract_dir / "tools.json")

            facts_path = tmp_path / "seed-facts.json"
            facts_path.write_text(json.dumps(facts), encoding="utf-8")

            cmd = [
                sys.executable,
                "-B",
                str(Path(__file__).resolve().parent / "render.py"),
                "--facts",
                str(facts_path),
                "--commit",
                "deadbeef" * 5,
                "--ownership-sha256",
                "cafebabe" * 8,
                "--root",
                str(tmp_path),
            ]
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            run1 = {
                p: (tmp_path / p).read_bytes()
                for p in (
                    "contracts/tool-registry/v1/tools.json",
                    "contracts/tool-registry/v1/tool_definitions.json",
                    "internal/dispatch/testdata/sweep_resolutions.json",
                )
            }
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            for p, first_bytes in run1.items():
                self.assertEqual((tmp_path / p).read_bytes(), first_bytes, f"{p} drifted on re-run")

            rendered_tools = json.loads(run1["contracts/tool-registry/v1/tools.json"])
            self.assertEqual(
                rendered_tools["source"]["ownership_map"],
                "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md",
            )
            self.assertEqual(rendered_tools["registry"]["tool_count"], 180)
            self.assertEqual(
                rendered_tools["registry"]["tool_order"][-4:],
                [
                    "list_dns_records",
                    "list_terraform_providers",
                    "list_terraform_modules",
                    "trace_repo_to_infrastructure",
                ],
            )
            rendered_defs = json.loads(run1["contracts/tool-registry/v1/tool_definitions.json"])
            for tool in rendered_defs["router_tools"]:
                self.assertIs(tool["inputSchema"]["additionalProperties"], False)

            bad_facts = dict(facts)
            bad_facts["registry"] = list(facts["registry"]) + [facts["registry"][0]]
            bad_path = tmp_path / "bad-facts.json"
            bad_path.write_text(json.dumps(bad_facts), encoding="utf-8")
            bad_cmd = list(cmd)
            bad_cmd[bad_cmd.index("--facts") + 1] = str(bad_path)
            proc = subprocess.run(bad_cmd, capture_output=True, text=True)
            self.assertNotEqual(proc.returncode, 0)


if __name__ == "__main__":
    unittest.main()
