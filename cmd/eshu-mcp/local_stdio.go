// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/eshu-hq/eshu-mcp/internal/localquery"
	"github.com/eshu-hq/eshu-mcp/internal/localsqlite"
	"github.com/eshu-hq/eshu-mcp/internal/localstdio"
	"github.com/eshu-hq/eshu-sdk/runtimecontract/exactdeadcode"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

const (
	localIndexerBinEnv      = "ESHU_LOCAL_INDEXER_BIN"
	defaultIndexerBinary    = "eshu"
	defaultAutoIndexTimeout = 2 * time.Minute
)

type cliOptions struct {
	addr          string
	coreBaseURL   string
	transport     string
	localSQLite   bool
	worktree      string
	surface       string
	shape         string
	compact       bool
	autoIndex     bool
	indexerBinary string
	helpRequested bool
}

const cliUsage = `Usage of eshu-mcp:
  --addr string            listen address for the MCP surface (default ":8080")
  --core-base-url string   core read-API origin, for example https://core:8443
  --transport string       MCP transport: http (default) or stdio
  --local-sqlite           serve local SQLite code-graph queries over stdio
  --worktree string        worktree directory for --local-sqlite (defaults to workspace root from cwd)
  --surface string         local stdio tool surface: core_router (default), router, or full
  --shape string           local stdio result shape: structured (default) or dual
  --compact                use compact text summaries and JSON in local stdio mode (default true)
  --auto-index             refresh missing or stale local SQLite index via --indexer-binary before tool calls (default true)
  --indexer-binary string  indexer binary for --auto-index (default ESHU_LOCAL_INDEXER_BIN or 'eshu')
`

// isStdioTransport inspects CLI args and env BEFORE logger construction so
// main() routes all slog output to os.Stderr in stdio mode and never leaks a
// single non-JSON-RPC byte to os.Stdout.
func isStdioTransport(args []string, getenv func(string) string) bool {
	if explicit, ok := extractTransportFlag(args); ok && strings.TrimSpace(explicit) != "" {
		return strings.EqualFold(strings.TrimSpace(explicit), "stdio")
	}
	return strings.EqualFold(strings.TrimSpace(getenv("ESHU_MCP_TRANSPORT")), "stdio")
}

func extractTransportFlag(args []string) (string, bool) {
	var lastVal string
	found := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if arg == "--transport" || arg == "-transport" {
			found = true
			if i+1 < len(args) {
				lastVal = args[i+1]
				i++
			} else {
				lastVal = ""
			}
			continue
		}
		if val, ok := strings.CutPrefix(arg, "--transport="); ok {
			lastVal = val
			found = true
			continue
		}
		if val, ok := strings.CutPrefix(arg, "-transport="); ok {
			lastVal = val
			found = true
			continue
		}
	}
	return lastVal, found
}

func parseCLIOptions(args []string, getenv func(string) string) (cliOptions, error) {
	return parseCLIOptionsTo(args, getenv, io.Discard)
}

func parseCLIOptionsTo(args []string, getenv func(string) string, usageOut io.Writer) (cliOptions, error) {
	if usageOut == nil {
		usageOut = io.Discard
	}
	flags := flag.NewFlagSet("eshu-mcp", flag.ContinueOnError)
	flags.SetOutput(usageOut)
	flags.Usage = func() {
		if _, err := fmt.Fprint(usageOut, cliUsage); err != nil {
			return
		}
	}

	var opts cliOptions
	flags.StringVar(&opts.addr, "addr", ":8080", "listen address for the MCP surface")
	flags.StringVar(&opts.coreBaseURL, "core-base-url", "", "core read-API origin, for example https://core:8443")
	flags.StringVar(&opts.transport, "transport", "", "MCP transport: http (default) or stdio")
	flags.BoolVar(&opts.localSQLite, "local-sqlite", false, "serve local SQLite code-graph queries over stdio")
	flags.StringVar(&opts.worktree, "worktree", "", "worktree directory for --local-sqlite (defaults to workspace root from cwd)")
	flags.StringVar(&opts.surface, "surface", "", "local stdio tool surface: core_router (default), router, or full")
	flags.StringVar(&opts.shape, "shape", "", "local stdio result shape: structured (default) or dual")
	flags.BoolVar(&opts.compact, "compact", true, "use compact text summaries and JSON in local stdio mode")
	flags.BoolVar(&opts.autoIndex, "auto-index", true, "refresh missing or stale local SQLite index via --indexer-binary before tool calls")
	flags.StringVar(&opts.indexerBinary, "indexer-binary", "", "indexer binary for --auto-index (default ESHU_LOCAL_INDEXER_BIN or 'eshu')")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return cliOptions{helpRequested: true}, nil
		}
		return cliOptions{}, err
	}

	transport := strings.ToLower(strings.TrimSpace(opts.transport))
	if transport == "" {
		transport = strings.ToLower(strings.TrimSpace(getenv("ESHU_MCP_TRANSPORT")))
	}
	if transport == "" {
		transport = "http"
	}
	opts.transport = transport

	switch opts.transport {
	case "http":
		if opts.localSQLite {
			return cliOptions{}, fmt.Errorf("eshu-mcp: --local-sqlite requires --transport stdio (not supported with --transport http)")
		}
	case "stdio":
		if !opts.localSQLite {
			return cliOptions{}, fmt.Errorf("eshu-mcp: transport %q without --local-sqlite is not supported (pass --local-sqlite or use --transport http)", opts.transport)
		}
	default:
		return cliOptions{}, fmt.Errorf("eshu-mcp: ESHU_MCP_TRANSPORT=%q is not supported (want http or stdio)", opts.transport)
	}

	if strings.TrimSpace(opts.indexerBinary) == "" {
		opts.indexerBinary = strings.TrimSpace(getenv(localIndexerBinEnv))
	}
	if opts.indexerBinary == "" {
		opts.indexerBinary = defaultIndexerBinary
	}

	return opts, nil
}

func runLocalStdio(
	ctx context.Context,
	opts cliOptions,
	in io.Reader,
	out io.Writer,
	errOut io.Writer,
	logOut *slog.Logger,
) error {
	surface, err := localstdio.ParseSurface(opts.surface)
	if err != nil {
		return fmt.Errorf("eshu-mcp: invalid --surface: %w", err)
	}

	shape := resultshape.Structured
	if rawShape := strings.TrimSpace(opts.shape); rawShape != "" {
		parsed, parseErr := resultshape.Parse(rawShape)
		if parseErr != nil {
			return fmt.Errorf("eshu-mcp: invalid --shape: %w", parseErr)
		}
		shape = parsed
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("eshu-mcp: resolve working directory: %w", err)
	}
	root, err := localsqlite.ResolveWorkspaceRoot(cwd, opts.worktree)
	if err != nil {
		return fmt.Errorf("eshu-mcp: resolve --worktree: %w", err)
	}
	identity, err := localsqlite.ResolveWorktreeIdentity(root)
	if err != nil {
		return fmt.Errorf("eshu-mcp: resolve worktree identity: %w", err)
	}

	logger := logOut
	if logger == nil {
		if errOut == nil {
			errOut = os.Stderr
		}
		logger = slog.New(slog.NewJSONHandler(errOut, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}

	reader := newManagedLocalReader(identity, opts.indexerBinary, logger)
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
		localstdio.WithCompact(opts.compact),
		localstdio.WithLogger(logger),
		localstdio.WithServerInfo("eshu-mcp", version),
	}
	if opts.autoIndex {
		serverOpts = append(serverOpts, localstdio.WithAutoIndexer(reader))
	}

	srv := localstdio.NewServer(querySvc, serverOpts...)
	logger.Info("eshu-mcp local stdio serving",
		"worktree_root", identity.WorktreeRoot,
		"worktree_id", identity.WorktreeID,
		"db_path", identity.DBPath,
		"surface", string(surface),
		"shape", string(shape),
		"compact", opts.compact,
		"auto_index", opts.autoIndex,
	)
	defer func() {
		snap := srv.MetricsSnapshot()
		logger.Info("eshu-mcp local stdio stopped",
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
	identity      localsqlite.WorktreeIdentity
	indexerBinary string
	logger        *slog.Logger

	mu    sync.RWMutex
	store *localsqlite.Store
}

var (
	_ localsqlite.Reader     = (*managedLocalReader)(nil)
	_ localstdio.AutoIndexer = (*managedLocalReader)(nil)
)

func newManagedLocalReader(identity localsqlite.WorktreeIdentity, indexerBinary string, logger *slog.Logger) *managedLocalReader {
	return &managedLocalReader{
		identity:      identity,
		indexerBinary: indexerBinary,
		logger:        logger,
	}
}

func (m *managedLocalReader) WorktreeRoot() string {
	return m.identity.WorktreeRoot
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

func (m *managedLocalReader) remediationHint() string {
	return fmt.Sprintf("run %q or configure --indexer-binary / %s",
		fmt.Sprintf("%s local index --worktree %s", m.indexerBinary, m.identity.WorktreeRoot),
		localIndexerBinEnv,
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
		return nil, fmt.Errorf("%w (%s)", err, m.remediationHint())
	}
	m.store = opened
	return opened, nil
}

func (m *managedLocalReader) EnsureFresh(ctx context.Context) error {
	st, openErr := m.getOrOpen(ctx)
	if openErr == nil {
		report, freshErr := st.CheckFreshness(ctx, m.identity.WorktreeRoot)
		if freshErr == nil && report.State == "fresh" {
			return nil
		}
	}

	// Close any existing read-only handle before the indexer refreshes or rebuilds.
	if closeErr := m.Close(); closeErr != nil && m.logger != nil {
		m.logger.Warn("close stale sqlite reader before auto-index", "error", closeErr)
	}

	runCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		runCtx, cancel = context.WithTimeout(ctx, defaultAutoIndexTimeout)
		defer cancel()
	}

	// #nosec G204 -- invokes operator-configured indexer binary with fixed local index arguments.
	cmd := exec.CommandContext(
		runCtx,
		m.indexerBinary,
		"local", "index", "--quiet", "--worktree", m.identity.WorktreeRoot,
	)
	var cmdOut, cmdErr bytes.Buffer
	cmd.Stdout = &cmdOut
	cmd.Stderr = &cmdErr

	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(cmdErr.String())
		if detail == "" {
			detail = strings.TrimSpace(cmdOut.String())
		}
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("indexer binary %q not found in PATH; %s: %w", m.indexerBinary, m.remediationHint(), err)
		}
		if detail != "" {
			return fmt.Errorf("indexer %q failed (%s); %s: %w", m.indexerBinary, detail, m.remediationHint(), err)
		}
		return fmt.Errorf("indexer %q failed; %s: %w", m.indexerBinary, m.remediationHint(), err)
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
