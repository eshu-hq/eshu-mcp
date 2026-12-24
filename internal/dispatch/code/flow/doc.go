// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package codeflowtools selects the core HTTP reads for code-flow tools:
// taint paths, reaching definitions, control-flow summaries, and
// program-dependence summaries over a shared request body. The core handler
// owns every bound and ambiguity rule.
package codeflowtools
