// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package localmcp exposes a pure-Go stdio MCP facade over the local SQLite
// code-graph query stack so sibling binaries such as eshu-local can serve the
// canonical local MCP surface in-process without spawning an eshu-mcp
// subprocess.
//
// Stdout carries newline-delimited JSON-RPC 2.0 frames exclusively; all
// structured slog output is routed to stderr (or the caller-supplied Logger).
// Callers may supply an in-process RefreshIndex callback on Config so
// auto-indexing closes the read-only SQLite handle, refreshes the index in
// process, and reopens the database before executing the tool call.
package localmcp
