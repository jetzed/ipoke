---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# Standard OS command backends behind testable Go interfaces

## Context and Problem Statement

IPoke manages OS-specific firewall and routing rules on Windows (WFP), Linux
(`iproute2` + `systemd`), and macOS (`pfctl` + `launchd`). We must decide
between third-party native binding libraries and standard built-in OS tools.

## Decision Drivers

- Maintain zero third-party Go dependencies and `CGO_ENABLED=0`.
- Keep all three OS backends unit-testable on any host OS without admin privileges.
- Avoid command-injection vulnerabilities from shell string concatenation.

## Considered Options

- Standard OS command utilities behind `runner.CommandRunner` and `runner.PrivilegeChecker`
- Third-party netlink (Linux) and COM/WFP (Windows) libraries plus `pfctl` (macOS)

## Decision Outcome

Chosen option: "Standard OS command utilities behind `runner.CommandRunner` and
`runner.PrivilegeChecker`", because it eliminates third-party runtime
dependencies, preserves pure cross-compilation, and lets unit tests validate
Windows, Linux, and macOS backends on every CI runner.

### Consequences

- Good, because no CGO or platform-specific C headers are needed to build all 6 targets.
- Good, because command execution passes explicit argv slices (or validated stdin script for Windows PowerShell).
- Bad, because runtime hosts must have standard OS tools present (`powershell.exe`, `ip`/`systemctl`, `pfctl`/`launchctl`).

### Confirmation

Unit tests in `internal/platform/{linux,windows,darwin}_test.go` exercise all
three backends on every OS in `.github/workflows/ci.yml`.

## More Information

- Verified `2026-12-22`. Related to ADR-0001 and ADR-0007.
