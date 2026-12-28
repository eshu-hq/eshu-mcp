// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localmcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
)

func TestManagedLocalReaderEnsureFreshCanceledAndNilContext(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	srcV1 := []byte("package main\nfunc Hello() {}\n")
	helloPath := filepath.Join(wtRoot, "hello.go")
	if err := os.WriteFile(helloPath, srcV1, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	id, err := localsqlite.ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}

	var refreshCalls atomic.Int32
	r := newManagedLocalReader(id, func(_ context.Context, _ string) error {
		refreshCalls.Add(1)
		return nil
	}, "", quietLogger())
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Errorf("r.Close(): %v", closeErr)
		}
	}()

	// Nil context returns clear error without panicking or refreshing.
	var nilCtx context.Context
	if err := r.EnsureFresh(nilCtx); !errors.Is(err, errContextRequired) {
		t.Fatalf("EnsureFresh(nil) = %v, want errContextRequired", err)
	}
	if _, _, err := r.FindSymbols(nilCtx, localsqlite.SymbolQuery{Symbol: "Hello"}); !errors.Is(err, errContextRequired) {
		t.Fatalf("FindSymbols(nil) = %v, want errContextRequired", err)
	}
	if _, err := r.Status(nilCtx); !errors.Is(err, errContextRequired) {
		t.Fatalf("Status(nil) = %v, want errContextRequired", err)
	}

	// Pre-canceled context on missing DB returns context.Canceled without invoking RefreshIndex.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.EnsureFresh(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("EnsureFresh(canceled, missing DB) = %v, want context.Canceled", err)
	}

	// Expired deadline returns context.DeadlineExceeded without invoking RefreshIndex.
	expiredCtx, expiredCancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer expiredCancel()
	if err := r.EnsureFresh(expiredCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("EnsureFresh(expired) = %v, want context.DeadlineExceeded", err)
	}

	// Pre-canceled context on stale open DB returns context.Canceled and keeps handle open.
	seedTestSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, "Hello", srcV1)
	if _, _, err := r.FindSymbols(context.Background(), localsqlite.SymbolQuery{Symbol: "Hello"}); err != nil {
		t.Fatalf("initial FindSymbols: %v", err)
	}
	if err := os.WriteFile(helloPath, []byte("package main\nfunc Changed() {}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(v2): %v", err)
	}
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(helloPath, future, future); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if err := r.EnsureFresh(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("EnsureFresh(canceled, stale DB) = %v, want context.Canceled", err)
	}
	if !r.isOpen() {
		t.Fatal("canceled EnsureFresh must not close existing handle")
	}
	if got := refreshCalls.Load(); got != 0 {
		t.Fatalf("refreshCalls = %d, want 0", got)
	}

	// Context canceled while waiting on refreshMu must not invoke RefreshIndex.
	inRefresh := make(chan struct{})
	releaseRefresh := make(chan struct{})
	var waiterCalls atomic.Int32
	waitID := id
	waitID.DBPath = filepath.Join(t.TempDir(), "waiter.sqlite")
	waiter := newManagedLocalReader(waitID, func(_ context.Context, _ string) error {
		if waiterCalls.Add(1) == 1 {
			close(inRefresh)
			<-releaseRefresh
			seedTestSQLiteDB(t, waitID.DBPath, waitID.WorktreeID, waitID.WorktreeRoot, "Hello", srcV1)
		}
		return nil
	}, "", quietLogger())
	defer func() {
		if closeErr := waiter.Close(); closeErr != nil {
			t.Errorf("waiter.Close(): %v", closeErr)
		}
	}()

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- waiter.EnsureFresh(context.Background())
	}()
	<-inRefresh

	waitCtx, cancelWait := context.WithCancel(context.Background())
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- waiter.EnsureFresh(waitCtx)
	}()
	time.Sleep(15 * time.Millisecond)
	cancelWait()
	close(releaseRefresh)

	if err := <-firstDone; err != nil {
		t.Fatalf("first EnsureFresh = %v", err)
	}
	if err := <-secondDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("second EnsureFresh = %v, want context.Canceled", err)
	}
	if got := waiterCalls.Load(); got != 1 {
		t.Fatalf("waiterCalls = %d, want 1", got)
	}

	// Context canceled during RefreshIndex (even if callback returns nil) aborts before reopen.
	postCtx, postCancel := context.WithCancel(context.Background())
	postID := id
	postID.DBPath = filepath.Join(t.TempDir(), "post.sqlite")
	postReader := newManagedLocalReader(postID, func(_ context.Context, _ string) error {
		postCancel()
		return nil
	}, "", quietLogger())
	defer func() {
		if closeErr := postReader.Close(); closeErr != nil {
			t.Errorf("postReader.Close(): %v", closeErr)
		}
	}()
	if err := postReader.EnsureFresh(postCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("EnsureFresh(canceled inside callback) = %v, want context.Canceled", err)
	}
}

func TestManagedLocalReaderConcurrentEnsureFreshAndReads(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("ESHU_HOME", homeDir)

	wtRoot := t.TempDir()
	srcV1 := []byte("package main\nfunc Hello() {}\n")
	srcV2 := []byte("package main\nfunc Updated() {}\n")
	helloPath := filepath.Join(wtRoot, "hello.go")
	if err := os.WriteFile(helloPath, srcV1, 0o644); err != nil {
		t.Fatalf("WriteFile(v1): %v", err)
	}
	id, err := localsqlite.ResolveWorktreeIdentity(wtRoot)
	if err != nil {
		t.Fatalf("ResolveWorktreeIdentity: %v", err)
	}
	seedTestSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, "Hello", srcV1)

	// Part 1: Deterministic barrier proving a concurrent read cannot open/cache
	// a pre-refresh handle while RefreshIndex is in progress.
	inRefresh := make(chan struct{})
	releaseRefresh := make(chan struct{})
	barrierReader := newManagedLocalReader(id, func(_ context.Context, _ string) error {
		close(inRefresh)
		<-releaseRefresh
		seedTestSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, "Updated", srcV2)
		return nil
	}, "", quietLogger())
	defer func() {
		if closeErr := barrierReader.Close(); closeErr != nil {
			t.Errorf("barrierReader.Close(): %v", closeErr)
		}
	}()

	ctx := context.Background()
	if _, _, err := barrierReader.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Hello"}); err != nil {
		t.Fatalf("warm FindSymbols: %v", err)
	}
	if err := os.WriteFile(helloPath, srcV2, 0o644); err != nil {
		t.Fatalf("WriteFile(v2): %v", err)
	}
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(helloPath, future, future); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	refreshDone := make(chan error, 1)
	go func() {
		refreshDone <- barrierReader.EnsureFresh(ctx)
	}()
	<-inRefresh

	readDone := make(chan []localsqlite.SymbolRecord, 1)
	readErr := make(chan error, 1)
	go func() {
		syms, _, findErr := barrierReader.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Updated"})
		readErr <- findErr
		readDone <- syms
	}()

	select {
	case err := <-readErr:
		t.Fatalf("FindSymbols completed mid-refresh (err=%v); must wait for refreshMu", err)
	case <-time.After(25 * time.Millisecond):
		// Expected: reader is blocked on refreshMu.RLock while refresh holds refreshMu.Lock.
	}
	if barrierReader.isOpen() {
		t.Fatal("store was reopened mid-refresh while RefreshIndex was running")
	}

	close(releaseRefresh)
	if err := <-refreshDone; err != nil {
		t.Fatalf("EnsureFresh: %v", err)
	}
	if err := <-readErr; err != nil {
		t.Fatalf("concurrent FindSymbols after refresh: %v", err)
	}
	if syms := <-readDone; len(syms) != 1 || syms[0].Name != "Updated" {
		t.Fatalf("concurrent FindSymbols = %+v, want Updated", syms)
	}

	// Part 2: Hammer concurrent reads + repeated EnsureFresh refreshes under -race.
	var version atomic.Int32
	stressReader := newManagedLocalReader(id, func(_ context.Context, _ string) error {
		v := version.Add(1)
		body := []byte("package main\nfunc Updated() {}\n")
		if v%2 == 1 {
			body = srcV2
		}
		seedTestSQLiteDB(t, id.DBPath, id.WorktreeID, id.WorktreeRoot, "Updated", body)
		return nil
	}, "", quietLogger())
	defer func() {
		if closeErr := stressReader.Close(); closeErr != nil {
			t.Errorf("stressReader.Close(): %v", closeErr)
		}
	}()

	stop := make(chan struct{})
	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					if _, _, qErr := stressReader.FindSymbols(ctx, localsqlite.SymbolQuery{Symbol: "Updated"}); qErr != nil {
						errCh <- qErr
						return
					}
					if _, qErr := stressReader.Status(ctx); qErr != nil {
						errCh <- qErr
						return
					}
				}
			}
		}()
	}

	for i := 1; i <= 5; i++ {
		ts := time.Now().Add(time.Duration(i+10) * time.Second)
		if err := os.Chtimes(helloPath, ts, ts); err != nil {
			t.Fatalf("Chtimes(%d): %v", i, err)
		}
		if err := stressReader.EnsureFresh(ctx); err != nil {
			t.Fatalf("EnsureFresh(%d): %v", i, err)
		}
	}
	close(stop)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent reader error during refresh: %v", err)
	}
}

func TestManagedLocalReaderRemediationHint(t *testing.T) {
	t.Parallel()

	wtRoot := t.TempDir()
	id := localsqlite.WorktreeIdentity{
		WorktreeRoot: wtRoot,
		DBPath:       filepath.Join(t.TempDir(), "missing.sqlite"),
	}

	defaultReader := newManagedLocalReader(id, nil, "", quietLogger())
	_, _, err := defaultReader.FindSymbols(context.Background(), localsqlite.SymbolQuery{Symbol: "Hello"})
	if !errors.Is(err, localsqlite.ErrNotIndexed) {
		t.Fatalf("defaultReader err = %v, want ErrNotIndexed", err)
	}
	if !strings.Contains(err.Error(), "eshu-local index --worktree "+wtRoot) ||
		!strings.Contains(err.Error(), "eshu local index --worktree "+wtRoot) {
		t.Fatalf("default remediation hint missing expected commands: %v", err)
	}

	customHint := `run "my-indexer local index --worktree ` + wtRoot + `" or configure --indexer-binary / ESHU_LOCAL_INDEXER_BIN`
	customReader := newManagedLocalReader(id, nil, customHint, quietLogger())
	_, _, err = customReader.FindSymbols(context.Background(), localsqlite.SymbolQuery{Symbol: "Hello"})
	if !errors.Is(err, localsqlite.ErrNotIndexed) {
		t.Fatalf("customReader err = %v, want ErrNotIndexed", err)
	}
	if !strings.Contains(err.Error(), customHint) {
		t.Fatalf("custom remediation hint = %v, want substring %q", err, customHint)
	}
}
