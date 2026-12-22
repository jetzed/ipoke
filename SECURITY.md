# Security Policy

## Supported Versions

Only the latest published release line receives security fixes and updated
Google IPv4 prefix catalogs.

| Version | Supported |
| :------ | :-------- |
| Latest `v0.x` release | Yes |
| Older tags | No |

## Reporting a Vulnerability

Please do **not** open a public GitHub issue for security vulnerabilities.

Report vulnerabilities privately through GitHub Security Advisories:
<https://github.com/jetzed/ipoke/security/advisories/new>

Include:

- Affected OS and IPoke version (`ipoke version`)
- Steps to reproduce or proof of concept
- Potential impact

We aim to acknowledge reports within 5 business days.

## Security Practices

- Zero third-party runtime Go dependencies (pure stdlib).
- Static binaries built with `CGO_ENABLED=0` and `-trimpath`, accompanied by
  SHA-256 checksums, Syft SPDX SBOMs, and Sigstore SLSA build provenance
  attestations (`actions/attest`).
- GitHub Actions pinned to 40-char commit SHAs with least-privilege permissions.
- Scheduled `govulncheck`, `gitleaks`, `zizmor`, Go toolchain freshness checks,
  and OpenSSF Scorecard audits.
