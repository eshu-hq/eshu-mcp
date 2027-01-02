// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package localsqlite provides a pure-Go, read-only SQLite (v1/v2) reader for
// the local code-graph cache produced by `eshu local index`.
//
// It resolves canonical git common-dir / worktree identities under
// `${ESHU_HOME}/local/codegraph/<common_dir_id>/<worktree_id>/graph.sqlite`,
// opens existing databases strictly read-only (`mode=ro`, `query_only=ON`,
// `foreign_keys=ON`, `busy_timeout=5000`), fails closed on missing databases
// ([ErrNotIndexed]) or schema version / required-table mismatches
// ([ErrSchemaMismatch]), tracks path-wide SCIP call-edge provenance across
// recursive CTE traversals (never conflating [ResolutionCompilerGo] with SCIP),
// accepts depth-1 `REFERENCES` edges (never recursing past depth 1) and
// distinct-line `file:*` callers in [Store.GetCallers] (never promoting
// `REFERENCES` hops to SCIP exactness), deduplicates multi-line call edges in
// [Store.FindCallChains] with deterministic precedence while reporting
// recursive-CTE walk-cap truncation via [CallChainResult], reads `scip_covered_files:<worktree_id>` and
// fail-closed coverage-gap metadata (`skipped_files:<worktree_id>`,
// `skipped_file_blockers:<worktree_id>`,
// `unsupported_files:<worktree_id>` — canonical
// `{"total":N,"by_extension":{...}}` plus legacy integer/array forms — and
// `unsupported_extensions:<worktree_id>`),
// loads consistent Schema v2 dead-code snapshots inside a single read-only
// SQLite transaction ([Store.LoadDeadCodeSnapshot], failing closed on corrupt
// meta JSON), and executes bounded queries (including scope-filtered
// [Store.FindDeadCode]) plus read-only working-tree freshness verification
// across go_ast, tree_sitter, lexical, and scip extractors.
package localsqlite
