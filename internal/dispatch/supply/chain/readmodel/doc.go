// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package readmodel selects the core HTTP reads for supply-chain read-model
// tools: advisories, vulnerability detail, SBOM components, code-scanning
// alerts, and secret-scanning alerts (the eshu-hq/eshu#12259 advisory-catalog
// parity tools and the migration 497/498 supply-chain read-model search tools).
// It validates typed arguments before route selection.
//
// Ported from go/internal/mcp/supply/chain/readmodel at eshu#12259; see
// docs/internal/parity.md.
package readmodel
