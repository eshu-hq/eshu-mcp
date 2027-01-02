// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"encoding/json"
	"path"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

// isGoOnlyNonEmptyScope returns true when the certified scope has at least one
// indexed file, zero unsupported_exact_language blockers, and every in-scope
// file (including test files) is Go. Empty scopes (TotalFiles == 0), mixed Go +
// non-Go scopes, and non-Go test-only scopes return false and route through
// buildHeuristicDeadCodeV2Response with analysis.exactness_certified = false.
func isGoOnlyNonEmptyScope(
	snap exactdeadcode.Snapshot,
	scopePrefix string,
	cert exactdeadcode.Certification,
) bool {
	if cert.Coverage.TotalFiles == 0 {
		return false
	}
	for _, b := range cert.ObservedBlockers {
		if b.Kind == exactdeadcode.BlockerUnsupportedExactLanguage {
			return false
		}
	}
	normScope := normalizeRelPathSimple(scopePrefix)
	for _, f := range snap.Files {
		p := normalizeRelPathSimple(f.Path)
		if p == "" {
			continue
		}
		if normScope != "" && p != normScope && !strings.HasPrefix(p, normScope+"/") {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(f.Language), "go") && !strings.HasSuffix(strings.ToLower(p), ".go") {
			return false
		}
	}
	return true
}

func capObservedBlockers(blockers []exactdeadcode.BlockerRecord, limit int) []exactdeadcode.BlockerRecord {
	if limit <= 0 || len(blockers) <= limit {
		return blockers
	}
	selected := make([]bool, len(blockers))
	out := make([]exactdeadcode.BlockerRecord, 0, limit)
	seenKind := make(map[string]struct{}, 16)
	for i, b := range blockers {
		if len(out) >= limit {
			break
		}
		if _, ok := seenKind[b.Kind]; ok {
			continue
		}
		seenKind[b.Kind] = struct{}{}
		selected[i] = true
		out = append(out, b)
	}
	for i, b := range blockers {
		if len(out) >= limit {
			break
		}
		if selected[i] {
			continue
		}
		out = append(out, b)
	}
	return out
}

type deadCodeBudgetCut struct {
	budgetExceeded      bool
	deadTrimmed         bool
	testOnlyTrimmed     bool
	suppressedTrimmed   bool
	suppressedPreCapped bool
	origSuppressed      int
}

func (c deadCodeBudgetCut) any() bool {
	return c.budgetExceeded
}

func enforceCappedReportMaxBytes(report exactdeadcode.Report, maxBytes int) (exactdeadcode.Report, deadCodeBudgetCut) {
	if maxBytes <= 0 {
		return report, deadCodeBudgetCut{}
	}
	encoded, err := json.Marshal(report)
	if err != nil || len(encoded) <= maxBytes {
		return report, deadCodeBudgetCut{}
	}

	report.Truncated = true
	report.Analysis.ExactnessCertified = false
	cut := deadCodeBudgetCut{
		budgetExceeded:      true,
		suppressedPreCapped: report.SuppressedTruncated,
		origSuppressed:      len(report.Suppressed),
	}
	fits := func(r exactdeadcode.Report) bool {
		b, mErr := json.Marshal(r)
		return mErr == nil && len(b) <= maxBytes
	}

	if origSup := report.Suppressed; len(origSup) > 0 {
		report.Suppressed = origSup[:0]
		report.SuppressedTruncated = true
		cut.suppressedTrimmed = true
		if fits(report) {
			best := searchReportPrefix(len(origSup)-1, func(k int) bool {
				report.Suppressed = origSup[:k]
				return fits(report)
			})
			report.Suppressed = origSup[:best]
			return report, cut
		}
	}

	if origTest := report.TestOnlyConsumers; len(origTest) > 0 {
		report.TestOnlyConsumers = origTest[:0]
		cut.testOnlyTrimmed = true
		if fits(report) {
			best := searchReportPrefix(len(origTest)-1, func(k int) bool {
				report.TestOnlyConsumers = origTest[:k]
				return fits(report)
			})
			report.TestOnlyConsumers = origTest[:best]
			return report, cut
		}
	}

	if origDead := report.Dead; len(origDead) > 0 {
		report.Dead = origDead[:0]
		cut.deadTrimmed = true
		if fits(report) {
			best := searchReportPrefix(len(origDead)-1, func(k int) bool {
				report.Dead = origDead[:k]
				return fits(report)
			})
			report.Dead = origDead[:best]
			return report, cut
		}
	}

	return report, cut
}

func searchReportPrefix(hi int, fits func(int) bool) int {
	lo, best := 1, 0
	for lo <= hi {
		mid := lo + (hi-lo)/2
		if fits(mid) {
			best = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return best
}

func isDeadCodeFreshnessFallback(state wirecontract.FreshnessState) bool {
	switch state {
	case wirecontract.FreshnessFresh, wirecontract.FreshnessBuilding:
		return false
	default:
		return true
	}
}

func mapExactDeadCodeBasis(raw string) wirecontract.TruthBasis {
	switch strings.TrimSpace(raw) {
	case exactdeadcode.TruthBasisSemanticFacts:
		return wirecontract.TruthBasisSemanticFacts
	case exactdeadcode.TruthBasisContentIndex:
		return wirecontract.TruthBasisContentIndex
	case exactdeadcode.TruthBasisHybrid:
		return wirecontract.TruthBasisHybrid
	default:
		return wirecontract.TruthBasisSemanticFacts
	}
}

func buildExactDeadCodeReason(
	level wirecontract.TruthLevel,
	certReason string,
	truncated bool,
	offset int,
	freshness wirecontract.TruthFreshness,
) string {
	if level == wirecontract.TruthLevelExact {
		return "items produced by exactdeadcode reachability; certified exact over fresh compiler-covered Go scope with zero blockers"
	}
	parts := []string{"items produced by exactdeadcode reachability"}
	trimmedCert := strings.TrimSpace(certReason)
	if trimmedCert != "" {
		parts = append(parts, trimmedCert)
	}
	if offset > 0 && !strings.Contains(trimmedCert, "truncated") {
		parts = append(parts, "paginated slice (offset > 0) cannot be certified exact")
	}
	if truncated && !strings.Contains(trimmedCert, "truncated") {
		parts = append(parts, "output is truncated")
	}
	return strings.Join(parts, "; ") + freshnessReasonSuffix(freshness)
}

func projectDeadCandidates(
	candidates []exactdeadcode.Candidate,
	snap exactdeadcode.Snapshot,
) []localsqlite.SymbolRecord {
	nodeByUID := make(map[string]exactdeadcode.NodeRecord, len(snap.Nodes))
	for _, n := range snap.Nodes {
		if n.UID != "" {
			nodeByUID[n.UID] = n
		}
	}
	fileByPath := make(map[string]exactdeadcode.FileRecord, len(snap.Files))
	for _, f := range snap.Files {
		fileByPath[f.Path] = f
		if norm := normalizeRelPathSimple(f.Path); norm != "" && norm != f.Path {
			fileByPath[norm] = f
		}
	}

	out := make([]localsqlite.SymbolRecord, 0, len(candidates))
	for _, c := range candidates {
		rec := localsqlite.SymbolRecord{
			UID:       c.UID,
			Path:      c.Path,
			Name:      c.Name,
			Qualified: c.Qualified,
			Kind:      c.Kind,
			Language:  c.Language,
			Exported:  c.Exported,
			StartLine: c.StartLine,
			EndLine:   c.EndLine,
			Receiver:  c.Receiver,
		}
		if n, ok := nodeByUID[c.UID]; ok {
			rec.IsTest = n.IsTest
			rec.Signature = n.Signature
			rec.ModulePath = n.ModulePath
			if rec.Receiver == "" {
				rec.Receiver = n.Receiver
			}
			if f, fok := fileByPath[n.Path]; fok {
				rec.Extractor = f.Extractor
				rec.ContentHash = f.ContentHash
			}
		}
		if rec.Extractor == "" {
			if f, fok := fileByPath[c.Path]; fok {
				rec.Extractor = f.Extractor
				rec.ContentHash = f.ContentHash
			}
		}
		out = append(out, rec)
	}
	return out
}

func normalizeRelPathSimple(p string) string {
	s := strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if s == "" {
		return ""
	}
	cleaned := path.Clean(s)
	cleaned = strings.TrimPrefix(cleaned, "/")
	cleaned = strings.TrimPrefix(cleaned, "./")
	if cleaned == "." {
		return ""
	}
	return cleaned
}
