// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localmcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
)

func (m *managedLocalReader) isOpen() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.store != nil
}

func TestManagedLocalReaderStaleRefreshClosesHandleBeforeCallback(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	srcV1 := []byte("package main\nfunc Hello() {}\n")
	helloPath := filepath.Join(wtRoot, "hello.go")
	if err := os.WriteFile(helloPath, srcV1, 0o644); err != nil {
		t.Fatalf("WriteFile(v1): %v", err)
	}
	internalID, err := localsqlite.ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}
	seedTestSQLiteDB(t, internalID.DBPath, internalID.WorktreeID, internalID.WorktreeRoot, "Hello", srcV1)

	ctx := context.Background()
	var handleWasClosedInCallback bool
	var refreshCount int
	var r *managedLocalReader
	srcV2 := []byte("package main\nfunc UpdatedSymbol() {}\n")
	r = newManagedLocalReader(internalID, func(_ context.Context, root string) error {
		refreshCount++
		handleWasClosedInCallback = !r.isOpen()
		if root != internalID.WorktreeRoot {
			t.Errorf("callback worktreeRoot = %q, want %q", root, internalID.WorktreeRoot)
		}
		seedTestSQLiteDB(t, internalID.DBPath, internalID.WorktreeID, internalID.WorktreeRoot, "UpdatedSymbol", srcV2)
		return nil
	}, "", quietLogger())
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Errorf("r.Close(): %v", closeErr)
		}
	}()

	// Open handle with an initial query.
	if syms, _, findErr := r.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Hello"}); findErr != nil || len(syms) != 1 {
		t.Fatalf("initial FindSymbols = (%d, %v), want 1 symbol", len(syms), findErr)
	}
	if !r.isOpen() {
		t.Fatal("expected read-only handle to be open before stale refresh")
	}

	// Mutate source file with a distinct mtime so CheckFreshness reports stale.
	if err := os.WriteFile(helloPath, srcV2, 0o644); err != nil {
		t.Fatalf("WriteFile(v2): %v", err)
	}
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(helloPath, future, future); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	if err := r.EnsureFresh(ctx); err != nil {
		t.Fatalf("EnsureFresh(stale) = %v", err)
	}
	if refreshCount != 1 {
		t.Fatalf("refreshCount = %d, want 1", refreshCount)
	}
	if !handleWasClosedInCallback {
		t.Fatal("read-only SQLite handle must be closed before RefreshIndex is invoked")
	}
	if !r.isOpen() {
		t.Fatal("read-only SQLite handle must be reopened after RefreshIndex succeeds")
	}

	syms, _, err := r.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "UpdatedSymbol"})
	if err != nil || len(syms) != 1 {
		t.Fatalf("FindSymbols(UpdatedSymbol) = (%d, %v), want 1 symbol", len(syms), err)
	}
}

func TestManagedLocalReaderAllMethods(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	src := []byte("package main\nfunc Hello() {}\n")
	if err := os.WriteFile(filepath.Join(wtRoot, "hello.go"), src, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	id, err := localsqlite.ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}
	seedTestSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, "Hello", src)

	ctx := context.Background()
	r := newManagedLocalReader(id, nil, "", quietLogger())
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Errorf("r.Close(): %v", closeErr)
		}
	}()

	if r.WorktreeRoot() != id.WorktreeRoot {
		t.Fatalf("WorktreeRoot = %q, want %q", r.WorktreeRoot(), id.WorktreeRoot)
	}
	if err := r.EnsureFresh(ctx); err != nil {
		t.Fatalf("EnsureFresh(already fresh) = %v", err)
	}
	if _, _, err := r.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Hello"}); err != nil {
		t.Fatalf("FindSymbols: %v", err)
	}
	if _, err := r.SymbolsByFileRanges(ctx, "hello.go", nil); err != nil {
		t.Fatalf("SymbolsByFileRanges: %v", err)
	}
	if _, _, err := r.GetCallers(ctx, "hello.go:function:Hello", 2, 10, 0); err != nil {
		t.Fatalf("GetCallers: %v", err)
	}
	if _, _, err := r.GetCallees(ctx, "hello.go:function:Hello", 2, 10, 0); err != nil {
		t.Fatalf("GetCallees: %v", err)
	}
	if _, _, err := r.FindCallChains(ctx, "hello.go:function:Hello", "hello.go:function:Other", 3, 5, 0); err != nil {
		t.Fatalf("FindCallChains: %v", err)
	}
	if _, err := r.FindDeadCode(ctx, localsqlite.DeadCodeQuery{Limit: 10}); err != nil {
		t.Fatalf("FindDeadCode: %v", err)
	}
	if _, err := r.LoadDeadCodeSnapshot(ctx); !errors.Is(err, localsqlite.ErrSchemaMismatch) {
		t.Fatalf("LoadDeadCodeSnapshot(v1) err = %v, want ErrSchemaMismatch", err)
	}
	if _, err := r.TopHubs(ctx, 5); err != nil {
		t.Fatalf("TopHubs: %v", err)
	}
	if _, err := r.ModuleClusters(ctx, 5); err != nil {
		t.Fatalf("ModuleClusters: %v", err)
	}
	if _, err := r.Status(ctx); err != nil {
		t.Fatalf("Status: %v", err)
	}
	if _, err := r.CheckFreshness(ctx, id.WorktreeRoot); err != nil {
		t.Fatalf("CheckFreshness: %v", err)
	}

	// Missing DB propagates ErrNotIndexed on every Reader method.
	missingID := id
	missingID.DBPath = filepath.Join(t.TempDir(), "missing.sqlite")
	missing := newManagedLocalReader(missingID, nil, "", quietLogger())
	defer func() {
		if closeErr := missing.Close(); closeErr != nil {
			t.Errorf("missing.Close(): %v", closeErr)
		}
	}()
	if _, _, err := missing.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Hello"}); !errors.Is(err, localsqlite.ErrNotIndexed) {
		t.Fatalf("FindSymbols(missing) = %v, want ErrNotIndexed", err)
	}
	if _, err := missing.SymbolsByFileRanges(ctx, "hello.go", nil); err == nil {
		t.Fatal("SymbolsByFileRanges(missing) expected error")
	}
	if _, _, err := missing.GetCallers(ctx, "u", 2, 10, 0); err == nil {
		t.Fatal("GetCallers(missing) expected error")
	}
	if _, _, err := missing.GetCallees(ctx, "u", 2, 10, 0); err == nil {
		t.Fatal("GetCallees(missing) expected error")
	}
	if _, _, err := missing.FindCallChains(ctx, "u1", "u2", 2, 5, 0); err == nil {
		t.Fatal("FindCallChains(missing) expected error")
	}
	if _, err := missing.FindDeadCode(ctx, localsqlite.DeadCodeQuery{Limit: 10}); err == nil {
		t.Fatal("FindDeadCode(missing) expected error")
	}
	if _, err := missing.LoadDeadCodeSnapshot(ctx); err == nil {
		t.Fatal("LoadDeadCodeSnapshot(missing) expected error")
	}
	if _, err := missing.TopHubs(ctx, 5); err == nil {
		t.Fatal("TopHubs(missing) expected error")
	}
	if _, err := missing.ModuleClusters(ctx, 5); err == nil {
		t.Fatal("ModuleClusters(missing) expected error")
	}
	if _, err := missing.Status(ctx); err == nil {
		t.Fatal("Status(missing) expected error")
	}
	if _, err := missing.CheckFreshness(ctx, missingID.WorktreeRoot); err == nil {
		t.Fatal("CheckFreshness(missing) expected error")
	}
}
