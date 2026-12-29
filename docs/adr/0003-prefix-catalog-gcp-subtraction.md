---
status: accepted
date: 2026-12-22
decision-makers: Jetzed
---

# Embedded Google Core IPv4 baseline with GCP subtraction and DNS exclusion

## Context and Problem Statement

Blocking all Google IPv4 prefixes from `goog.json` would break Google Public
DNS (`8.8.8.8`, `8.8.4.4`) and third-party services hosted on Google Cloud
Platform without IPv6. Offline startup must also remain reliable.

## Decision Drivers

- Preserve DNS resolution and third-party GCP services over IPv4.
- Guarantee offline operation even on a fresh install with no local cache.
- Keep CIDR sorting, deduplication, and validation strictly deterministic.

## Considered Options

- Static hardcoded prefix array only
- Online fetch only with no embedded fallback
- Embedded baseline `google-prefixes.txt` + online fetch + GCP overlap subtraction + DNS exclusion

## Decision Outcome

Chosen option: "Embedded baseline `google-prefixes.txt` + online fetch + GCP
overlap subtraction + DNS exclusion", because it keeps online updates fresh,
guarantees offline fallback via `//go:embed`, writes caches atomically with
UTF-8 LF encoding, and refuses any prefix covering `8.8.8.8` or `8.8.4.4`.

### Consequences

- Good, because `ipoke start` works offline immediately on first run.
- Good, because canonical sorting eliminates noisy catalog diffs.
- Bad, because embedded baseline prefixes lag until updated via a new release if online fetching is disabled.

### Confirmation

Verified by `internal/catalog/catalog_test.go` and `scripts/check` catalog
validation in CI.

## More Information

- Google IP ranges: <https://www.gstatic.com/ipranges/goog.json> and
  <https://www.gstatic.com/ipranges/cloud.json> (live-verified `2026-12-22`:
  77 core IPv4 prefixes after exclusion).
