// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"log/slog"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
)

// Tool name constants for the localquery surface.
const (
	ToolDetectChanges         = "detect_changes"
	ToolGetRepoMap            = "get_repo_map"
	ToolFindSymbol            = "find_symbol"
	ToolGetCallers            = "get_callers"
	ToolGetCallees            = "get_callees"
	ToolFindFunctionCallChain = "find_function_call_chain"
	ToolFindDeadCode          = "find_dead_code"
	ToolGetIndexStatus        = "get_index_status"
)

// Payload metadata constants reported outside truth.backend.
const (
	StoreKindSQLite    = codegraph.StoreSQLite
	FileListTruthExact = codegraph.FileListTruthExact
	// #nosec G101 -- token-estimation method identifier, not a credential.
	TokenEstimateMethod = codegraph.TokenEstimateMethodBytesDiv4
)

// Risk level constants emitted by detect_changes.
const (
	RiskLow    = codegraph.RiskLow
	RiskMedium = codegraph.RiskMedium
	RiskHigh   = codegraph.RiskHigh
)

// Default and hard-limit bounds for query parameters.
const (
	DefaultFindSymbolLimit = 20
	MaxFindSymbolLimit     = 200
	MaxStandardOffset      = codegraph.MaxDetectChangesOffset

	DefaultTraversalMaxDepth = 3
	MaxTraversalDepth        = 10
	DefaultTraversalLimit    = 25
	MaxTraversalLimit        = 200

	DefaultCallChainMaxDepth = 5
	MaxCallChainDepth        = 10
	DefaultCallChainLimit    = 5
	MaxCallChainLimit        = 50
	MaxCallChainOffset       = 1000

	DefaultDeadCodeLimit = 25
	MaxDeadCodeLimit     = 500
	MaxDeadCodeOffset    = 2499
	// deadCodeReportMaxBytes bounds exactdeadcode.Evaluate's internal report
	// serialization so that DeadCodeData (which expands Candidate -> SymbolRecord
	// with extractor/signature/module_path/content_hash) wrapped in dual-shape
	// MCP ToolResult stays safely below localstdio's 65,536-byte cap.
	// Measured on TestDeadCodeReportMaxBytesFitsDualShapeBudget worst-case fixture:
	//   structured/compact: 19,613 B
	//   structured/pretty:  19,651 B
	//   dual/compact:       40,464 B
	//   dual/pretty:        44,786 B (20,750 B headroom under 65,536 B).
	deadCodeReportMaxBytes = 12288
	// maxDeadCodeObservedBlockers caps analysis.observed_blockers on wire
	// responses so large uncertified scopes (with thousands of uncovered/blocked
	// files) never blow past the 64 KiB MCP budget while preserving at least one
	// representative blocker for every distinct blocker kind.
	maxDeadCodeObservedBlockers = 25

	DefaultDetectChangesMaxDepth  = codegraph.DefaultDetectChangesMaxDepth
	MaxDetectChangesDepth         = codegraph.MaxDetectChangesDepth
	DefaultDetectChangesCallers   = codegraph.DefaultMaxCallersPerSymbol
	MaxDetectChangesCallers       = codegraph.MaxCallersPerSymbol
	DefaultDetectChangesLimit     = codegraph.DefaultDetectChangesLimit
	MaxDetectChangesLimit         = codegraph.MaxDetectChangesLimit
	DefaultRepoMapMaxHubs         = codegraph.DefaultRepoMapMaxHubs
	MaxRepoMapHubs                = codegraph.MaxRepoMapHubs
	DefaultRepoMapMaxClusters     = codegraph.DefaultRepoMapMaxClusters
	MaxRepoMapClusters            = codegraph.MaxRepoMapClusters
	DefaultRepoMapMaxBytes        = codegraph.DefaultRepoMapMaxBytes
	MinRepoMapMaxBytes            = codegraph.MinRepoMapMaxBytes
	MaxFieldsCount                = codegraph.MaxFieldsCount
	deadCodeBlindSpotSummary      = "reflection, interface satisfaction, exported API, build tags, generated code"
	untrackedFileMaxLineRangeEnd  = 1<<30 - 1
	ambiguousCandidateSampleLimit = 5
)

// GitCommandRunner runs a git subcommand against worktreeRoot and returns stdout.
type GitCommandRunner func(ctx context.Context, worktreeRoot string, args ...string) ([]byte, error)

// Config configures a Service instance.
type Config struct {
	WorktreeRoot             string
	RepoID                   string
	GoASTExactProven         bool
	Logger                   *slog.Logger
	GitRunner                GitCommandRunner
	Now                      func() time.Time
	parityProvenLanguagesSet bool
	parityProvenLanguages    map[string]struct{}
}

// Option customizes a Service created by NewService.
type Option func(*Config)

// WithWorktreeRoot overrides the worktree root used for git commands and repo_id checks.
func WithWorktreeRoot(root string) Option {
	return func(c *Config) {
		c.WorktreeRoot = root
	}
}

// WithGoASTExactProven enables truth.level="exact" for find_symbol when all
// returned rows are strictly go_ast and freshness is fresh.
func WithGoASTExactProven(proven bool) Option {
	return func(c *Config) {
		c.GoASTExactProven = proven
	}
}

// WithLogger sets the structured slog.Logger used for query telemetry.
func WithLogger(logger *slog.Logger) Option {
	return func(c *Config) {
		c.Logger = logger
	}
}

// WithGitRunner injects a custom git runner (primarily for tests).
func WithGitRunner(runner GitCommandRunner) Option {
	return func(c *Config) {
		c.GitRunner = runner
	}
}

// WithClock injects a custom clock (primarily for tests).
func WithClock(now func() time.Time) Option {
	return func(c *Config) {
		c.Now = now
	}
}

// FindSymbolRequest specifies parameters for find_symbol.
type FindSymbolRequest struct {
	Symbol      string   `json:"symbol"`
	MatchMode   string   `json:"match_mode,omitempty"`
	EntityType  string   `json:"entity_type,omitempty"`
	EntityTypes []string `json:"entity_types,omitempty"`
	Language    string   `json:"language,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	Offset      int      `json:"offset,omitempty"`
	Fields      []string `json:"fields,omitempty"`
	RepoID      string   `json:"repo_id,omitempty"`
}

// FindSymbolData is the canonical response payload for find_symbol.
type FindSymbolData struct {
	Store      string                     `json:"store"`
	Symbol     string                     `json:"symbol"`
	MatchMode  string                     `json:"match_mode"`
	Items      []localsqlite.SymbolRecord `json:"items"`
	Count      int                        `json:"count"`
	Total      int                        `json:"total"`
	Limit      int                        `json:"limit"`
	Offset     int                        `json:"offset"`
	Truncated  bool                       `json:"truncated"`
	NextOffset *int                       `json:"next_offset,omitempty"`
}

// TraversalRequest specifies parameters for get_callers and get_callees.
type TraversalRequest struct {
	Symbol   string   `json:"symbol,omitempty"`
	EntityID string   `json:"entity_id,omitempty"`
	UID      string   `json:"uid,omitempty"`
	MaxDepth int      `json:"max_depth,omitempty"`
	Limit    int      `json:"limit,omitempty"`
	Offset   int      `json:"offset,omitempty"`
	Fields   []string `json:"fields,omitempty"`
	RepoID   string   `json:"repo_id,omitempty"`
}

// TraversalData is the canonical response payload for get_callers and get_callees.
type TraversalData struct {
	Store      string                     `json:"store"`
	Direction  string                     `json:"direction"`
	TargetUID  string                     `json:"target_uid"`
	Target     *localsqlite.SymbolRecord  `json:"target,omitempty"`
	MaxDepth   int                        `json:"max_depth"`
	Items      []localsqlite.TraversalHit `json:"items"`
	Count      int                        `json:"count"`
	Total      int                        `json:"total"`
	Limit      int                        `json:"limit"`
	Offset     int                        `json:"offset"`
	Truncated  bool                       `json:"truncated"`
	NextOffset *int                       `json:"next_offset,omitempty"`
}

// FindFunctionCallChainRequest specifies parameters for find_function_call_chain.
type FindFunctionCallChainRequest struct {
	Start         string   `json:"start,omitempty"`
	StartEntityID string   `json:"start_entity_id,omitempty"`
	End           string   `json:"end,omitempty"`
	EndEntityID   string   `json:"end_entity_id,omitempty"`
	MaxDepth      int      `json:"max_depth,omitempty"`
	Limit         int      `json:"limit,omitempty"`
	Offset        int      `json:"offset,omitempty"`
	Fields        []string `json:"fields,omitempty"`
	RepoID        string   `json:"repo_id,omitempty"`
	CrossRepo     bool     `json:"cross_repo,omitempty"`
	StartRepoID   string   `json:"start_repo_id,omitempty"`
	EndRepoID     string   `json:"end_repo_id,omitempty"`
}

// CallChainData is the canonical response payload for find_function_call_chain.
type CallChainData struct {
	Store      string                  `json:"store"`
	StartUID   string                  `json:"start_uid"`
	EndUID     string                  `json:"end_uid"`
	MaxDepth   int                     `json:"max_depth"`
	Chains     []localsqlite.CallChain `json:"chains"`
	Count      int                     `json:"count"`
	Total      int                     `json:"total"`
	Limit      int                     `json:"limit"`
	Offset     int                     `json:"offset"`
	Truncated  bool                    `json:"truncated"`
	NextOffset *int                    `json:"next_offset,omitempty"`
}

// FindDeadCodeRequest specifies parameters for find_dead_code.
type FindDeadCodeRequest struct {
	ScopePrefix          string   `json:"scope_prefix,omitempty"`
	ExcludeDecoratedWith []string `json:"exclude_decorated_with,omitempty"`
	Limit                int      `json:"limit,omitempty"`
	Offset               int      `json:"offset,omitempty"`
	Fields               []string `json:"fields,omitempty"`
	RepoID               string   `json:"repo_id,omitempty"`
}

// DeadCodeData is the canonical response payload for find_dead_code.
type DeadCodeData struct {
	Store                string                           `json:"store"`
	ScopePrefix          string                           `json:"scope_prefix,omitempty"`
	ExcludeDecoratedWith []string                         `json:"exclude_decorated_with,omitempty"`
	Items                []localsqlite.SymbolRecord       `json:"items"`
	Count                int                              `json:"count"`
	Total                int                              `json:"total"`
	Limit                int                              `json:"limit"`
	Offset               int                              `json:"offset"`
	Truncated            bool                             `json:"truncated"`
	NextOffset           *int                             `json:"next_offset,omitempty"`
	TestOnlyConsumers    []exactdeadcode.Candidate        `json:"test_only_consumers,omitempty"`
	TotalTestOnly        int                              `json:"total_test_only,omitempty"`
	Suppressed           []exactdeadcode.SuppressedSymbol `json:"suppressed,omitempty"`
	SuppressedTruncated  bool                             `json:"suppressed_truncated,omitempty"`
	Analysis             *exactdeadcode.Analysis          `json:"analysis,omitempty"`
}

// GetIndexStatusRequest specifies parameters for get_index_status.
type GetIndexStatusRequest struct {
	Fields []string `json:"fields,omitempty"`
}

// IndexStatusData is the canonical response payload for get_index_status.
type IndexStatusData struct {
	Store        string                      `json:"store"`
	Status       localsqlite.IndexStatus     `json:"status"`
	Freshness    localsqlite.FreshnessReport `json:"freshness"`
	QueryMetrics MetricsSnapshot             `json:"query_metrics"`
}

// Canonical wirecontract/codegraph DTO aliases shared across local SQLite and
// hosted Neo4j surfaces.
type (
	LineRange            = codegraph.LineRange
	ChangedFile          = codegraph.ChangedFile
	SymbolRecord         = codegraph.SymbolRecord
	TraversalHit         = codegraph.TraversalHit
	ChangedSymbolImpact  = codegraph.ChangedSymbolImpact
	DetectChangesSummary = codegraph.DetectChangesSummary
	DetectChangesRequest = codegraph.DetectChangesRequest
	DetectChangesData    = codegraph.DetectChangesData
	RepoMapRequest       = codegraph.RepoMapRequest
	RepoMapHub           = codegraph.RepoMapHub
	ModuleCluster        = codegraph.ModuleCluster
	RepoMapData          = codegraph.RepoMapData
)

// ToolMetrics holds operator counters for one query tool.
type ToolMetrics struct {
	Calls           int64 `json:"calls"`
	Errors          int64 `json:"errors"`
	TotalDurationMS int64 `json:"total_duration_ms"`
	BudgetCuts      int64 `json:"budget_cuts"`
}

// MetricsSnapshot is an immutable snapshot of Service query metrics.
type MetricsSnapshot struct {
	TotalCalls      int64                  `json:"total_calls"`
	TotalErrors     int64                  `json:"total_errors"`
	TotalDurationMS int64                  `json:"total_duration_ms"`
	TotalBudgetCuts int64                  `json:"total_budget_cuts"`
	ByTool          map[string]ToolMetrics `json:"by_tool"`
}
