# Internal records

These files are maintainer history, not day-to-day reader documentation.
They stay out of the public docs navigation in
[docs/README.md](../README.md) so the public tree stays focused on
getting the server running and operating it.

| Record | What it holds |
| --- | --- |
| [Parity](parity.md) | Seed-time and reseed-time parity proof for the versioned tool-contract surface. `scripts/check-parity.py` enforces the live invariants. |
| [Provenance](provenance.md) | Source pins for the extraction from Eshu core, wave by wave. |
| [Cutover ownership](source/CUTOVER_OWNERSHIP.md) | Verbatim copy of the core ownership map; the reseed tests pin its hash and routes. |
| [Route-read census](route-read-census.md) | Per-tool route-read coverage claim behind closed-world argument validation. |
| [Walking skeleton](skeleton.md) | Scope record for the destination build as it landed. |
| `qa/` | Point-in-time QA and parity notes (for example `qa/0.2.9-parity-20261103.md`). |

If you are looking for operator or developer guidance, start at the
[docs index](../README.md) instead.
