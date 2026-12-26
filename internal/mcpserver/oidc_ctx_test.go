// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

// Canceled-context propagation for the OIDC JWKS fetch
// (eshu-hq/eshu-mcp#154): the edge verifies Bearer JWTs on the request path,
// so a client that goes away must abort the in-flight discovery/JWKS fetch
// instead of holding the handler until the 5s client timeout fires.

import (
	"context"
	"errors"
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
