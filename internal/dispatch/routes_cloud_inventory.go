// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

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
	case "list_cloud_resource_types":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/cloud/resource-types",
			Query:  cloudResourceTypesQuery(args),
		}, true
	case "list_cloud_resource_relationships":
		return &routecontract.Request{
			Method: "GET",
			Path:   cloudResourceRelationshipsPath(str(args, "id")),
			Query:  cloudResourceRelationshipsQuery(args),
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
		"project_id",
		"subscription_id",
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
		"project_id",
		"subscription_id",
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
	for _, key := range []string{"attributes", "attribute_prefix"} {
		if encoded := encodeJSONObjectQueryParam(args, key); encoded != "" {
			query[key] = encoded
		}
	}
	if limit := intOr(args, "limit", 50); limit > 0 {
		query["limit"] = strconv.Itoa(limit)
	}
	return query
}

// encodeJSONObjectQueryParam JSON-encodes an object-valued filter argument
// (eshu#12976 attributes/attribute_prefix). A string value passes through
// verbatim and an absent, nil, or empty-object value is omitted, matching
// core dispatch_cloud_inventory.go.
func encodeJSONObjectQueryParam(args map[string]any, key string) string {
	raw, present := args[key]
	if !present || raw == nil {
		return ""
	}
	if s, ok := raw.(string); ok {
		return s
	}
	if m, ok := raw.(map[string]any); ok && len(m) == 0 {
		return ""
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return ""
	}
	return string(encoded)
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
	for _, key := range []string{"attributes", "attribute_prefix"} {
		if encoded := encodeJSONObjectQueryParam(args, key); encoded != "" {
			query[key] = encoded
		}
	}
	if raw, ok := args["include_catalog"]; ok && raw != nil {
		query["include_catalog"] = formatRawSSMQueryParam(raw)
	}
	if limit := intOr(args, "limit", 100); limit > 0 {
		query["limit"] = strconv.Itoa(limit)
	}
	if raw, ok := args["offset"]; ok && raw != nil {
		query["offset"] = formatRawSSMQueryParam(raw)
	}
	return query
}

// ssmHostInventoryRoute maps the SSM host inventory list and summary tools to
// their internal GET routes. It forwards only the bounded, non-sensitive
// filter parameters; the handler validates status/group_by against closed sets
// and gates the capabilities by runtime profile.
func ssmHostInventoryRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	switch toolName {
	case "list_ssm_host_inventory":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/cloud/ssm-host-inventory",
			Query:  ssmHostInventoryQuery(args, false),
		}, true
	case "count_ssm_host_inventory":
		return &routecontract.Request{
			Method: "GET",
			Path:   "/api/v0/cloud/ssm-host-inventory/summary",
			Query:  ssmHostInventoryQuery(args, true),
		}, true
	default:
		return nil, false
	}
}

func ssmHostInventoryQuery(args map[string]any, isSummary bool) map[string]string {
	query := map[string]string{}
	keys := []string{
		"instance_id",
		"account_id",
		"region",
		"status",
		"platform_name",
		"platform_version",
	}
	if isSummary {
		keys = append(keys, "group_by")
	} else {
		keys = append(keys, "cursor")
	}
	for _, key := range keys {
		if value := str(args, key); value != "" {
			query[key] = value
		}
	}
	if raw, ok := args["eol_only"]; ok && raw != nil {
		query["eol_only"] = formatRawSSMQueryParam(raw)
	}
	if raw, ok := args["limit"]; ok && raw != nil {
		query["limit"] = formatRawSSMQueryParam(raw)
	} else {
		defaultLimit := 10
		if isSummary {
			defaultLimit = 50
		}
		query["limit"] = strconv.Itoa(defaultLimit)
	}
	return query
}

func formatRawSSMQueryParam(raw any) string {
	switch v := raw.(type) {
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
		return fmt.Sprint(raw)
	}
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
		"resource_type",
		"region",
		"q",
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

var cloudDNSRecordsFilterKeys = []string{
	"provider",
	"account_id",
	"hosted_zone_id",
	"hosted_zone_name",
	"record_name",
	"record_type",
	"target",
	"owning_repo_id",
	"limit",
	"cursor",
}

// cloudDNSRecordsRoute maps list_dns_records to GET /api/v0/cloud/dns-records.
// Present non-empty scalar values are forwarded verbatim so wrong-typed or
// non-integral filters fail loudly with HTTP 400 instead of being silently
// dropped or truncated.
func cloudDNSRecordsRoute(toolName string, args map[string]any) (*routecontract.Request, bool) {
	if toolName != "list_dns_records" {
		return nil, false
	}
	return &routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/cloud/dns-records",
		Query:  cloudDNSRecordsQuery(args),
	}, true
}

func cloudDNSRecordsQuery(args map[string]any) map[string]string {
	query := map[string]string{}
	for _, key := range cloudDNSRecordsFilterKeys {
		setVerbatimQueryArg(query, key, args)
	}
	if _, hasLimit := query["limit"]; !hasLimit {
		query["limit"] = "50"
	}
	return query
}

func setVerbatimQueryArg(q map[string]string, key string, args map[string]any) {
	raw, present := args[key]
	if !present || raw == nil {
		return
	}
	switch v := raw.(type) {
	case string:
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			q[key] = trimmed
		}
	case bool:
		q[key] = strconv.FormatBool(v)
	case int:
		q[key] = strconv.Itoa(v)
	case int64:
		q[key] = strconv.FormatInt(v, 10)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			q[key] = fmt.Sprint(v)
			return
		}
		q[key] = strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			q[key] = fmt.Sprint(v)
			return
		}
		q[key] = strconv.FormatFloat(f, 'f', -1, 32)
	default:
		if s := strings.TrimSpace(fmt.Sprint(raw)); s != "" {
			q[key] = s
		}
	}
}
