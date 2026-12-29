---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# Cross-platform Make entry point, Go policy checker, and SHA-pinned CI

## Context and Problem Statement

Contributors and CI run on Windows, Linux, and macOS. Repository rules (UTF-8
without BOM, LF endings, Conventional Commits, workflow SHA pins, version/env
sync, architecture boundaries) must be enforced mechanically without Unix-only
shell assumptions or duplicate configs.

## Decision Drivers

- One task entry point (`make check`) working on Windows Make, Linux Make, and macOS Make 3.81.
- Zero extra hook-manager binary required beyond Git, Go, and Make.
- Immutable 40-char commit SHA pinning for all external GitHub Actions.

## Considered Options

- Shell-script Makefile targets plus Python/Node policy scripts
- Minimal GNU Make 3.81-compatible `Makefile` delegating cross-platform checks to pure-Go `scripts/check`, plus `.githooks/` and SHA-pinned GitHub Actions

## Decision Outcome

Chosen option: "Minimal GNU Make 3.81-compatible `Makefile` delegating
cross-platform checks to pure-Go `scripts/check`, plus `.githooks/` and
SHA-pinned GitHub Actions".

### Consequences

- Good, because policy checks run identically on Windows, Linux, and macOS and are unit-tested.
- Good, because Dependabot (`github-actions` + `gomod` with 3-day cooldown) maintains SHA pins cleanly.
- Bad, because `make hooks` must be run once per clone (CI enforces the same checks regardless).

### Confirmation

Validated by `make check`, `make security`, `.github/workflows/ci.yml`, and
`.github/workflows/security-posture.yml`.

## More Information

- AGENTS.md specification: <https://agents.md/> (verified `2026-12-22`).
- Conventional Commits 1.0.0: <https://www.conventionalcommits.org/en/v1.0.0/>.
- Keep a Changelog 1.1.0: <https://keepachangelog.com/en/1.1.0/>.
- MADR 4.0.0: <https://adr.github.io/madr/>.
- Dependabot v2 options: <https://docs.github.com/en/code-security/dependabot/dependabot-version-updates/configuration-options-for-the-dependabot.yml-file>.
