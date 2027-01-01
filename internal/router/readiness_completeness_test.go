// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"testing"

	registry "github.com/eshu-hq/eshu-mcp"
)

// intentionallyUnmappedReadinessTools is the explicit allowlist of registered
// tools that legitimately report collector_readiness "unknown": generic
// graph/query tools, platform status/catalog tools, and composite resolvers
// not backed by a single collector family (see toolCollectorKinds). Adding a
// collector-backed tool without mapping it fails the completeness ratchet
// below (#140); remove an entry here when the tool gains a mapping.
var intentionallyUnmappedReadinessTools = map[string]bool{
	// Generic graph query and visualization tools.
	"execute_cypher_query":                true,
	"visualize_graph_query":               true,
	"search_registry_bundles":             true,
	"get_ecosystem_overview":              true,
	"get_graph_summary_packet":            true,
	"get_relationship_evidence":           true,
	"derive_visualization_packet":         true,
	"get_generation_lifecycle":            true,
	"get_changed_since":                   true,
	"resolve_entity":                      true,
	"get_entity_context":                  true,
	"build_evidence_citation_packet":      true,
	"list_query_playbooks":                true,
	"resolve_query_playbook":              true,
	"list_investigation_workflows":        true,
	"resolve_investigation_workflow":      true,
	"list_component_extensions":           true,
	"get_component_extension_diagnostics": true,
	"list_relationship_edges":             true,
	"ask":                                 true,
	// Registered correlation rule packs: registry config, not collector-backed.
	"list_rule_packs":    true,
	"describe_rule_pack": true,
	// Platform status, catalog, and operator tools.
	"list_collector_extraction_readiness": true,
	"get_collector_extraction_readiness":  true,
	"list_fact_schema_versions":           true,
	"get_fact_schema_version":             true,
	"list_collectors":                     true,
	"list_ingesters":                      true,
	"get_ingester_status":                 true,
	"get_index_status":                    true,
	"get_hosted_readiness":                true,
	"get_collector_readiness":             true,
	"get_operator_control_plane":          true,
	"list_dead_letter_work_items":         true,
	"list_reducer_input_invalid_facts":    true,
	"list_changed_since_poisoned_links":   true,
	"get_freshness_causality":             true,
	"get_hosted_governance_status":        true,
	"get_answer_narration_status":         true,
	"get_capability_catalog":              true,
	"get_surface_inventory":               true,
	// Composite ownership resolution across resource types, not one collector.
	"resolve_resource_owners": true,
}

// TestToolCollectorKindsCompletenessRatchet fails when a registered tool is
// neither mapped in toolCollectorKinds nor explicitly allowlisted above, and
// when an allowlist entry is stale (unregistered or since mapped).
func TestToolCollectorKindsCompletenessRatchet(t *testing.T) {
	t.Parallel()

	registered := make(map[string]bool)
	for _, name := range registry.ToolNames() {
		registered[name] = true
		if _, mapped := toolCollectorKinds[name]; mapped {
			continue
		}
		if !intentionallyUnmappedReadinessTools[name] {
			t.Errorf("tool %q is neither in toolCollectorKinds nor intentionallyUnmappedReadinessTools; map it to its collector kinds or allowlist it with justification", name)
		}
	}
	for name := range intentionallyUnmappedReadinessTools {
		if !registered[name] {
			t.Errorf("intentionallyUnmappedReadinessTools contains unregistered tool %q", name)
		}
		if _, mapped := toolCollectorKinds[name]; mapped {
			t.Errorf("intentionallyUnmappedReadinessTools contains mapped tool %q; remove the stale allowlist entry", name)
		}
	}
}
