// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package localmcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-mcp/internal/localstdio"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

// Surface controls which MCP tools are advertised by tools/list.
type Surface string

const (
	// SurfaceCoreRouter advertises the high-signal coding-agent tools plus the
	// find_tool/call_tool router (default).
	SurfaceCoreRouter Surface = "core_router"
	// SurfaceRouter advertises only find_tool and call_tool.
	SurfaceRouter Surface = "router"
	// SurfaceFull advertises all local domain tools plus find_tool and call_tool.
	SurfaceFull Surface = "full"
)

// ParseSurface validates and normalizes a local MCP surface name. An empty
// value defaults to SurfaceCoreRouter.
func ParseSurface(raw string) (Surface, error) {
	parsed, err := localstdio.ParseSurface(raw)
	if err != nil {
		return "", err
	}
	return Surface(parsed), nil
}

// WorktreeIdentity identifies one git worktree (or standalone directory) and
// its isolated SQLite cache path under ${ESHU_HOME}/local/codegraph/.
type WorktreeIdentity struct {
	CommonDir    string `json:"common_dir"`
	WorktreeRoot string `json:"worktree_root"`
	CommonDirID  string `json:"common_dir_id"`
	WorktreeID   string `json:"worktree_id"`
	DBPath       string `json:"db_path"`
}

// ResolveHomeDir resolves the per-user Eshu home root matching the canonical
// local code-graph cache layout. Nil getenv or userHomeDir default to os.Getenv
// and os.UserHomeDir; an empty goos defaults to runtime.GOOS.
func ResolveHomeDir(getenv func(string) string, userHomeDir func() (string, error), goos string) (string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	if userHomeDir == nil {
		userHomeDir = os.UserHomeDir
	}
	if strings.TrimSpace(goos) == "" {
		goos = runtime.GOOS
	}
	return localsqlite.ResolveHomeDir(getenv, userHomeDir, goos)
}

// ResolveWorkspaceRoot resolves the canonical workspace root starting from
// startPath or explicitRoot.
func ResolveWorkspaceRoot(startPath, explicitRoot string) (string, error) {
	return localsqlite.ResolveWorkspaceRoot(startPath, explicitRoot)
}

// ResolveWorktreeIdentity derives the canonical git common-dir / worktree
// identity and isolated SQLite database path under ${ESHU_HOME}/local/codegraph/.
func ResolveWorktreeIdentity(worktreeRoot string) (WorktreeIdentity, error) {
	id, err := localsqlite.ResolveWorktreeIdentity(worktreeRoot)
	if err != nil {
		return WorktreeIdentity{}, err
	}
	return WorktreeIdentity{
		CommonDir:    id.CommonDir,
		WorktreeRoot: id.WorktreeRoot,
		CommonDirID:  id.CommonDirID,
		WorktreeID:   id.WorktreeID,
		DBPath:       id.DBPath,
	}, nil
}

// Config controls ServeStdio behavior for a local SQLite code-graph MCP server.
type Config struct {
	// WorktreeRoot is the target worktree or workspace directory. When empty,
	// ServeStdio resolves the workspace root from the current working directory.
	WorktreeRoot string
	// Surface selects which tools tools/list advertises (default: SurfaceCoreRouter).
	Surface Surface
	// Shape selects the MCP tools/call wire shape (default: resultshape.Structured).
	Shape resultshape.Mode
	// Compact enables terse single-line text summaries and compact JSON payloads.
	Compact bool
	// AutoIndex triggers freshness checks and RefreshIndex before domain tool calls.
	AutoIndex bool
	// ByteBudget overrides the maximum MCP response byte budget when > 0
	// (default: 65536 bytes).
	ByteBudget int
	// ServerName sets serverInfo.name advertised in initialize (default: "eshu-mcp").
	ServerName string
	// ServerVersion sets serverInfo.version advertised in initialize (default: "dev").
	ServerVersion string
	// Logger receives structured operator logs. When nil, logs are written as
	// JSON to os.Stderr so stdout stays strictly JSON-RPC 2.0.
	Logger *slog.Logger
	// RefreshIndex is invoked by the managed local reader's EnsureFresh when
	// AutoIndex is true and the SQLite index is missing or stale. The read-only
	// SQLite handle is closed before RefreshIndex is called and reopened after
	// RefreshIndex returns nil.
	RefreshIndex func(ctx context.Context, worktreeRoot string) error
}

// ServeStdio serves newline-delimited JSON-RPC 2.0 MCP traffic over in/out
// backed by the local SQLite code-graph index for cfg.WorktreeRoot.
func ServeStdio(ctx context.Context, cfg Config, in io.Reader, out io.Writer) error {
	if in == nil {
		return errors.New("localmcp: input reader is required")
	}
	if out == nil {
		return errors.New("localmcp: output writer is required")
	}

	surface, err := localstdio.ParseSurface(string(cfg.Surface))
	if err != nil {
		return fmt.Errorf("localmcp: invalid surface: %w", err)
	}

	shape := resultshape.Structured
	if rawShape := strings.TrimSpace(string(cfg.Shape)); rawShape != "" {
		parsed, parseErr := resultshape.Parse(rawShape)
		if parseErr != nil {
			return fmt.Errorf("localmcp: invalid shape: %w", parseErr)
		}
		shape = parsed
	}

	root := strings.TrimSpace(cfg.WorktreeRoot)
	if root == "" {
		cwd, cwdErr := os.Getwd()
		if cwdErr != nil {
			return fmt.Errorf("localmcp: resolve working directory: %w", cwdErr)
		}
		root, err = localsqlite.ResolveWorkspaceRoot(cwd, "")
	} else {
		root, err = localsqlite.ResolveWorkspaceRoot(".", root)
	}
	if err != nil {
		return fmt.Errorf("localmcp: resolve worktree root: %w", err)
	}

	identity, err := localsqlite.ResolveWorktreeIdentity(root)
	if err != nil {
		return fmt.Errorf("localmcp: resolve worktree identity: %w", err)
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}

	serverName := strings.TrimSpace(cfg.ServerName)
	if serverName == "" {
		serverName = "eshu-mcp"
	}
	serverVersion := strings.TrimSpace(cfg.ServerVersion)
	if serverVersion == "" {
		serverVersion = "dev"
	}

	reader := newManagedLocalReader(identity, cfg.RefreshIndex, logger)
	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			logger.Warn("close local sqlite reader failed", "error", closeErr)
		}
	}()

	querySvc := localquery.NewService(
		reader,
		localquery.WithWorktreeRoot(identity.WorktreeRoot),
		localquery.WithGoASTExactProven(true),
		localquery.WithLogger(logger),
	)

	serverOpts := []localstdio.Option{
		localstdio.WithSurface(surface),
		localstdio.WithShape(shape),
		localstdio.WithCompact(cfg.Compact),
		localstdio.WithLogger(logger),
		localstdio.WithServerInfo(serverName, serverVersion),
	}
	if cfg.ByteBudget > 0 {
		serverOpts = append(serverOpts, localstdio.WithByteBudget(cfg.ByteBudget))
	}
	if cfg.AutoIndex {
		serverOpts = append(serverOpts, localstdio.WithAutoIndexer(reader))
	}

	srv := localstdio.NewServer(querySvc, serverOpts...)
	logger.Info("localmcp stdio serving",
		"server_name", serverName,
		"worktree_root", identity.WorktreeRoot,
		"worktree_id", identity.WorktreeID,
		"db_path", identity.DBPath,
		"surface", string(surface),
		"shape", string(shape),
		"compact", cfg.Compact,
		"auto_index", cfg.AutoIndex,
	)
	defer func() {
		snap := srv.MetricsSnapshot()
		logger.Info("localmcp stdio stopped",
			"server_name", serverName,
			"calls_total", snap.CallsTotal,
			"errors_total", snap.ErrorsTotal,
			"budget_cuts_total", snap.BudgetCutsTotal,
			"auto_index_runs", snap.AutoIndexRuns,
			"auto_index_errors", snap.AutoIndexErrors,
		)
	}()

	return srv.ServeStdio(ctx, in, out)
}

// managedLocalReader lazily opens and safely reloads the read-only SQLite
// store across cold-start and auto-index refreshes.
type managedLocalReader struct {
	identity     localsqlite.WorktreeIdentity
	refreshIndex func(ctx context.Context, worktreeRoot string) error
	logger       *slog.Logger

	refreshMu sync.Mutex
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
	logger *slog.Logger,
) *managedLocalReader {
	return &managedLocalReader{
		identity:     identity,
		refreshIndex: refreshIndex,
		logger:       logger,
	}
}

func (m *managedLocalReader) WorktreeRoot() string {
	return m.identity.WorktreeRoot
}

func (m *managedLocalReader) isOpen() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.store != nil
}

func (m *managedLocalReader) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.store == nil {
		return nil
	}
	err := m.store.Close()
	m.store = nil
	return err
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
		return nil, fmt.Errorf("%w (run %q to build the local index)",
			err,
			fmt.Sprintf("eshu-local index --worktree %s", m.identity.WorktreeRoot),
		)
	}
	m.store = opened
	return opened, nil
}

func (m *managedLocalReader) EnsureFresh(ctx context.Context) error {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	st, openErr := m.getOrOpen(ctx)
	if openErr == nil {
		report, freshErr := st.CheckFreshness(ctx, m.identity.WorktreeRoot)
		if freshErr == nil && report.State == "fresh" {
			return nil
		}
	}

	if m.refreshIndex == nil {
		return fmt.Errorf("auto-index refresh callback is not configured for %q", m.identity.WorktreeRoot)
	}

	// Close any existing read-only handle before RefreshIndex updates or rebuilds the SQLite file.
	if closeErr := m.Close(); closeErr != nil && m.logger != nil {
		m.logger.Warn("close stale sqlite reader before auto-index", "error", closeErr)
	}

	if err := m.refreshIndex(ctx, m.identity.WorktreeRoot); err != nil {
		return fmt.Errorf("refresh local index: %w", err)
	}

	if _, err := m.getOrOpen(ctx); err != nil {
		return fmt.Errorf("reopen local SQLite store after auto-index: %w", err)
	}
	return nil
}

func (m *managedLocalReader) CheckFreshness(ctx context.Context, worktreeRoot string) (localsqlite.FreshnessReport, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return localsqlite.FreshnessReport{}, err
	}
	return st.CheckFreshness(ctx, worktreeRoot)
}

func (m *managedLocalReader) FindSymbols(ctx context.Context, req localsqlite.SymbolQuery) ([]localsqlite.SymbolRecord, int, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return nil, 0, err
	}
	return st.FindSymbols(ctx, req)
}

func (m *managedLocalReader) SymbolsByFileRanges(ctx context.Context, relPath string, ranges []localsqlite.LineRange) ([]localsqlite.SymbolRecord, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return nil, err
	}
	return st.SymbolsByFileRanges(ctx, relPath, ranges)
}

func (m *managedLocalReader) GetCallers(ctx context.Context, uid string, maxDepth, limit, offset int) ([]localsqlite.TraversalHit, int, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return nil, 0, err
	}
	return st.GetCallers(ctx, uid, maxDepth, limit, offset)
}

func (m *managedLocalReader) GetCallees(ctx context.Context, uid string, maxDepth, limit, offset int) ([]localsqlite.TraversalHit, int, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return nil, 0, err
	}
	return st.GetCallees(ctx, uid, maxDepth, limit, offset)
}

func (m *managedLocalReader) FindCallChains(ctx context.Context, startUID, endUID string, maxDepth, limit, offset int) ([]localsqlite.CallChain, int, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return nil, 0, err
	}
	return st.FindCallChains(ctx, startUID, endUID, maxDepth, limit, offset)
}

func (m *managedLocalReader) FindDeadCode(ctx context.Context, req localsqlite.DeadCodeQuery) (localsqlite.DeadCodeResult, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return localsqlite.DeadCodeResult{}, err
	}
	return st.FindDeadCode(ctx, req)
}

func (m *managedLocalReader) LoadDeadCodeSnapshot(ctx context.Context) (exactdeadcode.Snapshot, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return exactdeadcode.Snapshot{}, err
	}
	return st.LoadDeadCodeSnapshot(ctx)
}

func (m *managedLocalReader) TopHubs(ctx context.Context, limit int) ([]localsqlite.HubRecord, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return nil, err
	}
	return st.TopHubs(ctx, limit)
}

func (m *managedLocalReader) ModuleClusters(ctx context.Context, limit int) ([]localsqlite.ModuleCluster, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return nil, err
	}
	return st.ModuleClusters(ctx, limit)
}

func (m *managedLocalReader) Status(ctx context.Context) (localsqlite.IndexStatus, error) {
	st, err := m.getOrOpen(ctx)
	if err != nil {
		return localsqlite.IndexStatus{}, err
	}
	return st.Status(ctx)
}
