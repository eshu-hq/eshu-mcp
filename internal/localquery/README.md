# internal/localquery

Transport-free 8-tool local code-graph query engine over `internal/localsqlite.Reader`.

## Tools

- `detect_changes`: 1-call git-diff blast radius (changed files, enclosing symbols, bounded upstream callers, affected tests, deterministic risk score).
- `get_repo_map`: Hard `<= 6,000` byte architectural summary of top fan-in hubs and module clusters with deterministic trimming and `token_estimate_method: "bytes_div_4"`.
- `find_symbol`: Exact or fuzzy symbol lookup with entity-type and language filters.
- `get_callers` / `get_callees`: Bounded transitive call-graph traversals.
- `find_function_call_chain`: Bounded shortest call paths between two symbols.
- `find_dead_code`: Dead-code analysis over the worktree (or optional `scope_prefix`); uses heuristic SQL capped at `derived`/`fallback` on Schema v1 and `exactdeadcode` reachability + scope certification on Schema v2.
- `get_index_status`: Live SQLite index health, freshness, and query metrics.

## Truth Contract

- Always sets `truth.profile = "local_lightweight"`, `truth.capability = "localgraph.<tool>"`, and omits `truth.backend` (`store: "sqlite"` lives in `data`).
- `truth.basis`: `semantic_facts` (`go_ast`, `tree_sitter`, and/or `scip` only), `content_index` (`lexical` only), or `hybrid` (mixed); `get_index_status` uses `runtime_state`. Never emits `authoritative_graph`.
- `find_symbol` promotes to `truth.level = "exact"` only when freshness is `fresh`, the returned page covers the full result set (`offset == 0`, `count == total`, `!truncated`), and every returned symbol's `(extractor, language)` is parity-proven (`go_ast` for Go when `GoASTExactProven` is enabled, or `tree_sitter` for a language in `ParityProvenTreeSitterLanguages()` / `WithParityProvenLanguages(...)`); zero-hit queries require `offset == 0 && total == 0` and all indexed extractors/languages in `status` to be parity-proven.
- `get_callers` / `get_callees` promote to `truth.level = "exact"` only when freshness is `fresh`, the returned page covers the full result set (`offset == 0`, `count == total`, `!truncated`), and either every returned hit has `AllHopsSCIP == true` (path-wide SCIP across every hop) or `total == 0 && status.AllFilesSCIPCovered` (paginated or truncated slices stay `derived`). Storage-only `compiler_go` edges are normalized to `same_file`/`import_binding` on wire responses, stay `derived`, and are disclosed in `truth.reason` as `"compiler_go (go/types + SSA/RTA) edges"`.
- `find_function_call_chain` promotes to `truth.level = "exact"` only when freshness is `fresh`, the returned page covers the full result set (`offset == 0`, `count == total`, `!truncated`), `len(chains) > 0`, and every entry in `ResolutionMethods` across all returned chains equals `"scip"`. Storage-only `compiler_go` hops are normalized to `same_file`/`import_binding` on wire responses, never satisfy `exact`, and are disclosed in `truth.reason`.
- `detect_changes` and `get_repo_map` never emit `exact`; they stay capped at `derived`, `partial` (on byte-budget cut), or `fallback` (when stale or unavailable). `detect_changes` and `get_repo_map` alias `github.com/eshu-hq/eshu-sdk/wirecontract/codegraph` DTOs directly and validate requests, response data, and truth envelopes against `wirecontract/codegraph` (normalizing `compiler_go` alongside `scip` before wire validation).
- `find_dead_code` supports optional worktree-relative `scope_prefix` (rejecting `..` traversal segments with `invalid_argument`). On Schema v1 databases it stays on heuristic SQL, omits `analysis`, and caps `truth.level <= derived` (`fallback` when stale/unavailable). On Schema v2 databases it loads a single-transaction snapshot (failing closed on corrupt `skipped_files`/`generated_files` meta JSON) and evaluates `exactdeadcode.Evaluate`: non-empty Go-only scopes source `items` exclusively from `report.Dead` (with `test_only_consumers`, `suppressed`, and `analysis`) and promote to `truth.level = "exact"` only when freshness is `fresh` (`building` caps at `derived`, `stale`/`unavailable` emit `fallback` with `exactness_certified = false`), `report.Analysis.ExactnessCertified == true`, `!truncated`, and `offset == 0`; mixed-language, non-Go, test-only Go (conservative divergence from core CLI), or empty scopes source `items` exclusively from heuristic SQL with `analysis.exactness_certified = false` capped at `derived`/`fallback`.
- Universal dot-path `fields` projection preserves pagination and envelope metadata.
