// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
)

func TestDeadCodeV1StaysDerivedAndOmitsAnalysis(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, wtRoot := createLocalQueryTestSQLite(t, [][4]string{
		{"uid:A", "uid:B", "pkg/a.go", localsqlite.ResolutionSameFile},
	}, "")
	svc := NewService(store, WithWorktreeRoot(wtRoot), WithGoASTExactProven(true))

	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "pkg/a.go", "limit": 10})
	if err != nil || env.Error != nil {
		t.Fatalf("v1 find_dead_code = (%+v, %v)", env, err)
	}
	if env.Truth.Level != wirecontract.TruthLevelDerived {
		t.Fatalf("v1 truth.level = %q, want derived", env.Truth.Level)
	}
	raw, err := json.Marshal(env.Data)
	if err != nil {
		t.Fatalf("json.Marshal(data): %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json.Unmarshal(data): %v", err)
	}
	for _, v2OnlyKey := range []string{"analysis", "test_only_consumers", "total_test_only", "suppressed", "suppressed_truncated"} {
		if _, exists := m[v2OnlyKey]; exists {
			t.Errorf("v1 DeadCodeData must omit %q, got JSON: %s", v2OnlyKey, string(raw))
		}
	}
	if m["scope_prefix"] != "pkg/a.go" {
		t.Errorf("v1 scope_prefix = %v, want pkg/a.go", m["scope_prefix"])
	}
	if data, ok := env.Data.(DeadCodeData); !ok || data.Total != 1 || len(data.Items) != 1 || data.Items[0].Path != "pkg/a.go" {
		t.Errorf("v1 scoped items = %+v, want only pkg/a.go candidate", env.Data)
	}
}

func TestDeadCodeV2FreshnessAndPaginationMatrix(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, wtRoot, _ := openDeadCodeParityV2Store(t)
	snap, err := store.LoadDeadCodeSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadDeadCodeSnapshot: %v", err)
	}

	t.Run("fresh certified internal scope promotes to exact", func(t *testing.T) {
		svc := NewService(store, WithWorktreeRoot(wtRoot))
		env, execErr := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "./svc/internal/clean/", "limit": 25})
		if execErr != nil || env.Error != nil {
			t.Fatalf("fresh exact = (%+v, %v)", env, execErr)
		}
		if env.Truth.Level != wirecontract.TruthLevelExact {
			t.Fatalf("fresh exact level = %q, want exact (reason=%q)", env.Truth.Level, env.Truth.Reason)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok {
			t.Fatalf("data type = %T, want DeadCodeData", env.Data)
		}
		if data.ScopePrefix != "svc/internal/clean" {
			t.Errorf("normalized scope_prefix = %q, want svc/internal/clean", data.ScopePrefix)
		}
		if data.Analysis == nil || !data.Analysis.ExactnessCertified {
			t.Fatalf("analysis = %+v, want ExactnessCertified=true", data.Analysis)
		}
		if data.Total != 2 || len(data.Items) != 2 || data.TotalTestOnly != 1 || len(data.TestOnlyConsumers) != 1 || len(data.Suppressed) != 1 {
			t.Fatalf("unexpected exact counts: total=%d items=%d testOnly=%d suppressed=%d",
				data.Total, len(data.Items), data.TotalTestOnly, len(data.Suppressed))
		}
	})

	t.Run("stale emits fallback with exactness_certified=false and preserves exactdeadcode items", func(t *testing.T) {
		r := &stubReader{
			status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness:        localsqlite.FreshnessReport{State: "stale", ChangedFiles: 1},
			deadCodeSnapshot: snap,
		}
		svc := NewService(r)
		env, execErr := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "svc/internal/clean", "limit": 25})
		if execErr != nil || env.Error != nil {
			t.Fatalf("stale v2 = (%+v, %v)", env, execErr)
		}
		if env.Truth.Level != wirecontract.TruthLevelFallback {
			t.Fatalf("stale v2 level = %q, want fallback", env.Truth.Level)
		}
		if !strings.Contains(env.Truth.Reason, "exactdeadcode reachability") {
			t.Errorf("stale v2 reason should state exactdeadcode reachability: %q", env.Truth.Reason)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || data.Analysis == nil || data.Analysis.ExactnessCertified {
			t.Fatalf("stale v2 analysis = %+v, want ExactnessCertified=false", env.Data)
		}
		if data.Total != 2 || len(data.Items) != 2 {
			t.Errorf("stale v2 must keep exactdeadcode items (freshness never switches source), got total=%d len=%d", data.Total, len(data.Items))
		}
	})

	t.Run("building caps at derived with exactness_certified=false", func(t *testing.T) {
		r := &stubReader{
			status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
			freshness:        localsqlite.FreshnessReport{State: "building", Reason: "reindex running"},
			deadCodeSnapshot: snap,
		}
		svc := NewService(r)
		env, execErr := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "svc/internal/clean", "limit": 25})
		if execErr != nil || env.Error != nil {
			t.Fatalf("building v2 = (%+v, %v)", env, execErr)
		}
		if env.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("building v2 level = %q, want derived", env.Truth.Level)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || data.Analysis == nil || data.Analysis.ExactnessCertified {
			t.Fatalf("building v2 analysis = %+v, want ExactnessCertified=false", env.Data)
		}
	})

	t.Run("offset > 0 and truncated page are never exact", func(t *testing.T) {
		svc := NewService(store, WithWorktreeRoot(wtRoot))

		offEnv, execErr := svc.Execute(ctx, ToolFindDeadCode, map[string]any{
			"scope_prefix": "svc/internal/clean",
			"limit":        25,
			"offset":       1,
		})
		if execErr != nil || offEnv.Error != nil {
			t.Fatalf("offset>0 = (%+v, %v)", offEnv, execErr)
		}
		if offEnv.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("offset>0 level = %q, want derived", offEnv.Truth.Level)
		}
		offData, ok := offEnv.Data.(DeadCodeData)
		if !ok || offData.Analysis == nil || offData.Analysis.ExactnessCertified || !offData.Truncated {
			t.Fatalf("offset>0 data = %+v, want ExactnessCertified=false and Truncated=true", offEnv.Data)
		}

		pageEnv, execErr := svc.Execute(ctx, ToolFindDeadCode, map[string]any{
			"scope_prefix": "svc/internal/clean",
			"limit":        1,
			"offset":       0,
		})
		if execErr != nil || pageEnv.Error != nil {
			t.Fatalf("limit=1 = (%+v, %v)", pageEnv, execErr)
		}
		if pageEnv.Truth.Level != wirecontract.TruthLevelDerived {
			t.Fatalf("truncated page level = %q, want derived", pageEnv.Truth.Level)
		}
		pageData, ok := pageEnv.Data.(DeadCodeData)
		if !ok || pageData.Analysis == nil || pageData.Analysis.ExactnessCertified || !pageData.Truncated || pageData.NextOffset == nil || *pageData.NextOffset != 1 {
			t.Fatalf("truncated page data = %+v, want ExactnessCertified=false Truncated=true NextOffset=1", pageEnv.Data)
		}
	})

	t.Run("covered test-only Go scope certifies exact with 0 dead matching CLI parity", func(t *testing.T) {
		svc := NewService(store, WithWorktreeRoot(wtRoot))
		env, execErr := svc.Execute(ctx, ToolFindDeadCode, map[string]any{
			"scope_prefix": "svc/internal/clean/clean_test.go",
			"limit":        25,
		})
		if execErr != nil || env.Error != nil {
			t.Fatalf("test-only Go scope = (%+v, %v)", env, execErr)
		}
		if env.Truth.Level != wirecontract.TruthLevelExact {
			t.Fatalf("test-only Go scope level = %q, want exact (reason=%q)", env.Truth.Level, env.Truth.Reason)
		}
		if !strings.Contains(env.Truth.Reason, "exactdeadcode reachability") {
			t.Errorf("test-only Go scope reason should report exactdeadcode reachability: %q", env.Truth.Reason)
		}
		data, ok := env.Data.(DeadCodeData)
		if !ok || data.Analysis == nil {
			t.Fatalf("test-only Go scope data = %+v, want DeadCodeData with analysis", env.Data)
		}
		if !data.Analysis.ExactnessCertified {
			t.Fatalf("covered test-only Go scope must certify exactness_certified=true: %+v", data.Analysis)
		}
		if data.Total != 0 || len(data.Items) != 0 {
			t.Fatalf("covered test-only Go scope items = %+v (total=%d), want 0 dead symbols", data.Items, data.Total)
		}
	})
}

func TestDeadCodeV2CorruptSkippedFilesReturnsErrorEnvelope(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, wtRoot, _ := openDeadCodeParityV2Store(
		t,
		`INSERT OR REPLACE INTO meta(key, value) VALUES ('skipped_files:wt-parity-v2', '{corrupt-json')`,
	)
	svc := NewService(store, WithWorktreeRoot(wtRoot))

	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "svc/internal/clean"})
	if err == nil {
		t.Fatal("expected wrapped Go error for corrupt skipped_files meta, got nil")
	}
	if env.Error == nil {
		t.Fatalf("expected error envelope for corrupt skipped_files, got data=%+v truth=%+v", env.Data, env.Truth)
	}
	if !strings.Contains(env.Error.Message, "skipped_files:wt-parity-v2") {
		t.Errorf("error message %q should reference skipped_files meta key", env.Error.Message)
	}
}

func TestDeadCodeScopePrefixRejectsPathTraversal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store, wtRoot, _ := openDeadCodeParityV2Store(t)
	svc := NewService(store, WithWorktreeRoot(wtRoot))

	for _, bad := range []string{"..", "../etc", "svc/../other", "svc/..", `svc\..\other`} {
		t.Run("execute_"+bad, func(t *testing.T) {
			env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": bad})
			if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeInvalidArgument {
				t.Fatalf("Execute(scope_prefix=%q) = (%+v, %v), want invalid_argument", bad, env, err)
			}
		})
		t.Run("direct_"+bad, func(t *testing.T) {
			env, err := svc.FindDeadCode(ctx, FindDeadCodeRequest{ScopePrefix: bad})
			if err != nil || env.Error == nil || env.Error.Code != wirecontract.ErrorCodeInvalidArgument {
				t.Fatalf("FindDeadCode(scope_prefix=%q) = (%+v, %v), want invalid_argument", bad, env, err)
			}
		})
	}
}

func TestDeadCodeV2MixedGoAndTSScopeUsesHeuristicItemsAndListsUnsupportedLanguage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	wtRoot := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "mixed-v2.sqlite")
	tsContent := "export function unusedTS() {}\n"
	tsPath := filepath.Join(wtRoot, "mixed", "ui.ts")
	if err := os.MkdirAll(filepath.Dir(tsPath), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(tsPath, []byte(tsContent), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	tsSum := sha256.Sum256([]byte(tsContent))
	tsHash := hex.EncodeToString(tsSum[:])
	tsInfo, err := os.Stat(tsPath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	goContent := "package mixed\nfunc unusedGo() {}\n"
	goPath := filepath.Join(wtRoot, "mixed", "api.go")
	if err := os.WriteFile(goPath, []byte(goContent), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	goSum := sha256.Sum256([]byte(goContent))
	goHash := hex.EncodeToString(goSum[:])
	goInfo, err := os.Stat(goPath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	seedDeadCodeParityV2DB(
		t, dbPath, wtRoot,
		`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES
			('wt-parity-v2', 'mixed/api.go', '`+goHash+`', 'go', 'go_ast', 2, `+strconv.FormatInt(goInfo.Size(), 10)+`, `+strconv.FormatInt(goInfo.ModTime().UnixNano(), 10)+`, '2026-04-01T00:00:00Z'),
			('wt-parity-v2', 'mixed/ui.ts', '`+tsHash+`', 'typescript', 'tree_sitter', 1, `+strconv.FormatInt(tsInfo.Size(), 10)+`, `+strconv.FormatInt(tsInfo.ModTime().UnixNano(), 10)+`, '2026-04-01T00:00:00Z')`,
		`INSERT INTO file_exactness(worktree_id, path, coverage_method, content_hash, analyzed_at) VALUES
			('wt-parity-v2', 'mixed/api.go', 'compiler_go', '`+goHash+`', '2026-04-01T00:00:00Z'),
			('wt-parity-v2', 'mixed/ui.ts', 'heuristic', '`+tsHash+`', '2026-04-01T00:00:00Z')`,
		`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES
			('wt-parity-v2', 'uid:mixed_go', 'mixed/api.go', 'unusedGo', 'mixed.unusedGo', 'function', 'go', 'go_ast', 0, 0, 2, 2, 'func unusedGo()', '', 'mixed', '`+goHash+`'),
			('wt-parity-v2', 'uid:mixed_ts', 'mixed/ui.ts', 'unusedTS', 'mixed.unusedTS', 'function', 'typescript', 'tree_sitter', 1, 0, 1, 1, 'export function unusedTS()', '', 'mixed', '`+tsHash+`')`,
	)

	store, err := localsqlite.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	}()

	svc := NewService(store, WithWorktreeRoot(wtRoot))
	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"scope_prefix": "mixed", "limit": 25})
	if err != nil || env.Error != nil {
		t.Fatalf("mixed scope = (%+v, %v)", env, err)
	}
	if env.Truth.Level != wirecontract.TruthLevelDerived {
		t.Fatalf("mixed scope truth.level = %q, want derived", env.Truth.Level)
	}
	if !strings.Contains(env.Truth.Reason, "heuristic SQL") {
		t.Errorf("mixed scope truth.reason should state heuristic SQL: %q", env.Truth.Reason)
	}
	data, ok := env.Data.(DeadCodeData)
	if !ok {
		t.Fatalf("mixed scope data type = %T, want DeadCodeData", env.Data)
	}
	if data.Analysis == nil || data.Analysis.ExactnessCertified {
		t.Fatalf("mixed scope analysis = %+v, want ExactnessCertified=false", data.Analysis)
	}
	foundUnsupported := false
	for _, b := range data.Analysis.ObservedBlockers {
		if b.Kind == exactdeadcode.BlockerUnsupportedExactLanguage && b.Path == "mixed/ui.ts" {
			foundUnsupported = true
		}
	}
	if !foundUnsupported {
		t.Fatalf("mixed scope blockers missing unsupported_exact_language for mixed/ui.ts: %+v", data.Analysis.ObservedBlockers)
	}
	// Heuristic SQL returns both Go and TS unreferenced functions (single source, never merged).
	if data.Total != 2 || len(data.Items) != 2 {
		t.Fatalf("mixed scope items = %+v (total=%d), want both unusedGo and unusedTS from heuristic SQL", data.Items, data.Total)
	}
	if len(data.TestOnlyConsumers) != 0 || len(data.Suppressed) != 0 {
		t.Errorf("mixed scope heuristic path must not merge exactdeadcode slices: testOnly=%+v suppressed=%+v", data.TestOnlyConsumers, data.Suppressed)
	}
}

func TestDeadCodeV2CapsLargeObservedBlockersAndPreservesAllKinds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	snap := exactdeadcode.Snapshot{WorktreeID: "wt-many-blockers"}
	for i := 0; i < 60; i++ {
		p := "pkg/f" + strconv.Itoa(i) + ".go"
		snap.Files = append(snap.Files, exactdeadcode.FileRecord{
			Path:        p,
			Language:    "go",
			ContentHash: "h",
			Extractor:   localsqlite.ExtractorGoAST,
		})
		snap.Blockers = append(snap.Blockers, exactdeadcode.BlockerRecord{
			Path:   p,
			Kind:   exactdeadcode.BlockerReflectUsage,
			Line:   10,
			Detail: "reflect usage",
		})
	}
	snap.Blockers = append(snap.Blockers, exactdeadcode.BlockerRecord{
		Path:   "pkg/f59.go",
		Kind:   exactdeadcode.BlockerUnsafeUsage,
		Line:   20,
		Detail: "unsafe pointer",
	})

	r := &stubReader{
		status:           localsqlite.IndexStatus{Store: "sqlite", SchemaVersion: 2, Extractors: []string{localsqlite.ExtractorGoAST}},
		freshness:        localsqlite.FreshnessReport{State: "fresh"},
		deadCodeSnapshot: snap,
	}
	svc := NewService(r)
	env, err := svc.Execute(ctx, ToolFindDeadCode, map[string]any{"limit": 25})
	if err != nil || env.Error != nil {
		t.Fatalf("large blockers find_dead_code = (%+v, %v)", env, err)
	}
	if env.Truth.Level != wirecontract.TruthLevelDerived {
		t.Fatalf("level = %q, want derived", env.Truth.Level)
	}
	data, ok := env.Data.(DeadCodeData)
	if !ok || data.Analysis == nil {
		t.Fatalf("data = %+v, want DeadCodeData with analysis", env.Data)
	}
	if len(data.Analysis.ObservedBlockers) != maxDeadCodeObservedBlockers {
		t.Fatalf("len(ObservedBlockers) = %d, want %d", len(data.Analysis.ObservedBlockers), maxDeadCodeObservedBlockers)
	}
	seenKinds := make(map[string]bool)
	for _, b := range data.Analysis.ObservedBlockers {
		seenKinds[b.Kind] = true
	}
	for _, wantKind := range []string{
		exactdeadcode.BlockerMissingCompilerCoverage,
		exactdeadcode.BlockerReflectUsage,
		exactdeadcode.BlockerUnsafeUsage,
	} {
		if !seenKinds[wantKind] {
			t.Errorf("capped ObservedBlockers dropped distinct blocker kind %q: %+v", wantKind, seenKinds)
		}
	}
	if len(env.Truth.Omissions) != 1 || env.Truth.Omissions[0].Section != "analysis.observed_blockers" || env.Truth.Omissions[0].Total <= maxDeadCodeObservedBlockers {
		t.Fatalf("truth.omissions = %+v, want analysis.observed_blockers omission with full total", env.Truth.Omissions)
	}
}
