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
	SchemaVersion      int                      `json:"schema_version"`
	Issue              string                   `json:"issue"`
	ParserOraclePR     string                   `json:"parser_oracle_pr"`
	ParserOracleCommit string                   `json:"parser_oracle_commit"`
	CoreParityPR       string                   `json:"core_parity_pr"`
	CoreParityCommit   string                   `json:"core_parity_commit"`
	Languages          []c38ParityManifestEntry `json:"languages"`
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
	if manifest.ParserOracleCommit == "" || manifest.CoreParityCommit == "" {
		t.Fatalf("manifest missing oracle/core provenance commits: %+v", manifest)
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
			Language     string   `json:"language"`
			ParityProven bool     `json:"parity_proven"`
			Fixtures     []string `json:"fixtures"`
			Declarations []struct {
				File      string `json:"file"`
				Name      string `json:"name"`
				Kind      string `json:"kind"`
				Receiver  string `json:"receiver"`
				StartLine int    `json:"start_line"`
				EndLine   int    `json:"end_line"`
			} `json:"declarations"`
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
		type declKey struct {
			file, name, kind, receiver string
			startLine, endLine         int
		}
		localCounts := make(map[declKey]int, len(golden.Declarations))
		for _, d := range golden.Declarations {
			localCounts[declKey{d.File, d.Name, d.Kind, d.Receiver, d.StartLine, d.EndLine}]++
		}
		parserCounts := make(map[declKey]int, len(golden.ParserDeclarations))
		for _, d := range golden.ParserDeclarations {
			parserCounts[declKey{d.File, d.Name, d.Kind, d.Receiver, d.StartLine, d.EndLine}]++
		}
		mismatches := 0
		for k, n := range localCounts {
			if parserCounts[k] != n {
				mismatches++
			}
		}
		for k, n := range parserCounts {
			if localCounts[k] != n {
				mismatches++
			}
		}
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
