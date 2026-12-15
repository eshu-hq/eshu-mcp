// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package fields implements universal sparse-fieldset projection for MCP tool
// responses: it defines the fields input-schema property, splits and validates
// the fields argument before route selection, and projects response rows,
// bucket collections, and top-level objects before byte-budget sizing.
package fields
