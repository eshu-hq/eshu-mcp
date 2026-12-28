// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localsqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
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

func openCoverageMetaStore(t *testing.T, extraMeta map[string]string) *Store {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "canonical_meta.sqlite")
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

func TestStatusCanonicalUnsupportedFilesObject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("total zero empty by_extension maps to zero and nil slices", func(t *testing.T) {
		store := openCoverageMetaStore(t, map[string]string{
			"unsupported_files:wt1": `{"total":0,"by_extension":{}}`,
		})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.UnsupportedFileCount != 0 || st.UnsupportedExtensions != nil || st.UnsupportedByExtension != nil {
			t.Fatalf("got count=%d ext=%v byExt=%v, want 0/nil/nil", st.UnsupportedFileCount, st.UnsupportedExtensions, st.UnsupportedByExtension)
		}
	})

	t.Run("total two by_extension extracts count sorted extensions and map", func(t *testing.T) {
		store := openCoverageMetaStore(t, map[string]string{
			"unsupported_files:wt1": `{"total":3,"by_extension":{".vue":2,".astro":1}}`,
		})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.UnsupportedFileCount != 3 {
			t.Errorf("UnsupportedFileCount = %d, want 3", st.UnsupportedFileCount)
		}
		if !slices.Equal(st.UnsupportedExtensions, []string{".astro", ".vue"}) {
			t.Errorf("UnsupportedExtensions = %v, want [.astro .vue]", st.UnsupportedExtensions)
		}
		if want := map[string]int{".astro": 1, ".vue": 2}; !reflect.DeepEqual(st.UnsupportedByExtension, want) {
			t.Errorf("UnsupportedByExtension = %v, want %v", st.UnsupportedByExtension, want)
		}
	})

	t.Run("fails closed on malformed canonical objects", func(t *testing.T) {
		bad := []string{
			`{"by_extension":{".vue":1}}`,
			`{"total":-1,"by_extension":{}}`,
			`{"total":1.5,"by_extension":{}}`,
			`{"total":"2","by_extension":{}}`,
			`{"total":null,"by_extension":{}}`,
			`{"total":1,"by_extension":{".vue":-1}}`,
			`{"total":1,"by_extension":{".vue":1.5}}`,
			`{"total":1,"by_extension":{".vue":"1"}}`,
			`{"total":1,"by_extension":null}`,
			`{"total":1,"by_extension":[],"extra":1}`,
			`{"total":1,"by_extension":{},"unknown":true}`,
			`{"total":1,`,
		}
		for _, val := range bad {
			store := openCoverageMetaStore(t, map[string]string{"unsupported_files:wt1": val})
			if _, err := store.Status(ctx); err == nil {
				t.Errorf("Status() with unsupported_files=%s succeeded, want fail-closed", val)
			} else if !strings.Contains(err.Error(), "unsupported_files:wt1") {
				t.Errorf("error %q should reference unsupported_files:wt1", err.Error())
			}
		}
	})
}

func TestStatusSkippedFileBlockers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("valid blockers sorted deterministically", func(t *testing.T) {
		store := openCoverageMetaStore(t, map[string]string{
			"skipped_file_blockers:wt1": `[{"path":"z.go","blocker_kind":"skipped_source_file","detail":"too big"},{"path":"big.go","blocker_kind":"skipped_source_file","detail":"exceeds max_file_bytes (1048576)"},{"path":"big.go","blocker_kind":"parse_error","detail":"bad"}]`,
		})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		want := []SkippedFileBlocker{
			{Path: "big.go", BlockerKind: "parse_error", Detail: "bad"},
			{Path: "big.go", BlockerKind: "skipped_source_file", Detail: "exceeds max_file_bytes (1048576)"},
			{Path: "z.go", BlockerKind: "skipped_source_file", Detail: "too big"},
		}
		if !reflect.DeepEqual(st.SkippedFileBlockers, want) {
			t.Fatalf("SkippedFileBlockers = %+v, want %+v", st.SkippedFileBlockers, want)
		}
	})

	t.Run("empty array yields nil", func(t *testing.T) {
		store := openCoverageMetaStore(t, map[string]string{"skipped_file_blockers:wt1": `[]`})
		st, err := store.Status(ctx)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if st.SkippedFileBlockers != nil {
			t.Fatalf("SkippedFileBlockers = %+v, want nil", st.SkippedFileBlockers)
		}
	})

	t.Run("fails closed on malformed blockers", func(t *testing.T) {
		bad := []string{
			`{corrupt`, `null`, `{}`, `[null]`, `["big.go"]`, `[1]`,
			`[{"blocker_kind":"skipped_source_file","detail":"x"}]`,
			`[{"path":"","blocker_kind":"skipped_source_file"}]`,
			`[{"path":"big.go"}]`,
			`[{"path":"big.go","blocker_kind":""}]`,
			`[{"path":null,"blocker_kind":"skipped_source_file"}]`,
			`[{"path":"big.go","blocker_kind":null}]`,
		}
		for _, val := range bad {
			store := openCoverageMetaStore(t, map[string]string{"skipped_file_blockers:wt1": val})
			if _, err := store.Status(ctx); err == nil {
				t.Errorf("Status() with skipped_file_blockers=%s succeeded, want fail-closed", val)
			} else if !strings.Contains(err.Error(), "skipped_file_blockers:wt1") {
				t.Errorf("error %q should reference skipped_file_blockers:wt1", err.Error())
			}
		}
	})
}

func TestReadGoPackageNameAndPopulateSnapshot(t *testing.T) {
	t.Parallel()

	wtRoot := t.TempDir()
	goodSrc := []byte("package libmain\nfunc main() {}\n")
	goodSum := sha256.Sum256(goodSrc)
	goodHash := hex.EncodeToString(goodSum[:])
	if err := os.WriteFile(filepath.Join(wtRoot, "good.go"), goodSrc, 0o600); err != nil {
		t.Fatalf("write good.go: %v", err)
	}
	badSrc := []byte("not valid go syntax\n")
	badSum := sha256.Sum256(badSrc)
	badHash := hex.EncodeToString(badSum[:])
	if err := os.WriteFile(filepath.Join(wtRoot, "bad.go"), badSrc, 0o600); err != nil {
		t.Fatalf("write bad.go: %v", err)
	}

	if got := readGoPackageName(wtRoot, "good.go", goodHash); got != "libmain" {
		t.Fatalf("readGoPackageName(good) = %q, want libmain", got)
	}
	if got := readGoPackageName(wtRoot, "good.go", ""); got != "" {
		t.Fatalf("readGoPackageName(empty hash) = %q, want empty", got)
	}
	if got := readGoPackageName(wtRoot, "good.go", "deadbeef"); got != "" {
		t.Fatalf("readGoPackageName(hash mismatch) = %q, want empty", got)
	}
	if got := readGoPackageName(wtRoot, "../outside.go", goodHash); got != "" {
		t.Fatalf("readGoPackageName(escape) = %q, want empty", got)
	}
	if got := readGoPackageName(wtRoot, "missing.go", goodHash); got != "" {
		t.Fatalf("readGoPackageName(missing) = %q, want empty", got)
	}
	if got := readGoPackageName(wtRoot, "bad.go", badHash); got != "" {
		t.Fatalf("readGoPackageName(unparseable) = %q, want empty", got)
	}

	files := []exactdeadcode.FileRecord{
		{Path: "good.go", Language: "go", ContentHash: goodHash},
		{Path: "readme.md", Language: "markdown", ContentHash: goodHash},
	}
	populateSnapshotGoPackageNames("", files)
	if files[0].PackageName != "" {
		t.Fatalf("empty worktreeRoot populated PackageName = %q", files[0].PackageName)
	}
	populateSnapshotGoPackageNames(wtRoot, files)
	if files[0].PackageName != "libmain" {
		t.Fatalf("files[0].PackageName = %q, want libmain", files[0].PackageName)
	}
	if files[1].PackageName != "" {
		t.Fatalf("non-Go files[1].PackageName = %q, want empty", files[1].PackageName)
	}
}
