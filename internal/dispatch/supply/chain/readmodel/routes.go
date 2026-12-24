// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

// Package readmodel routes the eshu-hq/eshu#12259 advisory-catalog parity
// tools and the migration 497/498 supply-chain read-model search tools to
// their core HTTP routes. Ported from go/internal/mcp/supply/chain/readmodel
// at eshu#12259; see docs/internal/parity.md.
package readmodel

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// Route selects the internal HTTP request for the advisory parity and
// migration 497 supply-chain read-model tools. It reports handled only for the
// five tools owned by this package and returns an error when an explicitly
// supplied typed parameter (such as kev) fails validation.
func Route(toolName string, args routecontract.Arguments) (routecontract.Request, bool, error) {
	switch toolName {
	case "list_advisories":
		req, err := advisoriesRequest(args)
		return req, true, err
	case "get_vulnerability_detail":
		return vulnerabilityDetailRequest(args), true, nil
	case "list_sbom_components":
		return sbomComponentsRequest(args), true, nil
	case "list_code_scanning_alerts":
		return codeScanningAlertsRequest(args), true, nil
	case "list_secret_scanning_alerts":
		return secretScanningAlertsRequest(args), true, nil
	default:
		return routecontract.Request{}, false, nil
	}
}

// advisoriesRequest maps list_advisories to the vulnerability-intelligence
// catalog route GET /api/v0/supply-chain/advisories. An omitted kev is not
// forwarded, an explicit boolean is forwarded verbatim as "true"/"false" (on
// the catalog route kev=true limits results to CISA KEV advisories while
// kev=false lists all advisories), and a non-boolean kev is refused here
// rather than silently widening the read. after_cvss is forwarded only when
// set; it pairs with after_advisory_key.
func advisoriesRequest(args routecontract.Arguments) (routecontract.Request, error) {
	query := map[string]string{
		"after_advisory_key": args.String("after_advisory_key"),
		"ecosystem":          args.String("ecosystem"),
		"limit":              strconv.Itoa(args.IntOr("limit", 50)),
		"q":                  args.String("q"),
		"severity":           args.String("severity"),
	}
	encoded, err := optionalBool(args, "kev")
	if err != nil {
		return routecontract.Request{}, err
	}
	if encoded != "" {
		query["kev"] = encoded
	}
	if encoded := optionalFloat(args, "after_cvss"); encoded != "" {
		query["after_cvss"] = encoded
	}
	return routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/supply-chain/advisories",
		Query:  query,
	}, nil
}

// vulnerabilityDetailRequest maps get_vulnerability_detail to
// GET /api/v0/supply-chain/vulnerabilities/{advisory_id}. The id is one
// escaped path segment. The tool schema requires advisory_id, so the router
// refuses a call that omits it before dispatch.
func vulnerabilityDetailRequest(args routecontract.Arguments) routecontract.Request {
	return routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/supply-chain/vulnerabilities/" + url.PathEscape(args.String("advisory_id")),
	}
}

// sbomComponentsRequest maps list_sbom_components to
// GET /api/v0/supply-chain/sbom-components (sbom_components_current).
func sbomComponentsRequest(args routecontract.Arguments) routecontract.Request {
	return routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/supply-chain/sbom-components",
		Query: map[string]string{
			"cursor":         args.String("cursor"),
			"ecosystem":      args.String("ecosystem"),
			"license":        args.String("license"),
			"limit":          strconv.Itoa(args.IntOr("limit", 50)),
			"package_name":   args.String("package_name"),
			"purl":           args.String("purl"),
			"repository_id":  args.String("repository_id"),
			"scope_id":       args.String("scope_id"),
			"subject_digest": args.String("subject_digest"),
			"version":        args.String("version"),
			"workload_id":    args.String("workload_id"),
		},
	}
}

// codeScanningAlertsRequest maps list_code_scanning_alerts to
// GET /api/v0/supply-chain/code-scanning/alerts
// (security_scanning_alerts_current, metadata only).
func codeScanningAlertsRequest(args routecontract.Arguments) routecontract.Request {
	return routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/supply-chain/code-scanning/alerts",
		Query: map[string]string{
			"cursor":        args.String("cursor"),
			"limit":         strconv.Itoa(args.IntOr("limit", 50)),
			"provider":      args.String("provider"),
			"repository_id": args.String("repository_id"),
			"rule_id":       args.String("rule_id"),
			"scope_id":      args.String("scope_id"),
			"severity":      args.String("severity"),
			"state":         args.String("state"),
		},
	}
}

// secretScanningAlertsRequest maps list_secret_scanning_alerts to
// GET /api/v0/supply-chain/secret-scanning/alerts. The route carries only
// classification filters; secret_type is a detector pattern id, never a
// secret value, and the handler never returns raw secrets, matched snippets,
// SARIF messages, or free-text dismissal comments.
func secretScanningAlertsRequest(args routecontract.Arguments) routecontract.Request {
	return routecontract.Request{
		Method: "GET",
		Path:   "/api/v0/supply-chain/secret-scanning/alerts",
		Query: map[string]string{
			"cursor":        args.String("cursor"),
			"limit":         strconv.Itoa(args.IntOr("limit", 50)),
			"provider":      args.String("provider"),
			"repository_id": args.String("repository_id"),
			"resolution":    args.String("resolution"),
			"scope_id":      args.String("scope_id"),
			"secret_type":   args.String("secret_type"),
			"state":         args.String("state"),
			"validity":      args.String("validity"),
		},
	}
}

// optionalBool encodes an explicitly supplied boolean as "true" or "false",
// returns "" when the key is absent or null, and errors on any other type.
func optionalBool(args routecontract.Arguments, key string) (string, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return "", nil
	}
	v, ok := raw.(bool)
	if !ok {
		return "", fmt.Errorf("%s must be a boolean", key)
	}
	return strconv.FormatBool(v), nil
}

// optionalFloat encodes a numeric (or pre-encoded string) cursor value and
// returns "" when the key is absent, null, or of an unsupported type.
func optionalFloat(args routecontract.Arguments, key string) string {
	raw, ok := args[key]
	if !ok || raw == nil {
		return ""
	}
	switch v := raw.(type) {
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case string:
		return v
	default:
		return ""
	}
}
