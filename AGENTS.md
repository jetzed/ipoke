# AGENTS.md

## Project & Single Entry Point

- **Project:** IPoke (`ipoke`), owned by **Jetzed** (`github.com/jetzed/ipoke`, Apache-2.0).
- **Stack:** Go `1.27.5`, zero third-party runtime dependencies (`CGO_ENABLED=0`), Windows/Linux/macOS CLI.
- **Single command entry point:** `make check` (runs policy checks, `gofmt` check, `go vet`, `golangci-lint`, `go test`, and static build identically on Windows, Linux, and macOS).
- Run `make hooks` once per clone to install `.githooks/`.

## Layout & Boundaries

- `cmd/ipoke`: thin entrypoint; imports only stdlib and `internal/app`.
- `internal/app`: CLI flag parsing, dispatch, interactive TTY menu.
- `internal/config`: typed fail-fast env/URL/timeout validation (stdlib only).
- `internal/runner`: OS command execution and privilege interfaces (stdlib only).
- `internal/version`: build-time version metadata (stdlib only).
- `internal/diag`: IPv6 reachability and IPv4 block probes (stdlib only).
- `internal/catalog`: embedded baseline `google-prefixes.txt`, plain-text HTTPS fetch in memory, CIDR validation/DNS exclusion, atomic helper for OS persistence files (no JSON/GCP subtraction in CLI binary).
- `internal/platform`: OS backends (`windows.go`, `linux.go`, `darwin.go`) behind `Backend` interface with build-tagged `new_*.go` factories.
- `scripts/check`: cross-platform repo policy, fmt, build, and Conventional Commits verifier.
- `scripts/update-prefixes`: daily prefix updater fetching Google `goog.json`/`cloud.json` and subtracting GCP ranges.
- **Naming:** lowercase `ipoke` for binary, module path, package names, and system identifiers; `IPoke` in titles and brand prose.

## Invariants (Never Violate)

- Never commit secrets, tokens, keys, `.env` files, or built binaries (`bin/`, `dist/`).
- Never skip hooks (`--no-verify`), weaken lint/security rules, delete/skip failing tests, or add blanket `nolint` suppressions.
- Never allow prefixes covering Google Public DNS (`8.8.8.8` or `8.8.4.4`) in `internal/catalog/google-prefixes.txt`.
- Never use floating tags in `.github/workflows/*.yml`; pin every external action to a 40-char commit SHA.
- Never mutate or force-push published `v*` tags or releases; every prefix update creates a new immutable PATCH version.
- Never invoke an intermediate shell for OS commands; pass explicit argv slices via `runner.CommandRunner` (or validated stdin script for Windows PowerShell).
- Never guess versions, commit SHAs, flags, or license text. Verify live against official upstream sources.

## Making Changes

1. Read relevant ADRs in `docs/adr/` and `docs/architecture.md` before structural edits.
2. Verify any new tool, version, or action SHA against official upstream documentation.
3. Keep `VERSION`, `internal/version/version.go`, and `CHANGELOG.md` synchronized.
4. Keep `.env.example` synchronized with every `IPOKE_*` key in `internal/config/config.go`.
5. Record significant architectural or policy changes as new numbered MADR 4.0.0 ADRs (never edit accepted ADRs; supersede them).
6. Run `make check` and `make security` before marking work complete.

## Enforced vs. Guidance

- **Mechanically enforced** (`.githooks/`, `scripts/check`, `.golangci.yml`, CI): UTF-8 without BOM, LF endings, final newline, `.githooks/*` executable mode (`100755`), `gofmt`/`gofumpt`/`gci`, strict `golangci-lint` v2, `depguard` package boundaries and zero third-party deps, `google-prefixes.txt` CIDR validity/sorting/DNS exclusion, `VERSION`/`version.go`/`CHANGELOG.md` sync, `.env.example` key sync, workflow 40-char SHA pins, `actionlint`, `gitleaks`, Conventional Commits 1.0.0, cross-platform tests and builds.
- **Guidance only** (human/review judgment): code readability beyond complexity gates, keeping PRs small, honest test assertions on error paths, updating prose in `README.md`/`docs/` when UX changes, verifying real OS firewall/route behavior on native Windows/Linux/macOS hosts.

## Recorded Exclusions

- **CODEOWNERS:** pending user confirmation of exact GitHub `@handle` or `@jetzed/<team>` (do not infer from local git config).
- **Third-party Go runtime dependencies:** excluded by choice (ADR-0001, ADR-0002) to keep static cross-compilation and supply chain minimal.
- **Containers, IaC, database migrations, frontend CSP:** not applicable — IPoke is a standalone single-binary local OS CLI.
- **License text changes:** Apache-2.0 (`Copyright 2026 Jetzed`) is fixed per ADR-0005 unless superseded by an explicit decision.
- **Non-blocking `Test (macos-latest)` check:** intentionally omitted from `protect-main` required checks because GitHub-hosted macOS runner queues intermittently stall and cancel; the job still runs in CI for visibility while `darwin/amd64` + `darwin/arm64` cross-compilation and `darwin_test.go` on Linux/Windows remain required.

## Standards Review

Standards last reviewed: 2026-12-22
Review interval: 3 months

At the start of a working session, compare today's date with `Standards last reviewed` plus `Review interval` (offline check).
- If overdue, inform the user once briefly, continue their task, and run the review only if they approve.
- If the user postpones, update `Standards last reviewed` (or note the postponement date right below it) and do not ask again until another interval passes.
- **Review procedure:** re-verify every accepted ADR, Go version support status, pinned GitHub Action SHAs, tool versions (`golangci-lint`, `goreleaser`, `syft`, `gitleaks`, `actionlint`, `zizmor`), and platform backend assumptions (`netsh`/PowerShell WFP, `iproute2`/`systemd`, `pfctl`/`launchd`) against current official upstream sources. Report only material changes (deprecations, successors, security issues, major standard shifts). Apply approved changes via new superseding ADRs, then update `Standards last reviewed`.

## Deeper Documentation

- [README.md](README.md) — installation, verified CLI usage, platform notes
- [CONTRIBUTING.md](CONTRIBUTING.md) — onboarding, commits, PR flow
- [SECURITY.md](SECURITY.md) — vulnerability reporting and supported versions
- [docs/architecture.md](docs/architecture.md) — boundaries, data flow, OS enforcement
- [docs/runbook.md](docs/runbook.md) — rollback, manual updates, GitHub App rotation, host protections
- [docs/adr/README.md](docs/adr/README.md) — accepted decision records
