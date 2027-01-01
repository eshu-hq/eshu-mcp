# internal/fields

Universal sparse-fieldset projection (`fields`) for MCP tool calls, ported from
core `go/internal/query/fields` and `go/internal/mcp/fields`.

- `Property` returns the canonical JSON Schema property (`[]string`, `maxItems: 64`)
  declared on every served tool schema.
- `Split` removes `fields` from call arguments before route selection so no HTTP
  route ever receives it, and validates the dot-path list (`MaxFields=64`,
  `MaxDepth=4`).
- `Set.Project` projects rows of known collections (and `buckets`/`*_buckets`
  maps) while preserving pagination and truth control keys plus row markers
  (`page_position`, `source_cache_clipped`, `docstring_clipped`, and `entity_id`
  on `rank_walk` pages).
- `IsCollectionKey` names the known row collections. The list extends core's
  with destination-only keys for served parity tools (for example `summaries`
  for `get_security_cloudtrail_activity`, `relationships` and `resource_types`
  for the cloud tools, `changed_symbols` and `hubs` for hosted
  `detect_changes` and `get_repo_map`, and `rule_packs` for `list_rule_packs`), so `fields` projects their rows
  without corrupting disjoint sibling collections like `clusters`.
- `Hint` is the narrowing text attached to truncated and budget-paged responses.
