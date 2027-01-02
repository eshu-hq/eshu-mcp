// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// maxLoggedClientInfoBytes bounds client-supplied clientInfo name/version
// strings before they reach structured logs.
const maxLoggedClientInfoBytes = 128

// DefaultMaxMessageBytes is the default POST /mcp/message request body limit
// enforced via http.MaxBytesReader (1 MiB).
const DefaultMaxMessageBytes int64 = 1 << 20

// mcpClientInfo holds the MCP initialize params.clientInfo metadata.
type mcpClientInfo struct {
	Name    string
	Version string
}

// initializeRequest holds defensively parsed initialize parameters so a
// malformed clientInfo or capabilities block never breaks handshake parsing.
type initializeRequest struct {
	ProtocolVersion string
	ClientInfo      mcpClientInfo
	// explicitShape is non-empty when the client explicitly opted in or out
	// via initialize capabilities.
	explicitShape resultshape.Mode
}

// knownStructuredClientPrefixes lists normalized MCP client names/prefixes
// known to consume structuredContent natively without needing the legacy
// embedded resource duplicate copy.
var knownStructuredClientPrefixes = []string{
	"claude-code",
	"claude code",
	"claude-desktop",
	"claude desktop",
	"claude-ai",
	"cursor",
	"codex",
	"openai-codex",
	"antigravity",
	"muse",
	"windsurf",
	"cline",
	"roo-code",
	"roo code",
	"zed",
	"github-copilot",
	"vscode",
	"visual studio code",
	"gemini-cli",
	"gemini cli",
	"opencode",
}

// sanitizeClientInfoValue strips control characters (including newlines, tabs,
// ANSI escapes, and NUL bytes), trims outer spaces, and bounds the string to
// maxLoggedClientInfoBytes on a valid UTF-8 rune boundary.
func sanitizeClientInfoValue(raw string) string {
	var b strings.Builder
	b.Grow(min(len(raw), maxLoggedClientInfoBytes))
	for _, r := range raw {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if len(cleaned) <= maxLoggedClientInfoBytes {
		return cleaned
	}
	cut := maxLoggedClientInfoBytes - 3
	for cut > 0 && !utf8.RuneStart(cleaned[cut]) {
		cut--
	}
	return cleaned[:cut] + "..."
}

// parseInitializeParams extracts protocolVersion, clientInfo, and optional
// structured-shape capability signals from raw JSON-RPC initialize params.
// Malformed or non-string subfields are ignored rather than failing handshake.
func parseInitializeParams(params json.RawMessage) initializeRequest {
	var out initializeRequest
	if len(params) == 0 {
		return out
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(params, &top); err != nil {
		return out
	}
	if rawVer, ok := top["protocolVersion"]; ok {
		var ver string
		if err := json.Unmarshal(rawVer, &ver); err == nil {
			out.ProtocolVersion = ver
		}
	}
	if rawInfo, ok := top["clientInfo"]; ok {
		var infoMap map[string]json.RawMessage
		if err := json.Unmarshal(rawInfo, &infoMap); err == nil {
			if rawName, ok := infoMap["name"]; ok {
				var name string
				if err := json.Unmarshal(rawName, &name); err == nil {
					out.ClientInfo.Name = name
				}
			}
			if rawClientVer, ok := infoMap["version"]; ok {
				var ver string
				if err := json.Unmarshal(rawClientVer, &ver); err == nil {
					out.ClientInfo.Version = ver
				}
			}
		}
	}
	if rawCaps, ok := top["capabilities"]; ok {
		var caps map[string]any
		if err := json.Unmarshal(rawCaps, &caps); err == nil {
			out.explicitShape = parseStructuredCapability(caps)
		}
	}
	return out
}

// parseStructuredCapability reads an explicit structuredContent opt-in or
// opt-out from initialize.params.capabilities (top-level or experimental).
func parseStructuredCapability(caps map[string]any) resultshape.Mode {
	if caps == nil {
		return ""
	}
	if mode := parseStructuredFlag(caps); mode != "" {
		return mode
	}
	if exp, ok := caps["experimental"].(map[string]any); ok {
		if mode := parseStructuredFlag(exp); mode != "" {
			return mode
		}
	}
	return ""
}

func parseStructuredFlag(m map[string]any) resultshape.Mode {
	if flag, ok := m["structuredContent"].(bool); ok {
		if flag {
			return resultshape.Structured
		}
		return resultshape.Dual
	}
	if rawShape, ok := m["resultShape"].(string); ok {
		if parsed, err := resultshape.Parse(strings.TrimSpace(rawShape)); err == nil && strings.TrimSpace(rawShape) != "" {
			return parsed
		}
	}
	return ""
}

// negotiateResultShape chooses Structured single-copy rendering for clients
// known to consume structuredContent (or opting in explicitly), while keeping
// Dual for unknown or legacy clients.
func negotiateResultShape(req initializeRequest) resultshape.Mode {
	if req.explicitShape != "" {
		return req.explicitShape
	}
	if req.ProtocolVersion == protocolVersion20250618 {
		return resultshape.Structured
	}
	normalized := strings.ToLower(sanitizeClientInfoValue(req.ClientInfo.Name))
	if normalized == "" {
		return resultshape.Dual
	}
	for _, prefix := range knownStructuredClientPrefixes {
		if matchesClientPrefix(normalized, prefix) {
			return resultshape.Structured
		}
	}
	return resultshape.Dual
}

func matchesClientPrefix(normalized, prefix string) bool {
	if normalized == prefix {
		return true
	}
	if !strings.HasPrefix(normalized, prefix) {
		return false
	}
	next := normalized[len(prefix)]
	return next == '-' || next == '_' || next == ' ' || next == '/' || next == '.'
}

// WithMaxMessageBytes configures the maximum POST /mcp/message body size in
// bytes enforced via http.MaxBytesReader. Values <= 0 use DefaultMaxMessageBytes.
func WithMaxMessageBytes(limit int64) ServerOption {
	return func(s *Server) {
		s.maxMessageBytes = limit
	}
}

func (s *Server) maxMessageBodyBytes() int64 {
	if s.maxMessageBytes <= 0 {
		return DefaultMaxMessageBytes
	}
	return s.maxMessageBytes
}

func (s *Server) hasExplicitShape() bool {
	return s.shape != ""
}

// writeBodyTooLargeError answers an oversize POST /mcp/message request with
// HTTP 413 Request Entity Too Large and a structured JSON-RPC error envelope.
func writeBodyTooLargeError(w http.ResponseWriter, limit int64) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusRequestEntityTooLarge)
	if err := json.NewEncoder(w).Encode(jsonrpcResponse{
		JSONRPC: "2.0",
		Error: &jsonrpcError{
			Code:    -32600,
			Message: fmt.Sprintf("request body exceeds maximum size of %d bytes", limit),
		},
	}); err != nil {
		return
	}
}

// sessionContextKey carries the active SSE session into handleMessage so
// initialize can record the negotiated result shape on that session.
type sessionContextKey struct{}

func withSSESession(ctx context.Context, sess *sseSession) context.Context {
	return context.WithValue(ctx, sessionContextKey{}, sess)
}

func sseSessionFromContext(ctx context.Context) *sseSession {
	sess, ok := ctx.Value(sessionContextKey{}).(*sseSession)
	if !ok {
		return nil
	}
	return sess
}

// resolveSessionShape applies the effective result-shape precedence for a
// post-initialize request: explicit ?shape= (request or session), then server
// WithResultShape, then the session's negotiated shape. When no explicit shape
// or client opt-out is active and the effective protocol version is 2025-06-18,
// it upgrades unset or Dual negotiated shapes to Structured so 2025-06-18
// callers receive the structuredContent required by their output schema.
func resolveSessionShape(
	explicitReqOrSess resultshape.Mode,
	serverExplicit bool,
	hasSession bool,
	negotiated resultshape.Mode,
	structuredOptOut bool,
	effectiveVer string,
) resultshape.Mode {
	if explicitReqOrSess != "" {
		return explicitReqOrSess
	}
	if serverExplicit {
		return ""
	}
	var mode resultshape.Mode
	if hasSession {
		mode = negotiated
	}
	if (!hasSession || !structuredOptOut) && effectiveVer == protocolVersion20250618 && (mode == "" || mode == resultshape.Dual) {
		return resultshape.Structured
	}
	return mode
}

func (sess *sseSession) setNegotiatedShape(mode resultshape.Mode, optOut bool) {
	sess.mu.Lock()
	sess.negotiatedShape = mode
	sess.structuredOptOut = optOut
	sess.mu.Unlock()
}

func (sess *sseSession) getNegotiatedShapeState() (resultshape.Mode, bool) {
	sess.mu.Lock()
	mode, optOut := sess.negotiatedShape, sess.structuredOptOut
	sess.mu.Unlock()
	return mode, optOut
}

func (sess *sseSession) setNegotiatedProtocolVersion(ver string) {
	sess.mu.Lock()
	sess.negotiatedProtocolVersion = ver
	sess.mu.Unlock()
}

func (sess *sseSession) getNegotiatedProtocolVersion() string {
	sess.mu.Lock()
	ver := sess.negotiatedProtocolVersion
	sess.mu.Unlock()
	return ver
}

func (sess *sseSession) isClosed() bool {
	sess.mu.Lock()
	closed := sess.closed
	sess.mu.Unlock()
	return closed
}

// parseSurfaceParam reads the surface query parameter. It trims surrounding
// whitespace first, so the query and the environment agree on what they
// accept. It returns "" when the parameter is absent, empty, or only
// whitespace, so the caller keeps the process surface, and an error naming
// the allowed values when the value is unknown.
func parseSurfaceParam(r *http.Request) (router.Surface, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("surface"))
	if raw == "" {
		return "", nil
	}
	return router.ParseSurface(raw)
}

// parseShapeParam reads the shape query parameter with the same contract as
// parseSurfaceParam: trimmed, "" when absent or whitespace-only so the caller
// keeps the process shape, an error naming the allowed values when unknown,
// and a canonical (lower case) value otherwise.
func parseShapeParam(r *http.Request) (resultshape.Mode, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("shape"))
	if raw == "" {
		return "", nil
	}
	return resultshape.Parse(raw)
}

// writeSurfaceError answers an unknown surface or shape value with a 400
// JSON-RPC error whose message lists the allowed values.
func writeSurfaceError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	if err := json.NewEncoder(w).Encode(jsonrpcResponse{
		JSONRPC: "2.0",
		Error:   &jsonrpcError{Code: -32602, Message: err.Error()},
	}); err != nil {
		return
	}
}
