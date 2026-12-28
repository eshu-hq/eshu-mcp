# internal/localsqlite

Pure-Go, read-only SQLite (v1/v2) code-graph reader for `eshu-mcp --transport stdio --local-sqlite`.

## Contract

- **Pure Go**: Uses `github.com/ncruces/go-sqlite3` (Wasm-backed SQLite) with zero CGO and zero imports from `eshu/go`.
- **Read-only**: Opens databases with `mode=ro`, `_pragma=foreign_keys(ON)`, `_pragma=busy_timeout(5000)`, and `_pragma=query_only(ON)`. Never creates, mutates, or deletes database files.
- **Schema compatibility & fail-closed errors**:
  - Supports `PRAGMA user_version` in `[MinSchemaVersion, MaxSchemaVersion]` (`1..2`) and reports the inspected `user_version` in `IndexStatus.SchemaVersion`.
  - Verifies exact table presence against `sqlite_master`: v1 requires `meta`, `worktrees`, `files`, `nodes`, `edges`, `raw_refs`; v2 additionally requires `file_exactness`, `exactness_blockers`, `symbol_roots`.
  - `ErrNotIndexed`: database file is missing or contains no indexed worktree row.
  - `ErrSchemaMismatch`: `PRAGMA user_version` is outside `1..2` or any required table for that version is absent.
  - `ErrStoreBusy`: SQLite reported `SQLITE_BUSY` or `SQLITE_LOCKED`.
- **Worktree identity**: Matches `eshu/go/internal/storage/localgraph/worktree.go` using truncated SHA-256 hashes of normalized git common-dir and worktree-root paths under `${ESHU_HOME}/local/codegraph/<common_dir_id>/<worktree_id>/graph.sqlite`.
- **Canonical wire types**: Aliases `LineRange`, `SymbolRecord`, and `ModuleCluster` directly to `github.com/eshu-hq/eshu-sdk/wirecontract/codegraph`; `TraversalHit` carries an internal `AllHopsSCIP` (`json:"-"`) flag so its wire JSON shape stays identical to `wirecontract/codegraph.TraversalHit`. `ResolutionCompilerGo` (`"compiler_go"`) is a storage-only value written by `eshu local index --go-typecheck`, not a wire value.
- **SCIP provenance**: `GetCallers` / `GetCallees` track path-wide SCIP provenance (`all_scip`) across every hop in the recursive CTE and require `MIN(all_scip) = 1` across shortest-depth paths before setting `AllHopsSCIP = true` (storage-only `compiler_go` edges never satisfy `all_scip`). `Status` reads `scip_covered_files:<worktree_id>` from `meta` and sets `AllFilesSCIPCovered = true` only when every indexed file is covered.
- **Read-only freshness**: `CheckFreshness` accepts `go_ast`, `tree_sitter`, `lexical`, and `scip` rows equally and never falsely marks a clean `tree_sitter` database stale.
- **Bounded queries & v2 exact dead-code snapshots**: `FindSymbols`, `SymbolsByFileRanges`, `GetCallers`, `GetCallees`, `FindCallChains`, `FindDeadCode` (static SQL with optional `ScopePrefix` filtering and v2 `symbol_roots` exclusions reported in `SymbolRootsExcluded`), `TopHubs`, `ModuleClusters`, and `Status` use explicit depth, row, and offset bounds with cycle protection in recursive CTEs. `LoadDeadCodeSnapshot` reads all 8 Schema v2 exact dead-code tables/meta keys (`symbol_roots`, `generated_files:<wid>`, `files`, `skipped_files:<wid>`, `file_exactness`, `nodes`, `edges`, `exactness_blockers`) inside a single read-only SQLite transaction (`BeginTx(..., ReadOnly: true)`), failing closed on Schema v1 databases (`ErrSchemaMismatch`) or malformed JSON in `skipped_files` / `generated_files` metadata.
