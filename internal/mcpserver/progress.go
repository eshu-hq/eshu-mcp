// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// defaultProgressInterval is the threshold after which a long-running
// tools/call emits notifications/progress keepalive frames when the caller
// supplies _meta.progressToken and supports SSE streaming.
const defaultProgressInterval = 1500 * time.Millisecond

// WithProgressInterval overrides the notifications/progress keepalive threshold
// and interval. Values <= 0 keep the default (1500ms).
func WithProgressInterval(interval time.Duration) ServerOption {
	return func(s *Server) {
		if interval > 0 {
			s.progressInterval = interval
		}
	}
}

func (s *Server) effectiveProgressInterval() time.Duration {
	if s.progressInterval <= 0 {
		return defaultProgressInterval
	}
	return s.progressInterval
}

type progressNotification struct {
	JSONRPC string                     `json:"jsonrpc"`
	Method  string                     `json:"method"`
	Params  progressNotificationParams `json:"params"`
}

type progressNotificationParams struct {
	ProgressToken any    `json:"progressToken"`
	Progress      int    `json:"progress"`
	Message       string `json:"message,omitempty"`
}

// extractProgressTarget inspects raw tools/call params for a valid MCP
// _meta.progressToken (non-empty string or JSON number) and returns the token
// alongside the bounded tool name for keepalive messages.
func extractProgressTarget(rawParams json.RawMessage) (token any, toolName string, ok bool) {
	if len(rawParams) == 0 {
		return nil, "", false
	}
	var params mcpToolCallParams
	if err := json.Unmarshal(rawParams, &params); err != nil || params.Meta == nil {
		return nil, "", false
	}
	rawToken := bytes.TrimSpace(params.Meta.ProgressToken)
	if len(rawToken) == 0 || bytes.Equal(rawToken, []byte("null")) {
		return nil, "", false
	}
	dec := json.NewDecoder(bytes.NewReader(rawToken))
	dec.UseNumber()
	var decoded any
	if err := dec.Decode(&decoded); err != nil {
		return nil, "", false
	}
	switch v := decoded.(type) {
	case string:
		if v == "" {
			return nil, "", false
		}
		return v, sanitizeClientInfoValue(params.Name), true
	case json.Number:
		return v, sanitizeClientInfoValue(params.Name), true
	default:
		return nil, "", false
	}
}

func marshalProgressNotification(token any, step int, toolName string) ([]byte, error) {
	msg := "query in progress"
	if toolName != "" {
		msg = fmt.Sprintf("%s in progress", toolName)
	}
	return json.Marshal(progressNotification{
		JSONRPC: "2.0",
		Method:  "notifications/progress",
		Params: progressNotificationParams{
			ProgressToken: token,
			Progress:      step,
			Message:       msg,
		},
	})
}

func startStreamableSSEHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
}

func writeSSEDataFrame(w http.ResponseWriter, flusher http.Flusher, payload []byte) error {
	// #nosec G705 -- SSE text/event-stream JSON-RPC frame, never rendered as HTML.
	if _, err := fmt.Fprintf(w, "event: message\ndata: %s\n\n", payload); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// serveStreamableWithProgress executes a tools/call over POST /mcp while
// owning the http.ResponseWriter exclusively on the request goroutine. If the
// tool completes before the first progress tick, the response is written as
// standard application/json with zero progress frames; if it exceeds the
// threshold, the response upgrades to text/event-stream, emits monotonic
// notifications/progress frames, and ends with the final JSON-RPC response.
// Request context cancellation or a write failure immediately cancels upstream
// dispatch and waits for the worker goroutine to exit cleanly.
func (s *Server) serveStreamableWithProgress(
	w http.ResponseWriter,
	flusher http.Flusher,
	ctx context.Context,
	req *jsonrpcRequest,
	authHeader string,
	token any,
	toolName string,
) {
	callCtx, cancelCall := context.WithCancel(ctx)
	defer cancelCall()

	resultCh := make(chan *jsonrpcResponse, 1)
	go func() {
		resultCh <- s.handleMessage(callCtx, req, authHeader)
	}()

	ticker := time.NewTicker(s.effectiveProgressInterval())
	defer ticker.Stop()

	streamed := false
	step := 0

	finish := func(resp *jsonrpcResponse) {
		if resp == nil {
			if !streamed {
				w.WriteHeader(http.StatusAccepted)
			}
			return
		}
		if !streamed {
			writeJSONRPCResponse(w, resp)
			return
		}
		encoded, err := json.Marshal(resp)
		if err != nil {
			return
		}
		if err := writeSSEDataFrame(w, flusher, encoded); err != nil {
			return
		}
	}

	for {
		select {
		case resp := <-resultCh:
			finish(resp)
			return
		case <-callCtx.Done():
			cancelCall()
			<-resultCh
			return
		case <-ticker.C:
			select {
			case resp := <-resultCh:
				finish(resp)
				return
			default:
			}
			step++
			encoded, err := marshalProgressNotification(token, step, toolName)
			if err != nil {
				continue
			}
			if !streamed {
				streamed = true
				startStreamableSSEHeaders(w)
			}
			if err := writeSSEDataFrame(w, flusher, encoded); err != nil {
				cancelCall()
				<-resultCh
				return
			}
		}
	}
}

// runSSEMessageWithProgress runs an SSE-linked tools/call while pushing
// notifications/progress frames onto the active 2024-11-05 SSE session whenever
// execution exceeds the progress threshold. Closing the SSE stream or
// cancelling the POST context immediately cancels upstream dispatch.
func (s *Server) runSSEMessageWithProgress(
	ctx context.Context,
	sess *sseSession,
	req *jsonrpcRequest,
	authHeader string,
	token any,
	toolName string,
) (*jsonrpcResponse, bool) {
	callCtx, cancelCall := context.WithCancel(ctx)
	defer cancelCall()

	resultCh := make(chan *jsonrpcResponse, 1)
	go func() {
		resultCh <- s.handleMessage(callCtx, req, authHeader)
	}()

	ticker := time.NewTicker(s.effectiveProgressInterval())
	defer ticker.Stop()

	step := 0
	for {
		select {
		case resp := <-resultCh:
			return resp, true
		case <-callCtx.Done():
			cancelCall()
			<-resultCh
			return nil, false
		case <-sess.done:
			cancelCall()
			<-resultCh
			return nil, false
		case <-ticker.C:
			select {
			case resp := <-resultCh:
				return resp, true
			default:
			}
			step++
			encoded, err := marshalProgressNotification(token, step, toolName)
			if err != nil {
				continue
			}
			if !sess.send(encoded) && sess.isClosed() {
				cancelCall()
				<-resultCh
				return nil, false
			}
		}
	}
}
