# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
