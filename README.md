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
ipoke download --out google-prefixes.txt
ipoke start
ipoke start --no-fetch --prefixes-file google-prefixes.txt
ipoke stop
ipoke enable
ipoke disable
```

Optional flags:

- `--prefixes-url <url>` — override HTTPS URL for `data/google-prefixes.txt`
- `--prefixes-file <path>` — local IPv4 prefix list file (fallback or offline mode)
- `--no-fetch` — skip online download; requires `--prefixes-file`
- `--out <path>` — output file path for `download` (default: `google-prefixes.txt`)

IPoke reads `data/google-prefixes.txt` directly into memory from GitHub and
carries no embedded prefix list or hardcoded DNS exclusion. It writes zero files
on disk unless you explicitly run `ipoke download`. If the network is
unavailable and `--prefixes-file` is not set, it fails explicitly.

See [.env.example](.env.example) for the complete list of supported `IPOKE_*`
environment variables (note: `.env` files are not auto-loaded).

## Automated Prefix Data Updates & Releases

A daily GitHub Actions workflow (`.github/workflows/update-prefixes.yml`) checks
Google's official `goog.json` and `cloud.json` catalogs, excludes Google Public
DNS (`8.8.8.8` / `8.8.4.4`) and overlapping GCP ranges, and opens an auto-merge
PR updating only `data/google-prefixes.txt` (independent of CLI binary
releases, `VERSION`, and `CHANGELOG.md`).

CLI releases (`vX.Y.Z`) are published via GoReleaser v2 whenever `VERSION` is
updated on `main` or a `v*` tag is pushed, including cross-platform archives,
SHA-256 checksums, SPDX SBOMs, and Sigstore build provenance attestations.

## Documentation

- [docs/architecture.md](docs/architecture.md) — design and package boundaries
- [docs/runbook.md](docs/runbook.md) — rollback, troubleshooting, host protections
- [docs/adr/README.md](docs/adr/README.md) — Architecture Decision Records
- [CONTRIBUTING.md](CONTRIBUTING.md) — development workflow and commit rules
- [SECURITY.md](SECURITY.md) — vulnerability reporting policy

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) and
[NOTICE](NOTICE). Copyright 2026 Jetzed.
