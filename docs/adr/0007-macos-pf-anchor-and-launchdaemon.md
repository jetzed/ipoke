---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# macOS PF anchor/table and LaunchDaemon persistence

## Context and Problem Statement

IPoke supports macOS from v1. Stock macOS disables packet filtering by default
and protects `/System/Library/LaunchDaemons` with System Integrity Protection
(SIP). Outbound Google IPv4 traffic must fail immediately (TCP RST / ICMP
unreachable) rather than timing out silently.

## Decision Drivers

- Instant Happy Eyeballs failover (0ms rejection via `block return`).
- Safe, reversible integration without breaking Apple's default PF anchors.
- SIP-compatible boot persistence without touching `/System/Library/LaunchDaemons`.

## Considered Options

- Editing `/System/Library/LaunchDaemons/com.apple.pfctl.plist` (blocked by SIP)
- Injecting rules under Apple's `com.apple/*` namespace
- Dedicated PF anchor `com.jetzed.ipoke` with `table <ipoke_google_v4>` and `block return out quick inet`, marker-delimited block in `/etc/pf.conf` validated with `pfctl -nf`, plus `/Library/LaunchDaemons/com.jetzed.ipoke.plist`

## Decision Outcome

Chosen option: "Dedicated PF anchor `com.jetzed.ipoke` with
`table <ipoke_google_v4>` and `block return out quick inet`, marker-delimited
block in `/etc/pf.conf` validated with `pfctl -nf`, plus
`/Library/LaunchDaemons/com.jetzed.ipoke.plist`".

### Consequences

- Good, because `block return` emits immediate RST/ICMP unreachable for instant IPv6 failover.
- Good, because `pfctl -nf` validates `/etc/pf.conf` before atomic replacement and `disable` strips only the marked block.
- Good, because `stop` flushes only the `com.jetzed.ipoke` anchor without disabling PF globally for other tools.
- Bad, because macOS OS upgrades may replace `/etc/pf.conf`, requiring `ipoke enable` to be re-run if the marker block is removed.

### Confirmation

Unit tests in `internal/platform/darwin_test.go` verify anchor rendering,
marker upsert/strip idempotency, and LaunchDaemon persistence; live macOS
kernel enforcement remains a manual host check (not executable on Windows).

## More Information

- OpenBSD/macOS `pf.conf(5)`: <https://man.openbsd.org/pf.conf> (verified `2026-12-22`).
- OpenBSD/macOS `pfctl(8)`: <https://man.openbsd.org/pfctl> (verified `2026-12-22`).
