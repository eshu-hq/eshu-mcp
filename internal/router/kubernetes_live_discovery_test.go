// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router_test

import (
	"context"
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/router/rank"
)

// TestFindToolDiscoversKubernetesLiveTools proves the seeded router_catalog
// ranks each live Kubernetes tool (eshu-hq/eshu#12426, #12232) into the
// top-5 find_tool candidates for Kubernetes, EKS, pod, deployment, service,
// ingress, topology, and CRD intents, as well as for the upstream intent
// phrases themselves.
func TestFindToolDiscoversKubernetesLiveTools(t *testing.T) {
	t.Parallel()

	tools := registry.Definitions()
	r := rank.New(tools, registry.RouterCatalog())
	allow := func(string) bool { return true }

	cases := []struct {
		intent  string
		anchors router.Anchors
		want    string
	}{
		{intent: "list live kubernetes objects", want: "list_kubernetes_resources"},
		{intent: "pods on node", want: "list_kubernetes_resources"},
		{intent: "what is running in the cluster", want: "list_kubernetes_resources"},
		{intent: "list pods in eks cluster", want: "list_kubernetes_resources"},
		{intent: "live kubernetes deployments in namespace", want: "list_kubernetes_resources"},
		{intent: "kubernetes services and ingresses in the cluster", want: "list_kubernetes_resources"},
		{intent: "list crd custom resource objects in kubernetes", want: "list_kubernetes_resources"},
		{intent: "count kubernetes objects by kind", want: "count_kubernetes_resources"},
		{intent: "how many pods per namespace", want: "count_kubernetes_resources"},
		{intent: "count eks deployments by cluster", want: "count_kubernetes_resources"},
		{intent: "kubernetes object topology", want: "get_kubernetes_topology"},
		{intent: "what does this pod connect to", want: "get_kubernetes_topology"},
		{intent: "service ingress and secrets for a workload", want: "get_kubernetes_topology"},
		{intent: "kubernetes deployment topology ingress service", want: "get_kubernetes_topology"},
		{intent: "kubernetes pods", anchors: router.Anchors{WorkloadID: "workload-1"}, want: "list_kubernetes_resources"},
		{intent: "kubernetes pods", anchors: router.Anchors{RepoID: "repo-1"}, want: "list_kubernetes_resources"},
	}
	for _, tc := range cases {
		t.Run(tc.intent, func(t *testing.T) {
			t.Parallel()

			got, err := r.Rank(context.Background(), router.Query{Intent: tc.intent, Anchors: tc.anchors, Limit: 5}, tools, allow)
			if err != nil {
				t.Fatalf("Rank(%q) error = %v", tc.intent, err)
			}
			names := make([]string, 0, len(got))
			for _, cand := range got {
				if cand.Name == tc.want {
					return
				}
				names = append(names, cand.Name)
			}
			t.Errorf("Rank(%q, anchors=%+v) top-5 = %v, want %s included", tc.intent, tc.anchors, names, tc.want)
		})
	}
}
