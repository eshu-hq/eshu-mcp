# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Post-21101490ed contract parity overlay for eshu#12259 (supply-chain MCP parity).

Mirrors the eleven tools upstream eshu registers at eshu#12259 (e1135c5fca),
appended in upstream ReadOnlyTools order:

- list_container_images                 -> GET /api/v0/images
- list_package_dependency_chains        -> GET /api/v0/package-registry/dependency-chains
- list_dependencies                     -> GET /api/v0/dependencies
- list_repository_manifest_dependencies -> GET /api/v0/repository/manifest-dependencies
- list_advisories                       -> GET /api/v0/supply-chain/advisories
- get_vulnerability_detail              -> GET /api/v0/supply-chain/vulnerabilities/{advisory_id}
- list_sbom_components                  -> GET /api/v0/supply-chain/sbom-components
- list_code_scanning_alerts             -> GET /api/v0/supply-chain/code-scanning/alerts
- list_secret_scanning_alerts           -> GET /api/v0/supply-chain/secret-scanning/alerts
- list_ci_cd_runs                       -> GET /api/v0/ci-cd/runs
- list_ci_cd_deployments                -> GET /api/v0/ci-cd/deployments

Definitions, examples, router catalog rows (cost, canonical flag, intents),
and the default sweep resolution rows are verbatim from the upstream seed
emitter (go/internal/mcp/emit_seed_test.go) run at eshu#12259 e1135c5fca:
go/internal/mcp/container/image/browse_tools.go,
go/internal/mcp/package/registry/parity_tools.go,
go/internal/mcp/supply/chain/readmodel/tools.go,
go/internal/mcp/cicd/runs_tools.go, and
go/internal/ask/catalog/annotations_{tools,intents_iac_drift}.go.
Titles come from the #110 humanizer like every other tool. Every entry is
conditional on its pre-overlay state, so re-running over already-updated or
future upstream seed facts is a no-op.
"""

import copy

TOOL_NAMES = (
    "list_container_images",
    "list_package_dependency_chains",
    "list_dependencies",
    "list_repository_manifest_dependencies",
    "list_advisories",
    "get_vulnerability_detail",
    "list_sbom_components",
    "list_code_scanning_alerts",
    "list_secret_scanning_alerts",
    "list_ci_cd_runs",
    "list_ci_cd_deployments",
)

DEFINITIONS = {
    "get_vulnerability_detail": {
        "description": "Return full source-evidence advisory detail for one canonical advisory ID, GHSA ID, or CVE ID, including CVSS, EPSS, KEV, CWE, references, and affected packages. Does not join repository, service, or workload impact.",
        "inputSchema": {
            "properties": {
                "advisory_id": {
                    "description": "Canonical advisory ID, GHSA ID, or CVE ID (e.g. CVE-2026-1234 or GHSA-xxxx-yyyy-zzzz). Required.",
                    "type": "string",
                },
            },
            "required": ["advisory_id"],
            "type": "object",
        },
        "name": "get_vulnerability_detail",
    },
    "list_advisories": {
        "description": "Browse the known vulnerability-intelligence catalog ordered by descending CVSS score then ascending advisory key with keyset pagination. Rows are summary-only source intelligence and do not imply repository, image, workload, or deployment impact; use list_supply_chain_impact_findings for owned impact.",
        "inputSchema": {
            "properties": {
                "after_advisory_key": {
                    "description": "Keyset cursor advisory key from next_cursor; must be paired with after_cvss.",
                    "type": "string",
                },
                "after_cvss": {
                    "description": "Keyset cursor CVSS score from next_cursor; must be paired with after_advisory_key.",
                    "type": "number",
                },
                "ecosystem": {
                    "description": "Optional affected-package ecosystem filter (case-insensitive), e.g. npm, pypi, maven.",
                    "type": "string",
                },
                "kev": {
                    "description": "When true, limits results to advisories in the CISA KEV catalog.",
                    "type": "boolean",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum advisories to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "q": {
                    "description": "Optional prefix match against canonical advisory ID, CVE ID, GHSA ID, package ID, or PURL.",
                    "type": "string",
                },
                "severity": {
                    "description": "Optional canonical severity filter (case-insensitive), e.g. CRITICAL, HIGH, MEDIUM, LOW.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_advisories",
    },
    "list_ci_cd_deployments": {
        "description": "List current-state CI/CD deployments from the indexed cicd_deployments_current read model, ordered newest first by provider_created_at then (scope_id, provider, deployment_id) with cursor pagination. Filter by repository_id, environment, commit_sha, branch, status, provider, or scope_id.",
        "inputSchema": {
            "properties": {
                "branch": {
                    "description": "Optional deployed git ref/branch filter.",
                    "type": "string",
                },
                "commit_sha": {
                    "description": "Optional deployed commit SHA filter.",
                    "type": "string",
                },
                "cursor": {
                    "description": "Opaque pagination cursor returned as next_cursor from a previous truncated page.",
                    "type": "string",
                },
                "environment": {
                    "description": "Optional target deployment environment filter.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum CI/CD deployments to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "provider": {
                    "description": "Optional CI/CD provider filter such as github.",
                    "type": "string",
                },
                "repository_id": {
                    "description": "Optional canonical repository ID or human repository selector.",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Optional ingestion scope ID filter.",
                    "type": "string",
                },
                "status": {
                    "description": "Optional deployment status filter such as success, failure, in_progress, queued, error, or inactive.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_ci_cd_deployments",
    },
    "list_ci_cd_runs": {
        "description": "List current-state CI/CD workflow runs from the indexed cicd_runs_current read model, ordered newest first by started_at then (scope_id, provider, run_id, run_attempt) with cursor pagination. Filter by repository_id, workflow_name, commit_sha, branch, environment, status, provider, or scope_id.",
        "inputSchema": {
            "properties": {
                "branch": {
                    "description": "Optional git branch filter.",
                    "type": "string",
                },
                "commit_sha": {
                    "description": "Optional commit SHA filter.",
                    "type": "string",
                },
                "cursor": {
                    "description": "Opaque pagination cursor returned as next_cursor from a previous truncated page.",
                    "type": "string",
                },
                "environment": {
                    "description": "Optional declared CI environment filter.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum CI/CD runs to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "provider": {
                    "description": "Optional CI/CD provider filter such as github_actions or gitlab_ci.",
                    "type": "string",
                },
                "repository_id": {
                    "description": "Optional canonical repository ID or human repository selector.",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Optional ingestion scope ID filter.",
                    "type": "string",
                },
                "status": {
                    "description": "Optional provider run status filter such as queued, in_progress, completed, or waiting.",
                    "type": "string",
                },
                "workflow_name": {
                    "description": "Optional CI/CD workflow name filter.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_ci_cd_runs",
    },
    "list_code_scanning_alerts": {
        "description": "List metadata-only code scanning alerts from the indexed security_scanning_alerts_current read model, ordered newest first by provider_updated_at then alert_key with cursor pagination. Filter by repository_id, state, severity, rule_id, provider, or scope_id.",
        "inputSchema": {
            "properties": {
                "cursor": {
                    "description": "Opaque pagination cursor returned as next_cursor from a previous truncated page.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum code scanning alerts to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "provider": {
                    "description": "Optional scanning provider filter such as github.",
                    "type": "string",
                },
                "repository_id": {
                    "description": "Optional canonical repository ID or human repository selector.",
                    "type": "string",
                },
                "rule_id": {
                    "description": "Optional static analysis rule identifier filter.",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Optional ingestion scope ID filter.",
                    "type": "string",
                },
                "severity": {
                    "description": "Optional severity filter such as critical, high, medium, low, warning, or note.",
                    "type": "string",
                },
                "state": {
                    "description": "Optional alert state filter such as open, dismissed, or fixed.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_code_scanning_alerts",
    },
    "list_container_images": {
        "description": "List container images (OCI) from the authoritative graph inventory, ordered deterministically by digest then uid with offset continuation. Filter optionally by digest, OCI repository_id, or source tag.",
        "inputSchema": {
            "properties": {
                "digest": {
                    "description": "Optional image digest filter such as sha256:...",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum container images to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "offset": {
                    "default": 0,
                    "description": "Zero-based result offset for continuation.",
                    "minimum": 0,
                    "type": "integer",
                },
                "repository_id": {
                    "description": "Optional OCI repository identity such as oci-registry://registry.example/team/api.",
                    "type": "string",
                },
                "tag": {
                    "description": "Optional source image tag filter such as 1.2.3.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_container_images",
    },
    "list_dependencies": {
        "description": "List package-native dependency edges from the authoritative graph in either forward ('what does package X depend on') or reverse ('who depends on package X') direction with deterministic keyset pagination. package is required for direction=reverse.",
        "inputSchema": {
            "properties": {
                "after_edge": {
                    "description": "Cursor edge ID from next_cursor; must be paired with after_name.",
                    "type": "string",
                },
                "after_name": {
                    "description": "Cursor name from next_cursor; must be paired with after_edge.",
                    "type": "string",
                },
                "direction": {
                    "default": "forward",
                    "description": "Traversal direction: forward (default) lists dependencies of a package; reverse lists dependents of a package (requires package).",
                    "enum": ["forward", "reverse"],
                    "type": "string",
                },
                "ecosystem": {
                    "description": "Optional package ecosystem filter such as npm, pypi, maven, cargo, or golang.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum dependency edges to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "package": {
                    "description": "Normalized package name anchor. Required when direction=reverse.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_dependencies",
    },
    "list_package_dependency_chains": {
        "description": "List consumer-repository to package to inferred publisher-repository dependency chains anchored by repository_id with keyset pagination. Consumption legs are canonical correlations; publisher legs are provenance-only and explicitly flagged.",
        "inputSchema": {
            "properties": {
                "after_correlation_id": {
                    "description": "Correlation ID from next_cursor when continuing a truncated page.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum dependency chains to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "repository_id": {
                    "description": "Canonical repository ID or human repository selector (name, slug, path, or remote URL). Required.",
                    "type": "string",
                },
            },
            "required": ["repository_id"],
            "type": "object",
        },
        "name": "list_package_dependency_chains",
    },
    "list_repository_manifest_dependencies": {
        "description": "List declared manifest dependencies for one repository from active-generation git content-entity facts with (observed_at, fact_id) keyset pagination. Ranges are declared, not resolved versions.",
        "inputSchema": {
            "properties": {
                "after_fact_id": {
                    "description": "Fact ID from next_cursor; must be paired with after_observed_at.",
                    "type": "string",
                },
                "after_observed_at": {
                    "description": "RFC 3339 timestamp from next_cursor; must be paired with after_fact_id.",
                    "type": "string",
                },
                "include_dev_dependencies": {
                    "default": False,
                    "description": "Include development-only dependencies in addition to runtime dependencies.",
                    "type": "boolean",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum manifest dependencies to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "repository_id": {
                    "description": "Canonical repository ID to list declared manifest dependencies for. Required.",
                    "type": "string",
                },
            },
            "required": ["repository_id"],
            "type": "object",
        },
        "name": "list_repository_manifest_dependencies",
    },
    "list_sbom_components": {
        "description": "List current-state SBOM components from the indexed sbom_components_current read model with deterministic cursor pagination. Filter by PURL, ecosystem, package_name, version, subject_digest, license, repository_id, workload_id, or scope_id.",
        "inputSchema": {
            "properties": {
                "cursor": {
                    "description": "Opaque pagination cursor returned as next_cursor from a previous truncated page.",
                    "type": "string",
                },
                "ecosystem": {
                    "description": "Optional package ecosystem filter such as npm, pypi, maven, golang, or cargo.",
                    "type": "string",
                },
                "license": {
                    "description": "Optional SPDX license identifier filter matched against component licenses.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum SBOM components to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "package_name": {
                    "description": "Optional exact package name filter.",
                    "type": "string",
                },
                "purl": {
                    "description": "Optional exact Package URL filter such as pkg:npm/lodash@4.17.21.",
                    "type": "string",
                },
                "repository_id": {
                    "description": "Optional canonical repository ID or human repository selector.",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Optional ingestion scope ID filter.",
                    "type": "string",
                },
                "subject_digest": {
                    "description": "Optional image or artifact subject digest filter (sha256:...).",
                    "type": "string",
                },
                "version": {
                    "description": "Optional exact package version filter.",
                    "type": "string",
                },
                "workload_id": {
                    "description": "Optional reducer-admitted workload ID filter.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_sbom_components",
    },
    "list_secret_scanning_alerts": {
        "description": "List strictly metadata-only secret scanning alerts from the indexed security_scanning_alerts_current read model, ordered newest first by provider_updated_at then alert_key with cursor pagination. Never returns raw secrets, matched snippets, SARIF messages, or free-text dismissal comments.",
        "inputSchema": {
            "properties": {
                "cursor": {
                    "description": "Opaque pagination cursor returned as next_cursor from a previous truncated page.",
                    "type": "string",
                },
                "limit": {
                    "default": 50,
                    "description": "Maximum secret scanning alerts to return per page.",
                    "maximum": 200,
                    "minimum": 1,
                    "type": "integer",
                },
                "provider": {
                    "description": "Optional scanning provider filter such as github.",
                    "type": "string",
                },
                "repository_id": {
                    "description": "Optional canonical repository ID or human repository selector.",
                    "type": "string",
                },
                "resolution": {
                    "description": "Optional structured alert resolution classification such as revoked, false_positive, wont_fix, or used_in_tests.",
                    "type": "string",
                },
                "scope_id": {
                    "description": "Optional ingestion scope ID filter.",
                    "type": "string",
                },
                "secret_type": {
                    "description": "Optional detector pattern identifier (never a raw secret value).",
                    "type": "string",
                },
                "state": {
                    "description": "Optional alert state filter such as open or resolved.",
                    "type": "string",
                },
                "validity": {
                    "description": "Optional provider secret validity classification such as active, inactive, or unknown.",
                    "type": "string",
                },
            },
            "type": "object",
        },
        "name": "list_secret_scanning_alerts",
    },
}

EXAMPLES = {
    "get_vulnerability_detail": {
        "advisory_id": "<advisory_id>",
    },
    "list_advisories": {},
    "list_ci_cd_deployments": {},
    "list_ci_cd_runs": {},
    "list_code_scanning_alerts": {},
    "list_container_images": {},
    "list_dependencies": {},
    "list_package_dependency_chains": {
        "repository_id": "<repository_id>",
    },
    "list_repository_manifest_dependencies": {
        "repository_id": "<repository_id>",
    },
    "list_sbom_components": {},
    "list_secret_scanning_alerts": {},
}

ROUTER_CATALOG = {
    "get_vulnerability_detail": {
        "canonical": False,
        "cost": "low",
        "intents": [
            "get vulnerability detail",
            "cve or ghsa advisory evidence detail",
            "cvss epss kev details for cve",
        ],
    },
    "list_advisories": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list vulnerability advisories",
            "browse cve catalog",
            "kev advisories by severity or ecosystem",
        ],
    },
    "list_ci_cd_deployments": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list ci cd deployments",
            "recent deployments by environment",
            "production deployments for repository",
        ],
    },
    "list_ci_cd_runs": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list ci cd workflow runs",
            "github actions runs by branch or commit",
            "failed workflow runs for repository",
        ],
    },
    "list_code_scanning_alerts": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list code scanning alerts",
            "codeql static analysis alerts",
            "open code scanning findings for repository",
        ],
    },
    "list_container_images": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list container images",
            "oci container images in graph",
            "images by digest or tag",
        ],
    },
    "list_dependencies": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list package dependencies",
            "forward and reverse package dependencies",
            "what depends on package",
        ],
    },
    "list_package_dependency_chains": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "package dependency chains for repository",
            "consumer to publisher dependency chain",
            "which repository publishes this package",
        ],
    },
    "list_repository_manifest_dependencies": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "declared manifest dependencies for repository",
            "package.json go.mod requirements dependencies",
            "manifest dependency ranges in repo",
        ],
    },
    "list_sbom_components": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list sbom components",
            "packages inside sbom by purl or license",
            "sbom inventory for image or repository",
        ],
    },
    "list_secret_scanning_alerts": {
        "canonical": False,
        "cost": "moderate",
        "intents": [
            "list secret scanning alerts",
            "metadata only secret scanning alerts",
            "leaked credential alerts for repository",
        ],
    },
}

SWEEP_ROWS = {
    "get_vulnerability_detail": {
        "arguments": {
            "advisory_id": "CVE-2026-0001",
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/supply-chain/vulnerabilities/CVE-2026-0001",
    },
    "list_advisories": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/supply-chain/advisories",
        "query": {
            "after_advisory_key": "",
            "ecosystem": "",
            "limit": "5",
            "q": "",
            "severity": "",
        },
    },
    "list_ci_cd_deployments": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/ci-cd/deployments",
        "query": {
            "branch": "",
            "commit_sha": "",
            "cursor": "",
            "environment": "",
            "limit": "5",
            "provider": "",
            "repository_id": "",
            "scope_id": "",
            "status": "",
        },
    },
    "list_ci_cd_runs": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/ci-cd/runs",
        "query": {
            "branch": "",
            "commit_sha": "",
            "cursor": "",
            "environment": "",
            "limit": "5",
            "provider": "",
            "repository_id": "",
            "scope_id": "",
            "status": "",
            "workflow_name": "",
        },
    },
    "list_code_scanning_alerts": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/supply-chain/code-scanning/alerts",
        "query": {
            "cursor": "",
            "limit": "5",
            "provider": "",
            "repository_id": "",
            "rule_id": "",
            "scope_id": "",
            "severity": "",
            "state": "",
        },
    },
    "list_container_images": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/images",
        "query": {
            "digest": "",
            "limit": "5",
            "offset": "0",
            "repository_id": "",
            "tag": "",
        },
    },
    "list_dependencies": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/dependencies",
        "query": {
            "after_edge": "",
            "after_name": "",
            "direction": "",
            "ecosystem": "",
            "limit": "5",
            "package": "",
        },
    },
    "list_package_dependency_chains": {
        "arguments": {
            "limit": 5,
            "repository_id": "$REPO",
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/package-registry/dependency-chains",
        "query": {
            "after_correlation_id": "",
            "limit": "5",
            "repository_id": "$REPO",
        },
    },
    "list_repository_manifest_dependencies": {
        "arguments": {
            "limit": 5,
            "repository_id": "$REPO",
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/repository/manifest-dependencies",
        "query": {
            "after_fact_id": "",
            "after_observed_at": "",
            "limit": "5",
            "repository_id": "$REPO",
        },
    },
    "list_sbom_components": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/supply-chain/sbom-components",
        "query": {
            "cursor": "",
            "ecosystem": "",
            "license": "",
            "limit": "5",
            "package_name": "",
            "purl": "",
            "repository_id": "",
            "scope_id": "",
            "subject_digest": "",
            "version": "",
            "workload_id": "",
        },
    },
    "list_secret_scanning_alerts": {
        "arguments": {
            "limit": 5,
        },
        "body": None,
        "label": "default",
        "method": "GET",
        "path": "/api/v0/supply-chain/secret-scanning/alerts",
        "query": {
            "cursor": "",
            "limit": "5",
            "provider": "",
            "repository_id": "",
            "resolution": "",
            "scope_id": "",
            "secret_type": "",
            "state": "",
            "validity": "",
        },
    },
}


def apply_contract_parity_12259(definitions):
    """Append the eleven #12259 supply-chain parity tools when absent."""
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
            examples[name] = copy.deepcopy(EXAMPLES[name])
            applied.append((name, "example", "added"))
        if name not in router_catalog:
            router_catalog[name] = copy.deepcopy(ROUTER_CATALOG[name])
            applied.append((name, "router_catalog", "added"))
    return applied


def apply_sweep_parity_12259(resolutions):
    """Add the #12259 default sweep rows when absent."""
    applied = []
    for name in TOOL_NAMES:
        rows = resolutions.get(name)
        if isinstance(rows, list) and rows:
            continue
        resolutions[name] = [copy.deepcopy(SWEEP_ROWS[name])]
        applied.append((name, "sweep", SWEEP_ROWS[name]["label"]))
    return applied
