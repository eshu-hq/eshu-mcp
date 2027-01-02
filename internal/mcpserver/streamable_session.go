// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/router"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

const (
	mcpProtocolVersionHeader = "MCP-Protocol-Version"
	mcpSessionIDHeader       = "Mcp-Session-Id"

	defaultStreamableSessionTTL              = 30 * time.Minute
	defaultMaxStreamableSessions             = 4096
	defaultMaxStreamableSessionsPerPrincipal = 64

	// sessionNotFoundErrorCode sits in the JSON-RPC implementation-defined
	// server error range alongside -32001 (principal mismatch) and -32002
	// (SSE session cap).
	sessionNotFoundErrorCode = -32004
)

// WithStreamableSessionTTL configures the idle expiration window for
// Streamable HTTP sessions minted on POST /mcp initialize. Values <= 0 keep
// the default (30m).
func WithStreamableSessionTTL(ttl time.Duration) ServerOption {
	return func(s *Server) {
		if ttl > 0 {
			s.streamableSessions.ttl = ttl
		}
	}
}

// WithMaxStreamableSessions caps the number of in-memory Streamable HTTP
// sessions. When full, expired sessions and then the least-recently-used
// session are evicted so memory remains strictly bounded. Values < 1 keep the
// default (4096).
func WithMaxStreamableSessions(limit int) ServerOption {
	return func(s *Server) {
		if limit >= 1 {
			s.streamableSessions.maxSessions = limit
		}
	}
}

// WithMaxStreamableSessionsPerPrincipal caps the number of in-memory
// Streamable HTTP sessions a single principal may hold concurrently. When a
// principal hits this cap, its own least-recently-used session is evicted
// before any other principal is affected. Values < 1 keep the default (64).
func WithMaxStreamableSessionsPerPrincipal(limit int) ServerOption {
	return func(s *Server) {
		if limit >= 1 {
			s.streamableSessions.maxPerPrincipal = limit
		}
	}
}

// StreamableSessionsActive reports the number of currently tracked Streamable
// HTTP sessions (pruning expired entries first) for /healthz observability.
func (s *Server) StreamableSessionsActive() int {
	return s.streamableSessions.activeCount()
}

type streamableSession struct {
	id               string
	principal        string
	protocolVersion  string
	surface          router.Surface
	shape            resultshape.Mode
	negotiatedShape  resultshape.Mode
	structuredOptOut bool
	lastAccess       time.Time
	lastSeq          uint64
}

type sessionLookupOutcome int

const (
	sessionFound sessionLookupOutcome = iota
	sessionNotFound
	sessionPrincipalMismatch
)

type streamableSessionStore struct {
	mu              sync.Mutex
	sessions        map[string]*streamableSession
	ttl             time.Duration
	maxSessions     int
	maxPerPrincipal int
	nextSeq         uint64
	logger          *slog.Logger
	metrics         *telemetry.Metrics
	now             func() time.Time
}

func newStreamableSessionStore(logger *slog.Logger) *streamableSessionStore {
	return &streamableSessionStore{
		sessions:        make(map[string]*streamableSession),
		ttl:             defaultStreamableSessionTTL,
		maxSessions:     defaultMaxStreamableSessions,
		maxPerPrincipal: defaultMaxStreamableSessionsPerPrincipal,
		logger:          logger,
		now:             time.Now,
	}
}

func (st *streamableSessionStore) effectiveTTL() time.Duration {
	if st.ttl <= 0 {
		return defaultStreamableSessionTTL
	}
	return st.ttl
}

func (st *streamableSessionStore) effectiveMax() int {
	if st.maxSessions < 1 {
		return defaultMaxStreamableSessions
	}
	return st.maxSessions
}

func (st *streamableSessionStore) effectiveMaxPerPrincipal() int {
	if st.maxPerPrincipal < 1 {
		return defaultMaxStreamableSessionsPerPrincipal
	}
	return st.maxPerPrincipal
}

func (st *streamableSessionStore) pruneExpiredLocked(now time.Time) {
	ttl := st.effectiveTTL()
	for id, sess := range st.sessions {
		if now.Sub(sess.lastAccess) > ttl {
			delete(st.sessions, id)
		}
	}
}

func isOlderSession(candidate, current *streamableSession) bool {
	if candidate.lastAccess.Equal(current.lastAccess) {
		return candidate.lastSeq < current.lastSeq
	}
	return candidate.lastAccess.Before(current.lastAccess)
}

func (st *streamableSessionStore) countPrincipalLocked(principal string) int {
	count := 0
	for _, sess := range st.sessions {
		if sess.principal == principal {
			count++
		}
	}
	return count
}

func (st *streamableSessionStore) oldestForPrincipalLocked(principal string) string {
	var oldestID string
	var oldest *streamableSession
	for id, candidate := range st.sessions {
		if candidate.principal != principal {
			continue
		}
		if oldest == nil || isOlderSession(candidate, oldest) {
			oldestID = id
			oldest = candidate
		}
	}
	return oldestID
}

func (st *streamableSessionStore) oldestGlobalLocked() (string, string) {
	var oldestID string
	var oldest *streamableSession
	for id, candidate := range st.sessions {
		if oldest == nil || isOlderSession(candidate, oldest) {
			oldestID = id
			oldest = candidate
		}
	}
	if oldest == nil {
		return "", ""
	}
	return oldestID, oldest.principal
}

func (st *streamableSessionStore) create(sess streamableSession) {
	st.mu.Lock()
	now := st.now()
	st.pruneExpiredLocked(now)

	perPrincipalCap := st.effectiveMaxPerPrincipal()
	principalEvicted := 0
	for st.countPrincipalLocked(sess.principal) >= perPrincipalCap {
		oldestID := st.oldestForPrincipalLocked(sess.principal)
		if oldestID == "" {
			break
		}
		delete(st.sessions, oldestID)
		principalEvicted++
	}

	maxCap := st.effectiveMax()
	globalEvicted := 0
	crossPrincipal := false
	for len(st.sessions) >= maxCap {
		oldestID, evictedPrincipal := st.oldestGlobalLocked()
		if oldestID == "" {
			break
		}
		if evictedPrincipal != sess.principal {
			crossPrincipal = true
		}
		delete(st.sessions, oldestID)
		globalEvicted++
	}

	st.nextSeq++
	sess.lastAccess = now
	sess.lastSeq = st.nextSeq
	cp := sess
	st.sessions[sess.id] = &cp
	active := len(st.sessions)
	logger := st.logger
	metrics := st.metrics
	st.mu.Unlock()

	if principalEvicted > 0 {
		metrics.RecordStreamableSessionsEvicted(context.Background(), "principal_cap", principalEvicted)
	}
	if globalEvicted > 0 {
		metrics.RecordStreamableSessionsEvicted(context.Background(), "global_cap", globalEvicted)
	}
	if logger != nil {
		if principalEvicted > 0 {
			logger.Debug("streamable mcp session evicted at per-principal cap",
				"per_principal_cap", perPrincipalCap,
				"evicted", principalEvicted,
				"active", active,
			)
		}
		if globalEvicted > 0 {
			logger.Warn("streamable mcp session evicted at global cap",
				"active", active,
				"global_cap", maxCap,
				"evicted", globalEvicted,
				"cross_principal", crossPrincipal,
			)
		}
	}
}

func (st *streamableSessionStore) lookup(id, principal string) (streamableSession, sessionLookupOutcome) {
	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[id]
	if !ok {
		return streamableSession{}, sessionNotFound
	}
	now := st.now()
	if now.Sub(sess.lastAccess) > st.effectiveTTL() {
		delete(st.sessions, id)
		return streamableSession{}, sessionNotFound
	}
	if sess.principal != "" && principal != sess.principal {
		return streamableSession{}, sessionPrincipalMismatch
	}
	st.nextSeq++
	sess.lastAccess = now
	sess.lastSeq = st.nextSeq
	return *sess, sessionFound
}

func (st *streamableSessionStore) delete(id, principal string) sessionLookupOutcome {
	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[id]
	if !ok {
		return sessionNotFound
	}
	now := st.now()
	if now.Sub(sess.lastAccess) > st.effectiveTTL() {
		delete(st.sessions, id)
		return sessionNotFound
	}
	if sess.principal != "" && principal != sess.principal {
		return sessionPrincipalMismatch
	}
	delete(st.sessions, id)
	return sessionFound
}

func (st *streamableSessionStore) activeCount() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.pruneExpiredLocked(st.now())
	return len(st.sessions)
}

type protocolVersionContextKey struct{}

func withProtocolVersion(ctx context.Context, version string) context.Context {
	return context.WithValue(ctx, protocolVersionContextKey{}, version)
}

func protocolVersionFromContext(ctx context.Context) string {
	ver, ok := ctx.Value(protocolVersionContextKey{}).(string)
	if !ok || ver == "" {
		return protocolVersion20241105
	}
	return ver
}

type streamableInitContextKey struct{}

// streamableInitCapture records the protocol version and result shape
// negotiated during POST /mcp initialize so handleStreamablePost can persist
// them into the minted Mcp-Session-Id without duplicating initialize logic.
type streamableInitCapture struct {
	protocolVersion  string
	negotiatedShape  resultshape.Mode
	structuredOptOut bool
}

func withStreamableInitCapture(ctx context.Context, cap *streamableInitCapture) context.Context {
	return context.WithValue(ctx, streamableInitContextKey{}, cap)
}

func streamableInitFromContext(ctx context.Context) *streamableInitCapture {
	cap, ok := ctx.Value(streamableInitContextKey{}).(*streamableInitCapture)
	if !ok {
		return nil
	}
	return cap
}

// validateProtocolVersionHeader checks the MCP-Protocol-Version HTTP header
// per the MCP 2025-06-18 specification. When absent, explicit is false and the
// caller falls back to the session's negotiated version or 2024-11-05. When
// present with an unsupported, empty, or duplicated value, it logs a sanitized
// warning, writes 400 Bad Request, and returns ok=false.
func (s *Server) validateProtocolVersionHeader(w http.ResponseWriter, r *http.Request) (version string, explicit bool, ok bool) {
	values := r.Header.Values(mcpProtocolVersionHeader)
	if len(values) == 0 {
		return "", false, true
	}
	raw := strings.TrimSpace(values[0])
	if len(values) > 1 || !slices.Contains(supportedProtocolVersions, raw) {
		s.logger.Warn("unsupported MCP-Protocol-Version header",
			"protocol_version", truncateForLog(sanitizeClientInfoValue(raw)),
			"path", r.URL.Path)
		writeUnsupportedProtocolVersionError(w)
		return "", false, false
	}
	return raw, true, true
}

func writeUnsupportedProtocolVersionError(w http.ResponseWriter) {
	msg := fmt.Sprintf("unsupported %s header; supported versions: %s",
		mcpProtocolVersionHeader, strings.Join(supportedProtocolVersions, ", "))
	writeBadRequestRPC(w, -32600, msg)
}

func writeSessionNotFoundError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	if err := json.NewEncoder(w).Encode(jsonrpcResponse{
		JSONRPC: "2.0",
		Error:   &jsonrpcError{Code: sessionNotFoundErrorCode, Message: "unknown or expired MCP session; re-initialize"},
	}); err != nil {
		return
	}
}

func writeBadRequestRPC(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	if err := json.NewEncoder(w).Encode(jsonrpcResponse{
		JSONRPC: "2.0",
		Error:   &jsonrpcError{Code: code, Message: msg},
	}); err != nil {
		return
	}
}
