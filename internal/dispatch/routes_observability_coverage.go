// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	observabilityassettools "github.com/eshu-hq/eshu-mcp/internal/dispatch/observability/assets"
	observabilitycoveragetools "github.com/eshu-hq/eshu-mcp/internal/dispatch/observability/coverage"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// observabilityCoverageRoute adapts the child package's observability-coverage
// request into the root dispatcher's transport route.
func observabilityCoverageRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	return adaptChildRoute(observabilitycoveragetools.Route(toolName, routecontract.Arguments(args)))
}

// observabilityAssetsRoute adapts the child package's fleet observability
// assets request into the root dispatcher's transport route (#12237).
func observabilityAssetsRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	return adaptChildRoute(observabilityassettools.Route(toolName, routecontract.Arguments(args)))
}
