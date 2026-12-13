# Phase 03: Detector Evidence & Version

**Parent Plan:** [`index.md`](./index.md)  
**Target Modul / File:** `internal/formatter/markdown.go`, `internal/formatter/pretty.go`, `internal/detector/signatures.go`, `internal/detector/detector.go` (+ their `_test.go` files)  
**Parallel Wave:** **Wave 1** (parallel with Phase 01 — zero shared files)  
**Author:** Eko Saputra & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Status:** ✅ Done  
**Completed Date:** 2026-12-13  
**Created:** 2026-12-05 12:42 (UTC+8)  
**Duration:** –  

---

## 🎯 1. Objective & Scope

Close defect **C**: the detector discovers evidence and (sometimes) a version, then the renderers throw
them away — and the version extraction itself only understands two of the five signals it already
matches. After this phase, a WordPress row in the report reads
`wordpress | 6.7 | cms | 0.95 | html_meta | meta generator: WordPress` instead of
`wordpress | cms | 0.85 | asset_url`.

- **In-Scope**:
  - [x] `internal/formatter/markdown.go`: stack table renders `Name`, `Version`, `Category`,
        `Confidence`, `Source`, `Evidence`; field-data heading states the page-vs-origin scope.
  - [x] `internal/formatter/pretty.go`: stack table gains a `version` column (evidence already renders).
  - [x] `internal/detector/signatures.go`: `extractVersion` gains two additional sources — the
        `meta-generator` **header** that the prober already writes, and a `?ver=` query parameter
        restricted to core-shipped assets. Plugin assets are explicitly rejected.
  - [x] `internal/detector/detector.go`: consume `probe.CDN` so a Cloudflare edge observed only via
        `cf-cache-status` still surfaces as a detected stack.
  - [x] Tests written first (TDD RED).
- **Out-of-Scope**:
  - The engine's version *gate* — **Phase 02** (already merged into Wave 2 before this phase's output is
    consumed). This phase only improves version *discovery*.
  - Parsing `?ver=` from arbitrary/plugin assets. Explicitly rejected; see §2 decision 3.
  - Adding a `DetectedStack` JSON field. All eight fields already exist in
    `internal/contract/report.go:98-106` and in the schema; this phase only *renders* them.
  - Reordering or restyling the stack table beyond adding columns.
  - Reading `probe.Headers["meta-generator"]` for *detection* (the signal table already matches
    `meta name="generator"` inside `HTMLSnippet`). Only *version extraction* reads the header.
  - Any change to `internal/formatter/shared.go` — **Phase 01** owns it. The rounded-impact fix lands
    there and is inherited by both call sites here without edits.

### The 5-line fixes called out

- **`probe.CDN` consumption** is 3 lines in `detector.go`: if `probe.CDN != ""` and no edge candidate
  exists yet, accrue a candidate with source `http_header` and confidence
  `ConfidenceStrongSecondary`.
- **`markdown.go` stack table** is a 6-line change: two extra row cells, two extra header cells.
- **`pretty.go` stack table** is a 2-line change: one header cell, one row cell.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline Evidence (`pre_verification_content`) established in baseline audit
[`AUDIT-2026-12-05-recommendation-engine-integrity-1242`](./index.md):

1. **Markdown drops 4 of 8 fields.** `internal/formatter/markdown.go:92-105` `writeMDStacks` builds
   each row as `{stack.ID, stack.Category, fmt.Sprintf("%.2f", stack.Confidence), stack.Source}` — the
   header is `{"Stack", "Category", "Confidence", "Source"}`. `Name`, `Version`, `Evidence` are never
   referenced anywhere in `markdown.go`.
2. **Pretty drops the version.** `internal/formatter/pretty.go:96-104` `writeStacks` renders
   `{stack.ID, stack.Category, confidence, stack.Source, strings.Join(stack.Evidence, ", ")}` — evidence
   *is* present, `Version` is not.
3. **The detector does populate evidence.** `internal/detector/detector.go:61` calls
   `entry.Evidence = appendUnique(entry.Evidence, sig.evidenceFor(probe))`, and
   `signatures.go:79-102` `evidenceFor` produces strings such as `"meta generator: WordPress"` and
   `"asset: https://…/style.css?ver=6.7"`. So the data exists at the render boundary and is discarded
   there.
4. **Version extraction covers 2 of 5 signals.** `internal/detector/signatures.go:150-165`
   `extractVersion` handles only `sigMeta` + `wordpress` (via `tokenVersion(probe.HTMLSnippet, "wordpress")`)
   and `sigHeader` + `php` + `x-powered-by`. `sigAsset` returns nil at `:164`. The `?ver=` convention is
   never parsed, even though `internal/test/fixtures/html_wordpress.html:9-13` contains
   `style.css?ver=6.7` and `jquery.min.js?ver=3.7.1`.
5. **`meta-generator` header has no production consumer.** `internal/prober/prober.go:207-213`
   `collectHTML` truncates `HTMLSnippet` to 512 bytes (`snippetLimit`) but at `:217-219` extracts
   `extractGenerator(html)` from the **full** body and stores it in `pd.Headers["meta-generator"]`
   (`:218`). A repo-wide search finds one write and one read, and that read is test-only
   (`internal/prober/prober_test.go:191-192`) — no production consumer. On a page whose `<meta generator>` sits
   past byte 512 (common on real sites, where head assets precede it), `HTMLSnippet` no longer contains
   the generator — so `sigMeta` fails — while the header still holds it. This is the single cheapest
   version-recovery path in the codebase.
6. **`probe.CDN` is not consumed by stack detection.** `internal/prober/prober.go:192-205` `detectCDN` returns
   `"cloudflare"` for `cf-ray`, `cf-cache-status`, **or** a `server` containing `cloudflare`;
   `"vercel"`; `"litespeed"`. `internal/detector/signatures.go:51-52` only matches `server` and `cf-ray`
   headers — so a site that sends `cf-cache-status` without `cf-ray`/`server` is invisible to the
   detector even though the prober already classified it. `probe.CDN` is read in exactly one place,
   `internal/engine/engine.go:261-263` (into `PageSummary.CDN`), which is a display path, not detection.
7. **Field-data scope asymmetry.** `internal/formatter/pretty.go:162-166` writes
   `FIELD DATA  (p75, page|origin)` using `r.Metrics.Field.OriginFallback`.
   `internal/formatter/markdown.go:128-136` writes a bare `## Field Data` heading with no scope, so a
   markdown consumer cannot tell whether the p75 describes the page or the origin.

### Design decisions

**1. Render all eight fields — but keep the table readable.** Markdown gets seven columns
(`Stack | Version | Category | Confidence | Source | Evidence`); `Name` is redundant with `Stack` for
the four preset IDs and adds width without information, so it is **not** rendered as its own column.
It *is* retained in JSON. This is a deliberate, minimal choice: the defect is "evidence and version are
dropped", not "Name is missing". Rendering `Name` would violate the anti-over-engineering mandate for
zero user value.

`Version` renders as `—` (em dash) when nil, so the column never collapses and a reader can distinguish
"no version found" from "column omitted".

**2. Version extraction precedence is fixed and narrow.**

```text
1. meta-generator (header first, then HTMLSnippet)      -> "6.7" from "WordPress 6.7"
2. /wp-includes/ asset ?ver=                             -> "6.7"
3. /wp-content/themes/ asset ?ver=                        -> "6.7"
4. nil
```

Header-first matters because `HTMLSnippet` is truncated at 512 bytes while the header is extracted from
the full body (`prober.go:217-219`). Both paths call the same `tokenVersion` helper, so there is no
second parser.

**3. `?ver=` is accepted only for core-shipped assets.** WordPress emits `?ver=` on *every* enqueued
asset. For `/wp-includes/` the value is the WordPress core version (or the bundled library version, e.g.
jQuery `3.7.1` — see `html_wordpress.html:13`). For `/wp-content/plugins/woocommerce/…?ver=8.4.0` the
value is the **plugin's** version. Naively parsing any `?ver=` would report "WordPress 8.4.0", which is
a fabricated fact of exactly the kind this suite exists to remove.

Two guards:

- Path allowlist: only URLs containing `/wp-includes/` or `/wp-content/themes/` are considered.
  `/wp-content/plugins/` is rejected explicitly (and tested).
- Plausibility window: accept only versions with major component `>= 3 && <= 7` for WordPress. A
  `/wp-includes/` asset carrying `?ver=1.12.4` (a bundled library such as `hoverIntent`) is rejected.
  This is a 2-condition guard, not a general version heuristics engine.

When several candidates exist, take the **highest** version that passes both guards — core ships its own
version on multiple core assets, and the highest is the core version, never a library's.

**4. `probe.CDN` is a last-resort edge signal.** It is consumed only when no `cloudflare`/`vercel`/
`litespeed` candidate was already accrued from headers. It never overrides a header-derived confidence
(`ConfidenceExplicitStrong`); it contributes `ConfidenceStrongSecondary`. This keeps the frozen
confidence set (`contract.FrozenConfidenceValues`) intact — no new confidence value is introduced.

**5. Field-data scope marker in markdown.** One helper call, reusing the existing
`r.Metrics.Field.OriginFallback` flag exactly as `pretty.go:162-166` does. Heading becomes
`## Field Data (p75, page)` or `## Field Data (p75, origin)`.

---

## 🎨 3. Visual & Wireframe Rule (CRITICAL HARD RULE)

### [KATEGORI A: Khusus Fitur CLI / Backend / Daemon]

#### 1. ASCII Art Header & Brand Badge

```text
 velomet · phase 03 · evidence surface
 every claim in the report cites its proof
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

```text
$ go test -v -run 'TestExtractVersion' ./internal/detector/...
=== RUN   TestExtractVersionFromMetaGenerator
--- PASS: TestExtractVersionFromMetaGenerator (0.00s)
    "WordPress 6.7" => "6.7"
=== RUN   TestExtractVersionFromGeneratorHeader
--- PASS: TestExtractVersionFromGeneratorHeader (0.00s)
    Headers["meta-generator"]="WordPress 6.7", snippet truncated => "6.7"
=== RUN   TestExtractVersionFromCoreAssetVer
--- PASS: TestExtractVersionFromCoreAssetVer (0.00s)
    "/wp-includes/css/dashicons.min.css?ver=6.7" => "6.7"
=== RUN   TestExtractVersionIgnoresPluginVer
--- PASS: TestExtractVersionIgnoresPluginVer (0.00s)
    "/wp-content/plugins/woocommerce/a.css?ver=8.4.0" => nil
=== RUN   TestExtractVersionRejectsImplausibleCoreVer
--- PASS: TestExtractVersionRejectsImplausibleCoreVer (0.00s)
    "/wp-includes/js/hoverIntent.min.js?ver=1.12.4" => nil
=== RUN   TestDetectorReadsProbeCDN
--- PASS: TestDetectorReadsProbeCDN (0.00s)
    CDN="cloudflare" => stack cloudflare confidence 0.90
PASS
ok  	velomet-core/internal/detector	0.005s

$ go test -v -run TestMarkdownStackTable ./internal/formatter/...
=== RUN   TestMarkdownStackTableRendersVersionAndEvidence
--- PASS: TestMarkdownStackTableRendersVersionAndEvidence (0.00s)
    | Stack | Version | Category | Confidence | Source | Evidence |
    | wordpress | 6.7 | cms | 0.95 | html_meta | meta generator: WordPress |
--- PASS
ok  	velomet-core/internal/formatter	0.004s

$ velomet analyze https://example.com --format md | sed -n '/Detected Stacks/,+4p'
## Detected Stacks

| Stack | Version | Category | Confidence | Source | Evidence |
|-------|---------|----------|------------|--------|----------|
| wordpress | 6.7 | cms | 0.95 | html_meta | meta generator: WordPress |
```

---

## 📋 4. Technical Contracts & Data Schemas

**No JSON contract change.** `DetectedStack` already carries all eight fields
(`internal/contract/report.go:98-106`). This phase changes no struct and no schema; it changes
rendering and extraction.

```go
// internal/detector/signatures.go — signature unchanged, behaviour extended
func extractVersion(sig signature, probe *contract.ProbeData) *string

// internal/detector/detector.go — new last-resort edge accrual (unexported)
func accrueCDN(acc map[string]*candidate, probe *contract.ProbeData)
```

**Invariants:**
- `DetectedStack.Version` is either a real, sourced version string or `nil`. Never a preset minimum,
  never a plugin version, never a library version outside the plausibility window.
- Every non-nil `Version` has a corresponding `Evidence` entry that names the source asset or header.
- `DetectedStack.Evidence` is non-empty for every detected stack (already true; now rendered).
- Markdown and pretty stack tables both show `Version`; markdown additionally shows `Evidence`.
- Markdown field-data heading always states `page` or `origin`.
- No new confidence value; `contract.FrozenConfidenceValues()` still returns exactly six tiers.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `internal/detector/signatures_test.go`: six `TestExtractVersion*` / `TestDetectorReadsProbeCDN` cases.
   - `internal/formatter/markdown_test.go`: `TestMarkdownStackTableRendersVersionAndEvidence`,
     `TestMarkdownFieldDataScopeMarker`.
   - `internal/formatter/pretty_test.go`: `TestPrettyStackTableRendersVersion`.
   - Run `go test ./internal/detector/... ./internal/formatter/...`; the formatter tests must fail on the
     missing columns, and the version tests must fail with `nil` where a version is expected.
2. **Langkah 2 (GREEN)**:
   - Extend `extractVersion`, add `accrueCDN`, add the two columns, add the scope marker.
   - Re-run until 100% PASS.
3. **Langkah 3 (REFACTOR)**:
   - Keep `extractVersion` under 50 lines by delegating to two small helpers
     (`versionFromGenerator`, `versionFromAssets`), each ≤15 lines.
   - Verify `signatures.go` stays under 300 lines.

### Assertion matrix

| Test | File | Input | Expected |
|---|---|---|---|
| `TestExtractVersionFromMetaGenerator` | `signatures_test.go` | snippet `<meta name="generator" content="WordPress 6.7">` | `"6.7"` |
| `TestExtractVersionFromGeneratorHeader` | `signatures_test.go` | snippet truncated (no generator), `Headers["meta-generator"] = "WordPress 6.7"` | `"6.7"` — and `Evidence` names the header source, not the asset |
| `TestExtractVersionFromCoreAssetVer` | `signatures_test.go` | assets `[…/wp-includes/css/dashicons.min.css?ver=6.7]` | `"6.7"` |
| `TestExtractVersionFromThemeAssetVer` | `signatures_test.go` | assets `[…/wp-content/themes/storefront/style.css?ver=6.7]` | `"6.7"` |
| `TestExtractVersionIgnoresPluginVer` | `signatures_test.go` | assets `[…/wp-content/plugins/woocommerce/a.css?ver=8.4.0]` | `nil` |
| `TestExtractVersionRejectsImplausibleCoreVer` | `signatures_test.go` | assets `[…/wp-includes/js/hoverIntent.min.js?ver=1.12.4]` | `nil` |
| `TestExtractVersionPrefersHighestCoreVer` | `signatures_test.go` | `?ver=6.6` and `?ver=6.7` core assets | `"6.7"` |
| `TestDetectorReadsProbeCDN` | `detector_test.go` | `ProbeData{CDN:"cloudflare"}` | stack `cloudflare` present, confidence `0.90` |
| `TestDetectorCDNDoesNotOverrideHeader` | `detector_test.go` | `CDN:"cloudflare"` + `cf-ray` header | single `cloudflare` entry, confidence `0.95`, source `http_header` |
| `TestMarkdownStackTableRendersVersionAndEvidence` | `markdown_test.go` | stack `{ID:"wordpress", Version:"6.7", Source:"asset_url", Evidence:["asset: …style.css?ver=6.7","meta-generator: WordPress 6.7"]}` | row contains `| wordpress | 6.7 | cms | asset_url |` and both evidence strings |
| `TestMarkdownStackNilVersionRendersDash` | `markdown_test.go` | `Version:nil` | row contains `| — |` |
| `TestMarkdownFieldDataScopeMarker` | `markdown_test.go` | `OriginFallback:true` | heading contains `(p75, origin)`; false ⇒ `(p75, page)` |
| `TestPrettyStackTableRendersVersion` | `pretty_test.go` | stack with `Version:"6.7"` | output contains `version` header and `6.7` |

---

## 📦 5b. Micro-Chunk Dispatch Units (P9 ceilings — do not exceed)

### 📦 Chunk 1: Version extraction
- **Target File(s):** `internal/detector/signatures.go` [AMEND] & `internal/detector/signatures_test.go` [AMEND]
- **Domain:** `internal/detector`
- **Scope Boundary:** 1 source file + 1 test file. `extractVersion` + two private helpers only.

### 📦 Chunk 2: Probe CDN consumption
- **Target File(s):** `internal/detector/detector.go` [AMEND] & `internal/detector/detector_test.go` [AMEND]
- **Domain:** `internal/detector`
- **Scope Boundary:** 1 source file + 1 test file. `accrueCDN` + one call in `Detect`. **Serial after Chunk 1** (same package, same wave).

### 📦 Chunk 3: Markdown evidence surface
- **Target File(s):** `internal/formatter/markdown.go` [AMEND] & `internal/formatter/markdown_test.go` [AMEND]
- **Domain:** `internal/formatter`
- **Scope Boundary:** 1 source file + 1 test file. `writeMDStacks` + `writeMDFieldData` only.

### 📦 Chunk 4: Pretty version column
- **Target File(s):** `internal/formatter/pretty.go` [AMEND] & `internal/formatter/pretty_test.go` [AMEND]
- **Domain:** `internal/formatter`
- **Scope Boundary:** 1 source file + 1 test file. `writeStacks` only.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Tests written first and proven RED for all 13 assertions.
- [x] Markdown stack table shows `Version` and `Evidence`; pretty shows `Version`.
- [x] `?ver=` is accepted for core/theme assets and **rejected** for plugin assets (test proves it).
- [x] `probe.CDN` produces an edge stack when headers alone would not.
- [x] No fabricated version: every non-nil `Version` has a matching evidence string.
- [x] Markdown field-data heading states `page` or `origin`.
- [x] Files touched strictly within `markdown.go`, `pretty.go`, `signatures.go`, `detector.go` (+ tests).
- [x] `gofmt -l .` empty; `go vet ./...` clean; `golangci-lint run` 0 errors.
- [x] `go test ./...` 100% PASS; existing `TestEdgeConflictRegistryMatchesPresets` still green.
- [x] No new package, no new dependency, no new confidence tier.
- [x] Atomic commit: `git commit -m "fix(detector): recover stack version and render evidence [phase-03]" -m "Phase: phase-03"`.
- [x] `index.md` status updated to `✅ Done` with date and commit hash.
