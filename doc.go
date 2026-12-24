// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package eshumcp, the root package of module github.com/eshu-hq/eshu-mcp,
// exposes the versioned MCP tool-contract surface this
// binary serves. Names and order come from the pinned contract file, so any
// drift between the served registry and the contract fails the build. The
// package name follows the Go convention for a hyphenated module path
// (eshu-mcp becomes eshumcp); importers conventionally alias it as registry.
package eshumcp
