// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"encoding/json"
	"fmt"
	"maps"

	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

// trimRepoMapEnvelope trims get_repo_map payloads without injecting keys
// forbidden by get_repo_map.schema.json (never adds truncated or next_offset).
// It trims clusters, then hubs, then optional worktree_root/languages metadata,
// deduplicates truth.omissions by section, preserves TruthLevelFallback, and
// recomputes byte_size and estimated_tokens accurately on the trimmed envelope.
func trimRepoMapEnvelope(env wirecontract.ResponseEnvelope, opts RenderOptions) (ToolResult, int, bool, error) {
	dataMap, err := toJSONObject(env.Data)
	if err != nil || dataMap == nil {
		return ToolResult{}, 0, false, nil
	}

	clusters, hasClusters := sliceFromAny(dataMap["clusters"])
	hubs, hasHubs := sliceFromAny(dataMap["hubs"])
	origClusters := len(clusters)
	origHubs := len(hubs)

	eval := func(cCount, hCount int, stripMeta, compactTruth bool) (ToolResult, int, error) {
		candidate, buildErr := buildRepoMapCutEnvelope(
			env, dataMap,
			clusters, hasClusters, cCount, origClusters,
			hubs, hasHubs, hCount, origHubs,
			stripMeta, compactTruth,
		)
		if buildErr != nil {
			return ToolResult{}, 0, buildErr
		}
		return buildToolResult(ToolGetRepoMap, candidate, opts)
	}

	// Phase 1: trim clusters first while keeping all hubs.
	if origClusters > 0 {
		if res, size, ok, searchErr := searchRepoMapPrefix(origClusters, func(k int) (ToolResult, int, error) {
			return eval(k, origHubs, false, false)
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
	}

	// Phase 2: with clusters empty, trim hubs.
	if origHubs > 0 {
		if res, size, ok, searchErr := searchRepoMapPrefix(origHubs, func(k int) (ToolResult, int, error) {
			return eval(0, k, false, false)
		}, opts.ByteBudget); searchErr != nil {
			return ToolResult{}, 0, false, searchErr
		} else if ok {
			return res, size, true, nil
		}
	}

	// Phase 3: strip optional metadata (worktree_root, languages).
	if res, size, evalErr := eval(0, 0, true, false); evalErr != nil {
		return ToolResult{}, 0, false, evalErr
	} else if size <= opts.ByteBudget {
		return res, size, true, nil
	}

	// Phase 4: compact optional truth narrative fields if still over budget.
	if res, size, evalErr := eval(0, 0, true, true); evalErr != nil {
		return ToolResult{}, 0, false, evalErr
	} else if size <= opts.ByteBudget {
		return res, size, true, nil
	}

	return ToolResult{}, 0, false, nil
}

func searchRepoMapPrefix(
	origLen int,
	eval func(k int) (ToolResult, int, error),
	byteBudget int,
) (ToolResult, int, bool, error) {
	lo, hi := 0, origLen-1
	bestFound := false
	var bestRes ToolResult
	bestLen := 0

	for lo <= hi {
		mid := lo + (hi-lo)/2
		res, size, err := eval(mid)
		if err != nil {
			return ToolResult{}, 0, false, err
		}
		if size <= byteBudget {
			bestFound = true
			bestRes = res
			bestLen = size
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return bestRes, bestLen, bestFound, nil
}

func buildRepoMapCutEnvelope(
	orig wirecontract.ResponseEnvelope,
	dataMap map[string]any,
	clusters []any,
	hasClusters bool,
	cCount int,
	origClusters int,
	hubs []any,
	hasHubs bool,
	hCount int,
	origHubs int,
	stripMeta bool,
	compactTruth bool,
) (wirecontract.ResponseEnvelope, error) {
	clonedData := maps.Clone(dataMap)
	if hasClusters {
		if cCount == 0 {
			clonedData["clusters"] = []any{}
		} else {
			clonedData["clusters"] = clusters[:cCount]
		}
	}
	if hasHubs {
		if hCount == 0 {
			clonedData["hubs"] = []any{}
		} else {
			clonedData["hubs"] = hubs[:hCount]
		}
	}

	droppedMeta := 0
	if stripMeta {
		if root, ok := clonedData["worktree_root"].(string); ok && root != "" {
			delete(clonedData, "worktree_root")
			droppedMeta++
		}
		if langs, ok := sliceFromAny(clonedData["languages"]); ok && len(langs) > 0 {
			delete(clonedData, "languages")
			droppedMeta++
		}
	}

	truth := buildRepoMapCutTruth(orig.Truth, cCount < origClusters, origClusters, hCount < origHubs, origHubs, droppedMeta, compactTruth)

	var candidate wirecontract.ResponseEnvelope
	for i := 0; i < 4; i++ {
		candidate = wirecontract.ResponseEnvelope{
			Data:  clonedData,
			Truth: &truth,
			Error: orig.Error,
		}
		raw, err := json.Marshal(candidate)
		if err != nil {
			return wirecontract.ResponseEnvelope{}, fmt.Errorf("marshal trimmed repo map envelope: %w", err)
		}
		rawLen := len(raw)
		curSize, hasSize := intFromAny(clonedData["byte_size"])
		curTok, hasTok := intFromAny(clonedData["estimated_tokens"])
		if hasSize && hasTok && curSize == rawLen && curTok == rawLen/4 {
			return candidate, nil
		}
		clonedData["byte_size"] = rawLen
		clonedData["estimated_tokens"] = rawLen / 4
	}
	return candidate, nil
}

func buildRepoMapCutTruth(
	orig *wirecontract.TruthEnvelope,
	clustersTrimmed bool,
	origClusters int,
	hubsTrimmed bool,
	origHubs int,
	droppedMeta int,
	compactTruth bool,
) wirecontract.TruthEnvelope {
	var truth wirecontract.TruthEnvelope
	if orig != nil {
		truth = *orig
		truth.Omissions = dedupeTruthOmissions(orig.Omissions)
	} else {
		truth.Capability = "localgraph." + ToolGetRepoMap
		truth.Profile = wirecontract.ProfileLocalLightweight
		truth.Freshness = wirecontract.TruthFreshness{State: wirecontract.FreshnessUnavailable}
	}

	if clustersTrimmed {
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "clusters",
			Detail:  "response_byte_budget",
			Total:   origClusters,
		}, false)
	}
	if hubsTrimmed {
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "hubs",
			Detail:  "response_byte_budget",
			Total:   origHubs,
		}, false)
	}
	if droppedMeta > 0 {
		truth.Omissions = upsertTruthOmission(truth.Omissions, wirecontract.TruthOmission{
			Section: "metadata",
			Detail:  "response_byte_budget",
			Total:   droppedMeta,
		}, true)
	}

	truth.Truncated = true
	if truth.Level != wirecontract.TruthLevelFallback {
		truth.Level = wirecontract.TruthLevelPartial
	}
	if compactTruth {
		truth.Reason = ""
		truth.Freshness.Detail = ""
		truth.Freshness.ObservedAt = ""
	}
	return truth
}

func dedupeTruthOmissions(in []wirecontract.TruthOmission) []wirecontract.TruthOmission {
	if len(in) == 0 {
		return nil
	}
	out := make([]wirecontract.TruthOmission, 0, len(in))
	for _, om := range in {
		out = upsertTruthOmission(out, om, false)
	}
	return out
}

func upsertTruthOmission(
	omissions []wirecontract.TruthOmission,
	next wirecontract.TruthOmission,
	addTotal bool,
) []wirecontract.TruthOmission {
	for i := range omissions {
		if omissions[i].Section == next.Section {
			omissions[i].Detail = next.Detail
			if addTotal {
				omissions[i].Total += next.Total
			} else if next.Total > omissions[i].Total {
				omissions[i].Total = next.Total
			}
			return omissions
		}
	}
	return append(omissions, next)
}

func sliceFromAny(v any) ([]any, bool) {
	s, ok := v.([]any)
	return s, ok
}
