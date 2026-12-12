# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - 2026-12-13

PATCH release: value and behaviour corrections only. No schema shape change
(`engine-report.v1` stays `1.0.0`), no new enum member, no new dependency.

### Fixed

- Field CLS is now unitless: CrUX reports CLS in hundredths, so `percentile: 50`
  renders `0.50` instead of `50.00`, and distribution `min`/`max` are scaled to
  match. Lab CLS is unchanged.
- PSI provenance is decoded, not fabricated: `lighthouseVersion`, `locale`,
  `fetchTime`, and `finalUrl` are read from the PSI payload, falling back to the
  documented constants only when PSI omits them. `analysisDurationMs` now spans
  the network fetch (wall clock) instead of CPU time only.
- Detected stack `Version` and `Evidence` are rendered in both `pretty` and `md`
  stack tables. WordPress versions are recovered from `?ver=` on core
  (`/wp-includes/`, `/wp-content/themes/`) assets, excluding plugin assets.
- The version matrix falls back to tier-1 preset rules on an unknown version
  (with an explicit warning) instead of silently skipping them. Only a known,
  out-of-range version skips tier 1.
- The third-party guard applies to every source (including `lh_pack_fallback`),
  measures `totalBytes` when `wastedBytes` is absent, and compares unknown hosts
  against the audited page host. The edge-cache conflict guard suppresses by
  audit ID, not only rule ID.
- Impact ranking is monotonic in absolute savings: `byteShare` divides by page
  weight, and metric audits (LCP, TBT, …) now produce recommendations. Every
  actionable audit with no template yields an explicit `rules: no rule for audit`
  warning instead of vanishing.

### Changed

- `impactScore` is now measured against page weight rather than the audit's own
  top-10 total, so absolute values are lower and **not comparable to `0.1.0`**.
  The ordering is the contract, not the magnitude. Renderers round to at most one
  decimal (`42`, `22.9`) instead of emitting full float precision.
- Field-data headers state the scope marker (`p75, page` vs `p75, origin`).

[0.1.1]: https://github.com/ekosaputra30/velomet-core/compare/v0.1.0...v0.1.1

## [0.1.0] - 2026-12-03 16:05 (UTC+0800)

First public MVP release of the PSI-to-framework-recommendation engine.

### Added

- `velomet analyze <url>` CLI converting a PSI API v5 report into a
  framework-specific recommendation report, with `pretty`, `json` and `md`
  output formats.
- Frozen `engine-report.v1` contract (schema `1.0.0`) with an embedded copy
  emitted verbatim by `velomet schema`.
- PSI v5 client with header-only BYOK (`X-Goog-Api-Key`), three bounded
  attempts, and exponential backoff with jitter on 429 and 500.
- BYOK precedence `--api-key-file` > `--api-key` > `PSI_API_KEY`, with a
  `0600` permission gate on key files and a deprecation warning for
  `--api-key`.
- SSRF guard enforced inside the dialer `Control` hook and re-validated on
  every redirect hop; private, loopback, link-local, CGNAT, NAT64 and metadata
  targets are refused before any connection is made.
- Page prober with a 128 KiB HTML cap, a 1 KiB encoded-body cap (gzip/brotli
  bomb defence), and cookie-name-only signal extraction.
- Multi-signal stack detector with per-signal confidence from a frozen six-value
  set, plus `--preset` manual override at confidence 1.00.
- Normalizer producing seven lab metrics, optional CrUX field metrics with
  origin fallback, and top-10 audit items.
- Three-tier recommendation resolution (`custom_preset` → `psi_stack_pack` →
  `lh_pack_fallback`) with SemVer range matching.
- Anti-hallucination filters: first-vs-third-party majority suppression,
  edge-cache conflict guard (Cloudflare / LiteSpeed), and impactScore ranking.
- Embedded presets for WordPress, Next.js, Vue and Laravel, plus a vendored
  Lighthouse stack-pack snapshot.
- `velomet version` with a 7-bit ASCII banner and build metadata.
- Release workflow cross-compiling static binaries for linux/darwin on
  amd64/arm64 and publishing the engine-report schema as a release asset.
- Integration test suite covering six end-to-end scenarios: WordPress +
  Cloudflare happy path, Next.js third-party majority, absent CrUX field data,
  PSI error boundary, transient prober degradation, and SSRF redirect refusal.

### Changed

- Exit codes are limited to `0` and `2`; exit `1` is reserved and unreachable
  in v0.1.
- Repository tooling is Go-only: the unused React scaffold (`web/`) and
  `biome.json` were removed.

[Unreleased]: https://github.com/ekosaputra30/velomet-core/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/ekosaputra30/velomet-core/releases/tag/v0.1.0
