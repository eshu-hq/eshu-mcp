# internal/fields

Universal sparse-fieldset projection (`fields`) for MCP tool calls, ported from
core `go/internal/query/fields` and `go/internal/mcp/fields` (`eshu#12758`).

- `Property` returns the canonical JSON Schema property (`[]string`, `maxItems: 64`)
  declared on every served tool schema.
- `Split` removes `fields` from call arguments before route selection so no HTTP
  route ever receives it, and validates the dot-path list (`MaxFields=64`,
  `MaxDepth=4`).
- `Set.Project` projects rows of known collections (and `buckets`/`*_buckets`
  maps) while preserving pagination and truth control keys plus row markers
  (`page_position`, `source_cache_clipped`, `docstring_clipped`, and `entity_id`
  on `rank_walk` pages).
- `Hint` is the narrowing text attached to truncated and budget-paged responses.
