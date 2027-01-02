// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
)

// DetectChanges computes the 1-call git-diff blast radius: changed files,
// enclosing modified symbols, bounded upstream production callers, affected
// tests, and deterministic risk scoring.
func (s *Service) DetectChanges(
	ctx context.Context,
	req DetectChangesRequest,
) (wirecontract.ResponseEnvelope, error) {
	return s.observe(ToolDetectChanges, func() (wirecontract.ResponseEnvelope, bool, error) {
		return s.detectChanges(ctx, req)
	})
}

func (s *Service) detectChanges(
	ctx context.Context,
	req DetectChangesRequest,
) (wirecontract.ResponseEnvelope, bool, error) {
	if s.reader == nil {
		return errorEnvelope(ToolDetectChanges, wirecontract.ErrorCodeBackendUnavailable, "localsqlite reader is not configured", nil), false, nil
	}
	normalized, parsedFields, errEnv := s.validateDetectChangesRequest(ctx, req)
	if errEnv != nil {
		return *errEnv, false, nil
	}

	changedFiles, err := collectChangedFiles(
		ctx,
		s.gitRunner,
		s.worktreeRoot(),
		normalized.BaseRef,
		normalized.Staged,
		normalized.IncludeUntracked,
	)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolDetectChanges, "git_diff", err)
		return env, false, wrapped
	}

	freshness, status, envErr, err := s.readFreshnessAndStatus(ctx, ToolDetectChanges)
	if err != nil {
		return envErr, false, err
	}

	allSymbols, err := s.collectChangedSymbols(ctx, changedFiles)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolDetectChanges, "symbols_by_file_ranges", err)
		return env, false, wrapped
	}

	pageSymbols, totalSymbols, nextOff, truncated := paginateSymbols(allSymbols, normalized.Offset, normalized.Limit)
	impacts, affectedTests, summary, evidence, callerTrunc, err := s.buildChangeImpacts(
		ctx,
		changedFiles,
		allSymbols,
		pageSymbols,
		normalized.MaxDepth,
		normalized.MaxCallersPerSymbol,
	)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolDetectChanges, "get_callers", err)
		return env, false, wrapped
	}

	risk, riskReasons := scoreChangeRisk(summary)

	data := DetectChangesData{
		Store:          StoreKindSQLite,
		FileListTruth:  FileListTruthExact,
		BaseRef:        normalized.BaseRef,
		Staged:         normalized.Staged,
		Risk:           risk,
		RiskReasons:    riskReasons,
		Summary:        summary,
		ChangedFiles:   nonNilChangedFiles(changedFiles),
		ChangedSymbols: impacts,
		AffectedTests:  affectedTests,
		Count:          len(impacts),
		Total:          totalSymbols,
		Limit:          normalized.Limit,
		Offset:         normalized.Offset,
		Truncated:      truncated,
		NextOffset:     nextOff,
	}

	eff := evidence.effective(status.Extractors)
	basis := evidence.basis(status.Extractors)
	level := wirecontract.TruthLevelDerived
	if isFreshnessStaleOrUnavailable(freshness.State) {
		level = wirecontract.TruthLevelFallback
	}
	reason := fmt.Sprintf(
		"git diff changed_files list is exact; call-graph blast radius is derived from %s%s",
		describeCallGraphBasis(eff),
		freshnessReasonSuffix(freshness),
	)
	if callerTrunc.symbols > 0 {
		reason += fmt.Sprintf("; %d symbol(s) hit max_callers_per_symbol cap", callerTrunc.symbols)
	}
	truth := newTruthEnvelope(ToolDetectChanges, level, basis, freshness, reason)
	if callerTrunc.symbols > 0 {
		truth.Omissions = append(truth.Omissions, wirecontract.TruthOmission{
			Section: "changed_symbols.callers",
			Detail:  "max_callers_per_symbol",
			Total:   callerTrunc.totalCallers,
		})
	}

	if err := codegraph.ValidateDetectChangesData(data); err != nil {
		env, wrapped := storeErrorEnvelope(ToolDetectChanges, "validate_data", err)
		return env, false, wrapped
	}
	if err := codegraph.ValidateDetectChangesTruth(truth, data.Store); err != nil {
		env, wrapped := storeErrorEnvelope(ToolDetectChanges, "validate_truth", err)
		return env, false, wrapped
	}

	projected, err := projectDataList(data, "changed_symbols", parsedFields)
	if err != nil {
		env, wrapped := storeErrorEnvelope(ToolDetectChanges, "project_fields", err)
		return env, false, wrapped
	}
	return wirecontract.ResponseEnvelope{Data: projected, Truth: truth}, false, nil
}

func (s *Service) validateDetectChangesRequest(
	ctx context.Context,
	req DetectChangesRequest,
) (DetectChangesRequest, [][]string, *wirecontract.ResponseEnvelope) {
	if strings.TrimSpace(req.CommitRange) != "" {
		env := errorEnvelope(ToolDetectChanges, wirecontract.ErrorCodeInvalidArgument, "commit_range is not supported in local SQLite mode; use base_ref or staged", nil)
		return req, nil, &env
	}
	if len(req.ChangedFiles) > 0 {
		env := errorEnvelope(ToolDetectChanges, wirecontract.ErrorCodeInvalidArgument, "changed_files is not supported in local SQLite mode; local mode inspects the worktree git diff", nil)
		return req, nil, &env
	}
	if err := validateBaseRef(req.BaseRef); err != nil {
		env := errorEnvelope(ToolDetectChanges, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return req, nil, &env
	}
	if err := codegraph.ValidateDetectChangesRequest(req); err != nil {
		env := errorEnvelope(ToolDetectChanges, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return req, nil, &env
	}
	if req.MaxDepth == 0 {
		req.MaxDepth = DefaultDetectChangesMaxDepth
	}
	if req.MaxCallersPerSymbol == 0 {
		req.MaxCallersPerSymbol = DefaultDetectChangesCallers
	}
	if req.Limit == 0 {
		req.Limit = DefaultDetectChangesLimit
	}
	parsedFields, err := validateAndParseFields(req.Fields)
	if err != nil {
		env := errorEnvelope(ToolDetectChanges, wirecontract.ErrorCodeInvalidArgument, err.Error(), nil)
		return req, nil, &env
	}
	if envErr := s.validateRepoID(ctx, ToolDetectChanges, req.RepoID); envErr != nil {
		return req, nil, envErr
	}
	return req, parsedFields, nil
}

func (s *Service) collectChangedSymbols(
	ctx context.Context,
	changedFiles []ChangedFile,
) ([]localsqlite.SymbolRecord, error) {
	seen := make(map[string]struct{})
	var symbols []localsqlite.SymbolRecord
	for _, cf := range changedFiles {
		if len(cf.Ranges) == 0 {
			continue
		}
		found, err := s.reader.SymbolsByFileRanges(ctx, cf.Path, cf.Ranges)
		if err != nil {
			return nil, fmt.Errorf("lookup symbols for %s: %w", cf.Path, err)
		}
		for _, sym := range found {
			if _, dup := seen[sym.UID]; dup {
				continue
			}
			seen[sym.UID] = struct{}{}
			symbols = append(symbols, sym)
		}
	}
	sort.Slice(symbols, func(i, j int) bool {
		if symbols[i].Path != symbols[j].Path {
			return symbols[i].Path < symbols[j].Path
		}
		if symbols[i].StartLine != symbols[j].StartLine {
			return symbols[i].StartLine < symbols[j].StartLine
		}
		return symbols[i].UID < symbols[j].UID
	})
	return symbols, nil
}

func paginateSymbols(
	all []localsqlite.SymbolRecord,
	offset int,
	limit int,
) ([]localsqlite.SymbolRecord, int, *int, bool) {
	total := len(all)
	if offset >= total {
		return nil, total, nil, false
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := all[offset:end]
	nextOff, truncated := nextOffsetPtr(offset, len(page), total)
	return page, total, nextOff, truncated
}

type callerTruncationStats struct {
	symbols      int
	totalCallers int
}

func (s *Service) buildChangeImpacts(
	ctx context.Context,
	changedFiles []ChangedFile,
	allSymbols []localsqlite.SymbolRecord,
	pageSymbols []localsqlite.SymbolRecord,
	maxDepth int,
	maxCallersPerSymbol int,
) ([]ChangedSymbolImpact, []localsqlite.SymbolRecord, DetectChangesSummary, extractorEvidence, callerTruncationStats, error) {
	impacts := make([]ChangedSymbolImpact, 0, len(pageSymbols))
	prodCallerUIDs := make(map[string]struct{})
	directCallerUIDs := make(map[string]struct{})
	crossModuleUIDs := make(map[string]struct{})
	affectedTestsMap := make(map[string]localsqlite.SymbolRecord)
	var evidence extractorEvidence
	var callerTrunc callerTruncationStats

	exportedTouched := 0
	for _, sym := range allSymbols {
		evidence.add(sym.Extractor)
		if sym.Exported {
			exportedTouched++
		}
	}

	for _, sym := range pageSymbols {
		hits, totalCallers, err := s.reader.GetCallers(ctx, sym.UID, maxDepth, maxCallersPerSymbol, 0)
		if err != nil {
			return nil, nil, DetectChangesSummary{}, evidence, callerTrunc, fmt.Errorf("callers for %s: %w", sym.UID, err)
		}
		callers := make([]TraversalHit, 0, len(hits))
		tests := make([]TraversalHit, 0)
		for _, hit := range hits {
			evidence.add(hit.Symbol.Extractor)
			evidence.addEdgeResolution(hit.ResolutionMethod, hit.AllHopsSCIP)
			cgHit := toLocalCodegraphTraversalHit(hit, sym.Path)
			if hit.Symbol.IsTest {
				tests = append(tests, cgHit)
				affectedTestsMap[hit.Symbol.UID] = cgHit.Symbol
				continue
			}
			callers = append(callers, cgHit)
			prodCallerUIDs[hit.Symbol.UID] = struct{}{}
			if hit.Depth == 1 {
				directCallerUIDs[hit.Symbol.UID] = struct{}{}
			}
			if sym.ModulePath != "" && hit.Symbol.ModulePath != "" && sym.ModulePath != hit.Symbol.ModulePath {
				crossModuleUIDs[hit.Symbol.UID] = struct{}{}
			}
		}
		callersTruncated := totalCallers > len(hits)
		if callersTruncated {
			callerTrunc.symbols++
			callerTrunc.totalCallers += totalCallers
		}
		impacts = append(impacts, ChangedSymbolImpact{
			Symbol:           normalizeLocalCodegraphSymbol(sym),
			Callers:          callers,
			AffectedTests:    tests,
			TotalCallers:     totalCallers,
			CallersTruncated: callersTruncated,
		})
	}

	affectedTests := make([]localsqlite.SymbolRecord, 0, len(affectedTestsMap))
	for _, testSym := range affectedTestsMap {
		affectedTests = append(affectedTests, testSym)
	}
	sort.Slice(affectedTests, func(i, j int) bool {
		if affectedTests[i].Path != affectedTests[j].Path {
			return affectedTests[i].Path < affectedTests[j].Path
		}
		if affectedTests[i].StartLine != affectedTests[j].StartLine {
			return affectedTests[i].StartLine < affectedTests[j].StartLine
		}
		return affectedTests[i].UID < affectedTests[j].UID
	})

	summary := DetectChangesSummary{
		ChangedFilesCount:   len(changedFiles),
		ChangedSymbolsCount: len(allSymbols),
		DirectCallersCount:  len(directCallerUIDs),
		TotalCallersCount:   len(prodCallerUIDs),
		AffectedTestsCount:  len(affectedTests),
		ExportedTouched:     exportedTouched,
		CrossModuleCallers:  len(crossModuleUIDs),
	}
	return impacts, affectedTests, summary, evidence, callerTrunc, nil
}

func scoreChangeRisk(summary DetectChangesSummary) (string, []string) {
	var reasons []string
	if summary.ExportedTouched > 0 {
		reasons = append(reasons, fmt.Sprintf("%d exported symbol(s) modified", summary.ExportedTouched))
	}
	if summary.TotalCallersCount > 0 {
		reasons = append(reasons, fmt.Sprintf("%d upstream non-test caller(s) affected", summary.TotalCallersCount))
	}
	if summary.CrossModuleCallers > 0 {
		reasons = append(reasons, fmt.Sprintf("%d cross-module caller(s) reached", summary.CrossModuleCallers))
	}
	if summary.ChangedSymbolsCount >= 5 {
		reasons = append(reasons, fmt.Sprintf("%d enclosing symbol(s) changed", summary.ChangedSymbolsCount))
	}
	if summary.AffectedTestsCount > 0 {
		reasons = append(reasons, fmt.Sprintf("%d affected test symbol(s) identified", summary.AffectedTestsCount))
	}

	switch {
	case summary.TotalCallersCount >= 10,
		summary.CrossModuleCallers >= 3,
		summary.ExportedTouched > 0 && summary.TotalCallersCount >= 5,
		summary.ChangedSymbolsCount >= 15:
		return RiskHigh, reasons
	case summary.TotalCallersCount >= 3,
		summary.ExportedTouched > 0,
		summary.CrossModuleCallers >= 1,
		summary.ChangedSymbolsCount >= 5:
		return RiskMedium, reasons
	default:
		if len(reasons) == 0 {
			reasons = []string{"localized change with low upstream caller fan-in in local index"}
		}
		return RiskLow, reasons
	}
}

func nonNilChangedFiles(in []ChangedFile) []ChangedFile {
	if in == nil {
		return []ChangedFile{}
	}
	return in
}

func normalizeLocalCodegraphSymbol(sym localsqlite.SymbolRecord) SymbolRecord {
	sym.Extractor = normalizeLocalCodegraphExtractor(sym.Extractor, sym.Language)
	return sym
}

func toLocalCodegraphTraversalHit(hit localsqlite.TraversalHit, targetPath string) TraversalHit {
	return TraversalHit{
		Symbol:           normalizeLocalCodegraphSymbol(hit.Symbol),
		Depth:            hit.Depth,
		ResolutionMethod: normalizeLocalCodegraphResolutionMethod(hit.ResolutionMethod, hit.Symbol.Path, targetPath),
		CallLine:         hit.CallLine,
	}
}
