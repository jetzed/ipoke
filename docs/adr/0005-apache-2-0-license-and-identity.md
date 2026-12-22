---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# Project identity, module path, and Apache-2.0 license

## Context and Problem Statement

As a public open-source Go repository owned by the `Jetzed` organization,
IPoke needs unambiguous naming, a lowercase Go module path, and a standard
open-source license.

## Decision Drivers

- Canonical Go module path conventions (lowercase).
- Explicit copyright ownership for `Jetzed` and clear patent grant for public users.
- Exact verbatim license text without invented legal terms.

## Considered Options

- Apache-2.0
- MIT
- GPL-3.0-or-later
- Proprietary (All rights reserved)

## Decision Outcome

Chosen option: "Apache-2.0", with project identifier `ipoke`, brand title
`IPoke`, owner `Jetzed`, and Go module path `github.com/jetzed/ipoke`.

### Consequences

- Good, because public users receive clear reuse rights plus an explicit patent grant.
- Good, because `LICENSE` holds verbatim text from `https://www.apache.org/licenses/LICENSE-2.0.txt` paired with `NOTICE`.
- Bad, because `CODEOWNERS` remains pending until the exact GitHub `@handle` or team slug is confirmed by the owner.

### Confirmation

`LICENSE`, `NOTICE`, `go.mod`, and `README.md` reflect these values consistently.

## More Information

- Official Apache License 2.0 text: <https://www.apache.org/licenses/LICENSE-2.0.txt> (fetched verbatim `2026-12-22`).
