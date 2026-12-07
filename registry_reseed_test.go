package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestRegistryReseedDNSAndTerraformCatalog pins the Wave 3 reseed
// (eshu-hq/eshu#12224 and eshu-hq/eshu#12225 on top of eshu#12223 commit
// 21101490ed): the contract carries all 179 source tools in registration
// order, updates ownership_map_sha256 for the three new GET routes
// (/api/v0/cloud/dns-records, /api/v0/terraform/modules,
// /api/v0/terraform/providers), preserves the #10477/#10535 pair at 117..118,
// the prior tail at 169..172, and the #12223 cloud/IaC tail at 173..175, and
// appends list_dns_records, list_terraform_providers, and
// list_terraform_modules at 176..178.
func TestRegistryReseedDNSAndTerraformCatalog(t *testing.T) {
	t.Parallel()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "contracts", "tool-registry", "v1", "tools.json"))
	if err != nil {
		t.Fatalf("os.ReadFile(tools.json) failed: %v", err)
	}
	var decoded struct {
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
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(tools.json) failed: %v", err)
	}
	if decoded.Source.Commit != "21101490edc904cc23f932a26ce32d2215a62ccd" {
		t.Errorf("source.commit = %q, want eshu#12223 base commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.CensusCountConstant != 179 {
		t.Errorf("source.census_count_constant = %d, want 179", decoded.Source.CensusCountConstant)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if decoded.Registry.ToolCount != 179 {
		t.Errorf("registry.tool_count = %d, want 179", decoded.Registry.ToolCount)
	}
	if len(decoded.Registry.ToolOrder) != 179 {
		t.Fatalf("len(tool_order) = %d, want 179", len(decoded.Registry.ToolOrder))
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
	if tail := decoded.Registry.ToolOrder[176:]; len(tail) != 3 || tail[0] != "list_dns_records" || tail[1] != "list_terraform_providers" || tail[2] != "list_terraform_modules" {
		t.Errorf("tool_order[176:] = %q, want the #12224/#12225 DNS and Terraform catalog tail", tail)
	}
	if decoded.Source.OwnershipMapSHA256 != "0eecc859d466d4d362c7f2ec9e63f167d21c142165ab0a582ab61359c9dbce99" {
		t.Errorf("ownership_map_sha256 = %q, want the Wave 3 map (#12224/#12225); resync docs/source/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMapSHA256)
	}
}
