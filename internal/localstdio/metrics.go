// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"maps"
	"sync"
	"sync/atomic"
	"time"
)

// ToolLatencyStats aggregates per-tool execution latency in milliseconds.
type ToolLatencyStats struct {
	Count   int64 `json:"count"`
	TotalMS int64 `json:"total_ms"`
	MaxMS   int64 `json:"max_ms"`
	LastMS  int64 `json:"last_ms"`
}

// MetricsSnapshot is a point-in-time copy of localstdio operator telemetry.
type MetricsSnapshot struct {
	CallsTotal       int64                       `json:"calls_total"`
	ErrorsTotal      int64                       `json:"errors_total"`
	BudgetCutsTotal  int64                       `json:"budget_cuts_total"`
	BudgetCutsByTool map[string]int64            `json:"budget_cuts_by_tool"`
	ToolLatencyMS    map[string]ToolLatencyStats `json:"tool_latency_ms"`
	AutoIndexRuns    int64                       `json:"auto_index_runs"`
	AutoIndexErrors  int64                       `json:"auto_index_errors"`
}

type metricsRecorder struct {
	callsTotal      atomic.Int64
	errorsTotal     atomic.Int64
	budgetCutsTotal atomic.Int64
	autoIndexRuns   atomic.Int64
	autoIndexErrors atomic.Int64

	mu               sync.Mutex
	budgetCutsByTool map[string]int64
	toolLatencyMS    map[string]ToolLatencyStats
}

func newMetricsRecorder() *metricsRecorder {
	return &metricsRecorder{
		budgetCutsByTool: map[string]int64{},
		toolLatencyMS:    map[string]ToolLatencyStats{},
	}
}

func (m *metricsRecorder) recordCall(toolName string, elapsed time.Duration, isErr, budgetCut bool) {
	ms := elapsed.Milliseconds()
	m.callsTotal.Add(1)
	if isErr {
		m.errorsTotal.Add(1)
	}
	if budgetCut {
		m.budgetCutsTotal.Add(1)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if budgetCut {
		m.budgetCutsByTool[toolName]++
	}
	stats := m.toolLatencyMS[toolName]
	stats.Count++
	stats.TotalMS += ms
	stats.LastMS = ms
	if ms > stats.MaxMS {
		stats.MaxMS = ms
	}
	m.toolLatencyMS[toolName] = stats
}

func (m *metricsRecorder) recordAutoIndex(err error) {
	m.autoIndexRuns.Add(1)
	if err != nil {
		m.autoIndexErrors.Add(1)
	}
}

func (m *metricsRecorder) snapshot() MetricsSnapshot {
	m.mu.Lock()
	byTool := maps.Clone(m.budgetCutsByTool)
	latency := maps.Clone(m.toolLatencyMS)
	m.mu.Unlock()

	return MetricsSnapshot{
		CallsTotal:       m.callsTotal.Load(),
		ErrorsTotal:      m.errorsTotal.Load(),
		BudgetCutsTotal:  m.budgetCutsTotal.Load(),
		BudgetCutsByTool: byTool,
		ToolLatencyMS:    latency,
		AutoIndexRuns:    m.autoIndexRuns.Load(),
		AutoIndexErrors:  m.autoIndexErrors.Load(),
	}
}
