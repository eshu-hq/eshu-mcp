package dispatch

import (
	"strconv"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// cloudInventoryRoute maps the canonical cloud inventory and fleet cloud
// resource readback tools to their internal GET routes. It forwards only the
// bounded, non-sensitive filter parameters; the handlers validate provider,
// group_by, and management_origin against closed sets and gate capabilities by
// runtime profile.
func cloudInventoryRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	switch toolName {
	case "list_cloud_resource_inventory":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/cloud/inventory",
			Query:  cloudInventoryQuery(args),
		}, true
	case "list_cloud_resources":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/cloud/resources",
			Query:  cloudResourcesQuery(args),
		}, true
	case "count_cloud_resources":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/cloud/resources/summary",
			Query:  cloudResourcesSummaryQuery(args),
		}, true
	default:
		return nil, false
	}
}

var (
	cloudResourcesStringFilterKeys = []string{
		"provider",
		"resource_type",
		"region",
		"account_id",
		"service_kind",
		"state",
		"management_origin",
		"owning_repo_id",
		"q",
		"after_resource_type",
		"after_id",
	}

	cloudResourcesSummaryStringFilterKeys = []string{
		"provider",
		"resource_type",
		"region",
		"account_id",
		"service_kind",
		"state",
		"management_origin",
		"owning_repo_id",
		"q",
	}
)

func cloudResourcesQuery(args map[string]any) map[string]string {
	query := map[string]string{}
	for _, key := range cloudResourcesStringFilterKeys {
		if value := str(args, key); value != "" {
			query[key] = value
		}
	}
	if limit := intOr(args, "limit", 50); limit > 0 {
		query["limit"] = strconv.Itoa(limit)
	}
	return query
}

func cloudResourcesSummaryQuery(args map[string]any) map[string]string {
	query := map[string]string{}
	if groupBy := str(args, "group_by"); groupBy != "" {
		query["group_by"] = groupBy
	} else {
		query["group_by"] = "resource_type"
	}
	for _, key := range cloudResourcesSummaryStringFilterKeys {
		if value := str(args, key); value != "" {
			query[key] = value
		}
	}
	if limit := intOr(args, "limit", 100); limit > 0 {
		query["limit"] = strconv.Itoa(limit)
	}
	return query
}

// ssmHostInventoryRoute maps the SSM host inventory readback tool to its
// internal GET route. It forwards only the bounded, non-sensitive filter
// parameters; the handler validates status against the closed set and gates
// the capability by runtime profile.
func ssmHostInventoryRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	if toolName != "list_ssm_host_inventory" {
		return nil, false
	}
	return &routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/cloud/ssm-host-inventory",
		Query:  ssmHostInventoryQuery(args),
	}, true
}

func ssmHostInventoryQuery(args map[string]any) map[string]string {
	query := map[string]string{}
	for _, key := range []string{
		"instance_id",
		"account_id",
		"region",
		"status",
		"cursor",
	} {
		if value := str(args, key); value != "" {
			query[key] = value
		}
	}
	if limit := intOr(args, "limit", 10); limit > 0 {
		query["limit"] = strconv.Itoa(limit)
	}
	return query
}

func cloudInventoryQuery(args map[string]any) map[string]string {
	query := map[string]string{}
	for _, key := range []string{
		"provider",
		"scope_id",
		"account_id",
		"project_id",
		"subscription_id",
		"management_origin",
		"cursor",
	} {
		if value := str(args, key); value != "" {
			query[key] = value
		}
	}
	if limit := intOr(args, "limit", 50); limit > 0 {
		query["limit"] = strconv.Itoa(limit)
	}
	return query
}
