// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	codeownerstools "github.com/eshu-hq/eshu-mcp/internal/dispatch/code/owners"
	ownershiptools "github.com/eshu-hq/eshu-mcp/internal/dispatch/ownership"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// codeownersRoute adapts the child package's CODEOWNERS ownership request into
// the root dispatcher's transport route.
func codeownersRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	return adaptChildRoute(codeownerstools.Route(toolName, routecontract.Arguments(args)))
}

// ownershipRoute adapts the child package's batch resource ownership resolution
// request into the root dispatcher's transport route (#12463).
func ownershipRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	return adaptChildRoute(ownershiptools.Route(toolName, routecontract.Arguments(args)))
}
