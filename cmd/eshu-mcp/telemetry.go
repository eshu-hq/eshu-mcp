// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	eshuregistry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	sdkotel "github.com/eshu-hq/eshu-sdk/otel"
)

const (
	readinessProbeTimeout = 3 * time.Second
	readinessCacheTTL     = 2 * time.Second
	otelShutdownTimeout   = 5 * time.Second
)

type readinessFlight struct {
	done chan struct{}
	ok   bool
}

// readinessProbeCache caches core readiness probe outcomes for a short TTL
// and coalesces concurrent in-flight probes so unauthenticated /readyz bursts
// cannot amplify live HTTP requests into core. A non-positive ttl bypasses
// caching and invokes probeFn directly on every check.
type readinessProbeCache struct {
	ttl     time.Duration
	now     func() time.Time
	probeFn func(context.Context) error

	mu        sync.Mutex
	hasResult bool
	ok        bool
	expiresAt time.Time
	inFlight  *readinessFlight
}

func newReadinessProbeCache(ttl time.Duration, now func() time.Time, probeFn func(context.Context) error) *readinessProbeCache {
	if now == nil {
		now = time.Now
	}
	return &readinessProbeCache{
		ttl:     ttl,
		now:     now,
		probeFn: probeFn,
	}
}

func (c *readinessProbeCache) check(ctx context.Context) bool {
	if c == nil || c.probeFn == nil {
		return false
	}
	if ctx.Err() != nil {
		return false
	}
	if c.ttl <= 0 {
		probeCtx, cancel := context.WithTimeout(ctx, readinessProbeTimeout)
		defer cancel()
		return c.probeFn(probeCtx) == nil
	}

	c.mu.Lock()
	if c.hasResult && c.now().Before(c.expiresAt) {
		ok := c.ok
		c.mu.Unlock()
		return ok
	}
	if flight := c.inFlight; flight != nil {
		c.mu.Unlock()
		select {
		case <-flight.done:
			return flight.ok
		case <-ctx.Done():
			return false
		}
	}
	flight := &readinessFlight{done: make(chan struct{})}
	c.inFlight = flight
	c.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readinessProbeTimeout)
	defer cancel()

	ok := false
	defer func() {
		c.mu.Lock()
		flight.ok = ok
		c.hasResult = true
		c.ok = ok
		c.expiresAt = c.now().Add(c.ttl)
		c.inFlight = nil
		close(flight.done)
		c.mu.Unlock()
	}()

	ok = c.probeFn(probeCtx) == nil
	return ok
}

// mountTelemetryRoutes exposes GET /metrics (from the private Prometheus
// registry bootstrapped by eshu-sdk/otel) and GET /readyz (checking local
// registry load and live core readiness with a short TTL cache without
// leaking secrets).
func mountTelemetryRoutes(extra *http.ServeMux, rt *sdkotel.ServiceRuntime, client *readcontract.Client, advertised int) {
	mountTelemetryRoutesWithReadinessCache(extra, rt, client, advertised, readinessCacheTTL, time.Now)
}

func mountTelemetryRoutesWithReadinessCache(
	extra *http.ServeMux,
	rt *sdkotel.ServiceRuntime,
	client *readcontract.Client,
	advertised int,
	cacheTTL time.Duration,
	now func() time.Time,
) {
	if extra == nil {
		return
	}
	if rt != nil && rt.MetricsHandler() != nil {
		extra.Handle("GET /metrics", rt.MetricsHandler())
	}
	var probeFn func(context.Context) error
	if client != nil {
		probeFn = client.ProbeReadiness
	}
	probeCache := newReadinessProbeCache(cacheTTL, now, probeFn)
	extra.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		registryOK := eshuregistry.LoadError() == nil && advertised > 0
		registryStatus := "ok"
		if !registryOK {
			registryStatus = "error"
		}

		coreOK := probeCache.check(r.Context())
		coreStatus := "unavailable"
		if coreOK {
			coreStatus = "ok"
		}

		statusCode := http.StatusOK
		overall := "ready"
		if !registryOK || !coreOK {
			statusCode = http.StatusServiceUnavailable
			overall = "not_ready"
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		if err := json.NewEncoder(w).Encode(map[string]any{
			"status": overall,
			"checks": map[string]string{
				"registry": registryStatus,
				"core":     coreStatus,
			},
		}); err != nil {
			return
		}
	})
}

func newIsolatedTelemetryRuntime(logWriter io.Writer) (*sdkotel.ServiceRuntime, error) {
	if logWriter == nil {
		logWriter = io.Discard
	}
	return telemetry.BootstrapHTTP(context.Background(), version, logWriter, func(cfg *sdkotel.ServiceConfig) {
		cfg.DisableGlobalProviders = true
		cfg.DisableRuntimeCollectors = true
		cfg.OTLPEndpoint = ""
	})
}

func shutdownTelemetry(ctx context.Context, rt *sdkotel.ServiceRuntime, logger *slog.Logger) {
	if rt == nil {
		return
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), otelShutdownTimeout)
	defer cancel()
	if err := rt.Shutdown(shutdownCtx); err != nil && logger != nil {
		logger.Error("eshu-mcp telemetry shutdown failed", "error", err)
	}
}
