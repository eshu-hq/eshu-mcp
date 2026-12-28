// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStatusCoverageMetadataReaders(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	openWithMeta := func(t *testing.T, extraMeta map[string]string) *Store {
		t.Helper()
		dbPath := filepath.Join(t.TempDir(), "coverage_meta.sqlite")
		wtRoot := t.TempDir()
		createFixtureDB(t, dbPath, 1, func(db *sql.DB) {
			seedSCIPGraphFixture(t, db, "wt1", wtRoot, nil, "")
			for k, v := range extraMeta {
				if _, err := db.Exec(`INSERT OR REPLACE INTO meta(key, value) VALUES (?, ?)`, k, v); err != nil {
					t.Fatalf("insert meta %q: %v", k, err)
				}
			}
		})
		store, err := Open(ctx, dbPath)
		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		t.Cleanup(func() {
			if closeErr := store.Close(); closeErr != nil {
				t.Errorf("store.Close(): %v", closeErr)
			}
		})
		return store
	}

	t.Run("missing coverage meta keys return empty and zero", func(t *testing.T) {
		store := openWithMeta(t, nil)
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if len(st.SkippedFiles) != 0 || st.UnsupportedFileCount != 0 || len(st.UnsupportedExtensions) != 0 {
			t.Fatalf("unexpected non-empty coverage fields: %+v", st)
		}
	})

	t.Run("reads skipped_files, unsupported_files array, and unsupported_extensions map", func(t *testing.T) {
		store := openWithMeta(t, map[string]string{
			"skipped_files:wt1":          `["./pkg/b.go", "pkg/a.go", "pkg/b.go", "", "."]`,
			"unsupported_files:wt1":      `["./docs/schema.proto", "docs/schema.proto", "scripts/build.sh", ""]`,
			"unsupported_extensions:wt1": `{".sh": 1, ".proto": 2, ".ignored": 0}`,
		})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if !slices.Equal(st.SkippedFiles, []string{"pkg/a.go", "pkg/b.go"}) {
			t.Errorf("SkippedFiles = %v, want [pkg/a.go pkg/b.go]", st.SkippedFiles)
		}
		// unsupported_files is explicitly present (2 unique paths), so map sum (3) does not override it.
		if st.UnsupportedFileCount != 2 {
			t.Errorf("UnsupportedFileCount = %d, want 2", st.UnsupportedFileCount)
		}
		if !slices.Equal(st.UnsupportedExtensions, []string{".proto", ".sh"}) {
			t.Errorf("UnsupportedExtensions = %v, want [.proto .sh]", st.UnsupportedExtensions)
		}
	})

	t.Run("reads unsupported_files non-negative integer and unsupported_extensions string list", func(t *testing.T) {
		store := openWithMeta(t, map[string]string{
			"unsupported_files:wt1":      `4`,
			"unsupported_extensions:wt1": `[".yaml", ".proto", ".yaml", "  "]`,
		})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.UnsupportedFileCount != 4 {
			t.Errorf("UnsupportedFileCount = %d, want 4", st.UnsupportedFileCount)
		}
		if !slices.Equal(st.UnsupportedExtensions, []string{".proto", ".yaml"}) {
			t.Errorf("UnsupportedExtensions = %v, want [.proto .yaml]", st.UnsupportedExtensions)
		}
	})

	t.Run("sums unsupported_extensions map counts into UnsupportedFileCount when unsupported_files is absent", func(t *testing.T) {
		store := openWithMeta(t, map[string]string{
			"unsupported_extensions:wt1": `{".rb": 2, ".proto": 3, ".empty": 0}`,
		})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.UnsupportedFileCount != 5 {
			t.Errorf("UnsupportedFileCount = %d, want 5", st.UnsupportedFileCount)
		}
		if !slices.Equal(st.UnsupportedExtensions, []string{".proto", ".rb"}) {
			t.Errorf("UnsupportedExtensions = %v, want [.proto .rb]", st.UnsupportedExtensions)
		}
	})

	t.Run("empty valid JSON containers yield zero and empty slices", func(t *testing.T) {
		store := openWithMeta(t, map[string]string{
			"skipped_files:wt1":          `[]`,
			"unsupported_files:wt1":      `0`,
			"unsupported_extensions:wt1": `{}`,
		})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if len(st.SkippedFiles) != 0 || st.UnsupportedFileCount != 0 || len(st.UnsupportedExtensions) != 0 {
			t.Fatalf("expected empty/zero coverage metadata, got %+v", st)
		}
	})

	t.Run("fails closed on malformed JSON, wrong types, or negative integers", func(t *testing.T) {
		badCases := []struct {
			name string
			key  string
			val  string
		}{
			{"skipped malformed json", "skipped_files:wt1", `{corrupt`},
			{"skipped null", "skipped_files:wt1", `null`},
			{"skipped object", "skipped_files:wt1", `{}`},
			{"skipped null element", "skipped_files:wt1", `["a.go", null]`},
			{"skipped numeric element", "skipped_files:wt1", `[1]`},
			{"skipped blank", "skipped_files:wt1", `   `},
			{"unsupported_files malformed json", "unsupported_files:wt1", `[corrupt`},
			{"unsupported_files negative int", "unsupported_files:wt1", `-1`},
			{"unsupported_files float", "unsupported_files:wt1", `1.5`},
			{"unsupported_files null", "unsupported_files:wt1", `null`},
			{"unsupported_files string", "unsupported_files:wt1", `"3"`},
			{"unsupported_files object", "unsupported_files:wt1", `{}`},
			{"unsupported_files bool", "unsupported_files:wt1", `true`},
			{"unsupported_files null element", "unsupported_files:wt1", `["a.proto", null]`},
			{"unsupported_extensions malformed json", "unsupported_extensions:wt1", `{corrupt`},
			{"unsupported_extensions null", "unsupported_extensions:wt1", `null`},
			{"unsupported_extensions int", "unsupported_extensions:wt1", `42`},
			{"unsupported_extensions negative count", "unsupported_extensions:wt1", `{".rb": -1}`},
			{"unsupported_extensions float count", "unsupported_extensions:wt1", `{".rb": 1.5}`},
			{"unsupported_extensions null count", "unsupported_extensions:wt1", `{".rb": null}`},
			{"unsupported_extensions string count", "unsupported_extensions:wt1", `{".rb": "2"}`},
			{"unsupported_extensions null element", "unsupported_extensions:wt1", `[".rb", null]`},
		}

		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				store := openWithMeta(t, map[string]string{tc.key: tc.val})
				_, err := store.Status(ctx)
				if err == nil {
					t.Fatalf("Status() with %s=%s succeeded, want fail-closed error", tc.key, tc.val)
				}
				if !strings.Contains(err.Error(), tc.key) {
					t.Errorf("Status() error %q should reference meta key %q", err.Error(), tc.key)
				}
			})
		}
	})
}
