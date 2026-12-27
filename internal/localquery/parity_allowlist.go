// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"sort"
	"strings"
)

// defaultParityProvenTreeSitterLanguages holds the normalized lowercase names
// of tree-sitter languages whose local symbol extraction has empirically passed
// exact kind-for-kind C3.8 differential parity verification against Eshu's
// canonical parser (eshu-hq/eshu#13404, eshu-hq/eshu-parser#4; typescript
// covers both .ts and .tsx).
//
// Languages outside this proven set stay capped at truth.level = "derived".
var defaultParityProvenTreeSitterLanguages = map[string]struct{}{
	"c":          {},
	"cpp":        {},
	"csharp":     {},
	"java":       {},
	"javascript": {},
	"kotlin":     {},
	"php":        {},
	"python":     {},
	"ruby":       {},
	"rust":       {},
	"swift":      {},
	"typescript": {},
}

// ParityProvenTreeSitterLanguages returns a sorted copy of the default
// parity-proven tree-sitter language allowlist.
func ParityProvenTreeSitterLanguages() []string {
	return sortedLanguageSet(defaultParityProvenTreeSitterLanguages)
}

func sortedLanguageSet(set map[string]struct{}) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for lang := range set {
		out = append(out, lang)
	}
	sort.Strings(out)
	return out
}

// IsTreeSitterParityProven reports whether lang is in the default C3.8
// parity-proven tree-sitter language allowlist.
func IsTreeSitterParityProven(lang string) bool {
	norm := normalizeLanguageName(lang)
	if norm == "" {
		return false
	}
	_, ok := defaultParityProvenTreeSitterLanguages[norm]
	return ok
}

// WithParityProvenLanguages overrides the service's C3.8 parity-proven
// tree-sitter language allowlist for find_symbol truth promotion.
func WithParityProvenLanguages(langs ...string) Option {
	return func(c *Config) {
		c.parityProvenLanguagesSet = true
		c.parityProvenLanguages = make(map[string]struct{}, len(langs))
		for _, lang := range langs {
			if norm := normalizeLanguageName(lang); norm != "" {
				c.parityProvenLanguages[norm] = struct{}{}
			}
		}
	}
}

func normalizeLanguageName(lang string) string {
	return strings.ToLower(strings.TrimSpace(lang))
}

func (s *Service) isTreeSitterLanguageProven(lang string) bool {
	norm := normalizeLanguageName(lang)
	if norm == "" {
		return false
	}
	if s.cfg.parityProvenLanguagesSet {
		_, ok := s.cfg.parityProvenLanguages[norm]
		return ok
	}
	return IsTreeSitterParityProven(norm)
}
