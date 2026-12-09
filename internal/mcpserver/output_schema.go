// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
)

// canonicalEnvelopeOutputSchema describes the standard {data, truth, error}
// structuredContent envelope returned by Eshu MCP tools. It is kept compact
// so 2025-06-18 tools/list responses stay bounded across the full catalog.
var canonicalEnvelopeOutputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"data":  map[string]any{},
		"truth": map[string]any{"type": []string{"object", "null"}},
		"error": map[string]any{"type": []string{"object", "null"}},
	},
	"required": []string{"data", "truth", "error"},
}

// findToolOutputSchema describes the find_tool structuredContent payload,
// which returns ranked tool candidates rather than the core query envelope.
var findToolOutputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"candidates": map[string]any{
			"type":  "array",
			"items": map[string]any{"type": "object"},
		},
	},
	"required": []string{"candidates"},
}

// batchCallToolOutputSchema describes the batch_call_tools structuredContent
// payload, which returns per-call results in input order.
var batchCallToolOutputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"results": map[string]any{
			"type":  "array",
			"items": map[string]any{"type": "object"},
		},
	},
	"required": []string{"results"},
}

// applyProtocolToolProjection projects tools for the negotiated MCP protocol
// version without mutating the caller's slice.
//
// On 2025-06-18 sessions, every tool receives an outputSchema (preserving any
// tool-declared schema, using findToolOutputSchema for find_tool, and attaching
// canonicalEnvelopeOutputSchema otherwise). On 2024-11-05 sessions, outputSchema
// is omitted so legacy snapshots and clients stay byte-identical.
func applyProtocolToolProjection(tools []registry.ToolDefinition, protocolVersion string) []registry.ToolDefinition {
	if protocolVersion != protocolVersion20250618 {
		hasSchema := false
		for _, tool := range tools {
			if tool.OutputSchema != nil {
				hasSchema = true
				break
			}
		}
		if !hasSchema {
			return tools
		}
		out := make([]registry.ToolDefinition, len(tools))
		for i, tool := range tools {
			tool.OutputSchema = nil
			out[i] = tool
		}
		return out
	}

	out := make([]registry.ToolDefinition, len(tools))
	for i, tool := range tools {
		if tool.OutputSchema == nil {
			switch tool.Name {
			case router.FindToolName:
				tool.OutputSchema = findToolOutputSchema
			case router.BatchCallToolName:
				tool.OutputSchema = batchCallToolOutputSchema
			default:
				tool.OutputSchema = canonicalEnvelopeOutputSchema
			}
		}
		out[i] = tool
	}
	return out
}
