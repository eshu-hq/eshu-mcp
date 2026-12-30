// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package localstdio implements a newline-delimited JSON-RPC 2.0 stdio MCP
// server for local SQLite code-graph queries.
//
// Stdout carries JSON-RPC 2.0 frames exclusively; all structured slog output
// is routed strictly to stderr. Default ergonomics favor coding-agent token
// budgets: core_router tool surface (9 advertised tools; get_index_status
// discoverable via find_tool and callable directly or via call_tool),
// structured result shape, compact summaries, and a hard 64 KiB response byte
// budget with deterministic whole-row trimming (which records `next_offset` in
// `truth.reason`, uses the full result-set `total` on `truth.omissions` when
// larger than the page, clears `data.analysis.exactness_certified`, and
// rewrites any exact-only `truth.reason` whenever trimming occurs so `partial`
// never pairs with certified exactness) and mcp_response_over_budget
// fail-closed errors.
package localstdio
