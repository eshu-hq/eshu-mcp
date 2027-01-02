// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"fmt"
	"strings"

	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

// FindFunctionCallChain finds bounded call chains between two symbols in the local worktree.
func (s *Service) FindFunctionCallChain(
	ctx context.Context,
	req FindFunctionCallChainRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolFindFunctionCallChain, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.findFunctionCallChain(ctx, req)
	})
}

func (s *Service) findFunctionCallChain(
	ctx context.Context,
	req FindFunctionCallChainRequest,
) (wirecontract.ResponseEnvelope, bool, error) {
	if s.reader == nil {
		return errorEnvelope(ToolFindFunctionCallChain, wirecontract.ErrorCodeBackendUnavailable, "localsqlite reader is not configured", nil), false, nil
	}
	normalized, parsedFields, errEnv := s.validateCallChainRequest(ctx, req)
	if errEnv != nil {
		return *errEnv, false, nil
	}

	startUID, startSym, resolveEnv, err := s.resolveSymbolSelector(ctx, ToolFindFunctionCallChain, "start", normalized.StartEntityID, normalized.Start)
	if err != nil {
		return resolveEnv, false, err
	}
	if resolveEnv.Error != nil {
		return resolveEnv, false, nil
	}

	endUID, endSym, resolveEnv, err := s.resolveSymbolSelector(ctx, ToolFindFunctionCallChain, "end", normalized.EndEntityID, normalized.End)
	if err != nil {
		return resolveEnv, false, err
	}
	if resolveEnv.Error != nil {
		return resolveEnv, false, nil
	}

	chainRes, err := s.reader.FindCallChains(ctx, startUID, endUID, normalized.MaxDepth, normalized.Limit, normalized.Offset)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindFunctionCallChain, "find_call_chains", err)
		return env, false, wrapped
	}
	chains := chainRes.Chains
	total := chainRes.Total

	freshness, status, envErr, err := s.readFreshnessAndStatus(ctx, ToolFindFunctionCallChain)
	if err != nil {
		return envErr, false, err
	}

	var evidence extractorEvidence
	if startSym != nil {
		evidence.add(startSym.Extractor)
	}
	if endSym != nil {
		evidence.add(endSym.Extractor)
	}
	for _, ch := range chains {
		for _, node := range ch.Nodes {
			evidence.add(node.Extractor)
		}
		for _, m := range ch.ResolutionMethods {
			evidence.addEdgeResolution(m, false)
		}
	}
	nextOff, pageTruncated := nextOffsetPtr(normalized.Offset, len(chains), total)
	truncated := pageTruncated || chainRes.WalkTruncated
	fullResultSet := isFullResultSet(normalized.Offset, len(chains), total, truncated)
	scipExact := fullResultSet && !hasUnindexedFiles(status) && allChainsSCIP(chains)
	eff := evidence.effective(status.Extractors)
	basis := evidence.basis(status.Extractors)
	walkCapSuffix := ""
	if chainRes.WalkTruncated {
		walkCapSuffix = "; call-chain search reached CTE walk limit; additional paths may exist"
	}
	level := wirecontract.TruthLevelDerived
	reason := fmt.Sprintf(
		"call chains derived from %s%s%s%s",
		describeCallGraphBasis(eff),
		unindexedCoverageReasonSuffix(status),
		walkCapSuffix,
		freshnessReasonSuffix(freshness),
	)
	if isFreshnessStaleOrUnavailable(freshness.State) {
		level = wirecontract.TruthLevelFallback
	} else if chainRes.WalkTruncated {
		level = wirecontract.TruthLevelPartial
	} else if scipExact {
		level = wirecontract.TruthLevelExact
		basis = wirecontract.TruthBasisSemanticFacts
		reason = "call chains proven by SCIP compiler-exact call-graph edges"
	}
	truth := newTruthEnvelope(ToolFindFunctionCallChain, level, basis, freshness, reason)
	if omissions := findSymbolCoverageOmissions(status); len(omissions) > 0 {
		truth.Omissions = omissions
	}
	if chainRes.WalkTruncated {
		truth.Truncated = true
		truth.Omissions = append(truth.Omissions, wirecontract.TruthOmission{
			Section: "chains",
			Detail:  "cte_walk_limit",
			Total:   chainRes.WalkRows,
		})
	}

	data := CallChainData{
		Store:      StoreKindSQLite,
		StartUID:   startUID,
		EndUID:     endUID,
		MaxDepth:   normalized.MaxDepth,
		Chains:     normalizeCallChainsForWire(chains),
		Count:      len(chains),
		Total:      total,
		Limit:      normalized.Limit,
		Offset:     normalized.Offset,
		Truncated:  truncated,
		NextOffset: nextOff,
	}
	projected, err := projectDataList(data, "chains", parsedFields)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindFunctionCallChain, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}

func (s *Service) validateCallChainRequest(
	ctx context.Context,
	req FindFunctionCallChainRequest,
) (FindFunctionCallChainRequest, [][]string, *wirecontract.ResponseEnvelope) {
	if req.CrossRepo {
		env := errorEnvelope(ToolFindFunctionCallChain, wirecontract.ErrorCodeInvalidArgument, "cross_repo is not supported in local single-worktree mode", nil)
		return req, nil, &env
	}
	if strings.TrimSpace(req.StartRepoID) != "" {
		env := errorEnvelope(ToolFindFunctionCallChain, wirecontract.ErrorCodeInvalidArgument, "start_repo_id is not supported in local single-worktree mode", nil)
		return req, nil, &env
	}
	if strings.TrimSpace(req.EndRepoID) != "" {
		env := errorEnvelope(ToolFindFunctionCallChain, wirecontract.ErrorCodeInvalidArgument, "end_repo_id is not supported in local single-worktree mode", nil)
		return req, nil, &env
	}
	if strings.TrimSpace(req.Start) == "" && strings.TrimSpace(req.StartEntityID) == "" {
		env := errorEnvelope(ToolFindFunctionCallChain, wirecontract.ErrorCodeInvalidArgument, "start or start_entity_id is required", nil)
		return req, nil, &env
	}
	if strings.TrimSpace(req.End) == "" && strings.TrimSpace(req.EndEntityID) == "" {
		env := errorEnvelope(ToolFindFunctionCallChain, wirecontract.ErrorCodeInvalidArgument, "end or end_entity_id is required", nil)
		return req, nil, &env
	}
	if req.MaxDepth == 0 {
		req.MaxDepth = DefaultCallChainMaxDepth
	}
	if req.MaxDepth < 1 || req.MaxDepth > MaxCallChainDepth {
		env := errorEnvelope(
			ToolFindFunctionCallChain,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("max_depth must be between 1 and %d", MaxCallChainDepth),
			nil,
		)
		return req, nil, &env
	}
	if req.Limit == 0 {
		req.Limit = DefaultCallChainLimit
	}
	if req.Limit < 1 || req.Limit > MaxCallChainLimit {
		env := errorEnvelope(
			ToolFindFunctionCallChain,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("limit must be between 1 and %d", MaxCallChainLimit),
			nil,
		)
		return req, nil, &env
	}
	if req.Offset < 0 || req.Offset > MaxCallChainOffset {
		env := errorEnvelope(
			ToolFindFunctionCallChain,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("offset must be between 0 and %d", MaxCallChainOffset),
			nil,
		)
		return req, nil, &env
	}
	parsedFields, err := validateAndParseFields(req.Fields)
	if err != nil {
		env := errorEnvelope(ToolFindFunctionCallChain, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return req, nil, &env
	}
	if envErr := s.validateRepoID(ctx, ToolFindFunctionCallChain, req.RepoID); envErr != nil {
		return req, nil, envErr
	}
	return req, parsedFields, nil
}

// GetIndexStatus returns live SQLite index health, freshness, and query metrics.
func (s *Service) GetIndexStatus(
	ctx context.Context,
	req GetIndexStatusRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolGetIndexStatus, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.getIndexStatus(ctx, req)
	})
}

func (s *Service) getIndexStatus(
	ctx context.Context,
	req GetIndexStatusRequest,
) (wirecontract.ResponseEnvelope, bool, error) {
	if s.reader == nil {
		return errorEnvelope(ToolGetIndexStatus, wirecontract.ErrorCodeBackendUnavailable, "localsqlite reader is not configured", nil), false, nil
	}
	parsedFields, err := validateAndParseFields(req.Fields)
	if err != nil {
		return errorEnvelope(ToolGetIndexStatus, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil), false, nil
	}

	status, err := s.reader.Status(ctx)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolGetIndexStatus, "status", err)
		return env, false, wrapped
	}
	if status.Store == "" {
		status.Store = StoreKindSQLite
	}

	report, err := s.reader.CheckFreshness(ctx, s.worktreeRoot())
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolGetIndexStatus, "check_freshness", err)
		return env, false, wrapped
	}
	freshness := buildTruthFreshness(report, s.now())
	truth := newTruthEnvelope(
		ToolGetIndexStatus,
		wirecontract.TruthLevelDerived,
		wirecontract.TruthBasisRuntimeState,
		freshness,
		"local SQLite index runtime state and counters"+freshnessReasonSuffix(freshness),
	)

	data := IndexStatusData{
		Store:        StoreKindSQLite,
		Status:       status,
		Freshness:    report,
		QueryMetrics: s.metrics.snapshot(),
	}
	projected, err := projectDataObject(data, parsedFields, "store")
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolGetIndexStatus, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}
