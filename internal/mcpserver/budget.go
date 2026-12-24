// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"log/slog"
	"maps"
	"reflect"

	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/fields"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// WithResponseByteBudget sets the server's tools/call response byte budget,
// overriding ESHU_MCP_RESPONSE_BYTE_BUDGET. A value that is not positive is
// ignored: the guard cannot be switched off through the server.
func WithResponseByteBudget(budget int) ServerOption {
	return func(s *Server) {
		if budget > 0 {
			s.responseByteBudget = budget
		}
	}
}

// byteBudget returns the server's active response byte budget, falling back
// to the default 64 KiB budget when constructed without NewServer.
func (s *Server) byteBudget() int {
	if s.responseByteBudget <= 0 {
		return dispatch.DefaultOptions().ResponseByteBudget
	}
	return s.responseByteBudget
}

// routerArguments handles the universal fields argument on router tools.
// find_tool projects its own candidates, so the fieldset is returned to the
// caller. call_tool forwards top-level fields into target arguments unless the
// target already specifies fields. batch_call_tools forwards top-level fields
// into each call item's arguments unless that item already specifies fields.
func routerArguments(toolName string, args map[string]any) (map[string]any, fields.Set, error) {
	clean, set, err := fields.Split(args)
	if err != nil || set.Empty() {
		return clean, fields.Set{}, err
	}
	switch toolName {
	case router.FindToolName:
		return clean, set, nil
	case router.CallToolName:
		rawTarget, hasTarget := clean["arguments"]
		var target map[string]any
		if !hasTarget || rawTarget == nil {
			target = map[string]any{}
		} else {
			var ok bool
			target, ok = rawTarget.(map[string]any)
			if !ok {
				return clean, fields.Set{}, nil
			}
			target = maps.Clone(target)
		}
		if _, present := target[fields.ArgumentName]; !present {
			target[fields.ArgumentName] = args[fields.ArgumentName]
			clean["arguments"] = target
		}
		return clean, fields.Set{}, nil
	case router.BatchCallToolName:
		rawCalls, ok := clean["calls"].([]any)
		if !ok {
			return clean, fields.Set{}, nil
		}
		clonedCalls := make([]any, len(rawCalls))
		for i, raw := range rawCalls {
			item, ok := raw.(map[string]any)
			if !ok {
				clonedCalls[i] = raw
				continue
			}
			itemCopy := maps.Clone(item)
			rawTarget, hasTarget := itemCopy["arguments"]
			var target map[string]any
			if !hasTarget || rawTarget == nil {
				target = map[string]any{}
			} else {
				var ok bool
				target, ok = rawTarget.(map[string]any)
				if !ok {
					clonedCalls[i] = itemCopy
					continue
				}
				target = maps.Clone(target)
			}
			if _, present := target[fields.ArgumentName]; !present {
				target[fields.ArgumentName] = args[fields.ArgumentName]
			}
			itemCopy["arguments"] = target
			clonedCalls[i] = itemCopy
		}
		clean["calls"] = clonedCalls
		return clean, fields.Set{}, nil
	default:
		return clean, fields.Set{}, nil
	}
}

// boundRouterResult projects and budgets an answer the router built itself. A
// dispatched call_tool is already the budgeted dispatch.ToolResult and passes
// through, as does a router answer that needs no change.
func boundRouterResult(mode resultshape.Mode, toolName string, out any, set fields.Set, logger *slog.Logger, budget int) any {
	answer, ok := out.(router.ToolResult)
	if !ok {
		return out
	}
	rendered := dispatch.ToolResult{StructuredContent: answer.StructuredContent, IsError: answer.IsError}
	for _, content := range answer.Content {
		rendered.Content = append(rendered.Content, dispatch.ToolContent{Type: content.Type, Text: content.Text})
	}
	projected := false
	if !set.Empty() && !answer.IsError && len(rendered.Content) == 1 {
		rawText := json.RawMessage(rendered.Content[0].Text)
		next := set.ProjectRaw(rawText)
		if !reflect.DeepEqual(next, rawText) {
			rendered.Content[0].Text = string(next)
			rendered.StructuredContent = next
			projected = true
		}
	}
	bounded := dispatch.BudgetPrebuilt(mode, toolName, rendered, logger, budget)
	if !projected && reflect.DeepEqual(bounded, rendered) {
		return answer
	}
	return bounded
}
