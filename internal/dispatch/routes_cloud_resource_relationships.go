// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

// Ported from go/internal/mcp/dispatch_cloud_inventory.go at 2d6bff996b
// (eshu#13059 supported-type catalog, eshu#13062 cloud-resource relationship
// traversal). See docs/internal/parity.md (#144).

import (
	"net/url"
	"strconv"
)

// cloudResourceTypesFilterKeys are the bounded, non-sensitive string filters
// and triple keyset cursor forwarded to GET /api/v0/cloud/resource-types.
var cloudResourceTypesFilterKeys = []string{
	"provider",
	"service_kind",
	"region",
	"account_id",
	"project_id",
	"subscription_id",
	"management_origin",
	"after_provider",
	"after_service_kind",
	"after_resource_type",
}

// cloudResourceRelationshipsFilterKeys are the string filters and opaque
// keyset cursor forwarded to GET /api/v0/cloud/resources/{id}/relationships.
var cloudResourceRelationshipsFilterKeys = []string{
	"direction",
	"relationship_type",
	"target_type",
	"account_id",
	"cursor",
}

// cloudResourceTypesQuery forwards the supported-type catalog filters. A
// present include_catalog is forwarded verbatim so a wrong-typed value fails
// loudly at HTTP; an absent one is omitted so core applies its true default.
// limit defaults to 100, matching core.
func cloudResourceTypesQuery(args map[string]any) map[string]string {
	query := map[string]string{}
	for _, key := range cloudResourceTypesFilterKeys {
		if value := str(args, key); value != "" {
			query[key] = value
		}
	}
	if raw, ok := args["include_catalog"]; ok && raw != nil {
		query["include_catalog"] = formatRawSSMQueryParam(raw)
	}
	if limit := intOr(args, "limit", 100); limit > 0 {
		query["limit"] = strconv.Itoa(limit)
	}
	return query
}

// cloudResourceRelationshipsPath escapes the anchor id as one path segment so
// canonical UIDs and ARNs carrying "/" (for example role/app-role) reach core
// as %2F inside the {id} segment instead of splitting the route. An empty id
// yields a "//" path, which ResolveRoute refuses as a missing required id.
func cloudResourceRelationshipsPath(id string) string {
	return "/api/v0/cloud/resources/" + url.PathEscape(id) + "/relationships"
}

// cloudResourceRelationshipsQuery forwards the traversal filters. A present
// limit is forwarded verbatim (core validates 1..200); an absent one sends
// core's default of 50.
func cloudResourceRelationshipsQuery(args map[string]any) map[string]string {
	query := map[string]string{}
	for _, key := range cloudResourceRelationshipsFilterKeys {
		if value := str(args, key); value != "" {
			query[key] = value
		}
	}
	if raw, ok := args["limit"]; ok && raw != nil {
		query["limit"] = formatRawSSMQueryParam(raw)
	} else {
		query["limit"] = "50"
	}
	return query
}
