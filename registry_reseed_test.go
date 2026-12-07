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
// commit 21101490ed): the contract carries all 180 source tools in
// registration order, updates ownership_map_sha256 for the new GET route
// (/api/v0/repositories/{repo_id}/deployed-infrastructure), preserves the
// #10477/#10535 pair at 117..118, the prior tail at 169..172, the #12223
// cloud/IaC tail at 173..175, and the #12224/#12225 DNS/Terraform tail at
// 176..178, and appends trace_repo_to_infrastructure at index 179.
func TestRegistryReseedDeployedInfrastructure(t *testing.T) {
	t.Parallel()

	decoded, _ := loadToolsContract(t)
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.CensusCountConstant != 180 {
		t.Errorf("source.census_count_constant = %d, want 180", decoded.Source.CensusCountConstant)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if decoded.Registry.ToolCount != 180 {
		t.Errorf("registry.tool_count = %d, want 180", decoded.Registry.ToolCount)
	}
	if len(decoded.Registry.ToolOrder) != 180 {
		t.Fatalf("len(tool_order) = %d, want 180", len(decoded.Registry.ToolOrder))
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
	if tail := decoded.Registry.ToolOrder[179:]; len(tail) != 1 || tail[0] != "trace_repo_to_infrastructure" {
		t.Errorf("tool_order[179:] = %q, want the #12222 deployed-infrastructure trace tool", tail)
	}
	if decoded.Source.OwnershipMapSHA256 != "fe3c66c9182ab34351b3e1a0ecd8a5b015f54ad7b90d73102e9072649f92f881" {
		t.Errorf("ownership_map_sha256 = %q, want the Wave 4 map (#12222); resync docs/source/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMapSHA256)
	}
}
