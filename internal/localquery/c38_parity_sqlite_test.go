// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localquery

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-sdk/wirecontract"
	_ "github.com/ncruces/go-sqlite3/driver"
)

type c38ParityManifest struct {
	SchemaVersion          int                      `json:"schema_version"`
	Issue                  string                   `json:"issue"`
	ParserOraclePR         string                   `json:"parser_oracle_pr"`
	ParserOracleCommit     string                   `json:"parser_oracle_commit"`
	ParserOracleTestSHA256 string                   `json:"parser_oracle_test_sha256"`
	CoreParityPR           string                   `json:"core_parity_pr"`
	CoreParityCommit       string                   `json:"core_parity_commit"`
	Languages              []c38ParityManifestEntry `json:"languages"`
}

type c38ParityManifestEntry struct {
	Language               string   `json:"language"`
	ParityProven           bool     `json:"parity_proven"`
	Fixtures               []string `json:"fixtures"`
	DeclarationCount       int      `json:"declaration_count"`
	ParserDeclarationCount int      `json:"parser_declaration_count"`
	MismatchCount          int      `json:"mismatch_count"`
	GoldenSHA256           string   `json:"golden_sha256"`
}

func TestC38AllowlistMatchesCommittedParityManifest(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("testdata", "c38_parity_manifest.json"))
	if err != nil {
		t.Fatalf("read c38_parity_manifest.json: %v", err)
	}
	var manifest c38ParityManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("unmarshal c38_parity_manifest.json: %v", err)
	}
	if manifest.SchemaVersion != 1 {
		t.Fatalf("manifest schema_version = %d, want 1", manifest.SchemaVersion)
	}
	if len(manifest.ParserOracleCommit) != 40 || len(manifest.ParserOracleTestSHA256) != 64 || len(manifest.CoreParityCommit) != 40 {
		t.Fatalf("manifest missing valid oracle/core provenance digests: %+v", manifest)
	}

	var manifestProven []string
	for _, entry := range manifest.Languages {
		if entry.Language == "" {
			t.Fatal("manifest contains empty language entry")
		}
		if len(entry.Fixtures) == 0 {
			t.Errorf("%s manifest entry missing fixtures", entry.Language)
		}
		if len(entry.GoldenSHA256) != 64 {
			t.Errorf("%s manifest golden_sha256 length = %d, want 64", entry.Language, len(entry.GoldenSHA256))
		}
		goldenPath := filepath.Join("testdata", "parity", entry.Language+".golden.json")
		goldenRaw, err := os.ReadFile(goldenPath)
		if err != nil {
			t.Fatalf("%s missing committed golden %q: %v", entry.Language, goldenPath, err)
		}
		sum := sha256.Sum256(goldenRaw)
		gotSHA := hex.EncodeToString(sum[:])
		if gotSHA != entry.GoldenSHA256 {
			t.Errorf("%s manifest golden_sha256 = %q, recomputed from %q = %q",
				entry.Language, entry.GoldenSHA256, goldenPath, gotSHA)
		}
		var golden struct {
			Language       string   `json:"language"`
			ParityProven   bool     `json:"parity_proven"`
			Fixtures       []string `json:"fixtures"`
			ForbiddenNames []string `json:"forbidden_names"`
			Declarations   []struct {
				File              string `json:"file"`
				Name              string `json:"name"`
				Kind              string `json:"kind"`
				Receiver          string `json:"receiver"`
				Exported          *bool  `json:"exported"`
				IsTest            *bool  `json:"is_test"`
				StartLine         int    `json:"start_line"`
				EndLine           int    `json:"end_line"`
				DecoratorContains string `json:"decorator_contains"`
			} `json:"declarations"`
			// ParserDeclarations projects the canonical 6-field eshu-parser
			// oracle shape (file, name, kind, receiver, start_line, end_line);
			// exported/is_test/decorator_contains are localgraph attributes on
			// Declarations above.
			ParserDeclarations []struct {
				File      string `json:"file"`
				Name      string `json:"name"`
				Kind      string `json:"kind"`
				Receiver  string `json:"receiver"`
				StartLine int    `json:"start_line"`
				EndLine   int    `json:"end_line"`
			} `json:"parser_declarations"`
		}
		if err := json.Unmarshal(goldenRaw, &golden); err != nil {
			t.Fatalf("%s unmarshal %q: %v", entry.Language, goldenPath, err)
		}
		if golden.Language != entry.Language || golden.ParityProven != entry.ParityProven {
			t.Errorf("%s golden metadata mismatch: golden=(%q,%v) manifest=(%q,%v)",
				entry.Language, golden.Language, golden.ParityProven, entry.Language, entry.ParityProven)
		}
		if !slices.Equal(golden.Fixtures, entry.Fixtures) {
			t.Errorf("%s fixtures mismatch: golden=%v manifest=%v", entry.Language, golden.Fixtures, entry.Fixtures)
		}
		if len(golden.Declarations) != entry.DeclarationCount || len(golden.ParserDeclarations) != entry.ParserDeclarationCount {
			t.Errorf("%s counts mismatch: golden=(%d,%d) manifest=(%d,%d)",
				entry.Language, len(golden.Declarations), len(golden.ParserDeclarations),
				entry.DeclarationCount, entry.ParserDeclarationCount)
		}
		if len(golden.ForbiddenNames) == 0 {
			t.Errorf("%s golden has empty forbidden_names; non-empty negative controls required", entry.Language)
		}
		forbiddenSet := make(map[string]struct{}, len(golden.ForbiddenNames))
		for _, fn := range golden.ForbiddenNames {
			forbiddenSet[fn] = struct{}{}
		}
		localKeys := make([]c38DeclKey, 0, len(golden.Declarations))
		exportedCount := 0
		for i, d := range golden.Declarations {
			if d.File == "" || d.Name == "" || d.Kind == "" {
				t.Errorf("%s declarations[%d] missing required file/name/kind: %+v", entry.Language, i, d)
			}
			if d.StartLine <= 0 || d.EndLine < d.StartLine {
				t.Errorf("%s declarations[%d] invalid line span %d..%d", entry.Language, i, d.StartLine, d.EndLine)
			}
			if d.Exported == nil || d.IsTest == nil {
				t.Errorf("%s declarations[%d] (%s) missing exported/is_test boolean", entry.Language, i, d.Name)
			} else if *d.Exported {
				exportedCount++
			}
			if _, banned := forbiddenSet[d.Name]; banned {
				t.Errorf("%s declarations[%d] leaked forbidden_name %q", entry.Language, i, d.Name)
			}
			localKeys = append(localKeys, c38DeclKey{d.File, d.Name, d.Kind, d.Receiver, d.StartLine, d.EndLine})
		}
		if exportedCount == 0 {
			t.Errorf("%s golden has zero exported declarations", entry.Language)
		}
		parserKeys := make([]c38DeclKey, 0, len(golden.ParserDeclarations))
		for i, d := range golden.ParserDeclarations {
			if _, banned := forbiddenSet[d.Name]; banned {
				t.Errorf("%s parser_declarations[%d] leaked forbidden_name %q", entry.Language, i, d.Name)
			}
			parserKeys = append(parserKeys, c38DeclKey{d.File, d.Name, d.Kind, d.Receiver, d.StartLine, d.EndLine})
		}
		mismatches := countC38DeclMultisetMismatches(localKeys, parserKeys)
		if mismatches != entry.MismatchCount {
			t.Errorf("%s recomputed mismatch_count = %d, manifest = %d", entry.Language, mismatches, entry.MismatchCount)
		}
		if !entry.ParityProven {
			continue
		}
		if entry.MismatchCount != 0 {
			t.Errorf("%s marked parity_proven=true with mismatch_count=%d", entry.Language, entry.MismatchCount)
		}
		if entry.DeclarationCount <= 0 || entry.DeclarationCount != entry.ParserDeclarationCount {
			t.Errorf("%s declaration_count=%d parser_declaration_count=%d, want equal > 0",
				entry.Language, entry.DeclarationCount, entry.ParserDeclarationCount)
		}
		manifestProven = append(manifestProven, entry.Language)
	}
	slices.Sort(manifestProven)

	gotAllowlist := ParityProvenTreeSitterLanguages()
	if !slices.Equal(gotAllowlist, manifestProven) {
		t.Fatalf("ParityProvenTreeSitterLanguages() = %v, want exact manifest-proven set %v", gotAllowlist, manifestProven)
	}
}

type c38DeclKey struct {
	file, name, kind, receiver string
	startLine, endLine         int
}

func countC38DeclMultisetMismatches(localKeys, parserKeys []c38DeclKey) int {
	localCounts := make(map[c38DeclKey]int, len(localKeys))
	union := make(map[c38DeclKey]struct{}, len(localKeys)+len(parserKeys))
	for _, k := range localKeys {
		localCounts[k]++
		union[k] = struct{}{}
	}
	parserCounts := make(map[c38DeclKey]int, len(parserKeys))
	for _, k := range parserKeys {
		parserCounts[k]++
		union[k] = struct{}{}
	}
	mismatches := 0
	for k := range union {
		if localCounts[k] != parserCounts[k] {
			mismatches++
		}
	}
	return mismatches
}

func TestCountC38DeclMultisetMismatchesCountsEachKeyOnce(t *testing.T) {
	t.Parallel()
	k := c38DeclKey{file: "sample.c", name: "Point", kind: "struct", startLine: 1, endLine: 4}
	if got := countC38DeclMultisetMismatches([]c38DeclKey{k, k}, []c38DeclKey{k}); got != 1 {
		t.Fatalf("countC38DeclMultisetMismatches duplicate key = %d, want 1", got)
	}
	other := c38DeclKey{file: "sample.c", name: "Other", kind: "function", startLine: 6, endLine: 8}
	if got := countC38DeclMultisetMismatches([]c38DeclKey{k}, []c38DeclKey{other}); got != 2 {
		t.Fatalf("countC38DeclMultisetMismatches disjoint keys = %d, want 2", got)
	}
}

func TestC38AllTwelveLanguagesRealSQLiteFindSymbolTruthPromotion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	langExt := map[string]string{
		"c":          ".c",
		"cpp":        ".cpp",
		"csharp":     ".cs",
		"java":       ".java",
		"javascript": ".js",
		"kotlin":     ".kt",
		"php":        ".php",
		"python":     ".py",
		"ruby":       ".rb",
		"rust":       ".rs",
		"swift":      ".swift",
		"typescript": ".ts",
	}

	for _, lang := range ParityProvenTreeSitterLanguages() {
		ext, ok := langExt[lang]
		if !ok {
			t.Fatalf("missing test extension mapping for proven language %q", lang)
		}
		t.Run("proven_"+lang, func(t *testing.T) {
			t.Parallel()
			store := openSingleLangTreeSitterSQLite(t, lang, "src/sample"+ext, "ComputeMetric")
			svc := NewService(store)

			for _, query := range []string{"ComputeMetric", "MissingSymbolZeroHit"} {
				env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": query})
				if err != nil || env.Error != nil {
					t.Fatalf("%s find_symbol(%s) = (%+v, %v)", lang, query, env, err)
				}
				if env.Truth.Level != wirecontract.TruthLevelExact {
					t.Errorf("%s find_symbol(%s) truth.level = %q, want exact (reason=%q)",
						lang, query, env.Truth.Level, env.Truth.Reason)
				}
				if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
					t.Errorf("%s find_symbol(%s) truth.basis = %q, want semantic_facts",
						lang, query, env.Truth.Basis)
				}
			}
		})
	}

	t.Run("unproven_scala_stays_derived_in_real_sqlite", func(t *testing.T) {
		t.Parallel()
		store := openSingleLangTreeSitterSQLite(t, "scala", "src/Sample.scala", "ComputeMetric")
		svc := NewService(store)

		for _, query := range []string{"ComputeMetric", "MissingSymbolZeroHit"} {
			env, err := svc.Execute(ctx, ToolFindSymbol, map[string]any{"symbol": query})
			if err != nil || env.Error != nil {
				t.Fatalf("scala find_symbol(%s) = (%+v, %v)", query, env, err)
			}
			if env.Truth.Level != wirecontract.TruthLevelDerived {
				t.Errorf("scala find_symbol(%s) truth.level = %q, want derived", query, env.Truth.Level)
			}
			if env.Truth.Basis != wirecontract.TruthBasisSemanticFacts {
				t.Errorf("scala find_symbol(%s) truth.basis = %q, want semantic_facts", query, env.Truth.Basis)
			}
		}
	})
}

func openSingleLangTreeSitterSQLite(t *testing.T, lang, relPath, symName string) *localsqlite.Store {
	t.Helper()
	wtRoot := t.TempDir()
	srcBytes := []byte("// sample " + lang + "\n")
	sum := sha256.Sum256(srcBytes)
	srcHash := hex.EncodeToString(sum[:])

	abs := filepath.Join(wtRoot, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(abs, srcBytes, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}

	dbPath := filepath.Join(t.TempDir(), lang+".sqlite")
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("db.Close(): %v", closeErr)
		}
	}()

	stmts := []string{
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE worktrees (worktree_id TEXT PRIMARY KEY, common_dir TEXT NOT NULL, worktree_root TEXT NOT NULL, head_sha TEXT NOT NULL DEFAULT '', indexed_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE files (worktree_id TEXT NOT NULL, path TEXT NOT NULL, content_hash TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, line_count INTEGER NOT NULL DEFAULT 0, size_bytes INTEGER NOT NULL DEFAULT 0, mtime_ns INTEGER NOT NULL DEFAULT 0, indexed_at TEXT NOT NULL, PRIMARY KEY (worktree_id, path), FOREIGN KEY (worktree_id) REFERENCES worktrees(worktree_id) ON DELETE CASCADE)`,
		`CREATE TABLE nodes (worktree_id TEXT NOT NULL, uid TEXT NOT NULL, path TEXT NOT NULL, name TEXT NOT NULL, qualified TEXT NOT NULL, kind TEXT NOT NULL, language TEXT NOT NULL, extractor TEXT NOT NULL, exported INTEGER NOT NULL DEFAULT 0, is_test INTEGER NOT NULL DEFAULT 0, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL, signature TEXT NOT NULL DEFAULT '', receiver TEXT NOT NULL DEFAULT '', module_path TEXT NOT NULL DEFAULT '', content_hash TEXT NOT NULL, PRIMARY KEY (worktree_id, uid), FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE edges (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, target_uid TEXT NOT NULL, edge_kind TEXT NOT NULL, source_path TEXT NOT NULL, line INTEGER NOT NULL DEFAULT 0, resolution_method TEXT NOT NULL, PRIMARY KEY (worktree_id, source_uid, target_uid, edge_kind, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`CREATE TABLE raw_refs (worktree_id TEXT NOT NULL, source_uid TEXT NOT NULL, source_path TEXT NOT NULL, edge_kind TEXT NOT NULL, target_name TEXT NOT NULL, qualifier TEXT NOT NULL DEFAULT '', line INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (worktree_id, source_uid, edge_kind, target_name, qualifier, line), FOREIGN KEY (worktree_id, source_path) REFERENCES files(worktree_id, path) ON DELETE CASCADE)`,
		`PRAGMA user_version = 1`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("exec schema: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO meta(key, value) VALUES ('schema_version', '1')`); err != nil {
		t.Fatalf("insert meta: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO worktrees(worktree_id, common_dir, worktree_root, head_sha, indexed_at) VALUES ('wt1', ?, ?, '', '2026-12-27T00:00:00Z')`, wtRoot, wtRoot); err != nil {
		t.Fatalf("insert worktree: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO files(worktree_id, path, content_hash, language, extractor, line_count, size_bytes, mtime_ns, indexed_at) VALUES ('wt1', ?, ?, ?, 'tree_sitter', 1, ?, ?, '2026-12-27T00:00:00Z')`,
		relPath, srcHash, lang, info.Size(), info.ModTime().UnixNano(),
	); err != nil {
		t.Fatalf("insert file: %v", err)
	}
	uid := fmt.Sprintf("%s:function:%s", relPath, symName)
	if _, err := db.Exec(
		`INSERT INTO nodes(worktree_id, uid, path, name, qualified, kind, language, extractor, exported, is_test, start_line, end_line, signature, receiver, module_path, content_hash) VALUES ('wt1', ?, ?, ?, ?, 'function', ?, 'tree_sitter', 1, 0, 1, 5, ?, '', 'src', ?)`,
		uid, relPath, symName, "src."+symName, lang, symName+"()", srcHash,
	); err != nil {
		t.Fatalf("insert node: %v", err)
	}

	store, err := localsqlite.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("localsqlite.Open(%s): %v", lang, err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(%s): %v", lang, closeErr)
		}
	})
	return store
}
