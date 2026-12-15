// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package resultpage_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/resultpage"
)

func decode(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return out
}

func mustMarshalJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal(%T): %v", v, err)
	}
	return string(raw)
}

func TestCollection(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		data string
		want string
	}{
		"offset pagination mode":    {`{"findings":[{},{}],"pagination":{"mode":"offset","returned":2}}`, "findings"},
		"groups pagination mode":    {`{"groups":[{},{}],"count":2,"limit":50,"offset":0,"pagination":{"mode":"offset","returned":2}}`, "groups"},
		"rows pagination mode":      {`{"rows":[{},{}],"count":2,"limit":50,"offset":0,"pagination":{"mode":"offset","returned":2}}`, "rows"},
		"summaries pagination mode": {`{"summaries":[{},{}],"count":2,"limit":25,"offset":0,"pagination":{"mode":"offset","returned":2}}`, "summaries"},
		"collectors offset":         {`{"collectors":[{},{}],"count":2,"limit":100,"offset":0}`, "collectors"},
		"numeric offset and limit":  {`{"findings":[{},{}],"offset":0,"limit":5}`, "findings"},
		"count picks the rows":      {`{"findings":[{},{}],"services":[{},{},{}],"count":2,"offset":0,"limit":5}`, "findings"},
		"offset cursor object":      {`{"images":[{},{}],"count":2,"offset":0,"limit":2,"next_cursor":{"offset":2}}`, "images"},
		"cursor mode":               {`{"findings":[{},{}],"offset":0,"limit":5,"pagination":{"mode":"cursor"}}`, ""},
		"opaque next cursor":        {`{"findings":[{},{}],"offset":0,"limit":5,"next_cursor":"abc"}`, ""},
		"keyset next cursor":        {`{"findings":[{},{}],"offset":0,"limit":5,"next_cursor":{"after_id":"a"}}`, ""},
		"no offset paging":          {`{"findings":[{},{}]}`, ""},
		"two arrays match count":    {`{"findings":[{},{}],"results":[{},{}],"count":2,"offset":0,"limit":5}`, ""},
		"unlisted twin of count":    {`{"mystery":[{},{}],"services":[{},{}],"count":2,"offset":0,"limit":5}`, ""},
		"count matches no array":    {`{"findings":[{},{}],"count":40,"offset":0,"limit":5}`, ""},
		"two arrays and no count":   {`{"findings":[{},{}],"services":[{}],"offset":0,"limit":5}`, ""},
		"unlisted only array":       {`{"mystery":[{},{}],"offset":0,"limit":5}`, ""},
		"one row cannot be cut":     {`{"findings":[{}],"offset":0,"limit":5}`, ""},
	} {
		got, ok := resultpage.Collection(decode(t, tc.data))
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("%s: Collection() = (%q, %v), want %q", name, got, ok, tc.want)
		}
	}
}

func TestTrimKeepsOffsetPrefixAndLeavesInputUntouched(t *testing.T) {
	t.Parallel()

	raw := `{"findings":[{"i":0},{"i":1},{"i":2},{"i":3}],"count":4,"offset":10,"limit":4,"next_offset":14,
		"pagination":{"mode":"offset","returned":4,"has_more":true,"total_count":99,"next_args":{"offset":14},"suggested_rollup_tool":"count_x"}}`
	inData := decode(t, raw)
	out, ok := resultpage.Trim(resultpage.Input{
		Tool: "list_x", Collection: "findings", Data: inData, Budget: 100,
		Args: map[string]any{"offset": 10, "repo_id": "r"},
		Size: func(d map[string]any, _ int) int {
			rows, ok := d["findings"].([]any)
			if !ok {
				t.Errorf("findings = %T, want []any", d["findings"])
				return 0
			}
			return 40 * len(rows)
		},
	})
	if !ok || out.Returned != 2 || out.Available != 4 {
		t.Fatalf("Trim() = (%+v, %v), want 2 of 4", out, ok)
	}
	got := mustMarshalJSON(t, out.Data["pagination"])
	want := `{"budget_trimmed":true,"has_more":true,"mode":"offset","next_args":{"offset":12},"returned":2,"suggested_rollup_tool":"count_x","total_count":99}`
	if got != want {
		t.Errorf("pagination = %s, want %s", got, want)
	}
	if out.Data["next_offset"] != 12 || out.Data["count"] != 2 || out.Data["truncated"] != true {
		t.Errorf("next_offset/count/truncated = %v/%v/%v", out.Data["next_offset"], out.Data["count"], out.Data["truncated"])
	}
	hints := mustMarshalJSON(t, out.Data["response_hints"])
	if wantCall := `"recommended_next_calls":[{"arguments":{"offset":12,"repo_id":"r"},"tool":"list_x"}]`; !strings.Contains(hints, wantCall) {
		t.Errorf("response_hints = %s, want %s", hints, wantCall)
	}
	after := mustMarshalJSON(t, inData)
	before := mustMarshalJSON(t, decode(t, raw))
	if after != before {
		t.Error("Trim mutated its input")
	}
}

func TestAnnotate(t *testing.T) {
	t.Parallel()

	data := decode(t, `{"truncated":true,"pagination":{"suggested_rollup_tool":"count_x"}}`)
	got, ok := resultpage.Annotate(data)
	if !ok {
		t.Fatal("Annotate() = false for a truncated response")
	}
	hints, ok := got["response_hints"].(map[string]any)
	if !ok {
		t.Fatalf("response_hints = %T, want map[string]any", got["response_hints"])
	}
	if hints["fields_hint"] == nil || hints["suggested_rollup_tool"] != "count_x" {
		t.Errorf("hints = %#v", hints)
	}
	if _, mutated := data["response_hints"]; mutated {
		t.Error("Annotate mutated its input")
	}
	if _, ok := resultpage.Annotate(decode(t, `{"truncated":false}`)); ok {
		t.Error("Annotate() added hints to a complete response")
	}
}
