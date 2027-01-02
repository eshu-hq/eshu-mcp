// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package eshumcp

import (
	"reflect"
	"testing"
)

// liveK8sFilterDescriptions are the filter property descriptions
// list_kubernetes_resources and count_kubernetes_resources share, verbatim
// from go/internal/mcp/kubernetes/live_tools.go at eshu-hq/eshu#12232
// (4d6507d663).
var liveK8sFilterDescriptions = map[string]string{
	"cluster_id":      "Cluster ID of the live objects.",
	"namespace":       "Kubernetes namespace.",
	"kind":            "Kubernetes kind such as Deployment, Pod, Service, or Ingress.",
	"q":               "Case-insensitive substring of the object name; at least 3 characters.",
	"label":           "One label selector in key=value form.",
	"image_ref":       "Container image reference the object runs.",
	"service_account": "Service account the object runs as.",
	"node_name":       "Node the object is scheduled on.",
	"workload_id":     "Owning workload object ID.",
	"environment":     "Environment the cluster belongs to.",
	"repo_id":         "Repository whose GitOps applications deploy the objects; resolved through the graph.",
}

// liveK8sToolCase is one live Kubernetes tool's pinned served definition.
type liveK8sToolCase struct {
	name        string
	description string
	required    []string
	props       map[string]string
}

func liveK8sToolCases() []liveK8sToolCase {
	listProps := map[string]string{
		"cursor": "next_cursor from a truncated page; only valid with the same filters.",
		"limit":  "Maximum live objects to return.",
	}
	countProps := map[string]string{
		"group_by": "Column to count live objects by.",
		"limit":    "Maximum buckets to return.",
		"offset":   "Zero-based bucket offset for deterministic pagination (0..10000, default 0).",
	}
	for key, desc := range liveK8sFilterDescriptions {
		listProps[key] = desc
		countProps[key] = desc
	}
	return []liveK8sToolCase{
		{
			name:        "list_kubernetes_resources",
			description: "List live Kubernetes objects observed by the live collector, filtered by cluster, namespace, kind, name substring, label, image, service account, node, workload, environment, or deploying repository. Pages with an opaque cursor.",
			props:       listProps,
		},
		{
			name:        "count_kubernetes_resources",
			description: "Count live Kubernetes objects grouped by cluster, namespace, kind, environment, or node instance type, with freshness from the latest observation.",
			required:    []string{"group_by"},
			props:       countProps,
		},
		{
			name:        "get_kubernetes_topology",
			description: "Get the bounded graph neighborhood of one live Kubernetes object: namespace, ownership, exposure, storage, secrets, and GitOps sections, each capped and grant-filtered.",
			required:    []string{"object_id"},
			props: map[string]string{
				"object_id":  "Live object ID emitted by the Kubernetes live collector.",
				"cluster_id": "Cluster ID; required when the object ID exists in more than one cluster.",
				"limit":      "Maximum items to return per topology section (optional; omit for the server default of 25).",
			},
		},
	}
}

// TestKubernetesLiveToolsMirrorSourceSchemas pins the three live Kubernetes
// tools (eshu-hq/eshu#12426, #12232) to the upstream definitions: exact
// descriptions, the exact property set the route reads, the required list,
// limit bounds, the group_by enum, and open-world tolerance (upstream declares
// no additionalProperties on these schemas).
func TestKubernetesLiveToolsMirrorSourceSchemas(t *testing.T) {
	t.Parallel()

	for _, tc := range liveK8sToolCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tool, ok := Definition(tc.name)
			if !ok {
				t.Fatalf("Definition(%s) missing", tc.name)
			}
			if tool.Description != tc.description {
				t.Errorf("Definition(%s) description mismatch:\n got: %q\nwant: %q", tc.name, tool.Description, tc.description)
			}
			assertNoAnyOf(t, tool)
			schema, ok := tool.InputSchema.(map[string]any)
			if !ok {
				t.Fatalf("Definition(%s) InputSchema is %T, want map[string]any", tc.name, tool.InputSchema)
			}
			if extra, has := schema["additionalProperties"]; has {
				t.Errorf("Definition(%s) additionalProperties = %#v, want absent (upstream schema is open-world)", tc.name, extra)
			}
			got := RequiredArguments(tc.name)
			if len(got) != len(tc.required) || (len(got) > 0 && !reflect.DeepEqual(got, tc.required)) {
				t.Errorf("RequiredArguments(%s) = %v, want %v", tc.name, got, tc.required)
			}
			props := schemaProperties(t, tool)
			if len(props) != len(tc.props)+1 {
				t.Errorf("Definition(%s) declares %d properties, want %d (route properties plus universal fields)", tc.name, len(props), len(tc.props)+1)
			}
			if _, hasFields := props["fields"]; !hasFields {
				t.Errorf("Definition(%s) missing universal fields property", tc.name)
			}
			assertPropertyDescriptions(t, tc.name, props, tc.props)
			for key := range tc.props {
				if key == "limit" || key == "offset" {
					continue
				}
				prop, ok := props[key].(map[string]any)
				if !ok || prop["type"] != "string" {
					t.Errorf("Definition(%s).%s = %#v, want a string property", tc.name, key, props[key])
				}
			}
			if _, hasLimit := tc.props["limit"]; hasLimit {
				if tc.name == "get_kubernetes_topology" {
					limitProp, ok := props["limit"].(map[string]any)
					if !ok || limitProp["type"] != "integer" || limitProp["minimum"] != float64(1) || limitProp["default"] != float64(25) {
						t.Errorf("Definition(%s).limit = %#v, want integer minimum=1 default=25", tc.name, props["limit"])
					}
				} else {
					assertIntBounds(t, tc.name, props, "limit", float64(50), 1, 200)
				}
			}
			if _, hasOffset := tc.props["offset"]; hasOffset {
				assertIntBounds(t, tc.name, props, "offset", float64(0), 0, 10000)
			}
		})
	}

	count, _ := Definition("count_kubernetes_resources")
	groupBy, ok := schemaProperties(t, count)["group_by"].(map[string]any)
	if !ok {
		t.Fatal("count_kubernetes_resources group_by property missing")
	}
	wantEnum := []any{"cluster", "namespace", "kind", "environment", "node_instance_type"}
	if !reflect.DeepEqual(groupBy["enum"], wantEnum) {
		t.Errorf("count_kubernetes_resources group_by enum = %#v, want %#v", groupBy["enum"], wantEnum)
	}
}

// TestKubernetesLiveToolsRouterCatalog pins the router_catalog rows for the
// three live Kubernetes tools: moderate cost, non-canonical (no family owns
// them upstream), and exactly the upstream intents from
// go/internal/ask/catalog/annotations_intents_iac_drift.go at 4d6507d663, so
// find_tool ranks them from the same phrases core does.
func TestKubernetesLiveToolsRouterCatalog(t *testing.T) {
	t.Parallel()

	upstream := map[string][]string{
		"list_kubernetes_resources":  {"list live kubernetes objects", "pods on node", "live kubernetes resources in namespace", "what is running in the cluster"},
		"count_kubernetes_resources": {"count kubernetes objects by kind", "how many pods per namespace", "kubernetes inventory summary"},
		"get_kubernetes_topology":    {"kubernetes object topology", "what does this pod connect to", "service ingress and secrets for a workload"},
	}
	catalog := RouterCatalog()
	for name, wantIntents := range upstream {
		entry, ok := catalog[name]
		if !ok {
			t.Errorf("RouterCatalog() missing %s", name)
			continue
		}
		if entry.Cost != "moderate" || entry.Canonical {
			t.Errorf("RouterCatalog()[%s] cost=%q canonical=%v, want moderate non-canonical", name, entry.Cost, entry.Canonical)
		}
		if !reflect.DeepEqual(entry.Intents, wantIntents) {
			t.Errorf("RouterCatalog()[%s] intents = %q, want upstream %q", name, entry.Intents, wantIntents)
		}
	}
}
