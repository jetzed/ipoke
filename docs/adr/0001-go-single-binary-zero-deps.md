---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# Go single-binary CLI with zero third-party runtime dependencies

## Context and Problem Statement

IPoke must run cleanly across Windows, Linux, and macOS as a self-contained
network utility without requiring end users to install separate interpreters,
runtimes, or platform-specific script files.

## Decision Drivers

- First-class cross-compilation across Windows, Linux, and macOS (`amd64`/`arm64`).
- Minimal supply-chain attack surface and reproducible static binaries.
- Built-in CIDR (`net/netip`), TLS/HTTP, JSON, and file embedding (`//go:embed`).
- Availability of mature local toolchain (`Go 1.27.5`, `gofmt`, `golangci-lint 2.16.0`).

## Considered Options

- Dual shell/PowerShell scripts
- Go single-binary CLI with zero third-party runtime dependencies
- Rust CLI
- Zig CLI

## Decision Outcome

Chosen option: "Go single-binary CLI with zero third-party runtime dependencies",
because Go `1.27.5` delivers zero-CGO static cross-compilation, strong stdlib
networking primitives (`net/netip`), `//go:embed` offline baseline support, and
strict `depguard`-enforced zero external dependencies.

### Consequences

- Good, because users download a single static binary with zero runtime dependencies.
- Good, because `govulncheck` and dependency review scope stays strictly to the Go standard library.
- Bad, because compiled binaries are larger than plain shell scripts and require a release pipeline.

### Confirmation

Enforced by `depguard` rule `no-third-party-deps` in `.golangci.yml`, `go.mod`
review, and `cross-compile` matrix jobs in `.github/workflows/ci.yml`.

## More Information

- Go latest stable release: <https://go.dev/dl/> (verified `2026-12-22`: `go1.27.5`).
- Go standard library `net/netip`: <https://pkg.go.dev/net/netip>.
