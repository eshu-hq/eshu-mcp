// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

const (
	// EstateContextResourceURI identifies the bounded live estate status summary.
	EstateContextResourceURI = "eshu://estate/context"
	// PaginationContractResourceURI identifies the deterministic pagination reference.
	PaginationContractResourceURI = "eshu://contracts/pagination"

	// maxResourceBytes enforces the strict < 2 KiB cap on MCP resource payloads.
	maxResourceBytes = 2048

	// estateContextTTL bounds how long a per-principal estate snapshot is cached.
	estateContextTTL = 60 * time.Second
	// estateCacheMaxEntries bounds memory under high-cardinality callers.
	estateCacheMaxEntries = 512
	// estateUpstreamTimeout bounds upstream status reads for eshu://estate/context.
	estateUpstreamTimeout = 5 * time.Second
)

const paginationContractMarkdown = `# Eshu Pagination Contract

Every paginated Eshu tool response includes a ` + "`pagination`" + ` block under ` + "`data`" + `:

- ` + "`mode`" + `: ` + "`\"offset\"`" + ` or ` + "`\"cursor\"`" + ` (opaque keyset).
- ` + "`returned`" + `: item count in the current page.
- ` + "`limit`" + `: effective page size bound applied by the server.
- ` + "`total_count`" + `: matching item count across pages (null when unavailable).
- ` + "`total_count_accuracy`" + `: ` + "`\"exact\"`" + `, ` + "`\"estimated\"`" + `, or ` + "`\"lower_bound\"`" + `.
- ` + "`total_pages`" + `: total pages at the current ` + "`limit`" + ` (null when unknown).
- ` + "`current_page`" + `: 1-based page index for offset mode.
- ` + "`has_more`" + `: ` + "`true`" + ` when another page exists.
- ` + "`next_args`" + `: ready-to-forward argument object for the next page (omitted when ` + "`has_more`" + ` is ` + "`false`" + `).
- ` + "`suggested_rollup_tool`" + `: recommended ` + "`count_*`" + ` or inventory rollup tool for large sets.

## Forwarding & Rollup Rules

1. **Forward ` + "`next_args`" + ` verbatim**: pass ` + "`pagination.next_args`" + ` directly as the next call's arguments. Never hand-craft offsets or decode cursors, and preserve all original filters.
2. **Switch to rollups when ` + "`total_pages > 10`" + `**: stop exhaustive paging and call ` + "`suggested_rollup_tool`" + ` (or a ` + "`count_*`" + `, ` + "`get_*_inventory`" + `, or ` + "`get_*_summary`" + ` tool) or narrow filters (` + "`repo_id`" + `, ` + "`account_id`" + `, ` + "`environment`" + `, ` + "`severity`" + `).
3. **Check truth metadata**: read payloads under ` + "`data`" + ` and inspect ` + "`truth.level`" + `, ` + "`truth.truncated`" + `, ` + "`truth.omissions`" + `, and ` + "`truth.missing_evidence`" + ` before claiming completeness.
`

type mcpResource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

type mcpResourcesListResult struct {
	Resources []mcpResource `json:"resources"`
}

type mcpResourceReadParams struct {
	URI string `json:"uri"`
}

type mcpResourceContents struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text"`
}

type mcpResourceReadResult struct {
	Contents []mcpResourceContents `json:"contents"`
}

// EstateContextSnapshot is the bounded, strictly read-only summary returned by
// an EstateContextProvider for eshu://estate/context. It carries zero secrets,
// credentials, raw tokens, or per-instance identifiers.
type EstateContextSnapshot struct {
	IndexedRepositories *int     `json:"indexed_repositories,omitempty"`
	ObservedCollectors  []string `json:"observed_collectors"`
	DisabledCollectors  []string `json:"disabled_collectors"`
	CapabilityReadiness string   `json:"capability_readiness"`
	Degraded            bool     `json:"degraded,omitempty"`
	Truncated           bool     `json:"truncated,omitempty"`
	Note                string   `json:"note,omitempty"`
}

// EstateContextProvider fetches a lightweight live estate summary from core on
// behalf of the calling principal. authHeader is the caller's Authorization
// header verbatim and must never be logged or included in the returned snapshot.
type EstateContextProvider interface {
	EstateContext(ctx context.Context, authHeader string) (EstateContextSnapshot, error)
}

// CoreRawClient executes one read-contract HTTP request against core, matching
// *readcontract.Client.DoRaw.
type CoreRawClient interface {
	DoRaw(ctx context.Context, route readcontract.RawRequest, authHeader string) (int, []byte, error)
}

// WithEstateContextProvider configures the live upstream provider for
// eshu://estate/context. When nil (default), reads return a bounded
// unconfigured snapshot without failing.
func WithEstateContextProvider(provider EstateContextProvider) ServerOption {
	return func(s *Server) {
		s.estateProvider = provider
	}
}

type estateCacheEntry struct {
	payload string
	expires time.Time
}

type estateContextCache struct {
	mu         sync.Mutex
	entries    map[string]estateCacheEntry
	now        func() time.Time
	ttl        time.Duration
	maxEntries int
}

func newEstateContextCache() *estateContextCache {
	return &estateContextCache{
		entries:    make(map[string]estateCacheEntry),
		now:        time.Now,
		ttl:        estateContextTTL,
		maxEntries: estateCacheMaxEntries,
	}
}

// estateCacheKey isolates cached estate summaries by both the verified edge
// principal and a canonical SHA-256 fingerprint of the caller's Authorization
// header, so cross-tenant bearer tokens never share cached entries even when
// transport auth is disabled.
func estateCacheKey(ctx context.Context, authHeader string) string {
	principal := principalKey(ctx)
	authFP := "anon"
	if strings.TrimSpace(authHeader) != "" {
		authFP = forwardedPrincipal(authHeader)
	}
	return principal + "|" + authFP
}

func (c *estateContextCache) get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return "", false
	}
	if !c.now().Before(entry.expires) {
		delete(c.entries, key)
		return "", false
	}
	return entry.payload, true
}

func (c *estateContextCache) set(key, payload string) {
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
	c.entries[key] = estateCacheEntry{payload: payload, expires: now.Add(c.ttl)}
}

func (s *Server) listResources() mcpResourcesListResult {
	return mcpResourcesListResult{
		Resources: []mcpResource{
			{
				URI:         EstateContextResourceURI,
				Name:        "Estate Context",
				Description: "Bounded live summary of indexed repositories, active collector families, and capability readiness.",
				MimeType:    "application/json",
			},
			{
				URI:         PaginationContractResourceURI,
				Name:        "Pagination Contract",
				Description: "Canonical pagination schema fields, next_args forwarding rules, and rollup thresholds.",
				MimeType:    "text/markdown",
			},
		},
	}
}

func (s *Server) handleReadResource(ctx context.Context, id any, rawParams json.RawMessage, authHeader string) *jsonrpcResponse {
	var params mcpResourceReadParams
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return s.errorResponse(id, -32602, "invalid params")
	}
	uri := strings.TrimSpace(params.URI)
	if uri == "" {
		return s.errorResponse(id, -32602, "invalid params: uri is required")
	}

	switch uri {
	case PaginationContractResourceURI:
		return &jsonrpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result: mcpResourceReadResult{
				Contents: []mcpResourceContents{{
					URI:      PaginationContractResourceURI,
					MimeType: "text/markdown",
					Text:     paginationContractMarkdown,
				}},
			},
		}
	case EstateContextResourceURI:
		text := s.readEstateContext(ctx, authHeader)
		return &jsonrpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Result: mcpResourceReadResult{
				Contents: []mcpResourceContents{{
					URI:      EstateContextResourceURI,
					MimeType: "application/json",
					Text:     text,
				}},
			},
		}
	default:
		return s.errorResponse(id, -32602, fmt.Sprintf("resource not found: %s", truncateForLog(uri)))
	}
}

func (s *Server) readEstateContext(ctx context.Context, authHeader string) string {
	if s.estateProvider == nil {
		return marshalBoundedEstateContext(EstateContextSnapshot{
			ObservedCollectors:  []string{},
			DisabledCollectors:  []string{},
			CapabilityReadiness: "unconfigured",
			Note:                "upstream estate context provider not configured",
		})
	}

	key := estateCacheKey(ctx, authHeader)
	if cached, ok := s.estateCache.get(key); ok {
		return cached
	}

	readCtx, cancel := context.WithTimeout(ctx, estateUpstreamTimeout)
	defer cancel()
	snap, err := s.estateProvider.EstateContext(readCtx, authHeader)
	if err != nil {
		s.logger.Warn("mcp estate context read degraded", "error", err)
		return marshalBoundedEstateContext(EstateContextSnapshot{
			ObservedCollectors:  []string{},
			DisabledCollectors:  []string{},
			CapabilityReadiness: "unavailable",
			Degraded:            true,
			Note:                "upstream estate status unavailable; tools remain callable",
		})
	}

	encoded := marshalBoundedEstateContext(snap)
	if !snap.Degraded {
		s.estateCache.set(key, encoded)
	}
	return encoded
}

// marshalBoundedEstateContext serializes snap as valid JSON strictly under
// maxResourceBytes (< 2 KiB). If collector family lists would exceed the cap,
// it trims them deterministically and sets Truncated=true.
func marshalBoundedEstateContext(snap EstateContextSnapshot) string {
	snap.ObservedCollectors = normalizeFamilies(snap.ObservedCollectors)
	snap.DisabledCollectors = normalizeFamilies(snap.DisabledCollectors)
	if strings.TrimSpace(snap.CapabilityReadiness) == "" {
		snap.CapabilityReadiness = "unknown"
	}

	raw, err := json.Marshal(snap)
	if err == nil && len(raw) < maxResourceBytes {
		return string(raw)
	}

	snap.Truncated = true
	for len(snap.DisabledCollectors) > 0 || len(snap.ObservedCollectors) > 0 {
		if len(snap.DisabledCollectors) >= len(snap.ObservedCollectors) && len(snap.DisabledCollectors) > 0 {
			snap.DisabledCollectors = snap.DisabledCollectors[:len(snap.DisabledCollectors)-1]
		} else {
			snap.ObservedCollectors = snap.ObservedCollectors[:len(snap.ObservedCollectors)-1]
		}
		if trimmed, merr := json.Marshal(snap); merr == nil && len(trimmed) < maxResourceBytes {
			return string(trimmed)
		}
	}
	return `{"observed_collectors":[],"disabled_collectors":[],"capability_readiness":"degraded","degraded":true,"truncated":true}`
}

func normalizeFamilies(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// CoreEstateContextProvider queries core's read-only status endpoints using
// the caller's forwarded credential to populate eshu://estate/context.
type CoreEstateContextProvider struct {
	client CoreRawClient
}

// NewCoreEstateContextProvider constructs a live EstateContextProvider backed
// by core's read-contract HTTP client.
func NewCoreEstateContextProvider(client CoreRawClient) *CoreEstateContextProvider {
	return &CoreEstateContextProvider{client: client}
}

// EstateContext fetches repository count from GET /api/v0/index-status and
// collector family readiness from GET /api/v0/status/collector-readiness.
func (p *CoreEstateContextProvider) EstateContext(ctx context.Context, authHeader string) (EstateContextSnapshot, error) {
	if p == nil || p.client == nil {
		return EstateContextSnapshot{}, errors.New("core estate context client is nil")
	}

	repoCount, idxErr := p.fetchIndexedRepoCount(ctx, authHeader)
	observed, disabled, readyErr := p.fetchCollectorReadiness(ctx, authHeader)

	if idxErr != nil && readyErr != nil {
		return EstateContextSnapshot{}, fmt.Errorf("estate context upstream failed: index-status: %w; collector-readiness: %v", idxErr, readyErr)
	}

	snap := EstateContextSnapshot{
		IndexedRepositories: repoCount,
		ObservedCollectors:  observed,
		DisabledCollectors:  disabled,
	}
	switch {
	case idxErr != nil || readyErr != nil:
		snap.Degraded = true
		snap.CapabilityReadiness = "partial"
		snap.Note = "partial upstream status; one status endpoint did not respond"
	case len(observed) > 0:
		snap.CapabilityReadiness = "ready"
	default:
		snap.CapabilityReadiness = "partial"
	}
	return snap, nil
}

func (p *CoreEstateContextProvider) fetchIndexedRepoCount(ctx context.Context, authHeader string) (*int, error) {
	status, raw, err := p.client.DoRaw(ctx, readcontract.RawRequest{
		Method: http.MethodGet,
		Path:   "/api/v0/index-status",
	}, authHeader)
	if err != nil {
		return nil, fmt.Errorf("index-status request: %w", err)
	}
	if status < 200 || status > 299 {
		return nil, fmt.Errorf("index-status HTTP %d", status)
	}
	body, err := unwrapEnvelopeData(raw)
	if err != nil {
		return nil, fmt.Errorf("index-status decode: %w", err)
	}
	var payload struct {
		RepositoryCount *int `json:"repository_count"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("index-status payload: %w", err)
	}
	return payload.RepositoryCount, nil
}

func (p *CoreEstateContextProvider) fetchCollectorReadiness(ctx context.Context, authHeader string) ([]string, []string, error) {
	status, raw, err := p.client.DoRaw(ctx, readcontract.RawRequest{
		Method: http.MethodGet,
		Path:   "/api/v0/status/collector-readiness",
	}, authHeader)
	if err != nil {
		return nil, nil, fmt.Errorf("collector-readiness request: %w", err)
	}
	if status < 200 || status > 299 {
		return nil, nil, fmt.Errorf("collector-readiness HTTP %d", status)
	}
	body, err := unwrapEnvelopeData(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("collector-readiness decode: %w", err)
	}
	var payload struct {
		Readiness []struct {
			CollectorKind    string `json:"collector_kind"`
			PromotionState   string `json:"promotion_state"`
			ObservationCount int    `json:"observation_count"`
		} `json:"readiness"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, nil, fmt.Errorf("collector-readiness payload: %w", err)
	}

	observedSet := map[string]struct{}{}
	disabledSet := map[string]struct{}{}
	for _, entry := range payload.Readiness {
		kind := strings.TrimSpace(entry.CollectorKind)
		if kind == "" {
			continue
		}
		if isObservedCollectorState(entry.PromotionState, entry.ObservationCount) {
			observedSet[kind] = struct{}{}
		} else {
			disabledSet[kind] = struct{}{}
		}
	}
	observed := make([]string, 0, len(observedSet))
	for kind := range observedSet {
		observed = append(observed, kind)
		delete(disabledSet, kind)
	}
	disabled := make([]string, 0, len(disabledSet))
	for kind := range disabledSet {
		disabled = append(disabled, kind)
	}
	slices.Sort(observed)
	slices.Sort(disabled)
	return observed, disabled, nil
}

func isObservedCollectorState(state string, observationCount int) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "implemented", "partial", "stale", "failed":
		return true
	case "disabled", "unsupported", "gated", "permission_hidden":
		return false
	default:
		return observationCount > 0
	}
}

// unwrapEnvelopeData extracts the "data" field when core answers in the
// canonical {data, truth, error} envelope, or returns raw unchanged for plain
// JSON responses.
func unwrapEnvelopeData(raw []byte) ([]byte, error) {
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
