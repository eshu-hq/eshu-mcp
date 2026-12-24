// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"sync"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/fields"
	"github.com/eshu-hq/eshu-mcp/internal/rankwalk"
	"github.com/eshu-hq/eshu-mcp/internal/resultpage"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// legacySearchPagedTools names the three code/content search tools whose
// over-budget data.results page is cut without the generic offset proof (their
// rows are in offset order or a rank walk, and they were paged before generic
// offset auto-paging existed). A value of -1 selects the ContentSearchMaxOffset
// source bound.
var legacySearchPagedTools = map[string]int{
	"find_code":             0,
	"search_entity_content": -1,
	"search_file_content":   -1,
}

// offsetProbe is a sentinel integer no route produces as a default.
const offsetProbe = 7919

// offsetArguments caches, per registered tool that declares an offset
// property, the schema's maximum (0 when it has none).
var offsetArguments = sync.OnceValue(func() map[string]int {
	out := map[string]int{}
	for _, tool := range registry.Definitions() {
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok {
			continue
		}
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			continue
		}
		offset, ok := properties["offset"].(map[string]any)
		if !ok {
			continue
		}
		switch maximum := offset["maximum"].(type) {
		case int:
			out[tool.Name] = maximum
		case float64:
			out[tool.Name] = int(maximum)
		default:
			out[tool.Name] = 0
		}
	}
	return out
})

func offsetArgument(toolName string) (int, bool) {
	maximum, ok := offsetArguments()[toolName]
	return maximum, ok
}

// requestOffsetFromArgs extracts a non-negative integer offset from tool args.
func requestOffsetFromArgs(args map[string]any) int {
	if n, ok := optionalIntVal(args, "offset"); ok && n > 0 {
		return n
	}
	return 0
}

// trimToBudgetPageWithCursors trims an over-budget success envelope to the
// largest page of whole rows that fits budget in its single-copy form via
// internal/resultpage. It reports false when the response cannot be proven
// safely offset-pageable (or rank-walkable for legacy search tools, or
// keyset-pageable for list_cloud_resources), or when even the first row
// alone is over budget; the caller then returns mcp_response_over_budget.
func trimToBudgetPageWithCursors(result *Result, toolName string, budget int, cloudCursors []resultpage.CloudResourceCursor) (budgetPage, bool) {
	if result == nil || result.IsError || result.Envelope == nil || result.Envelope.Error != nil {
		return budgetPage{}, false
	}
	data, ok := result.Envelope.Data.(map[string]any)
	if !ok {
		return budgetPage{}, false
	}
	probeArgs := result.RouteArgs
	if probeArgs == nil {
		probeArgs = result.Args
	}
	collection, maxOffset, keysetCursor, ok := pagingPlan(toolName, data, probeArgs, cloudCursors)
	if !ok {
		return budgetPage{}, false
	}
	// A dual page is a single-copy resource-only result; a structured page is
	// already single-copy, so it never sets ResourceOnly.
	mode := resultshape.OrDual(result.Shape)
	wrap := func(pageData map[string]any, available int) *Result {
		env := wrapPagedEnvelope(result.Envelope, pageData, collection, available)
		return &Result{
			Value:        env,
			Envelope:     env,
			ToolName:     toolName,
			Shape:        mode,
			ResourceOnly: mode == resultshape.Dual,
		}
	}
	out, ok := resultpage.Trim(resultpage.Input{
		Tool:          toolName,
		Args:          result.Args,
		Data:          data,
		Collection:    collection,
		MaxOffset:     maxOffset,
		RequestOffset: result.RequestOffset,
		Budget:        budget,
		KeysetCursor:  keysetCursor,
		Size: func(candidateData map[string]any, available int) int {
			return estimateResponseBytes(wrap(candidateData, available))
		},
	})
	if !ok {
		return budgetPage{}, false
	}
	page := wrap(out.Data, out.Available)
	return budgetPage{
		result:       page,
		rowsReturned: out.Returned,
		rowsAvail:    out.Available,
		bytes:        estimateResponseBytes(page),
	}, true
}

func wrapPagedEnvelope(orig *ResponseEnvelope, pageData map[string]any, collection string, available int) *ResponseEnvelope {
	var truth *TruthEnvelope
	if orig.Truth != nil {
		copied := *orig.Truth
		copied.Truncated = true
		copied.Omissions = append(append([]TruthOmission(nil), copied.Omissions...), TruthOmission{
			Section: collection,
			Detail:  budgetPageReason,
			Total:   available,
		})
		truth = &copied
	}
	return &ResponseEnvelope{Data: pageData, Truth: truth, Error: orig.Error}
}

// pagingPlan returns the collection key to cut, the offset ceiling, and an
// optional keyset cursor callback. list_cloud_resources pages by keyset
// (eshu#12976). Legacy search tools preserve their pre-generic behavior
// (including rank_walk and fail-closed guards for
// unordered/partial/group_by modes). Every other tool pages generically only
// when its schema declares offset, the route its arguments select forwards
// offset, and resultpage.Collection proves which array offset addresses.
func pagingPlan(toolName string, data, args map[string]any, cloudCursors []resultpage.CloudResourceCursor) (string, int, func(map[string]any, int) (map[string]any, bool), bool) {
	if toolName == "list_cloud_resources" {
		return "resources", 0, resultpage.CloudResourceKeysetCursor(cloudCursors), true
	}
	if maxOffset, listed := legacySearchPagedTools[toolName]; listed {
		if toolName == "search_file_content" && isUnpageableFileContentSearch(data) {
			return "", 0, nil, false
		}
		if _, hasRankWalk := data[rankwalk.BlockKey]; hasRankWalk && (toolName == "find_code" || toolName == "search_entity_content") {
			return "results", 0, nil, true
		}
		if toolName == "search_entity_content" && isUnpageableEntityContentSearch(data, args) {
			return "", 0, nil, false
		}
		if maxOffset < 0 {
			bound, _, _ := registry.SourceBounds()
			maxOffset = bound
		}
		return "results", maxOffset, nil, true
	}
	maxOffset, declared := offsetArgument(toolName)
	if !declared || !routeForwardsOffset(toolName, args) {
		return "", 0, nil, false
	}
	collection, ok := resultpage.Collection(data)
	return collection, maxOffset, nil, ok
}

func isUnpageableFileContentSearch(data map[string]any) bool {
	if strings.EqualFold(strings.TrimSpace(stringVal(data, "order")), "unordered") {
		return true
	}
	if data["partial"] != nil {
		return true
	}
	if data["group_by"] != nil {
		return true
	}
	return false
}

func isUnpageableEntityContentSearch(data, args map[string]any) bool {
	if strings.EqualFold(strings.TrimSpace(stringVal(data, "order")), "unordered") {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(stringVal(args, "order")), "unordered") {
		return true
	}
	return data["partial"] != nil
}

// routeForwardsOffset reports whether the route args select carries the offset
// argument. Some tools declare offset in their schema but route some modes to
// a handler without it, where a next_offset would repeat the same page forever.
func routeForwardsOffset(toolName string, args map[string]any) bool {
	probe := maps.Clone(args)
	if probe == nil {
		probe = map[string]any{}
	}
	delete(probe, fields.ArgumentName)
	probe["offset"] = float64(offsetProbe)
	route, err := ResolveRoute(toolName, probe)
	if err != nil {
		return false
	}
	if route.Query["offset"] == strconv.Itoa(offsetProbe) {
		return true
	}
	encoded, err := json.Marshal(route.Body)
	if err != nil {
		return false
	}
	var body struct {
		Offset *int `json:"offset"`
	}
	return json.Unmarshal(encoded, &body) == nil && body.Offset != nil && *body.Offset == offsetProbe
}
