---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# In-memory GitHub-hosted prefix list with zero local cache files

Supersedes [ADR-0003](0003-prefix-catalog-gcp-subtraction.md).

## Context and Problem Statement

Running GCP subtraction (`goog.json` minus `cloud.json`) inside both GitHub
Actions and the end-user CLI duplicated runtime responsibilities and wrote
three sidecar cache files (`goog.json`, `cloud.json`, `google-prefixes.txt`)
to user config directories. The owner prefers a simpler CLI that fetches the
already-filtered prefix list directly in memory without creating local cache
files.

## Decision Drivers

- Zero cache or sidecar files created on user systems at runtime (especially on Windows).
- Single place for GCP subtraction and JSON parsing (`scripts/update-prefixes` in GitHub Actions).
- Keep offline fallback working in memory via `//go:embed google-prefixes.txt`.
- Retain strict client-side IPv4 CIDR validation and Google Public DNS (`8.8.8.8`, `8.8.4.4`) exclusion.

## Considered Options

- Runtime `goog.json`/`cloud.json` download, local subtraction, and disk caching (ADR-0003)
- GitHub-only subtraction; CLI fetches plain-text `google-prefixes.txt` directly into memory with `//go:embed` fallback and zero cache files
- Offline-only CLI with no runtime HTTP fetch

## Decision Outcome

Chosen option: "GitHub-only subtraction; CLI fetches plain-text
`google-prefixes.txt` directly into memory with `//go:embed` fallback and zero
cache files", because it eliminates local cache clutter, removes `encoding/json`
and subtraction code from the CLI binary, and keeps a single authoritative
subtraction pipeline in `scripts/update-prefixes`.

### Consequences

- Good, because running `ipoke start`, `stop`, `status`, or `test` writes zero cache files to disk.
- Good, because `encoding/json` and upstream catalog parsing stay strictly out of the runtime CLI binary.
- Bad, because live online updates depend on reachability of `raw.githubusercontent.com` (mitigated by in-memory `//go:embed` fallback and `--prefixes-url` / `--prefixes-file` overrides).
- Neutral, because binary size remains primarily driven by the Go runtime, `net/http`, and `crypto/tls`.

### Confirmation

Enforced by `depguard` rule `no-json-in-cli` in `.golangci.yml`, unit tests in
`internal/catalog/catalog_test.go` and `scripts/update-prefixes/main_test.go`,
and policy checks in `scripts/check`.

## More Information

- Supersedes ADR-0003 (accepted `2026-12-22`).
- Default URL: `https://raw.githubusercontent.com/jetzed/ipoke/main/internal/catalog/google-prefixes.txt`.
