// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const (
	promptNameTriageCVE        = "triage-cve"
	promptNameInvestigateHost  = "investigate-host"
	promptNameDevSecOpsPosture = "devsecops-posture"
	promptNameAuditRepoRisk    = "audit-repo-risk"

	maxCVEIDLength      = 32
	maxInstanceIDLength = 128
	maxAccountIDLength  = 128
	maxRepoIDLength     = 256
)

var cveIDPattern = regexp.MustCompile(`^CVE-\d{4}-\d{4,}$`)

type mcpPromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type mcpPrompt struct {
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Arguments   []mcpPromptArgument `json:"arguments,omitempty"`
}

type mcpPromptsListResult struct {
	Prompts []mcpPrompt `json:"prompts"`
}

type mcpPromptGetParams struct {
	Name      string            `json:"name"`
	Arguments map[string]string `json:"arguments,omitempty"`
}

type mcpPromptTextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpPromptMessage struct {
	Role    string               `json:"role"`
	Content mcpPromptTextContent `json:"content"`
}

type mcpPromptGetResult struct {
	Description string             `json:"description,omitempty"`
	Messages    []mcpPromptMessage `json:"messages"`
}

var curatedPrompts = []mcpPrompt{
	{
		Name:        promptNameTriageCVE,
		Description: "Read-only DevSecOps playbook to triage a CVE across advisories, supply-chain impact, and security alert reconciliations.",
		Arguments: []mcpPromptArgument{{
			Name:        "cve_id",
			Description: "CVE identifier (for example CVE-2025-12345).",
			Required:    true,
		}},
	},
	{
		Name:        promptNameInvestigateHost,
		Description: "Read-only DevSecOps playbook to investigate host blast radius, SSM inventory, cloud findings, and toxic exposures.",
		Arguments: []mcpPromptArgument{{
			Name:        "instance_id",
			Description: "Cloud host or compute instance identifier.",
			Required:    true,
		}},
	},
	{
		Name:        promptNameDevSecOpsPosture,
		Description: "Read-only DevSecOps posture review covering estate readiness, cloud inventory, toxic exposures, critical findings, and IaC drift.",
		Arguments: []mcpPromptArgument{{
			Name:        "account_id",
			Description: "Optional cloud account identifier to scope the review; omit for estate-wide posture.",
			Required:    false,
		}},
	},
	{
		Name:        promptNameAuditRepoRisk,
		Description: "Read-only DevSecOps audit playbook for a repository covering freshness, hardcoded secrets, ownership, deployed infrastructure, and supply-chain risk.",
		Arguments: []mcpPromptArgument{{
			Name:        "repo_id",
			Description: "Repository identifier (for example org/service-name).",
			Required:    true,
		}},
	},
}

func (s *Server) listPrompts() mcpPromptsListResult {
	out := make([]mcpPrompt, len(curatedPrompts))
	copy(out, curatedPrompts)
	return mcpPromptsListResult{Prompts: out}
}

func (s *Server) handleGetPrompt(id any, rawParams json.RawMessage) *jsonrpcResponse {
	var params mcpPromptGetParams
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return s.errorResponse(id, -32602, "invalid params")
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return s.errorResponse(id, -32602, "invalid params: name is required")
	}

	result, err := renderPrompt(name, params.Arguments)
	if err != nil {
		return s.errorResponse(id, -32602, err.Error())
	}
	return &jsonrpcResponse{JSONRPC: "2.0", ID: id, Result: result}
}

func renderPrompt(name string, args map[string]string) (mcpPromptGetResult, error) {
	switch name {
	case promptNameTriageCVE:
		cveID, err := validateCVEArg(args["cve_id"])
		if err != nil {
			return mcpPromptGetResult{}, err
		}
		return promptResult(
			fmt.Sprintf("Read-only CVE triage playbook for %s", cveID),
			fmt.Sprintf(`Execute this strictly read-only Eshu DevSecOps playbook to triage %s:

1. Bound blast radius first: call `+"`count_supply_chain_impact_findings`"+` with `+"`{\"cve_id\": %q}`"+`.
2. Inspect advisory evidence: call `+"`list_advisory_evidence`"+` with `+"`{\"cve_id\": %q}`"+` to confirm severity, affected packages, and fixed versions.
3. Enumerate impacted targets: call `+"`list_supply_chain_impact_findings`"+` with `+"`{\"cve_id\": %q, \"limit\": 20}`"+` (if `+"`pagination`"+` reports total_pages > 10, switch to `+"`get_supply_chain_impact_inventory`"+` with `+"`{\"cve_id\": %q}`"+` instead of paging exhaustively).
4. Reconcile scanner alerts: call `+"`count_security_alert_reconciliations`"+` with `+"`{\"cve_id\": %q}`"+` and `+"`list_security_alert_reconciliations`"+` with `+"`{\"cve_id\": %q, \"limit\": 20}`"+`.
5. Export audit evidence: call `+"`export_supply_chain_impact_packet`"+` with a `+"`finding_id`"+` discovered in step 3 (or pair `+"`cve_id`"+` %q with a `+"`repository_id`"+` or `+"`package_id`"+` discovered in step 3).

Summarize impacted repositories, workloads, remediation versions, and explicitly report truth.level, `+"`omissions`"+`, and `+"`missing_evidence`"+`.`,
				cveID, cveID, cveID, cveID, cveID, cveID, cveID, cveID),
		), nil

	case promptNameInvestigateHost:
		instanceID, err := validateBoundedArg("instance_id", args["instance_id"], maxInstanceIDLength, true)
		if err != nil {
			return mcpPromptGetResult{}, err
		}
		return promptResult(
			fmt.Sprintf("Read-only host investigation playbook for %s", instanceID),
			fmt.Sprintf(`Execute this strictly read-only Eshu DevSecOps playbook to investigate host %s:

1. Correlate host blast radius across all seven domains: call `+"`investigate_host_blast_radius`"+` with `+"`{\"instance_id\": %q}`"+`.
2. Check host inventory and patch state: call `+"`list_ssm_host_inventory`"+` with `+"`{\"instance_id\": %q}`"+`.
3. Inspect open cloud security findings: call `+"`list_security_findings`"+` with `+"`{\"resource\": %q, \"limit\": 20}`"+`.
4. Evaluate multi-factor exposures: call `+"`list_toxic_exposure_combinations`"+` scoped by the account and environment discovered above (`+"`limit: 20`"+`).
5. Follow any unresolved resource identifiers with `+"`resolve_entity`"+` or graph dependencies with `+"`find_blast_radius`"+`, forwarding `+"`next_args`"+` verbatim only when needed.

Report network exposure, IAM privileges, vulnerabilities, owning repositories, and any truth.level caveats, `+"`omissions`"+`, or `+"`missing_evidence`"+`.`,
				instanceID, instanceID, instanceID, instanceID),
		), nil

	case promptNameDevSecOpsPosture:
		accountID, err := validateBoundedArg("account_id", args["account_id"], maxAccountIDLength, false)
		if err != nil {
			return mcpPromptGetResult{}, err
		}
		scopeLabel := "estate-wide"
		cloudFilter := `{"group_by": "account_id"}`
		toxicFilter := `{"limit": 20}`
		findingsFilter := `{"severity": "CRITICAL", "limit": 20}`
		driftStep := `call ` + "`count_cloud_resources`" + ` with ` + "`{\"group_by\": \"management_origin\"}`" + `, then scope ` + "`list_cloud_runtime_drift_findings`" + ` and ` + "`find_unmanaged_resources`" + ` with an ` + "`account_id`" + ` discovered in step 2 (use ` + "`get_iac_management_status`" + ` only to drill into a specific discovered resource ` + "`arn`" + ` with its ` + "`account_id`" + `)`
		if accountID != "" {
			scopeLabel = fmt.Sprintf("account %s", accountID)
			cloudFilter = fmt.Sprintf(`{"account_id": %q, "group_by": "resource_type"}`, accountID)
			toxicFilter = fmt.Sprintf(`{"account": %q, "limit": 20}`, accountID)
			findingsFilter = fmt.Sprintf(`{"account_id": %q, "severity": "CRITICAL", "limit": 20}`, accountID)
			driftStep = fmt.Sprintf(`call `+"`list_cloud_runtime_drift_findings`"+` with `+"`{\"account_id\": %q, \"limit\": 20}`"+` and `+"`find_unmanaged_resources`"+` with `+"`{\"account_id\": %q, \"limit\": 20}`"+` (use `+"`get_iac_management_status`"+` only to drill into a specific discovered resource `+"`arn`"+` with `+"`account_id`"+` %q)`, accountID, accountID, accountID)
		}
		return promptResult(
			fmt.Sprintf("Read-only DevSecOps posture playbook (%s)", scopeLabel),
			fmt.Sprintf(`Execute this strictly read-only Eshu DevSecOps posture review (%s):

1. Read resource eshu://estate/context to verify indexed repositories, observed vs disabled collector families, and capability readiness.
2. Bound cloud footprint first: call `+"`count_cloud_resources`"+` with `+"`%s`"+`.
3. Prioritize compound risk: call `+"`list_toxic_exposure_combinations`"+` with `+"`%s`"+`.
4. Review high-severity cloud and supply-chain risk in parallel: call `+"`list_security_findings`"+` with `+"`%s`"+` and `+"`count_supply_chain_impact_findings`"+`.
5. Assess IaC governance and runtime drift: %s.

Follow `+"`pagination`"+` rules (switch to count/inventory rollups if total_pages > 10) and include truth.level, `+"`omissions`"+`, and `+"`missing_evidence`"+` in the summary.`,
				scopeLabel, cloudFilter, toxicFilter, findingsFilter, driftStep),
		), nil

	case promptNameAuditRepoRisk:
		repoID, err := validateBoundedArg("repo_id", args["repo_id"], maxRepoIDLength, true)
		if err != nil {
			return mcpPromptGetResult{}, err
		}
		return promptResult(
			fmt.Sprintf("Read-only repository risk audit playbook for %s", repoID),
			fmt.Sprintf(`Execute this strictly read-only Eshu DevSecOps audit playbook for repository %s:

1. Verify repository context and index freshness in parallel: call `+"`get_repo_summary`"+` with `+"`{\"repo_id\": %q}`"+` and `+"`get_repository_freshness`"+` with `+"`{\"repo_id\": %q}`"+`.
2. Audit hardcoded secrets and ownership in parallel: call `+"`investigate_hardcoded_secrets`"+` with `+"`{\"repo_id\": %q, \"limit\": 20}`"+` and `+"`list_codeowners_ownership`"+` with `+"`{\"repository_id\": %q}`"+`.
3. Map deployed infrastructure and IaC hygiene: call `+"`trace_repo_to_infrastructure`"+` with `+"`{\"repo_id\": %q, \"limit\": 20}`"+` and `+"`find_dead_iac`"+` with `+"`{\"repo_id\": %q, \"limit\": 20}`"+`.
4. Review supply-chain impact and deployment configs: call `+"`count_supply_chain_impact_findings`"+` with `+"`{\"repository_id\": %q}`"+`, `+"`list_supply_chain_impact_findings`"+` with `+"`{\"repository_id\": %q, \"limit\": 20}`"+`, and `+"`list_deployment_config_inventory`"+` with `+"`{\"repo_id\": %q, \"limit\": 20}`"+`.

Summarize top risks, owners, deployed blast radius, and explicitly note truth.level, `+"`omissions`"+`, and `+"`missing_evidence`"+`.`,
				repoID, repoID, repoID, repoID, repoID, repoID, repoID, repoID, repoID, repoID),
		), nil

	default:
		return mcpPromptGetResult{}, fmt.Errorf("unknown prompt: %s", truncateForLog(name))
	}
}

func promptResult(description, text string) mcpPromptGetResult {
	return mcpPromptGetResult{
		Description: description,
		Messages: []mcpPromptMessage{{
			Role: "user",
			Content: mcpPromptTextContent{
				Type: "text",
				Text: text,
			},
		}},
	}
}

func validateCVEArg(raw string) (string, error) {
	cleaned, err := validateBoundedArg("cve_id", raw, maxCVEIDLength, true)
	if err != nil {
		return "", err
	}
	normalized := strings.ToUpper(cleaned)
	if !cveIDPattern.MatchString(normalized) {
		return "", fmt.Errorf("invalid params: cve_id must match CVE-YYYY-NNNN+")
	}
	return normalized, nil
}

func validateBoundedArg(argName, raw string, maxLen int, required bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if required {
			return "", fmt.Errorf("invalid params: %s is required", argName)
		}
		return "", nil
	}
	if len(trimmed) > maxLen {
		return "", fmt.Errorf("invalid params: %s exceeds maximum length of %d bytes", argName, maxLen)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("invalid params: %s must not contain control characters", argName)
		}
	}
	return trimmed, nil
}
