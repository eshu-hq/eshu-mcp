// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	supplychainevidencetools "github.com/eshu-hq/eshu-mcp/internal/dispatch/supply/chain/evidence"
	supplychainreadmodeltools "github.com/eshu-hq/eshu-mcp/internal/dispatch/supply/chain/readmodel"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// supplyChainEvidenceRoute adapts the child package's supply-chain evidence
// request into the root dispatcher's transport route. The family's five arms
// (the vulnerability-scanner read contract, the advisory-evidence listing,
// and the SBOM/attestation attachment listing, count, and inventory) lived in
// this file and dispatch_sbom_attachment_aggregates.go before the extraction;
// this file's name is reused as the adapter's home, and
// dispatch_sbom_attachment_aggregates.go is removed, rather than adding a new
// dispatch file, so the root non-test file count moves by exactly the one
// file this extraction actually removes.
func supplyChainEvidenceRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	return adaptChildRoute(supplychainevidencetools.Route(toolName, routecontract.Arguments(args)))
}

// supplyChainReadModelRoute adapts the supply-chain read-model child package's
// requests (eshu-hq/eshu#12259) into the root dispatcher's transport route,
// propagating typed parameter validation errors such as a non-boolean kev.
func supplyChainReadModelRoute(toolName string, args map[string]any) (*routecontract.Request, bool, error) {
	request, handled, err := supplychainreadmodeltools.Route(toolName, routecontract.Arguments(args))
	if !handled || err != nil {
		return nil, handled, err
	}
	adapted, handled := adaptChildRoute(request, handled)
	return adapted, handled, nil
}
