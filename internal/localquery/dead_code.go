// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"fmt"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

// FindDeadCode returns dead-code candidates for the local worktree (or optional
// scope_prefix). Schema v1 databases stay on the heuristic SQL path capped at
// derived/fallback. Schema v2 databases evaluate exactdeadcode reachability and
// scope certification and promote to exact only when freshness is fresh, the
// scope is certified, output is untruncated, and offset == 0.
func (s *Service) FindDeadCode(
	ctx context.Context,
	req FindDeadCodeRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolFindDeadCode, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.findDeadCode(ctx, req)
	})
}

func (s *Service) findDeadCode(
	ctx context.Context,
	req FindDeadCodeRequest,
) (wirecontract.ResponseEnvelope, bool, error) {
	if s.reader == nil {
		return errorEnvelope(ToolFindDeadCode, wirecontract.ErrorCodeBackendUnavailable, "localsqlite reader is not configured", nil), false, nil
	}
	scopePrefix, err := validateAndNormalizeScopePrefix(req.ScopePrefix)
	if err != nil {
		return errorEnvelope(ToolFindDeadCode, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil), false, nil
	}
	if req.Limit == 0 {
		req.Limit = DefaultDeadCodeLimit
	}
	if req.Limit < 1 || req.Limit > MaxDeadCodeLimit {
		return errorEnvelope(
			ToolFindDeadCode,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("limit must be between 1 and %d", MaxDeadCodeLimit),
			nil,
		), false, nil
	}
	if req.Offset < 0 || req.Offset > MaxDeadCodeOffset {
		return errorEnvelope(
			ToolFindDeadCode,
			wirecontract.ErrorCodeInvalidArgument,
			fmt.Sprintf("offset must be between 0 and %d", MaxDeadCodeOffset),
			nil,
		), false, nil
	}
	parsedFields, err := validateAndParseFields(req.Fields)
	if err != nil {
		return errorEnvelope(ToolFindDeadCode, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil), false, nil
	}
	if envErr := s.validateRepoID(ctx, ToolFindDeadCode, req.RepoID); envErr != nil {
		return *envErr, false, nil
	}

	excluded := nonEmptyStrings(req.ExcludeDecoratedWith)

	freshness, status, envErr, err := s.readFreshnessAndStatus(ctx, ToolFindDeadCode)
	if err != nil {
		return envErr, false, err
	}

	if status.SchemaVersion < 2 {
		return s.findDeadCodeV1(ctx, req, scopePrefix, excluded, parsedFields, freshness, status)
	}
	return s.findDeadCodeV2(ctx, req, scopePrefix, excluded, parsedFields, freshness, status)
}

func (s *Service) findDeadCodeV1(
	ctx context.Context,
	req FindDeadCodeRequest,
	scopePrefix string,
	excluded []string,
	parsedFields [][]string,
	freshness wirecontract.TruthFreshness,
	status localsqlite.IndexStatus,
) (wirecontract.ResponseEnvelope, bool, error) {
	deadRes, err := s.reader.FindDeadCode(ctx, localsqlite.DeadCodeQuery{
		ScopePrefix:          scopePrefix,
		ExcludeDecoratedWith: excluded,
		Limit:                req.Limit,
		Offset:               req.Offset,
	})
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindDeadCode, "find_dead_code", err)
		return env, false, wrapped
	}

	items := deadRes.Items
	total := deadRes.Total
	var evidence extractorEvidence
	for _, item := range items {
		evidence.add(item.Extractor)
	}
	eff := evidence.effective(status.Extractors)
	basis := evidence.basis(status.Extractors)
	level := wirecontract.TruthLevelDerived
	if isDeadCodeFreshnessFallback(freshness.State) {
		level = wirecontract.TruthLevelFallback
	}
	reason := fmt.Sprintf(
		"items produced by heuristic SQL (%s); static dead-code candidates cannot rule out dynamic dispatch; blind spots: %s%s",
		describeCallGraphBasis(eff),
		deadCodeBlindSpotSummary,
		freshnessReasonSuffix(freshness),
	)
	truth := newTruthEnvelope(ToolFindDeadCode, level, basis, freshness, reason)

	nextOff, truncated := nextOffsetPtr(req.Offset, len(items), total)
	data := DeadCodeData{
		Store:                StoreKindSQLite,
		ScopePrefix:          scopePrefix,
		ExcludeDecoratedWith: excluded,
		Items:                nonNilSymbols(items),
		Count:                len(items),
		Total:                total,
		Limit:                req.Limit,
		Offset:               req.Offset,
		Truncated:            truncated,
		NextOffset:           nextOff,
	}
	projected, err := projectDataList(data, "items", parsedFields)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindDeadCode, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}

func (s *Service) findDeadCodeV2(
	ctx context.Context,
	req FindDeadCodeRequest,
	scopePrefix string,
	excluded []string,
	parsedFields [][]string,
	freshness wirecontract.TruthFreshness,
	status localsqlite.IndexStatus,
) (wirecontract.ResponseEnvelope, bool, error) {
	snap, err := s.reader.LoadDeadCodeSnapshot(ctx)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindDeadCode, "load_dead_code_snapshot", err)
		return env, false, wrapped
	}

	evalOpts := exactdeadcode.Options{
		ScopePrefix:      scopePrefix,
		ExcludeDecorated: excluded,
		Limit:            req.Limit,
		Offset:           req.Offset,
		CandidateScanCap: 0,
		MaxBytes:         0,
	}

	// Evaluate without SDK MaxBytes so large uncertified scopes with thousands
	// of blockers can cap ObservedBlockers before enforcing deadCodeReportMaxBytes,
	// and so internal byte-budget cuts are distinguished cleanly from plain
	// caller pagination (offset/limit).
	report := exactdeadcode.Evaluate(snap, evalOpts)
	goOnly := isGoOnlyNonEmptyScope(snap, scopePrefix, exactdeadcode.Certification{
		Coverage:         report.Analysis.Coverage,
		ObservedBlockers: report.Analysis.ObservedBlockers,
	})
	totalBlockers := len(report.Analysis.ObservedBlockers)
	blockersCapped := totalBlockers > maxDeadCodeObservedBlockers
	if blockersCapped {
		report.Analysis.ObservedBlockers = capObservedBlockers(report.Analysis.ObservedBlockers, maxDeadCodeObservedBlockers)
	}

	if goOnly {
		var budgetCut deadCodeBudgetCut
		report, budgetCut = enforceCappedReportMaxBytes(report, deadCodeReportMaxBytes)
		return s.buildExactDeadCodeV2Response(req, scopePrefix, excluded, parsedFields, freshness, snap, report, budgetCut, blockersCapped, totalBlockers)
	}
	return s.buildHeuristicDeadCodeV2Response(ctx, req, scopePrefix, excluded, parsedFields, freshness, status, report, blockersCapped, totalBlockers)
}

func (s *Service) buildExactDeadCodeV2Response(
	req FindDeadCodeRequest,
	scopePrefix string,
	excluded []string,
	parsedFields [][]string,
	freshness wirecontract.TruthFreshness,
	snap exactdeadcode.Snapshot,
	report exactdeadcode.Report,
	budgetCut deadCodeBudgetCut,
	blockersCapped bool,
	totalBlockers int,
) (wirecontract.ResponseEnvelope, bool, error) {
	items := projectDeadCandidates(report.Dead, snap)
	total := report.TotalDead
	nextOff, pageTruncated := nextOffsetPtr(req.Offset, len(items), total)
	truncated := report.Truncated || pageTruncated

	analysis := report.Analysis
	certifiedExact := freshness.State == wirecontract.FreshnessFresh &&
		report.Analysis.ExactnessCertified &&
		!truncated &&
		req.Offset == 0

	var level wirecontract.TruthLevel
	switch {
	case isDeadCodeFreshnessFallback(freshness.State):
		level = wirecontract.TruthLevelFallback
		analysis.ExactnessCertified = false
	case budgetCut.any():
		level = wirecontract.TruthLevelPartial
		analysis.ExactnessCertified = false
	case certifiedExact:
		level = wirecontract.TruthLevelExact
		analysis.ExactnessCertified = true
	default:
		level = wirecontract.TruthLevelDerived
		analysis.ExactnessCertified = false
	}

	basis := mapExactDeadCodeBasis(report.Truth.Basis)
	reason := buildExactDeadCodeReason(level, report.Truth.Reason, truncated, req.Offset, freshness)
	truth := newTruthEnvelope(ToolFindDeadCode, level, basis, freshness, reason)
	if budgetCut.any() {
		truth.Truncated = true
		if budgetCut.deadTrimmed {
			truth.Omissions = append(truth.Omissions, wirecontract.TruthOmission{
				Section: "items",
				Detail:  "dead_code_report_byte_budget",
				Total:   total,
			})
		}
		if budgetCut.testOnlyTrimmed {
			truth.Omissions = append(truth.Omissions, wirecontract.TruthOmission{
				Section: "test_only_consumers",
				Detail:  "dead_code_report_byte_budget",
				Total:   report.TotalTestOnly,
			})
		}
		if budgetCut.suppressedTrimmed {
			supTotal := budgetCut.origSuppressed
			if budgetCut.suppressedPreCapped {
				supTotal = 0
			}
			truth.Omissions = append(truth.Omissions, wirecontract.TruthOmission{
				Section: "suppressed",
				Detail:  "dead_code_report_byte_budget",
				Total:   supTotal,
			})
		}
	}
	if blockersCapped {
		truth.Omissions = append(truth.Omissions, wirecontract.TruthOmission{
			Section: "analysis.observed_blockers",
			Detail:  "blocker_sample_cap",
			Total:   totalBlockers,
		})
	}

	data := DeadCodeData{
		Store:                StoreKindSQLite,
		ScopePrefix:          scopePrefix,
		ExcludeDecoratedWith: excluded,
		Items:                nonNilSymbols(items),
		Count:                len(items),
		Total:                total,
		Limit:                req.Limit,
		Offset:               req.Offset,
		Truncated:            truncated,
		NextOffset:           nextOff,
		TestOnlyConsumers:    report.TestOnlyConsumers,
		TotalTestOnly:        report.TotalTestOnly,
		Suppressed:           report.Suppressed,
		SuppressedTruncated:  report.SuppressedTruncated,
		Analysis:             &analysis,
	}
	projected, err := projectDataList(data, "items", parsedFields)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindDeadCode, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}

func (s *Service) buildHeuristicDeadCodeV2Response(
	ctx context.Context,
	req FindDeadCodeRequest,
	scopePrefix string,
	excluded []string,
	parsedFields [][]string,
	freshness wirecontract.TruthFreshness,
	status localsqlite.IndexStatus,
	report exactdeadcode.Report,
	blockersCapped bool,
	totalBlockers int,
) (wirecontract.ResponseEnvelope, bool, error) {
	deadRes, err := s.reader.FindDeadCode(ctx, localsqlite.DeadCodeQuery{
		ScopePrefix:          scopePrefix,
		ExcludeDecoratedWith: excluded,
		Limit:                req.Limit,
		Offset:               req.Offset,
	})
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindDeadCode, "find_dead_code", err)
		return env, false, wrapped
	}

	items := deadRes.Items
	total := deadRes.Total
	var evidence extractorEvidence
	for _, item := range items {
		evidence.add(item.Extractor)
	}
	eff := evidence.effective(status.Extractors)
	basis := evidence.basis(status.Extractors)

	level := wirecontract.TruthLevelDerived
	if isDeadCodeFreshnessFallback(freshness.State) {
		level = wirecontract.TruthLevelFallback
	}

	analysis := report.Analysis
	analysis.ExactnessCertified = false

	var parts []string
	parts = append(parts, fmt.Sprintf(
		"items produced by heuristic SQL (%s); blind spots: %s",
		describeCallGraphBasis(eff),
		deadCodeBlindSpotSummary,
	))
	if deadRes.SymbolRootsExcluded > 0 {
		parts = append(parts, fmt.Sprintf("excluded %d symbol_roots candidate(s)", deadRes.SymbolRootsExcluded))
	}
	if r := strings.TrimSpace(report.Truth.Reason); r != "" {
		parts = append(parts, "exactdeadcode certification: "+r)
	}
	reason := strings.Join(parts, "; ") + freshnessReasonSuffix(freshness)
	truth := newTruthEnvelope(ToolFindDeadCode, level, basis, freshness, reason)
	if blockersCapped {
		truth.Omissions = append(truth.Omissions, wirecontract.TruthOmission{
			Section: "analysis.observed_blockers",
			Detail:  "blocker_sample_cap",
			Total:   totalBlockers,
		})
	}

	nextOff, truncated := nextOffsetPtr(req.Offset, len(items), total)
	data := DeadCodeData{
		Store:                StoreKindSQLite,
		ScopePrefix:          scopePrefix,
		ExcludeDecoratedWith: excluded,
		Items:                nonNilSymbols(items),
		Count:                len(items),
		Total:                total,
		Limit:                req.Limit,
		Offset:               req.Offset,
		Truncated:            truncated,
		NextOffset:           nextOff,
		Analysis:             &analysis,
	}
	projected, err := projectDataList(data, "items", parsedFields)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolFindDeadCode, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}
