package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestRegistryReseedCloudAndIaCResources pins the eshu-hq/eshu#12223 reseed
// from eshu commit 21101490ed: the contract carries all 176 source tools in
// registration order from TestZZEmitSeedFacts at that commit, updates
// ownership_map_sha256 for the new GET /api/v0/cloud/resources/summary route,
// preserves the #10477/#10535 pair at positions 117-118 and the prior tail at
// 169..172, and appends list_cloud_resources, count_cloud_resources, and
// list_iac_resources at 173..175.
func TestRegistryReseedCloudAndIaCResources(t *testing.T) {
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
		t.Errorf("source.commit = %q, want eshu#12223 commit 21101490ed", decoded.Source.Commit)
	}
	if decoded.Source.CensusCountConstant != 176 {
		t.Errorf("source.census_count_constant = %d, want 176", decoded.Source.CensusCountConstant)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if decoded.Registry.ToolCount != 176 {
		t.Errorf("registry.tool_count = %d, want 176", decoded.Registry.ToolCount)
	}
	if len(decoded.Registry.ToolOrder) != 176 {
		t.Fatalf("len(tool_order) = %d, want 176", len(decoded.Registry.ToolOrder))
	}
	if pair := decoded.Registry.ToolOrder[117:119]; len(pair) != 2 || pair[0] != "list_service_api_endpoints" || pair[1] != "list_service_downstream_consumers" {
		t.Errorf("tool_order[117:119] = %q, want the in-census #10477/#10535 pair", pair)
	}
	if priorTail := decoded.Registry.ToolOrder[169:173]; len(priorTail) != 4 || priorTail[0] != "list_runtime_version_declarations" || priorTail[1] != "search_dockerfile_installs" || priorTail[2] != "search_php_configuration" || priorTail[3] != "list_ssm_host_inventory" {
		t.Errorf("tool_order[169:173] = %q, want the prior census tail", priorTail)
	}
	if tail := decoded.Registry.ToolOrder[173:]; len(tail) != 3 || tail[0] != "list_cloud_resources" || tail[1] != "count_cloud_resources" || tail[2] != "list_iac_resources" {
		t.Errorf("tool_order[173:] = %q, want the #12223 cloud/IaC resource tail", tail)
	}
	if decoded.Source.OwnershipMapSHA256 != "665648e782190674e29ad4c7112fec99f6c56b9c6cdd4951fe5b880a37a3f968" {
		t.Errorf("ownership_map_sha256 = %q, want the go/cmd/eshu-local-api map at 21101490ed; resync docs/source/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMapSHA256)
	}
}
