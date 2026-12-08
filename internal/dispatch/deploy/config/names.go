// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package deployconfigtools

// Ported from go/internal/mcp/deploy/config/tools.go at eshu-hq/eshu#12308
// (961e790315): only the tool-name constant and schema-declared filter key
// list the route selector and schema parity tests need. The served definition
// (description and input schema) lives in
// contracts/tool-registry/v1/tool_definitions.json so the JSON contract stays
// the single source of advertised truth.

// ToolName is the read-only MCP tool owned by this subpackage.
const ToolName = "list_deployment_config_inventory"

// FilterKeys lists the exact JSON body keys declared for
// list_deployment_config_inventory.
var FilterKeys = []string{
	"repo_id",
	"service_id",
	"service_name",
	"config_kind",
	"provider",
	"jndi_name",
	"host",
	"limit",
	"cursor",
}
