// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"fmt"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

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
		// Total reports the unsupported file count when persisted, falling back to
		// the distinct unsupported extension count when only extensions were recorded.
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "unsupported_files",
			Detail:  "unsupported_source_files",
			Total:   max(status.UnsupportedFileCount, len(status.UnsupportedExtensions)),
		})
	}
	return omissions
}

func unindexedCoverageReasonParts(status localsqlite.IndexStatus) []string {
	var parts []string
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
	return parts
}

func unindexedCoverageReasonSuffix(status localsqlite.IndexStatus) string {
	parts := unindexedCoverageReasonParts(status)
	if len(parts) == 0 {
		return ""
	}
	return "; " + strings.Join(parts, "; ")
}

func findSymbolCoverageReasonSuffix(items []localsqlite.SymbolRecord, status localsqlite.IndexStatus) string {
	var parts []string
	if len(items) == 0 && status.FileCount == 0 {
		parts = append(parts, "no indexed source files in worktree")
	}
	parts = append(parts, unindexedCoverageReasonParts(status)...)
	if len(parts) == 0 {
		return ""
	}
	return "; " + strings.Join(parts, "; ")
}
