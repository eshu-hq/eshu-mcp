# `internal/dispatch/code/graph`

Route selection for the hosted authoritative code-graph MCP tools backed by `eshu-api`:

- `detect_changes` -> `POST /api/v0/code/detect-changes` (`codegraph.detect_changes`)
- `get_repo_map` -> `POST /api/v0/code/repo-map` (`codegraph.get_repo_map`)

## Contract

- Pure request selection: maps validated MCP tool arguments onto the exact JSON
  body fields decoded by `eshu-api` (`wirecontract/codegraph.DetectChangesRequest`
  and `wirecontract/codegraph.RepoMapRequest`).
- Applies canonical defaults (`max_depth=3`, `max_callers_per_symbol=15`,
  `limit=50`, `offset=0`, `max_hubs=20`, `max_clusters=15`, `max_bytes=6000`)
  and forwards optional `base_ref`, `commit_range`, and `changed_files` only
  when present so core's strict JSON decoder (`DisallowUnknownFields`) never
  sees undeclared keys.
- `fields` is stripped by `internal/dispatch` before routing and projected
  locally before the 64 KiB response-budget check.
