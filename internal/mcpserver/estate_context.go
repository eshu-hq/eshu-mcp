// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

const (
	indexStatusPath        = "/api/v0/index-status"
	collectorReadinessPath = "/api/v0/status/collector-readiness"
)

// CoreEstateContextProvider queries core's read-only status endpoints using
// the caller's forwarded credential to populate eshu://estate/context.
type CoreEstateContextProvider struct {
	client CoreRawClient
	logger *slog.Logger
}

// NewCoreEstateContextProvider constructs a live EstateContextProvider backed
// by core's read-contract HTTP client.
func NewCoreEstateContextProvider(client CoreRawClient) *CoreEstateContextProvider {
	return &CoreEstateContextProvider{client: client}
}

// WithLogger returns a copy of p configured to emit structured partial
// degradation warnings to logger. Passing nil falls back to slog.Default().
func (p *CoreEstateContextProvider) WithLogger(logger *slog.Logger) *CoreEstateContextProvider {
	if p == nil {
		return nil
	}
	return &CoreEstateContextProvider{
		client: p.client,
		logger: logger,
	}
}

func (p *CoreEstateContextProvider) log() *slog.Logger {
	if p != nil && p.logger != nil {
		return p.logger
	}
	return slog.Default()
}

// EstateContext concurrently fetches repository count from GET /api/v0/index-status
// and collector family readiness from GET /api/v0/status/collector-readiness so a
// slow or hung endpoint never starves the other.
func (p *CoreEstateContextProvider) EstateContext(ctx context.Context, authHeader string) (EstateContextSnapshot, error) {
	if p == nil || p.client == nil {
		return EstateContextSnapshot{}, errors.New("core estate context client is nil")
	}

	var (
		repoCount *int
		idxErr    error
		observed  []string
		disabled  []string
		readyErr  error
		wg        sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		repoCount, idxErr = p.fetchIndexedRepoCount(ctx, authHeader)
	}()
	go func() {
		defer wg.Done()
		observed, disabled, readyErr = p.fetchCollectorReadiness(ctx, authHeader)
	}()
	wg.Wait()

	if idxErr != nil && readyErr != nil {
		return EstateContextSnapshot{}, fmt.Errorf("estate context upstream failed: %w", errors.Join(idxErr, readyErr))
	}

	snap := EstateContextSnapshot{
		IndexedRepositories: repoCount,
		ObservedCollectors:  observed,
		DisabledCollectors:  disabled,
	}
	switch {
	case idxErr != nil:
		p.log().Warn("mcp estate context partial degradation",
			"endpoint", indexStatusPath,
			"error", idxErr,
		)
		snap.Degraded = true
		snap.CapabilityReadiness = "partial"
		snap.Note = "partial upstream status; /api/v0/index-status did not respond"
	case readyErr != nil:
		p.log().Warn("mcp estate context partial degradation",
			"endpoint", collectorReadinessPath,
			"error", readyErr,
		)
		snap.Degraded = true
		snap.CapabilityReadiness = "partial"
		snap.Note = "partial upstream status; /api/v0/status/collector-readiness did not respond"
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
		Path:   indexStatusPath,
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
		Path:   collectorReadinessPath,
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
