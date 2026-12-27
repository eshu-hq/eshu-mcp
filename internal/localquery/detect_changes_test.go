// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestParseUnifiedDiffAndUntracked(t *testing.T) {
	t.Parallel()

	rawDiff := strings.Join([]string{
		`diff --git a/pkg/core/core.go b/pkg/core/core.go`,
		`--- a/pkg/core/core.go`,
		`+++ b/pkg/core/core.go`,
		`@@ -10,2 +10,3 @@ func Compute()`,
		`@@ -13,0 +13,2 @@`,
		`@@ -30 +32 @@`,
		`diff --git "a/dir with space/a.go" "b/dir with space/a.go"`,
		`new file mode 100644`,
		`--- /dev/null`,
		`+++ "b/dir with space/a.go"`,
		`@@ -0,0 +1,5 @@`,
		`diff --git a/old.go b/old.go`,
		`deleted file mode 100644`,
		`--- a/old.go`,
		`+++ /dev/null`,
		`@@ -1,4 +0,0 @@`,
		`diff --git a/before.go b/after.go`,
		`rename from before.go`,
		`rename to after.go`,
		`@@ -5,1 +5,1 @@`,
	}, "\n") + "\n"

	files := ParseUnifiedDiff([]byte(rawDiff))
	if len(files) != 4 {
		t.Fatalf("ParseUnifiedDiff len = %d, want 4: %+v", len(files), files)
	}
	byPath := make(map[string]ChangedFile, len(files))
	for _, f := range files {
		byPath[f.Path] = f
	}
	if byPath["pkg/core/core.go"].Status != "modified" || len(byPath["pkg/core/core.go"].Ranges) != 2 {
		t.Fatalf("unexpected merged ranges for core.go: %+v", byPath["pkg/core/core.go"])
	}
	if byPath["dir with space/a.go"].Status != "added" {
		t.Fatalf("unexpected added file: %+v", byPath["dir with space/a.go"])
	}
	if byPath["old.go"].Status != "deleted" || len(byPath["old.go"].Ranges) != 1 || byPath["old.go"].Ranges[0].End != 4 {
		t.Fatalf("unexpected deleted file: %+v", byPath["old.go"])
	}
	if byPath["after.go"].Status != "renamed" {
		t.Fatalf("unexpected renamed file: %+v", byPath["after.go"])
	}

	untracked := ParsePorcelainUntracked([]byte("?? new_untracked.go\n M modified.go\n?? dir/\n"))
	if len(untracked) != 1 || untracked[0].Path != "new_untracked.go" || untracked[0].Status != "untracked" {
		t.Fatalf("unexpected untracked parse: %+v", untracked)
	}
	merged := mergeChangedFiles(files, untracked)
	if len(merged) != 5 {
		t.Fatalf("merged len = %d, want 5", len(merged))
	}
}

func TestDetectChangesBlastRadiusRiskAndWireContract(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	symCore := localsqlite.SymbolRecord{
		UID: "pkg/core/core.go:function:Compute", Path: "pkg/core/core.go", Name: "Compute",
		Qualified: "pkg/core.Compute", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
		Exported: true, StartLine: 10, EndLine: 25, ModulePath: "pkg/core",
	}
	caller1 := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/api/h1.ts:function:H1", Path: "pkg/api/h1.ts", Name: "H1",
			Qualified: "pkg/api.H1", Kind: "function", Language: "typescript", Extractor: localsqlite.ExtractorTreeSitter,
			Exported: true, StartLine: 1, EndLine: 10, ModulePath: "pkg/api",
		},
		Depth: 1, ResolutionMethod: localsqlite.ResolutionImportBinding, CallLine: 5,
	}
	testCaller := localsqlite.TraversalHit{
		Symbol: localsqlite.SymbolRecord{
			UID: "pkg/core/core_test.go:function:TestCompute", Path: "pkg/core/core_test.go", Name: "TestCompute",
			Qualified: "pkg/core.TestCompute", Kind: "function", Language: "go", Extractor: localsqlite.ExtractorGoAST,
			IsTest: true, StartLine: 1, EndLine: 10, ModulePath: "pkg/core",
		},
		Depth: 1, ResolutionMethod: localsqlite.ResolutionSameFile, CallLine: 4,
	}

	reader := &stubReader{
		worktreeRoot: "/repo",
		status:       localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST, localsqlite.ExtractorTreeSitter}},
		freshness:    localsqlite.FreshnessReport{State: "fresh"},
		symbols:      []localsqlite.SymbolRecord{symCore},
		callers:      map[string][]localsqlite.TraversalHit{symCore.UID: {caller1, testCaller}},
	}
	gitRunner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == "diff" {
			return []byte("diff --git a/pkg/core/core.go b/pkg/core/core.go\n--- a/pkg/core/core.go\n+++ b/pkg/core/core.go\n@@ -12,1 +12,2 @@\n"), nil
		}
		return []byte("?? extra.ts\n"), nil
	}

	svc := NewService(reader, WithGitRunner(gitRunner), WithGoASTExactProven(true))
	env, err := svc.Execute(ctx, ToolDetectChanges, map[string]any{
		"base_ref":               "HEAD",
		"staged":                 true,
		"include_untracked":      true,
		"max_depth":              3,
		"max_callers_per_symbol": 10,
	})
	if err != nil || env.Error != nil {
		t.Fatalf("DetectChanges = (%+v, %v)", env, err)
	}

	// Verify wirecontract/codegraph shape & truth invariants.
	if env.Truth.Profile != wirecontract.ProfileLocalLightweight ||
		env.Truth.Capability != "localgraph.detect_changes" ||
		env.Truth.Backend != "" ||
		env.Truth.Level != wirecontract.TruthLevelDerived ||
		env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
		t.Fatalf("unexpected truth envelope: %+v", env.Truth)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	data, ok := decoded["data"].(map[string]any)
	if !ok {
		t.Fatalf("decoded data not map: %T", decoded["data"])
	}
	for _, reqKey := range []string{
		"store", "file_list_truth", "staged", "risk", "risk_reasons",
		"summary", "changed_files", "changed_symbols", "affected_tests",
		"count", "total", "limit", "offset", "truncated",
	} {
		if _, ok := data[reqKey]; !ok {
			t.Errorf("detect_changes data missing required wirecontract key %q", reqKey)
		}
	}
	if data["store"] != StoreKindSQLite || data["file_list_truth"] != FileListTruthExact || data["risk"] != RiskMedium {
		t.Fatalf("unexpected detect_changes data: store=%v truth=%v risk=%v", data["store"], data["file_list_truth"], data["risk"])
	}

	// Score risk low & high branches.
	lowRisk, lowReasons := scoreChangeRisk(DetectChangesSummary{})
	if lowRisk != RiskLow || len(lowReasons) == 0 {
		t.Fatalf("expected low risk with default reason, got %s %v", lowRisk, lowReasons)
	}
	highRisk, _ := scoreChangeRisk(DetectChangesSummary{TotalCallersCount: 10, CrossModuleCallers: 3, ChangedSymbolsCount: 6, ExportedTouched: 1, AffectedTestsCount: 2})
	if highRisk != RiskHigh {
		t.Fatalf("expected high risk, got %s", highRisk)
	}
}

func TestDetectChangesRejectsRawWhitespaceAndControlBaseRef(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	reader := &stubReader{
		worktreeRoot: "/repo",
		status:       localsqlite.IndexStatus{Store: "sqlite", Extractors: []string{localsqlite.ExtractorGoAST}},
		freshness:    localsqlite.FreshnessReport{State: "fresh"},
	}
	gitCalled := false
	svc := NewService(reader, WithGitRunner(func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		gitCalled = true
		return nil, nil
	}))

	invalidRefs := []string{
		"   ",
		"\r\n",
		" main",
		"main\n",
		"\nmain",
		"-HEAD",
		"main\x7f",
	}
	for _, ref := range invalidRefs {
		if err := validateBaseRef(ref); err == nil {
			t.Errorf("validateBaseRef(%q) = nil, want error", ref)
		}
		env, err := svc.Execute(ctx, ToolDetectChanges, map[string]any{"base_ref": ref})
		if err != nil {
			t.Fatalf("Execute(base_ref=%q) returned error %v, want invalid_argument envelope", ref, err)
		}
		if env.Error == nil || env.Error.Code != wirecontract.ErrorCodeInvalidArgument {
			t.Errorf("Execute(base_ref=%q) = %+v, want invalid_argument error envelope", ref, env)
		}
	}
	if gitCalled {
		t.Fatal("git runner must not be invoked for invalid base_ref values")
	}

	for _, validRef := range []string{"", "HEAD", "origin/main", "v1.2.3"} {
		if err := validateBaseRef(validRef); err != nil {
			t.Errorf("validateBaseRef(%q) = %v, want nil", validRef, err)
		}
	}
}
