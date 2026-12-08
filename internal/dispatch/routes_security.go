// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	securitytools "github.com/eshu-hq/eshu-mcp/internal/dispatch/security"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// securityRoute adapts the child package's security posture request selection
// into the root dispatcher's transport route.
func securityRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	return adaptChildRoute(securitytools.Route(toolName, routecontract.Arguments(args)))
}
