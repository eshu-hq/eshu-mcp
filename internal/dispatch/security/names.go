// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

// Ported from go/internal/mcp/security/{tools.go,routes.go} at eshu-hq/eshu#12396
// (b6c9244e4a0b): only the tool-name constant and schema-declared filter key
// list the route selector and schema parity tests need. The served definition
// (description and input schema) lives in
// contracts/tool-registry/v1/tool_definitions.json so the JSON contract stays
// the single source of advertised truth.

// ToolName is the read-only MCP tool owned by this subpackage.
const ToolName = "list_toxic_exposure_combinations"

// FilterKeys lists the exact query parameter keys declared for
// list_toxic_exposure_combinations.
var FilterKeys = []string{
	"account",
	"environment",
	"min_factors",
	"severity",
	"limit",
	"offset",
}
