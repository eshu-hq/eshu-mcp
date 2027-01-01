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
        self.assertEqual(tools_doc["registry"]["tool_count"], 232)
        self.assertEqual(
            tools_doc["registry"]["tool_order"][-56:],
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
                "list_observability_dashboards",
                "list_observability_rules",
                "list_observability_signals",
                "list_incidents",
                "list_pagerduty_services",
                "list_escalation_policies",
                "get_oncall_schedule",
                "resolve_resource_owners",
                "count_compute_posture",
                "list_compute_posture",
                "get_security_remediation_progress",
                "count_trusted_advisor_checks",
                "list_trusted_advisor_checks",
                "list_trusted_advisor_resources",
                "count_ssm_host_inventory",
                "get_repo_working_context",
                "get_ecosystem_dependency_graph",
                "list_container_images",
                "list_package_dependency_chains",
                "list_dependencies",
                "list_repository_manifest_dependencies",
                "list_advisories",
                "get_vulnerability_detail",
                "list_sbom_components",
                "list_code_scanning_alerts",
                "list_secret_scanning_alerts",
                "list_ci_cd_runs",
                "list_ci_cd_deployments",
                "list_vault_inventory",
                "list_work_items",
                "get_work_item_detail",
                "search_documentation",
                "get_security_findings_coverage",
                "get_security_cloudtrail_activity",
                "list_cloud_resource_types",
                "list_cloud_resource_relationships",
                "list_security_group_rules",
                "detect_changes",
                "get_repo_map",
                "list_rule_packs",
                "describe_rule_pack",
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

    def test_check_titles_negative_controls(self):
        mod = load_check_parity()
        defs_doc = json.loads((REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json").read_text(encoding="utf-8"))

        ok_failures = []
        mod.check_titles(defs_doc, "valid", ok_failures)
        self.assertEqual(ok_failures, [])

        missing_reg = copy.deepcopy(defs_doc)
        missing_reg["registry_tools"][0].pop("title", None)
        missing_reg_failures = []
        mod.check_titles(missing_reg, "missing-reg", missing_reg_failures)
        self.assertTrue(missing_reg_failures)

        blank_router = copy.deepcopy(defs_doc)
        blank_router["router_tools"][0]["title"] = "   "
        blank_router_failures = []
        mod.check_titles(blank_router, "blank-router", blank_router_failures)
        self.assertTrue(blank_router_failures)

    def test_check_fields_negative_controls(self):
        mod = load_check_parity()
        defs_doc = json.loads((REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json").read_text(encoding="utf-8"))

        ok_failures = []
        mod.check_fields(defs_doc, "valid", ok_failures)
        self.assertEqual(ok_failures, [])

        missing_fields = copy.deepcopy(defs_doc)
        missing_fields["registry_tools"][0]["inputSchema"]["properties"].pop("fields", None)
        missing_failures = []
        mod.check_fields(missing_fields, "missing-fields", missing_failures)
        self.assertTrue(missing_failures)

    def test_check_router_surface_negative_controls(self):
        mod = load_check_parity()
        tools_doc = json.loads((REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tools.json").read_text(encoding="utf-8"))
        defs_doc = json.loads((REPO_ROOT / "contracts" / "tool-registry" / "v1" / "tool_definitions.json").read_text(encoding="utf-8"))
        router_consts = mod.load_router_tools_constants(REPO_ROOT / "internal" / "router" / "tools.go")

        ok_failures = []
        mod.check_router_surface(tools_doc, defs_doc, router_consts, "valid", ok_failures)
        self.assertEqual(ok_failures, [])

        missing_batch = copy.deepcopy(tools_doc)
        missing_batch["router_surface"].pop("batch_call_tools", None)
        missing_batch_failures = []
        mod.check_router_surface(missing_batch, defs_doc, router_consts, "missing-batch", missing_batch_failures)
        self.assertTrue(missing_batch_failures)

        drifted_limit = copy.deepcopy(tools_doc)
        drifted_limit["router_surface"]["max_batch_calls"] = 99
        drifted_limit_failures = []
        mod.check_router_surface(drifted_limit, defs_doc, router_consts, "drifted-limit", drifted_limit_failures)
        self.assertTrue(drifted_limit_failures)

        stale_note = copy.deepcopy(tools_doc)
        stale_note["router_surface"]["note"] = "pinned by TestToolRegistryCensusRouterSurface."
        stale_note_failures = []
        mod.check_router_surface(stale_note, defs_doc, router_consts, "stale-note", stale_note_failures)
        self.assertTrue(stale_note_failures)


if __name__ == "__main__":
    unittest.main()
