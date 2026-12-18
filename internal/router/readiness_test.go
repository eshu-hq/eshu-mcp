// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package router

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/readcontract"
)

func quietRouterLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestAggregateCollectorReadiness(t *testing.T) {
	t.Parallel()

	snap := aggregateCollectorReadiness([]readinessRecord{
		{CollectorKind: "git", PromotionState: "implemented", ObservationCount: 42},
		{CollectorKind: "aws", PromotionState: "disabled", ObservationCount: 999},
		{CollectorKind: "aws", PromotionState: "partial", ObservationCount: 5},
		{CollectorKind: "gcp", PromotionState: "implemented", ObservationCount: 0},
		{CollectorKind: "gcp", PromotionState: "disabled", ObservationCount: 12},
		{CollectorKind: "azure", PromotionState: "disabled", ObservationCount: 10},
		{CollectorKind: "azure", PromotionState: "unsupported", ObservationCount: 0},
		{CollectorKind: "kubernetes_live", PromotionState: "permission_hidden", ObservationCount: 0},
		{CollectorKind: "kubernetes_live", PromotionState: "disabled", ObservationCount: 0},
		{CollectorKind: "  ", PromotionState: "implemented", ObservationCount: 1},
	})

	want := map[string]CollectorReadinessState{
		"git":             ReadinessLive,
		"aws":             ReadinessLive,
		"gcp":             ReadinessZeroObservations,
		"azure":           ReadinessDisabled,
		"kubernetes_live": ReadinessUnknown,
	}
	if len(snap) != len(want) {
		t.Fatalf("len(snap) = %d, want %d (%v)", len(snap), len(want), snap)
	}
	for kind, wantState := range want {
		if got := snap[kind]; got != wantState {
			t.Errorf("snap[%q] = %q, want %q", kind, got, wantState)
		}
	}
	if !snap.HasDisabled() {
		t.Error("snap.HasDisabled() = false, want true because azure is disabled")
	}
	if (ReadinessSnapshot{"git": ReadinessLive}).HasDisabled() {
		t.Error("HasDisabled() = true when no family is disabled")
	}
}

func TestToolCollectorKindsAndResolveReadiness(t *testing.T) {
	t.Parallel()

	registered := make(map[string]bool)
	for _, name := range registry.ToolNames() {
		registered[name] = true
	}
	for toolName, kinds := range toolCollectorKinds {
		if !registered[toolName] {
			t.Errorf("toolCollectorKinds contains unregistered tool %q", toolName)
		}
		if len(kinds) == 0 {
			t.Errorf("toolCollectorKinds[%q] is empty", toolName)
		}
	}

	kinds := ToolCollectorKinds("list_cloud_resources")
	if len(kinds) != 4 {
		t.Fatalf("ToolCollectorKinds(list_cloud_resources) = %v, want 4 cloud kinds", kinds)
	}
	kinds[0] = "mutated"
	if ToolCollectorKinds("list_cloud_resources")[0] == "mutated" {
		t.Fatal("ToolCollectorKinds returned an aliased slice")
	}
	if ToolCollectorKinds("get_index_status") != nil {
		t.Errorf("ToolCollectorKinds(get_index_status) = %v, want nil", ToolCollectorKinds("get_index_status"))
	}

	// Nil/empty snapshot and unmapped tools always resolve to unknown.
	if got := ResolveToolReadiness("find_code", nil); got != ReadinessUnknown {
		t.Errorf("nil snapshot = %q, want unknown", got)
	}
	if got := ResolveToolReadiness("get_index_status", ReadinessSnapshot{"git": ReadinessLive}); got != ReadinessUnknown {
		t.Errorf("unmapped tool = %q, want unknown", got)
	}

	// Multi-kind precedence: live > zero_observations > all disabled > unknown.
	if got := ResolveToolReadiness("list_cloud_resources", ReadinessSnapshot{
		"aws":        ReadinessLive,
		"azure":      ReadinessDisabled,
		"gcp":        ReadinessDisabled,
		"cloudflare": ReadinessDisabled,
	}); got != ReadinessLive {
		t.Errorf("multi-kind with one live = %q, want live", got)
	}
	if got := ResolveToolReadiness("list_cloud_resources", ReadinessSnapshot{
		"aws":        ReadinessZeroObservations,
		"azure":      ReadinessDisabled,
		"gcp":        ReadinessDisabled,
		"cloudflare": ReadinessDisabled,
	}); got != ReadinessZeroObservations {
		t.Errorf("multi-kind with zero_observations = %q, want zero_observations", got)
	}
	if got := ResolveToolReadiness("list_cloud_resources", ReadinessSnapshot{
		"aws":        ReadinessDisabled,
		"azure":      ReadinessDisabled,
		"gcp":        ReadinessDisabled,
		"cloudflare": ReadinessDisabled,
	}); got != ReadinessDisabled {
		t.Errorf("multi-kind all disabled = %q, want disabled", got)
	}
	if got := ResolveToolReadiness("list_cloud_resources", ReadinessSnapshot{
		"aws":   ReadinessDisabled,
		"azure": ReadinessUnknown,
	}); got != ReadinessUnknown {
		t.Errorf("multi-kind disabled+unknown = %q, want unknown", got)
	}
}

// TestFleetToolsReadinessMatchesSiblings is the #140 regression: the seven
// #12237 fleet tools added by PR #125 must resolve readiness identically to
// their already-mapped siblings instead of defaulting to "unknown".
func TestFleetToolsReadinessMatchesSiblings(t *testing.T) {
	t.Parallel()

	pagerDutyLive := ReadinessSnapshot{"pagerduty": ReadinessLive}
	for _, tool := range []string{
		"get_incident_context", "list_incidents", "list_pagerduty_services",
		"list_escalation_policies", "get_oncall_schedule",
	} {
		if got := ResolveToolReadiness(tool, pagerDutyLive); got != ReadinessLive {
			t.Errorf("ResolveToolReadiness(%q, pagerduty=live) = %q, want live", tool, got)
		}
	}

	observabilityLive := ReadinessSnapshot{"grafana": ReadinessLive}
	for _, tool := range []string{
		"list_observability_coverage_correlations", "list_observability_dashboards",
		"list_observability_rules", "list_observability_signals",
	} {
		if got := ResolveToolReadiness(tool, observabilityLive); got != ReadinessLive {
			t.Errorf("ResolveToolReadiness(%q, grafana=live) = %q, want live", tool, got)
		}
	}

	// Disabled collectors must downrank the fleet tools exactly like siblings.
	pagerDutyDisabled := ReadinessSnapshot{"pagerduty": ReadinessDisabled}
	for _, tool := range []string{"list_incidents", "get_incident_context"} {
		if got := ResolveToolReadiness(tool, pagerDutyDisabled); got != ReadinessDisabled {
			t.Errorf("ResolveToolReadiness(%q, pagerduty=disabled) = %q, want disabled", tool, got)
		}
	}
}

func TestCoreReadinessFetcherWireContract(t *testing.T) {
	t.Parallel()

	var (
		gotPath   string
		gotAccept string
		gotAuth   string
		status    atomic.Int32
		body      atomic.Value
	)
	status.Store(http.StatusOK)
	body.Store(`{"data":{"readiness":[{"collector_kind":"git","promotion_state":"implemented","observation_count":7},{"collector_kind":"kubernetes_live","promotion_state":"disabled","observation_count":0}]},"truth":null,"error":null}`)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAccept = r.Header.Get("Accept")
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(int(status.Load()))
		payload, ok := body.Load().(string)
		if !ok {
			return
		}
		if _, err := w.Write([]byte(payload)); err != nil {
			return
		}
	}))
	defer srv.Close()

	client, err := readcontract.NewClient(readcontract.DefaultConfig(srv.URL, ""))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	fetch := CoreReadinessFetcher(client)

	snap, err := fetch(context.Background(), "Bearer tok-123")
	if err != nil {
		t.Fatalf("fetch envelope: %v", err)
	}
	if gotPath != collectorReadinessPath {
		t.Errorf("path = %q, want %q", gotPath, collectorReadinessPath)
	}
	if gotAccept != readcontract.EnvelopeMIME {
		t.Errorf("Accept = %q, want %q", gotAccept, readcontract.EnvelopeMIME)
	}
	if gotAuth != "Bearer tok-123" {
		t.Errorf("Authorization = %q, want Bearer tok-123", gotAuth)
	}
	if snap["git"] != ReadinessLive || snap["kubernetes_live"] != ReadinessDisabled {
		t.Errorf("snap = %v, want git=live kubernetes_live=disabled", snap)
	}

	// Plain JSON (non-enveloped) also decodes cleanly.
	body.Store(`{"readiness":[{"collector_kind":"aws","promotion_state":"partial","observation_count":0}]}`)
	snap, err = fetch(context.Background(), "Bearer tok-123")
	if err != nil {
		t.Fatalf("fetch plain JSON: %v", err)
	}
	if snap["aws"] != ReadinessZeroObservations {
		t.Errorf("plain snap[aws] = %q, want zero_observations", snap["aws"])
	}

	// Non-200 status returns an error.
	status.Store(http.StatusServiceUnavailable)
	if _, err := fetch(context.Background(), "Bearer tok-123"); err == nil {
		t.Error("non-200 status returned nil error, want error")
	}

	// Malformed JSON returns an error.
	status.Store(http.StatusOK)
	body.Store(`{not-json`)
	if _, err := fetch(context.Background(), "Bearer tok-123"); err == nil {
		t.Error("malformed JSON returned nil error, want error")
	}

	// Nil client returns an error.
	if _, err := CoreReadinessFetcher(nil)(context.Background(), ""); err == nil {
		t.Error("nil client returned nil error, want error")
	}

	// NewCoreReadinessProvider wires CoreReadinessFetcher with a nil logger fallback.
	status.Store(http.StatusOK)
	body.Store(`{"data":{"readiness":[{"collector_kind":"git","promotion_state":"implemented","observation_count":3}]},"truth":null,"error":null}`)
	provider := NewCoreReadinessProvider(client, nil)
	if got := provider.Snapshot(context.Background(), "s-core", "Bearer tok-123"); got["git"] != ReadinessLive {
		t.Errorf("NewCoreReadinessProvider snapshot = %v, want git=live", got)
	}
}

func TestReadinessCacheHitExpiryEvictionAndFallback(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	var fetches atomic.Int32
	var shouldFail atomic.Bool

	cache := NewReadinessCache(func(_ context.Context, _ string) (ReadinessSnapshot, error) {
		fetches.Add(1)
		if shouldFail.Load() {
			return nil, errors.New("upstream 503")
		}
		return ReadinessSnapshot{"git": ReadinessLive}, nil
	}, quietRouterLogger())
	cache.now = func() time.Time { return now }
	cache.maxEntries = 2

	// Transient errors degrade to nil and are NOT cached.
	shouldFail.Store(true)
	if got := cache.Snapshot(context.Background(), "sess-a", "Bearer a"); got != nil {
		t.Fatalf("failed snapshot = %v, want nil", got)
	}
	if cache.cacheLen() != 0 {
		t.Fatalf("cacheLen after failure = %d, want 0", cache.cacheLen())
	}

	// Recovery immediately fetches and populates cache.
	shouldFail.Store(false)
	snap1 := cache.Snapshot(context.Background(), "sess-a", "Bearer a")
	if snap1["git"] != ReadinessLive {
		t.Fatalf("snap1 = %v, want git=live", snap1)
	}
	if fetches.Load() != 2 {
		t.Fatalf("fetches = %d, want 2", fetches.Load())
	}

	// Second call within 60s TTL hits cache.
	now = now.Add(30 * time.Second)
	snap2 := cache.Snapshot(context.Background(), "sess-a", "Bearer a")
	if snap2["git"] != ReadinessLive || fetches.Load() != 2 {
		t.Fatalf("cache hit failed: snap=%v fetches=%d", snap2, fetches.Load())
	}

	// After 60s TTL expiry, next call re-fetches.
	now = now.Add(31 * time.Second)
	snap3 := cache.Snapshot(context.Background(), "sess-a", "Bearer a")
	if snap3["git"] != ReadinessLive || fetches.Load() != 3 {
		t.Fatalf("post-TTL fetch failed: snap=%v fetches=%d", snap3, fetches.Load())
	}

	// Eviction keeps cache bounded at maxEntries=2 (live eviction and expired sweep).
	now = now.Add(1 * time.Second)
	_ = cache.Snapshot(context.Background(), "sess-b", "Bearer b")
	now = now.Add(1 * time.Second)
	_ = cache.Snapshot(context.Background(), "sess-c", "Bearer c")
	if cache.cacheLen() != 2 {
		t.Fatalf("cacheLen after overflow = %d, want 2", cache.cacheLen())
	}
	now = now.Add(2 * time.Minute)
	_ = cache.Snapshot(context.Background(), "sess-d", "Bearer d")
	if cache.cacheLen() != 1 {
		t.Fatalf("cacheLen after expired sweep = %d, want 1", cache.cacheLen())
	}

	// Nil receiver safely degrades to nil.
	var nilCache *ReadinessCache
	if got := nilCache.Snapshot(context.Background(), "sess-a", "Bearer a"); got != nil {
		t.Errorf("nil cache returned %v, want nil", got)
	}
}

func TestReadinessCachePrincipalIsolationAndTimeout(t *testing.T) {
	t.Parallel()

	cache := NewReadinessCache(func(_ context.Context, authHeader string) (ReadinessSnapshot, error) {
		switch authHeader {
		case "Bearer admin":
			return ReadinessSnapshot{"aws": ReadinessLive}, nil
		case "Bearer scoped":
			return ReadinessSnapshot{"aws": ReadinessUnknown}, nil
		default:
			return ReadinessSnapshot{"aws": ReadinessDisabled}, nil
		}
	}, quietRouterLogger())

	adminSnap := cache.Snapshot(context.Background(), "principal-admin", "Bearer admin")
	scopedSnap := cache.Snapshot(context.Background(), "principal-scoped", "Bearer scoped")
	if adminSnap["aws"] != ReadinessLive {
		t.Fatalf("admin snap[aws] = %q, want live", adminSnap["aws"])
	}
	if scopedSnap["aws"] != ReadinessUnknown {
		t.Fatalf("scoped snap[aws] = %q, want unknown (isolated from admin)", scopedSnap["aws"])
	}

	// Even when sessionKey is empty, distinct Authorization headers stay isolated.
	anonAdmin := cache.Snapshot(context.Background(), "", "Bearer admin")
	anonScoped := cache.Snapshot(context.Background(), "", "Bearer scoped")
	if anonAdmin["aws"] != ReadinessLive || anonScoped["aws"] != ReadinessUnknown {
		t.Fatalf("auth-only isolation broken: admin=%v scoped=%v", anonAdmin, anonScoped)
	}

	// Slow core is cut off by probeTimeout and degrades to nil without stalling.
	slowCache := NewReadinessCache(func(ctx context.Context, _ string) (ReadinessSnapshot, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}, quietRouterLogger())
	slowCache.probeTimeout = 30 * time.Millisecond
	start := time.Now()
	if got := slowCache.Snapshot(context.Background(), "sess-slow", "Bearer slow"); got != nil {
		t.Fatalf("slow probe returned %v, want nil", got)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("slow probe took %v, want bounded near 30ms", elapsed)
	}
}

type staticRanker struct {
	candidates []Candidate
}

func (r staticRanker) Rank(_ context.Context, q Query, _ []registry.ToolDefinition, allowed func(string) bool) ([]Candidate, error) {
	out := make([]Candidate, 0, len(r.candidates))
	for _, c := range r.candidates {
		if allowed(c.Name) {
			out = append(out, c)
		}
		if len(out) >= q.Limit {
			break
		}
	}
	return out, nil
}

func TestFindToolReadinessBadgesAndSoftDownrank(t *testing.T) {
	t.Parallel()

	all := registry.Definitions()
	ranker := staticRanker{
		candidates: []Candidate{
			{Name: "list_kubernetes_resources", Why: "k8s match", Cost: "low", Score: 10.0},
			{Name: "list_cloud_resources", Why: "cloud match", Cost: "low", Score: 7.0},
			{Name: "get_kubernetes_topology", Why: "k8s topo", Cost: "moderate", Score: 6.0},
		},
	}

	// With nil provider: every candidate is annotated "unknown" and order/scores stay untouched.
	noProvEngine := NewEngine(Config{Registry: all, Ranker: ranker, Logger: quietRouterLogger()})
	resNil := noProvEngine.Find(context.Background(), Request{Visible: all}, map[string]any{"intent": "cluster resources"})
	candsNil := decodeFindCandidates(t, resNil)
	if len(candsNil) != 3 {
		t.Fatalf("nil provider candidates = %d, want 3", len(candsNil))
	}
	if candsNil[0].Name != "list_kubernetes_resources" || candsNil[0].CollectorReadiness != ReadinessUnknown {
		t.Fatalf("nil provider cands[0] = %+v, want list_kubernetes_resources/unknown", candsNil[0])
	}

	// With kubernetes_live=disabled and aws=live: list_cloud_resources (7.0) beats
	// downranked list_kubernetes_resources (10.0 * 0.5 = 5.0), while disabled tools
	// remain visible (never hidden) with collector_readiness="disabled".
	prov := NewReadinessCache(func(_ context.Context, _ string) (ReadinessSnapshot, error) {
		return ReadinessSnapshot{
			"kubernetes_live": ReadinessDisabled,
			"aws":             ReadinessLive,
			"git":             ReadinessZeroObservations,
		}, nil
	}, quietRouterLogger())
	engine := NewEngine(Config{Registry: all, Ranker: ranker, Readiness: prov, Logger: quietRouterLogger()})

	res := engine.Find(context.Background(), Request{Visible: all, Session: "s1", AuthHeader: "Bearer k"}, map[string]any{"intent": "cluster resources"})
	cands := decodeFindCandidates(t, res)
	if len(cands) != 3 {
		t.Fatalf("candidates = %d, want all 3 visible (disabled never hidden)", len(cands))
	}
	if cands[0].Name != "list_cloud_resources" || cands[0].CollectorReadiness != ReadinessLive {
		t.Errorf("cands[0] = %+v, want list_cloud_resources/live promoted above disabled", cands[0])
	}
	if cands[1].Name != "list_kubernetes_resources" || cands[1].CollectorReadiness != ReadinessDisabled {
		t.Errorf("cands[1] = %+v, want list_kubernetes_resources/disabled softly downranked", cands[1])
	}
	if cands[2].Name != "get_kubernetes_topology" || cands[2].CollectorReadiness != ReadinessDisabled {
		t.Errorf("cands[2] = %+v, want get_kubernetes_topology/disabled visible", cands[2])
	}

	// Exact-name lookup carries the readiness badge and never hides disabled tools.
	exactRes := engine.Find(context.Background(), Request{Visible: all, Session: "s1", AuthHeader: "Bearer k"}, map[string]any{"name": "list_kubernetes_resources"})
	exactCands := decodeFindCandidates(t, exactRes)
	if len(exactCands) != 1 || exactCands[0].CollectorReadiness != ReadinessDisabled {
		t.Errorf("exact lookup = %+v, want single disabled candidate", exactCands)
	}
	zeroRes := engine.Find(context.Background(), Request{Visible: all, Session: "s1", AuthHeader: "Bearer k"}, map[string]any{"name": "find_code"})
	zeroCands := decodeFindCandidates(t, zeroRes)
	if len(zeroCands) != 1 || zeroCands[0].CollectorReadiness != ReadinessZeroObservations {
		t.Errorf("exact lookup find_code = %+v, want zero_observations", zeroCands)
	}
}

func decodeFindCandidates(t *testing.T, res ToolResult) []candidateView {
	t.Helper()
	if res.IsError {
		t.Fatalf("Find returned error result: %+v", res.StructuredContent)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal find structuredContent: %v", err)
	}
	var decoded findResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal findResponse: %v", err)
	}
	return decoded.Candidates
}
