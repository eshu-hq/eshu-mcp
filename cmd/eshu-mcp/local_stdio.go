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
	"path/filepath"
	"strings"
	"time"

	"github.com/eshu-hq/eshu-mcp/localmcp"
	"github.com/eshu-hq/eshu-sdk/wirecontract/resultshape"
)

const (
	localIndexerBinEnv      = "ESHU_LOCAL_INDEXER_BIN"
	preferredIndexerBinary  = "eshu-local"
	fallbackIndexerBinary   = "eshu"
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
  --indexer-binary string  indexer binary for --auto-index (default ESHU_LOCAL_INDEXER_BIN, 'eshu-local' if on PATH, else 'eshu')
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
	flags.StringVar(&opts.indexerBinary, "indexer-binary", "", "indexer binary for --auto-index (default ESHU_LOCAL_INDEXER_BIN, 'eshu-local' if on PATH, else 'eshu')")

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

	opts.indexerBinary = resolveIndexerBinary(opts.indexerBinary, getenv(localIndexerBinEnv), exec.LookPath)

	return opts, nil
}

// resolveIndexerBinary selects the indexer binary in priority order:
// explicit --indexer-binary flag, ESHU_LOCAL_INDEXER_BIN env var,
// 'eshu-local' if present on PATH, otherwise fallback 'eshu'.
func resolveIndexerBinary(flagVal, envVal string, lookPath func(string) (string, error)) string {
	if bin := strings.TrimSpace(flagVal); bin != "" {
		return bin
	}
	if bin := strings.TrimSpace(envVal); bin != "" {
		return bin
	}
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if _, err := lookPath(preferredIndexerBinary); err == nil {
		return preferredIndexerBinary
	}
	return fallbackIndexerBinary
}

// isStandaloneLocalBinary reports whether indexerBinary refers to the
// standalone eshu-local CLI (invoked as `eshu-local index ...`) rather than
// the monolithic eshu CLI or a legacy wrapper (`<bin> local index ...`).
func isStandaloneLocalBinary(indexerBinary string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(indexerBinary)))
	base = strings.TrimSuffix(base, ".exe")
	return base == preferredIndexerBinary
}

func indexerArgs(indexerBinary, worktreeRoot string) []string {
	if isStandaloneLocalBinary(indexerBinary) {
		return []string{"index", "--quiet", "--worktree", worktreeRoot}
	}
	return []string{"local", "index", "--quiet", "--worktree", worktreeRoot}
}

func indexerCommandString(indexerBinary, worktreeRoot string) string {
	subcmd := "local index"
	if isStandaloneLocalBinary(indexerBinary) {
		subcmd = "index"
	}
	if root := strings.TrimSpace(worktreeRoot); root != "" {
		return fmt.Sprintf("%s %s --worktree %s", indexerBinary, subcmd, root)
	}
	return fmt.Sprintf("%s %s", indexerBinary, subcmd)
}

func indexerRemediationHint(indexerBinary, worktreeRoot string) string {
	return fmt.Sprintf("run %q or configure --indexer-binary / %s",
		indexerCommandString(indexerBinary, worktreeRoot),
		localIndexerBinEnv,
	)
}

func runLocalStdio(
	ctx context.Context,
	opts cliOptions,
	in io.Reader,
	out io.Writer,
	errOut io.Writer,
	logOut *slog.Logger,
) error {
	logger := logOut
	if logger == nil {
		if errOut == nil {
			errOut = os.Stderr
		}
		logger = slog.New(slog.NewJSONHandler(errOut, &slog.HandlerOptions{Level: slog.LevelInfo}))
	}

	indexerBin := resolveIndexerBinary(opts.indexerBinary, "", exec.LookPath)

	return localmcp.ServeStdio(ctx, localmcp.Config{
		WorktreeRoot:    opts.worktree,
		Surface:         localmcp.Surface(opts.surface),
		Shape:           resultshape.Mode(opts.shape),
		Compact:         opts.compact,
		AutoIndex:       opts.autoIndex,
		ServerName:      "eshu-mcp",
		ServerVersion:   version,
		Logger:          logger,
		RemediationHint: indexerRemediationHint(indexerBin, opts.worktree),
		RefreshIndex:    subprocessRefreshIndex(indexerBin),
	}, in, out)
}

func subprocessRefreshIndex(indexerBinary string) func(ctx context.Context, worktreeRoot string) error {
	return func(ctx context.Context, worktreeRoot string) error {
		runCtx := ctx
		var cancel context.CancelFunc
		if _, hasDeadline := ctx.Deadline(); !hasDeadline {
			runCtx, cancel = context.WithTimeout(ctx, defaultAutoIndexTimeout)
			defer cancel()
		}

		remediation := indexerRemediationHint(indexerBinary, worktreeRoot)
		args := indexerArgs(indexerBinary, worktreeRoot)

		// #nosec G204 -- invokes operator-configured indexer binary with fixed local index arguments.
		cmd := exec.CommandContext(runCtx, indexerBinary, args...)
		var cmdOut, cmdErr bytes.Buffer
		cmd.Stdout = &cmdOut
		cmd.Stderr = &cmdErr

		if err := cmd.Run(); err != nil {
			detail := strings.TrimSpace(cmdErr.String())
			if detail == "" {
				detail = strings.TrimSpace(cmdOut.String())
			}
			if errors.Is(err, exec.ErrNotFound) {
				return fmt.Errorf("indexer binary %q not found in PATH; %s: %w", indexerBinary, remediation, err)
			}
			if detail != "" {
				return fmt.Errorf("indexer %q failed (%s); %s: %w", indexerBinary, detail, remediation, err)
			}
			return fmt.Errorf("indexer %q failed; %s: %w", indexerBinary, remediation, err)
		}
		return nil
	}
}
