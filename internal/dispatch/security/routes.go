// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// Route maps the security family tools to their versioned core HTTP routes:
//   - list_toxic_exposure_combinations  -> GET /api/v0/security/toxic-combinations
//   - list_security_findings            -> GET /api/v0/security/findings
//   - count_security_findings           -> GET /api/v0/security/findings/summary
//   - get_security_findings_coverage    -> GET /api/v0/security/findings/coverage
//   - get_security_cloudtrail_activity  -> GET /api/v0/security/cloudtrail/activity
//   - correlate_cve_end_to_end          -> GET /api/v0/security/cve/{cve_id}/correlation
//   - get_devsecops_posture             -> GET /api/v0/security/posture
//   - rank_remediation_actions          -> GET /api/v0/security/remediation/top-actions
//   - count_compute_posture             -> GET /api/v0/security/compute-posture/summary
//   - list_compute_posture              -> GET /api/v0/security/compute-posture
//   - get_security_remediation_progress -> GET /api/v0/security/remediation/progress
//   - count_trusted_advisor_checks      -> GET /api/v0/security/trusted-advisor/checks/summary
//   - list_trusted_advisor_checks       -> GET /api/v0/security/trusted-advisor/checks
//   - list_trusted_advisor_resources    -> GET /api/v0/security/trusted-advisor/resources
//   - list_security_group_rules         -> GET /api/v0/cloud/security-groups/rules
//
// Present non-nil filter arguments are forwarded verbatim so invalid types or
// bounds fail loudly at HTTP, while absent/nil arguments are omitted so core
// handlers checking q.Has(...) never receive empty query keys.
func Route(toolName string, args routecontract.Arguments) (routecontract.Request, bool) {
	switch toolName {
	case ToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/toxic-combinations",
			Query:  buildFilterQuery(args, FilterKeys),
		}, true
	case FindingsToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/findings",
			Query:  buildFilterQuery(args, FindingsFilterKeys),
		}, true
	case FindingsSummaryToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/findings/summary",
			Query:  buildFilterQuery(args, FindingsSummaryFilterKeys),
		}, true
	case FindingsCoverageToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/findings/coverage",
			Query:  buildFilterQuery(args, FindingsCoverageFilterKeys),
		}, true
	case CloudTrailActivityToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/cloudtrail/activity",
			Query:  buildFilterQuery(args, CloudTrailActivityFilterKeys),
		}, true
	case CVECorrelationToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/cve/" + url.PathEscape(args.String("cve_id")) + "/correlation",
		}, true
	case PostureToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/posture",
			Query:  buildFilterQuery(args, PostureFilterKeys),
		}, true
	case RemediationToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/remediation/top-actions",
			Query:  buildFilterQuery(args, RemediationFilterKeys),
		}, true
	case ComputePostureSummaryToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/compute-posture/summary",
			Query:  buildFilterQuery(args, ComputePostureSummaryFilterKeys),
		}, true
	case ComputePostureListToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/compute-posture",
			Query:  buildFilterQuery(args, ComputePostureListFilterKeys),
		}, true
	case RemediationProgressToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/remediation/progress",
			Query:  buildFilterQuery(args, RemediationProgressFilterKeys),
		}, true
	case TrustedAdvisorChecksSummaryToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/trusted-advisor/checks/summary",
			Query:  buildFilterQuery(args, TrustedAdvisorChecksSummaryFilterKeys),
		}, true
	case TrustedAdvisorChecksListToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/trusted-advisor/checks",
			Query:  buildFilterQuery(args, TrustedAdvisorChecksListFilterKeys),
		}, true
	case TrustedAdvisorResourcesListToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/security/trusted-advisor/resources",
			Query:  buildFilterQuery(args, TrustedAdvisorResourcesListFilterKeys),
		}, true
	case SecurityGroupRulesListToolName:
		return routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/cloud/security-groups/rules",
			Query:  buildFilterQuery(args, SecurityGroupRulesListFilterKeys),
		}, true
	default:
		return routecontract.Request{}, false
	}
}

func buildFilterQuery(args routecontract.Arguments, keys []string) map[string]string {
	query := make(map[string]string, len(keys))
	for _, key := range keys {
		raw, present := args[key]
		if !present || raw == nil {
			continue
		}
		query[key] = formatArgVerbatim(raw)
	}
	return query
}

func formatArgVerbatim(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		if !math.IsNaN(v) && !math.IsInf(v, 0) && v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	default:
		if encoded, err := json.Marshal(v); err == nil {
			return string(encoded)
		}
		return fmt.Sprint(v)
	}
}
