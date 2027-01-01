// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

func TestRulePackRoutes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		wantPath   string
		wantQuery  map[string]string
	}{
		{
			name: "list defaults omit filters", tool: "list_rule_packs", args: map[string]any{},
			wantPath: "/api/v0/rule-packs", wantQuery: map[string]string{"limit": "100", "offset": "0"},
		},
		{
			name: "list omits blank filters", tool: "list_rule_packs",
			args:     map[string]any{"source": "  ", "domain": "", "status": "\t"},
			wantPath: "/api/v0/rule-packs", wantQuery: map[string]string{"limit": "100", "offset": "0"},
		},
		{
			name: "list trims and forwards filters", tool: "list_rule_packs",
			args: map[string]any{
				"limit": float64(25), "offset": float64(50),
				"source": " external ", "domain": " rp_s3_logs_to ", "status": " decommissioned ",
			},
			wantPath: "/api/v0/rule-packs",
			wantQuery: map[string]string{
				"limit": "25", "offset": "50", "source": "external", "domain": "rp_s3_logs_to", "status": "decommissioned",
			},
		},
		{
			name: "describe trims the name", tool: "describe_rule_pack",
			args: map[string]any{"name": "  s3_logs_to "}, wantPath: "/api/v0/rule-packs/s3_logs_to",
		},
		{
			name: "describe escapes the name", tool: "describe_rule_pack",
			args: map[string]any{"name": "../admin?x=1#a b"}, wantPath: "/api/v0/rule-packs/..%2Fadmin%3Fx=1%23a%20b",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req, err := ResolveRoute(tc.tool, tc.args)
			if err != nil {
				t.Fatalf("ResolveRoute() error = %v", err)
			}
			if req.Method != "GET" || req.Path != tc.wantPath || req.Body != nil {
				t.Errorf("route = %s %s body=%v, want GET %s without a body", req.Method, req.Path, req.Body, tc.wantPath)
			}
			if !maps.Equal(req.Query, tc.wantQuery) {
				t.Errorf("query = %v, want %v", req.Query, tc.wantQuery)
			}
		})
	}

	for _, args := range []map[string]any{nil, {}, {"name": " \t "}, {"name": 7}} {
		_, err := ResolveRoute("describe_rule_pack", args)
		var missing *routecontract.MissingSelectorError
		if !errors.As(err, &missing) {
			t.Errorf("ResolveRoute(describe_rule_pack, %v) error = %v, want *MissingSelectorError", args, err)
			continue
		}
		if missing.Tool != "describe_rule_pack" || len(missing.Fields) != 1 || missing.Fields[0] != "name" || missing.Message != "name is required" {
			t.Errorf("MissingSelectorError = %+v, want tool describe_rule_pack, fields [name], message %q", missing, "name is required")
		}
	}
}

// TestRulePackDispatch runs both tools against a stub core: fields projection
// keeps paging, an over-budget list pages by offset, and the rendered text is
// the rule-pack summary.
func TestRulePackDispatch(t *testing.T) {
	t.Parallel()

	rows := make([]any, 0, 40)
	for i := range 40 {
		rows = append(rows, map[string]any{
			"name": fmt.Sprintf("pack_%02d", i), "version": "1.0.0", "status": "active",
			"description": strings.Repeat("d", 3000),
		})
	}
	raw, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"rule_packs": rows, "count": 40, "total_count": 90, "limit": 40, "offset": 0,
			"truncated": true, "next_offset": 40,
		},
		"truth": freshTruth(), "error": nil,
	})
	if err != nil {
		t.Fatalf("marshal list body: %v", err)
	}

	t.Run("fields projection", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{t: t, status: 200, body: string(raw)}
		res, err := dispatchAgainstStub(t, stub, "list_rule_packs",
			map[string]any{"limit": float64(40), "fields": []any{"name", "version"}}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch() = (%+v, %v), want success", res, err)
		}
		if stub.seenMethod != "GET" || stub.seenPath != "/api/v0/rule-packs" || stub.seenQuery != "limit=40&offset=0" {
			t.Errorf("core saw %s %s?%s", stub.seenMethod, stub.seenPath, stub.seenQuery)
		}
		data := mustMap(t, res.Envelope.Data, "data")
		packs := mustSlice(t, data["rule_packs"], "rule_packs")
		if first := mustMap(t, packs[0], "rule_packs[0]"); len(packs) != 40 || len(first) != 2 || first["name"] != "pack_00" {
			t.Errorf("projected rows = %d, first = %v, want 40 rows of name and version", len(packs), first)
		}
		if data["total_count"] != float64(90) || data["next_offset"] != float64(40) {
			t.Errorf("projection dropped paging state: %v", data)
		}
	})

	t.Run("budget page", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{t: t, status: 200, body: string(raw)}
		res, err := dispatchAgainstStub(t, stub, "list_rule_packs", map[string]any{"limit": float64(40)}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch() = (%+v, %v), want a budget page", res, err)
		}
		kept := len(mustSlice(t, mustMap(t, res.Envelope.Data, "data")["rule_packs"], "rule_packs"))
		if kept == 0 || kept >= 40 {
			t.Fatalf("budget page kept %d of 40 rows, want a shorter page", kept)
		}
		got := summarizeToolText("list_rule_packs", res.Envelope)
		if want := fmt.Sprintf("Returned %d of 90 rule pack(s); truncated, pass offset=%d for the next page", kept, kept); !strings.Contains(got, want) {
			t.Errorf("summary = %q, want %q", got, want)
		}
	})

	t.Run("describe escapes on the wire", func(t *testing.T) {
		t.Parallel()
		stub := &stubCore{t: t, status: 200, body: `{"data":{"name":"a/b","version":"2.0.0","status":"active"},"truth":null,"error":null}`}
		res, err := dispatchAgainstStub(t, stub, "describe_rule_pack", map[string]any{"name": "a/b"}, "", DefaultOptions())
		if err != nil || res.IsError {
			t.Fatalf("Dispatch() = (%+v, %v), want success", res, err)
		}
		if stub.seenEscapedPath != "/api/v0/rule-packs/a%2Fb" {
			t.Errorf("escaped path = %q, want /api/v0/rule-packs/a%%2Fb", stub.seenEscapedPath)
		}
		if got := RenderToolResult("describe_rule_pack", res).Content[0].Text; got != "Rule pack a/b@2.0.0; status active." {
			t.Errorf("rendered text = %q", got)
		}
	})
}

func TestSummarizeRulePacksList(t *testing.T) {
	t.Parallel()

	pack := func(name, version, status string) map[string]any {
		return map[string]any{"name": name, "version": version, "status": status}
	}
	for _, tc := range []struct {
		name string
		data map[string]any
		want string
	}{
		{"nil data", nil, ""},
		{"no rule_packs key", map[string]any{"count": float64(3)}, ""},
		{
			"empty page",
			map[string]any{"rule_packs": []any{}, "count": float64(0), "total_count": float64(0), "truncated": false, "next_offset": nil},
			"Returned 0 of 0 rule pack(s).",
		},
		{
			"complete page",
			map[string]any{"rule_packs": []any{pack("b", "1.0.0", "active"), pack("a", "", "decommissioned")}, "total_count": float64(2)},
			"Returned 2 of 2 rule pack(s); packs: b@1.0.0 (active), a (decommissioned).",
		},
		{
			"truncated page",
			map[string]any{
				"rule_packs":  []any{pack("a", "1", "active"), pack("b", "1", ""), pack("c", "1", "active"), pack("d", "1", "active"), pack("e", "1", "active")},
				"total_count": float64(12), "truncated": true, "next_offset": float64(5),
			},
			"Returned 5 of 12 rule pack(s); truncated, pass offset=5 for the next page; packs: a@1 (active), b@1, c@1 (active) (+2 more).",
		},
		{
			"pagination block only",
			map[string]any{"rule_packs": []any{pack("a", "1", "active")}, "pagination": map[string]any{"total_count": float64(4), "has_more": true}},
			"Returned 1 of 4 rule pack(s); truncated; packs: a@1 (active).",
		},
		{
			"rows without names",
			map[string]any{"rule_packs": []any{map[string]any{"domain": "d"}}},
			"Returned 1 rule pack(s).",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := summarizeRulePacksList(tc.data); got != tc.want {
				t.Errorf("summary = %q\nwant      %q", got, tc.want)
			}
		})
	}
}

func TestSummarizeRulePackDetail(t *testing.T) {
	t.Parallel()

	digest := "sha256:" + strings.Repeat("0123456789abcdef", 4)
	for _, tc := range []struct {
		name string
		data map[string]any
		want string
	}{
		{"nil data", nil, ""},
		{"no name", map[string]any{"status": "active"}, ""},
		{"name only", map[string]any{"name": "s3_logs_to"}, "Rule pack s3_logs_to."},
		{
			"full detail",
			map[string]any{
				"name": "s3_logs_to", "version": "1.2.0", "status": "active", "domain": "rp_s3_logs_to", "source": "bundled",
				"pack_digest": digest, "inputs": []any{"left", "right"},
				"grants":          map[string]any{"edge_types": []any{"LOGS_TO"}, "labels": []any{"CloudResource", "S3Bucket"}},
				"granted_outputs": []any{"ignored when grants is present"},
				"rule_count":      float64(4), "rules": []any{},
				"decision_counts": map[string]any{"rejected": float64(2), "admitted": float64(9)},
			},
			"Rule pack s3_logs_to@1.2.0; status active; domain rp_s3_logs_to; source bundled; digest sha256:0123456789ab; " +
				"2 input(s), 3 grant(s), 4 rule(s); decisions: admitted 9, rejected 2.",
		},
		{
			"fallback count fields",
			map[string]any{
				"name": "p", "pack_digest": "abc", "granted_outputs": []any{"LOGS_TO"}, "rules": []any{1, 2},
				"inputs": map[string]any{"left": map[string]any{}, "right": map[string]any{}}, "decision_counts": []any{},
			},
			"Rule pack p; digest abc; 2 input(s), 1 grant(s), 2 rule(s).",
		},
		{
			"array decision counts with label and count rows",
			map[string]any{
				"name": "p",
				"decision_counts": []any{
					map[string]any{"decision": "rejected", "count": float64(2)},
					map[string]any{"state": "admitted", "count": float64(7)},
				},
			},
			"Rule pack p; decisions: admitted 7, rejected 2.",
		},
		{
			"array decision counts opaque fallback",
			map[string]any{
				"name":            "p",
				"decision_counts": []any{"admitted", "rejected"},
			},
			"Rule pack p; decisions: 2 entry(s).",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := summarizeRulePackDetail(tc.data); got != tc.want {
				t.Errorf("summary = %q\nwant      %q", got, tc.want)
			}
		})
	}
}

// TestRulePackSummaryWiringAndBounds proves both response forms reach the
// summarizers, and that oversized fields stay within the summary bound without
// losing the continuation hint.
func TestRulePackSummaryWiringAndBounds(t *testing.T) {
	t.Parallel()

	detail := map[string]any{"name": "p", "version": "1"}
	list := map[string]any{"rule_packs": []any{detail}}
	for tool, tc := range map[string]struct {
		data map[string]any
		want string
	}{
		"list_rule_packs":    {list, "Returned 1 rule pack(s); packs: p@1."},
		"describe_rule_pack": {detail, "Rule pack p@1."},
	} {
		if got := summarizeToolText(tool, envelopeWith(tc.data, nil)); got != tc.want {
			t.Errorf("summarizeToolText(%s) = %q, want %q", tool, got, tc.want)
		}
		if got := summarizePlainToolText(tool, tc.data); got != tc.want {
			t.Errorf("summarizePlainToolText(%s) = %q, want %q", tool, got, tc.want)
		}
	}

	long := strings.Repeat("z", 5000)
	huge := map[string]any{
		"name": long, "version": long, "status": long, "domain": long, "source": long, "pack_digest": long + ":" + long,
		"decision_counts": map[string]any{long: float64(1)},
	}
	if got := summarizeToolText("describe_rule_pack", envelopeWith(huge, freshTruth())); len(got) > maxSummaryLength {
		t.Errorf("detail summary is %d bytes, want at most %d", len(got), maxSummaryLength)
	}
	got := summarizeToolText("list_rule_packs", envelopeWith(map[string]any{
		"rule_packs": []any{huge, huge, huge, huge}, "truncated": true, "next_offset": float64(4),
	}, freshTruth()))
	if len(got) > maxSummaryLength || !strings.Contains(got, "pass offset=4 for the next page") {
		t.Errorf("list summary (%d bytes) = %q, want at most %d bytes with the offset=4 hint", len(got), got, maxSummaryLength)
	}
}
