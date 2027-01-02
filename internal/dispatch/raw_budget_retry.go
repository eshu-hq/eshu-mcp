// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/resultpage"
)

const (
	// maxRawBudgetLimitRetries bounds adaptive limit halving when core answers
	// a list tool with a raw body over the 256 KiB wire read cap. Ten halvings
	// reach limit=1 from any limit up to 1024 (including registry max 200:
	// 200 -> 100 -> 50 -> 25 -> 12 -> 6 -> 3 -> 1 in 7 halvings).
	maxRawBudgetLimitRetries = 10

	// defaultRawBudgetRetryLimit is used as the initial limit when a known list
	// tool schema declares an integer limit property without a default value.
	defaultRawBudgetRetryLimit = 50
)

type rawBudgetRetryInfo struct {
	requestedLimit int
	effectiveLimit int
	attempts       int
	postRead       bool
}

// retryRawOverBudget iteratively halves limit on known auto-pageable list tools
// when core exceeds the 256 KiB raw read cap before post-read budgeting runs.
// When retries are ineligible or exhausted, origErr is returned unchanged.
func retryRawOverBudget(
	ctx context.Context,
	client *readcontract.Client,
	toolName string,
	args map[string]any,
	authHeader string,
	origErr error,
) (int, []byte, rawBudgetRetryInfo, error) {
	if !errors.Is(origErr, readcontract.ErrOverBudget) {
		return 0, nil, rawBudgetRetryInfo{}, origErr
	}
	requestedLimit, ok := rawBudgetRetryStartLimit(toolName, args)
	if !ok {
		return 0, nil, rawBudgetRetryInfo{}, origErr
	}

	curLimit := requestedLimit
	for attempt := 1; attempt <= maxRawBudgetLimitRetries && curLimit > 1; attempt++ {
		if ctx.Err() != nil {
			return 0, nil, rawBudgetRetryInfo{}, ctx.Err()
		}
		nextLimit := curLimit / 2
		retryArgs := make(map[string]any, len(args)+1)
		maps.Copy(retryArgs, args)
		retryArgs["limit"] = nextLimit

		route, routeErr := ResolveRoute(toolName, retryArgs)
		if routeErr != nil {
			return 0, nil, rawBudgetRetryInfo{}, origErr
		}
		status, raw, err := client.DoRaw(ctx, readcontract.RawRequest{
			Method: route.Method,
			Path:   route.Path,
			Query:  route.Query,
			Body:   route.Body,
		}, authHeader)
		if err == nil {
			return status, raw, rawBudgetRetryInfo{
				requestedLimit: requestedLimit,
				effectiveLimit: nextLimit,
				attempts:       attempt,
			}, nil
		}
		if ctx.Err() != nil {
			return status, raw, rawBudgetRetryInfo{}, err
		}
		if !errors.Is(err, readcontract.ErrOverBudget) {
			return status, raw, rawBudgetRetryInfo{}, err
		}
		curLimit = nextLimit
	}
	return 0, nil, rawBudgetRetryInfo{}, origErr
}

func rawBudgetRetryStartLimit(toolName string, args map[string]any) (int, bool) {
	if !isRawBudgetRetryEligible(toolName, args) {
		return 0, false
	}
	if raw, present := args["limit"]; present && raw != nil {
		limit, ok := strictPositiveInt(raw)
		if !ok || limit <= 1 {
			return 0, false
		}
		return limit, true
	}
	return schemaDefaultRetryLimit(toolName)
}

// cursorBudgetRetryTools names opaque-cursor list tools that cannot be
// client-side row-trimmed (fabricating next_cursor is forbidden) but CAN
// safely re-query core with a halved limit so core itself mints a valid
// continuation cursor. list_kubernetes_resources stays excluded so its
// fail-closed single-call contract remains intact.
var cursorBudgetRetryTools = map[string]bool{
	"search_documentation":           true,
	"get_ecosystem_dependency_graph": true,
}

func isRawBudgetRetryEligible(toolName string, args map[string]any) bool {
	if toolName == "search_file_content" && isUnpageableFileContentArgs(args) {
		return false
	}
	if toolName == "search_entity_content" && isUnorderedOrderArg(args) {
		return false
	}
	if toolName == "list_cloud_resources" || cursorBudgetRetryTools[toolName] {
		return true
	}
	if _, listed := legacySearchPagedTools[toolName]; listed {
		return true
	}
	if _, declared := offsetArgument(toolName); declared && routeForwardsOffset(toolName, args) {
		return true
	}
	return false
}

// retryCursorToolLimitOnce issues one halved-limit retry for a cursor-paged
// tool in cursorBudgetRetryTools when a prior response exceeded the post-read
// MCP response byte budget.
func retryCursorToolLimitOnce(
	ctx context.Context,
	client *readcontract.Client,
	toolName string,
	args map[string]any,
	authHeader string,
	curLimit int,
) (int, []byte, int, error) {
	nextLimit := curLimit / 2
	retryArgs := make(map[string]any, len(args)+1)
	maps.Copy(retryArgs, args)
	retryArgs["limit"] = nextLimit
	route, err := ResolveRoute(toolName, retryArgs)
	if err != nil {
		return 0, nil, curLimit, err
	}
	status, raw, err := client.DoRaw(ctx, readcontract.RawRequest{
		Method: route.Method,
		Path:   route.Path,
		Query:  route.Query,
		Body:   route.Body,
	}, authHeader)
	return status, raw, nextLimit, err
}

func isUnorderedOrderArg(args map[string]any) bool {
	return args != nil && strings.EqualFold(strings.TrimSpace(stringVal(args, "order")), "unordered")
}

func isUnpageableFileContentArgs(args map[string]any) bool {
	if args == nil {
		return false
	}
	if isUnorderedOrderArg(args) {
		return true
	}
	if raw, present := args["group_by"]; present && raw != nil {
		if s, ok := raw.(string); !ok || strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

func schemaDefaultRetryLimit(toolName string) (int, bool) {
	def, ok := registry.Definition(toolName)
	if !ok {
		return 0, false
	}
	schema, ok := def.InputSchema.(map[string]any)
	if !ok {
		return 0, false
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		return 0, false
	}
	limitProp, ok := props["limit"].(map[string]any)
	if !ok {
		return 0, false
	}
	if strings.TrimSpace(stringVal(limitProp, "type")) != "integer" {
		return 0, false
	}
	if defVal, hasDefault := optionalIntVal(limitProp, "default"); hasDefault {
		if defVal <= 1 {
			return 0, false
		}
		return defVal, true
	}
	return defaultRawBudgetRetryLimit, true
}

func strictPositiveInt(raw any) (int, bool) {
	switch n := raw.(type) {
	case int:
		return n, n > 0
	case int64:
		return int(n), n > 0
	case float64:
		v := int(n)
		return v, v > 0 && float64(v) == n
	default:
		return 0, false
	}
}

func annotateRawBudgetRetryEnvelope(toolName string, envelope *ResponseEnvelope, info rawBudgetRetryInfo) *ResponseEnvelope {
	if envelope == nil || info.attempts == 0 {
		return envelope
	}
	out := *envelope
	section := "results"
	if data, ok := envelope.Data.(map[string]any); ok {
		if col, found := resultpage.Collection(data); found && col != "" {
			section = col
		}
		dataCopy := make(map[string]any, len(data))
		maps.Copy(dataCopy, data)
		if existingPag, ok := dataCopy["pagination"].(map[string]any); ok {
			pagCopy := make(map[string]any, len(existingPag)+1)
			maps.Copy(pagCopy, existingPag)
			pagCopy["budget_trimmed"] = true
			dataCopy["pagination"] = pagCopy
		} else {
			dataCopy["budget_trimmed"] = map[string]any{
				"reason":          budgetPageReason,
				"requested_limit": info.requestedLimit,
				"effective_limit": info.effectiveLimit,
			}
		}
		out.Data = dataCopy
	}
	if envelope.Truth != nil {
		budgetScope := "raw response byte budget"
		if info.postRead {
			budgetScope = "MCP response byte budget"
		}
		truthCopy := *envelope.Truth
		truthCopy.Truncated = true
		truthCopy.Omissions = append(append([]TruthOmission(nil), truthCopy.Omissions...), TruthOmission{
			Section: section,
			Detail: fmt.Sprintf("%s: reduced limit from %d to %d to fit %s",
				budgetPageReason, info.requestedLimit, info.effectiveLimit, budgetScope),
			Total: info.requestedLimit,
		})
		out.Truth = &truthCopy
	}
	return &out
}
