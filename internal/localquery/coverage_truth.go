// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"fmt"
	"sort"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func hasUnindexedFiles(status localsqlite.IndexStatus) bool {
	return len(status.SkippedFiles) > 0 || len(status.SkippedFileBlockers) > 0 ||
		status.UnsupportedFileCount > 0 || len(status.UnsupportedExtensions) > 0 ||
		len(status.UnsupportedByExtension) > 0
}

// skippedFileCount reports the distinct disclosed skipped-file count across
// skipped_files and skipped_file_blockers so multiple blocker rows for the
// same file are never double-counted as separate files.
func skippedFileCount(status localsqlite.IndexStatus) int {
	if len(status.SkippedFiles) == 0 && len(status.SkippedFileBlockers) == 0 {
		return 0
	}
	seen := make(map[string]struct{}, len(status.SkippedFiles)+len(status.SkippedFileBlockers))
	for _, p := range status.SkippedFiles {
		if norm := strings.TrimSpace(p); norm != "" {
			seen[norm] = struct{}{}
		}
	}
	for _, blk := range status.SkippedFileBlockers {
		if norm := strings.TrimSpace(blk.Path); norm != "" {
			seen[norm] = struct{}{}
		}
	}
	return len(seen)
}

func effectiveUnsupportedExtensions(status localsqlite.IndexStatus) []string {
	if len(status.UnsupportedExtensions) > 0 {
		return status.UnsupportedExtensions
	}
	if len(status.UnsupportedByExtension) == 0 {
		return nil
	}
	exts := make([]string, 0, len(status.UnsupportedByExtension))
	for ext, count := range status.UnsupportedByExtension {
		if count > 0 {
			exts = append(exts, ext)
		}
	}
	sort.Strings(exts)
	return exts
}

func findSymbolCoverageOmissions(status localsqlite.IndexStatus) []wirecontract.TruthOmission {
	var omissions []wirecontract.TruthOmission
	if n := skippedFileCount(status); n > 0 {
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "skipped_files",
			Detail:  "skipped_source_files",
			Total:   n,
		})
	}
	if status.UnsupportedFileCount > 0 {
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "unsupported_files",
			Detail:  "unsupported_source_files",
			Total:   status.UnsupportedFileCount,
		})
	} else if exts := effectiveUnsupportedExtensions(status); len(exts) > 0 {
		omissions = append(omissions, wirecontract.TruthOmission{
			Section: "unsupported_files",
			Detail:  "unsupported_source_extensions",
			Total:   len(exts),
		})
	}
	return omissions
}

func unindexedCoverageReasonParts(status localsqlite.IndexStatus) []string {
	var parts []string
	if n := skippedFileCount(status); n > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped source file(s) not indexed", n))
	}
	exts := effectiveUnsupportedExtensions(status)
	if status.UnsupportedFileCount > 0 && len(exts) > 0 {
		parts = append(parts, fmt.Sprintf(
			"%d unsupported source file(s) not indexed (extensions: %s)",
			status.UnsupportedFileCount,
			strings.Join(exts, ", "),
		))
	} else if status.UnsupportedFileCount > 0 {
		parts = append(parts, fmt.Sprintf("%d unsupported source file(s) not indexed", status.UnsupportedFileCount))
	} else if len(exts) > 0 {
		parts = append(parts, fmt.Sprintf(
			"unsupported source file extensions not indexed (%s)",
			strings.Join(exts, ", "),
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
