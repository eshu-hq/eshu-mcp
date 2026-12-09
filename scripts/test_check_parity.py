#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Unit tests for scripts/check-parity.py."""

import copy
import importlib.util
import json
from pathlib import Path
import unittest

SCRIPTS_DIR = Path(__file__).resolve().parent
REPO_ROOT = SCRIPTS_DIR.parent


def load_check_parity():
    spec = importlib.util.spec_from_file_location("check_parity", SCRIPTS_DIR / "check-parity.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class CheckParityTest(unittest.TestCase):
    def test_main_passes_on_repo(self):
        mod = load_check_parity()
        self.assertEqual(mod.main(), 0)
        tools_doc = json.loads((REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json").read_text(encoding="utf-8"))
        self.assertEqual(tools_doc["registry"]["tool_count"], 191)
        self.assertEqual(
            tools_doc["registry"]["tool_order"][-15:],
            [
                "list_dns_records",
                "list_terraform_providers",
                "list_terraform_modules",
                "trace_repo_to_infrastructure",
                "list_deployment_config_inventory",
                "list_toxic_exposure_combinations",
                "investigate_host_blast_radius",
                "list_security_findings",
                "list_kubernetes_resources",
                "count_kubernetes_resources",
                "get_kubernetes_topology",
                "count_security_findings",
                "correlate_cve_end_to_end",
                "get_devsecops_posture",
                "rank_remediation_actions",
            ],
        )

    def test_check_catalog_negative_controls(self):
        mod = load_check_parity()
        tools_doc = json.loads((REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json").read_text(encoding="utf-8"))
        defs_doc = json.loads((REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json").read_text(encoding="utf-8"))
        order = tools_doc["registry"]["tool_order"]

        ok_failures = []
        mod.check_catalog(defs_doc, order, "valid", ok_failures)
        self.assertEqual(ok_failures, [])

        missing = copy.deepcopy(defs_doc)
        missing["router_catalog"].pop(order[0])
        missing_failures = []
        mod.check_catalog(missing, order, "missing", missing_failures)
        self.assertTrue(missing_failures)

        bad_cost = copy.deepcopy(defs_doc)
        bad_cost["router_catalog"][order[0]]["cost"] = "invalid"
        bad_cost_failures = []
        mod.check_catalog(bad_cost, order, "bad-cost", bad_cost_failures)
        self.assertTrue(bad_cost_failures)


if __name__ == "__main__":
    unittest.main()
