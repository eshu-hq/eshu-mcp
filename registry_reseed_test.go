package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestRegistryReseedClosedWorldSchemas pins the consolidated eshu-hq/eshu-mcp
// #76, #78, #79, and #80 reseed from eshu commit f4b9d8b903 (eshu#12242 +
// d93a18781c): the contract carries all 173 source tools in registration order
// from TestZZEmitSeedFacts at that commit, updates ownership_map to
// go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md, and keeps the #10477/#10535 pair
// at positions 117-118 and the pre-appendix census tail at 169..172.
func TestRegistryReseedClosedWorldSchemas(t *testing.T) {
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
	if decoded.Source.Commit != "f4b9d8b903a6cfa0e4d3a3da1b8c766cc35c5305" {
		t.Errorf("source.commit = %q, want the merged #76/#78/#79/#80 eshu content f4b9d8b903", decoded.Source.Commit)
	}
	if decoded.Source.CensusCountConstant != 173 {
		t.Errorf("source.census_count_constant = %d, want 173", decoded.Source.CensusCountConstant)
	}
	if decoded.Source.OwnershipMap != "go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md" {
		t.Errorf("source.ownership_map = %q, want go/cmd/eshu-local-api/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMap)
	}
	if decoded.Registry.ToolCount != 173 {
		t.Errorf("registry.tool_count = %d, want 173", decoded.Registry.ToolCount)
	}
	if len(decoded.Registry.ToolOrder) != 173 {
		t.Fatalf("len(tool_order) = %d, want 173", len(decoded.Registry.ToolOrder))
	}
	if pair := decoded.Registry.ToolOrder[117:119]; len(pair) != 2 || pair[0] != "list_service_api_endpoints" || pair[1] != "list_service_downstream_consumers" {
		t.Errorf("tool_order[117:119] = %q, want the in-census #10477/#10535 pair", pair)
	}
	if tail := decoded.Registry.ToolOrder[169:]; len(tail) != 4 || tail[0] != "list_runtime_version_declarations" || tail[1] != "search_dockerfile_installs" || tail[2] != "search_php_configuration" || tail[3] != "list_ssm_host_inventory" {
		t.Errorf("tool_order[169:] = %q, want the pre-appendix census tail", tail)
	}
	if decoded.Source.OwnershipMapSHA256 != "db5add882ff86aeb2e23c913eabe71982e33848025bc2d845bf9022b8720b3e1" {
		t.Errorf("ownership_map_sha256 = %q, want the go/cmd/eshu-local-api map at f4b9d8b903; resync docs/source/CUTOVER_OWNERSHIP.md", decoded.Source.OwnershipMapSHA256)
	}
}
