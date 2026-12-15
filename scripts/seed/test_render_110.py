#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""render.py tests for the eshu-mcp#110 overlay.

Covers batch_call_tools registration, DevSecOps core_router_names defaults,
and acronym-aware human-readable tool titles across all registry and router
tools. Imported by test_render.py so the contract-parity workflow executes
these cases; this module also runs alone.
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
import parity_overlays_110 as overlay  # noqa: E402
from test_render_135 import strip_135_overlay  # noqa: E402

REPO_ROOT = Path(__file__).resolve().parents[2]


def strip_110_overlay(defs_doc):
    """Return a copy of defs_doc with the #110 overlay stripped."""
    defs = strip_135_overlay(defs_doc)
    defs["router_tools"] = [
        tool
        for tool in defs.get("router_tools", [])
        if tool.get("name") != overlay.BATCH_CALL_TOOL_NAME
    ]
    for section in ("registry_tools", "router_tools"):
        for tool in defs.get(section, []):
            if isinstance(tool, dict):
                tool.pop("title", None)
    if defs.get("core_router_names") == overlay.CORE_ROUTER_NAMES_110:
        defs["core_router_names"] = list(overlay.PRE_110_CORE_ROUTER_NAMES)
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


class Render110Test(unittest.TestCase):
    """#110 overlay: byte-identical reproduction, idempotency, acronyms, and passthrough."""

    def test_render_cli_reproduces_110_parity_from_pre_110_seed_facts(self):
        """render.py reproduces committed tool_definitions.json from pre-#110 facts."""
        tools_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json"
        defs_src = REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json"
        sweep_src = REPO_ROOT / "internal" / "dispatch" / "testdata" / "sweep_resolutions.json"
        tools_doc = json.loads(tools_src.read_text(encoding="utf-8"))
        defs_doc = json.loads(defs_src.read_text(encoding="utf-8"))
        sweep_doc = json.loads(sweep_src.read_text(encoding="utf-8"))

        pre_defs = strip_110_overlay(defs_doc)
        self.assertEqual([t["name"] for t in pre_defs["router_tools"]], ["find_tool", "call_tool"])
        self.assertEqual(pre_defs["core_router_names"], overlay.PRE_110_CORE_ROUTER_NAMES)

        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            contract_dir = tmp_path / "contracts" / "tool-registry" / "v1"
            dispatch_dir = tmp_path / "internal" / "dispatch" / "testdata"
            contract_dir.mkdir(parents=True)
            dispatch_dir.mkdir(parents=True)
            (contract_dir / "tools.json").write_text(
                tools_src.read_text(encoding="utf-8"), encoding="utf-8"
            )
            facts_path = tmp_path / "pre-110-seed-facts.json"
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
            self.assertIn("contract parity (#110) applications: 227", run.stdout)
            self.assertEqual(
                (contract_dir / "tool_definitions.json").read_bytes(),
                defs_src.read_bytes(),
                "tool_definitions.json drifted from committed copy",
            )
            self.assertEqual(
                (contract_dir / "tools.json").read_bytes(),
                tools_src.read_bytes(),
                "tools.json drifted from committed copy",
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

    def test_apply_parity_110_idempotent_and_future_passthrough(self):
        """Overlay applies once, enforces closed-world batch_call_tools, and preserves upstream titles."""
        defs = {
            "registry_tools": [
                {"name": "correlate_cve_end_to_end", "description": "cve", "inputSchema": {"type": "object"}},
                {"name": "list_ci_cd_run_correlations", "description": "cicd", "inputSchema": {"type": "object"}},
                {"name": "find_dead_iac", "description": "iac", "inputSchema": {"type": "object"}},
                {"name": "get_devsecops_posture", "description": "posture", "inputSchema": {"type": "object"}},
            ],
            "router_tools": [
                {"name": "find_tool", "description": "find", "inputSchema": {"type": "object", "additionalProperties": False}},
                {"name": "call_tool", "description": "call", "inputSchema": {"type": "object", "additionalProperties": False}},
            ],
            "core_router_names": list(overlay.PRE_110_CORE_ROUTER_NAMES),
        }

        first = render.apply_contract_parity_110(defs)
        self.assertEqual(len(first), 8)
        self.assertEqual(render.apply_contract_parity_110(defs), [])

        by_reg = {t["name"]: t for t in defs["registry_tools"]}
        self.assertEqual(by_reg["correlate_cve_end_to_end"]["title"], "Correlate CVE End-to-End")
        self.assertEqual(by_reg["list_ci_cd_run_correlations"]["title"], "List CI/CD Run Correlations")
        self.assertEqual(by_reg["find_dead_iac"]["title"], "Find Dead IaC")
        self.assertEqual(by_reg["get_devsecops_posture"]["title"], "Get DevSecOps Posture")

        by_router = {t["name"]: t for t in defs["router_tools"]}
        self.assertEqual([t["name"] for t in defs["router_tools"]], ["find_tool", "call_tool", "batch_call_tools"])
        self.assertEqual(by_router["find_tool"]["title"], "Find Tool")
        self.assertEqual(by_router["call_tool"]["title"], "Call Tool")
        self.assertEqual(by_router["batch_call_tools"]["title"], "Batch Call Tools")

        batch_schema = by_router["batch_call_tools"]["inputSchema"]
        self.assertIs(batch_schema["additionalProperties"], False)
        self.assertNotIn("anyOf", batch_schema)
        self.assertNotIn("oneOf", batch_schema)
        self.assertEqual(batch_schema["required"], ["calls"])
        calls_schema = batch_schema["properties"]["calls"]
        self.assertEqual(calls_schema["minItems"], 1)
        self.assertEqual(calls_schema["maxItems"], 5)
        self.assertIs(calls_schema["items"]["additionalProperties"], False)
        self.assertEqual(calls_schema["items"]["required"], ["name"])
        self.assertEqual(defs["core_router_names"], overlay.CORE_ROUTER_NAMES_110)

        # Future upstream custom titles, core_router_names, and batch_call_tools pass through untouched.
        future_defs = {
            "registry_tools": [
                {"name": "find_code", "title": "Custom Upstream Code Finder", "description": "d", "inputSchema": {"type": "object"}},
            ],
            "router_tools": [
                {"name": "find_tool", "title": "Upstream Find", "description": "d", "inputSchema": {"type": "object"}},
                {"name": "call_tool", "title": "Upstream Call", "description": "d", "inputSchema": {"type": "object"}},
                {"name": "batch_call_tools", "title": "Upstream Batch", "description": "d", "inputSchema": {"type": "object"}},
            ],
            "core_router_names": ["find_code", "custom_future_tool"],
        }
        snapshot = copy.deepcopy(future_defs)
        self.assertEqual(render.apply_contract_parity_110(future_defs), [])
        self.assertEqual(future_defs, snapshot)

    def test_humanize_tool_title_acronyms(self):
        cases = {
            "find_tool": "Find Tool",
            "call_tool": "Call Tool",
            "batch_call_tools": "Batch Call Tools",
            "list_aws_runtime_drift_findings": "List AWS Runtime Drift Findings",
            "list_dns_records": "List DNS Records",
            "list_secrets_iam_secret_access_paths": "List Secrets IAM Secret Access Paths",
            "list_sbom_attestation_attachments": "List SBOM Attestation Attachments",
            "list_ssm_host_inventory": "List SSM Host Inventory",
            "search_php_configuration": "Search PHP Configuration",
            "list_service_api_endpoints": "List Service API Endpoints",
            "dispatch_cfg_summary": "Dispatch CFG Summary",
            "dispatch_pdg_summary": "Dispatch PDG Summary",
            "get_devsecops_posture": "Get DevSecOps Posture",
            "correlate_cve_end_to_end": "Correlate CVE End-to-End",
            "list_gcp_kev_oci_ecr_k8s_mcp": "List GCP KEV OCI ECR K8s MCP",
        }
        for name, want in cases.items():
            self.assertEqual(overlay.humanize_tool_title(name), want, name)


if __name__ == "__main__":
    unittest.main()
