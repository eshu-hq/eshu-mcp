// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

// Canceled-context propagation for the OIDC JWKS fetch
// (eshu-hq/eshu-mcp#154): the edge verifies Bearer JWTs on the request path,
// so a client that goes away must abort the in-flight discovery/JWKS fetch
// instead of holding the handler until the 5s client timeout fires.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestGetJSONCanceledContextAbortsFetch proves the JWKS fetch honors
// cancellation: with an already-canceled context the fetch fails with
// context.Canceled instead of returning the document.
func TestGetJSONCanceledContextAbortsFetch(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	srv := testIssuerServer(t, key, testKid)
	v := testVerifier(t, srv)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var doc struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if err := v.getJSON(ctx, srv.URL+"/.well-known/openid-configuration", &doc); !errors.Is(err, context.Canceled) {
		t.Fatalf("getJSON with canceled context = %v, want context.Canceled", err)
	}
}

// TestVerifyCanceledContextFailsClosed proves the cancellation propagates
// through the whole door check: Verify on a canceled request context denies
// in the fetch bucket instead of fetching keys and admitting the token.
func TestVerifyCanceledContextFailsClosed(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	srv := testIssuerServer(t, key, testKid)
	v := testVerifier(t, srv)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result := v.Verify(ctx, mintToken(t, key, testKid, srv.URL, testResource, time.Now().Add(time.Hour)))
	if result.Denial != DenyPostMatch || result.Outcome != outcomeJWKSFetchFailure {
		t.Fatalf("Verify with canceled context = (%v, %q), want (post-match, jwks_fetch_failure)",
			result.Denial, result.Outcome)
	}
}

// waitForWaiters polls until iss has want waiters on its in-flight fetch,
// proving leader and follower share one call before cancellation.
func waitForWaiters(t *testing.T, v *TokenVerifier, iss string, want int) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for {
		v.mu.Lock()
		got := -1
		if call, ok := v.inflight[iss]; ok {
			got = call.waiters
		}
		v.mu.Unlock()
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("inflight waiters for %q = %d, want %d", iss, got, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestVerifyLeaderCancelFollowerStillSucceeds proves the shared fetch does
// not ride the leader's request context: the leader cancels mid-flight and
// must return (post-match, jwks_fetch_failure) promptly while the discovery
// gate is still closed, and the healthy follower (Background) still succeeds
// with DenyNone once the issuer responds.
func TestVerifyLeaderCancelFollowerStillSucceeds(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	release := make(chan struct{})
	var releaseOnce sync.Once
	fetchStarted := make(chan struct{})

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-fetchStarted:
		default:
			close(fetchStarted)
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"issuer":   srv.URL,
			"jwks_uri": srv.URL + "/jwks",
		}); err != nil {
			t.Errorf("encode discovery doc: %v", err)
		}
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(jwksDoc(t, &key.PublicKey, testKid))); err != nil {
			t.Errorf("write jwks doc: %v", err)
		}
	})
	srv = httptest.NewServer(mux)
	// srv.Close registers before the release cleanup so LIFO cleanup
	// closes release first: an early t.Fatal can never hang srv.Close
	// on a handler still blocked on release.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })

	v := testVerifier(t, srv)
	token := mintToken(t, key, testKid, srv.URL, testResource, time.Now().Add(time.Hour))

	leaderCtx, cancel := context.WithCancel(context.Background())
	leaderDone := make(chan VerifyResult, 1)
	go func() { leaderDone <- v.Verify(leaderCtx, token) }()

	// The leader must be in flight before the follower joins, so the
	// cancelable Verify holds fetch leadership.
	select {
	case <-fetchStarted:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("leader never started the shared fetch")
	}
	followerDone := make(chan VerifyResult, 1)
	go func() { followerDone <- v.Verify(context.Background(), token) }()
	waitForWaiters(t, v, srv.URL, 2)

	cancel()
	select {
	case result := <-leaderDone:
		if result.Denial != DenyPostMatch || result.Outcome != outcomeJWKSFetchFailure {
			t.Fatalf("leader after cancel = (%v, %q), want (post-match, jwks_fetch_failure)",
				result.Denial, result.Outcome)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("leader did not return promptly after cancel (gate still closed)")
	}

	// The leader returned while the gate is still closed, so it did not
	// wait out the fetch; now let the issuer respond for the follower.
	releaseOnce.Do(func() { close(release) })
	select {
	case result := <-followerDone:
		if result.Denial != DenyNone {
			t.Fatalf("healthy follower = (%v, %q), want admit", result.Denial, result.Outcome)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("healthy follower did not succeed after the issuer responded")
	}
}

// TestVerifyFollowerCancelReleasesPromptly proves followers honor their own
// context: a follower that cancels mid-flight returns (post-match,
// jwks_fetch_failure) promptly without waiting for call.done, and when both
// leader and follower have canceled (waiters == 0) the underlying fetch is
// canceled promptly (the blocked discovery request observes it server-side).
func TestVerifyFollowerCancelReleasesPromptly(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	release := make(chan struct{})
	var releaseOnce sync.Once
	fetchStarted := make(chan struct{})
	fetchCanceled := make(chan struct{}, 1)

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-fetchStarted:
		default:
			close(fetchStarted)
		}
		select {
		case <-release:
		case <-r.Context().Done():
			select {
			case fetchCanceled <- struct{}{}:
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"issuer":   srv.URL,
			"jwks_uri": srv.URL + "/jwks",
		}); err != nil {
			t.Errorf("encode discovery doc: %v", err)
		}
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(jwksDoc(t, &key.PublicKey, testKid))); err != nil {
			t.Errorf("write jwks doc: %v", err)
		}
	})
	srv = httptest.NewServer(mux)
	// srv.Close registers before the release cleanup so LIFO cleanup
	// closes release first: an early t.Fatal can never hang srv.Close
	// on a handler still blocked on release.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })

	v := testVerifier(t, srv)
	token := mintToken(t, key, testKid, srv.URL, testResource, time.Now().Add(time.Hour))

	leaderCtx, leaderCancel := context.WithCancel(context.Background())
	defer leaderCancel()
	leaderDone := make(chan VerifyResult, 1)
	go func() { leaderDone <- v.Verify(leaderCtx, token) }()

	select {
	case <-fetchStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("leader never started the shared fetch")
	}
	followerCtx, followerCancel := context.WithCancel(context.Background())
	followerDone := make(chan VerifyResult, 1)
	go func() { followerDone <- v.Verify(followerCtx, token) }()
	waitForWaiters(t, v, srv.URL, 2)

	followerCancel()
	select {
	case result := <-followerDone:
		if result.Denial != DenyPostMatch || result.Outcome != outcomeJWKSFetchFailure {
			t.Fatalf("canceled follower = (%v, %q), want (post-match, jwks_fetch_failure)",
				result.Denial, result.Outcome)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled follower blocked on call.done instead of returning promptly")
	}

	// Both sides canceled: the shared fetch must abort instead of holding
	// until the 5s client timeout.
	leaderCancel()
	select {
	case result := <-leaderDone:
		if result.Denial != DenyPostMatch || result.Outcome != outcomeJWKSFetchFailure {
			t.Fatalf("canceled leader = (%v, %q), want (post-match, jwks_fetch_failure)",
				result.Denial, result.Outcome)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled leader did not return promptly")
	}
	select {
	case <-fetchCanceled:
	case <-time.After(4 * time.Second):
		t.Fatal("shared fetch not canceled after all waiters went away (gate still closed)")
	}
}

// TestVerifyNewcomerAfterSoleLeaderCancelStartsFreshFetch proves a canceled
// sole-leader fetch cannot poison later arrivals: the leader cancels while
// the discovery handler is still blocked, so the shared call is already
// canceled but its fetch goroutine has not unwound yet. A healthy newcomer
// arriving in that window must start a fresh fetch (a second discovery hit)
// and succeed with DenyNone once the issuer responds, instead of joining
// the dead call and failing with jwks_fetch_failure.
func TestVerifyNewcomerAfterSoleLeaderCancelStartsFreshFetch(t *testing.T) {
	t.Parallel()

	key := testRSAKey(t)
	release := make(chan struct{})
	var releaseOnce sync.Once
	fetchStarted := make(chan struct{})
	var discoveryHits atomic.Int64

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		if discoveryHits.Add(1) == 1 {
			select {
			case <-fetchStarted:
			default:
				close(fetchStarted)
			}
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"issuer":   srv.URL,
			"jwks_uri": srv.URL + "/jwks",
		}); err != nil {
			t.Errorf("encode discovery doc: %v", err)
		}
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(jwksDoc(t, &key.PublicKey, testKid))); err != nil {
			t.Errorf("write jwks doc: %v", err)
		}
	})
	srv = httptest.NewServer(mux)
	// srv.Close registers before the release cleanup so LIFO cleanup
	// closes release first: an early t.Fatal can never hang srv.Close
	// on a handler still blocked on release.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })

	v := testVerifier(t, srv)
	token := mintToken(t, key, testKid, srv.URL, testResource, time.Now().Add(time.Hour))

	leaderCtx, cancel := context.WithCancel(context.Background())
	leaderDone := make(chan VerifyResult, 1)
	go func() { leaderDone <- v.Verify(leaderCtx, token) }()

	select {
	case <-fetchStarted:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("leader never started the shared fetch")
	}

	cancel()
	select {
	case result := <-leaderDone:
		if result.Denial != DenyPostMatch || result.Outcome != outcomeJWKSFetchFailure {
			t.Fatalf("leader after cancel = (%v, %q), want (post-match, jwks_fetch_failure)",
				result.Denial, result.Outcome)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("leader did not return promptly after cancel (gate still closed)")
	}

	// The last abandon evicts the call while the canceled fetch goroutine
	// is still unwinding, so a newcomer can never join the dead call.
	v.mu.Lock()
	_, stillInflight := v.inflight[srv.URL]
	v.mu.Unlock()
	if stillInflight {
		t.Fatal("canceled sole-leader fetch still registered: newcomer would join a dead call")
	}

	newcomerDone := make(chan VerifyResult, 1)
	go func() { newcomerDone <- v.Verify(context.Background(), token) }()

	// The newcomer must start its own fetch (a second discovery hit),
	// proving it did not join the canceled call.
	deadline := time.Now().Add(5 * time.Second)
	for discoveryHits.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("healthy newcomer did not start a fresh fetch (joined the canceled call?)")
		}
		time.Sleep(10 * time.Millisecond)
	}

	releaseOnce.Do(func() { close(release) })
	select {
	case result := <-newcomerDone:
		if result.Denial != DenyNone {
			t.Fatalf("healthy newcomer = (%v, %q), want admit", result.Denial, result.Outcome)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("healthy newcomer did not succeed after the issuer responded")
	}
}
