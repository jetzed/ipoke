# Contributing to IPoke

Thank you for contributing to IPoke.

## Prerequisites

- Go `1.27.5`
- GNU Make (`make`)
- `golangci-lint` `v2.16.0` (matches CI)
- Optional locally (enforced in CI): `gitleaks`, `actionlint`

## Setup

```sh
make hooks
make check
```

`make hooks` configures `git config core.hooksPath .githooks`, enabling:

- `pre-commit`: secret scan (`gitleaks` when installed), encoding/LF/pin policy
  checks on staged files, `gofmt`, and `go vet`.
- `commit-msg`: Conventional Commits 1.0.0 validation (max 72-char header, no
  trailing period).
- `pre-push`: full `scripts/check all` and `go test`.

## Commit Messages

Follow [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/):

```text
<type>(optional-scope): concise imperative summary
```

Allowed types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`,
`build`, `ci`, `chore`, `revert`.

## Standards & Decisions

- Do not add third-party Go dependencies without an accepted ADR updating
  `docs/adr/` and `.golangci.yml`.
- Keep `.env.example` in sync with `internal/config/config.go`.
- Keep `VERSION`, `internal/version/version.go`, and `CHANGELOG.md` in sync.
- Run `make check` and `make security` before opening a PR.
- Pin every external GitHub Action in `.github/workflows/` to a 40-char commit
  SHA.
