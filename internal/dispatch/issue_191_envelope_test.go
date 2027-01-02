// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// TestIssue191FlatOperatorPayloadsWrappedInEnvelope proves all nine tools
// called out in eshu-mcp#191 (plus sibling flat-JSON endpoints) emit the
// canonical {data, truth, error} structuredContent envelope with truth=null
// and error=null instead of returning flat JSON, while preserving their
// human-readable summaries.
func TestIssue191FlatOperatorPayloadsWrappedInEnvelope(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool        string
		args        map[string]any
		body        string
		wantSummary string
		wantDataKey string
	}{
		{
			tool:        "get_hosted_readiness",
			args:        map[string]any{},
			body:        `{"state":"ready","checks":[{"name":"db","ok":true}]}`,
			wantSummary: "hosted readiness: ready",
			wantDataKey: "state",
		},
		{
			tool:        "get_index_status",
			args:        map[string]any{},
			body:        `{"status":"healthy","reasons":["all caught up"]}`,
			wantSummary: "index status: healthy — all caught up",
			wantDataKey: "status",
		},
		{
			tool:        "get_ingester_status",
			args:        map[string]any{"ingester": "git"},
			body:        `{"ingester":"git","health":{"state":"healthy","reasons":["fresh"]}}`,
			wantSummary: "ingester git: healthy — fresh",
			wantDataKey: "ingester",
		},
		{
			tool:        "get_operator_control_plane",
			args:        map[string]any{},
			body:        `{"queue_depth":0,"collectors":[]}`,
			wantSummary: "Eshu query completed.",
			wantDataKey: "queue_depth",
		},
		{
			tool:        "investigate_dead_code",
			args:        map[string]any{"repo_id": "repo:a"},
			body:        `{"repo_id":"repo:a","count":2,"candidates":[{"id":"c1"},{"id":"c2"}]}`,
			wantSummary: "Returned 2 result(s).",
			wantDataKey: "candidates",
		},
		{
			tool:        "list_changed_since_poisoned_links",
			args:        map[string]any{"limit": float64(10), "timeout_ms": float64(1000)},
			body:        `{"items":[],"count":0}`,
			wantSummary: "Returned 0 result(s).",
			wantDataKey: "items",
		},
		{
			tool:        "list_collectors",
			args:        map[string]any{},
			body:        `{"collectors":[{"id":"col-1"},{"id":"col-2"}]}`,
			wantSummary: "2 collector(s) registered",
			wantDataKey: "collectors",
		},
		{
			tool:        "list_dead_letter_work_items",
			args:        map[string]any{"limit": float64(10), "timeout_ms": float64(1000)},
			body:        `{"items":[],"count":0}`,
			wantSummary: "Returned 0 result(s).",
			wantDataKey: "items",
		},
		{
			tool:        "list_ingesters",
			args:        map[string]any{},
			body:        `{"ingesters":[{"name":"repository"}]}`,
			wantSummary: "1 ingester(s) registered",
			wantDataKey: "ingesters",
		},
	}

	for _, tc := range cases {
		for _, mode := range []resultshape.Mode{resultshape.Dual, resultshape.Structured} {
			t.Run(tc.tool+"_"+string(mode), func(t *testing.T) {
				t.Parallel()

				stub := &stubCore{t: t, status: http.StatusOK, body: tc.body}
				srv := httptest.NewServer(http.HandlerFunc(stub.handler))
				t.Cleanup(srv.Close)

				ctx := resultshape.WithOverride(context.Background(), mode)
				res, err := Dispatch(ctx, testClient(t, srv.URL), tc.tool, tc.args, "", nil, DefaultOptions())
				if err != nil {
					t.Fatalf("Dispatch(%s) error = %v", tc.tool, err)
				}
				if res.IsError {
					t.Fatalf("Dispatch(%s) IsError = true: %+v", tc.tool, res.Envelope)
				}
				if res.Envelope == nil {
					t.Fatalf("Dispatch(%s) Envelope = nil, want canonical {data, truth, error}", tc.tool)
				}
				rendered := RenderToolResult(tc.tool, res)
				rawSC, err := json.Marshal(rendered.StructuredContent)
				if err != nil {
					t.Fatalf("marshal structuredContent: %v", err)
				}
				var sc map[string]any
				if err := json.Unmarshal(rawSC, &sc); err != nil {
					t.Fatalf("unmarshal structuredContent: %v", err)
				}
				for _, key := range []string{"data", "truth", "error"} {
					if _, present := sc[key]; !present {
						t.Errorf("%s structuredContent missing key %q: %s", tc.tool, key, rawSC)
					}
				}
				if sc["truth"] != nil {
					t.Errorf("%s structuredContent.truth = %#v, want nil (no fabricated truth)", tc.tool, sc["truth"])
				}
				if sc["error"] != nil {
					t.Errorf("%s structuredContent.error = %#v, want nil", tc.tool, sc["error"])
				}
				dataObj, ok := sc["data"].(map[string]any)
				if !ok {
					t.Fatalf("%s structuredContent.data = %T, want object", tc.tool, sc["data"])
				}
				if _, ok := dataObj[tc.wantDataKey]; !ok {
					t.Errorf("%s structuredContent.data missing key %q: %#v", tc.tool, tc.wantDataKey, dataObj)
				}
				if len(rendered.Content) == 0 || rendered.Content[0].Text != tc.wantSummary {
					t.Errorf("%s summary = %q, want %q", tc.tool, rendered.Content[0].Text, tc.wantSummary)
				}
				if mode == resultshape.Dual {
					if len(rendered.Content) != 2 || rendered.Content[1].Resource == nil || rendered.Content[1].Resource.MimeType != "application/eshu.envelope+json" {
						t.Errorf("%s dual content = %+v, want text + application/eshu.envelope+json resource", tc.tool, rendered.Content)
					}
				}
			})
		}
	}
}

// TestIssue191FlatInvestigateDeadCodeTrimsToBudget proves a wrapped flat
// investigate_dead_code payload is eligible for dossier budget trimming.
func TestIssue191FlatInvestigateDeadCodeTrimsToBudget(t *testing.T) {
	t.Parallel()

	payload, err := json.Marshal(map[string]any{
		"repo_id": "repo:big",
		"candidate_buckets": map[string]any{
			"active":    makeHandleRows("dead", 80, 700),
			"ambiguous": makeHandleRows("amb", 40, 700),
		},
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	stub := &stubCore{t: t, status: http.StatusOK, body: string(payload)}
	srv := httptest.NewServer(http.HandlerFunc(stub.handler))
	t.Cleanup(srv.Close)

	ctx := resultshape.WithOverride(context.Background(), resultshape.Structured)
	res, err := Dispatch(ctx, testClient(t, srv.URL), "investigate_dead_code", map[string]any{"repo_id": "repo:big"}, "", nil, DefaultOptions())
	if err != nil {
		t.Fatalf("Dispatch error = %v", err)
	}
	if res.IsError {
		t.Fatalf("expected trimmed success, got error: %+v", res.Envelope)
	}
	wire := renderedSizeFor(t, "investigate_dead_code", res)
	if wire > defaultToolResponseByteBudget {
		t.Fatalf("wire bytes = %d > %d", wire, defaultToolResponseByteBudget)
	}
	data := mustMap(t, res.Envelope.Data, "data")
	if data["truncated"] != true || data["budget_trimmed"] == nil {
		t.Errorf("missing honest truncation metadata: keys=%v", data)
	}
}

// TestIssue191RepoContextHandlesRecoveryHintAndLowerBound proves that when
// get_repo_context already uses evidence_detail=handles (explicitly or by MCP
// default), over-budget recovery guidance does not tell callers to pass
// evidence_detail=handles, and raw read-cap errors mark response_bytes as a
// lower bound ("at least 262145 bytes").

// TestIssue191KubernetesTopologyForwardsLimit proves get_kubernetes_topology
// forwards a caller's valid limit instead of silently dropping it to core's 25.
func TestIssue191KubernetesTopologyForwardsLimit(t *testing.T) {
	t.Parallel()

	stub := &stubCore{t: t, status: http.StatusOK, body: `{"data":{"section_limit":50,"pagination":{"limit":50}},"truth":null,"error":null}`}
	srv := httptest.NewServer(http.HandlerFunc(stub.handler))
	t.Cleanup(srv.Close)

	res, err := Dispatch(context.Background(), testClient(t, srv.URL), "get_kubernetes_topology", map[string]any{
		"object_id":  "apps/v1/Deployment/prod/web",
		"cluster_id": "eks-prod",
		"limit":      float64(50),
	}, "", nil, DefaultOptions())
	if err != nil || res.IsError {
		t.Fatalf("Dispatch(get_kubernetes_topology) = (%+v, %v)", res, err)
	}
	if stub.seenQuery != "cluster_id=eks-prod&limit=50" {
		t.Errorf("core query = %q, want cluster_id=eks-prod&limit=50", stub.seenQuery)
	}
}
