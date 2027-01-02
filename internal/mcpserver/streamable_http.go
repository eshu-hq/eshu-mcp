// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/eshu-hq/eshu-sdk/wirecontract/httpwire"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// acceptsEventStream reports whether the request's Accept header explicitly
// accepts text/event-stream with a non-zero quality weight.
func acceptsEventStream(r *http.Request) bool {
	for _, header := range r.Header.Values("Accept") {
		for _, part := range strings.Split(header, ",") {
			tokens := strings.Split(strings.TrimSpace(part), ";")
			if len(tokens) == 0 {
				continue
			}
			mediaType := strings.ToLower(strings.TrimSpace(tokens[0]))
			if mediaType != "text/event-stream" {
				continue
			}
			accepted := true
			for _, param := range tokens[1:] {
				k, v, hasEq := strings.Cut(strings.TrimSpace(param), "=")
				if !hasEq || !strings.EqualFold(strings.TrimSpace(k), "q") {
					continue
				}
				if q, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && q <= 0 {
					accepted = false
				}
			}
			if accepted {
				return true
			}
		}
	}
	return false
}

// handleStreamablePost serves MCP 2025-06-18 Streamable HTTP POST /mcp.
//
// Session & reconnect semantics:
//   - `initialize` negotiates protocolVersion and clientInfo result shape,
//     mints a principal-bound Mcp-Session-Id (bounded by TTL and LRU capacity),
//     and returns Mcp-Session-Id + MCP-Protocol-Version response headers.
//   - Subsequent requests with a valid Mcp-Session-Id recover the session's
//     negotiated protocolVersion, surface, and result shape (still overridden
//     by explicit MCP-Protocol-Version / ?surface= / ?shape=). A cross-principal
//     Mcp-Session-Id is refused with 403; an unknown or expired Mcp-Session-Id
//     returns 404 Not Found per MCP 2025-06-18 to trigger re-initialization.
//   - Requests without Mcp-Session-Id run statelessly (resilient to VPN drops
//     and load-balancer restarts), using MCP-Protocol-Version (or 2024-11-05
//     when omitted).
//   - Notifications return 202 Accepted with an empty body.
//   - Long-running tools/call with _meta.progressToken and Accept:
//     text/event-stream upgrade cleanly to SSE progress streaming once the call
//     exceeds the configured progress threshold.
func (s *Server) handleStreamablePost(w http.ResponseWriter, r *http.Request) {
	headerVer, hasHeaderVer, ok := s.validateProtocolVersionHeader(w, r)
	if !ok {
		return
	}

	surface, err := parseSurfaceParam(r)
	if err != nil {
		writeSurfaceError(w, err)
		return
	}
	shape, err := parseShapeParam(r)
	if err != nil {
		writeSurfaceError(w, err)
		return
	}

	maxBytes := s.maxMessageBodyBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	var req jsonrpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			s.logger.Warn("mcp message body exceeds maximum size", "max_bytes", maxBytes)
			writeBodyTooLargeError(w, maxBytes)
			return
		}
		writeBadRequestRPC(w, -32700, "parse error")
		return
	}

	ctx := r.Context()
	authHeader := r.Header.Get("Authorization")
	principal := principalKey(ctx)

	if req.Method == "initialize" {
		if surface != "" {
			ctx = withSurfaceOverride(ctx, surface)
		}
		if shape != "" {
			ctx = resultshape.WithOverride(ctx, shape)
		}
		initCap := &streamableInitCapture{}
		ctx = withStreamableInitCapture(ctx, initCap)
		if hasHeaderVer {
			ctx = withProtocolVersion(ctx, headerVer)
		}
		resp := s.handleMessage(ctx, &req, authHeader)
		sessionID, mintErr := newSessionID()
		if mintErr != nil {
			s.logger.Error("streamable session id minting failed", "error", mintErr)
			httpwire.WriteJSON(w, http.StatusInternalServerError, jsonrpcResponse{
				JSONRPC: "2.0",
				Error:   &jsonrpcError{Code: -32603, Message: "internal error"},
			})
			return
		}
		s.streamableSessions.create(streamableSession{
			id:              sessionID,
			principal:       principal,
			protocolVersion: initCap.protocolVersion,
			surface:         surface,
			shape:           shape,
			negotiatedShape: initCap.negotiatedShape,
		})
		w.Header().Set(mcpSessionIDHeader, sessionID)
		if initCap.protocolVersion != "" {
			w.Header().Set(mcpProtocolVersionHeader, initCap.protocolVersion)
		}
		writeJSONRPCResponse(w, resp)
		return
	}

	var sess streamableSession
	hasSession := false
	if sessionID := strings.TrimSpace(r.Header.Get(mcpSessionIDHeader)); sessionID != "" {
		found, outcome := s.streamableSessions.lookup(sessionID, principal)
		switch outcome {
		case sessionPrincipalMismatch:
			s.logger.Warn("mcp transport session principal mismatch refused",
				"method", "mcp_streamable", "session_id", sessionID)
			writeForbiddenSessionMismatch(w)
			return
		case sessionNotFound:
			s.logger.Warn("mcp streamable session unknown or expired",
				"method", "mcp_streamable", "path", r.URL.Path)
			writeSessionNotFoundError(w)
			return
		case sessionFound:
			sess = found
			hasSession = true
			w.Header().Set(mcpSessionIDHeader, sessionID)
		}
	}

	if surface == "" && hasSession {
		surface = sess.surface
	}
	if surface != "" {
		ctx = withSurfaceOverride(ctx, surface)
	}
	if shape == "" && hasSession {
		shape = sess.shape
	}
	if shape == "" && !s.hasExplicitShape() && hasSession {
		shape = sess.negotiatedShape
	}
	effectiveVer := protocolVersion20241105
	if hasSession && sess.protocolVersion != "" {
		effectiveVer = sess.protocolVersion
	}
	if hasHeaderVer {
		effectiveVer = headerVer
	}
	if shape == "" && !s.hasExplicitShape() && !hasSession && effectiveVer == protocolVersion20250618 {
		shape = resultshape.Structured
	}
	if shape != "" {
		ctx = resultshape.WithOverride(ctx, shape)
	}
	ctx = withProtocolVersion(ctx, effectiveVer)
	w.Header().Set(mcpProtocolVersionHeader, effectiveVer)

	if req.Method == "tools/call" && acceptsEventStream(r) {
		if token, toolName, hasToken := extractProgressTarget(req.Params); hasToken {
			if flusher, canFlush := w.(http.Flusher); canFlush {
				s.serveStreamableWithProgress(w, flusher, ctx, &req, authHeader, token, toolName)
				return
			}
		}
	}

	resp := s.handleMessage(ctx, &req, authHeader)
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSONRPCResponse(w, resp)
}

// handleStreamableDelete terminates an explicit Mcp-Session-Id after checking
// principal ownership so one principal cannot tear down another's session.
func (s *Server) handleStreamableDelete(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.validateProtocolVersionHeader(w, r); !ok {
		return
	}
	sessionID := strings.TrimSpace(r.Header.Get(mcpSessionIDHeader))
	if sessionID == "" {
		writeBadRequestRPC(w, -32600, mcpSessionIDHeader+" header is required")
		return
	}
	switch s.streamableSessions.delete(sessionID, principalKey(r.Context())) {
	case sessionPrincipalMismatch:
		s.logger.Warn("mcp transport session principal mismatch refused",
			"method", "mcp_delete", "session_id", sessionID)
		writeForbiddenSessionMismatch(w)
	case sessionNotFound:
		writeSessionNotFoundError(w)
	case sessionFound:
		w.WriteHeader(http.StatusNoContent)
	}
}

// handleStreamableGet responds 405 Method Not Allowed per MCP 2025-06-18
// Streamable HTTP when the server does not offer an unsolicited server-to-client
// GET SSE stream on /mcp (after validating protocol version and session ownership).
func (s *Server) handleStreamableGet(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.validateProtocolVersionHeader(w, r); !ok {
		return
	}
	if sessionID := strings.TrimSpace(r.Header.Get(mcpSessionIDHeader)); sessionID != "" {
		if _, outcome := s.streamableSessions.lookup(sessionID, principalKey(r.Context())); outcome == sessionPrincipalMismatch {
			s.logger.Warn("mcp transport session principal mismatch refused",
				"method", "mcp_get", "session_id", sessionID)
			writeForbiddenSessionMismatch(w)
			return
		} else if outcome == sessionNotFound {
			writeSessionNotFoundError(w)
			return
		}
	}
	w.Header().Set("Allow", "POST, DELETE")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusMethodNotAllowed)
	if err := json.NewEncoder(w).Encode(jsonrpcResponse{
		JSONRPC: "2.0",
		Error:   &jsonrpcError{Code: -32600, Message: "GET /mcp SSE stream is not offered; use POST /mcp"},
	}); err != nil {
		return
	}
}

func writeJSONRPCResponse(w http.ResponseWriter, resp *jsonrpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		return
	}
}
