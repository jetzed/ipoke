# Changelog

All notable changes to IPoke will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-22

### Added

- Initial Go CLI implementation (`github.com/jetzed/ipoke`) with zero third-party
  runtime dependencies and cross-platform builds for Windows, Linux, and macOS
  (`amd64` and `arm64`).
- Unified subcommands (`start`, `stop`, `enable`, `disable`, `status`, `test`,
  `menu`, `version`, `help`) and interactive TTY menu fallback.
- Windows Filtering Platform outbound firewall backend (`IPoke-Google-IPv4-Block`).
- Linux kernel `unreachable` routing backend (`proto 166`) with `systemd`
  persistence (`ipoke.service`).
- macOS PF anchor/table backend (`com.jetzed.ipoke`) with `LaunchDaemon`
  persistence.
- In-memory HTTPS fetch of `google-prefixes.txt` directly from GitHub with
  compiled-in `//go:embed` offline fallback and zero local cache files; GCP
  range subtraction and Google Public DNS (`8.8.8.8` / `8.8.4.4`) exclusion
  run in GitHub Actions (`scripts/update-prefixes`).
- Automated CI, security posture monitoring, immutable PATCH prefix-update PR
  workflow, GoReleaser v2 release pipeline with Syft SPDX SBOMs and Sigstore
  build provenance attestations.
- Repository governance docs (`AGENTS.md`, `CONTRIBUTING.md`, `SECURITY.md`,
  `docs/architecture.md`, `docs/runbook.md`, and MADR 4.0.0 ADRs).
