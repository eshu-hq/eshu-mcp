// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

func TestReadyzProbeCacheTTLAndCoalescing(t *testing.T) {
	t.Parallel()

	var (
		mu          sync.Mutex
		coreStatus  = http.StatusOK
		probeCount  atomic.Int32
		blockFirst  atomic.Bool
		firstEnter  = make(chan struct{}, 1)
		releaseGate = make(chan struct{})
	)
	blockFirst.Store(true)

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		probeCount.Add(1)
		if blockFirst.CompareAndSwap(true, false) {
			firstEnter <- struct{}{}
			<-releaseGate
		}
		mu.Lock()
		status := coreStatus
		mu.Unlock()
		w.WriteHeader(status)
	}))
	defer coreSrv.Close()

	client, err := readcontract.NewClient(readcontract.DefaultConfig(coreSrv.URL, ""))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	var clockMu sync.Mutex
	nowTime := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return nowTime
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		nowTime = nowTime.Add(d)
		clockMu.Unlock()
	}

	mux := http.NewServeMux()
	mountTelemetryRoutesWithReadinessCache(mux, nil, client, 1, 2*time.Second, nowFn)

	// Burst 16 concurrent /readyz calls against a cold cache: only 1 probe should reach core.
	const burst = 16
	codes := make([]int, burst)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		codes[0] = rec.Code
	}()
	<-firstEnter
	for i := 1; i < burst; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
			codes[idx] = rec.Code
		}(i)
	}
	// Give waiters a moment to queue on the in-flight probe before releasing it.
	time.Sleep(10 * time.Millisecond)
	close(releaseGate)
	wg.Wait()

	for i, code := range codes {
		if code != http.StatusOK {
			t.Errorf("burst[%d] status = %d, want 200", i, code)
		}
	}
	if got := probeCount.Load(); got != 1 {
		t.Fatalf("burst core probe count = %d, want 1", got)
	}

	// Within the 2s TTL, repeated calls hit the cache even if core flips status.
	mu.Lock()
	coreStatus = http.StatusServiceUnavailable
	mu.Unlock()
	advance(1500 * time.Millisecond)
	recCached := httptest.NewRecorder()
	mux.ServeHTTP(recCached, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recCached.Code != http.StatusOK {
		t.Fatalf("cached GET /readyz = %d, want 200", recCached.Code)
	}
	if got := probeCount.Load(); got != 1 {
		t.Fatalf("cached probe count = %d, want 1", got)
	}

	// After TTL expires, /readyz re-probes core and caches the 503 for 2s too.
	advance(600 * time.Millisecond)
	recUnready := httptest.NewRecorder()
	mux.ServeHTTP(recUnready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recUnready.Code != http.StatusServiceUnavailable {
		t.Fatalf("expired GET /readyz = %d, want 503", recUnready.Code)
	}
	if got := probeCount.Load(); got != 2 {
		t.Fatalf("re-probed count = %d, want 2", got)
	}

	mu.Lock()
	coreStatus = http.StatusOK
	mu.Unlock()
	recCachedUnready := httptest.NewRecorder()
	mux.ServeHTTP(recCachedUnready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recCachedUnready.Code != http.StatusServiceUnavailable {
		t.Fatalf("cached unhealthy GET /readyz = %d, want 503", recCachedUnready.Code)
	}
	if got := probeCount.Load(); got != 2 {
		t.Fatalf("cached unhealthy probe count = %d, want 2", got)
	}

	// Advance past TTL again: recovery is observed.
	advance(2 * time.Second)
	recRecovered := httptest.NewRecorder()
	mux.ServeHTTP(recRecovered, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recRecovered.Code != http.StatusOK {
		t.Fatalf("recovered GET /readyz = %d, want 200", recRecovered.Code)
	}
	if got := probeCount.Load(); got != 3 {
		t.Fatalf("recovered probe count = %d, want 3", got)
	}
}

func TestReadyzProbeCacheBypassAndEdgeCases(t *testing.T) {
	t.Parallel()

	// 1. ttl <= 0 bypasses caching so every check hits probeFn.
	var calls atomic.Int32
	bypass := newReadinessProbeCache(0, nil, func(context.Context) error {
		calls.Add(1)
		return nil
	})
	for i := range 2 {
		if !bypass.check(context.Background()) {
			t.Fatalf("bypass.check() call %d = false, want true", i+1)
		}
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("bypass probe calls = %d, want 2", got)
	}

	// 2. Nil cache / nil probeFn / already-canceled context return false.
	var nilCache *readinessProbeCache
	if nilCache.check(context.Background()) {
		t.Error("nilCache.check() = true, want false")
	}
	if newReadinessProbeCache(time.Second, nil, nil).check(context.Background()) {
		t.Error("nil probeFn check() = true, want false")
	}
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if bypass.check(canceledCtx) {
		t.Error("canceled check() = true, want false")
	}

	// 3. Caller waiting on an in-flight probe exits immediately when its context cancels.
	started := make(chan struct{})
	release := make(chan struct{})
	cache := newReadinessProbeCache(time.Second, time.Now, func(context.Context) error {
		close(started)
		<-release
		return errors.New("still failing")
	})
	leaderDone := make(chan bool, 1)
	go func() {
		leaderDone <- cache.check(context.Background())
	}()
	<-started

	waiterCtx, waiterCancel := context.WithCancel(context.Background())
	waiterDone := make(chan bool, 1)
	go func() {
		waiterDone <- cache.check(waiterCtx)
	}()
	time.Sleep(5 * time.Millisecond)
	waiterCancel()
	if got := <-waiterDone; got {
		t.Error("canceled waiter returned true, want false")
	}
	close(release)
	if got := <-leaderDone; got {
		t.Error("failing leader returned true, want false")
	}
}

func TestWireServerIsolatedRuntimeCleanup(t *testing.T) {
	t.Parallel()

	getenv := e2eEnvGetter(map[string]string{
		"ESHU_API_KEY": "deploy-key",
	})
	_, server, extra, cleanup, err := wireServer([]string{"--core-base-url", "https://core:8443"}, getenv, nil)
	if err != nil {
		t.Fatalf("wireServer() error = %v", err)
	}
	if cleanup == nil {
		t.Fatal("wireServer() cleanup = nil, want non-nil shutdown hook")
	}

	rec := httptest.NewRecorder()
	server.Handler(extra).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics = %d, want 200", rec.Code)
	}

	// Cleanup must be safe and idempotent.
	cleanup()
	cleanup()
}
