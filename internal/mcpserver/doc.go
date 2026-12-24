// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package mcpserver implements the MCP HTTP+SSE (2024-11-05) and Streamable
// HTTP (2025-06-18) transports serving the Eshu tool, resource, and prompt
// registry.
//
// GET /sse sessions are bounded per principal (sse_limit.go): a principal at
// its cap gets a 429 with Retry-After, and /healthz reports the aggregate.
// POST /mcp sessions are principal-bound with idle TTL and LRU capacity bounds
// (streamable_http.go), validate MCP-Protocol-Version, project outputSchema for
// 2025-06-18 sessions, and emit notifications/progress on slow tool calls.
package mcpserver
