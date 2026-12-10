# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for #12237 (fleet observability & PagerDuty APIs).

Mirrors the seven fleet observability and PagerDuty read-model tools upstream
eshu serves since eshu-hq/eshu#12237:

- list_observability_dashboards -> GET /api/v0/observability/dashboards
- list_observability_rules      -> GET /api/v0/observability/rules
- list_observability_signals    -> GET /api/v0/observability/signals
- list_incidents                -> GET /api/v0/incidents
- list_pagerduty_services       -> GET /api/v0/incidents/services
- list_escalation_policies      -> GET /api/v0/incidents/escalation-policies
- get_oncall_schedule           -> GET /api/v0/incidents/oncall

Definitions (descriptions and input schemas) are verbatim from
go/internal/mcp/observability/assets/tools.go and
go/internal/mcp/tools_incident_context.go at eshu#12237.
Router catalog rows carry upstream's cost (moderate), non-canonical flag, and
intents verbatim from go/internal/ask/catalog/annotations_intents_iac_drift.go.
Every entry is conditional on its pre-overlay state, so re-running over
already-updated or future upstream seed facts is a no-op.
"""

import copy

DASHBOARDS_TOOL = "list_observability_dashboards"
RULES_TOOL = "list_observability_rules"
SIGNALS_TOOL = "list_observability_signals"
INCIDENTS_TOOL = "list_incidents"
PD_SERVICES_TOOL = "list_pagerduty_services"
ESCALATION_POLICIES_TOOL = "list_escalation_policies"
ONCALL_SCHEDULE_TOOL = "get_oncall_schedule"

TOOL_NAMES = (
    DASHBOARDS_TOOL,
    RULES_TOOL,
    SIGNALS_TOOL,
    INCIDENTS_TOOL,
    PD_SERVICES_TOOL,
    ESCALATION_POLICIES_TOOL,
    ONCALL_SCHEDULE_TOOL,
)


def _str(description):
    return {"description": description, "type": "string"}


def _limit(description):
    return {
        "default": 50,
        "description": description,
        "maximum": 200,
        "minimum": 1,
        "type": "integer",
    }


def _obs_filter_properties(asset_kind_description, asset_kind_enum):
    asset_kind_prop = {
        "description": asset_kind_description,
        "enum": list(asset_kind_enum),
        "type": "string",
    }
    return {
        "asset_kind": asset_kind_prop,
        "cursor": _str(
            "Opaque next_cursor from a truncated page; only valid with the same filters."
        ),
        "limit": _limit("Maximum observability assets to return."),
        "namespace": _str("Kubernetes or service namespace associated with the asset."),
        "pagerduty_service_id": _str(
            "PagerDuty service ID to bind through PAGES_SERVICE edges."
        ),
        "provider": _str(
            "Observability provider such as grafana, prometheus, mimir, loki, or tempo."
        ),
        "q": _str(
            "Case-insensitive substring of the asset title or name; at least 3 characters."
        ),
        "repo_id": _str(
            "Repository ID to bind through runbook DOCUMENTED_IN, OWNED_BY_REPO, and repository workload edges."
        ),
        "scope_id": _str("Ingestion scope ID owning the asset."),
        "service_name": _str("Service name associated with the asset."),
        "severity": _str("Rule or alert severity such as critical, warning, or info."),
        "state": _str(
            "Observed asset state such as firing, pending, inactive, up, or down."
        ),
        "workload_id": _str(
            "Workload or KubernetesWorkload ID to bind through #12236 observability topology edges."
        ),
    }


DEFINITIONS = {
    DASHBOARDS_TOOL: {
        "description": (
            "List fleet observability dashboards from observability_assets_current, filtered by "
            "title/name substring, provider, state, severity, namespace, service, scope, workload, "
            "repository, or PagerDuty service. Pages with an opaque keyset cursor."
        ),
        "inputSchema": {
            "properties": _obs_filter_properties(
                "Optional asset kind narrowing; only dashboard is valid on this tool.",
                ["dashboard"],
            ),
            "type": "object",
        },
        "name": DASHBOARDS_TOOL,
    },
    RULES_TOOL: {
        "description": (
            "List fleet observability alert rules, recording rules, and active alerts from "
            "observability_assets_current, filtered by title/name substring, provider, state, "
            "severity, namespace, service, scope, asset kind, workload, repository, or PagerDuty "
            "service. Pages with an opaque keyset cursor."
        ),
        "inputSchema": {
            "properties": _obs_filter_properties(
                "Optional rule kind narrowing.",
                ["alert_rule", "recording_rule", "active_alert"],
            ),
            "type": "object",
        },
        "name": RULES_TOOL,
    },
    SIGNALS_TOOL: {
        "description": (
            "List fleet observability log streams, traced services, service graph edges, and "
            "scrape targets from observability_assets_current, filtered by title/name substring, "
            "provider, state, severity, namespace, service, scope, asset kind, workload, "
            "repository, or PagerDuty service. Pages with an opaque keyset cursor."
        ),
        "inputSchema": {
            "properties": _obs_filter_properties(
                "Optional signal kind narrowing.",
                ["log_stream", "traced_service", "service_graph_edge", "scrape_target"],
            ),
            "type": "object",
        },
        "name": SIGNALS_TOOL,
    },
    INCIDENTS_TOOL: {
        "description": (
            "List incidents from the indexed incidents_current read model, filtered by title "
            "substring, provider, status, severity, urgency, service, escalation policy, team, "
            "scope, or creation time window. Pages deterministically with an opaque filter-bound cursor."
        ),
        "inputSchema": {
            "properties": {
                "cursor": _str(
                    "next_cursor from a truncated page; only valid with the same filters."
                ),
                "escalation_policy_id": _str("PagerDuty escalation policy identifier."),
                "limit": _limit("Maximum incident rows to return."),
                "provider": _str("Incident provider (for example pagerduty)."),
                "q": _str(
                    "Case-insensitive substring of the incident title; at least 3 characters."
                ),
                "scope_id": _str("Ingestion scope identifier."),
                "service_id": _str("Provider service identifier."),
                "service_name": _str("Exact provider service name."),
                "severity": _str("Incident severity or priority label."),
                "since": _str("Optional RFC3339 lower bound on incident created_at."),
                "status": _str(
                    "Incident status (for example triggered, acknowledged, resolved)."
                ),
                "team_id": _str("PagerDuty team identifier."),
                "until": _str("Optional RFC3339 upper bound on incident created_at."),
                "urgency": _str("Incident urgency (for example high, low)."),
            },
            "type": "object",
        },
        "name": INCIDENTS_TOOL,
    },
    PD_SERVICES_TOOL: {
        "description": (
            "List PagerDuty technical and business services from the indexed "
            "pagerduty_entities_current read model, filtered by name substring, service ID, "
            "escalation policy, team, service type, or scope. Pages with an opaque cursor."
        ),
        "inputSchema": {
            "properties": {
                "cursor": _str(
                    "next_cursor from a truncated page; only valid with the same filters."
                ),
                "escalation_policy_id": _str("PagerDuty escalation policy identifier."),
                "limit": _limit("Maximum PagerDuty services to return."),
                "q": _str(
                    "Case-insensitive substring of the service name; at least 3 characters."
                ),
                "scope_id": _str("Ingestion scope identifier."),
                "service_id": _str("PagerDuty service identifier."),
                "service_type": _str(
                    "PagerDuty service type (for example service or business_service)."
                ),
                "team_id": _str("PagerDuty team identifier."),
            },
            "type": "object",
        },
        "name": PD_SERVICES_TOOL,
    },
    ESCALATION_POLICIES_TOOL: {
        "description": (
            "List PagerDuty escalation policies from the indexed pagerduty_entities_current read "
            "model, filtered by name substring, service ID, team, or scope. Pages with an opaque cursor."
        ),
        "inputSchema": {
            "properties": {
                "cursor": _str(
                    "next_cursor from a truncated page; only valid with the same filters."
                ),
                "limit": _limit("Maximum escalation policies to return."),
                "q": _str(
                    "Case-insensitive substring of the escalation policy name; at least 3 characters."
                ),
                "scope_id": _str("Ingestion scope identifier."),
                "service_id": _str(
                    "PagerDuty service identifier linked to the escalation policy."
                ),
                "team_id": _str("PagerDuty team identifier."),
            },
            "type": "object",
        },
        "name": ESCALATION_POLICIES_TOOL,
    },
    ONCALL_SCHEDULE_TOOL: {
        "description": (
            "Get PagerDuty on-call schedules and active responder rosters (display names and user "
            "IDs only; phone numbers, SMS endpoints, and private emails are never returned) from "
            "pagerduty_entities_current. Filter by schedule ID, escalation policy, service ID, "
            "team, name substring, or scope."
        ),
        "inputSchema": {
            "properties": {
                "cursor": _str(
                    "next_cursor from a truncated page; only valid with the same filters."
                ),
                "escalation_policy_id": _str("PagerDuty escalation policy identifier."),
                "limit": _limit("Maximum on-call schedules to return."),
                "q": _str(
                    "Case-insensitive substring of the schedule name; at least 3 characters."
                ),
                "schedule_id": _str("PagerDuty schedule identifier."),
                "scope_id": _str("Ingestion scope identifier."),
                "service_id": _str(
                    "PagerDuty service identifier whose escalation policy routes to the schedule."
                ),
                "team_id": _str("PagerDuty team identifier."),
            },
            "type": "object",
        },
        "name": ONCALL_SCHEDULE_TOOL,
    },
}

UPSTREAM_INTENTS = {
    DASHBOARDS_TOOL: [
        "list observability dashboards",
        "grafana dashboards for service",
        "dashboards monitoring workload or repo",
        "search dashboards by title",
    ],
    RULES_TOOL: [
        "list observability alert rules",
        "firing alerts for service",
        "prometheus and mimir recording rules",
        "alert rules paging pagerduty service",
    ],
    SIGNALS_TOOL: [
        "list observability log streams",
        "traced services and service graph edges",
        "prometheus scrape targets",
        "loki tempo telemetry signals",
    ],
    INCIDENTS_TOOL: [
        "list recent incidents",
        "triggered and acknowledged pagerduty incidents",
        "incidents for service or escalation policy",
        "search incidents by title or status",
    ],
    PD_SERVICES_TOOL: [
        "list pagerduty services",
        "pagerduty business and technical services",
        "services on escalation policy",
        "search pagerduty service inventory",
    ],
    ESCALATION_POLICIES_TOOL: [
        "list pagerduty escalation policies",
        "escalation policy for service",
        "who does this service escalate to",
        "pagerduty escalation chains",
    ],
    ONCALL_SCHEDULE_TOOL: [
        "get on call schedule",
        "who is currently on call",
        "active on call responders for service",
        "pagerduty schedule rotation roster",
    ],
}

ROUTER_CATALOG = {
    name: {
        "canonical": False,
        "cost": "moderate",
        "intents": list(UPSTREAM_INTENTS[name]),
    }
    for name in TOOL_NAMES
}

SWEEP_ROWS = {
    DASHBOARDS_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/observability/dashboards",
        "query": {"limit": "5"},
    },
    RULES_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/observability/rules",
        "query": {"limit": "5"},
    },
    SIGNALS_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/observability/signals",
        "query": {"limit": "5"},
    },
    INCIDENTS_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/incidents",
        "query": {"limit": "5"},
    },
    PD_SERVICES_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/incidents/services",
        "query": {"limit": "5"},
    },
    ESCALATION_POLICIES_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/incidents/escalation-policies",
        "query": {"limit": "5"},
    },
    ONCALL_SCHEDULE_TOOL: {
        "arguments": {"limit": 5},
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/incidents/oncall",
        "query": {"limit": "5"},
    },
}


def apply_contract_parity_12237(definitions):
    """Append the seven #12237 observability & PagerDuty tools when absent."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    present = {
        tool["name"]
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }
    examples = definitions.setdefault("examples", {})
    router_catalog = definitions.setdefault("router_catalog", {})
    for name in TOOL_NAMES:
        if name in present:
            continue
        registry_tools.append(copy.deepcopy(DEFINITIONS[name]))
        applied.append((name, "registry_tool", "appended"))
        if name not in examples:
            examples[name] = {}
            applied.append((name, "example", "added"))
        if name not in router_catalog:
            router_catalog[name] = copy.deepcopy(ROUTER_CATALOG[name])
            applied.append((name, "router_catalog", "added"))
    return applied


def apply_sweep_parity_12237(resolutions):
    """Add the #12237 default sweep rows when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
