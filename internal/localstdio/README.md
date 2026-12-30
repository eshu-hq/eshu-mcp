# internal/localstdio

Newline-delimited JSON-RPC 2.0 stdio MCP server for `eshu-mcp --transport stdio --local-sqlite`.

## Contract

- **Protocol**: JSON-RPC 2.0 over stdin/stdout supporting `initialize` (`2024-11-05` and `2025-06-18`), `notifications/initialized`, `ping`, `tools/list`, and `tools/call`. Oversized lines (> 4 MiB) return `-32700` parse errors without aborting the session.
- **Stdout purity**: Only JSON-RPC 2.0 frames are written to stdout; all structured `slog` logs write strictly to stderr.
- **Defaults**:
  - `surface`: `core_router` (`detect_changes`, `get_repo_map`, `find_symbol`, `get_callers`, `get_callees`, `find_function_call_chain`, `find_dead_code`, `find_tool`, `call_tool`; `get_index_status` discoverable via `find_tool` and callable directly or via `call_tool`). Also supports `router` and `full`.
  - `shape`: `structured` (also supports `dual` with distinct `content[0].text` summary plus an `application/eshu.envelope+json` embedded resource at `eshu://local/<tool>`).
  - `compact`: `true`.
  - Response byte budget: hard `65536` bytes (64 KiB) with binary-search whole-row trimming (`truth.omissions` reporting the full result-set `total` when larger than the page, `truth.truncated=true`, `truth.level="partial"`, `data.next_offset`, deep-copied `data.analysis.exactness_certified=false` when `analysis` is present, and clear byte-budget + `next_offset` wording in `truth.reason` on both exact-downgraded and non-exact responses), or `mcp_response_over_budget` if even one row exceeds the budget. `get_repo_map` enforces the `6000`-byte cap.
  - `find_dead_code` schema exposes `scope_prefix` (default `""`) alongside hosted-compatible `exclude_decorated_with`, `fields`, `limit`, and local `offset`.
- **Operator telemetry**: Atomic counters (`CallsTotal`, `ErrorsTotal`, `BudgetCutsTotal`, `AutoIndexRuns`) plus per-tool latency and budget-cut breakdowns via `MetricsSnapshot()`.
