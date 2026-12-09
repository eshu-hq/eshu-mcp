// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

const (
	// collectorReadinessPath is the core read-contract endpoint supplying
	// per-collector-family readiness records.
	collectorReadinessPath = "/api/v0/status/collector-readiness"

	// DefaultReadinessTTL bounds how long a per-principal readiness snapshot is
	// cached before find_tool re-probes core.
	DefaultReadinessTTL = 60 * time.Second

	// DefaultReadinessProbeTimeout bounds one readiness probe so a slow or
	// unavailable core never stalls find_tool.
	DefaultReadinessProbeTimeout = 3 * time.Second

	// DefaultReadinessMaxEntries caps the per-principal readiness cache size so
	// high-cardinality callers cannot grow memory without bound.
	DefaultReadinessMaxEntries = 512

	// disabledScoreMultiplier softly downranks tools whose backing collector
	// family is disabled without hiding them from find_tool results.
	disabledScoreMultiplier = 0.5
)

// CollectorReadinessState is the aggregated collector-readiness badge attached
// to every find_tool candidate.
type CollectorReadinessState string

const (
	// ReadinessLive reports at least one active collector instance with observations.
	ReadinessLive CollectorReadinessState = "live"
	// ReadinessZeroObservations reports an enabled/configured collector family with zero observations.
	ReadinessZeroObservations CollectorReadinessState = "zero_observations"
	// ReadinessDisabled reports a collector family whose instances are all disabled or unsupported.
	ReadinessDisabled CollectorReadinessState = "disabled"
	// ReadinessUnknown reports unavailable, permission-hidden, unmapped, or unconfigured readiness.
	ReadinessUnknown CollectorReadinessState = "unknown"
)

// ReadinessSnapshot maps normalized collector_kind names to aggregated states.
type ReadinessSnapshot map[string]CollectorReadinessState

// HasDisabled reports whether any collector family in the snapshot is disabled.
func (s ReadinessSnapshot) HasDisabled() bool {
	for _, state := range s {
		if state == ReadinessDisabled {
			return true
		}
	}
	return false
}

// CoreRawClient executes one read-contract HTTP request against core, matching
// *readcontract.Client.DoRaw.
type CoreRawClient interface {
	DoRaw(ctx context.Context, route readcontract.RawRequest, authHeader string) (int, []byte, error)
}

// ReadinessFetcher fetches per-collector-kind readiness for one caller.
type ReadinessFetcher func(ctx context.Context, authHeader string) (ReadinessSnapshot, error)

// ReadinessProvider supplies per-collector-kind readiness snapshots to find_tool.
// Implementations MUST isolate cached entries per principal/session and degrade
// cleanly to nil on error without stalling find_tool.
type ReadinessProvider interface {
	Snapshot(ctx context.Context, sessionKey, authHeader string) ReadinessSnapshot
}

type readinessRecord struct {
	CollectorKind    string `json:"collector_kind"`
	PromotionState   string `json:"promotion_state"`
	ObservationCount int    `json:"observation_count"`
}

// CoreReadinessFetcher builds a ReadinessFetcher that calls core's
// GET /api/v0/status/collector-readiness endpoint with
// Accept: application/eshu.envelope+json and the caller's forwarded
// Authorization header, aggregating entries per collector_kind.
func CoreReadinessFetcher(client CoreRawClient) ReadinessFetcher {
	return func(ctx context.Context, authHeader string) (ReadinessSnapshot, error) {
		if client == nil {
			return nil, errors.New("router: core readiness client is nil")
		}
		status, raw, err := client.DoRaw(ctx, readcontract.RawRequest{
			Method: http.MethodGet,
			Path:   collectorReadinessPath,
		}, authHeader)
		if err != nil {
			return nil, fmt.Errorf("router: collector-readiness request: %w", err)
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("router: collector-readiness HTTP %d", status)
		}
		body, err := unwrapReadinessEnvelope(raw)
		if err != nil {
			return nil, fmt.Errorf("router: collector-readiness decode: %w", err)
		}
		var payload struct {
			Readiness []readinessRecord `json:"readiness"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, fmt.Errorf("router: collector-readiness payload: %w", err)
		}
		return aggregateCollectorReadiness(payload.Readiness), nil
	}
}

func unwrapReadinessEnvelope(raw []byte) ([]byte, error) {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Data) > 0 && string(envelope.Data) != "null" {
		return envelope.Data, nil
	}
	return raw, nil
}

// aggregateCollectorReadiness collapses per-instance readiness rows into one
// state per collector_kind:
//   - live if any active (non-disabled/unsupported/permission_hidden) instance has observation_count > 0
//   - zero_observations if any active instance is configured/enabled with 0 observations
//   - unknown if any instance is permission_hidden (and none are live/zero_observations)
//   - disabled if all instances are disabled or unsupported
func aggregateCollectorReadiness(records []readinessRecord) ReadinessSnapshot {
	type familyAccum struct {
		hasLive     bool
		hasZero     bool
		hasHidden   bool
		hasDisabled bool
	}
	acc := make(map[string]*familyAccum, len(records))
	for _, rec := range records {
		kind := strings.ToLower(strings.TrimSpace(rec.CollectorKind))
		if kind == "" {
			continue
		}
		a := acc[kind]
		if a == nil {
			a = &familyAccum{}
			acc[kind] = a
		}
		switch strings.ToLower(strings.TrimSpace(rec.PromotionState)) {
		case "disabled", "unsupported":
			a.hasDisabled = true
		case "permission_hidden":
			a.hasHidden = true
		default:
			if rec.ObservationCount > 0 {
				a.hasLive = true
			} else {
				a.hasZero = true
			}
		}
	}
	snap := make(ReadinessSnapshot, len(acc))
	for kind, a := range acc {
		switch {
		case a.hasLive:
			snap[kind] = ReadinessLive
		case a.hasZero:
			snap[kind] = ReadinessZeroObservations
		case a.hasHidden:
			snap[kind] = ReadinessUnknown
		case a.hasDisabled:
			snap[kind] = ReadinessDisabled
		default:
			snap[kind] = ReadinessUnknown
		}
	}
	return snap
}

type readinessCacheEntry struct {
	snapshot ReadinessSnapshot
	expires  time.Time
}

// ReadinessCache caches per-principal collector-readiness snapshots for a
// bounded TTL, isolating principals and degrading gracefully to nil on error.
// Transient errors are never cached.
type ReadinessCache struct {
	fetch        ReadinessFetcher
	logger       *slog.Logger
	now          func() time.Time
	ttl          time.Duration
	probeTimeout time.Duration
	maxEntries   int

	mu      sync.Mutex
	entries map[string]readinessCacheEntry
}

// NewReadinessCache builds a per-principal TTL cache over fetch.
func NewReadinessCache(fetch ReadinessFetcher, logger *slog.Logger) *ReadinessCache {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReadinessCache{
		fetch:        fetch,
		logger:       logger,
		now:          time.Now,
		ttl:          DefaultReadinessTTL,
		probeTimeout: DefaultReadinessProbeTimeout,
		maxEntries:   DefaultReadinessMaxEntries,
		entries:      make(map[string]readinessCacheEntry),
	}
}

// NewCoreReadinessProvider constructs a TTL-cached ReadinessProvider backed by
// core's GET /api/v0/status/collector-readiness endpoint.
func NewCoreReadinessProvider(client CoreRawClient, logger *slog.Logger) *ReadinessCache {
	return NewReadinessCache(CoreReadinessFetcher(client), logger)
}

// Snapshot returns the cached readiness snapshot for the caller's principal
// key, or probes core with a short bounded timeout on miss. Errors degrade
// cleanly to nil without caching the failure.
func (c *ReadinessCache) Snapshot(ctx context.Context, sessionKey, authHeader string) ReadinessSnapshot {
	if c == nil || c.fetch == nil {
		return nil
	}
	key := readinessPrincipalKey(sessionKey, authHeader)
	if snap, ok := c.get(key); ok {
		return snap
	}

	probeCtx, cancel := context.WithTimeout(ctx, c.probeTimeout)
	defer cancel()
	snap, err := c.fetch(probeCtx, authHeader)
	if err != nil {
		c.logger.Warn("mcp router: collector readiness probe degraded", "error", err)
		return nil
	}
	c.set(key, snap)
	return snap
}

func readinessPrincipalKey(sessionKey, authHeader string) string {
	trimmedAuth := strings.TrimSpace(authHeader)
	authFP := "anon"
	if trimmedAuth != "" {
		sum := sha256.Sum256([]byte(trimmedAuth))
		authFP = hex.EncodeToString(sum[:])
	}
	return strings.TrimSpace(sessionKey) + "|" + authFP
}

func (c *ReadinessCache) get(key string) (ReadinessSnapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if !c.now().Before(entry.expires) {
		delete(c.entries, key)
		return nil, false
	}
	return entry.snapshot, true
}

func (c *ReadinessCache) set(key string, snap ReadinessSnapshot) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries {
		var soonestKey string
		var soonest time.Time
		for k, entry := range c.entries {
			if !now.Before(entry.expires) {
				delete(c.entries, k)
				continue
			}
			if soonestKey == "" || entry.expires.Before(soonest) {
				soonestKey, soonest = k, entry.expires
			}
		}
		if len(c.entries) >= c.maxEntries && soonestKey != "" {
			delete(c.entries, soonestKey)
		}
	}
	c.entries[key] = readinessCacheEntry{snapshot: snap, expires: now.Add(c.ttl)}
}

func (c *ReadinessCache) cacheLen() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
