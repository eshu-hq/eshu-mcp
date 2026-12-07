// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package terraformtools

// Ported from go/internal/mcp/terraform/tools.go at eshu-hq/eshu#12225
// (5ce5003548): only the tool-name constants and forwarded filter key lists
// the route selector needs. The served definitions (descriptions and input
// schemas) live in contracts/tool-registry/v1/tool_definitions.json so the
// JSON contract stays the single source of advertised truth.

const (
	// ProvidersToolName is the MCP tool name for GET /api/v0/terraform/providers.
	ProvidersToolName = "list_terraform_providers"
	// ModulesToolName is the MCP tool name for GET /api/v0/terraform/modules.
	ModulesToolName = "list_terraform_modules"
)

// ProviderFilterKeys lists the exact query parameter keys forwarded by
// list_terraform_providers.
var ProviderFilterKeys = []string{
	"provider_source",
	"repo_id",
	"source_kind",
	"version_below",
	"major_below",
	"group_by",
	"limit",
	"cursor",
}

// ModuleFilterKeys lists the exact query parameter keys forwarded by
// list_terraform_modules.
var ModuleFilterKeys = []string{
	"source",
	"source_kind",
	"version_below",
	"repo_id",
	"group_by",
	"limit",
	"cursor",
}
