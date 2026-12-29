---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# Decouple `data/google-prefixes.txt` from CLI binary with no embed or hardcoded DNS

Supersedes [ADR-0008](0008-github-hosted-prefix-list-zero-local-cache.md).

## Context and Problem Statement

Embedding `google-prefixes.txt` inside the CLI binary coupled daily data updates
to binary releases (`VERSION`, `CHANGELOG.md`, and GoReleaser rebuilds) and
risked silently applying a stale compiled-in list when offline. Hardcoded DNS
exclusion rules (`8.8.8.8`, `8.8.4.4`) also duplicated policy inside the
runtime CLI binary.

## Decision Drivers

- Keep the runtime CLI simple, explicit, and free of embedded catalogs or hardcoded DNS exclusions.
- Treat `data/google-prefixes.txt` as an independent data feed updated via Git PRs without rebuilding binaries.
- Provide an explicit opt-in `ipoke download --out <path>` command for users who want a local offline copy.
- Continue enforcing Google Public DNS exclusion strictly in the generator (`scripts/update-prefixes`) and CI (`scripts/check`).

## Considered Options

- Keep `//go:embed` baseline and trigger PATCH binary releases on every catalog change (ADR-0008)
- Remove `//go:embed` and hardcoded DNS checks from the CLI; host `data/google-prefixes.txt` independently and add `ipoke download`

## Decision Outcome

Chosen option: "Remove `//go:embed` and hardcoded DNS checks from the CLI;
host `data/google-prefixes.txt` independently and add `ipoke download`",
because it cleanly separates software releases from daily data updates, keeps
the runtime binary free of embedded lists and hardcoded exclusions, and fails
explicitly when no network or `--prefixes-file` source is available.

### Consequences

- Good, because daily catalog updates no longer bump `VERSION`, pollute `CHANGELOG.md`, or rebuild release binaries.
- Good, because `ipoke download --out <path>` gives users explicit control over saving a local copy without automatic sidecar files.
- Good, because `data/google-prefixes.txt` lives outside `internal/` and is regenerated from scratch by `update-prefixes.yml`.
- Bad, because running `ipoke start` offline without `--prefixes-file` now fails instead of silently using an embedded baseline.

### Confirmation

Enforced by `depguard` rule `no-json-in-cli` in `.golangci.yml`, unit tests in
`internal/catalog/catalog_test.go`, `internal/app/app_test.go`, and
`scripts/update-prefixes/main_test.go`, plus `scripts/check` validating
`data/google-prefixes.txt` whenever present.

## More Information

- Supersedes ADR-0008 (accepted `2026-12-22`).
- Default feed URL: `https://raw.githubusercontent.com/jetzed/ipoke/main/data/google-prefixes.txt`.
