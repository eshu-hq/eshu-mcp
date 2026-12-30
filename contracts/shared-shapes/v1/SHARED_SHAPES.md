# Shared envelope and result shapes v1

Status: reference index for the shared MCP envelope, result, tool, and route
wire shapes.

## Canonical publisher

[`eshu-sdk`](https://github.com/eshu-hq/eshu-sdk) is the single canonical
publisher of shared wire, runtime, and API contracts (`wirecontract`,
`runtimecontract`, and the deprecated `apicontract`). `eshu-mcp` consumes
those modules and does **not** republish or vendor them. When any shape
description in this repository disagrees with `eshu-sdk`, `eshu-sdk` wins and
this repository re-pins.

## Shapes

| Shape | Contract description |
| --- | --- |
| Dispatch envelope and result layout | Published in `eshu-sdk/wirecontract` (and `eshu-sdk/runtimecontract`); defines the `{data, truth, error}` envelope and result layout. |
| Tool contract type | Tool metadata and schema contract consumed by `eshu-mcp` and pinned in [`contracts/tool-registry/v1/tools.json`](../../tool-registry/v1/tools.json). |
| Route contract type | Route binding and selector-refusal contract enforced in `internal/routecontract/`. |
| Envelope MIME type | `application/eshu.envelope+json`. |
