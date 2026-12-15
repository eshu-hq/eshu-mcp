# internal/resultpage

Budget paging and truncation hints for MCP tool responses, ported from core
`go/internal/mcp/result/page` (`eshu#12758`).

- `Collection` proves the single offset-addressed row array in a response `data`
  object, or refuses (failing closed to `mcp_response_over_budget`). It refuses
  cursor-paged responses (except offset-only cursor objects), `rank_walk` pages,
  ambiguous arrays, mismatched counts, and keys outside `internal/fields`.
- `Trim` binary-searches whole rows to fit the byte budget, preserving
  `page_position` order on re-ranked pages and `rank_walk` continuation cursors,
  synchronizing count/pagination/clipped-row metadata, and attaching
  `budget_page` and `response_hints`.
- `Annotate` adds `response_hints` to already-truncated responses.
