// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package deadcodetools selects the core HTTP reads for dead-code tools
// (find_dead_code, investigate_dead_code, and find_cross_repo_dead_code) and
// owns DefaultLimit, the MCP response-budget page size shared with the
// dead_code relationship reader.
package deadcodetools
