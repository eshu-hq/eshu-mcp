// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	kubernetestools "github.com/eshu-hq/eshu-mcp/internal/dispatch/kubernetes"
	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// kubernetesCorrelationsRoute adapts the child package's Kubernetes request
// selection (list_kubernetes_correlations plus the live-object reads
// list_kubernetes_resources, count_kubernetes_resources, and
// get_kubernetes_topology) into the root dispatcher's transport route.
func kubernetesCorrelationsRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	return adaptChildRoute(kubernetestools.Route(toolName, routecontract.Arguments(args)))
}
