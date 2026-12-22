# Architecture Decision Records

IPoke records durable engineering, architecture, and governance decisions using
[MADR 4.0.0](https://adr.github.io/madr/).

Accepted ADRs are immutable. To change a decision, create a new sequentially
numbered ADR that supersedes the previous one.

## Index

| ADR | Title | Status | Date |
| :-- | :---- | :----- | :--- |
| [0001](0001-go-single-binary-zero-deps.md) | Go single-binary CLI with zero third-party runtime dependencies | Accepted | 2026-12-22 |
| [0002](0002-os-command-backends-with-interfaces.md) | Standard OS command backends behind testable Go interfaces | Accepted | 2026-12-22 |
| [0003](0003-prefix-catalog-gcp-subtraction.md) | Embedded Google Core IPv4 baseline with GCP subtraction and DNS exclusion | Superseded by ADR-0008 | 2026-12-22 |
| [0004](0004-automated-immutable-patch-releases.md) | Automated daily prefix PRs with immutable PATCH releases | Accepted | 2026-12-22 |
| [0005](0005-apache-2-0-license-and-identity.md) | Project identity, module path, and Apache-2.0 license | Accepted | 2026-12-22 |
| [0006](0006-single-entry-point-and-quality-gates.md) | Cross-platform Make entry point, Go policy checker, and SHA-pinned CI | Accepted | 2026-12-22 |
| [0007](0007-macos-pf-anchor-and-launchdaemon.md) | macOS PF anchor/table and LaunchDaemon persistence | Accepted | 2026-12-22 |
| [0008](0008-github-hosted-prefix-list-zero-local-cache.md) | In-memory GitHub-hosted prefix list with zero local cache files | Superseded by ADR-0009 | 2026-12-22 |
| [0009](0009-decouple-prefix-data-no-embed.md) | Decouple `data/google-prefixes.txt` from CLI binary with no embed or hardcoded DNS | Accepted | 2026-12-22 |
