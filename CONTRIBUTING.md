# Contributing

## Local gates

`make ci` runs the same lint, test, and race commands CI runs: `go vet`,
`golangci-lint run` plus the gofumpt format check, `go mod tidy -diff`,
the 500-line `.go` file cap, `go build`, the full test suite, and the
race suite. Run it before every push. It needs Go 1.26.12 or newer and
golangci-lint v2.13.0 (the version Eshu uses and CI installs).

The first `go.mod` has landed, so every Go target runs for real and every
`setup-go` step in `ci.yml` reads `go-version-file: go.mod`. The coverage
baseline is measured at that floor.

Shell scripts pass `shellcheck` (see the `shell` lane). The contract
surface keeps its own gate: `python3 scripts/check-parity.py`,
`python3 scripts/test_check_parity.py`, and `python3 scripts/seed/test_render.py`
(see the `contract-parity` workflow), which stays a separate workflow by design:
the shared reusable has no parity lane.

## CI lanes

Lane bodies live in the shared `go-collector-ci` reusable workflow
(`eshu-hq/.github`, v3, pinned in `ci.yml`); check runs nest as
`go-ci / <lane>`; branch protection keeps requiring the top-level
`ci-complete` alias job (which mirrors `go-ci / ci-complete`, so no
ruleset change was needed):

| Lane | Runs when |
| --- | --- |
| `lint` | Go sources, module or lint-config changes, workflow changes, plus unclassified files |
| `test` | Above, plus fixtures and config the tests read, plus unclassified files |
| `race` | Go sources, module, lint-config, or workflow changes, plus unclassified files, plus a coverage artifact and floor check |
| `shell` | Shell script changes |
| `image` | `Dockerfile` / `.dockerignore` **or Go-source** changes (build only, no push), since the image go-builds the sources |
| Tag `v*`, push to `main` | `release`: multi-arch push to `ghcr.io/eshu-hq/eshu-mcp` with provenance, SBOM, Trivy gate; GitHub Release on tags only (see `docs/release.md`) |
| `govulncheck` | Dependency changes, pushes, weekly schedule, manual dispatch |
| `gosec` | Pushes, weekly schedule, and manual dispatch; advisory on PRs, SARIF to the Security tab via the caller-side job |
| `docs-check` / `public-hygiene` | Public docs, READMEs, and workflow hygiene checks enforced by the shared v3 workflow |
| `ci-complete` | Always; fails on any needed lane failure, passes on legitimate skips |
| `boundary` | Off (`run-boundary: false`): no repo-specific boundary gate exists; the 500-line file cap lives in the upstream `lint` lane |

Docs-only PRs (`README.md`, `LICENSE`, other `**/*.md`) run no lane and
stay mergeable through `ci-complete`. Anything unclassified (for example
`Makefile`, `CODEOWNERS`, `.gitignore`) runs `lint`, `test`, and `race`.
Fixture-JSON-only or shell-only PRs run `test` or `shell` only, with no
lint, format, or race. A manual `workflow_dispatch` run records every
lane; scheduled and branch-push runs execute every lane.

If you change a shell script that a test executes, run `make ci` locally:
the `shell`-only PR path cannot know about that edge on its own.

## Coverage floor

The floor is 90, set via the `coverage-floor` input on the `go-ci`
reusable call and enforced by the upstream `race`-lane comparison (ratcheted
from 80.3). It may only rise. Never lower it,
exclude packages silently, or delete assertions to move the number.

## Fixture-only CI

PR lanes never run live calls: tests run against inline fixtures, and fork
PRs run the required lanes with a read-only token and no secrets.
