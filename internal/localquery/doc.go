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
// local_lightweight truth envelopes across go_ast, tree_sitter (C3.8
// per-language parity allowlist), lexical, SCIP, and storage-only compiler_go
// (normalized before wire serialization, never promoted to exact) provenance.
package localquery
