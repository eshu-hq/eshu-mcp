// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
)

func waitForProgressFrames(t *testing.T, rec *syncRecorder, minCount int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rec.mu.Lock()
		n := strings.Count(rec.Body.String(), `"notifications/progress"`)
		rec.mu.Unlock()
		if n >= minCount {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d progress frames", minCount)
}

func parseSSEDataFrames(t *testing.T, body string) []map[string]any {
	t.Helper()
	var frames []map[string]any
	for _, line := range strings.Split(body, "\n") {
		raw, ok := strings.CutPrefix(line, "data: ")
		if !ok || !strings.HasPrefix(raw, "{") {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			t.Fatalf("decode SSE frame %q: %v", raw, err)
		}
		frames = append(frames, obj)
	}
	return frames
}

func TestStreamableHTTPProgressNotificationsOnSlowCall(t *testing.T) {
	t.Parallel()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	release := make(chan struct{})
	started := make(chan struct{})
	slowDispatch := func(ctx context.Context, _ string, _ map[string]any, _ string) (any, error) {
		close(started)
		select {
		case <-release:
			return dispatch.ToolResult{
				Content:           []dispatch.ToolContent{{Type: "text", Text: "done"}},
				StructuredContent: map[string]any{"data": map[string]any{"ok": true}, "truth": nil, "error": nil},
			}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	mcp := NewServer(registry.Definitions(), slowDispatch, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithProgressInterval(15*time.Millisecond),
	)
	mux := mcp.Handler(nil)

	rec := &syncRecorder{ResponseRecorder: httptest.NewRecorder()}
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":"tok-slow-1"}}}`))
	req.Header.Set("Authorization", "Bearer k")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")

	done := make(chan struct{})
	go func() {
		defer close(done)
		mux.ServeHTTP(rec, req)
	}()

	<-started
	waitForProgressFrames(t, rec, 2)
	close(release)
	<-done

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	frames := parseSSEDataFrames(t, rec.Body.String())
	if len(frames) < 3 {
		t.Fatalf("got %d SSE frames, want >= 2 progress + 1 final response:\n%s", len(frames), rec.Body.String())
	}

	// Verify monotonic progress notifications followed by final JSON-RPC response.
	lastProgress := float64(0)
	for i := 0; i < len(frames)-1; i++ {
		frame := frames[i]
		if frame["method"] != "notifications/progress" {
			t.Errorf("frame[%d].method = %v, want notifications/progress", i, frame["method"])
		}
		if _, hasID := frame["id"]; hasID {
			t.Errorf("progress notification frame[%d] must not include id", i)
		}
		params := mustMap(t, frame["params"])
		if params["progressToken"] != "tok-slow-1" {
			t.Errorf("frame[%d].progressToken = %v, want tok-slow-1", i, params["progressToken"])
		}
		prog, ok := params["progress"].(float64)
		if !ok || prog <= lastProgress {
			t.Errorf("frame[%d].progress = %v, want > %v", i, params["progress"], lastProgress)
		}
		lastProgress = prog
	}

	final := frames[len(frames)-1]
	if final["id"] != float64(7) {
		t.Errorf("final frame id = %v, want 7", final["id"])
	}
	finalResult := mustMap(t, final["result"])
	if finalResult["isError"] == true {
		t.Errorf("final result isError=true: %v", finalResult)
	}
}

func TestStreamableHTTPProgressNumericTokenAndFastNoProgress(t *testing.T) {
	t.Parallel()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	fastDispatch := func(_ context.Context, _ string, _ map[string]any, _ string) (any, error) {
		return dispatch.ToolResult{
			Content:           []dispatch.ToolContent{{Type: "text", Text: "fast"}},
			StructuredContent: map[string]any{"data": map[string]any{"fast": true}, "truth": nil, "error": nil},
		}, nil
	}

	mcp := NewServer(registry.Definitions(), fastDispatch, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithProgressInterval(5*time.Second),
	)
	mux := mcp.Handler(nil)

	// Fast tool completes before threshold: returns standard application/json with zero progress frames.
	rec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":42}}}`,
		map[string]string{
			"Authorization":        "Bearer k",
			"Accept":               "application/json, text/event-stream",
			"MCP-Protocol-Version": "2025-06-18",
		})
	if rec.Code != http.StatusOK {
		t.Fatalf("fast call status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("fast call Content-Type = %q, want application/json", ct)
	}
	if strings.Contains(rec.Body.String(), "notifications/progress") {
		t.Errorf("fast call emitted spurious progress frame: %s", rec.Body.String())
	}

	// Slow call with numeric progressToken preserves numeric token type in progress frame.
	started := make(chan struct{})
	release := make(chan struct{})
	slowNumeric := NewServer(registry.Definitions(), func(ctx context.Context, _ string, _ map[string]any, _ string) (any, error) {
		close(started)
		select {
		case <-release:
			return dispatch.ToolResult{Content: []dispatch.ToolContent{{Type: "text", Text: "ok"}}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithProgressInterval(15*time.Millisecond),
	)
	sRec := &syncRecorder{ResponseRecorder: httptest.NewRecorder()}
	sReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":42}}}`))
	sReq.Header.Set("Authorization", "Bearer k")
	sReq.Header.Set("Accept", "text/event-stream")
	sReq.Header.Set("MCP-Protocol-Version", "2025-06-18")
	done := make(chan struct{})
	go func() {
		defer close(done)
		slowNumeric.Handler(nil).ServeHTTP(sRec, sReq)
	}()
	<-started
	waitForProgressFrames(t, sRec, 1)
	close(release)
	<-done
	frames := parseSSEDataFrames(t, sRec.Body.String())
	if len(frames) < 2 {
		t.Fatalf("numeric token frames = %d, want >= 2", len(frames))
	}
	params := mustMap(t, frames[0]["params"])
	if params["progressToken"] != float64(42) {
		t.Errorf("numeric progressToken = %#v (%T), want 42", params["progressToken"], params["progressToken"])
	}
}

func TestStreamableHTTPClientDisconnectCancelsUpstream(t *testing.T) {
	t.Parallel()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	started := make(chan struct{})
	var cancelled atomic.Bool
	var exited atomic.Bool
	blockingDispatch := func(ctx context.Context, _ string, _ map[string]any, _ string) (any, error) {
		defer exited.Store(true)
		close(started)
		<-ctx.Done()
		cancelled.Store(true)
		return nil, ctx.Err()
	}

	mcp := NewServer(registry.Definitions(), blockingDispatch, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithProgressInterval(15*time.Millisecond),
	)

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":"tok-cancel"}}}`)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer k")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	rec := &syncRecorder{ResponseRecorder: httptest.NewRecorder()}

	done := make(chan struct{})
	go func() {
		defer close(done)
		mcp.Handler(nil).ServeHTTP(rec, req)
	}()

	<-started
	waitForProgressFrames(t, rec, 1)

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not return promptly after client disconnect")
	}

	if !cancelled.Load() {
		t.Error("upstream dispatch context was not cancelled on client disconnect")
	}
	if !exited.Load() {
		t.Error("upstream dispatch goroutine had not exited before handler returned")
	}
}

func TestLegacySSESessionProgressNotificationsAndDisconnectCancel(t *testing.T) {
	t.Parallel()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	started := make(chan struct{})
	release := make(chan struct{})
	slowDispatch := func(ctx context.Context, _ string, _ map[string]any, _ string) (any, error) {
		close(started)
		select {
		case <-release:
			return dispatch.ToolResult{Content: []dispatch.ToolContent{{Type: "text", Text: "sse-done"}}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	mcp := NewServer(registry.Definitions(), slowDispatch, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithProgressInterval(15*time.Millisecond),
	)
	mux := mcp.Handler(nil)

	endpoint, sseRec, cancelSSE := openSSESession(t, mux, "/sse", "Bearer k")
	defer cancelSSE()

	postDone := make(chan int, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(
			`{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":"sse-tok"}}}`))
		req.Header.Set("Authorization", "Bearer k")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		postDone <- rec.Code
	}()

	<-started
	waitForProgressFrames(t, sseRec, 1)
	close(release)

	if code := <-postDone; code != http.StatusAccepted {
		t.Fatalf("SSE-linked POST status = %d, want 202", code)
	}
	msg := waitForSSEMessage(t, sseRec, 21)
	if msg["id"] != float64(21) {
		t.Errorf("SSE response id = %v, want 21", msg["id"])
	}
	sseRec.mu.Lock()
	body := sseRec.Body.String()
	sseRec.mu.Unlock()
	if !strings.Contains(body, `"progressToken":"sse-tok"`) {
		t.Errorf("SSE stream missing progress notification for sse-tok:\n%s", body)
	}

	// SSE stream disconnect mid-call immediately cancels upstream dispatch.
	t.Run("sse_disconnect_cancels_upstream", func(t *testing.T) {
		t.Parallel()
		sseStarted := make(chan struct{})
		var sseCancelled atomic.Bool
		blocking := func(ctx context.Context, _ string, _ map[string]any, _ string) (any, error) {
			close(sseStarted)
			<-ctx.Done()
			sseCancelled.Store(true)
			return nil, ctx.Err()
		}
		srv := NewServer(registry.Definitions(), blocking, quiet, "eshu-mcp-test", "test",
			WithTransportAuth(EdgeAuthMiddleware("", quiet)),
			WithProgressInterval(15*time.Millisecond),
		)
		smux := srv.Handler(nil)
		ep, _, dropSSE := openSSESession(t, smux, "/sse", "Bearer k")

		callDone := make(chan int, 1)
		go func() {
			req := httptest.NewRequest(http.MethodPost, ep, strings.NewReader(
				`{"jsonrpc":"2.0","id":22,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":"sse-drop"}}}`))
			req.Header.Set("Authorization", "Bearer k")
			rec := httptest.NewRecorder()
			smux.ServeHTTP(rec, req)
			callDone <- rec.Code
		}()
		<-sseStarted
		dropSSE()
		var gotCode int
		select {
		case gotCode = <-callDone:
		case <-time.After(2 * time.Second):
			t.Fatal("SSE-linked POST did not exit after SSE stream closed")
		}
		if gotCode != http.StatusNotFound {
			t.Errorf("SSE-linked POST status after SSE disconnect = %d, want 404", gotCode)
		}
		if !sseCancelled.Load() {
			t.Error("upstream dispatch was not cancelled when SSE session closed")
		}
	})
}

func TestStreamableHTTPProgressSkippedWithoutAcceptOrToken(t *testing.T) {
	t.Parallel()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	slow := func(_ context.Context, _ string, _ map[string]any, _ string) (any, error) {
		time.Sleep(30 * time.Millisecond)
		return dispatch.ToolResult{Content: []dispatch.ToolContent{{Type: "text", Text: "ok"}}}, nil
	}
	mcp := NewServer(registry.Definitions(), slow, quiet, "eshu-mcp-test", "test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithProgressInterval(10*time.Millisecond),
	)
	mux := mcp.Handler(nil)

	// Token present, but Accept does not include text/event-stream -> plain JSON.
	recNoAccept := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":31,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":"t1"}}}`,
		map[string]string{
			"Authorization":        "Bearer k",
			"Accept":               "application/json",
			"MCP-Protocol-Version": "2025-06-18",
		})
	if !strings.HasPrefix(recNoAccept.Header().Get("Content-Type"), "application/json") {
		t.Errorf("Accept: application/json got Content-Type %q, want application/json", recNoAccept.Header().Get("Content-Type"))
	}

	// Accept includes text/event-stream, but no _meta.progressToken -> plain JSON.
	recNoToken := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":32,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"}}}`,
		map[string]string{
			"Authorization":        "Bearer k",
			"Accept":               "application/json, text/event-stream",
			"MCP-Protocol-Version": "2025-06-18",
		})
	if !strings.HasPrefix(recNoToken.Header().Get("Content-Type"), "application/json") {
		t.Errorf("no progressToken got Content-Type %q, want application/json", recNoToken.Header().Get("Content-Type"))
	}
}

func TestProgressWorkerPanicIsolation(t *testing.T) {
	t.Parallel()

	const body = `{"jsonrpc":"2.0","id":41,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":"tok-panic"}}}`
	t.Run("streamable_pre_header_repanics_on_request_goroutine", func(t *testing.T) {
		t.Parallel()
		quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
		srv := NewServer(registry.Definitions(), func(_ context.Context, _ string, _ map[string]any, _ string) (any, error) {
			panic("boom-secret-pre")
		}, quiet, "eshu-mcp-test", "test", WithTransportAuth(EdgeAuthMiddleware("", quiet)), WithProgressInterval(time.Hour))
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer k")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("MCP-Protocol-Version", "2025-06-18")
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			srv.Handler(nil).ServeHTTP(httptest.NewRecorder(), req)
		}()
		if recovered != "boom-secret-pre" {
			t.Fatalf("pre-header recovered = %v, want boom-secret-pre", recovered)
		}
	})

	t.Run("streamable_post_sse_header_logs_and_terminates_cleanly", func(t *testing.T) {
		t.Parallel()
		var logBuf strings.Builder
		logger := slog.New(slog.NewTextHandler(&logBuf, nil))
		release := make(chan struct{})
		srv := NewServer(registry.Definitions(), func(_ context.Context, _ string, _ map[string]any, _ string) (any, error) {
			<-release
			panic("boom-secret-post")
		}, logger, "eshu-mcp-test", "test", WithTransportAuth(EdgeAuthMiddleware("", logger)), WithProgressInterval(10*time.Millisecond))
		rec := &syncRecorder{ResponseRecorder: httptest.NewRecorder()}
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer k")
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("MCP-Protocol-Version", "2025-06-18")
		done := make(chan any, 1)
		go func() {
			var r any
			defer func() { done <- r }()
			defer func() { r = recover() }()
			srv.Handler(nil).ServeHTTP(rec, req)
		}()
		waitForProgressFrames(t, rec, 1)
		close(release)
		select {
		case recovered := <-done:
			if recovered != nil {
				t.Fatalf("post-SSE-header panic propagated: %v", recovered)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("post-SSE-header panicking call did not exit promptly")
		}
		logged := logBuf.String()
		if !strings.Contains(logged, "panicked") {
			t.Errorf("expected structured error log, got %q", logged)
		}
		if strings.Contains(logged, "boom-secret-post") {
			t.Errorf("log leaked raw panic value: %q", logged)
		}
	})

	t.Run("legacy_sse_post_repanics_on_request_goroutine", func(t *testing.T) {
		t.Parallel()
		quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
		srv := NewServer(registry.Definitions(), func(_ context.Context, _ string, _ map[string]any, _ string) (any, error) {
			panic("boom-secret-sse")
		}, quiet, "eshu-mcp-test", "test", WithTransportAuth(EdgeAuthMiddleware("", quiet)), WithProgressInterval(time.Hour))
		mux := srv.Handler(nil)
		ep, _, drop := openSSESession(t, mux, "/sse", "Bearer k")
		defer drop()
		req := httptest.NewRequest(http.MethodPost, ep, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer k")
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			mux.ServeHTTP(httptest.NewRecorder(), req)
		}()
		if recovered != "boom-secret-sse" {
			t.Fatalf("legacy SSE POST recovered = %v, want boom-secret-sse", recovered)
		}
	})
}
