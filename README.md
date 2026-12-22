# IPoke

IPoke is a single-binary CLI for **Windows**, **Linux**, and **macOS** that
resolves Google IPv4 connectivity bottlenecks by immediately rejecting outbound
connections to Google Core IPv4 subnets so clients fail over to **IPv6** with
zero delay via Happy Eyeballs (RFC 6555 / RFC 8305).

Google Public DNS (`8.8.8.8`, `8.8.4.4`) and customer-allocated Google Cloud
ranges (`cloud.json`) are excluded so DNS resolution and third-party services
hosted on GCP remain reachable over IPv4.

## How It Works

| OS      | Blocking Mechanism                                                    | Boot Persistence                                    |
| :------ | :-------------------------------------------------------------------- | :-------------------------------------------------- |
| Windows | Outbound Windows Filtering Platform block rule (`IPoke-Google-IPv4-Block`) | Persistent natively via Windows Firewall       |
| Linux   | Kernel `unreachable` routes tagged with `proto 166`                   | `systemd` unit (`/etc/systemd/system/ipoke.service`) |
| macOS   | PF anchor `com.jetzed.ipoke` with `block return out quick inet`       | `LaunchDaemon` (`/Library/LaunchDaemons/com.jetzed.ipoke.plist`) |

## Build From Source

Requires Go `1.27.5` (no CGO, no third-party dependencies):

```sh
git clone https://github.com/jetzed/ipoke.git
cd ipoke
make hooks
make check
```

To build only the static binary for the current OS (outputs to `bin/`, which is
git-ignored):

```sh
make build
```

On Windows, run `./bin/ipoke.exe`; on Linux and macOS, run `./bin/ipoke`.

## Usage

Run without arguments in an interactive terminal to open the menu, or invoke
subcommands directly (requires Administrator on Windows or `sudo` on Linux and
macOS for `start`, `stop`, `enable`, and `disable`):

```sh
ipoke version
ipoke help
ipoke status
ipoke test
ipoke start
ipoke stop
ipoke enable
ipoke disable
```

Optional flags:

- `--prefixes-url <url>` — override HTTPS URL for the maintained `google-prefixes.txt`
- `--prefixes-file <path>` — override with a local IPv4 prefix list file
- `--no-fetch` — skip online fetch; use local file (if set) or embedded baseline

IPoke reads `google-prefixes.txt` directly into memory from GitHub (falling back
to the embedded baseline inside the binary if offline) and writes **zero**
cache files on disk. GCP subtraction runs only in GitHub Actions.

See [.env.example](.env.example) for the complete list of supported `IPOKE_*`
environment variables (note: `.env` files are not auto-loaded).

## Automated Prefix Updates & Releases

A daily GitHub Actions workflow (`.github/workflows/update-prefixes.yml`) checks
Google's official `goog.json` and `cloud.json` catalogs. When the filtered
Google Core IPv4 list changes, it bumps `VERSION`, `internal/version/version.go`,
and `CHANGELOG.md`, opens an auto-merge PR, and upon merge publishes a new
immutable `vX.Y.Z` GitHub Release with cross-platform archives, SHA-256
checksums, SPDX SBOMs, and Sigstore build provenance attestations.

## Documentation

- [docs/architecture.md](docs/architecture.md) — design and package boundaries
- [docs/runbook.md](docs/runbook.md) — rollback, troubleshooting, host protections
- [docs/adr/README.md](docs/adr/README.md) — Architecture Decision Records
- [CONTRIBUTING.md](CONTRIBUTING.md) — development workflow and commit rules
- [SECURITY.md](SECURITY.md) — vulnerability reporting policy

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) and
[NOTICE](NOTICE). Copyright 2026 Jetzed.
