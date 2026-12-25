# Changelog

All notable changes to IPoke will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.5.3] - 2026-12-25

### Changed

- Interactive menu now prompts `Update now? [y/N]` and runs `update` immediately when a newer release is detected.

## [0.5.2] - 2026-12-25

### Fixed

- Interactive menu `Install / Update` option now runs `update` when `ipoke` is already installed, instead of always running `install`.

## [0.5.1] - 2026-12-25

### Fixed

- Wrote extracted release notes to `RUNNER_TEMP` in CI so GoReleaser publishes releases cleanly (includes all `0.5.0` changes).

## [0.5.0] - 2026-12-25

### Added

- Automatic cleanup of leftover `ipoke.exe.old` files on Windows startup.
- Non-blocking update availability banner in the interactive menu.
- Expanded `ipoke test` diagnostics (alias: `doctor`) checking prefix feed HTTPS reachability and install/PATH status.
- GitHub Release notes extracted directly from the matching `CHANGELOG.md` section in CI.

## [0.4.0] - 2026-12-25

### Added

- Full `ipoke update` self-updater: checks if `ipoke` is installed, compares the running version against the latest GitHub Release, downloads and SHA-256-verifies the archive when a newer release exists, or copies the running binary when it is newer or freshly downloaded from another path.

## [0.3.2] - 2026-12-25

### Changed

- Added `ipoke update` as an alias for `ipoke install` and updated the interactive menu label to `Install / Update`.

## [0.3.1] - 2026-12-25

### Changed

- Standardized CLI ANSI colors (`BLOCKED` and menu errors/admin prompts in red).
- Printed the resolved absolute output path after `ipoke download`.
- Grouped the interactive menu into `Control`, `Info & Data`, and `Setup`, and merged redundant `Start/Enable` and `Stop/Disable` entries on Windows (1-7) while keeping 1-9 on Linux/macOS.

## [0.3.0] - 2026-12-25

### Added

- Self-install and self-uninstall commands (`ipoke install`, `ipoke uninstall`) and interactive menu entries to copy/remove the binary in the standard per-user directory and manage user `PATH`.
- Mandatory explicit rule decision on `uninstall` when active or persistent rules exist (`--remove-rules` / `--keep-rules` flags in non-interactive mode, interactive prompt in TTY/menu mode).

## [0.2.1] - 2026-12-25

### Added

- Zero-dependency ANSI color output for interactive TTY sessions (`status`,
  `test`, `menu`, and action messages), automatically disabled when piped,
  when `NO_COLOR` is set, or when `TERM=dumb`.

### Fixed

- Fixed Windows `status` (and `start`/`stop`) PowerShell scripts passed via
  `-Command -` so multi-statement `if`/`else` blocks always execute and report
  accurate `ACTIVE` / `INACTIVE` state instead of `UNKNOWN`.

## [0.2.0] - 2026-12-22

### Added

- `download` subcommand (and menu option `7) Download`) saving the remote
  plain-text prefix list atomically to a local path (`--out`, default
  `google-prefixes.txt`) for optional offline use with `--prefixes-file`.

### Changed

- Moved the maintained prefix catalog URL from `internal/catalog/google-prefixes.txt`
  to `data/google-prefixes.txt`.
- Decoupled daily `data/google-prefixes.txt` updates from CLI binary releases:
  `update-prefixes.yml` now regenerates only `data/google-prefixes.txt` via
  auto-merge PR without bumping `VERSION`, editing `CHANGELOG.md`, or rebuilding
  binaries.

### Removed

- Removed `//go:embed google-prefixes.txt` from the CLI binary. Without network
  access and without `--prefixes-file`, IPoke now fails explicitly instead of
  falling back to a stale compiled-in list.
- Removed hardcoded Google Public DNS (`8.8.8.8` / `8.8.4.4`) exclusion checks
  from the runtime CLI binary. DNS exclusion remains enforced in
  `scripts/update-prefixes` and `scripts/check` for `data/google-prefixes.txt`.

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
