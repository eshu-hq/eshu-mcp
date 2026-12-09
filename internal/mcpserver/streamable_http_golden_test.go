// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	registry "github.com/eshu-hq/eshu-mcp"
	"github.com/eshu-hq/eshu-mcp/internal/dispatch"
	"github.com/eshu-hq/eshu-mcp/internal/router"
)

var goldenSessionIDPattern = regexp.MustCompile(`^sess_[0-9a-f]{32}$`)

type goldenJSONExchange struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    any               `json:"body,omitempty"`
}

type goldenSSEExchange struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Transcript string            `json:"transcript"`
	Frames     []map[string]any  `json:"frames"`
}

type streamableHTTPWireGolden struct {
	ContractVersion            string             `json:"contract_version"`
	Initialize20250618         goldenJSONExchange `json:"initialize_2025_06_18"`
	ToolsListRouter20250618    goldenJSONExchange `json:"tools_list_router_2025_06_18"`
	ToolsListRouter20241105    goldenJSONExchange `json:"tools_list_router_2024_11_05"`
	ToolsCallProgressSSE       goldenSSEExchange  `json:"tools_call_progress_sse"`
	DeleteSession204           goldenJSONExchange `json:"delete_session_204"`
	PostDeleteUnknownSession   goldenJSONExchange `json:"post_delete_unknown_session_404"`
	UnsupportedProtocolVersion goldenJSONExchange `json:"unsupported_protocol_version_400"`
}

// releaseOnFirstFlush unblocks the slow dispatch immediately after the first
// SSE progress frame is flushed, producing a deterministic single-progress-tick
// transcript with zero sleeps or polling.
type releaseOnFirstFlush struct {
	*httptest.ResponseRecorder
	once    sync.Once
	release chan struct{}
}

func (r *releaseOnFirstFlush) Flush() {
	r.ResponseRecorder.Flush()
	r.once.Do(func() { close(r.release) })
}

func captureGoldenHeaders(t *testing.T, h http.Header, wantSessionID string) map[string]string {
	t.Helper()
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]string, len(h))
	for k, vals := range h {
		val := strings.Join(vals, ", ")
		if strings.EqualFold(k, mcpSessionIDHeader) {
			if !goldenSessionIDPattern.MatchString(val) {
				t.Fatalf("%s = %q, want match %s", mcpSessionIDHeader, val, goldenSessionIDPattern.String())
			}
			if wantSessionID != "" && val != wantSessionID {
				t.Fatalf("%s = %q, want %q", mcpSessionIDHeader, val, wantSessionID)
			}
			val = "<session-id>"
		}
		out[k] = val
	}
	return out
}

func captureGoldenJSON(t *testing.T, rec *httptest.ResponseRecorder, wantSessionID string) goldenJSONExchange {
	t.Helper()
	ex := goldenJSONExchange{
		Status:  rec.Code,
		Headers: captureGoldenHeaders(t, rec.Header(), wantSessionID),
	}
	if rec.Body.Len() > 0 {
		var body any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode golden JSON response (status=%d): %v\nraw=%s", rec.Code, err, rec.Body.String())
		}
		ex.Body = body
	}
	return ex
}

func firstLineDiff(got, want string) string {
	gotLines := strings.Split(got, "\n")
	wantLines := strings.Split(want, "\n")
	maxLines := max(len(gotLines), len(wantLines))
	for i := range maxLines {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			return fmt.Sprintf("first difference at line %d:\n  got:  %s\n  want: %s", i+1, g, w)
		}
	}
	return ""
}

// TestStreamableHTTPWireContractGolden pins the MCP 2025-06-18 Streamable HTTP
// wire contract against testdata/streamable_http_2025_06_18.golden.json:
// (a) POST /mcp initialize headers and JSON-RPC body,
// (b) POST /mcp tools/list router outputSchema on 2025-06-18 vs omission on 2024-11-05,
// (c) POST /mcp tools/call SSE notifications/progress transcript + final result frame,
// (d) DELETE /mcp owner teardown (204), post-delete unknown-session (404), and
// unsupported MCP-Protocol-Version (400) wire error envelopes.
func TestStreamableHTTPWireContractGolden(t *testing.T) {
	t.Parallel()

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	release := make(chan struct{})
	slowDispatch := func(ctx context.Context, _ string, _ map[string]any, _ string) (any, error) {
		select {
		case <-release:
			return dispatch.ToolResult{
				Content: []dispatch.ToolContent{{Type: "text", Text: `{"data":{"count":4},"truth":null,"error":null}`}},
				StructuredContent: map[string]any{
					"data":  map[string]any{"count": 4},
					"truth": nil,
					"error": nil,
				},
			}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	srv := NewServer(
		registry.Definitions(),
		slowDispatch,
		quiet,
		"eshu-mcp",
		"test",
		WithTransportAuth(EdgeAuthMiddleware("", quiet)),
		WithToolSurface(router.SurfaceRouter),
		WithProgressInterval(150*time.Millisecond),
	)
	mux := srv.Handler(nil)

	// (a) POST /mcp initialize (2025-06-18).
	initRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"claude-code","version":"2.0.0"}}}`,
		map[string]string{
			"Authorization": "Bearer golden-owner",
			"Accept":        "application/json, text/event-stream",
		},
	)
	rawSessionID := initRec.Header().Get(mcpSessionIDHeader)
	if !goldenSessionIDPattern.MatchString(rawSessionID) {
		t.Fatalf("initialize %s = %q, want %s", mcpSessionIDHeader, rawSessionID, goldenSessionIDPattern.String())
	}

	// (b) POST /mcp tools/list router surface on 2025-06-18 (with outputSchema)
	// and on 2024-11-05 (outputSchema omitted).
	list2025Rec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		map[string]string{
			"Authorization":        "Bearer golden-owner",
			"Mcp-Session-Id":       rawSessionID,
			"MCP-Protocol-Version": protocolVersion20250618,
		},
	)
	list2024Rec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		map[string]string{
			"Authorization":        "Bearer golden-owner",
			"MCP-Protocol-Version": protocolVersion20241105,
		},
	)
	if strings.Contains(list2024Rec.Body.String(), `"outputSchema"`) {
		t.Fatalf("2024-11-05 tools/list unexpectedly included outputSchema: %s", list2024Rec.Body.String())
	}

	// (c) POST /mcp tools/call with _meta.progressToken and Accept: text/event-stream.
	progRec := &releaseOnFirstFlush{
		ResponseRecorder: httptest.NewRecorder(),
		release:          release,
	}
	progReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"count_repositories_by_language","arguments":{"language":"go"},"_meta":{"progressToken":"golden-tok-1"}}}`))
	progReq.Header.Set("Authorization", "Bearer golden-owner")
	progReq.Header.Set("Mcp-Session-Id", rawSessionID)
	progReq.Header.Set("MCP-Protocol-Version", protocolVersion20250618)
	progReq.Header.Set("Accept", "application/json, text/event-stream")
	mux.ServeHTTP(progRec, progReq)

	transcript := progRec.Body.String()
	frames := parseSSEDataFrames(t, transcript)

	// (d) DELETE /mcp owner teardown (204), post-delete unknown-session (404),
	// and unsupported MCP-Protocol-Version (400).
	delReq := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	delReq.Header.Set("Authorization", "Bearer golden-owner")
	delReq.Header.Set("Mcp-Session-Id", rawSessionID)
	delReq.Header.Set("MCP-Protocol-Version", protocolVersion20250618)
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)

	postDelRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
		map[string]string{
			"Authorization":        "Bearer golden-owner",
			"Mcp-Session-Id":       rawSessionID,
			"MCP-Protocol-Version": protocolVersion20250618,
		},
	)
	badVerRec := postStreamable(t, mux, "/mcp",
		`{"jsonrpc":"2.0","id":6,"method":"ping"}`,
		map[string]string{
			"Authorization":        "Bearer golden-owner",
			"MCP-Protocol-Version": "2025-03-26",
		},
	)

	got := streamableHTTPWireGolden{
		ContractVersion:         protocolVersion20250618,
		Initialize20250618:      captureGoldenJSON(t, initRec, rawSessionID),
		ToolsListRouter20250618: captureGoldenJSON(t, list2025Rec, rawSessionID),
		ToolsListRouter20241105: captureGoldenJSON(t, list2024Rec, ""),
		ToolsCallProgressSSE: goldenSSEExchange{
			Status:     progRec.Code,
			Headers:    captureGoldenHeaders(t, progRec.Header(), rawSessionID),
			Transcript: transcript,
			Frames:     frames,
		},
		DeleteSession204:           captureGoldenJSON(t, delRec, ""),
		PostDeleteUnknownSession:   captureGoldenJSON(t, postDelRec, ""),
		UnsupportedProtocolVersion: captureGoldenJSON(t, badVerRec, ""),
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(got); err != nil {
		t.Fatalf("marshal actual golden snapshot: %v", err)
	}
	gotBytes := buf.Bytes()

	goldenPath := filepath.Join("testdata", "streamable_http_2025_06_18.golden.json")
	wantBytes, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden fixture %s: %v", goldenPath, err)
	}
	if string(gotBytes) != string(wantBytes) {
		t.Fatalf("Streamable HTTP wire contract drifted from %s (%s)\n--- GOT ---\n%s\n--- WANT ---\n%s",
			goldenPath, firstLineDiff(string(gotBytes), string(wantBytes)), string(gotBytes), string(wantBytes))
	}
}
