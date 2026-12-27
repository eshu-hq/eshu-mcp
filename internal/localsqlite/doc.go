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
// recursive CTE traversals (never conflating storage-only [ResolutionCompilerGo]
// with SCIP) and `scip_covered_files:<worktree_id>` metadata, loads consistent
// Schema v2 dead-code snapshots inside a single read-only SQLite transaction
// ([Store.LoadDeadCodeSnapshot], failing closed on corrupt meta JSON), and
// executes bounded queries (including scope-filtered [Store.FindDeadCode]) plus
// read-only working-tree freshness verification across go_ast, tree_sitter,
// lexical, and scip extractors.
package localsqlite
