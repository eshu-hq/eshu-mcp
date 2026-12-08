// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package securitytools

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// Route maps list_toxic_exposure_combinations to
// GET /api/v0/security/toxic-combinations and list_security_findings to
// GET /api/v0/security/findings, forwarding every present non-nil filter
// argument verbatim so invalid types/bounds fail loudly at HTTP.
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
