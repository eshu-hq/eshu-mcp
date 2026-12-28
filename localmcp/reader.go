// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localmcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-mcp/internal/localstdio"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
)

// managedLocalReader lazily opens and safely reloads the read-only SQLite
// store across cold-start and auto-index refreshes.
//
// Lock ordering is strictly refreshMu -> mu:
//   - Query reads hold refreshMu.RLock across getOrOpen and the store query so
//     neither Close nor EnsureFresh can close an in-flight handle, and no reader
//     can open/cache a pre-refresh handle while RefreshIndex runs.
//   - EnsureFresh and Close hold refreshMu.Lock around closing, refreshing, and
//     reopening the SQLite handle.
//   - mu guards m.store pointer swaps and lazy open initialization.
type managedLocalReader struct {
	identity        localsqlite.WorktreeIdentity
	refreshIndex    func(ctx context.Context, worktreeRoot string) error
	remediationHint string
	logger          *slog.Logger

	refreshMu sync.RWMutex
	mu        sync.RWMutex
	store     *localsqlite.Store
}

var (
	_ localsqlite.Reader     = (*managedLocalReader)(nil)
	_ localstdio.AutoIndexer = (*managedLocalReader)(nil)
)

func newManagedLocalReader(
	identity localsqlite.WorktreeIdentity,
	refreshIndex func(ctx context.Context, worktreeRoot string) error,
	remediationHint string,
	logger *slog.Logger,
) *managedLocalReader {
	return &managedLocalReader{
		identity:        identity,
		refreshIndex:    refreshIndex,
		remediationHint: strings.TrimSpace(remediationHint),
		logger:          logger,
	}
}

func (m *managedLocalReader) WorktreeRoot() string {
	return m.identity.WorktreeRoot
}

func (m *managedLocalReader) Close() error {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()
	return m.closeStoreLocked()
}

func (m *managedLocalReader) closeStoreLocked() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.store == nil {
		return nil
	}
	err := m.store.Close()
	m.store = nil
	return err
}

func (m *managedLocalReader) openRemediationHint() string {
	if m.remediationHint != "" {
		return m.remediationHint
	}
	return fmt.Sprintf(
		"run %q or %q to build the local index",
		fmt.Sprintf("eshu-local index --worktree %s", m.identity.WorktreeRoot),
		fmt.Sprintf("eshu local index --worktree %s", m.identity.WorktreeRoot),
	)
}

func (m *managedLocalReader) getOrOpen(ctx context.Context) (*localsqlite.Store, error) {
	m.mu.RLock()
	st := m.store
	m.mu.RUnlock()
	if st != nil {
		return st, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.store != nil {
		return m.store, nil
	}
	opened, err := localsqlite.Open(
		ctx,
		m.identity.DBPath,
		localsqlite.WithWorktreeIdentity(m.identity),
		localsqlite.WithLogger(m.logger),
	)
	if err != nil {
		return nil, fmt.Errorf("%w (%s)", err, m.openRemediationHint())
	}
	m.store = opened
	return opened, nil
}

func (m *managedLocalReader) EnsureFresh(ctx context.Context) error {
	if ctx == nil {
		return errContextRequired
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	st, openErr := m.getOrOpen(ctx)
	if openErr == nil {
		report, freshErr := st.CheckFreshness(ctx, m.identity.WorktreeRoot)
		if freshErr == nil && report.State == "fresh" {
			return nil
		}
		if errors.Is(freshErr, context.Canceled) || errors.Is(freshErr, context.DeadlineExceeded) {
			return freshErr
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if m.refreshIndex == nil {
		return fmt.Errorf("auto-index refresh callback is not configured for %q", m.identity.WorktreeRoot)
	}

	// Close any existing read-only handle before RefreshIndex updates or rebuilds the SQLite file.
	if closeErr := m.closeStoreLocked(); closeErr != nil && m.logger != nil {
		m.logger.Warn("close stale sqlite reader before auto-index", "error", closeErr)
	}

	if err := m.refreshIndex(ctx, m.identity.WorktreeRoot); err != nil {
		return fmt.Errorf("refresh local index: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if _, err := m.getOrOpen(ctx); err != nil {
		return fmt.Errorf("reopen local SQLite store after auto-index: %w", err)
	}
	return nil
}

func withStore[T any](m *managedLocalReader, ctx context.Context, fn func(*localsqlite.Store) (T, error)) (T, error) {
	var zero T
	if ctx == nil {
		return zero, errContextRequired
	}
	m.refreshMu.RLock()
	defer m.refreshMu.RUnlock()

	st, err := m.getOrOpen(ctx)
	if err != nil {
		return zero, err
	}
	return fn(st)
}

func withStoreCount[T any](m *managedLocalReader, ctx context.Context, fn func(*localsqlite.Store) (T, int, error)) (T, int, error) {
	var zero T
	if ctx == nil {
		return zero, 0, errContextRequired
	}
	m.refreshMu.RLock()
	defer m.refreshMu.RUnlock()

	st, err := m.getOrOpen(ctx)
	if err != nil {
		return zero, 0, err
	}
	return fn(st)
}

func (m *managedLocalReader) CheckFreshness(ctx context.Context, worktreeRoot string) (localsqlite.FreshnessReport, error) {
	return withStore(m, ctx, func(st *localsqlite.Store) (localsqlite.FreshnessReport, error) {
		return st.CheckFreshness(ctx, worktreeRoot)
	})
}

func (m *managedLocalReader) FindSymbols(ctx context.Context, req localsqlite.SymbolQuery) ([]localsqlite.SymbolRecord, int, error) {
	return withStoreCount(m, ctx, func(st *localsqlite.Store) ([]localsqlite.SymbolRecord, int, error) {
		return st.FindSymbols(ctx, req)
	})
}

func (m *managedLocalReader) SymbolsByFileRanges(ctx context.Context, relPath string, ranges []localsqlite.LineRange) ([]localsqlite.SymbolRecord, error) {
	return withStore(m, ctx, func(st *localsqlite.Store) ([]localsqlite.SymbolRecord, error) {
		return st.SymbolsByFileRanges(ctx, relPath, ranges)
	})
}

func (m *managedLocalReader) GetCallers(ctx context.Context, uid string, maxDepth, limit, offset int) ([]localsqlite.TraversalHit, int, error) {
	return withStoreCount(m, ctx, func(st *localsqlite.Store) ([]localsqlite.TraversalHit, int, error) {
		return st.GetCallers(ctx, uid, maxDepth, limit, offset)
	})
}

func (m *managedLocalReader) GetCallees(ctx context.Context, uid string, maxDepth, limit, offset int) ([]localsqlite.TraversalHit, int, error) {
	return withStoreCount(m, ctx, func(st *localsqlite.Store) ([]localsqlite.TraversalHit, int, error) {
		return st.GetCallees(ctx, uid, maxDepth, limit, offset)
	})
}

func (m *managedLocalReader) FindCallChains(ctx context.Context, startUID, endUID string, maxDepth, limit, offset int) ([]localsqlite.CallChain, int, error) {
	return withStoreCount(m, ctx, func(st *localsqlite.Store) ([]localsqlite.CallChain, int, error) {
		return st.FindCallChains(ctx, startUID, endUID, maxDepth, limit, offset)
	})
}

func (m *managedLocalReader) FindDeadCode(ctx context.Context, req localsqlite.DeadCodeQuery) (localsqlite.DeadCodeResult, error) {
	return withStore(m, ctx, func(st *localsqlite.Store) (localsqlite.DeadCodeResult, error) {
		return st.FindDeadCode(ctx, req)
	})
}

func (m *managedLocalReader) LoadDeadCodeSnapshot(ctx context.Context) (exactdeadcode.Snapshot, error) {
	return withStore(m, ctx, func(st *localsqlite.Store) (exactdeadcode.Snapshot, error) {
		return st.LoadDeadCodeSnapshot(ctx)
	})
}

func (m *managedLocalReader) TopHubs(ctx context.Context, limit int) ([]localsqlite.HubRecord, error) {
	return withStore(m, ctx, func(st *localsqlite.Store) ([]localsqlite.HubRecord, error) {
		return st.TopHubs(ctx, limit)
	})
}

func (m *managedLocalReader) ModuleClusters(ctx context.Context, limit int) ([]localsqlite.ModuleCluster, error) {
	return withStore(m, ctx, func(st *localsqlite.Store) ([]localsqlite.ModuleCluster, error) {
		return st.ModuleClusters(ctx, limit)
	})
}

func (m *managedLocalReader) Status(ctx context.Context) (localsqlite.IndexStatus, error) {
	return withStore(m, ctx, func(st *localsqlite.Store) (localsqlite.IndexStatus, error) {
		return st.Status(ctx)
	})
}
