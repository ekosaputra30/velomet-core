# Velomet Report — https://example.com

| Field | Value |
|---|---|
| Strategy | mobile |
| Preset | auto |
| Schema | 1.0.0 |
| Final URL | https://example.com/ |
| HTTP Status | 200 |
| Fetched At | 2026-12-05T04:00:00Z |
| Duration | 2.1s |
| PSI | 5.0 |
| Lighthouse | 12.6.0 |
| Locale | en-US |

## Detected Stacks

| Stack | Version | Category | Confidence | Source | Evidence |
|---|---|---|---|---|---|
| wordpress | 6.7 | cms | 0.95 | html_meta | meta generator: WordPress, meta-generator: WordPress 6.7, asset: https://example.com/wp-content/themes/reference/style.css?ver=6.7 |

## Score

| Category | Score | Grade |
|---|---|---|
| performance | 55 | C |

## Core Web Vitals

| Metric | Value | Rating |
|---|---|---|
| FCP | 2.0 s | needs work |
| LCP | 7.2 s | poor |
| TBT | 671 ms | poor |
| CLS | 0.50 | poor |
| SI | 4.2 s | needs work |
| TTI | 5.3 s | needs work |
| TTFB | 500 ms | good |

## Field Data (p75, page)

| Metric | P75 | Category |
|---|---|---|
| LCP | 7.2 s | SLOW |
| CLS | 0.50 | SLOW |

## Recommendations

### 1. Improve Largest Contentful Paint

- Priority: high · Impact: 60 · Source: lh_pack_fallback

Largest Contentful Paint is 7.2 s (score 0.00); reduce it to improve the LCP-driven experience.

1. Identify the slow render or blocking task named in the audit.
2. Reduce blocking work on the critical path for this metric.
3. Re-run velomet analyze and confirm the metric improves.

### 2. Reduce third-party overhead for total-byte-weight

- Priority: medium · Impact: 42 · Source: lh_pack_fallback
- Sample: `https://www.googletagmanager.com/gtm.js` — 200.0 KB

Third-party domains account for 50% of wasted bytes in this audit; fix them before refactoring the framework.

1. Identify the third-party scripts listed in the offending items.
2. Defer or remove third-party scripts that the initial view does not need.
3. Verify the audit score improves after the change.

### 3. Remove unused plugin CSS from global stylesheets

- Priority: low · Impact: 22.9 · Source: custom_preset
- Sample: `https://example.com/wp-content/plugins/reference/style.css` — 79.0 KB

Plugin stylesheets are enqueued site-wide but used on few pages.

1. Identify the plugin stylesheet in the offending sample path.
2. Switch the stylesheet to conditional enqueue per page template.
3. Verify visual regressions before removing the global enqueue.

## Warnings

- third-party filter: 50% of wasted bytes are third-party; suppressed "wp-reduce-total-bytes" in favour of "third-party-wordpress-total-byte-weight"

## Result

audit completed, score gate not set (exit 0)
