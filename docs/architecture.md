# IPoke Architecture

IPoke is a single-binary Go CLI (`github.com/jetzed/ipoke`) with zero
third-party runtime dependencies that manages OS-level IPv4 rejection for
Google Core service subnets across Windows, Linux, and macOS.

## Package Boundaries

```text
cmd/ipoke
  └── internal/app
        ├── internal/config      (stdlib only)
        ├── internal/version     (stdlib only)
        ├── internal/diag        (stdlib only)
        ├── internal/runner      (stdlib only)
        ├── internal/catalog     (stdlib + config + version)
        └── internal/platform    (stdlib + catalog + config + runner)

scripts/update-prefixes ── internal/catalog + internal/config
scripts/check           ── internal/catalog
```

These boundaries are enforced mechanically by `depguard` in `.golangci.yml`.

## Data Flow & Prefix Safety

1. `internal/config` parses and validates environment variables (`IPOKE_*`),
   enforcing `https://` URLs and bounded positive timeouts (`<= 60s`).
2. `internal/catalog.LoadEffective`:
   - Attempts HTTPS download of the plain-text `data/google-prefixes.txt` feed
     maintained in this repository (1 MiB body cap, zero disk writes).
   - Performs syntax-only IPv4 CIDR validation via `net/netip` (no embedded
     fallback list and no hardcoded DNS exclusions inside the CLI binary).
   - Falls back to `--prefixes-file` when explicitly provided; otherwise fails
     explicitly.
   - `ipoke download --out <path>` saves the exact remote plain-text list
     atomically for optional offline use with `--no-fetch --prefixes-file`.
   - `encoding/json`, GCP `cloud.json` subtraction, and Google Public DNS
     (`8.8.8.8`, `8.8.4.4`) exclusion are enforced strictly in
     `scripts/update-prefixes` and `scripts/check`.
3. `internal/platform.Backend` applies or removes the prefixes via OS-native
   utilities behind `runner.CommandRunner` (no intermediate shell concatenation):
   - **Windows:** `powershell.exe` over stdin manages the persistent outbound
     firewall rule `IPoke-Google-IPv4-Block` (zero files created on disk).
   - **Linux:** `ip route` manages `unreachable` routes tagged `proto 166`;
     `systemd` unit `ipoke.service` persists across reboots using `/usr/local/bin/ipoke`.
   - **macOS:** `/sbin/pfctl` manages anchor `com.jetzed.ipoke` and table
     `<ipoke_google_v4>` with `block return out quick inet proto { tcp udp }`.
     A marker-delimited block in `/etc/pf.conf` is validated with `pfctl -nf`
     before atomic replacement. `LaunchDaemon` persists across reboots.
4. `internal/diag` probes IPv6 TCP reachability and IPv4 enforcement using the
   actual active rule state so inactive rules never report a false `[BLOCKED]`.

## Release & Automation Architecture

- `.github/workflows/update-prefixes.yml` runs daily via a short-lived GitHub
  App token (`actions/create-github-app-token`), executing
  `scripts/update-prefixes`. When upstream catalogs change, it opens an
  auto-merge PR updating only `data/google-prefixes.txt` (decoupled from CLI
  binary releases, `VERSION`, and `CHANGELOG.md`).
- Merging a `VERSION` change triggers `.github/workflows/release.yml`, which tags
  `v<VERSION>` if absent, runs GoReleaser v2 for 6 OS/arch targets, generates
  SPDX SBOMs via Syft, computes SHA-256 checksums, and attests provenance via
  `actions/attest`.
