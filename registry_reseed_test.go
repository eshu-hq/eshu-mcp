// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type toolsContractSnapshot struct {
	Source struct {
		Commit              string `json:"commit"`
		CensusCountConstant int    `json:"census_count_constant"`
		OwnershipMap        string `json:"ownership_map"`
		OwnershipMapSHA256  string `json:"ownership_map_sha256"`
	} `json:"source"`
	Registry struct {
		ToolCount int      `json:"tool_count"`
		ToolOrder []string `json:"tool_order"`
	} `json:"registry"`
}

func loadToolsContract(t *testing.T) (toolsContractSnapshot, string) {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed")
	}
	repoRoot := filepath.Dir(thisFile)
	raw, err := os.ReadFile(filepath.Join(repoRoot, "contracts", "tool-registry", "v1", "tools.json"))
	if err != nil {
		t.Fatalf("os.ReadFile(tools.json) failed: %v", err)
	}
	var decoded toolsContractSnapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(tools.json) failed: %v", err)
	}
	return decoded, repoRoot
}

// TestRegistryReseedDNSAndTerraformCatalog pins the Wave 3 reseed invariants
// (eshu-hq/eshu#12224 and eshu-hq/eshu#12225 on top of eshu#12223 commit
// 21101490ed): list_dns_records, list_terraform_providers, and
// list_terraform_modules remain pinned at registration positions 176..178 and
// their three GET routes remain in docs/internal/source/CUTOVER_OWNERSHIP.md.
func TestRegistryReseedDNSAndTerraformCatalog(t *testing.T) {
	t.Parallel()

	decoded, repoRoot := loadToolsContract(t)
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if len(decoded.Registry.ToolOrder) < 179 {
		t.Fatalf("len(tool_order) = %d, want >= 179", len(decoded.Registry.ToolOrder))
	}
	if wave3Tail := decoded.Registry.ToolOrder[176:179]; len(wave3Tail) != 3 || wave3Tail[0] != "list_dns_records" || wave3Tail[1] != "list_terraform_providers" || wave3Tail[2] != "list_terraform_modules" {
		t.Errorf("tool_order[176:179] = %q, want the #12224/#12225 DNS and Terraform catalog tail", wave3Tail)
	}
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "internal", "source", "CUTOVER_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("os.ReadFile(CUTOVER_OWNERSHIP.md) failed: %v", err)
	}
	ownershipText := string(ownershipRaw)
	for _, route := range []string{
		"/api/v0/cloud/dns-records",
		"/api/v0/terraform/modules",
		"/api/v0/terraform/providers",
	} {
		if !strings.Contains(ownershipText, route) {
			t.Errorf("CUTOVER_OWNERSHIP.md missing Wave 3 route %q", route)
		}
	}
}

// TestRegistryReseedDeployedInfrastructure pins the Wave 4 reseed
// (eshu-hq/eshu#12222 on top of Wave 3 #12224/#12225 and eshu#12223 base
// commit 21101490ed): trace_repo_to_infrastructure remains pinned at
// registration position 179 and its GET route remains in
// docs/internal/source/CUTOVER_OWNERSHIP.md.
func TestRegistryReseedDeployedInfrastructure(t *testing.T) {
	t.Parallel()

	decoded, repoRoot := loadToolsContract(t)
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if len(decoded.Registry.ToolOrder) < 180 {
		t.Fatalf("len(tool_order) = %d, want >= 180", len(decoded.Registry.ToolOrder))
	}
	if decoded.Registry.ToolOrder[179] != "trace_repo_to_infrastructure" {
		t.Errorf("tool_order[179] = %q, want trace_repo_to_infrastructure", decoded.Registry.ToolOrder[179])
	}
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "internal", "source", "CUTOVER_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("os.ReadFile(CUTOVER_OWNERSHIP.md) failed: %v", err)
	}
	if !strings.Contains(string(ownershipRaw), "/api/v0/repositories/{repo_id}/deployed-infrastructure") {
		t.Errorf("CUTOVER_OWNERSHIP.md missing Wave 4 route /api/v0/repositories/{repo_id}/deployed-infrastructure")
	}
}

// TestRegistryReseedDeploymentConfigInventory pins the #12308 reseed
// (eshu-hq/eshu#12308 on top of Wave 4 #12222, Wave 3 #12224/#12225, and
// eshu#12223 base commit 21101490ed): list_deployment_config_inventory remains
// pinned at registration position 180 and its POST route remains in
// docs/internal/source/CUTOVER_OWNERSHIP.md.
func TestRegistryReseedDeploymentConfigInventory(t *testing.T) {
	t.Parallel()

	decoded, repoRoot := loadToolsContract(t)
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if len(decoded.Registry.ToolOrder) < 181 {
		t.Fatalf("len(tool_order) = %d, want >= 181", len(decoded.Registry.ToolOrder))
	}
	if decoded.Registry.ToolOrder[180] != "list_deployment_config_inventory" {
		t.Errorf("tool_order[180] = %q, want list_deployment_config_inventory", decoded.Registry.ToolOrder[180])
	}
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "internal", "source", "CUTOVER_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("os.ReadFile(CUTOVER_OWNERSHIP.md) failed: %v", err)
	}
	if !strings.Contains(string(ownershipRaw), "/api/v0/deployment-config/query") {
		t.Errorf("CUTOVER_OWNERSHIP.md missing #12308 route /api/v0/deployment-config/query")
	}
}

// TestRegistryReseedToxicCombinationsAndHostBlastRadius pins the #12306 reseed
// (eshu-hq/eshu#12306 / #12396 on top of #12308, Wave 4 #12222, Wave 3
// #12224/#12225, and eshu#12223 base commit 21101490ed):
// list_toxic_exposure_combinations and investigate_host_blast_radius remain
// pinned at registration positions 181..182 and their routes remain in
// docs/internal/source/CUTOVER_OWNERSHIP.md.
func TestRegistryReseedToxicCombinationsAndHostBlastRadius(t *testing.T) {
	t.Parallel()

	decoded, repoRoot := loadToolsContract(t)
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if len(decoded.Registry.ToolOrder) < 183 {
		t.Fatalf("len(tool_order) = %d, want >= 183", len(decoded.Registry.ToolOrder))
	}
	if pair := decoded.Registry.ToolOrder[181:183]; len(pair) != 2 || pair[0] != "list_toxic_exposure_combinations" || pair[1] != "investigate_host_blast_radius" {
		t.Errorf("tool_order[181:183] = %q, want [list_toxic_exposure_combinations investigate_host_blast_radius]", pair)
	}
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "internal", "source", "CUTOVER_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("os.ReadFile(CUTOVER_OWNERSHIP.md) failed: %v", err)
	}
	ownershipText := string(ownershipRaw)
	for _, route := range []string{
		"/api/v0/security/toxic-combinations",
		"/api/v0/impact/host-blast-radius",
	} {
		if !strings.Contains(ownershipText, route) {
			t.Errorf("CUTOVER_OWNERSHIP.md missing #12306 route %q", route)
		}
	}
}

// TestRegistryReseedCloudSecurityFindings pins the #12405 reseed
// (eshu-hq/eshu#12406 on top of #12306, #12308, Wave 4 #12222, Wave 3
// #12224/#12225, and eshu#12223 base commit 21101490ed):
// list_security_findings remains pinned at registration position 183 and its
// route remains in docs/internal/source/CUTOVER_OWNERSHIP.md.
func TestRegistryReseedCloudSecurityFindings(t *testing.T) {
	t.Parallel()

	decoded, repoRoot := loadToolsContract(t)
	if len(decoded.Registry.ToolOrder) < 184 {
		t.Fatalf("len(tool_order) = %d, want >= 184", len(decoded.Registry.ToolOrder))
	}
	if decoded.Registry.ToolOrder[183] != "list_security_findings" {
		t.Errorf("tool_order[183] = %q, want list_security_findings", decoded.Registry.ToolOrder[183])
	}
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "internal", "source", "CUTOVER_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("os.ReadFile(CUTOVER_OWNERSHIP.md) failed: %v", err)
	}
	if !strings.Contains(string(ownershipRaw), "/api/v0/security/findings") {
		t.Errorf("CUTOVER_OWNERSHIP.md missing #12405 route /api/v0/security/findings")
	}
}

// TestRegistryReseedKnowledgeVault12264 pins the eshu#12264 Goal 5 Wave 3B MCP
// parity reseed on top of #12259, #12675, #12645, #12458, #12459, #12237,
// #106, #12426, #12405, #12306, #12308, Wave 4 #12222, Wave 3 #12224/#12225,
// and eshu#12223 base commit 21101490ed: the contract carries all 223 tools in
// registration order, preserves all prior tail segments through position 218
// (#12259 list_ci_cd_deployments), appends the four #12264 tools at 219..222
// in upstream ReadOnlyTools order, and pins the ownership map that lists their
// routes.
func TestRegistryReseedKnowledgeVault12264(t *testing.T) {
	t.Parallel()

	decoded, repoRoot := loadToolsContract(t)
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.CensusCountConstant != 232 {
		t.Errorf("source.census_count_constant = %d, want 232", decoded.Source.CensusCountConstant)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if decoded.Registry.ToolCount != 232 {
		t.Errorf("registry.tool_count = %d, want 232", decoded.Registry.ToolCount)
	}
	if len(decoded.Registry.ToolOrder) != 232 {
		t.Fatalf("len(tool_order) = %d, want 232", len(decoded.Registry.ToolOrder))
	}
	if pair := decoded.Registry.ToolOrder[117:119]; len(pair) != 2 || pair[0] != "list_service_api_endpoints" || pair[1] != "list_service_downstream_consumers" {
		t.Errorf("tool_order[117:119] = %q, want the in-census #10477/#10535 pair", pair)
	}
	if priorTail := decoded.Registry.ToolOrder[169:173]; len(priorTail) != 4 || priorTail[0] != "list_runtime_version_declarations" || priorTail[1] != "search_dockerfile_installs" || priorTail[2] != "search_php_configuration" || priorTail[3] != "list_ssm_host_inventory" {
		t.Errorf("tool_order[169:173] = %q, want the prior census tail", priorTail)
	}
	if wave2Tail := decoded.Registry.ToolOrder[173:176]; len(wave2Tail) != 3 || wave2Tail[0] != "list_cloud_resources" || wave2Tail[1] != "count_cloud_resources" || wave2Tail[2] != "list_iac_resources" {
		t.Errorf("tool_order[173:176] = %q, want the #12223 cloud/IaC resource tail", wave2Tail)
	}
	if wave3Tail := decoded.Registry.ToolOrder[176:179]; len(wave3Tail) != 3 || wave3Tail[0] != "list_dns_records" || wave3Tail[1] != "list_terraform_providers" || wave3Tail[2] != "list_terraform_modules" {
		t.Errorf("tool_order[176:179] = %q, want the #12224/#12225 DNS and Terraform catalog tail", wave3Tail)
	}
	if decoded.Registry.ToolOrder[179] != "trace_repo_to_infrastructure" {
		t.Errorf("tool_order[179] = %q, want trace_repo_to_infrastructure", decoded.Registry.ToolOrder[179])
	}
	if decoded.Registry.ToolOrder[180] != "list_deployment_config_inventory" {
		t.Errorf("tool_order[180] = %q, want list_deployment_config_inventory", decoded.Registry.ToolOrder[180])
	}
	if pair := decoded.Registry.ToolOrder[181:183]; len(pair) != 2 || pair[0] != "list_toxic_exposure_combinations" || pair[1] != "investigate_host_blast_radius" {
		t.Errorf("tool_order[181:183] = %q, want [list_toxic_exposure_combinations investigate_host_blast_radius]", pair)
	}
	if decoded.Registry.ToolOrder[183] != "list_security_findings" {
		t.Errorf("tool_order[183] = %q, want list_security_findings", decoded.Registry.ToolOrder[183])
	}
	if k8sTail := decoded.Registry.ToolOrder[184:187]; len(k8sTail) != 3 || k8sTail[0] != "list_kubernetes_resources" || k8sTail[1] != "count_kubernetes_resources" || k8sTail[2] != "get_kubernetes_topology" {
		t.Errorf("tool_order[184:187] = %q, want [list_kubernetes_resources count_kubernetes_resources get_kubernetes_topology]", k8sTail)
	}
	if devsecTail := decoded.Registry.ToolOrder[187:191]; len(devsecTail) != 4 || devsecTail[0] != "count_security_findings" || devsecTail[1] != "correlate_cve_end_to_end" || devsecTail[2] != "get_devsecops_posture" || devsecTail[3] != "rank_remediation_actions" {
		t.Errorf("tool_order[187:191] = %q, want [count_security_findings correlate_cve_end_to_end get_devsecops_posture rank_remediation_actions]", devsecTail)
	}
	want12237 := []string{
		"list_observability_dashboards",
		"list_observability_rules",
		"list_observability_signals",
		"list_incidents",
		"list_pagerduty_services",
		"list_escalation_policies",
		"get_oncall_schedule",
	}
	if obsTail := decoded.Registry.ToolOrder[191:198]; len(obsTail) != len(want12237) {
		t.Fatalf("tool_order[191:198] len = %d, want %d (%v)", len(obsTail), len(want12237), want12237)
	} else {
		for i, w := range want12237 {
			if obsTail[i] != w {
				t.Errorf("tool_order[%d] = %q, want %q", 191+i, obsTail[i], w)
			}
		}
	}
	if decoded.Registry.ToolOrder[198] != "resolve_resource_owners" {
		t.Errorf("tool_order[198] = %q, want resolve_resource_owners", decoded.Registry.ToolOrder[198])
	}
	want12458 := []string{
		"count_compute_posture",
		"list_compute_posture",
		"get_security_remediation_progress",
		"count_trusted_advisor_checks",
		"list_trusted_advisor_checks",
		"list_trusted_advisor_resources",
		"count_ssm_host_inventory",
	}
	if wave3SecurityTail := decoded.Registry.ToolOrder[199:206]; len(wave3SecurityTail) != len(want12458) {
		t.Fatalf("tool_order[199:206] len = %d, want %d (%v)", len(wave3SecurityTail), len(want12458), want12458)
	} else {
		for i, w := range want12458 {
			if wave3SecurityTail[i] != w {
				t.Errorf("tool_order[%d] = %q, want %q", 199+i, wave3SecurityTail[i], w)
			}
		}
	}
	if decoded.Registry.ToolOrder[206] != "get_repo_working_context" {
		t.Errorf("tool_order[206] = %q, want get_repo_working_context", decoded.Registry.ToolOrder[206])
	}
	if decoded.Registry.ToolOrder[207] != "get_ecosystem_dependency_graph" {
		t.Errorf("tool_order[207] = %q, want get_ecosystem_dependency_graph", decoded.Registry.ToolOrder[207])
	}
	want12259 := []string{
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
	}
	if supplyTail := decoded.Registry.ToolOrder[208:219]; len(supplyTail) != len(want12259) {
		t.Fatalf("tool_order[208:219] len = %d, want %d (%v)", len(supplyTail), len(want12259), want12259)
	} else {
		for i, w := range want12259 {
			if supplyTail[i] != w {
				t.Errorf("tool_order[%d] = %q, want %q", 208+i, supplyTail[i], w)
			}
		}
	}
	want12264 := []string{
		"list_vault_inventory",
		"list_work_items",
		"get_work_item_detail",
		"search_documentation",
	}
	if kvTail := decoded.Registry.ToolOrder[219:223]; len(kvTail) != len(want12264) {
		t.Fatalf("tool_order[219:223] len = %d, want %d (%v)", len(kvTail), len(want12264), want12264)
	} else {
		for i, w := range want12264 {
			if kvTail[i] != w {
				t.Errorf("tool_order[%d] = %q, want %q", 219+i, kvTail[i], w)
			}
		}
	}
	want136 := []string{
		"get_security_findings_coverage",
		"get_security_cloudtrail_activity",
	}
	assertToolOrderSlice(t, decoded.Registry.ToolOrder, 223, want136)
	want144 := []string{
		"list_cloud_resource_types",
		"list_cloud_resource_relationships",
		"list_security_group_rules",
	}
	assertToolOrderSlice(t, decoded.Registry.ToolOrder, 225, want144)
	want914 := []string{
		"detect_changes",
		"get_repo_map",
	}
	assertToolOrderSlice(t, decoded.Registry.ToolOrder, 228, want914)
	want13812 := []string{
		"list_rule_packs",
		"describe_rule_pack",
	}
	if tail := decoded.Registry.ToolOrder[230:]; len(tail) != len(want13812) {
		t.Fatalf("tool_order[230:] len = %d, want %d (%v)", len(tail), len(want13812), want13812)
	}
	assertToolOrderSlice(t, decoded.Registry.ToolOrder, 230, want13812)
	if decoded.Source.OwnershipMapSHA256 != "78194dd44405557de9298c329fecfb1f41249f4f9dbc0128395cd27e8d080807" {
		t.Errorf("ownership_map_sha256 = %q, want the synced CUTOVER_OWNERSHIP.md hash; resync docs/internal/source/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMapSHA256)
	}
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "internal", "source", "CUTOVER_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("os.ReadFile(CUTOVER_OWNERSHIP.md) failed: %v", err)
	}
	for _, route := range []string{
		"`GET /api/v0/kubernetes/resources`",
		"`GET /api/v0/kubernetes/resources/summary`",
		"`GET /api/v0/kubernetes/topology/{object_id}`",
		"`GET /api/v0/security/findings/summary`",
		"`GET /api/v0/security/cve/{cve_id}/correlation`",
		"`GET /api/v0/security/posture`",
		"`GET /api/v0/security/remediation/top-actions`",
		"`GET /api/v0/observability/dashboards`",
		"`GET /api/v0/observability/rules`",
		"`GET /api/v0/observability/signals`",
		"`GET /api/v0/incidents`",
		"`GET /api/v0/incidents/services`",
		"`GET /api/v0/incidents/escalation-policies`",
		"`GET /api/v0/incidents/oncall`",
		"`POST /api/v0/ownership/resolve`",
		"`GET /api/v0/security/compute-posture/summary`",
		"`GET /api/v0/security/compute-posture`",
		"`GET /api/v0/security/remediation/progress`",
		"`GET /api/v0/security/trusted-advisor/checks/summary`",
		"`GET /api/v0/security/trusted-advisor/checks`",
		"`GET /api/v0/security/trusted-advisor/resources`",
		"`GET /api/v0/cloud/ssm-host-inventory/summary`",
		"`GET /api/v0/repositories/{repo_id}/working-context`",
		"`GET /api/v0/images`",
		"`GET /api/v0/package-registry/dependency-chains`",
		"`GET /api/v0/dependencies`",
		"`GET /api/v0/repository/manifest-dependencies`",
		"`GET /api/v0/supply-chain/advisories`",
		"`GET /api/v0/supply-chain/vulnerabilities/{advisory_id}`",
		"`GET /api/v0/supply-chain/sbom-components`",
		"`GET /api/v0/supply-chain/code-scanning/alerts`",
		"`GET /api/v0/supply-chain/secret-scanning/alerts`",
		"`GET /api/v0/ci-cd/runs`",
		"`GET /api/v0/ci-cd/deployments`",
		"`GET /api/v0/vault/inventory`",
		"`GET /api/v0/work-items`",
		"`GET /api/v0/work-items/{work_item_key}`",
		"`GET /api/v0/documentation/search`",
	} {
		if !strings.Contains(string(ownershipRaw), route) {
			t.Errorf("CUTOVER_OWNERSHIP.md missing route %s", route)
		}
	}
}

// assertToolOrderSlice pins want at order[start:start+len(want)].
func assertToolOrderSlice(t *testing.T, order []string, start int, want []string) {
	t.Helper()
	if len(order) < start+len(want) {
		t.Fatalf("tool_order len = %d, want at least %d for %v", len(order), start+len(want), want)
	}
	for i, w := range want {
		if order[start+i] != w {
			t.Errorf("tool_order[%d] = %q, want %q", start+i, order[start+i], w)
		}
	}
}
