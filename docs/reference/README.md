# Reference: eshu-mcp

Exact values, no narrative. If you want the why, start in
[Concepts](../concepts/README.md); come here for the what.

| Page | Covers |
| --- | --- |
| [Configuration](configuration.md) | Every flag and env var, the three credential sources, surfaces, shapes, and profiles |
| [Telemetry and observability](telemetry.md) | `/metrics`, `/readyz`, `eshu_dp_mcp_*` metrics, spans, W3C propagation, canonical logs, and stdio purity |
| [Operating: SSE session limits](../operations.md) | The 32-per-principal / 2048-per-process limits, refusal shape, and `/healthz` signals |
| [Tool registry contract](../../contracts/tool-registry/v1/tools.json) | The 232 tools, in contract order, with pinned read bounds |
| [Shared shapes](../../contracts/shared-shapes/v1/SHARED_SHAPES.md) | Wire shapes shared with the other Eshu surfaces |
