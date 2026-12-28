# localmcp

Exported pure-Go facade (`github.com/eshu-hq/eshu-mcp/localmcp`) wrapping `internal/localsqlite`, `internal/localquery`, and `internal/localstdio`.

## Purpose

Allows `eshu-local` and `cmd/eshu-mcp` to share one canonical local SQLite code-graph MCP server, one worktree/home path resolver, and one managed read-only SQLite lifecycle without circular subprocess exec bridges or CGO dependencies.

## Contract

- **Path & Worktree Resolution**:
  - `ResolveHomeDir(getenv, userHomeDir, goos)` resolves `${ESHU_HOME}` or the platform default Eshu data directory.
  - `ResolveWorkspaceRoot(startPath, explicitRoot)` resolves the canonical workspace root (explicit path, `.eshu.yaml` ancestor, `.git` ancestor, or canonical directory).
  - `ResolveWorktreeIdentity(worktreeRoot)` derives the git common-dir / worktree identity and isolated SQLite database path under `${ESHU_HOME}/local/codegraph/`.
- **Tool Surfaces**:
  - `SurfaceCoreRouter` (`"core_router"`, default): 9 coding-agent tools (`detect_changes`, `get_repo_map`, `find_symbol`, `get_callers`, `get_callees`, `find_function_call_chain`, `find_dead_code`, `find_tool`, `call_tool`).
  - `SurfaceRouter` (`"router"`): `find_tool` and `call_tool` only.
  - `SurfaceFull` (`"full"`): all local domain tools plus router tools.
  - `ParseSurface(raw)` validates and normalizes surface names.
- **Stdio Serving (`ServeStdio`)**:
  - Configures surface, `resultshape.Mode` (`structured` default or `dual`), compact formatting, optional response byte budget override, server name/version, optional `RemediationHint` for SQLite open errors, stderr-only structured `slog` logging, and optional auto-indexing.
  - Rejects `nil` contexts, inputs, or outputs explicitly before starting.
  - When `Config.AutoIndex` is `true`, before each domain tool call the managed local reader checks index freshness. If missing or stale (and `ctx` is not canceled), it acquires an exclusive refresh lock so in-flight queries finish cleanly, closes the read-only SQLite handle, invokes `Config.RefreshIndex(ctx, worktreeRoot)` (in-process or subprocess), and reopens the read-only store before serving the query.
  - Pure Go (`CGO_ENABLED=0`) with zero imports from `github.com/eshu-hq/eshu/go`.
