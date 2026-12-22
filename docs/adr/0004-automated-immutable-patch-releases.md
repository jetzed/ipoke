---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# Automated daily prefix PRs with immutable PATCH releases

## Context and Problem Statement

The repository owner requested fully automatic daily checks that update and
release IPoke only when Google's filtered IPv4 prefixes actually change.
Mutating or force-pushing an existing Git tag breaks Go's checksum database,
artifact checksums, and provenance attestations.

## Decision Drivers

- Fully hands-off updates when prefixes change and zero churn when unchanged.
- Compatibility with `main` branch protection and immutable release tags.
- Avoiding static Personal Access Tokens (PATs) where short-lived tokens exist.

## Considered Options

- Direct push and tag overwrite on `main`
- Rolling data-only release tag without updating the binary
- Daily check opening an auto-merge PR for a new immutable PATCH version, triggering GoReleaser + SBOM + attestation on merge

## Decision Outcome

Chosen option: "Daily check opening an auto-merge PR for a new immutable PATCH
version, triggering GoReleaser + SBOM + attestation on merge", because every
published release embeds current prefixes, preserves immutability, passes
required CI checks, and uses short-lived GitHub App tokens.

### Consequences

- Good, because published tags, checksums, SPDX SBOMs, and Sigstore attestations stay immutable and auditable.
- Good, because no static PAT is required and branch protection stays intact.
- Bad, because repository setup requires creating and installing a scoped GitHub App (`IPOKE_APP_ID` / `IPOKE_APP_PRIVATE_KEY`).

### Confirmation

Tested via `scripts/update-prefixes/main_test.go`, `actionlint`, `zizmor`, and
live execution once host-side GitHub App secrets and branch protection are configured.

## More Information

- GoReleaser v2 docs: <https://goreleaser.com/intro/> (verified `2026-12-22`: `v2.20.6`).
- GitHub Artifact Attestations (`actions/attest`): <https://github.com/actions/attest> (verified `2026-12-22`: `v4.2.2`).
- GitHub App token action: <https://github.com/actions/create-github-app-token> (verified `2026-12-22`: `v3.4.0`).
