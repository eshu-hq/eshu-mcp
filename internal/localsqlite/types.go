// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"errors"

	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
)

// Supported SQLite PRAGMA user_version range for the local code-graph reader.
// Any version outside [MinSchemaVersion, MaxSchemaVersion] or missing required
// tables fails closed with ErrSchemaMismatch.
const (
	MinSchemaVersion = 1
	MaxSchemaVersion = 2
	SchemaVersion    = MaxSchemaVersion
)

// Extractor constants identify how facts for a file or symbol were produced.
const (
	ExtractorGoAST      = codegraph.ExtractorGoAST
	ExtractorTreeSitter = codegraph.ExtractorTreeSitter
	ExtractorLexical    = codegraph.ExtractorLexical
	ExtractorSCIP       = codegraph.ExtractorSCIP
)

// Edge kind constants represent structural relationships stored in SQLite v1.
const (
	EdgeKindCalls      = "CALLS"
	EdgeKindImports    = "IMPORTS"
	EdgeKindInherits   = "INHERITS"
	EdgeKindReferences = "REFERENCES"
)

// ResolutionMethod values form the closed ADR local provenance set plus
// compiler-exact SCIP call edges.
const (
	ResolutionSameFile        = codegraph.ResolutionSameFile
	ResolutionImportBinding   = codegraph.ResolutionImportBinding
	ResolutionScopeUniqueName = codegraph.ResolutionScopeUniqueName
	ResolutionRepoUniqueName  = codegraph.ResolutionRepoUniqueName
	ResolutionSCIP            = codegraph.ResolutionSCIP

	// ResolutionCompilerGo identifies call edges resolved by `eshu local index
	// --go-typecheck` (go/types + SSA/RTA). Traversal and call-chain tools
	// (get_callers, get_callees, find_function_call_chain) preserve it on wire
	// responses while capping truth.level at derived; detect_changes continues
	// normalizing it alongside scip onto the 4-value wirecontract/codegraph enum.
	ResolutionCompilerGo = "compiler_go"
)

// Typed sentinel errors surfaced by localsqlite (always wrapped with %w).
var (
	ErrStoreBusy      = errors.New("localsqlite store busy")
	ErrSchemaMismatch = errors.New("localsqlite schema version mismatch")
	ErrNotIndexed     = errors.New("localsqlite worktree not indexed")
)

// WorktreeIdentity identifies one git worktree (or standalone directory) and
// its isolated SQLite cache path under ${ESHU_HOME}/local/codegraph/.
type WorktreeIdentity struct {
	CommonDir    string `json:"common_dir"`
	WorktreeRoot string `json:"worktree_root"`
	CommonDirID  string `json:"common_dir_id"`
	WorktreeID   string `json:"worktree_id"`
	DBPath       string `json:"db_path"`
}

// LineRange is a 1-based inclusive source line interval.
type LineRange = codegraph.LineRange

// SymbolRecord represents one indexed code symbol node.
type SymbolRecord = codegraph.SymbolRecord

// SymbolQuery specifies filters for FindSymbols.
type SymbolQuery struct {
	Symbol      string
	MatchMode   string // "exact" (default) or "fuzzy"
	EntityTypes []string
	Language    string
	Limit       int
	Offset      int
}

// TraversalHit is one caller or callee discovered by a bounded recursive CTE.
// AllHopsSCIP is an internal provenance flag omitted from wire JSON so the
// serialized shape remains byte-identical to wirecontract/codegraph.TraversalHit.
type TraversalHit struct {
	Symbol           SymbolRecord `json:"symbol"`
	Depth            int          `json:"depth"`
	ResolutionMethod string       `json:"resolution_method"`
	CallLine         int          `json:"call_line,omitempty"`
	AllHopsSCIP      bool         `json:"-"`
}

// CallChain is one bounded call path from start to end symbol.
type CallChain struct {
	Depth             int            `json:"depth"`
	Nodes             []SymbolRecord `json:"nodes"`
	ResolutionMethods []string       `json:"resolution_methods"`
}

// CallChainResult holds bounded call chains plus recursive-CTE walk metadata.
// WalkTruncated is true when the recursive walk reached its row cap before
// exhausting the search space, meaning additional paths may exist.
type CallChainResult struct {
	Chains        []CallChain
	Total         int
	WalkRows      int
	WalkTruncated bool
}

// DeadCodeQuery specifies filters for FindDeadCode.
type DeadCodeQuery struct {
	ScopePrefix          string
	ExcludeDecoratedWith []string
	Limit                int
	Offset               int
}

// DeadCodeResult holds bounded dead-code candidates plus the count of
// candidates excluded by v2 symbol_roots entries (always 0 on v1 databases).
type DeadCodeResult struct {
	Items               []SymbolRecord
	Total               int
	SymbolRootsExcluded int
}

// HubRecord describes a high fan-in symbol for get_repo_map.
type HubRecord struct {
	Symbol   SymbolRecord `json:"symbol"`
	InDegree int          `json:"in_degree"`
	OutCount int          `json:"out_degree"`
}

// ModuleCluster describes one cohesive directory/module summary for get_repo_map.
type ModuleCluster = codegraph.ModuleCluster

// FreshnessReport reports whether the SQLite index matches the working tree.
type FreshnessReport struct {
	State          string `json:"state"` // "fresh", "stale", "unavailable"
	IndexedHeadSHA string `json:"indexed_head_sha,omitempty"`
	CurrentHeadSHA string `json:"current_head_sha,omitempty"`
	ChangedFiles   int    `json:"changed_files"`
	DeletedFiles   int    `json:"deleted_files"`
	Reason         string `json:"reason,omitempty"`
}

// StoreMetrics holds in-process operator telemetry counters for a Store.
type StoreMetrics struct {
	QueriesTotal int64 `json:"queries_total"`
	BusyRetries  int64 `json:"busy_retries"`
}

// SkippedFileBlocker describes one source file the indexer skipped and why.
type SkippedFileBlocker struct {
	Path        string `json:"path"`
	BlockerKind string `json:"blocker_kind"`
	Detail      string `json:"detail"`
}

// IndexStatus summarizes the current persisted state of a local SQLite index.
type IndexStatus struct {
	Store                  string               `json:"store"` // always "sqlite"
	SchemaVersion          int                  `json:"schema_version"`
	WorktreeID             string               `json:"worktree_id"`
	WorktreeRoot           string               `json:"worktree_root"`
	HeadSHA                string               `json:"head_sha,omitempty"`
	IndexedAt              string               `json:"indexed_at,omitempty"`
	FileCount              int                  `json:"file_count"`
	NodeCount              int                  `json:"node_count"`
	EdgeCount              int                  `json:"edge_count"`
	Languages              []string             `json:"languages,omitempty"`
	Extractors             []string             `json:"extractors,omitempty"`
	SCIPCoveredFiles       []string             `json:"scip_covered_files,omitempty"`
	AllFilesSCIPCovered    bool                 `json:"all_files_scip_covered,omitempty"`
	SkippedFiles           []string             `json:"skipped_files,omitempty"`
	SkippedFileBlockers    []SkippedFileBlocker `json:"skipped_file_blockers,omitempty"`
	UnsupportedFileCount   int                  `json:"unsupported_file_count,omitempty"`
	UnsupportedExtensions  []string             `json:"unsupported_extensions,omitempty"`
	UnsupportedByExtension map[string]int       `json:"unsupported_by_extension,omitempty"`
	Metrics                StoreMetrics         `json:"metrics"`
}

// Reader defines the read-only query seam consumed by internal/localquery.
// *Store implements Reader.
type Reader interface {
	WorktreeRoot() string
	CheckFreshness(ctx context.Context, worktreeRoot string) (FreshnessReport, error)
	FindSymbols(ctx context.Context, req SymbolQuery) ([]SymbolRecord, int, error)
	SymbolsByFileRanges(ctx context.Context, relPath string, ranges []LineRange) ([]SymbolRecord, error)
	GetCallers(ctx context.Context, uid string, maxDepth, limit, offset int) ([]TraversalHit, int, error)
	GetCallees(ctx context.Context, uid string, maxDepth, limit, offset int) ([]TraversalHit, int, error)
	FindCallChains(ctx context.Context, startUID, endUID string, maxDepth, limit, offset int) (CallChainResult, error)
	FindDeadCode(ctx context.Context, req DeadCodeQuery) (DeadCodeResult, error)
	LoadDeadCodeSnapshot(ctx context.Context) (exactdeadcode.Snapshot, error)
	TopHubs(ctx context.Context, limit int) ([]HubRecord, error)
	ModuleClusters(ctx context.Context, limit int) ([]ModuleCluster, error)
	Status(ctx context.Context) (IndexStatus, error)
}
