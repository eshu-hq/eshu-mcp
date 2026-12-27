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
}

func (e *extractorEvidence) add(extractor string) {
	switch strings.TrimSpace(extractor) {
	case localsqlite.ExtractorGoAST:
		e.hasGoAST = true
	case localsqlite.ExtractorTreeSitter:
		e.hasTreeSitter = true
	case localsqlite.ExtractorLexical:
		e.hasLexical = true
	}
}

func (e *extractorEvidence) addAll(extractors []string) {
	for _, ext := range extractors {
		e.add(ext)
	}
}

func (e *extractorEvidence) empty() bool {
	return !e.hasGoAST && !e.hasTreeSitter && !e.hasLexical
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
	hasSemantic := eff.hasGoAST || eff.hasTreeSitter
	switch {
	case hasSemantic && !eff.hasLexical:
		return wirecontract.TruthBasisSemanticFacts
	case !hasSemantic && eff.hasLexical:
		return wirecontract.TruthBasisContentIndex
	default:
		return wirecontract.TruthBasisHybrid
	}
}

func (e extractorEvidence) allGoAST() bool {
	return e.hasGoAST && !e.hasTreeSitter && !e.hasLexical
}

func describeCallGraphBasis(eff extractorEvidence) string {
	switch {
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
	case eff.hasGoAST && !eff.hasTreeSitter && !eff.hasLexical:
		if exactProven {
			return "pure-Go go/ast declarations (parity-proven, fresh local index)"
		}
		return "pure-Go go/ast declarations (exact parity unverified)"
	case !eff.hasGoAST && eff.hasTreeSitter && !eff.hasLexical:
		return "tree-sitter syntax symbol definitions"
	case eff.hasGoAST && eff.hasTreeSitter && !eff.hasLexical:
		return "pure-Go go/ast and tree-sitter symbol definitions"
	case !eff.hasGoAST && !eff.hasTreeSitter && eff.hasLexical:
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
