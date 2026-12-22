# IPoke Runbook

Operational procedures for IPoke and its GitHub repository automation.

## Emergency Rollback / Unblock

If IPoke causes unexpected connectivity issues, remove enforcement immediately:

- **Preferred (any OS):**
  - Windows (elevated PowerShell): `ipoke disable`
  - Linux (`sudo`): `sudo ipoke disable`
  - macOS (`sudo`): `sudo ipoke disable`
- **Manual fallback if the binary is unavailable:**
  - Windows (elevated PowerShell):
    `Get-NetFirewallRule -DisplayName 'IPoke-Google-IPv4-Block' -ErrorAction SilentlyContinue | Remove-NetFirewallRule`
  - Linux (`sudo`):
    - `sudo systemctl disable --now ipoke.service`
    - `sudo rm -f /etc/systemd/system/ipoke.service && sudo systemctl daemon-reload`
    - `sudo ip route flush type unreachable proto 166`
    - `sudo rm -f /usr/local/bin/ipoke`
  - macOS (`sudo`):
    - `sudo launchctl bootout system /Library/LaunchDaemons/com.jetzed.ipoke.plist`
    - `sudo rm -f /Library/LaunchDaemons/com.jetzed.ipoke.plist`
    - `sudo pfctl -a com.jetzed.ipoke -F all`
    - Remove lines between `# BEGIN ipoke` and `# END ipoke` in `/etc/pf.conf`,
      validate with `sudo pfctl -nf /etc/pf.conf`, then run
      `sudo pfctl -f /etc/pf.conf`.

## Manual Prefix Catalog Update

```sh
make update-prefixes
make check
```

If prefixes changed, open a PR on a new branch with the updated
`internal/catalog/google-prefixes.txt`, `VERSION`, `internal/version/version.go`,
and `CHANGELOG.md`.

## GitHub App Setup & Key Rotation (Automated Daily PRs)

`update-prefixes.yml` requires a dedicated GitHub App instead of a static PAT so
automated PRs trigger required CI checks and respect branch protection.

1. Create a GitHub App under the `Jetzed` organization with minimal repository
   permissions:
   - **Contents:** Read and write
   - **Pull requests:** Read and write
   - All other permissions: No access
2. Install the App **only** on `jetzed/ipoke`.
3. Generate a private key (`.pem`), store it as repository secret
   `IPOKE_APP_PRIVATE_KEY`, and store the App ID as repository variable
   `IPOKE_APP_ID`.
4. **Rotation:** Generate a new private key in the App settings, replace
   `IPOKE_APP_PRIVATE_KEY`, trigger `workflow_dispatch` on
   `update-prefixes.yml` to verify, then revoke the old key immediately.

## Host-Side GitHub Protections Checklist

These settings live on GitHub and cannot be committed to Git. Enable them on
`github.com/jetzed/ipoke`:

- [ ] **Branch protection / Ruleset for `main`:**
  - Require pull requests before merging (disallow direct pushes and force-pushes).
  - Require status checks to pass: `Test (ubuntu-latest)`,
    `Test (windows-latest)`, `Lint, Policy, and Secrets`,
    `Validate PR Commit Messages`, and cross-compile jobs. (`Test (macos-latest)`
    still runs in CI for visibility but is intentionally non-blocking due to
    GitHub-hosted macOS runner queue delays; see `AGENTS.md`.)
  - Require branches to be up to date before merging.
  - Require signed commits (recommended).
  - Restrict deletions.
  - Allow the IPoke GitHub App to auto-merge approved/passing PRs; enable
    **Allow auto-merge** in repository Settings → General.
- [ ] **Tag protection / Ruleset for `v*`:**
  - Disallow force-pushes and tag deletions so published releases stay immutable.
- [ ] **Code Security & Analysis:**
  - Enable **Secret scanning** and **Push protection**.
  - Enable **Dependabot alerts** and **Dependabot security updates**.
  - Enable **Code scanning** (required to receive SARIF uploads from `zizmor`
    and OpenSSF Scorecard).
  - Enable **Private vulnerability reporting**.
- [ ] **Actions Settings:**
  - Set default `GITHUB_TOKEN` workflow permissions to **Read repository
    contents and packages permissions**.
  - Disable "Allow GitHub Actions to create and approve pull requests" (the
    scoped GitHub App handles PRs cleanly).
- [ ] **CODEOWNERS:**
  - Confirm the GitHub `@handle` or `@jetzed/<team>` to add `.github/CODEOWNERS`
    covering `.github/`, `AGENTS.md`, `docs/adr/`, `.golangci.yml`,
    `.goreleaser.yaml`, `.gitleaks.toml`, `.zizmor.yml`, `.githooks/`, and
    `scripts/check/`.
