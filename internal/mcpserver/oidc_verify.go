// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

// Edge OIDC verification: the door check. When discovery is configured, a
// dotted Bearer credential (a JWT attempt) is verified — recognized issuer,
// matching audience, live expiry, present subject, signature from the
// issuer's own JWKS origin — and refused at the edge on any failure.
//
// The door classifies shape; it does not admit. A dotless Bearer (Eshu
// personal and scoped tokens carry no claims to check) and every non-Bearer
// scheme forward as a "fwd:" principal. Verify only classifies them; the
// middleware then asks core to admit each one (see Admission) before it
// serves initialize, tools/list, ping, or the GET /sse session mint, and core
// still admits tools/call on dispatch. Without discovery, Bearer JWTs forward
// the same way and are admitted by core the same way.
//
// Operator constraint: core treats exactly three non-empty dot-separated
// segments as a JWT and lets every other shape fall through to its token
// registries. The edge treats any dotted Bearer as a JWT attempt, so a
// file-registry token (ESHU_SCOPED_TOKENS_FILE) that contains a dot is
// refused at the door; see docs/internal/parity.md.

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// DenialKind separates the two 401 shapes the edge sends: an unrecognized
// credential steers a discovery-capable client at the metadata document,
// while a post-match failure (right issuer, wrong audience or bad crypto)
// answers the bare challenge and never steers.
type DenialKind int

const (
	// DenyNone admits the request with the returned principal.
	DenyNone DenialKind = iota
	// DenyUnrecognized refuses with the discovery challenge.
	DenyUnrecognized
	// DenyPostMatch refuses with the bare Bearer [REDACTED]
	DenyPostMatch
)

// verifyLeeway forgives clock skew between the edge and the issuer when
// checking exp/nbf, mirroring standard OIDC relying-party tolerance.
const verifyLeeway = 60 * time.Second

// jwksCacheTTL bounds how long one issuer's keys are trusted without a
// refetch. An unknown kid forces one early refetch before failing, so a
// rotation converges on the next request instead of waiting out the TTL.
type TokenVerifier struct {
	resource  string
	issuers   map[string]bool
	sharedKey string

	client *http.Client

	mu       sync.Mutex
	keys     map[string]*cachedKeys
	inflight map[string]*fetchCall
}

func NewTokenVerifier(resource string, issuers []string, sharedKey string) *TokenVerifier {
	set := make(map[string]bool, len(issuers))
	for _, iss := range issuers {
		if trimmed := strings.TrimSpace(iss); trimmed != "" {
			set[trimmed] = true
		}
	}
	return &TokenVerifier{
		resource:  resource,
		issuers:   set,
		sharedKey: sharedKey,
		client:    &http.Client{Timeout: 5 * time.Second},
		keys:      make(map[string]*cachedKeys),
	}
}

// Outcome vocabulary for edge denials, byte-identical to the monolith
// resolver's (go/internal/oidcbearer/telemetry.go): the E2E leakage matrix
// scrapes these strings from the edge log, and core's future denial audit
// will share them. no_grants never fires here — the edge does not evaluate
// group grants; core denies those on dispatch.
const (
	outcomeUnknownIssuer = "unknown_issuer"
	outcomeWrongAudience = "wrong_audience"
	outcomeExpired       = "expired"
	outcomeBadSignature  = "bad_signature"
	outcomeMalformed     = "malformed"
	// outcomeJWKSFetchFailure fires when the issuer is trusted but its
	// keys cannot be loaded (issuer down): the token is unverifiable,
	// which core distinguishes from a bad signature.
	outcomeJWKSFetchFailure = "jwks_fetch_failure"
)

// fetchError marks a verification failure caused by being unable to load
// the issuer's keys, as opposed to a token that fails against loaded keys.
// Error() delegates so the message is unchanged; callers match with
// errors.As, which traverses the jwt library's wrapping.
type fetchError struct{ err error }

func (e *fetchError) Error() string { return e.err.Error() }
func (e *fetchError) Unwrap() error { return e.err }

// VerifyResult is one door decision: DenyNone admits Principal, any other
// kind refuses with Outcome logged and Issuer attributed ("" when the token
// never parsed). Outcome is "" exactly when DenyNone admits.
type VerifyResult struct {
	Principal string
	Denial    DenialKind
	Issuer    string
	Outcome   string
}

// Verify checks one Authorization header value. A credential that is not
// a Bearer, and an opaque (dotless) Bearer token that has no claims to check,
// keeps the legacy pass-through: the edge cannot verify what has no verifiable
// shape, and core still admits on dispatch. Only a dotted Bearer - a
// JWT attempt - is verified against the configured issuers (issuer,
// audience, lifetime, signature).
func (v *TokenVerifier) Verify(ctx context.Context, authHeader string) VerifyResult {
	credential := strings.TrimSpace(authHeader)
	// RFC 7235 schemes are case-insensitive: a Bearer is recognized
	// whatever its case. Only a dotted Bearer (a JWT attempt) is verified
	// below; a genuinely different scheme, and likewise a dotless Bearer,
	// keeps the legacy pass-through to core.
	// splitCredential cuts and trims the way core does, so "Bearer\t x" is the
	// same Bearer here as there.
	scheme, raw, _ := splitCredential(credential)
	if !strings.EqualFold(scheme, "Bearer") {
		return VerifyResult{Principal: forwardedPrincipal(credential)}
	}
	const prefix = "Bearer "
	if v.sharedKey != "" && subtle.ConstantTimeCompare([]byte(prefix+raw), []byte(prefix+v.sharedKey)) == 1 {
		return VerifyResult{Principal: "shared"}
	}
	// A Bearer token that never had the compact JWT shape carries no
	// claims to verify: opaque personal and scoped tokens keep the legacy
	// pass-through and core admits on dispatch. This mirrors core's
	// isJWTShaped gate (go/internal/oidcbearer/resolver.go), which falls
	// through to the next resolver for the same input. An empty Bearer
	// (present scheme, absent credential) stays malformed: it is broken,
	// not opaque.
	if raw != "" && isOpaqueCredential(raw) {
		return VerifyResult{Principal: forwardedPrincipal(credential)}
	}
	kind, outcome, iss := classifyToken(raw, v.resource, v.issuers)
	if kind != DenyNone {
		return VerifyResult{Denial: kind, Issuer: iss, Outcome: outcome}
	}
	// iss comes from classification: a failed parse leaves claims empty,
	// and attribution must survive crypto failure.
	claims, err := v.parseVerified(ctx, raw)
	if err != nil {
		// Recognized issuer, unverifiable token: fail closed. An issuer
		// whose keys cannot be loaded lands in the fetch bucket (core's
		// jwks_fetch_failure); a token that fails against loaded keys
		// lands in the signature bucket.
		var fetchErr *fetchError
		if errors.As(err, &fetchErr) {
			return VerifyResult{Denial: DenyPostMatch, Issuer: iss, Outcome: outcomeJWKSFetchFailure}
		}
		return VerifyResult{Denial: DenyPostMatch, Issuer: iss, Outcome: outcomeBadSignature}
	}
	// A principal is the edge identity bound to SSE sessions: two subjects
	// must never share one. Real issuers always set sub, so its absence
	// denies rather than minting an issuer-constant principal.
	if claimString(claims, "sub") == "" {
		return VerifyResult{Denial: DenyPostMatch, Issuer: iss, Outcome: outcomeMalformed}
	}
	sum := sha256.Sum256([]byte(iss + "\x00" + claimString(claims, "sub")))
	return VerifyResult{Principal: "jwt:" + hex.EncodeToString(sum[:])}
}

// claimString reads one optional string claim, returning "" when absent or
// mistyped. Verify denies an empty sub outright; classification treats a
// missing iss as unmatched. No caller admits on "".
func claimString(claims jwt.MapClaims, key string) string {
	value, ok := claims[key].(string)
	if !ok {
		return ""
	}
	return value
}

// isOpaqueCredential reports whether raw can never be a compact JWT:
// Eshu-issued personal and scoped tokens are opaque hex/base64 strings
// with no dots (see core go/internal/oidcbearer/claims.go), so a dotless
// Bearer token has no claims to verify and keeps the legacy pass-through to
// core, where core remains the admission authority. Any dotted input is a
// JWT attempt and stays on the verification path: core's strict shape
// gate would fall an unsigned trailing-dot token through to a later
// resolver, but the edge refuses it at the door instead (bad_signature or
// malformed), which the outcome table pins and the E2E leakage matrix
// relies on.
func isOpaqueCredential(raw string) bool {
	return !strings.Contains(raw, ".")
}

// classifyToken reads the unverified claims only to choose the denial
// shape and outcome: unknown issuer or unparsable input steers to
// discovery, while a recognized token that fails audience or lifetime
// answers bare. It trusts nothing; the signature is checked separately by
// parseVerified.
func classifyToken(raw, resource string, issuers map[string]bool) (DenialKind, string, string) {
	parser := jwt.NewParser()
	claims := jwt.MapClaims{}
	if _, _, err := parser.ParseUnverified(raw, claims); err != nil {
		return DenyUnrecognized, outcomeMalformed, ""
	}
	iss := claimString(claims, "iss")
	if !issuers[iss] {
		return DenyUnrecognized, outcomeUnknownIssuer, iss
	}
	if !audienceContains(claims["aud"], resource) {
		return DenyPostMatch, outcomeWrongAudience, iss
	}
	now := time.Now()
	if exp, ok := claims["exp"].(float64); ok && now.After(time.Unix(int64(exp), 0).Add(verifyLeeway)) {
		return DenyPostMatch, outcomeExpired, iss
	}
	if nbf, ok := claims["nbf"].(float64); ok && now.Add(verifyLeeway).Before(time.Unix(int64(nbf), 0)) {
		// Not yet valid is malformed, not expired: core maps only
		// *oidc.TokenExpiredError to expired and defaults the rest.
		return DenyPostMatch, outcomeMalformed, iss
	}
	return DenyNone, "", iss
}

// audienceContains reports whether the aud claim (string or list, per RFC
// 7519) carries resource.
func audienceContains(aud any, resource string) bool {
	switch value := aud.(type) {
	case string:
		return value == resource
	case []any:
		for _, entry := range value {
			if s, ok := entry.(string); ok && s == resource {
				return true
			}
		}
	case []string:
		for _, s := range value {
			if s == resource {
				return true
			}
		}
	}
	return false
}

// parseVerified enforces the cryptographic half: RS256 only (never none or
// symmetric confusion), issuer keys from the issuer's own discovery
// document, audience and lifetime per the standard claims. The issuer comes
// from the unverified claims, which is sound because the signature check
// binds it: keys are fetched per-issuer, so a token cannot borrow another
// issuer's audience.
func (v *TokenVerifier) parseVerified(ctx context.Context, raw string) (jwt.MapClaims, error) {
	claims := jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(raw, claims,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodRS256 {
				return nil, fmt.Errorf("unexpected signing method %v", token.Header["alg"])
			}
			tokenClaims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				return nil, fmt.Errorf("unexpected claims type %T", token.Claims)
			}
			return v.signingKey(ctx, claimString(tokenClaims, "iss"), kidOf(token))
		},
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithAudience(v.resource),
		jwt.WithLeeway(verifyLeeway),
	)
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, fmt.Errorf("token invalid")
	}
	return claims, nil
}

// kidOf reads the key id without trusting it; an absent kid is empty and
// matches only a single-key issuer.
func kidOf(token *jwt.Token) string {
	kid, ok := token.Header["kid"].(string)
	if !ok {
		return ""
	}
	return kid
}

// signingKey resolves the verification key for iss. A fresh cache answers
// inline; otherwise exactly one goroutine refetches while the rest wait,
// and a kid proven absent denies from the negative cache without egress.
//
// The shared fetch runs on a context detached from every waiter's request
// context: one client's disconnect cancels only that waiter's wait, and the
// fetch itself is canceled only once the last waiter goes away. A canceled
// waiter fails closed in the fetch bucket, never in the signature bucket.
func (v *TokenVerifier) signingKey(ctx context.Context, iss, kid string) (any, error) {
	if !v.issuers[iss] {
		return nil, fmt.Errorf("unknown issuer")
	}
	// Fail fast before joining: a dead request never becomes a waiter, so
	// it cannot hold the shared fetch or be miscounted on abandon.
	if err := ctx.Err(); err != nil {
		return nil, &fetchError{err}
	}
	v.mu.Lock()
	if entry, ok := lookupKey(v.freshSetLocked(iss), kid); ok {
		v.mu.Unlock()
		return entry.key, nil
	}
	if deniedAt, ok := lookupNeg(v.freshSetLocked(iss), kid); ok && time.Now().Before(deniedAt) {
		v.mu.Unlock()
		return nil, fmt.Errorf("no key for kid %q", truncateForLog(kid))
	}
	call, leader := v.joinFetchLocked(iss)
	v.mu.Unlock()
	if !leader {
		select {
		case <-call.done:
			v.mu.Lock()
			defer v.mu.Unlock()
			if entry, ok := lookupKey(v.freshSetLocked(iss), kid); ok {
				return entry.key, nil
			}
			if call.err != nil {
				return nil, &fetchError{call.err}
			}
			// A follower's kid stays unproven by the shared fetch: record it
			// so it denies from cache instead of fetching on its own turn.
			v.recordNegLocked(iss, kid)
			return nil, fmt.Errorf("no key for kid %q", truncateForLog(kid))
		case <-ctx.Done():
			v.abandonFetch(iss, call)
			return nil, &fetchError{ctx.Err()}
		}
	}
	// The leader detaches the fetch from its own request context (still
	// bounded by the client's 5s timeout): its disconnect must not deny
	// healthy followers sharing this call.
	fetchCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	v.mu.Lock()
	call.cancel = cancel
	v.mu.Unlock()
	go func() {
		defer cancel()
		err := v.refetch(fetchCtx, iss)
		v.mu.Lock()
		defer v.mu.Unlock()
		if err == nil {
			if _, ok := lookupKey(v.freshSetLocked(iss), kid); ok {
				v.finishFetchLocked(iss, call, nil)
				return
			}
			// Record the leader's absent kid before waking the followers:
			// the negative entry lands atomically with the fetch result,
			// so the next sight denies from cache without a refetch.
			v.recordNegLocked(iss, kid)
		}
		v.finishFetchLocked(iss, call, err)
	}()
	select {
	case <-call.done:
		v.mu.Lock()
		defer v.mu.Unlock()
		if entry, ok := lookupKey(v.freshSetLocked(iss), kid); ok {
			return entry.key, nil
		}
		if call.err != nil {
			return nil, &fetchError{call.err}
		}
		return nil, fmt.Errorf("no key for kid %q", truncateForLog(kid))
	case <-ctx.Done():
		v.abandonFetch(iss, call)
		return nil, &fetchError{ctx.Err()}
	}
}

// abandonFetch unregisters one waiter from a shared fetch. The last waiter
// out evicts the call from inflight and then cancels the detached fetch
// context, so a newcomer arriving while the canceled fetch goroutine still
// unwinds starts a fresh fetch instead of joining a dead call. Eviction is
// guarded so a waiter abandoning a call the fetch already published cannot
// evict its replacement; call.cancel is nil-safe so direct join/finish
// users that never attach a context keep working. Callers must not hold
// v.mu.
func (v *TokenVerifier) abandonFetch(iss string, call *fetchCall) {
	v.mu.Lock()
	defer v.mu.Unlock()
	call.waiters--
	if call.waiters == 0 {
		if v.inflight[iss] == call {
			delete(v.inflight, iss)
		}
		if call.cancel != nil {
			call.cancel()
		}
	}
}

// freshSetLocked returns the cached set for iss, or nil when absent or
// expired. Callers must hold v.mu.
