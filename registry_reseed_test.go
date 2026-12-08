package registry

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
// their three GET routes remain in docs/source/CUTOVER_OWNERSHIP.md.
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
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "source", "CUTOVER_OWNERSHIP.md"))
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
// docs/source/CUTOVER_OWNERSHIP.md.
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
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "source", "CUTOVER_OWNERSHIP.md"))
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
// docs/source/CUTOVER_OWNERSHIP.md.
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
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "source", "CUTOVER_OWNERSHIP.md"))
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
// docs/source/CUTOVER_OWNERSHIP.md.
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
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "source", "CUTOVER_OWNERSHIP.md"))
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
// #12224/#12225, and eshu#12223 base commit 21101490ed): the contract carries
// all 184 tools in registration order, updates ownership_map_sha256 for
// GET /api/v0/security/findings, preserves the #10477/#10535 pair at 117..118,
// the prior tail at 169..172, the #12223 cloud/IaC tail at 173..175, the
// #12224/#12225 DNS/Terraform tail at 176..178, trace_repo_to_infrastructure
// at 179, list_deployment_config_inventory at 180, and
// list_toxic_exposure_combinations + investigate_host_blast_radius at 181..182,
// and appends list_security_findings at 183.
func TestRegistryReseedCloudSecurityFindings(t *testing.T) {
	t.Parallel()

	decoded, repoRoot := loadToolsContract(t)
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.CensusCountConstant != 184 {
		t.Errorf("source.census_count_constant = %d, want 184", decoded.Source.CensusCountConstant)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if decoded.Registry.ToolCount != 184 {
		t.Errorf("registry.tool_count = %d, want 184", decoded.Registry.ToolCount)
	}
	if len(decoded.Registry.ToolOrder) != 184 {
		t.Fatalf("len(tool_order) = %d, want 184", len(decoded.Registry.ToolOrder))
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
	if decoded.Source.OwnershipMapSHA256 != "5df6a854ef6bd5da6e22a13f001bc4e6a4fe40e4f4769c3dcefe63b26ea89933" {
		t.Errorf("ownership_map_sha256 = %q, want the #12405 map; resync docs/source/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMapSHA256)
	}
	ownershipRaw, err := os.ReadFile(filepath.Join(repoRoot, "docs", "source", "CUTOVER_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("os.ReadFile(CUTOVER_OWNERSHIP.md) failed: %v", err)
	}
	if !strings.Contains(string(ownershipRaw), "/api/v0/security/findings") {
		t.Errorf("CUTOVER_OWNERSHIP.md missing #12405 route /api/v0/security/findings")
	}
}
