#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu#12631 security-findings coverage omissions overlay.

Kept out of test_render.py (file-size budget). test_render.py imports
Render12631Test so the contract-parity workflow executes these cases; this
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
import parity_overlays_12631 as overlay  # noqa: E402
from test_render_135 import strip_135_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_12631_overlay(defs_doc):
    """Return a copy of defs_doc with the #12631 description overlay removed."""
    defs = strip_135_overlay(defs_doc)
    for tool in defs.get("registry_tools", []):
        name = tool.get("name")
        if name == overlay.LIST_SECURITY_FINDINGS_TOOL:
            tool["description"] = overlay.PRE_12631_LIST_DESC
        elif name == overlay.COUNT_SECURITY_FINDINGS_TOOL:
            tool["description"] = overlay.PRE_12631_COUNT_DESC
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


class Render12631Test(unittest.TestCase):
    """#12631 overlay: byte-identical reproduction, idempotency, and passthrough."""

    def test_render_cli_reproduces_12631_parity_from_pre_12631_seed_facts(self):
        """render.py reproduces committed contracts from pre-#12631 facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        self.assertEqual(tools_doc["registry"]["tool_count"], 223)
        pre_defs = strip_12631_overlay(defs_doc)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                tools_src.read_text(encoding="utf-8"), encoding="utf-8"
            )
            facts_path = tmp_path / "pre-12631-seed-facts.json"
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
            self.assertIn("contract parity (#12631) applications: 2", run.stdout)
            self.assertEqual(
                (contract_dir / "tools.json").read_bytes(),
                tools_src.read_bytes(),
                "tools.json drifted from committed copy",
            )
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_bytes(),
                defs_src.read_bytes(),
                "tool_definitions.json drifted from committed copy",
            )
            self.assertEqual(
                (dispatch_dir / "sweep_resolutions.json").read_bytes(),
                sweep_src.read_bytes(),
                "sweep_resolutions.json drifted from committed copy",
            )

            # Re-running over already-rendered facts stays byte-identical.
            subprocess.run(cmd, check=True, capture_output=True, text=True)
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_bytes(),
                defs_src.read_bytes(),
            )

    def test_overlay_is_idempotent_and_passes_future_facts_through(self):
        """The #12631 overlay applies once and leaves future upstream wording untouched."""
        defs = {
            "registry_tools": [
                {
                    "name": overlay.LIST_SECURITY_FINDINGS_TOOL,
                    "description": overlay.PRE_12631_LIST_DESC,
                    "inputSchema": {"type": "object", "properties": {}},
                },
                {
                    "name": overlay.COUNT_SECURITY_FINDINGS_TOOL,
                    "description": overlay.PRE_12631_COUNT_DESC,
                    "inputSchema": {"type": "object", "properties": {}},
                },
            ],
        }
        first = render.apply_contract_parity_12631(defs)
        self.assertEqual(len(first), 2)
        by_name = {tool["name"]: tool for tool in defs["registry_tools"]}
        self.assertEqual(by_name[overlay.LIST_SECURITY_FINDINGS_TOOL]["description"], overlay.POST_12631_LIST_DESC)
        self.assertEqual(by_name[overlay.COUNT_SECURITY_FINDINGS_TOOL]["description"], overlay.POST_12631_COUNT_DESC)
        self.assertEqual(render.apply_contract_parity_12631(defs), [])

        future = {
            "registry_tools": [
                {
                    "name": overlay.LIST_SECURITY_FINDINGS_TOOL,
                    "description": "Future upstream list_security_findings description.",
                    "inputSchema": {"type": "object", "properties": {}},
                },
                {
                    "name": overlay.COUNT_SECURITY_FINDINGS_TOOL,
                    "description": "Future upstream count_security_findings description.",
                    "inputSchema": {"type": "object", "properties": {}},
                },
            ],
        }
        snapshot = copy.deepcopy(future)
        self.assertEqual(render.apply_contract_parity_12631(future), [])
        self.assertEqual(future, snapshot)

    def test_rendered_descriptions_pin_warning_backed_scope_and_caveats(self):
        """Committed #12631 descriptions accurately bound service scope and caveats."""
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        by_name = {tool["name"]: tool["description"] for tool in defs_doc["registry_tools"]}

        required_phrases = (
            "warning-backed active-generation AWS aws_warning coverage inspection",
            "GuardDuty, Security Hub, and Inspector v2 only (not AWS Config)",
            "ClaimBudgetExhausted with empty effect or Load",
            "whole-service service_skipped",
            "*-account-status-unavailable",
            "pagination-cap-truncated or pagination-token-cycle, emission-stream-gated for Inspector v2",
            "scopes without an active generation or without matching aws_warning facts emit no coverage omission",
            "Inspector v2 DISABLED accounts and zero-detector GuardDuty regions emit no warning and are not reported as coverage.not_subscribed",
            "ListFindingAggregations",
            "with Security Hub cross-region aggregation enabled, warnings are recorded on the aggregator region scope, so filtering only by a linked region does not surface them",
        )
        for name in (overlay.LIST_SECURITY_FINDINGS_TOOL, overlay.COUNT_SECURITY_FINDINGS_TOOL):
            desc = by_name[name]
            self.assertNotIn("never read as fresh complete truth", desc)
            for phrase in required_phrases:
                self.assertIn(phrase, desc, f"{name} description missing {phrase!r}")


if __name__ == "__main__":
    unittest.main()
