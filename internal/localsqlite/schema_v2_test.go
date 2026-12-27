// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testSchemaV2Extra = []string{
	`CREATE TABLE file_exactness (
		worktree_id TEXT NOT NULL,
		path TEXT NOT NULL,
		coverage_method TEXT NOT NULL,
		content_hash TEXT NOT NULL,
		analyzed_at TEXT NOT NULL,
		PRIMARY KEY (worktree_id, path),
		FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE
	)`,
	`CREATE TABLE exactness_blockers (
		worktree_id TEXT NOT NULL,
		path TEXT NOT NULL,
		blocker_kind TEXT NOT NULL,
		line INTEGER NOT NULL DEFAULT 0,
		detail TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (worktree_id, path, blocker_kind, line, detail),
		FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE
	)`,
	`CREATE TABLE symbol_roots (
		worktree_id TEXT NOT NULL,
		uid TEXT NOT NULL,
		path TEXT NOT NULL,
		root_category TEXT NOT NULL,
		root_kind TEXT NOT NULL,
		framework TEXT NOT NULL DEFAULT '',
		detail TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (worktree_id, uid, root_category, root_kind),
		FOREIGN KEY (worktree_id, path) REFERENCES files(worktree_id, path) ON DELETE CASCADE
	)`,
	`CREATE INDEX idx_file_exactness_method ON file_exactness(worktree_id, coverage_method, path)`,
	`CREATE INDEX idx_exactness_blockers_path ON exactness_blockers(worktree_id, path, blocker_kind)`,
	`CREATE INDEX idx_symbol_roots_uid ON symbol_roots(worktree_id, uid)`,
	`CREATE INDEX idx_symbol_roots_path ON symbol_roots(worktree_id, path)`,
}

func createSchemaFixtureDB(t *testing.T, dbPath string, userVersion int, extraStmts []string, dropTables []string, seed func(db *sql.DB)) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(dbPath)+"?_pragma=foreign_keys(ON)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("db.Close(): %v", closeErr)
		}
	}()

	for _, stmt := range testSchemaV1 {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("exec v1 schema: %v", err)
		}
	}
	for _, stmt := range extraStmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("exec extra schema: %v", err)
		}
	}
	for _, tbl := range dropTables {
		if _, err := db.Exec("DROP TABLE " + tbl); err != nil {
			t.Fatalf("drop table %s: %v", tbl, err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", userVersion)); err != nil {
		t.Fatalf("set user_version=%d: %v", userVersion, err)
	}
	if seed != nil {
		seed(db)
	}
}

func TestSchemaV1AndV2CompatibilityProofAP1(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("v1 DB opens cleanly and reports Status.SchemaVersion == 1", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v1.sqlite")
		wtRoot := t.TempDir()
		createSchemaFixtureDB(t, dbPath, 1, nil, nil, func(db *sql.DB) {
			seedRichFixture(t, db, "wt1", wtRoot, "sha1")
		})
		st, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(v1) error = %v", err)
		}
		defer func() {
			if closeErr := st.Close(); closeErr != nil {
				t.Errorf("st.Close(): %v", closeErr)
			}
		}()

		status, err := st.Status(ctx)
		if err != nil {
			t.Fatalf("Status(v1) error = %v", err)
		}
		if status.SchemaVersion != 1 {
			t.Fatalf("Status(v1).SchemaVersion = %d, want 1", status.SchemaVersion)
		}
	})

	t.Run("v2 DB opens cleanly and reports Status.SchemaVersion == 2", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v2.sqlite")
		wtRoot := t.TempDir()
		createSchemaFixtureDB(t, dbPath, 2, testSchemaV2Extra, nil, func(db *sql.DB) {
			seedRichFixture(t, db, "wt2", wtRoot, "sha2")
		})
		st, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(v2) error = %v", err)
		}
		defer func() {
			if closeErr := st.Close(); closeErr != nil {
				t.Errorf("st.Close(): %v", closeErr)
			}
		}()

		status, err := st.Status(ctx)
		if err != nil {
			t.Fatalf("Status(v2) error = %v", err)
		}
		if status.SchemaVersion != 2 {
			t.Fatalf("Status(v2).SchemaVersion = %d, want 2", status.SchemaVersion)
		}
	})

	failCases := []struct {
		name        string
		userVersion int
		extraStmts  []string
		dropTables  []string
		wantSubstr  string
	}{
		{
			name:        "v2 missing symbol_roots fails closed",
			userVersion: 2,
			extraStmts:  testSchemaV2Extra,
			dropTables:  []string{"symbol_roots"},
			wantSubstr:  "symbol_roots",
		},
		{
			name:        "v2 missing file_exactness fails closed",
			userVersion: 2,
			extraStmts:  testSchemaV2Extra,
			dropTables:  []string{"file_exactness"},
			wantSubstr:  "file_exactness",
		},
		{
			name:        "v2 missing exactness_blockers fails closed",
			userVersion: 2,
			extraStmts:  testSchemaV2Extra,
			dropTables:  []string{"exactness_blockers"},
			wantSubstr:  "exactness_blockers",
		},
		{
			name:        "user_version 3 fails closed",
			userVersion: 3,
			extraStmts:  testSchemaV2Extra,
			wantSubstr:  "user_version=3",
		},
		{
			name:        "user_version 0 fails closed",
			userVersion: 0,
			wantSubstr:  "user_version=0",
		},
		{
			name:        "v1 missing raw_refs fails closed",
			userVersion: 1,
			dropTables:  []string{"raw_refs"},
			wantSubstr:  "raw_refs",
		},
	}

	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "bad.sqlite")
			createSchemaFixtureDB(t, dbPath, tc.userVersion, tc.extraStmts, tc.dropTables, nil)
			_, err := Open(ctx, dbPath)
			if !errors.Is(err, ErrSchemaMismatch) {
				t.Fatalf("Open() error = %v, want ErrSchemaMismatch", err)
			}
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("Open() error = %q, want substring %q", err.Error(), tc.wantSubstr)
			}
		})
	}
}

func TestCompilerGoEdgesNeverSetAllHopsSCIP(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "compiler_go.sqlite")
	wtRoot := t.TempDir()
	createSchemaFixtureDB(t, dbPath, 2, testSchemaV2Extra, nil, func(db *sql.DB) {
		seedSCIPGraphFixture(t, db, "wt1", wtRoot, [][4]string{
			{"uid:A", "uid:B", "pkg/a.go", ResolutionCompilerGo},
			{"uid:B", "uid:C", "pkg/b.go", ResolutionSCIP},
		}, `["pkg/a.go","pkg/b.go","pkg/c.go"]`)
	})

	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open(v2) error = %v", err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("store.Close(): %v", closeErr)
		}
	}()

	callees, total, err := store.GetCallees(ctx, "uid:A", 3, 20, 0)
	if err != nil || total != 2 || len(callees) != 2 {
		t.Fatalf("GetCallees(A) = (%+v, %d, %v)", callees, total, err)
	}
	for _, h := range callees {
		if h.AllHopsSCIP {
			t.Errorf("GetCallees(A) hit %s has AllHopsSCIP=true with compiler_go hop, want false", h.Symbol.UID)
		}
	}

	callers, total, err := store.GetCallers(ctx, "uid:C", 3, 20, 0)
	if err != nil || total != 2 || len(callers) != 2 {
		t.Fatalf("GetCallers(C) = (%+v, %d, %v)", callers, total, err)
	}
	byUID := make(map[string]TraversalHit, len(callers))
	for _, h := range callers {
		byUID[h.Symbol.UID] = h
	}
	if !byUID["uid:B"].AllHopsSCIP {
		t.Errorf("GetCallers(C) direct SCIP caller B AllHopsSCIP=false, want true")
	}
	if byUID["uid:A"].AllHopsSCIP {
		t.Errorf("GetCallers(C) depth-2 caller A via compiler_go AllHopsSCIP=true, want false")
	}
}

func TestFindDeadCodeExcludesSymbolRootsOnV2AndKeepsV1Compatible(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("v2 symbol_roots excludes rooted candidates without double-counting", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v2-roots.sqlite")
		wtRoot := t.TempDir()
		createSchemaFixtureDB(t, dbPath, 2, testSchemaV2Extra, nil, func(db *sql.DB) {
			seedRichFixture(t, db, "wt2", wtRoot, "sha2")
			// unusedHelper and decoratedDead are the two unreferenced candidates in seedRichFixture.
			// Insert two symbol_roots rows for unusedHelper (different root_kind) to prove no double-counting,
			// plus a symbol_roots row for already-called Compute to prove non-candidates are not counted.
			if _, err := db.Exec(`INSERT INTO symbol_roots(worktree_id, uid, path, root_category, root_kind, framework, detail) VALUES
				('wt2', 'pkg/core/core.go:function:unusedHelper', 'pkg/core/core.go', 'framework', 'http_handler', 'net/http', 'route1'),
				('wt2', 'pkg/core/core.go:function:unusedHelper', 'pkg/core/core.go', 'di', 'provider', 'wire', 'provider1'),
				('wt2', 'pkg/core/core.go:function:Compute', 'pkg/core/core.go', 'entrypoint', 'exported', '', 'called')`); err != nil {
				t.Fatalf("insert symbol_roots: %v", err)
			}
		})

		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(v2) error = %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		res, err := store.FindDeadCode(ctx, DeadCodeQuery{Limit: 10})
		if err != nil {
			t.Fatalf("FindDeadCode(v2) error = %v", err)
		}
		if res.SymbolRootsExcluded != 1 {
			t.Errorf("FindDeadCode(v2).SymbolRootsExcluded = %d, want 1", res.SymbolRootsExcluded)
		}
		if res.Total != 1 || len(res.Items) != 1 || res.Items[0].Name != "decoratedDead" {
			t.Errorf("FindDeadCode(v2) = %+v, want only decoratedDead", res)
		}

		// Excluding @route as well leaves zero dead-code candidates while still reporting 1 symbol_roots exclusion.
		resNone, err := store.FindDeadCode(ctx, DeadCodeQuery{ExcludeDecoratedWith: []string{"@route"}, Limit: 10})
		if err != nil {
			t.Fatalf("FindDeadCode(v2, @route) error = %v", err)
		}
		if resNone.Total != 0 || len(resNone.Items) != 0 || resNone.SymbolRootsExcluded != 1 {
			t.Errorf("FindDeadCode(v2, @route) = %+v, want total=0 items=0 SymbolRootsExcluded=1", resNone)
		}
	})

	t.Run("v1 DB without symbol_roots table works cleanly with SymbolRootsExcluded == 0", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "v1-dead.sqlite")
		wtRoot := t.TempDir()
		createSchemaFixtureDB(t, dbPath, 1, nil, nil, func(db *sql.DB) {
			seedRichFixture(t, db, "wt1", wtRoot, "sha1")
		})
		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open(v1) error = %v", err)
		}
		defer func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		}()

		res, err := store.FindDeadCode(ctx, DeadCodeQuery{Limit: 10})
		if err != nil {
			t.Fatalf("FindDeadCode(v1) error = %v", err)
		}
		if res.SymbolRootsExcluded != 0 || res.Total != 2 || len(res.Items) != 2 {
			t.Errorf("FindDeadCode(v1) = %+v, want total=2 items=2 SymbolRootsExcluded=0", res)
		}
	})
}
