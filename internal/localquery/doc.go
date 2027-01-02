// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package localquery implements the transport-free 8-tool local code-graph
// query engine backed by [localsqlite.Reader].
//
// Supported tools: detect_changes, get_repo_map, find_symbol, get_callers,
// get_callees, find_function_call_chain, find_dead_code, and get_index_status.
//
// Request and response DTOs for detect_changes and get_repo_map alias the
// canonical `github.com/eshu-hq/eshu-sdk/wirecontract/codegraph` types directly
// and validate against its validators and Draft 2020-12 JSON Schemas. All
// responses wrap payloads in wirecontract.ResponseEnvelope with honest
// local_lightweight truth envelopes across go_ast, tree_sitter (12-language
// parity allowlist), lexical, SCIP, and compiler_go provenance.
// Traversal and call-chain tools preserve compiler_go and scip on wire
// responses (keeping compiler_go capped at derived), while detect_changes
// normalizes both onto the 4-value wirecontract/codegraph enum. On Schema v2
// databases, `find_dead_code` evaluates
// `github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode` over a single
// read-only SQLite transaction snapshot with optional `scope_prefix` and
// certifies `exact` only on fresh, untruncated, offset-0, zero-blocker
// non-empty Go-only scopes (including covered test-only Go scopes, which
// certify 0 dead matching core CLI parity; empty, mixed-language, and non-Go
// scopes conservatively take the heuristic SQL path with
// exactness_certified=false).
package localquery
