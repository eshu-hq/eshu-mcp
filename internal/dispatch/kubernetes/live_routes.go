// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package kubernetestools

// Ported from go/internal/mcp/kubernetes/live_routes.go
// (4d6507d663) with routecontract imports and offset forwarding on
// count_kubernetes_resources. See docs/internal/parity.md.

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// liveFilterKeys are the filter query keys GET /api/v0/kubernetes/resources
// and its summary route read. Dropping one returns 200 over a wider set than
// the caller named, so the route tests pin each key.
var liveFilterKeys = []string{
	"cluster_id", "environment", "image_ref", "kind", "label", "namespace",
	"node_name", "q", "repo_id", "service_account", "workload_id",
}

// liveFilterQuery carries only the filters the caller named. An omitted
// filter must not reach the route as key=: the handler validates a present
// label strictly, so an empty one is a 400, and every other filter treats
// empty as absent anyway.
func liveFilterQuery(args routecontract.Arguments) map[string]string {
	q := make(map[string]string, len(liveFilterKeys)+3)
	for _, key := range liveFilterKeys {
		setNonEmpty(q, key, args.String(key))
	}
	q["limit"] = strconv.Itoa(args.IntOr("limit", 50))
	return q
}

// setNonEmpty sets q[key] only for a non-empty value.
func setNonEmpty(q map[string]string, key, value string) {
	if value != "" {
		q[key] = value
	}
}

// resourcesRequest maps list_kubernetes_resources to
// GET /api/v0/kubernetes/resources. The handler owns the 1..200 limit bound
// and the filter validation; the cursor is opaque and bound to the filters.
func resourcesRequest(args routecontract.Arguments) routecontract.Request {
	q := liveFilterQuery(args)
	setNonEmpty(q, "cursor", args.String("cursor"))
	return routecontract.Request{Method: "GET", Path: "/api/v0/kubernetes/resources", Query: q}
}

// setOptionalRawQuery sets q[key] when args[key] is present, non-nil, and
// non-empty after string formatting. Integer-valued floats format without a
// decimal point; invalid non-empty values pass through verbatim so core
// rejects them with 400 rather than silently coercing them.
func setOptionalRawQuery(q map[string]string, key string, args routecontract.Arguments) {
	raw, ok := args[key]
	if !ok || raw == nil {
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
		const maxSafeInt64Float = float64(1 << 63)
		if !math.IsNaN(v) && !math.IsInf(v, 0) && v == math.Trunc(v) && v >= math.MinInt64 && v < maxSafeInt64Float {
			q[key] = strconv.FormatInt(int64(v), 10)
			return
		}
		q[key] = strconv.FormatFloat(v, 'g', -1, 64)
	case float32:
		const maxSafeInt64Float = float64(1 << 63)
		f := float64(v)
		if !math.IsNaN(f) && !math.IsInf(f, 0) && f == math.Trunc(f) && f >= math.MinInt64 && f < maxSafeInt64Float {
			q[key] = strconv.FormatInt(int64(f), 10)
			return
		}
		q[key] = strconv.FormatFloat(f, 'g', -1, 32)
	default:
		if s := strings.TrimSpace(fmt.Sprint(raw)); s != "" {
			q[key] = s
		}
	}
}

// resourceSummaryRequest maps count_kubernetes_resources to
// GET /api/v0/kubernetes/resources/summary; the handler rejects a group_by
// outside its allowlist with 400.
func resourceSummaryRequest(args routecontract.Arguments) routecontract.Request {
	q := liveFilterQuery(args)
	setNonEmpty(q, "group_by", args.String("group_by"))
	setOptionalRawQuery(q, "offset", args)
	return routecontract.Request{Method: "GET", Path: "/api/v0/kubernetes/resources/summary", Query: q}
}

// topologyRequest maps get_kubernetes_topology to
// GET /api/v0/kubernetes/topology/{object_id}. object_id is path-escaped
// because live object IDs may contain '/'.
func topologyRequest(args routecontract.Arguments) routecontract.Request {
	q := map[string]string{}
	setNonEmpty(q, "cluster_id", args.String("cluster_id"))
	setOptionalRawQuery(q, "limit", args)
	return routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/kubernetes/topology/" + url.PathEscape(args.String("object_id")),
		Query:  q,
	}
}
