// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/telemetry"
	sdkotel "github.com/eshu-hq/eshu-sdk/otel"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// TestIssue191CursorRetryMetricsAndWarnLogs proves intermediate cursor retries
// do not inflate eshu_dp_mcp_response_over_budget_total or emit spurious WARN
// logs; recovered retries count 0 and failed-closed retries at limit=1 count 1.
func TestIssue191CursorRetryMetricsAndWarnLogs(t *testing.T) {
	t.Parallel()

	overBudgetCount := func(t *testing.T, handler http.Handler, tool string) float64 {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /metrics = %d", rec.Code)
		}
		var total float64
		for _, line := range strings.Split(rec.Body.String(), "\n") {
			if !strings.HasPrefix(line, telemetry.MetricResponseOverBudgetTotal+"{") || !strings.Contains(line, `tool="`+tool+`"`) {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				val, err := strconv.ParseFloat(fields[len(fields)-1], 64)
				if err != nil {
					t.Fatalf("parse metric %q: %v", line, err)
				}
				total += val
			}
		}
		return total
	}

	for _, tc := range []struct {
		name      string
		rowBytes  int
		wantErr   bool
		wantCount float64
		wantWarns int
	}{
		{name: "recovered_retry_counts_zero", rowBytes: 35 * 1024, wantErr: false, wantCount: 0, wantWarns: 0},
		{name: "failed_closed_limit_1_counts_one", rowBytes: 80 * 1024, wantErr: true, wantCount: 1, wantWarns: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rt, err := telemetry.BootstrapHTTP(context.Background(), "0.1.0-test", &bytes.Buffer{}, func(cfg *sdkotel.ServiceConfig) {
				cfg.DisableGlobalProviders = true
				cfg.DisableRuntimeCollectors = true
			})
			if err != nil {
				t.Fatalf("BootstrapHTTP: %v", err)
			}
			t.Cleanup(func() {
				if shutdownErr := rt.Shutdown(context.Background()); shutdownErr != nil {
					t.Errorf("telemetry Shutdown: %v", shutdownErr)
				}
			})
			metrics, err := telemetry.NewMetrics(rt.MeterProvider)
			if err != nil {
				t.Fatalf("NewMetrics: %v", err)
			}

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				lim := 1
				if parsed, parseErr := strconv.Atoi(r.URL.Query().Get("limit")); parseErr == nil && parsed > 0 {
					lim = parsed
				}
				rows := make([]any, 0, lim)
				for i := range lim {
					rows = append(rows, map[string]any{"document_id": fmt.Sprintf("d-%d", i), "body": strings.Repeat("b", tc.rowBytes)})
				}
				w.Header().Set("Content-Type", "application/json")
				if encErr := json.NewEncoder(w).Encode(&ResponseEnvelope{
					Data:  map[string]any{"results": rows, "count": lim, "truncated": true, "next_cursor": "c1"},
					Truth: freshTruth(),
				}); encErr != nil {
					// Client may stop reading once the 256 KiB raw read cap trips.
					return
				}
			}))
			t.Cleanup(srv.Close)

			var logBuf bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))
			opts := DefaultOptions()
			opts.Metrics = metrics
			ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
			res, err := Dispatch(ctx, testClient(t, srv.URL), "search_documentation", map[string]any{"q": "runbook", "limit": float64(5)}, "", logger, opts)
			if err != nil || res == nil || res.IsError != tc.wantErr {
				t.Fatalf("Dispatch = (%+v, %v), want IsError=%v", res, err, tc.wantErr)
			}
			if got := overBudgetCount(t, rt.MetricsHandler(), "search_documentation"); got != tc.wantCount {
				t.Errorf("eshu_dp_mcp_response_over_budget_total = %v, want %v", got, tc.wantCount)
			}
			if warns := strings.Count(logBuf.String(), "mcp tool response over budget"); warns != tc.wantWarns {
				t.Errorf("over-budget WARN count = %d, want %d; logs=%s", warns, tc.wantWarns, logBuf.String())
			}
			if !tc.wantErr && !strings.Contains(logBuf.String(), "path=") {
				t.Errorf("retry info log missing path attr: %s", logBuf.String())
			}
		})
	}
}
