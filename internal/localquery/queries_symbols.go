// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

// FindSymbol executes the schema-compatible local find_symbol query.
func (s *Service) FindSymbol(
	ctx context.Context,
	req FindSymbolRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolFindSymbol, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.findSymbol(ctx, req)
	})
}

func (s *Service) findSymbol(
	ctx context.Context,
	req FindSymbolRequest,
) (wirecontract.ResponseEnvelope, bool, error) {
	if s.reader == nil {
		return errorEnvelope(ToolFindSymbol, wirecontract.ErrorCodeBackendUnavailable, "localsqlite reader is not configured", nil), false, nil
	}
	normalized, parsedFields, errEnv := s.validateFindSymbolRequest(ctx, req)
	if errEnv != nil {
		return *errEnv, false, nil
	}

	entityTypes := mergeEntityTypes(normalized.EntityType, normalized.EntityTypes)
	items, total, err := s.reader.FindSymbols(ctx, localsqlite.SymbolQuery{
		Symbol:      normalized.Symbol,
		MatchMode:   normalized.MatchMode,
		EntityTypes: entityTypes,
		Language:    strings.TrimSpace(normalized.Language),
		Limit:       normalized.Limit,
		Offset:      normalized.Offset,
	})
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindSymbol, "find_symbols", err)
		return env, false, wrapped
	}

	freshness, status, envErr, err := s.readFreshnessAndStatus(ctx, ToolFindSymbol)
	if err != nil {
		return envErr, false, err
	}

	var evidence extractorEvidence
	for _, item := range items {
		evidence.add(item.Extractor)
	}
	eff := evidence.effective(status.Extractors)
	basis := evidence.basis(status.Extractors)

	nextOff, truncated := nextOffsetPtr(normalized.Offset, len(items), total)
	fullResultSet := isFullResultSet(normalized.Offset, len(items), total, truncated)

	level := wirecontract.TruthLevelDerived
	if isFreshnessStaleOrUnavailable(freshness.State) {
		level = wirecontract.TruthLevelFallback
	} else if fullResultSet && s.isFindSymbolExactProven(items, status) {
		level = wirecontract.TruthLevelExact
	}
	reason := describeSymbolBasis(eff, level == wirecontract.TruthLevelExact) + freshnessReasonSuffix(freshness)
	truth := newTruthEnvelope(ToolFindSymbol, level, basis, freshness, reason)

	data := FindSymbolData{
		Store:      StoreKindSQLite,
		Symbol:     normalized.Symbol,
		MatchMode:  normalized.MatchMode,
		Items:      nonNilSymbols(items),
		Count:      len(items),
		Total:      total,
		Limit:      normalized.Limit,
		Offset:     normalized.Offset,
		Truncated:  truncated,
		NextOffset: nextOff,
	}
	projected, err := projectDataList(data, "items", parsedFields)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindSymbol, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}

func (s *Service) validateFindSymbolRequest(
	ctx context.Context,
	req FindSymbolRequest,
) (FindSymbolRequest, [][]string, *wirecontract.ResponseEnvelope) {
	req.Symbol = strings.TrimSpace(req.Symbol)
	if req.Symbol == "" {
		env := errorEnvelope(ToolFindSymbol, wirecontract.ErrorCodeInvalidArgument, "symbol is required", nil)
		return req, nil, &env
	}
	req.MatchMode = strings.TrimSpace(req.MatchMode)
	if req.MatchMode == "" {
		req.MatchMode = "exact"
	}
	if req.MatchMode != "exact" && req.MatchMode != "fuzzy" {
		env := errorEnvelope(ToolFindSymbol, wirecontract.ErrorCodeInvalidArgument, "match_mode must be 'exact' or 'fuzzy'", nil)
		return req, nil, &env
	}
	if req.Limit == 0 {
		req.Limit = DefaultFindSymbolLimit
	}
	if req.Limit < 1 || req.Limit > MaxFindSymbolLimit {
		env := errorEnvelope(
			ToolFindSymbol,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("limit must be between 1 and %d", MaxFindSymbolLimit),
			nil,
		)
		return req, nil, &env
	}
	if req.Offset < 0 || req.Offset > MaxStandardOffset {
		env := errorEnvelope(
			ToolFindSymbol,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("offset must be between 0 and %d", MaxStandardOffset),
			nil,
		)
		return req, nil, &env
	}
	parsedFields, err := validateAndParseFields(req.Fields)
	if err != nil {
		env := errorEnvelope(ToolFindSymbol, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return req, nil, &env
	}
	if envErr := s.validateRepoID(ctx, ToolFindSymbol, req.RepoID); envErr != nil {
		return req, nil, envErr
	}
	return req, parsedFields, nil
}

// GetCallers returns bounded upstream callers for a symbol or entity_id.
func (s *Service) GetCallers(
	ctx context.Context,
	req TraversalRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolGetCallers, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.runTraversal(ctx, ToolGetCallers, "callers", req)
	})
}

// GetCallees returns bounded downstream callees for a symbol or entity_id.
func (s *Service) GetCallees(
	ctx context.Context,
	req TraversalRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolGetCallees, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.runTraversal(ctx, ToolGetCallees, "callees", req)
	})
}

func (s *Service) runTraversal(
	ctx context.Context,
	toolName string,
	direction string,
	req TraversalRequest,
) (wirecontract.ResponseEnvelope, bool, error) {
	if s.reader == nil {
		return errorEnvelope(toolName, wirecontract.ErrorCodeBackendUnavailable, "localsqlite reader is not configured", nil), false, nil
	}
	entityID, normalized, parsedFields, errEnv := s.validateTraversalRequest(ctx, toolName, req)
	if errEnv != nil {
		return *errEnv, false, nil
	}

	targetUID, targetSym, resolveEnv, err := s.resolveSymbolSelector(ctx, toolName, "target", entityID, normalized.Symbol)
	if err != nil {
		return resolveEnv, false, err
	}
	if resolveEnv.Error != nil {
		return resolveEnv, false, nil
	}

	var hits []localsqlite.TraversalHit
	var total int
	if direction == "callers" {
		hits, total, err = s.reader.GetCallers(ctx, targetUID, normalized.MaxDepth, normalized.Limit, normalized.Offset)
	} else {
		hits, total, err = s.reader.GetCallees(ctx, targetUID, normalized.MaxDepth, normalized.Limit, normalized.Offset)
	}
	if err != nil {
		env, wrapped := storeErrorEnvelope(toolName, direction, err)
		return env, false, wrapped
	}

	freshness, status, envErr, err := s.readFreshnessAndStatus(ctx, toolName)
	if err != nil {
		return envErr, false, err
	}

	var evidence extractorEvidence
	if targetSym != nil {
		evidence.add(targetSym.Extractor)
	}
	for _, h := range hits {
		evidence.add(h.Symbol.Extractor)
		if h.AllHopsSCIP || strings.TrimSpace(h.ResolutionMethod) == localsqlite.ResolutionSCIP {
			evidence.add(localsqlite.ExtractorSCIP)
		}
	}
	nextOff, truncated := nextOffsetPtr(normalized.Offset, len(hits), total)
	fullResultSet := isFullResultSet(normalized.Offset, len(hits), total, truncated)
	scipExact := fullResultSet && ((len(hits) > 0 && allHitsSCIP(hits)) || (total == 0 && status.AllFilesSCIPCovered))
	if scipExact {
		evidence.add(localsqlite.ExtractorSCIP)
	}
	eff := evidence.effective(status.Extractors)
	basis := evidence.basis(status.Extractors)
	level := wirecontract.TruthLevelDerived
	reason := fmt.Sprintf(
		"%s traversal derived from %s%s",
		direction,
		describeCallGraphBasis(eff),
		freshnessReasonSuffix(freshness),
	)
	if isFreshnessStaleOrUnavailable(freshness.State) {
		level = wirecontract.TruthLevelFallback
	} else if scipExact {
		level = wirecontract.TruthLevelExact
		basis = wirecontract.TruthBasisSemanticFacts
		reason = fmt.Sprintf("%s traversal proven by SCIP compiler-exact call-graph edges", direction)
	}
	truth := newTruthEnvelope(toolName, level, basis, freshness, reason)

	data := TraversalData{
		Store:      StoreKindSQLite,
		Direction:  direction,
		TargetUID:  targetUID,
		Target:     targetSym,
		MaxDepth:   normalized.MaxDepth,
		Items:      nonNilHits(hits),
		Count:      len(hits),
		Total:      total,
		Limit:      normalized.Limit,
		Offset:     normalized.Offset,
		Truncated:  truncated,
		NextOffset: nextOff,
	}
	projected, err := projectDataList(data, "items", parsedFields)
	if err != nil {
		env, wrapped := storeErrorEnvelope(toolName, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}

func (s *Service) validateTraversalRequest(
	ctx context.Context,
	toolName string,
	req TraversalRequest,
) (string, TraversalRequest, [][]string, *wirecontract.ResponseEnvelope) {
	entityID := strings.TrimSpace(req.EntityID)
	uidAlias := strings.TrimSpace(req.UID)
	if entityID != "" && uidAlias != "" && entityID != uidAlias {
		env := errorEnvelope(toolName, wirecontract.ErrorCodeInvalidArgument, "entity_id and uid must match when both are provided", nil)
		return "", req, nil, &env
	}
	if entityID == "" {
		entityID = uidAlias
	}
	if entityID == "" && strings.TrimSpace(req.Symbol) == "" {
		env := errorEnvelope(toolName, wirecontract.ErrorCodeInvalidArgument, "symbol or entity_id is required", nil)
		return "", req, nil, &env
	}
	if req.MaxDepth == 0 {
		req.MaxDepth = DefaultTraversalMaxDepth
	}
	if req.MaxDepth < 1 || req.MaxDepth > MaxTraversalDepth {
		env := errorEnvelope(
			toolName,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("max_depth must be between 1 and %d", MaxTraversalDepth),
			nil,
		)
		return "", req, nil, &env
	}
	if req.Limit == 0 {
		req.Limit = DefaultTraversalLimit
	}
	if req.Limit < 1 || req.Limit > MaxTraversalLimit {
		env := errorEnvelope(
			toolName,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("limit must be between 1 and %d", MaxTraversalLimit),
			nil,
		)
		return "", req, nil, &env
	}
	if req.Offset < 0 || req.Offset > MaxStandardOffset {
		env := errorEnvelope(
			toolName,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("offset must be between 0 and %d", MaxStandardOffset),
			nil,
		)
		return "", req, nil, &env
	}
	parsedFields, err := validateAndParseFields(req.Fields)
	if err != nil {
		env := errorEnvelope(toolName, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return "", req, nil, &env
	}
	if envErr := s.validateRepoID(ctx, toolName, req.RepoID); envErr != nil {
		return "", req, nil, envErr
	}
	return entityID, req, parsedFields, nil
}

func (s *Service) readFreshnessAndStatus(
	ctx context.Context,
	toolName string,
) (wirecontract.TruthFreshness, localsqlite.IndexStatus, wirecontract.ResponseEnvelope, error) {
	status, err := s.reader.Status(ctx)
	if err != nil {
		env, wrapped := storeErrorEnvelope(toolName, "status", err)
		return wirecontract.TruthFreshness{}, localsqlite.IndexStatus{}, env, wrapped
	}
	report, err := s.reader.CheckFreshness(ctx, s.worktreeRoot())
	if err != nil {
		env, wrapped := storeErrorEnvelope(toolName, "check_freshness", err)
		return wirecontract.TruthFreshness{}, status, env, wrapped
	}
	return buildTruthFreshness(report, s.now()), status, wirecontract.ResponseEnvelope{}, nil
}

func (s *Service) resolveSymbolSelector(
	ctx context.Context,
	toolName string,
	role string,
	entityID string,
	symbolName string,
) (string, *localsqlite.SymbolRecord, wirecontract.ResponseEnvelope, error) {
	if trimmed := strings.TrimSpace(entityID); trimmed != "" {
		return trimmed, nil, wirecontract.ResponseEnvelope{}, nil
	}
	name := strings.TrimSpace(symbolName)
	matches, total, err := s.reader.FindSymbols(ctx, localsqlite.SymbolQuery{
		Symbol:    name,
		MatchMode: "exact",
		Limit:     ambiguousCandidateSampleLimit,
		Offset:    0,
	})
	if err != nil {
		env, wrapped := storeErrorEnvelope(toolName, "resolve_"+role, err)
		return "", nil, env, wrapped
	}
	if len(matches) == 0 {
		return "", nil, errorEnvelope(
			toolName,
			wirecontract.ErrorCodeNotFound,
			fmt.Sprintf("%s symbol %q not found in local SQLite index", role, name),
			map[string]any{"symbol": name, "role": role},
		), nil
	}
	if len(matches) > 1 || total > 1 {
		candidates := make([]map[string]any, 0, len(matches))
		for _, m := range matches {
			candidates = append(candidates, map[string]any{
				"entity_id":  m.UID,
				"qualified":  m.Qualified,
				"path":       m.Path,
				"start_line": m.StartLine,
				"kind":       m.Kind,
			})
		}
		return "", nil, errorEnvelope(
			toolName,
			wirecontract.ErrorCodeAmbiguous,
			fmt.Sprintf("%s symbol %q matched %d definitions; pass an explicit entity_id", role, name, max(len(matches), total)),
			map[string]any{"symbol": name, "role": role, "candidates": candidates},
		), nil
	}
	sym := matches[0]
	return sym.UID, &sym, wirecontract.ResponseEnvelope{}, nil
}

func (s *Service) validateRepoID(ctx context.Context, toolName string, repoID string) *wirecontract.ResponseEnvelope {
	trimmed := strings.TrimSpace(repoID)
	if trimmed == "" {
		return nil
	}
	root := strings.TrimSpace(s.worktreeRoot())
	if s.cfg.RepoID != "" && trimmed == strings.TrimSpace(s.cfg.RepoID) {
		return nil
	}
	if root != "" {
		cleanRoot := filepath.Clean(root)
		if trimmed == root || filepath.Clean(trimmed) == cleanRoot {
			return nil
		}
		base := filepath.Base(cleanRoot)
		if base != "" && base != "." && base != string(filepath.Separator) && trimmed == base {
			return nil
		}
	}
	if s.reader != nil {
		if status, err := s.reader.Status(ctx); err == nil {
			if status.WorktreeID != "" && trimmed == status.WorktreeID {
				return nil
			}
			if status.WorktreeRoot != "" && filepath.Clean(trimmed) == filepath.Clean(status.WorktreeRoot) {
				return nil
			}
		}
	}
	env := errorEnvelope(
		toolName,
		wirecontract.ErrorCodeInvalidArgument,
		fmt.Sprintf("repo_id %q does not match the local indexed worktree", trimmed),
		map[string]any{"repo_id": trimmed},
	)
	return &env
}

func mergeEntityTypes(single string, many []string) []string {
	var merged []string
	if s := strings.TrimSpace(single); s != "" {
		merged = append(merged, s)
	}
	for _, item := range many {
		if s := strings.TrimSpace(item); s != "" {
			merged = append(merged, s)
		}
	}
	return uniqueSortedStrings(merged)
}

func uniqueSortedStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	sort.Strings(out)
	return out
}

func nonEmptyStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func nonNilSymbols(in []localsqlite.SymbolRecord) []localsqlite.SymbolRecord {
	if in == nil {
		return []localsqlite.SymbolRecord{}
	}
	return in
}

func nonNilHits(in []localsqlite.TraversalHit) []localsqlite.TraversalHit {
	if in == nil {
		return []localsqlite.TraversalHit{}
	}
	return in
}

func nonNilChains(in []localsqlite.CallChain) []localsqlite.CallChain {
	if in == nil {
		return []localsqlite.CallChain{}
	}
	return in
}
