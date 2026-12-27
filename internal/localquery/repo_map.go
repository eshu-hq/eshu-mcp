// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
)

// GetRepoMap returns a compact, byte-budgeted (<= 6,000 bytes) architectural map
// combining highest fan-in hubs and module clusters.
func (s *Service) GetRepoMap(
	ctx context.Context,
	req RepoMapRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolGetRepoMap, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.getRepoMap(ctx, req)
	})
}

func (s *Service) getRepoMap(
	ctx context.Context,
	req RepoMapRequest,
) (wirecontract.ResponseEnvelope, bool, error) {
	if s.reader == nil {
		return errorEnvelope(ToolGetRepoMap, wirecontract.ErrorCodeBackendUnavailable, "localsqlite reader is not configured", nil), false, nil
	}
	normalized, parsedFields, errEnv := s.validateRepoMapRequest(ctx, req)
	if errEnv != nil {
		return *errEnv, false, nil
	}

	freshness, status, envErr, err := s.readFreshnessAndStatus(ctx, ToolGetRepoMap)
	if err != nil {
		return envErr, false, err
	}

	rawHubs, err := s.reader.TopHubs(ctx, normalized.MaxHubs)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolGetRepoMap, "top_hubs", err)
		return env, false, wrapped
	}
	rawClusters, err := s.reader.ModuleClusters(ctx, normalized.MaxClusters)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolGetRepoMap, "module_clusters", err)
		return env, false, wrapped
	}

	hubs, evidence := toRankedRepoMapHubs(rawHubs)
	evidence.addAll(status.Extractors)
	clusters := sortModuleClusters(rawClusters)
	eff := evidence.effective(status.Extractors)
	basis := evidence.basis(status.Extractors)

	reason := fmt.Sprintf(
		"ranked and summarized repo map derived from %s%s",
		describeCallGraphBasis(eff),
		freshnessReasonSuffix(freshness),
	)
	level := wirecontract.TruthLevelDerived
	if isFreshnessStaleOrUnavailable(freshness.State) {
		level = wirecontract.TruthLevelFallback
	}
	truth := newTruthEnvelope(ToolGetRepoMap, level, basis, freshness, reason)

	baseData := RepoMapData{
		Store:               StoreKindSQLite,
		WorktreeRoot:        status.WorktreeRoot,
		FileCount:           status.FileCount,
		NodeCount:           status.NodeCount,
		EdgeCount:           status.EdgeCount,
		Languages:           append([]string(nil), status.Languages...),
		Hubs:                hubs,
		Clusters:            clusters,
		TokenEstimateMethod: TokenEstimateMethod,
	}

	env, finalData, budgetCut, err := fitRepoMapBudget(baseData, truth, parsedFields, normalized.MaxBytes)
	if err != nil {
		errEnv, wrapped := storeErrorEnvelope(ToolGetRepoMap, "budget_fit", err)
		return errEnv, budgetCut, wrapped
	}
	if err := codegraph.ValidateRepoMapData(finalData); err != nil {
		errEnv, wrapped := storeErrorEnvelope(ToolGetRepoMap, "validate_data", err)
		return errEnv, budgetCut, wrapped
	}
	if err := codegraph.ValidateRepoMapTruth(env.Truth, finalData.Store); err != nil {
		errEnv, wrapped := storeErrorEnvelope(ToolGetRepoMap, "validate_truth", err)
		return errEnv, budgetCut, wrapped
	}
	return env, budgetCut, nil
}

func (s *Service) validateRepoMapRequest(
	ctx context.Context,
	req RepoMapRequest,
) (RepoMapRequest, [][]string, *wirecontract.ResponseEnvelope) {
	if err := codegraph.ValidateRepoMapRequest(req); err != nil {
		env := errorEnvelope(ToolGetRepoMap, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return req, nil, &env
	}
	if req.MaxHubs == 0 {
		req.MaxHubs = DefaultRepoMapMaxHubs
	}
	if req.MaxClusters == 0 {
		req.MaxClusters = DefaultRepoMapMaxClusters
	}
	if req.MaxBytes == 0 {
		req.MaxBytes = DefaultRepoMapMaxBytes
	}
	parsedFields, err := validateAndParseFields(req.Fields)
	if err != nil {
		env := errorEnvelope(ToolGetRepoMap, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return req, nil, &env
	}
	if envErr := s.validateRepoID(ctx, ToolGetRepoMap, req.RepoID); envErr != nil {
		return req, nil, envErr
	}
	return req, parsedFields, nil
}

func toRankedRepoMapHubs(records []localsqlite.HubRecord) ([]RepoMapHub, extractorEvidence) {
	hubs := make([]RepoMapHub, 0, len(records))
	var evidence extractorEvidence
	for _, r := range records {
		evidence.add(r.Symbol.Extractor)
		hubs = append(hubs, RepoMapHub{
			UID:       r.Symbol.UID,
			Name:      r.Symbol.Name,
			Qualified: r.Symbol.Qualified,
			Kind:      r.Symbol.Kind,
			Path:      r.Symbol.Path,
			StartLine: r.Symbol.StartLine,
			InDegree:  r.InDegree,
			OutDegree: r.OutCount,
			Language:  r.Symbol.Language,
			Extractor: normalizeLocalCodegraphExtractor(r.Symbol.Extractor, r.Symbol.Language),
		})
	}
	sort.Slice(hubs, func(i, j int) bool {
		if hubs[i].InDegree != hubs[j].InDegree {
			return hubs[i].InDegree > hubs[j].InDegree
		}
		if hubs[i].OutDegree != hubs[j].OutDegree {
			return hubs[i].OutDegree > hubs[j].OutDegree
		}
		if hubs[i].Path != hubs[j].Path {
			return hubs[i].Path < hubs[j].Path
		}
		if hubs[i].StartLine != hubs[j].StartLine {
			return hubs[i].StartLine < hubs[j].StartLine
		}
		return hubs[i].UID < hubs[j].UID
	})
	return hubs, evidence
}

func sortModuleClusters(in []localsqlite.ModuleCluster) []localsqlite.ModuleCluster {
	clusters := make([]localsqlite.ModuleCluster, len(in))
	copy(clusters, in)
	for i := range clusters {
		if clusters[i].Languages == nil {
			clusters[i].Languages = []string{}
		}
		if clusters[i].TopSymbols == nil {
			clusters[i].TopSymbols = []string{}
		}
	}
	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].IncomingRefs != clusters[j].IncomingRefs {
			return clusters[i].IncomingRefs > clusters[j].IncomingRefs
		}
		if clusters[i].SymbolCount != clusters[j].SymbolCount {
			return clusters[i].SymbolCount > clusters[j].SymbolCount
		}
		if clusters[i].FileCount != clusters[j].FileCount {
			return clusters[i].FileCount > clusters[j].FileCount
		}
		return clusters[i].ModulePath < clusters[j].ModulePath
	})
	return clusters
}

func fitRepoMapBudget(
	data RepoMapData,
	truth *wirecontract.TruthEnvelope,
	parsedFields [][]string,
	maxBytes int,
) (wirecontract.ResponseEnvelope, RepoMapData, bool, error) {
	origHubs := len(data.Hubs)
	origClusters := len(data.Clusters)
	hadWorktreeRoot := data.WorktreeRoot != ""
	hadLanguages := len(data.Languages) > 0

	measure := func(
		d RepoMapData,
		t wirecontract.TruthEnvelope,
		compactDetail bool,
		coalesceLists bool,
	) (wirecontract.ResponseEnvelope, RepoMapData, int, error) {
		tCopy := t
		omissions := buildRepoMapOmissions(
			d, origClusters, origHubs, hadWorktreeRoot, hadLanguages, compactDetail, coalesceLists,
		)
		tCopy.Omissions = omissions
		if len(omissions) > 0 {
			tCopy.Truncated = true
			if tCopy.Level != wirecontract.TruthLevelFallback {
				tCopy.Level = wirecontract.TruthLevelPartial
			}
		} else {
			tCopy.Truncated = false
		}

		// Converge ByteSize and EstimatedTokens against the serialized envelope length.
		var env wirecontract.ResponseEnvelope
		var rawLen int
		for i := 0; i < 4; i++ {
			payload, err := projectDataList(d, "hubs", parsedFields)
			if err != nil {
				return wirecontract.ResponseEnvelope{}, d, 0, err
			}
			env = wirecontract.ResponseEnvelope{Data: payload, Truth: &tCopy}
			raw, err := json.Marshal(env)
			if err != nil {
				return wirecontract.ResponseEnvelope{}, d, 0, fmt.Errorf("marshal repo map envelope: %w", err)
			}
			rawLen = len(raw)
			if d.ByteSize == rawLen && d.EstimatedTokens == rawLen/4 {
				return env, d, rawLen, nil
			}
			d.ByteSize = rawLen
			d.EstimatedTokens = rawLen / 4
		}
		return env, d, rawLen, nil
	}

	baseTruth := *truth
	env, finalData, size, err := measure(data, baseTruth, false, false)
	if err != nil {
		return wirecontract.ResponseEnvelope{}, finalData, false, err
	}

	for size > maxBytes && (len(data.Clusters) > 0 || len(data.Hubs) > 0) {
		if len(data.Hubs) > 0 && (len(data.Clusters) == 0 || (len(data.Hubs) > len(data.Clusters) && len(data.Hubs) > 3)) {
			data.Hubs = data.Hubs[:len(data.Hubs)-1]
		} else {
			data.Clusters = data.Clusters[:len(data.Clusters)-1]
		}
		env, finalData, size, err = measure(data, baseTruth, false, false)
		if err != nil {
			return wirecontract.ResponseEnvelope{}, finalData, true, err
		}
	}

	if size > maxBytes {
		data.WorktreeRoot = ""
		data.Languages = nil
		env, finalData, size, err = measure(data, baseTruth, false, false)
		if err != nil {
			return wirecontract.ResponseEnvelope{}, finalData, true, err
		}
	}

	if size > maxBytes {
		env, finalData, _, err = compactRepoMapTruthToBudget(data, baseTruth, maxBytes, measure)
		if err != nil {
			return wirecontract.ResponseEnvelope{}, finalData, true, err
		}
	}

	budgetCut := env.Truth != nil && len(env.Truth.Omissions) > 0
	return env, finalData, budgetCut, nil
}

func buildRepoMapOmissions(
	d RepoMapData,
	origClusters, origHubs int,
	hadWorktreeRoot, hadLanguages bool,
	compactDetail, coalesceLists bool,
) []wirecontract.TruthOmission {
	detail := "response_byte_budget"
	if compactDetail {
		detail = "omitted"
	}
	clustersDropped := len(d.Clusters) < origClusters
	hubsDropped := len(d.Hubs) < origHubs

	var omissions []wirecontract.TruthOmission
	if coalesceLists && clustersDropped && hubsDropped {
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "clusters,hubs",
			Detail:  detail,
			Total:   origClusters + origHubs,
		})
	} else {
		if clustersDropped {
			omissions = append(omissions, wirecontract.TruthOmission{
				Section: "clusters",
				Detail:  detail,
				Total:   origClusters,
			})
		}
		if hubsDropped {
			omissions = append(omissions, wirecontract.TruthOmission{
				Section: "hubs",
				Detail:  detail,
				Total:   origHubs,
			})
		}
	}

	droppedMeta := 0
	if hadWorktreeRoot && d.WorktreeRoot == "" {
		droppedMeta++
	}
	if hadLanguages && len(d.Languages) == 0 {
		droppedMeta++
	}
	if droppedMeta > 0 {
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "metadata",
			Detail:  detail,
			Total:   droppedMeta,
		})
	}
	return omissions
}

func compactRepoMapTruthToBudget(
	data RepoMapData,
	t wirecontract.TruthEnvelope,
	maxBytes int,
	measure func(RepoMapData, wirecontract.TruthEnvelope, bool, bool) (wirecontract.ResponseEnvelope, RepoMapData, int, error),
) (wirecontract.ResponseEnvelope, RepoMapData, int, error) {
	type step struct {
		mutate        func(*wirecontract.TruthEnvelope)
		compactDetail bool
		coalesceLists bool
	}
	steps := []step{
		{mutate: func(te *wirecontract.TruthEnvelope) { te.Reason = "trimmed to max_bytes" }},
		{mutate: func(te *wirecontract.TruthEnvelope) { te.Reason = "" }},
		{mutate: func(te *wirecontract.TruthEnvelope) { te.Freshness.Detail = "" }},
		{mutate: func(te *wirecontract.TruthEnvelope) { te.Freshness.ObservedAt = "" }},
		{coalesceLists: true},
		{compactDetail: true, coalesceLists: true},
		{mutate: func(te *wirecontract.TruthEnvelope) { te.Capability = "" }, compactDetail: true, coalesceLists: true},
		{mutate: func(te *wirecontract.TruthEnvelope) { te.Profile = "" }, compactDetail: true, coalesceLists: true},
		{mutate: func(te *wirecontract.TruthEnvelope) { te.Basis = "" }, compactDetail: true, coalesceLists: true},
	}

	var env wirecontract.ResponseEnvelope
	var finalData RepoMapData
	var size int
	var err error
	for _, st := range steps {
		if st.mutate != nil {
			st.mutate(&t)
		}
		env, finalData, size, err = measure(data, t, st.compactDetail, st.coalesceLists)
		if err != nil {
			return wirecontract.ResponseEnvelope{}, finalData, 0, err
		}
		if size <= maxBytes {
			return env, finalData, size, nil
		}
	}
	return env, finalData, size, nil
}
