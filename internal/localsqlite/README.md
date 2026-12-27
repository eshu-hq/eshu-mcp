# internal/localsqlite

Pure-Go, read-only SQLite v1 code-graph reader for `eshu-mcp --transport stdio --local-sqlite`.

## Contract

- **Pure Go**: Uses `github.com/ncruces/go-sqlite3` (Wasm-backed SQLite) with zero CGO and zero imports from `eshu/go`.
- **Read-only**: Opens databases with `mode=ro`, `_pragma=foreign_keys(ON)`, `_pragma=busy_timeout(5000)`, and `_pragma=query_only(ON)`. Never creates, mutates, or deletes database files.
- **Fail-closed errors**:
  - `ErrNotIndexed`: database file is missing or contains no indexed worktree row.
  - `ErrSchemaMismatch`: `PRAGMA user_version != 1` or schema tables are absent.
  - `ErrStoreBusy`: SQLite reported `SQLITE_BUSY` or `SQLITE_LOCKED`.
- **Worktree identity**: Matches `eshu/go/internal/storage/localgraph/worktree.go` using truncated SHA-256 hashes of normalized git common-dir and worktree-root paths under `${ESHU_HOME}/local/codegraph/<common_dir_id>/<worktree_id>/graph.sqlite`.
- **Canonical wire types**: Aliases `LineRange`, `SymbolRecord`, and `ModuleCluster` directly to `github.com/eshu-hq/eshu-sdk/wirecontract/codegraph`; `TraversalHit` carries an internal `AllHopsSCIP` (`json:"-"`) flag so its wire JSON shape stays identical to `wirecontract/codegraph.TraversalHit`.
- **SCIP provenance**: `GetCallers` / `GetCallees` track path-wide SCIP provenance (`all_scip`) across every hop in the recursive CTE and require `MIN(all_scip) = 1` across shortest-depth paths before setting `AllHopsSCIP = true`. `Status` reads `scip_covered_files:<worktree_id>` from `meta` and sets `AllFilesSCIPCovered = true` only when every indexed file is covered.
- **Read-only freshness**: `CheckFreshness` accepts `go_ast`, `tree_sitter`, `lexical`, and `scip` rows equally and never falsely marks a clean `tree_sitter` database stale.
- **Bounded queries**: `FindSymbols`, `SymbolsByFileRanges`, `GetCallers`, `GetCallees`, `FindCallChains`, `FindDeadCode`, `TopHubs`, `ModuleClusters`, and `Status` use explicit depth, row, and offset bounds with cycle protection in recursive CTEs.
