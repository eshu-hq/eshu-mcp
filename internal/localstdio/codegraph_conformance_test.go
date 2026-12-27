// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localstdio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract/codegraph"
)

func TestLocalCodegraphToolSchemasMatchWirecontractEmbeddedSchemas(t *testing.T) {
	t.Parallel()

	cases := []struct {
		tool       string
		schema     []byte
		hostedOnly map[string]bool
	}{
		{
			tool:   ToolDetectChanges,
			schema: codegraph.DetectChangesSchemaJSON(),
			hostedOnly: map[string]bool{
				"repo_id":       true,
				"commit_range":  true,
				"changed_files": true,
			},
		},
		{
			tool:   ToolGetRepoMap,
			schema: codegraph.GetRepoMapSchemaJSON(),
			hostedOnly: map[string]bool{
				"repo_id": true,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			root := mustParseEmbeddedSchema(t, tc.schema)
			reqDef := mustSchemaDef(t, root, "request")
			reqProps, ok := reqDef["properties"].(map[string]any)
			if !ok {
				t.Fatalf("%s schema missing $defs.request.properties", tc.tool)
			}

			localDef, ok := LookupTool(tc.tool)
			if !ok {
				t.Fatalf("localstdio catalog missing %q", tc.tool)
			}
			localSchema := normalizeSchemaJSON(t, localDef.InputSchema)
			localProps, ok := localSchema["properties"].(map[string]any)
			if !ok {
				t.Fatalf("local %s schema missing properties", tc.tool)
			}

			// Schema-level conformance: additionalProperties and required (excluding hosted-only selectors).
			if !reflect.DeepEqual(localSchema["additionalProperties"], reqDef["additionalProperties"]) {
				t.Errorf("%s.additionalProperties = %#v, want wirecontract %#v", tc.tool, localSchema["additionalProperties"], reqDef["additionalProperties"])
			}
			localReq := toStringSlice(t, localSchema["required"])
			contractReq := toStringSlice(t, reqDef["required"])
			var expectedLocalReq []string
			for _, r := range contractReq {
				if !tc.hostedOnly[r] {
					expectedLocalReq = append(expectedLocalReq, r)
				}
			}
			if !slices.Equal(localReq, expectedLocalReq) {
				t.Errorf("%s.required = %v, want contract non-hosted required %v", tc.tool, localReq, expectedLocalReq)
			}

			// Contract -> Local direction: every wirecontract request property must either be
			// explicitly classified as hosted-only or exposed in the local schema.
			for propName := range reqProps {
				if tc.hostedOnly[propName] {
					if _, existsLocally := localProps[propName]; existsLocally {
						t.Errorf("%s hosted-only property %q unexpectedly exposed in local schema", tc.tool, propName)
					}
					continue
				}
				if _, existsLocally := localProps[propName]; !existsLocally {
					t.Errorf("%s wirecontract property %q missing from local schema (add locally or classify hosted-only)", tc.tool, propName)
				}
			}

			// Local -> Contract direction: every local property must match all conformance keywords.
			for propName, rawLocalProp := range localProps {
				rawContractProp, exists := reqProps[propName]
				if !exists {
					t.Errorf("%s local property %q missing from wirecontract/codegraph schema", tc.tool, propName)
					continue
				}
				localProp, ok := rawLocalProp.(map[string]any)
				if !ok {
					t.Fatalf("%s.%s local prop not map: %T", tc.tool, propName, rawLocalProp)
				}
				contractProp, ok := rawContractProp.(map[string]any)
				if !ok {
					t.Fatalf("%s.%s wirecontract prop not map: %T", tc.tool, propName, rawContractProp)
				}
				for _, key := range []string{"type", "default", "minimum", "maximum", "maxItems", "enum", "const", "additionalProperties", "items"} {
					if !reflect.DeepEqual(localProp[key], contractProp[key]) {
						t.Errorf("%s.%s.%s = %#v, want wirecontract %#v", tc.tool, propName, key, localProp[key], contractProp[key])
					}
				}
			}
		})
	}
}

func mustSchemaDef(t *testing.T, root map[string]any, name string) map[string]any {
	t.Helper()
	defs, ok := root["$defs"].(map[string]any)
	if !ok {
		t.Fatalf("schema missing $defs")
	}
	def, ok := defs[name].(map[string]any)
	if !ok {
		t.Fatalf("schema missing $defs.%s", name)
	}
	return def
}

func TestLocalCodegraphResponsesConformToEmbeddedDraft202012Schemas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dcSchema := mustParseEmbeddedSchema(t, codegraph.DetectChangesSchemaJSON())
	dcRespDef := mustSchemaDef(t, dcSchema, "response")
	rmSchema := mustParseEmbeddedSchema(t, codegraph.GetRepoMapSchemaJSON())
	rmRespDef := mustSchemaDef(t, rmSchema, "response")

	sym := localsqlite.SymbolRecord{
		UID: "pkg/core/core.go:function:Compute", Path: "pkg/core/core.go", Name: "Compute",
		Qualified: "pkg/core.Compute", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorSCIP,
		Exported: true, StartLine: 10, EndLine: 25, ModulePath: "pkg/core",
	}
	caller := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/api/handler.ts:function:Handle", Path: "pkg/api/handler.ts", Name: "Handle",
			Qualified: "pkg/api.Handle", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter,
			Exported: true, StartLine: 1, EndLine: 15, ModulePath: "pkg/api",
		},
		Depth: 1, ResolutionMethod: localsqlite.ResolutionSCIP, CallLine: 7, AllHopsSCIP: true,
	}
	testCaller := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/core/core_test.go:function:TestCompute", Path: "pkg/core/core_test.go", Name: "TestCompute",
			Qualified: "pkg/core.TestCompute", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
			IsTest: true, StartLine: 1, EndLine: 12, ModulePath: "pkg/core",
		},
		Depth: 1, ResolutionMethod: localsqlite.ResolutionSameFile, CallLine: 4,
	}

	hubs := make([]localsqlite.HubRecord, 40)
	for i := range hubs {
		hubs[i] = localsqlite.HubRecord{
			Symbol: localsqlite.SymbolRecord{
				UID: fmt.Sprintf("pkg/m%02d/f.go:function:Fn%02d", i, i), Path: fmt.Sprintf("pkg/m%02d/f.go", i),
				Name: fmt.Sprintf("Fn%02d", i), Qualified: fmt.Sprintf("pkg/m%02d.Fn%02d", i, i),
				Kind: "function", Language: "go", Extractor: localsqlite.ExtractorSCIP,
				Exported: true, StartLine: 1 + i, EndLine: 20 + i, ModulePath: fmt.Sprintf("pkg/m%02d", i),
			},
			InDegree: 50 - i, OutCount: 2,
		}
	}
	clusters := make([]localsqlite.ModuleCluster, 20)
	for i := range clusters {
		clusters[i] = localsqlite.ModuleCluster{
			ModulePath: fmt.Sprintf("pkg/m%02d", i), FileCount: 3, SymbolCount: 15,
			Languages: []string{"go"}, TopSymbols: []string{"Fn00"}, IncomingRefs: 20 - i,
		}
	}

	reader := &schemaTestReader{
		worktreeRoot: "/repo",
		status: localsqlite.IndexStatus{
			Store: codegraph.StoreSQLite, WorktreeRoot: "/repo", FileCount: 60, NodeCount: 300, EdgeCount: 400,
			Languages: []string{"go", "typescript"}, Extractors: []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter, localsqlite.ExtractorSCIP},
			AllFilesSCIPCovered: true,
		},
		freshness: localsqlite.FreshnessReport{State: "fresh"},
		symbols:   []localsqlite.SymbolRecord{sym},
		callers:   map[string][]localsqlite.TraversalHit{sym.UID: {caller, testCaller}},
		hubs:      hubs,
		clusters:  clusters,
	}
	gitRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("diff --git a/pkg/core/core.go b/pkg/core/core.go\n--- a/pkg/core/core.go\n+++ a/pkg/core/core.go\n@@ -12,1 +12,2 @@\n"), nil
	}

	svc := localquery.NewService(reader, localquery.WithGitRunner(gitRunner), localquery.WithGoASTExactProven(true))
	srv := NewServer(svc, WithSurface(SurfaceFull), WithLogger(slog.New(slog.NewJSONHandler(io.Discard, nil))))

	callTool := func(name string, args map[string]any) map[string]any {
		t.Helper()
		reqLine := mustMarshalJSON(t, JSONRPCRequest{
			JSONRPC: JSONRPCVersion,
			ID:      json.RawMessage("1"),
			Method:  "tools/call",
			Params:  mustMarshalRaw(t, ToolsCallParams{Name: name, Arguments: args}),
		})
		var out bytes.Buffer
		if err := srv.ServeStdio(ctx, bytes.NewReader(append(reqLine, '\n')), &out); err != nil {
			t.Fatalf("ServeStdio(%s) error = %v", name, err)
		}
		var resp JSONRPCResponse
		if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
			t.Fatalf("Unmarshal(%s) error = %v", name, err)
		}
		if resp.Error != nil {
			t.Fatalf("transport error(%s): %+v", name, resp.Error)
		}
		resMap, ok := resp.Result.(map[string]any)
		if !ok {
			t.Fatalf("result(%s) not map: %T", name, resp.Result)
		}
		if isErr, ok := resMap["isError"].(bool); ok && isErr {
			t.Fatalf("tool %s returned isError=true: %+v", name, resMap)
		}
		sc, ok := resMap["structuredContent"].(map[string]any)
		if !ok {
			t.Fatalf("structuredContent(%s) not map: %T", name, resMap["structuredContent"])
		}
		return sc
	}

	// Validate detect_changes envelope against Draft 2020-12 schema and Go validators.
	dcSC := callTool(ToolDetectChanges, map[string]any{"base_ref": "HEAD"})
	if err := validateAgainstDraft202012Schema(dcSchema, dcRespDef, dcSC, "$"); err != nil {
		t.Fatalf("detect_changes failed Draft 2020-12 schema validation: %v", err)
	}

	// Validate get_repo_map (budget-trimmed <= 6000 bytes) against Draft 2020-12 schema.
	rmSC := callTool(ToolGetRepoMap, map[string]any{"max_hubs": 40, "max_clusters": 20})
	if err := validateAgainstDraft202012Schema(rmSchema, rmRespDef, rmSC, "$"); err != nil {
		t.Fatalf("get_repo_map failed Draft 2020-12 schema validation: %v", err)
	}

	// Negative proof: Draft 2020-12 validator must reject contract violations.
	badDC := normalizeSchemaJSON(t, dcSC)
	badDCTruth, ok := badDC["truth"].(map[string]any)
	if !ok {
		t.Fatalf("detect_changes truth not map: %T", badDC["truth"])
	}
	badDCTruth["level"] = "exact"
	if err := validateAgainstDraft202012Schema(dcSchema, dcRespDef, badDC, "$"); err == nil {
		t.Fatal("Draft 2020-12 validator accepted truth.level=exact on local sqlite detect_changes")
	}

	badRM := normalizeSchemaJSON(t, rmSC)
	badRMTruth, ok := badRM["truth"].(map[string]any)
	if !ok {
		t.Fatalf("get_repo_map truth not map: %T", badRM["truth"])
	}
	badRMTruth["backend"] = "neo4j"
	if err := validateAgainstDraft202012Schema(rmSchema, rmRespDef, badRM, "$"); err == nil {
		t.Fatal("Draft 2020-12 validator accepted truth.backend=neo4j on local sqlite get_repo_map")
	}
}
