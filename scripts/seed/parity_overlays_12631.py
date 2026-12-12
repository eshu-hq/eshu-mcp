# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12631 (security findings coverage omissions).

Updates the MCP tool descriptions for `list_security_findings`
(`GET /api/v0/security/findings`) and `count_security_findings`
(`GET /api/v0/security/findings/summary`) to document warning-backed
active-generation AWS `aws_warning` coverage inspection (GuardDuty, Security
Hub, and Inspector v2 only; not AWS Config), source-service-scoped
`truth.omissions` (`coverage.unread`, `coverage.capped`,
`coverage.not_subscribed`, `coverage.scopes_truncated`,
`coverage.warnings_truncated`, and `coverage`), freshness downgrades from
`fresh` to `stale`, and warning-backed scope/aggregation caveats.

Every mutation is conditional on its exact pre-overlay state, so re-running
over already-updated or future upstream seed facts is a no-op.
"""

LIST_SECURITY_FINDINGS_TOOL = "list_security_findings"
COUNT_SECURITY_FINDINGS_TOOL = "count_security_findings"

PRE_12631_LIST_DESC = (
    "List materialized cloud security findings coalesced across GuardDuty, Security Hub, "
    "Inspector2, and AWS Config via GET /api/v0/security/findings. Supports optional "
    "filters account_id, region, source_service, category "
    "(threat|posture|vulnerability|health), severity "
    "(CRITICAL|HIGH|MEDIUM|LOW|INFORMATIONAL), status (ACTIVE|ARCHIVED|ALL, default "
    "ACTIVE), exploit_available, fix_available, deduped_only, resource (linked "
    "CloudResource ARN, resource ID, or UID), limit (1..200, default 50), and offset "
    "pagination. Returns deterministic findings sorted by severity rank, recency, and "
    "UID with linked affected_resources and truth.omissions for absent or truncated "
    "results."
)

POST_12631_LIST_DESC = (
    PRE_12631_LIST_DESC
    + " Performs warning-backed active-generation AWS aws_warning coverage inspection "
    "for GuardDuty, Security Hub, and Inspector v2 only (not AWS Config), scoped by "
    "caller grants and account_id, region, and source_service filters: truth.omissions "
    "includes source-service-scoped coverage.unread (active scopes that did not read a "
    "finding service, e.g. ClaimBudgetExhausted with empty effect or Load, "
    "loader-failed, whole-service service_skipped, *-findings-unavailable, or "
    "*-account-status-unavailable; also downgrades truth.freshness.state from fresh to "
    "stale with cause missing_collector_completion), coverage.capped (configured "
    "finding caps or finding-list pagination caps/cycles: pagination-cap-truncated or "
    "pagination-token-cycle, emission-stream-gated for Inspector v2; counts are lower "
    "bounds), coverage.not_subscribed (source service not subscribed on active scopes, "
    "distinguishing unsubscribed from zero findings), coverage.scopes_truncated and "
    "coverage.warnings_truncated (inspection bounds hit), and coverage (non-fatal "
    "coverage store error, downgrading fresh to stale). Because coverage omissions are "
    "warning-backed, scopes without an active generation or without matching "
    "aws_warning facts emit no coverage omission, Inspector v2 DISABLED accounts and "
    "zero-detector GuardDuty regions emit no warning and are not reported as "
    "coverage.not_subscribed, count-aggregation metadata warnings "
    "(ListFindingAggregations) are excluded, and with Security Hub cross-region "
    "aggregation enabled, warnings are recorded on the aggregator region scope, so "
    "filtering only by a linked region does not surface them."
)

PRE_12631_COUNT_DESC = (
    "Summarize materialized cloud security findings grouped by account_id (default), "
    "source_service, severity, finding_type, resource_type, or category via "
    "GET /api/v0/security/findings/summary without paging individual rows. Supports full "
    "filter parity with list_security_findings (account_id, region, source_service, "
    "category, severity, status, exploit_available, fix_available, deduped_only) and "
    "returns per-group severity breakdowns plus exploit_available, fix_available, and "
    "cross_tool_deduped totals with honest truth.omissions."
)

POST_12631_COUNT_DESC = (
    PRE_12631_COUNT_DESC
    + " Performs warning-backed active-generation AWS aws_warning coverage inspection "
    "for GuardDuty, Security Hub, and Inspector v2 only (not AWS Config), scoped by "
    "caller grants and account_id, region, and source_service filters: truth.omissions "
    "includes source-service-scoped coverage.unread (active scopes that did not read a "
    "finding service, e.g. ClaimBudgetExhausted with empty effect or Load, "
    "loader-failed, whole-service service_skipped, *-findings-unavailable, or "
    "*-account-status-unavailable; also downgrades truth.freshness.state from fresh to "
    "stale with cause missing_collector_completion), coverage.capped (configured "
    "finding caps or finding-list pagination caps/cycles: pagination-cap-truncated or "
    "pagination-token-cycle, emission-stream-gated for Inspector v2; counts are lower "
    "bounds), coverage.not_subscribed (source service not subscribed on active scopes, "
    "distinguishing unsubscribed from zero findings even when total_findings is zero), "
    "coverage.scopes_truncated and coverage.warnings_truncated (inspection bounds hit), "
    "and coverage (non-fatal coverage store error, downgrading fresh to stale). Because "
    "coverage omissions are warning-backed, scopes without an active generation or "
    "without matching aws_warning facts emit no coverage omission, Inspector v2 "
    "DISABLED accounts and zero-detector GuardDuty regions emit no warning and are not "
    "reported as coverage.not_subscribed, count-aggregation metadata warnings "
    "(ListFindingAggregations) are excluded, and with Security Hub cross-region "
    "aggregation enabled, warnings are recorded on the aggregator region scope, so "
    "filtering only by a linked region does not surface them."
)

DESCRIPTION_UPDATES = (
    (LIST_SECURITY_FINDINGS_TOOL, PRE_12631_LIST_DESC, POST_12631_LIST_DESC),
    (COUNT_SECURITY_FINDINGS_TOOL, PRE_12631_COUNT_DESC, POST_12631_COUNT_DESC),
)


def apply_contract_parity_12631(definitions):
    """Apply #12631 coverage-omission descriptions to list_security_findings and count_security_findings."""
    applied = []
    registry_tools = definitions.get("registry_tools", [])
    by_name = {
        tool["name"]: tool
        for tool in registry_tools
        if isinstance(tool, dict) and isinstance(tool.get("name"), str)
    }

    for name, pre_desc, post_desc in DESCRIPTION_UPDATES:
        tool = by_name.get(name)
        if tool is not None and tool.get("description") == pre_desc:
            tool["description"] = post_desc
            applied.append((name, "description", "12631_findings_coverage_omissions"))

    return applied
