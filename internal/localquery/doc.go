// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package localquery implements the transport-free 8-tool local code-graph
// query engine backed by [localsqlite.Reader].
//
// Supported tools: detect_changes, get_repo_map, find_symbol, get_callers,
// get_callees, find_function_call_chain, find_dead_code, and get_index_status.
//
// Wire payloads match the canonical wirecontract/codegraph DTOs and JSON
// schemas byte-for-byte, wrapped in wirecontract.ResponseEnvelope with honest
// local_lightweight truth envelopes across go_ast, tree_sitter, and lexical
// extractors.
package localquery
