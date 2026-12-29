// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

// Call path for call_tool, adapted from go/internal/mcp/router/call.go at
// 9922b49. The request validation, refusal, registry lookup, unknown-tool
// suggestions, argument validation, and verbatim-argument dispatch are
// unchanged. Two source checks have no destination equivalent and are
// documented deltas (see docs/internal/parity.md): the credential admission re-checks
// (acc.admits on the registry-time and argument-selected route classes) and
// the OTEL spans/metrics. Core remains the admission authority: the
// destination forwards the caller credential on every dispatch, so a scoped
// credential is refused by core at HTTP time and the refusal envelope passes
// through untouched. For the standard shared-key credential every omitted
// check admits, so behavior is identical.

import (
	"context"
	"fmt"
	"sort"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// maxSuggestions caps the closest registered names an unknown target gets.
const maxSuggestions = 3

// maxArgumentNames caps the argument-name echo in an invalid-arguments
// result. A caller with a typo only needs the names to fix it; find_tool
// serves the full schema, so one typo never echoes the whole thing.
const maxArgumentNames = 50

// MaxToolNameBytes is the longest call_tool name the router reads. A longer
// name is rejected with a fixed error that does not echo it, before any
// lookup or edit-distance work. Registered names are far shorter.
const MaxToolNameBytes = 128

// Call serves call_tool. It refuses find_tool, call_tool, and ask; answers an
// unknown name with the closest registered names; validates arguments against
// the target's input schema; and otherwise hands the caller's arguments,
// unchanged, to the Dispatcher. A dispatched outcome carries the
// Dispatcher's value and error untouched so the root renders it exactly like
// a direct tools/call.
func (e *Engine) Call(ctx context.Context, req Request, args map[string]any) CallOutcome {
	ctx, span := telemetry.Tracer(e.tracerProvider).Start(ctx, telemetry.SpanMCPRouterCall)
	defer span.End()

	if errs, truncated := ValidateArgumentsDetail(toolSchema(CallToolName), args); len(errs) != 0 {
		span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
		return CallOutcome{Result: invalidArgumentsResult(CallToolName, errs, truncated)}
	}
	name, ok := args["name"].(string)
	if !ok {
		name = ""
	}
	if len(name) > MaxToolNameBytes {
		span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
		return CallOutcome{Result: invalidArgumentsResult(CallToolName, []FieldError{{
			Path: "name", Keyword: "maxLength", Message: fmt.Sprintf("must be at most %d bytes", MaxToolNameBytes),
		}}, false)}
	}
	boundedTool := telemetry.BoundedToolLabel(name)
	span.SetAttributes(attribute.String("mcp.tool.name", boundedTool))
	arguments, _ := asObject(args["arguments"])
	out := CallOutcome{Target: name}

	if refusedTargets[name] {
		span.SetAttributes(attribute.String("mcp.router.outcome", "refused"))
		out.Result = errorResult("mcp_router_refused", "call_tool cannot run "+name,
			map[string]any{"tool": name, "reason": "recursive_target"})
		return out
	}
	tool, registered := e.registry[name]
	if !registered {
		span.SetAttributes(attribute.String("mcp.router.outcome", "unknown_tool"))
		out.Result = errorResult("mcp_router_unknown_tool", "no registered tool is named "+name,
			map[string]any{"tool": name, "suggestions": e.closestNames(name)})
		return out
	}
	// Preserve the caller's own map when it is already a map[string]any and
	// no enum canonicalization is needed, so verbatim-argument dispatch stays
	// byte-identical to direct tools/call.
	if decoded, ok := args["arguments"].(map[string]any); ok {
		arguments = decoded
	}
	arguments = CanonicalizeEnumArguments(tool.InputSchema, arguments)
	if errs, truncated := ValidateArgumentsDetail(tool.InputSchema, arguments); len(errs) != 0 {
		span.SetAttributes(attribute.String("mcp.router.outcome", "invalid_arguments"))
		out.Result = targetInvalidArgumentsResult(name, errs, truncated, tool.InputSchema)
		return out
	}

	out.Dispatched = true
	out.Value, out.Err = req.Dispatch(ctx, name, arguments)
	if out.Err != nil {
		span.SetAttributes(attribute.String("mcp.router.outcome", "dispatch_error"))
		span.SetStatus(codes.Error, "dispatch_error")
	} else {
		span.SetAttributes(attribute.String("mcp.router.outcome", "dispatched"))
	}
	return out
}

// toolSchema returns the input schema of the router tool named name, found
// by name so request validation never depends on the order of the pair.
func toolSchema(name string) any {
	for _, tool := range registry.RouterTools() {
		if tool.Name == name {
			return tool.InputSchema
		}
	}
	return nil
}

// targetInvalidArgumentsResult builds the mcp_router_invalid_arguments result
// for a target whose arguments violate its input schema, with bounded inline
// failing-field schema definitions, a bounded example, the capped
// argument-name echo, and the find_tool schema hint. call_tool and the direct
// tools/call path share it so both refusals are byte-identical.
func targetInvalidArgumentsResult(name string, errs []FieldError, truncated bool, schema any) ToolResult {
	details := map[string]any{
		"tool":                   name,
		"field_errors":           errs,
		"field_errors_truncated": truncated,
		"argument_names":         schemaArgumentNames(schema),
		"schema_hint":            "call find_tool with name=" + name + " to see the full input schema and example",
	}
	if failingSchemas := buildFailingFieldSchemas(schema, errs); len(failingSchemas) > 0 {
		details["failing_field_schemas"] = failingSchemas
	}
	if example := buildBoundedExample(name, schema, errs); len(example) > 0 {
		details["example"] = example
	}
	return errorResult("mcp_router_invalid_arguments", "arguments for "+name+" do not match its input schema", details)
}

// PrepareDirectCall canonicalizes unique case-insensitive enum arguments and
// validates them against the named tool's input schema, returning either the
// canonicalized arguments ready for dispatch or the router's
// mcp_router_invalid_arguments result. When the tool is unknown it returns
// arguments unchanged with a nil error result so dispatch produces the
// canonical unknown-tool error.
func PrepareDirectCall(tools []registry.ToolDefinition, name string, arguments map[string]any) (map[string]any, *ToolResult) {
	var schema any
	for _, tool := range tools {
		if tool.Name == name {
			schema = tool.InputSchema
			break
		}
	}
	if schema == nil {
		return arguments, nil
	}
	canonical := CanonicalizeEnumArguments(schema, arguments)
	errs, truncated := ValidateArgumentsDetail(schema, canonical)
	if len(errs) == 0 {
		return canonical, nil
	}
	result := targetInvalidArgumentsResult(name, errs, truncated, schema)
	return nil, &result
}

// ValidateDirectCall checks arguments against the named tool's input schema
// and reports the router's mcp_router_invalid_arguments result when they
// violate it, or nil when they are valid or the tool is unknown. The direct
// tools/call path uses PrepareDirectCall so canonicalized enums also reach
// dispatch.
func ValidateDirectCall(tools []registry.ToolDefinition, name string, arguments map[string]any) *ToolResult {
	_, invalid := PrepareDirectCall(tools, name, arguments)
	return invalid
}

// schemaArgumentNames returns the argument names a tool's input schema
// declares, in alphabetical order, capped at maxArgumentNames. It is the
// reduced echo an invalid-arguments result carries instead of the full input
// schema: a caller with a typo can see what to fix, and the schema_hint
// points at find_tool for the full schema and example.
func schemaArgumentNames(schema any) []string {
	object, ok := schema.(map[string]any)
	if !ok {
		return nil
	}
	properties, ok := object["properties"].(map[string]any)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(properties))
	for name := range properties {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > maxArgumentNames {
		names = names[:maxArgumentNames]
	}
	return names
}

// closestNames returns up to maxSuggestions registered names nearest to name
// by edit distance, ties broken by name. The caller bounds name by
// MaxToolNameBytes, so the work is at most that times the registry size.
func (e *Engine) closestNames(name string) []string {
	return e.closestAllowedNames(name, nil)
}

// closestAllowedNames is closestNames filtered by allowed when non-nil, so
// find_tool exact-name lookups never suggest hidden or refused tools.
func (e *Engine) closestAllowedNames(name string, allowed func(string) bool) []string {
	type scored struct {
		name     string
		distance int
	}
	scoredNames := make([]scored, 0, len(e.names))
	for _, candidate := range e.names {
		if allowed != nil && !allowed(candidate) {
			continue
		}
		scoredNames = append(scoredNames, scored{candidate, editDistance(name, candidate)})
	}
	sort.Slice(scoredNames, func(i, j int) bool {
		if scoredNames[i].distance != scoredNames[j].distance {
			return scoredNames[i].distance < scoredNames[j].distance
		}
		return scoredNames[i].name < scoredNames[j].name
	})
	out := make([]string, 0, maxSuggestions)
	for _, s := range scoredNames {
		if len(out) == maxSuggestions {
			break
		}
		out = append(out, s.name)
	}
	return out
}

// editDistance is the Levenshtein distance between a and b over bytes; tool
// names are ASCII.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}
