#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Unit tests for scripts/seed/render.py (idempotency and edge contracts)."""

import copy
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

PRE_12319_ADVISORY_RAW_DESC = (
    "List source-only advisory evidence by CVE, advisory, package, repository, "
    "service, or workload. Repository/service/workload scopes derive advisory "
    "anchors from reducer-owned impact findings only; provider-alert-only rows "
    "are not promoted into owned vulnerability truth."
)
PRE_12319_SEARCH_PREFIX = (
    "Search indexed file content across repositories (substring match, "
    "ordered by repository then path)."
)
POST_12319_SEARCH_PREFIX = (
    "Search indexed file content across repositories (substring match, "
    "ordered by repository then path by default). Pass group_by=\"repo_id\" "
    "(default limit 50, requires a trigram when unscoped) to prefilter and "
    "rank matching repositories by match_count before drilling into specific "
    "repo_ids, or pass order=\"unordered\" for a fast bounded trigram scan "
    "when deterministic order and cursor pagination are not needed."
)
PRE_12319_RESOLVE_DESC = (
    "Resolve an exact case-sensitive entity name. Omitting type (and repo_id) "
    "runs a global search across every kind by exact name (repository, "
    "workload, package, and content entity) and returns one ranked list where "
    "each match carries its kind, canonical id, and next selector; names under "
    "3 characters are refused. A supplied type narrows the global lookup to "
    "that index. Repository, directory, and file types require repo_id. "
    "Canonical content-entity IDs keep their dedicated exact path."
)
PRE_12319_RESOLVE_TYPE_DESC = (
    "Single entity type. Optional: omit it (with no repo_id) to search every "
    "kind by exact name; workload keeps its authoritative graph path."
)


def _downgrade_to_pre_12319_seed_facts(defs_doc, sweep_doc):
    """Build raw pre-#12319 seed facts from the committed contracts."""
    raw_registry = []
    for tool in defs_doc["registry_tools"]:
        name = tool["name"]
        desc = tool["description"]
        schema = copy.deepcopy(tool["inputSchema"])
        if name == "list_advisory_evidence":
            desc = PRE_12319_ADVISORY_RAW_DESC
            schema["properties"].pop("detail", None)
            schema["properties"]["limit"]["default"] = 50
        elif name == "search_file_content":
            assert desc.startswith(POST_12319_SEARCH_PREFIX)
            desc = PRE_12319_SEARCH_PREFIX + desc[len(POST_12319_SEARCH_PREFIX):]
            schema["properties"].pop("group_by", None)
            schema["properties"].pop("order", None)
        elif name == "resolve_entity":
            desc = PRE_12319_RESOLVE_DESC
            schema["properties"]["type"]["description"] = PRE_12319_RESOLVE_TYPE_DESC
        raw_registry.append(
            {
                "name": name,
                "description": desc,
                "input_schema": schema,
            }
        )

    raw_router_pair = []
    for tool in defs_doc["router_tools"]:
        schema = copy.deepcopy(tool["inputSchema"])
        schema.pop("additionalProperties", None)
        raw_router_pair.append(
            {
                "name": tool["name"],
                "description": tool["description"],
                "input_schema": schema,
            }
        )

    raw_resolutions = copy.deepcopy(sweep_doc)
    for row in raw_resolutions["list_advisory_evidence"]:
        row["query"].pop("detail", None)

    return {
        "source_constants": defs_doc["source"]["bounds"],
        "registry": raw_registry,
        "router_pair": raw_router_pair,
        "examples": defs_doc["examples"],
        "core_router_names": defs_doc["core_router_names"],
        "production_hidden": defs_doc["production_hidden"],
        "router_catalog": defs_doc["router_catalog"],
        "resolutions": raw_resolutions,
    }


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

    def test_render_cli_reproduces_12319_parity_from_pre_12319_seed_facts(self):
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        facts = _downgrade_to_pre_12319_seed_facts(defs_doc, sweep_doc)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            shutil.copy2(tools_src, contract_dir / "tools.json")

            facts_path = tmp_path / "pre-12319-facts.json"
            facts_path.write_text(json.dumps(facts), encoding="utf-8")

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
            subprocess.run(cmd, check=True, capture_output=True, text=True)

            rendered_tools = (tmp_path / "contracts/tool-registry/v1/tools.json").read_bytes()
            rendered_defs = (tmp_path / "contracts/tool-registry/v1/tool_definitions.json").read_bytes()
            rendered_sweep = (tmp_path / "internal/dispatch/testdata/sweep_resolutions.json").read_bytes()

            self.assertEqual(rendered_tools, tools_src.read_bytes(), "tools.json drifted from committed copy")
            self.assertEqual(rendered_defs, defs_src.read_bytes(), "tool_definitions.json drifted from committed copy")
            self.assertEqual(rendered_sweep, sweep_src.read_bytes(), "sweep_resolutions.json drifted from committed copy")

            parsed_defs = json.loads(rendered_defs)
            by_name = {tool["name"]: tool for tool in parsed_defs["registry_tools"]}

            advisory = by_name["list_advisory_evidence"]
            self.assertIn("detail", advisory["inputSchema"]["properties"])
            self.assertEqual(advisory["inputSchema"]["properties"]["detail"]["enum"], ["summary", "handles", "full"])
            self.assertEqual(advisory["inputSchema"]["properties"]["limit"]["default"], 10)
            self.assertIn("detail=summary", advisory["description"])
            self.assertIn("Provide at least one of cve_id", advisory["description"])

            search = by_name["search_file_content"]
            self.assertEqual(search["inputSchema"]["properties"]["group_by"]["enum"], ["repo_id"])
            self.assertEqual(search["inputSchema"]["properties"]["order"]["enum"], ["ordered", "unordered"])
            self.assertEqual(search["inputSchema"]["properties"]["order"]["default"], "ordered")
            self.assertIn('group_by="repo_id"', search["description"])

            resolve = by_name["resolve_entity"]
            self.assertIn("cloud_resource", resolve["description"])
            self.assertIn("find_infra_resources", resolve["description"])
            self.assertIn("cloud_resource", resolve["inputSchema"]["properties"]["type"]["description"])

            parsed_sweep = json.loads(rendered_sweep)
            self.assertEqual(parsed_sweep["list_advisory_evidence"][0]["query"]["detail"], "summary")

            # Re-rendering over the already-rendered outputs is byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual((tmp_path / "contracts/tool-registry/v1/tools.json").read_bytes(), rendered_tools)
            self.assertEqual((tmp_path / "contracts/tool-registry/v1/tool_definitions.json").read_bytes(), rendered_defs)
            self.assertEqual((tmp_path / "internal/dispatch/testdata/sweep_resolutions.json").read_bytes(), rendered_sweep)

    def test_apply_parity_12319_overlays_are_idempotent(self):
        defs_doc = json.loads(
            (REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json").read_text(encoding="utf-8")
        )
        sweep_doc = json.loads(
            (REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json").read_text(encoding="utf-8")
        )
        facts = _downgrade_to_pre_12319_seed_facts(defs_doc, sweep_doc)
        definitions = {
            "registry_tools": [
                {
                    "name": tool["name"],
                    "description": tool["description"],
                    "inputSchema": tool["input_schema"],
                }
                for tool in facts["registry"]
            ]
        }
        resolutions = copy.deepcopy(facts["resolutions"])

        first_defs = render.apply_contract_parity_12319(definitions)
        self.assertEqual(len(first_defs), 8)
        self.assertEqual(render.apply_contract_parity_12319(definitions), [])

        first_sweep = render.apply_sweep_parity_12319(resolutions)
        self.assertEqual(len(first_sweep), 1)
        self.assertEqual(render.apply_sweep_parity_12319(resolutions), [])


if __name__ == "__main__":
    unittest.main()
