package dispatch

import (
	"fmt"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// ecosystemRoute maps ecosystem-summary tools to their bounded internal HTTP
// endpoints. It is split out of resolveRoute's main switch so dispatch.go stays
// under the file-size cap and ecosystem-summary routing stays cohesive.
func ecosystemRoute(toolName string, args map[string]any) (*routecontract.Request, bool, error) {
	switch toolName {
	case "get_ecosystem_overview":
		return &routecontract.Request{Method: "GET", Path: "/api/v0/ecosystem/overview"}, true, nil
	case "get_ecosystem_dependency_graph":
		req, err := ecosystemDependencyGraphRoute(args)
		return req, true, err
	case "get_graph_summary_packet":
		return &routecontract.Request{Method: "POST", Path: "/api/v0/ecosystem/graph-summary", Body: map[string]any{
			"repo_id": str(args, "repo_id"),
			"limit":   intOr(args, "limit", 10),
		}}, true, nil
	case "analyze_pre_change_impact":
		return &routecontract.Request{Method: "POST", Path: "/api/v0/impact/pre-change", Body: map[string]any{
			"target":        str(args, "target"),
			"target_type":   str(args, "target_type"),
			"service_name":  str(args, "service_name"),
			"workload_id":   str(args, "workload_id"),
			"resource_id":   str(args, "resource_id"),
			"module_id":     str(args, "module_id"),
			"topic":         str(args, "topic"),
			"repo_id":       str(args, "repo_id"),
			"base_ref":      str(args, "base_ref"),
			"head_ref":      str(args, "head_ref"),
			"changed_paths": stringSlice(args, "changed_paths"),
			"changes":       objectSlice(args, "changes"),
			"environment":   str(args, "environment"),
			"max_depth":     intOr(args, "max_depth", 4),
			"limit":         intOr(args, "limit", 25),
			"offset":        intOr(args, "offset", 0),
		}}, true, nil
	case "plan_developer_change":
		return &routecontract.Request{Method: "POST", Path: "/api/v0/impact/developer-change-plan", Body: map[string]any{
			"developer_intent": str(args, "developer_intent"),
			"target":           str(args, "target"),
			"target_type":      str(args, "target_type"),
			"service_name":     str(args, "service_name"),
			"workload_id":      str(args, "workload_id"),
			"resource_id":      str(args, "resource_id"),
			"module_id":        str(args, "module_id"),
			"topic":            str(args, "topic"),
			"repo_id":          str(args, "repo_id"),
			"base_ref":         str(args, "base_ref"),
			"head_ref":         str(args, "head_ref"),
			"changed_paths":    stringSlice(args, "changed_paths"),
			"changes":          objectSlice(args, "changes"),
			"environment":      str(args, "environment"),
			"max_depth":        intOr(args, "max_depth", 4),
			"limit":            intOr(args, "limit", 25),
			"offset":           intOr(args, "offset", 0),
		}}, true, nil
	default:
		return nil, false, nil
	}
}

// ecosystemDependencyGraphRoute maps get_ecosystem_dependency_graph to
// GET /api/v0/ecosystem/dependency-graph (eshu-hq/eshu#12675, #12697). Optional
// scope, include_summaries, include_edges, limit, and cursor forward verbatim
// when present and non-empty; match joins a non-empty string array with commas
// and rejects wrong-typed or empty elements fail-closed before issuing a core
// read.
func ecosystemDependencyGraphRoute(args map[string]any) (*routecontract.Request, error) {
	query := map[string]string{}
	setVerbatimQueryArg(query, "scope", args)
	setVerbatimQueryArg(query, "include_summaries", args)
	setVerbatimQueryArg(query, "include_edges", args)
	setVerbatimQueryArg(query, "limit", args)
	setVerbatimQueryArg(query, "cursor", args)
	matchCSV, hasMatch, err := joinEcosystemMatchArg(args)
	if err != nil {
		return nil, err
	}
	if hasMatch {
		query["match"] = matchCSV
	}
	return &routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/ecosystem/dependency-graph",
		Query:  query,
	}, nil
}

func joinEcosystemMatchArg(args map[string]any) (string, bool, error) {
	raw, present := args["match"]
	if !present || raw == nil {
		return "", false, nil
	}
	switch typed := raw.(type) {
	case []string:
		if len(typed) == 0 {
			return "", false, nil
		}
		parts := make([]string, 0, len(typed))
		for i, item := range typed {
			trimmed := strings.TrimSpace(item)
			if trimmed == "" {
				return "", false, fmt.Errorf("get_ecosystem_dependency_graph: match[%d] must not be empty", i)
			}
			parts = append(parts, trimmed)
		}
		return strings.Join(parts, ","), true, nil
	case []any:
		if len(typed) == 0 {
			return "", false, nil
		}
		parts := make([]string, 0, len(typed))
		for i, item := range typed {
			text, ok := item.(string)
			if !ok {
				return "", false, fmt.Errorf("get_ecosystem_dependency_graph: match[%d] must be a string", i)
			}
			trimmed := strings.TrimSpace(text)
			if trimmed == "" {
				return "", false, fmt.Errorf("get_ecosystem_dependency_graph: match[%d] must not be empty", i)
			}
			parts = append(parts, trimmed)
		}
		return strings.Join(parts, ","), true, nil
	default:
		return "", false, fmt.Errorf("get_ecosystem_dependency_graph: match must be an array of strings")
	}
}

// compareRoute maps environment-comparison tools to their bounded internal HTTP
// endpoints. Split out of resolveRoute's main switch to keep dispatch.go under
// the file-size cap.
func compareRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	switch toolName {
	case "compare_environments":
		return &routecontract.Request{Method: "POST", Path: "/api/v0/compare/environments", Body: map[string]any{
			"workload_id": str(args, "workload_id"),
			"left":        str(args, "left"),
			"right":       str(args, "right"),
			"limit":       intOr(args, "limit", 50),
		}}, true
	default:
		return nil, false
	}
}
