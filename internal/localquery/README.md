# internal/localquery

Transport-free 8-tool local code-graph query engine over `internal/localsqlite.Reader`.

## Tools

- `detect_changes`: 1-call git-diff blast radius (changed files, enclosing symbols, bounded upstream callers, affected tests, deterministic risk score).
- `get_repo_map`: Hard `<= 6,000` byte architectural summary of top fan-in hubs and module clusters with deterministic trimming and `token_estimate_method: "bytes_div_4"`.
- `find_symbol`: Exact or fuzzy symbol lookup with entity-type and language filters.
- `get_callers` / `get_callees`: Bounded transitive call-graph traversals.
- `find_function_call_chain`: Bounded shortest call paths between two symbols.
- `find_dead_code`: Static dead-code candidates with explicit blind-spot disclosures.
- `get_index_status`: Live SQLite index health, freshness, and query metrics.

## Truth Contract

- Always sets `truth.profile = "local_lightweight"`, `truth.capability = "localgraph.<tool>"`, and omits `truth.backend` (`store: "sqlite"` lives in `data`).
- `truth.basis`: `semantic_facts` (`go_ast` and/or `tree_sitter` only), `content_index` (`lexical` only), or `hybrid` (mixed); `get_index_status` uses `runtime_state`.
- `find_symbol` emits `truth.level = "exact"` only when `GoASTExactProven` is enabled, freshness is `fresh`, and all evidence is strictly `go_ast` (`tree_sitter` stays `derived`).
- Call edges, `detect_changes`, `get_repo_map`, and `find_dead_code` never emit `exact`; they report `derived`, `partial` (on byte-budget cut), or `fallback` (when stale or unavailable).
- Universal dot-path `fields` projection preserves pagination and envelope metadata.
