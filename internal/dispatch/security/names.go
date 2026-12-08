// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

// Ported from go/internal/mcp/security/{tools.go,routes.go} at eshu-hq/eshu#12396
// (b6c9244e4a0b) and extended for eshu-hq/eshu#12406 (9759df51a618): only the
// tool-name constants and schema-declared filter key lists the route selector
// and schema parity tests need. The served definitions (descriptions and input
// schemas) live in contracts/tool-registry/v1/tool_definitions.json so the JSON
// contract stays the single source of advertised truth.

// ToolName is the read-only MCP tool for pre-materialized toxic exposure combinations.
const ToolName = "list_toxic_exposure_combinations"

// FindingsToolName is the read-only MCP tool for materialized cloud security findings.
const FindingsToolName = "list_security_findings"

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

// FindingsFilterKeys lists the exact query parameter keys declared for
// list_security_findings.
var FindingsFilterKeys = []string{
	"account_id",
	"region",
	"source_service",
	"category",
	"severity",
	"status",
	"resource",
	"limit",
	"offset",
}
