// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

type extractorEvidence struct {
	hasGoAST      bool
	hasTreeSitter bool
	hasLexical    bool
	hasSCIP       bool
	hasCompilerGo bool
}

func (e *extractorEvidence) add(extractor string) {
	switch strings.TrimSpace(extractor) {
	case localsqlite.ExtractorGoAST:
		e.hasGoAST = true
	case localsqlite.ExtractorTreeSitter:
		e.hasTreeSitter = true
	case localsqlite.ExtractorLexical:
		e.hasLexical = true
	case localsqlite.ExtractorSCIP:
		e.hasSCIP = true
	}
}

func (e *extractorEvidence) addEdgeResolution(method string, allHopsSCIP bool) {
	trimmed := strings.TrimSpace(method)
	switch {
	case allHopsSCIP || trimmed == localsqlite.ResolutionSCIP:
		e.hasSCIP = true
	case trimmed == localsqlite.ResolutionCompilerGo:
		e.hasCompilerGo = true
	}
}

func (e *extractorEvidence) addAll(extractors []string) {
	for _, ext := range extractors {
		e.add(ext)
	}
}

func (e *extractorEvidence) empty() bool {
	return !e.hasGoAST && !e.hasTreeSitter && !e.hasLexical && !e.hasSCIP && !e.hasCompilerGo
}

func (e extractorEvidence) effective(fallbackExtractors []string) extractorEvidence {
	if !e.empty() {
		return e
	}
	var out extractorEvidence
	out.addAll(fallbackExtractors)
	return out
}

func (e extractorEvidence) basis(fallbackExtractors []string) wirecontract.TruthBasis {
	eff := e.effective(fallbackExtractors)
	hasSemantic := eff.hasGoAST || eff.hasTreeSitter || eff.hasSCIP || eff.hasCompilerGo
	switch {
	case hasSemantic && !eff.hasLexical:
		return wirecontract.TruthBasisSemanticFacts
	case !hasSemantic && eff.hasLexical:
		return wirecontract.TruthBasisContentIndex
	default:
		return wirecontract.TruthBasisHybrid
	}
}

func describeCallGraphBasis(eff extractorEvidence) string {
	switch {
	case eff.hasCompilerGo && eff.hasSCIP && eff.hasLexical:
		return "mixed SCIP, compiler_go (go/types + SSA/RTA) edges, and lexical call-graph extractors"
	case eff.hasCompilerGo && eff.hasSCIP:
		return "SCIP and compiler_go (go/types + SSA/RTA) edges"
	case eff.hasCompilerGo && eff.hasLexical:
		return "mixed compiler_go (go/types + SSA/RTA) edges and lexical extractor"
	case eff.hasCompilerGo && eff.hasTreeSitter:
		return "compiler_go (go/types + SSA/RTA) edges and tree-sitter syntax extractors"
	case eff.hasCompilerGo:
		return "compiler_go (go/types + SSA/RTA) edges"
	case eff.hasSCIP && !eff.hasGoAST && !eff.hasTreeSitter && !eff.hasLexical:
		return "SCIP compiler-indexed call-graph edges"
	case eff.hasSCIP && !eff.hasLexical:
		return "SCIP and local syntax call-graph extractors"
	case eff.hasSCIP && eff.hasLexical:
		return "mixed SCIP and lexical call-graph extractors"
	case eff.hasGoAST && !eff.hasTreeSitter && !eff.hasLexical:
		return "pure-Go go/ast, no type checking"
	case !eff.hasGoAST && eff.hasTreeSitter && !eff.hasLexical:
		return "tree-sitter syntax extractor, no type checking"
	case eff.hasGoAST && eff.hasTreeSitter && !eff.hasLexical:
		return "pure-Go go/ast and tree-sitter syntax extractors, no type checking"
	case !eff.hasGoAST && !eff.hasTreeSitter && eff.hasLexical:
		return "lexical extractor"
	case eff.hasGoAST && !eff.hasTreeSitter && eff.hasLexical:
		return "mixed pure-Go go/ast, no type checking and lexical extractor"
	case !eff.hasGoAST && eff.hasTreeSitter && eff.hasLexical:
		return "mixed tree-sitter syntax extractor and lexical extractor"
	case eff.hasGoAST && eff.hasTreeSitter && eff.hasLexical:
		return "mixed pure-Go go/ast, tree-sitter, and lexical extractors"
	default:
		return "local SQLite call-graph edges"
	}
}

func describeSymbolBasis(eff extractorEvidence, exactProven bool) string {
	switch {
	case eff.hasGoAST && !eff.hasTreeSitter && !eff.hasLexical && !eff.hasSCIP:
		if exactProven {
			return "pure-Go go/ast declarations (parity-proven, fresh local index)"
		}
		return "pure-Go go/ast declarations (exact parity unverified)"
	case !eff.hasGoAST && eff.hasTreeSitter && !eff.hasLexical && !eff.hasSCIP:
		if exactProven {
			return "tree-sitter syntax symbol definitions (parity-proven, fresh local index)"
		}
		return "tree-sitter syntax symbol definitions"
	case eff.hasGoAST && eff.hasTreeSitter && !eff.hasLexical && !eff.hasSCIP:
		if exactProven {
			return "pure-Go go/ast and tree-sitter symbol definitions (parity-proven, fresh local index)"
		}
		return "pure-Go go/ast and tree-sitter symbol definitions"
	case !eff.hasGoAST && !eff.hasTreeSitter && eff.hasSCIP && !eff.hasLexical:
		return "SCIP compiler-indexed symbol definitions"
	case eff.hasSCIP && !eff.hasLexical:
		return "SCIP and local syntax symbol definitions"
	case !eff.hasGoAST && !eff.hasTreeSitter && eff.hasLexical && !eff.hasSCIP:
		return "lexical extractor symbol definitions"
	case eff.hasGoAST && !eff.hasTreeSitter && eff.hasLexical:
		return "mixed pure-Go go/ast and lexical extractor symbol definitions"
	case !eff.hasGoAST && eff.hasTreeSitter && eff.hasLexical:
		return "mixed tree-sitter and lexical extractor symbol definitions"
	case eff.hasGoAST && eff.hasTreeSitter && eff.hasLexical:
		return "mixed pure-Go go/ast, tree-sitter, and lexical symbol definitions"
	default:
		return "local SQLite symbol index"
	}
}

func (s *Service) isSymbolExactProven(extractor, lang string) bool {
	ext := strings.TrimSpace(extractor)
	normLang := normalizeLanguageName(lang)
	switch ext {
	case localsqlite.ExtractorGoAST:
		return s.cfg.GoASTExactProven && normLang == "go"
	case localsqlite.ExtractorTreeSitter:
		return s.isTreeSitterLanguageProven(normLang)
	default:
		return false
	}
}

func hasUnindexedFiles(status localsqlite.IndexStatus) bool {
	return len(status.SkippedFiles) > 0 || status.UnsupportedFileCount > 0 || len(status.UnsupportedExtensions) > 0
}

func findSymbolCoverageOmissions(status localsqlite.IndexStatus) []wirecontract.TruthOmission {
	var omissions []wirecontract.TruthOmission
	if len(status.SkippedFiles) > 0 {
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "skipped_files",
			Detail:  "skipped_source_files",
			Total:   len(status.SkippedFiles),
		})
	}
	if status.UnsupportedFileCount > 0 || len(status.UnsupportedExtensions) > 0 {
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "unsupported_files",
			Detail:  "unsupported_source_files",
			Total:   max(status.UnsupportedFileCount, len(status.UnsupportedExtensions)),
		})
	}
	return omissions
}

func findSymbolCoverageReasonSuffix(items []localsqlite.SymbolRecord, status localsqlite.IndexStatus) string {
	var parts []string
	if len(items) == 0 && status.FileCount == 0 {
		parts = append(parts, "no indexed source files in worktree")
	}
	if len(status.SkippedFiles) > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped source file(s) not indexed", len(status.SkippedFiles)))
	}
	if status.UnsupportedFileCount > 0 && len(status.UnsupportedExtensions) > 0 {
		parts = append(parts, fmt.Sprintf(
			"%d unsupported source file(s) not indexed (extensions: %s)",
			status.UnsupportedFileCount,
			strings.Join(status.UnsupportedExtensions, ", "),
		))
	} else if status.UnsupportedFileCount > 0 {
		parts = append(parts, fmt.Sprintf("%d unsupported source file(s) not indexed", status.UnsupportedFileCount))
	} else if len(status.UnsupportedExtensions) > 0 {
		parts = append(parts, fmt.Sprintf(
			"unsupported source file extensions not indexed (%s)",
			strings.Join(status.UnsupportedExtensions, ", "),
		))
	}
	if len(parts) == 0 {
		return ""
	}
	return "; " + strings.Join(parts, "; ")
}

func (s *Service) isFindSymbolExactProven(items []localsqlite.SymbolRecord, status localsqlite.IndexStatus) bool {
	if hasUnindexedFiles(status) {
		return false
	}
	if len(items) > 0 {
		for _, item := range items {
			if !s.isSymbolExactProven(item.Extractor, item.Language) {
				return false
			}
		}
		return true
	}

	if status.FileCount == 0 || len(status.Extractors) == 0 {
		return false
	}
	var hasGoAST, hasTreeSitter bool
	for _, rawExt := range status.Extractors {
		switch strings.TrimSpace(rawExt) {
		case localsqlite.ExtractorGoAST:
			hasGoAST = true
		case localsqlite.ExtractorTreeSitter:
			hasTreeSitter = true
		default:
			return false
		}
	}
	if hasGoAST && !s.cfg.GoASTExactProven {
		return false
	}
	if hasTreeSitter && len(status.Languages) == 0 {
		return false
	}
	for _, rawLang := range status.Languages {
		norm := normalizeLanguageName(rawLang)
		if norm == "" {
			return false
		}
		if norm == "go" {
			if hasGoAST {
				continue
			}
			if !s.isTreeSitterLanguageProven("go") {
				return false
			}
			continue
		}
		if !hasTreeSitter || !s.isTreeSitterLanguageProven(norm) {
			return false
		}
	}
	return hasGoAST || hasTreeSitter
}

func isFullResultSet(offset, count, total int, truncated bool) bool {
	return offset == 0 && !truncated && count == total
}

func allHitsSCIP(hits []localsqlite.TraversalHit) bool {
	if len(hits) == 0 {
		return false
	}
	for _, h := range hits {
		if !h.AllHopsSCIP {
			return false
		}
	}
	return true
}

func allChainsSCIP(chains []localsqlite.CallChain) bool {
	if len(chains) == 0 {
		return false
	}
	for _, ch := range chains {
		if len(ch.ResolutionMethods) == 0 {
			return false
		}
		for _, m := range ch.ResolutionMethods {
			if strings.TrimSpace(m) != localsqlite.ResolutionSCIP {
				return false
			}
		}
	}
	return true
}

func normalizeLocalCodegraphExtractor(extractor, lang string) string {
	switch strings.TrimSpace(extractor) {
	case localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter, localsqlite.ExtractorLexical:
		return strings.TrimSpace(extractor)
	case localsqlite.ExtractorSCIP:
		if normalizeLanguageName(lang) == "go" {
			return localsqlite.ExtractorGoAST
		}
		return localsqlite.ExtractorTreeSitter
	default:
		return strings.TrimSpace(extractor)
	}
}

func normalizeLocalCodegraphResolutionMethod(method, sourcePath, targetPath string) string {
	trimmed := strings.TrimSpace(method)
	switch trimmed {
	case localsqlite.ResolutionSameFile,
		localsqlite.ResolutionImportBinding,
		localsqlite.ResolutionScopeUniqueName,
		localsqlite.ResolutionRepoUniqueName:
		return trimmed
	case localsqlite.ResolutionSCIP, localsqlite.ResolutionCompilerGo:
		if sourcePath != "" && sourcePath == targetPath {
			return localsqlite.ResolutionSameFile
		}
		return localsqlite.ResolutionImportBinding
	default:
		return trimmed
	}
}

// normalizeTraversalHitsForWire trims whitespace on resolution_method while
// preserving compiler_go and scip on wire responses and returning a non-nil
// empty slice when hits is empty.
func normalizeTraversalHitsForWire(hits []localsqlite.TraversalHit) []localsqlite.TraversalHit {
	if len(hits) == 0 {
		return []localsqlite.TraversalHit{}
	}
	out := make([]localsqlite.TraversalHit, len(hits))
	for i, h := range hits {
		h.ResolutionMethod = strings.TrimSpace(h.ResolutionMethod)
		out[i] = h
	}
	return out
}

// normalizeCallChainsForWire trims whitespace on resolution_methods while
// preserving compiler_go and scip on wire responses and returning a non-nil
// empty slice when chains is empty.
func normalizeCallChainsForWire(chains []localsqlite.CallChain) []localsqlite.CallChain {
	if len(chains) == 0 {
		return []localsqlite.CallChain{}
	}
	out := make([]localsqlite.CallChain, len(chains))
	for i, ch := range chains {
		methods := make([]string, len(ch.ResolutionMethods))
		for j, m := range ch.ResolutionMethods {
			methods[j] = strings.TrimSpace(m)
		}
		ch.ResolutionMethods = methods
		out[i] = ch
	}
	return out
}

func buildTruthFreshness(report localsqlite.FreshnessReport, now time.Time) wirecontract.TruthFreshness {
	state := mapFreshnessState(report.State)
	detail := strings.TrimSpace(report.Reason)
	if detail == "" && state == wirecontract.FreshnessStale {
		detail = fmt.Sprintf(
			"local SQLite index trails working tree (%d changed, %d deleted files)",
			report.ChangedFiles,
			report.DeletedFiles,
		)
	}
	if detail == "" && state == wirecontract.FreshnessUnavailable {
		detail = "local SQLite index freshness could not be verified"
	}
	return wirecontract.TruthFreshness{
		State:      state,
		ObservedAt: now.UTC().Format(time.RFC3339),
		Detail:     detail,
	}
}

func mapFreshnessState(raw string) wirecontract.FreshnessState {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(wirecontract.FreshnessFresh):
		return wirecontract.FreshnessFresh
	case string(wirecontract.FreshnessStale):
		return wirecontract.FreshnessStale
	case string(wirecontract.FreshnessBuilding):
		return wirecontract.FreshnessBuilding
	default:
		return wirecontract.FreshnessUnavailable
	}
}

func isFreshnessStaleOrUnavailable(state wirecontract.FreshnessState) bool {
	switch state {
	case wirecontract.FreshnessFresh:
		return false
	case wirecontract.FreshnessStale,
		wirecontract.FreshnessBuilding,
		wirecontract.FreshnessUnavailable:
		return true
	}
	return true
}

func newTruthEnvelope(
	toolName string,
	level wirecontract.TruthLevel,
	basis wirecontract.TruthBasis,
	freshness wirecontract.TruthFreshness,
	reason string,
) *wirecontract.TruthEnvelope {
	// Never allow authoritative_graph in local SQLite mode.
	if basis == wirecontract.TruthBasisAuthoritativeGraph {
		basis = wirecontract.TruthBasisHybrid
	}
	return &wirecontract.TruthEnvelope{
		Level:      level,
		Capability: "localgraph." + toolName,
		Profile:    wirecontract.ProfileLocalLightweight,
		Basis:      basis,
		Backend:    "", // Always omit truth.backend; store="sqlite" lives in data.
		Freshness:  freshness,
		Reason:     strings.TrimSpace(reason),
	}
}

func errorEnvelope(
	toolName string,
	code wirecontract.ErrorCode,
	message string,
	details map[string]any,
) wirecontract.ResponseEnvelope {
	capName := ""
	if strings.TrimSpace(toolName) != "" {
		capName = "localgraph." + toolName
	}
	return wirecontract.ResponseEnvelope{
		Data:  nil,
		Truth: nil,
		Error: &wirecontract.ErrorEnvelope{
			Code:       code,
			Message:    strings.TrimSpace(message),
			Capability: capName,
			Details:    details,
		},
	}
}

func storeErrorEnvelope(toolName string, op string, err error) (wirecontract.ResponseEnvelope, error) {
	wrapped := fmt.Errorf("localquery %s (%s): %w", toolName, op, err)
	code := wirecontract.ErrorCodeInternalError
	switch {
	case errors.Is(err, localsqlite.ErrStoreBusy):
		code = wirecontract.ErrorCodeOverloaded
	case errors.Is(err, localsqlite.ErrNotIndexed), errors.Is(err, localsqlite.ErrSchemaMismatch):
		code = wirecontract.ErrorCodeBackendUnavailable
	case errors.Is(err, context.DeadlineExceeded):
		code = wirecontract.ErrorCodeBackendTimeout
	}
	return errorEnvelope(toolName, code, wrapped.Error(), nil), wrapped
}

func freshnessReasonSuffix(freshness wirecontract.TruthFreshness) string {
	switch freshness.State {
	case wirecontract.FreshnessFresh:
		return ""
	case wirecontract.FreshnessStale:
		return "; local SQLite index is stale relative to working tree"
	case wirecontract.FreshnessBuilding:
		return "; local SQLite index is currently building"
	case wirecontract.FreshnessUnavailable:
		return "; local SQLite index freshness is unavailable"
	}
	return "; local SQLite index freshness is unavailable"
}

func nextOffsetPtr(offset, count, total int) (*int, bool) {
	if offset+count < total {
		next := offset + count
		return &next, true
	}
	return nil, false
}
