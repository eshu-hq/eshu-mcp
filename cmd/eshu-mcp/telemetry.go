// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	eshuregistry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	sdkotel "github.com/eshu-hq/eshu-sdk/otel"
)

const (
	readinessProbeTimeout = 3 * time.Second
	otelShutdownTimeout   = 5 * time.Second
)

// mountTelemetryRoutes exposes GET /metrics (from the private Prometheus
// registry bootstrapped by eshu-sdk/otel) and GET /readyz (checking local
// registry load and live core readiness without leaking secrets).
func mountTelemetryRoutes(extra *http.ServeMux, rt *sdkotel.ServiceRuntime, client *readcontract.Client, advertised int) {
	if extra == nil {
		return
	}
	if rt != nil && rt.MetricsHandler() != nil {
		extra.Handle("GET /metrics", rt.MetricsHandler())
	}
	extra.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		registryOK := eshuregistry.LoadError() == nil && advertised > 0
		registryStatus := "ok"
		if !registryOK {
			registryStatus = "error"
		}

		coreOK := false
		coreStatus := "unavailable"
		if client != nil {
			probeCtx, cancel := context.WithTimeout(r.Context(), readinessProbeTimeout)
			defer cancel()
			if err := client.ProbeReadiness(probeCtx); err == nil {
				coreOK = true
				coreStatus = "ok"
			}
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
