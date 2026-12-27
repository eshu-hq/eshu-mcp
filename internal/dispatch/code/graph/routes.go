// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package codegraphtools

import (
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// Canonical request defaults matching wirecontract/codegraph and eshu-api.
const (
	DefaultDetectChangesMaxDepth = 3
	DefaultMaxCallersPerSymbol   = 15
	DefaultDetectChangesLimit    = 50

	DefaultRepoMapMaxHubs     = 20
	DefaultRepoMapMaxClusters = 15
	DefaultRepoMapMaxBytes    = 6000
)

// Route selects the hosted HTTP request for detect_changes or get_repo_map
// without executing it. Family membership is an explicit name switch so no
// unrelated tool name can be silently absorbed.
func Route(toolName string, args routecontract.Arguments) (routecontract.Request, bool) {
	switch toolName {
	case "detect_changes":
		body := map[string]any{
			"repo_id":                strings.TrimSpace(args.String("repo_id")),
			"staged":                 args.BoolOr("staged", false),
			"include_untracked":      args.BoolOr("include_untracked", false),
			"max_depth":              args.IntOr("max_depth", DefaultDetectChangesMaxDepth),
			"max_callers_per_symbol": args.IntOr("max_callers_per_symbol", DefaultMaxCallersPerSymbol),
			"limit":                  args.IntOr("limit", DefaultDetectChangesLimit),
			"offset":                 args.IntOr("offset", 0),
		}
		if baseRef := strings.TrimSpace(args.String("base_ref")); baseRef != "" {
			body["base_ref"] = baseRef
		}
		if commitRange := strings.TrimSpace(args.String("commit_range")); commitRange != "" {
			body["commit_range"] = commitRange
		}
		if changedFiles, ok := args["changed_files"]; ok && changedFiles != nil {
			body["changed_files"] = changedFiles
		}
		return routecontract.Request{
			Method: "POST",
			Path:   "/api/v0/code/detect-changes",
			Body:   body,
		}, true
	case "get_repo_map":
		return routecontract.Request{
			Method: "POST",
			Path:   "/api/v0/code/repo-map",
			Body: map[string]any{
				"repo_id":      strings.TrimSpace(args.String("repo_id")),
				"max_hubs":     args.IntOr("max_hubs", DefaultRepoMapMaxHubs),
				"max_clusters": args.IntOr("max_clusters", DefaultRepoMapMaxClusters),
				"max_bytes":    args.IntOr("max_bytes", DefaultRepoMapMaxBytes),
			},
		}, true
	default:
		return routecontract.Request{}, false
	}
}
