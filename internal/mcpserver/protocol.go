// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

// JSON-RPC and MCP wire types plus initialize version negotiation, ported
// from go/internal/mcp/server.go and protocol_version.go at 9922b49.
// Supported versions, negotiation, and truncation bound are unchanged. The
// serverInfo name and version are the destination's own: this is an
// independently released binary, so initialize identifies it honestly rather
// than echoing core's build. See docs/internal/parity.md.

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	registry "github.com/eshu-hq/eshu-mcp"
)

// JSON-RPC 2.0 message types.

type jsonrpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonrpcResponse struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      any           `json:"id,omitempty"`
	Result  any           `json:"result,omitempty"`
	Error   *jsonrpcError `json:"error,omitempty"`
}

type jsonrpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// MCP-specific types.

type mcpInitializeResult struct {
	ProtocolVersion string          `json:"protocolVersion"`
	Capabilities    mcpCapabilities `json:"capabilities"`
	ServerInfo      mcpServerInfo   `json:"serverInfo"`
	Instructions    string          `json:"instructions,omitempty"`
}

// serverInstructions is the deterministic, bounded operational playbook
// returned in the MCP initialize handshake so clients follow Eshu's read-only
// discovery, count-first, pagination, truth-envelope, and parallel batching
// conventions without extra round-trips.
const serverInstructions = `Eshu is a strictly read-only context graph for code, services, cloud infrastructure, and security.

Workflow:
1. Discover: Call ` + "`find_tool`" + ` with a plain-English intent and known anchors (repo_id, service_id, workload_id, environment, cve_id, account_id, arn, instance_id, package_id, image_digest), then run chosen tools with ` + "`call_tool`" + ` (or directly when exposed).
2. Summarize before listing: Prefer ` + "`count_*`" + `, ` + "`get_*_inventory`" + `, ` + "`get_*_summary`" + `, and rollup tools before ` + "`list_*`" + ` or file-body reads to keep queries bounded and fast.
3. Pagination: Inspect ` + "`pagination`" + ` metadata and advance pages by passing ` + "`next_args`" + ` verbatim. When ` + "`total_pages > 10`" + `, switch to a ` + "`count_*`" + ` or inventory rollup or tighten filters instead of paging exhaustively.
4. Truth envelope: Every tool returns {data, truth, error}. Read payloads from ` + "`data`" + ` and check ` + "`truth.level`" + `, ` + "`omissions`" + `, and ` + "`missing_evidence`" + ` before claiming absence or completeness.
5. Parallel batching: All Eshu tools are read-only and idempotent; batch independent ` + "`call_tool`" + ` invocations in parallel.

Domain entry tools:
- Security & hosts: ` + "`get_devsecops_posture`" + `, ` + "`count_security_findings`" + `, ` + "`list_security_findings`" + `, ` + "`rank_remediation_actions`" + `, ` + "`list_toxic_exposure_combinations`" + `, ` + "`investigate_host_blast_radius`" + `
- Supply chain & CVEs: ` + "`correlate_cve_end_to_end`" + `, ` + "`count_supply_chain_impact_findings`" + `, ` + "`list_supply_chain_impact_findings`" + `, ` + "`list_advisory_evidence`" + `
- Cloud & IaC: ` + "`count_cloud_resources`" + `, ` + "`find_infra_resources`" + `, ` + "`list_cloud_resources`" + `, ` + "`resolve_entity`" + `
- Kubernetes: ` + "`count_kubernetes_resources`" + `, ` + "`list_kubernetes_resources`" + `, ` + "`get_kubernetes_topology`" + `
- Code, repos & services: ` + "`get_repo_summary`" + `, ` + "`get_repo_story`" + `, ` + "`get_service_story`" + `, ` + "`search_file_content`" + `, ` + "`find_symbol`" + ``

type mcpCapabilities struct {
	Tools     *mcpToolsCap     `json:"tools,omitempty"`
	Resources *mcpResourcesCap `json:"resources,omitempty"`
	Prompts   *mcpPromptsCap   `json:"prompts,omitempty"`
}

type mcpToolsCap struct {
	ListChanged bool `json:"listChanged"`
}

type mcpResourcesCap struct {
	Subscribe   bool `json:"subscribe"`
	ListChanged bool `json:"listChanged"`
}

type mcpPromptsCap struct {
	ListChanged bool `json:"listChanged"`
}

type mcpServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type mcpToolsListResult struct {
	Tools []registry.ToolDefinition `json:"tools"`
}

type mcpToolCallMeta struct {
	ProgressToken json.RawMessage `json:"progressToken,omitempty"`
}

type mcpToolCallParams struct {
	Name      string           `json:"name"`
	Arguments map[string]any   `json:"arguments"`
	Meta      *mcpToolCallMeta `json:"_meta,omitempty"`
}

const (
	protocolVersion20241105 = "2024-11-05"
	protocolVersion20250618 = "2025-06-18"
)

// supportedProtocolVersions lists the MCP protocol revisions this server
// implements, oldest first. The last entry is the server's latest and is the
// answer for a request that names no supported version.
//
// 2024-11-05 serves the legacy HTTP+SSE transport (GET /sse + POST /mcp/message).
// 2025-06-18 serves Streamable HTTP (POST/DELETE/GET /mcp), validates the
// MCP-Protocol-Version header, projects outputSchema on tools/list, and streams
// notifications/progress keepalives when requested.
var supportedProtocolVersions = []string{protocolVersion20241105, protocolVersion20250618}

// negotiateProtocolVersion answers the initialize version negotiation: a
// supported requested version is echoed back unchanged, and any other
// request, including an empty one, gets the latest version in supported. An
// empty supported list answers with the empty string instead of panicking.
// The match is exact.
func negotiateProtocolVersion(requested string, supported []string) string {
	if len(supported) == 0 {
		return ""
	}
	if slices.Contains(supported, requested) {
		return requested
	}
	return supported[len(supported)-1]
}

// maxLoggedVersionBytes bounds a client-supplied version string in a log line.
const maxLoggedVersionBytes = 64

// truncateForLog bounds a client-supplied string before it reaches a log line,
// so a hostile initialize cannot write an unbounded value. The cut backs up to
// a rune boundary, so the logged value stays valid UTF-8.
func truncateForLog(s string) string {
	if len(s) <= maxLoggedVersionBytes {
		return s
	}
	cut := maxLoggedVersionBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}

// IsProductionProfile reports whether raw names the production query
// profile. Profile names match case-sensitively after trimming, mirroring
// querycontract.ParseQueryProfile; anything else keeps the full surface.
func IsProductionProfile(raw string) bool {
	return strings.TrimSpace(raw) == "production"
}
