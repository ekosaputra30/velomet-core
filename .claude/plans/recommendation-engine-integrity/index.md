# Recommendation Engine Integrity — Master PRD

**Target Repositori:** `/home/koko/apps/velomet-core`  
**Stack Teknologi:** Go 1.23+ / single static binary (`CGO_ENABLED=0`, stdlib-first per blueprint P4)  
**Author:** Eko Saputra & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Current Version:** `0.1.0` — basis: `CHANGELOG.md` entry `[0.1.0] - 2026-12-03 16:05 (UTC+0800)` plus the single git tag `v0.1.0`; `[Unreleased]` is empty. At authoring time (2026-12-05) the tree was clean on `dev`; at re-audit time (2026-12-12) the branch is `feat/recommendation-engine-integrity` with this suite untracked, pending the R7b `docs(plans):` commit.  
**Target Release Version:** `0.1.1` (PATCH — value and behaviour corrections only; no schema shape change, no new enum member, no new dependency)  
**Status:** COMPLETED — 6/6 phases. Hard Gate 1 PASS 2026-12-12; Hard Gate 2 founder approval 2026-12-13; all waves executed on `feat/recommendation-engine-integrity-v0.1.1`; independent verifier PASS(100%) 2026-12-13. Commits: 0ef575a, 4631ab9, 6cae7c1, 2da09f2, c6af37d, 380530a.  
**Target Delivery:** Multi-Phase Modular Architecture, 5 execution waves  
**Confidence Score:** 97%  
**Confidence Rationale:** 100% of defects A–G are *pre-verified* by the baseline audit with `file:line` citations re-read on disk during authoring, and Hard Gate 1 re-confirmed them against the live AST on 2026-12-12: all 7 anchor citations match exactly (`internal/rules/engine.go:72`, `internal/normalizer/normalizer.go:141`, `internal/detector/signatures.go:150`, `internal/rules/filter.go:82`, `internal/contract/constants.go:89`, `internal/rules/engine.go:192`, `internal/engine/engine.go:28`), `go build ./...` = exit 0, `go vet ./...` = clean, `go test ./...` = 11/11 packages pass (10 internal + `cmd/velomet`), and caller grep shows exactly one production call site for `AppliesToVersion` (`internal/rules/engine.go:72`) and zero references to `VersionVerdict`. This closes both named design risks outright by measurement rather than assumption. What genuinely cannot be claimed before execution is the green E2E run of Phase 06 — but that is Hard Gate 3 evidence, not Hard Gate 1 evidence, so it does not depress the authoring score. That obligation remains in Phase 06's DoD.  
**Baseline Audit Reference:** `AUDIT-2026-12-05-recommendation-engine-integrity-1242` — an inline audit record, not a separate file; its ground truth is §1 of this document, with every claim re-verified on disk 2026-12-12. Founding contract: `docs/master-prd-blueprint-velomet-core.pdf`.  
**Created:** 2026-12-05 12:42 (UTC+8)  
**Completed Date:** 2026-12-13  
**Duration:** 2026-12-05 12:42 -> 2026-12-13 (authoring + 6 waves)  
**Last Updated:** 2026-12-12 (UTC+8) — Hard Gate 1 + Gate 1B re-audit  
**Verification Verdict:** `REJECT` at Gate 1B on 2026-12-12 with 6 remediation items (header consistency + 5 factual-precision defects). All 6 applied; awaiting re-verification. Mechanical ground truth passed: `go build` 0, `go vet` clean, `go test` 11/11, all 7 anchor citations line-exact. No Go source has been modified.  
**Next Milestone:** Hard Gate 2 (founder approval), then Wave 1 dispatch (Phase 01 ∥ Phase 03).  
**Primary Keywords:** `recommendation-engine`, `version-matrix`, `crux-cls`, `third-party-guard`, `impact-score`, `provenance`, `audit-coverage`

---

## 🎯 1. Executive Summary & Root Cause Analysis

### Konteks & Masalah Utama (Current Pain Points)

A real run of `velomet analyze https://onelifeadventures.com --format md` on `v0.1.0` produced a
report that is **internally inconsistent and externally unactionable**. The engine answers a different
question than the one the blueprint asks: it reports *share of the audit's own top-10 total* instead of
*absolute savings*, it reports *fabricated provenance* instead of *PSI provenance*, and it silently
drops every signal it cannot map to one of 8 hard-coded audit IDs.

The founding contract `docs/master-prd-blueprint-velomet-core.pdf` mandates three things this build
violates: a cross-version **fallback** on unknown framework version (§Version Matrix), a **domain
comparison** against the audited page for third-party classification, and a **third term** in the
impact formula. All three are absent from the code, not merely mis-tuned.

1. **A — Version gate disables tier 1 (HIGHEST LEVERAGE).** `internal/rules/engine.go:72` collapses
   "out of range" and "unparseable" into one `bool`:
   `versionOK := presetOK && preset.AppliesToVersion(versionLabel(detected.Version))`.
   `versionLabel` (`engine.go:210-215`) returns the literal `"unknown"` for a nil version;
   `parseSemVer("unknown")` fails at `internal/packs/embed.go:167`; `AppliesToVersion` returns
   `false`; `fromPreset` is never called (`engine.go:104-108`). Consequence: **all six rules in
   `internal/packs/presets/wordpress.yaml:5-76` never ran.** `wp-split-plugin-css`
   (→ `unused-css-rules`) and `wp-reduce-total-bytes` (→ `total-byte-weight`) map almost exactly onto
   the two "Generic Lighthouse guidance for…" recommendations the user actually received.
   `--preset wordpress` does not help: `internal/detector/detector.go:77-97` `applyPreset` builds
   `Version == nil`. Tests miss it because `internal/rules/engine_test.go:47-67` hand-builds
   `stack("wordpress","6.4.0")` — the only input shape that passes the gate.
2. **B — Field CLS corrupted in the JSON contract.** `internal/normalizer/normalizer.go:141` selects
   `CUMULATIVE_LAYOUT_SHIFT_SCORE` and `:146-158` copies `raw.Percentile` verbatim. CrUX expresses CLS
   in **hundredths**, proven by the repo's own fixture `internal/test/fixtures/psi_ok_mobile.json:248-254`
   (`"percentile": 4`, distribution `max: 10` = CLS 0.04). The live run returned `percentile: 50` →
   real CLS 0.50 → `internal/formatter/shared.go:137` `%.2f` → **`50.00`**. The ×100 also corrupts
   `distributions[].min/max` (`:151-156`). Lab CLS is correct because Lighthouse's
   `cumulative-layout-shift` is unitless (`normalizer.go:94`). The schema
   `internal/contract/engine-report.v1.schema.json:264-284` declares `p75` as a bare number with no
   unit, so no consumer can detect the corruption.
3. **C — Detector evidence and version dropped at the render boundary.**
   `internal/formatter/markdown.go:92-105` renders 4 of 8 `DetectedStack` fields and drops `Name`,
   `Version`, `Evidence`. `internal/formatter/pretty.go:96-104` renders evidence but never `Version`.
   The detector *does* populate evidence (`internal/detector/detector.go:61`), but
   `internal/detector/signatures.go:150-165` `extractVersion` only handles `meta-generator`(wordpress)
   and `x-powered-by`(php); `sigAsset` returns nil. `?ver=` is never parsed even though
   `internal/test/fixtures/html_wordpress.html:9-13` contains `style.css?ver=6.7`.
   `internal/prober/prober.go:207-213` truncates `HTMLSnippet` to 512 bytes while `:217-219` extracts
   `Headers["meta-generator"]` from the **full** body — and **no production consumer reads it**
   (one write at `:218`, one test read at `internal/prober/prober_test.go:191-192`). `internal/detector/signatures.go:51-52` detects Cloudflare via `cf-ray`/`server`, and
   `internal/prober/prober.go:192-205` also accepts `cf-cache-status`, but the **stack detector**
   (`detector.go` / `signatures.go`) never reads `probe.CDN`; it is consumed only by
   `internal/engine/engine.go:261-263` for `PageSummary.CDN`.
4. **D — Third-party guard is scoped away and fails open.** `internal/rules/filter.go:36` + `:78-80`
   `isFrameworkSource` exempts `lh_pack_fallback`, and 2 of the 3 delivered recommendations *were*
   fallback. `filter.go:82-97` `thirdPartyByteShare` sums **only** `WastedBytes`; `total-byte-weight`
   items carry `totalBytes` only → share is always `0`. That is exactly why REC 3 scored precisely
   `10` (= `20 × (1 − 0.5)`, pure deficit term) while the 130 KB TikTok asset contributed nothing.
   `internal/contract/psiraw.go:65` `IsThirdParty bool` is non-pointer and
   `internal/normalizer/normalizer.go:196` always writes a non-nil pointer, so "unknown" is
   indistinguishable from "first party"; `filter.go:122-125` then treats unknown hosts as first-party —
   the guard fails **open** when PSI omits `entities`. `internal/rules/engine.go:134-148`
   `fromStackPack` passes items unfiltered whereas `fromPreset` calls `matchItems` (`:124-129`), and
   `engine.go:247-249` `matchItems` silently falls back to the full list when nothing matches.
   `rules.Input` (`engine.go:28-36`) has **no page URL**, so the blueprint's domain comparison is
   unimplemented. `filter.go:21-23` `edgeConflictRuleIDs` holds only `wp-page-cache-plugin`, and
   `:60-67` suppresses only that ID — stack-pack and generic cache advice is never suppressed.
5. **E — Impact ranking measures shares, not savings.** `internal/contract/constants.go:88-98`
   `ComputeImpactScore = 40*byteShare + 40*timeShare + 20*deficit`. `internal/rules/engine.go:261-276`
   divides by the audit's **own** top-10 total, not by page weight, so a 200 KB asset cannot outrank a
   79 KB asset. REC 1 = `20 + 40×0.5496 ≈ 41.98`, REC 2 = `20 + 40×0.5099 ≈ 40.40` — the ranking is a
   ratio artefact. `metricSavings` is computed at `normalizer.go:182` and `:265-278` but **never read**;
   the blueprint's third term is missing entirely.
6. **F — Coverage ceiling silently discards audits.** `internal/rules/engine.go:192-194` `isOffending`
   requires `Score != nil && *Score < 1.0 && len(Items) > 0`. Metric audits carry no items, so
   **LCP 7.2 s and TBT 671 ms produced zero recommendations** despite both being `poor`. The
   `largest-contentful-paint` entry in `internal/packs/stack-packs.json` is dead code. Only 8 audit IDs
   are recognised; everything else reaches `fromFallback`, which returns `false` at `engine.go:150-160`
   **with no warning**. Dropped audits include `bootup-time`, `mainthread-work-breakdown`,
   `third-party-summary`, `legacy-javascript`, `duplicated-javascript`, `dom-size`, `font-display`,
   `unminified-javascript`, `unminified-css`, `uses-text-compression`, `redirects`,
   `critical-request-chains`, `uses-responsive-images`, `preload-lcp-image`, `lcp-lazy-loaded`,
   `resource-summary`. `normalizer.go:210-221` additionally truncates top-N by `wastedBytes` only, so
   `total-byte-weight` items survive on nil-ordering, not on size.
7. **G — Fabricated provenance.** `internal/engine/engine.go:28-31` hardcodes `psiVersion="5.0"`,
   `lighthouseVersion="12.6.0"`, `locale="en-US"` and writes them at `:200-202`. `engine.go:114` sets
   `FinalURL = rawURL`, discarding both the prober redirect chain (`prober.go:79-88`) and PSI's own
   `finalUrl`. `engine.go:179` takes `start := opts.Clock.Now()` **after** `fetchBoth` (`:104-109`), so
   `AnalysisDurationMs` (`:199`) is CPU-only — the report said `1ms` while stderr logged
   `elapsed=21.264670488s`. `internal/contract/psiraw.go:5-16` decodes only 3 top-level fields, so
   `fetchTime`, `lighthouseVersion`, `locale`, `finalUrl` are never available. `engine.go:251-265`
   `applyProbeSummary` mixes a second fetch's status into lab `pageSummary`, and a degraded probe
   leaves `httpStatus: 0` silently. `markdown.go:162-163` + `shared.go:170`
   `FormatFloat(v,'f',-1,64)` emit full-precision floats (`41.985091694549155`), and golden tests only
   cover whole numbers (`markdown_test.go:68`, `pretty_test.go:51`). `markdown.go:128-136`'s field-data
   table lacks the page-vs-origin marker that `pretty.go:162-166` has.

**CONFIRMED NON-BUG — do NOT "fix":** `length=unknown bytes=932382` is correct. PSI serves
gzip/chunked so `Content-Length` is absent (`internal/psi/client.go:342-353`); `bytes` is the decoded
body (`:253-254`).

### Visi Arsitektur Solutif (Desired End State)

1. **Trustworthy numbers first.** Every value in the report is either decoded from PSI or measured by
   the prober, and carries its unit. CLS is unitless in both lab and field. `fetchedAt` comes from
   PSI's `fetchTime`. `analysisDurationMs` is wall-clock from before the network call. `finalUrl` is
   the URL that was actually rendered.
2. **The version matrix falls back instead of rejecting.** A detected stack with an unknown version
   still receives tier-1 preset rules, with an explicit warning saying the version is unknown and the
   rules are applied as best-effort. Only a *known, out-of-range* version skips tier 1.
3. **Coverage is closed and loud.** Any audit with `score < 1.0` produces a recommendation or a named
   warning. Metric audits (LCP, TBT, …) are first-class inputs. Ranking is monotonic in absolute wasted
   bytes/time, not in an audit-local ratio.

---

## 🗺️ 2. Lead Orchestrator Command Map & Governance Pillars (MANDATORY WORKFLOW)

```text
                      ┌─────────────────────────────────────────┐
                      │     LEAD ORCHESTRATOR COMMAND MAP       │
                      └─────────────────────────────────────────┘
                                           │
         ┌──────────────────┬──────────────┴──────────────┬──────────────────┐
         ▼                  ▼                             ▼                  ▼
  [1. ARCHITECT]     [2. DISPATCHER]               [3. WATCHDOG]      [4. GATEKEEPER]
  Menyusun DAG,      Memetakan wave,               Memantau SLA,      Memanggil Verifier,
  membagi file       mendelegasikan                mencegah loop,     menolak wave cacat
  air-gapped         ke sub-agent                  re-route gagal     sebelum unblock
         │                  │                             │                  │
         └──────────────────┼─────────────────────────────┼──────────────────┘
                            ▼                             ▼
                    [5. COMMIT MASTER]            [6. RECONCILER]
                    Memastikan commit             Update PRD status,
                    atomik per-phase              CHANGELOG & Kanban
```

### 6 Pilar Otoritatif Lead Orchestrator

1. **Architect & Topologist**: DAG disusun dari **konflik file nyata**, bukan urutan topik.
   `internal/rules/engine.go` disentuh Phase 02, 04, 05 → ketiganya wajib serial. Phase 01 dan Phase 03
   tidak berbagi satu file pun → boleh paralel.
2. **Task Dispatcher & Scoper**: satu chunk per turn; setiap chunk ≤2 file, satu domain, ≤3 langkah.
3. **Proactive Watchdog & Circuit Breaker**: heartbeat 5 menit; SLA 5m validasi / 10m warning / 15m
   aksi; **2-Strike Rule** — dua kegagalan beruntun pada chunk yang sama = abort dan re-route ke
   `debugger`.
4. **Hard Gate 3 Gatekeeper**: `verifier` independen setelah setiap wave. Format
   `VERDICT: PASS(100%) | REJECT` dengan bukti `file:line`. Wave berikutnya tetap terkunci sampai PASS.
5. **Atomic Commit Master**: `git add <files> && git commit -m "fix(...): ... [phase-NN]" -m "Phase: phase-NN"`.
   Satu commit per fase, tidak pernah menggabungkan dua fase.
6. **Release & Governance Reconciler**: entri `CHANGELOG.md` `[0.1.1]` di Phase 06,
   `docs/CLI-REFERENCE.md` diselaraskan, status `index.md` diperbarui ke ✅ Done + hash commit.

---

## 🎨 3. Visual & Interface Design: Before vs After (KATEGORI A — CLI)

### ❌ BEFORE (observed run, `v0.1.0`, abbreviated)

```text
$ velomet analyze https://onelifeadventures.com --format md
stderr: elapsed=21.264670488s

| Field      | Value   |
|------------|---------|
| Duration   | 1ms     |          <-- CPU-only; real wall clock was 21.3s
| PSI        | 5.0     |          <-- hardcoded constant
| Lighthouse | 12.6.0  |          <-- hardcoded constant
| Locale     | en-US   |          <-- hardcoded constant

## Field Data
| Metric | P75   | Category |
|--------|-------|----------|
| CLS    | 50.00 | SLOW     |          <-- CrUX hundredths copied verbatim

## Detected Stacks
| Stack     | Category | Confidence | Source    |
|-----------|----------|------------|-----------|
| wordpress | cms      | 0.85       | asset_url |   <-- no version, no evidence

## Recommendations
1. Generic Lighthouse guidance for unused-css-rules
   Priority: medium · Impact: 41.985091694549155 · Source: lh_pack_fallback
2. Generic Lighthouse guidance for total-byte-weight
   Priority: medium · Impact: 40.39701163053679 · Source: lh_pack_fallback
3. Reduce third-party overhead for total-byte-weight
   Priority: low · Impact: 10 · Source: lh_pack_fallback

warning: version matrix: wordpress version unknown does not satisfy preset range
         ">=5.0.0 <7.0.0"; using stack pack fallback
```

### ✅ AFTER (target, same site, same flags)

```text
$ velomet analyze https://onelifeadventures.com --format md
stderr: elapsed=21.3s

| Field      | Value                          |
|------------|--------------------------------|
| Duration   | 21.3s                          |   <-- wall clock, spans the network call
| PSI        | 5.0                            |
| Lighthouse | 12.6.0                         |   <-- decoded from lighthouseResult.lighthouseVersion
| Locale     | en-US                          |   <-- decoded from lighthouseResult.configSettings.locale
| Final URL  | https://onelifeadventures.com/ |   <-- PSI finalUrl, not the requested URL

## Field Data  (p75, page)          <-- page-vs-origin scope now stated
| Metric | P75   | Category |
|--------|-------|----------|
| CLS    | 0.50  | SLOW     |          <-- hundredths converted once, at the boundary

## Detected Stacks
| Stack     | Version | Category | Confidence | Source    | Evidence                                                          |
|-----------|---------|----------|------------|-----------|-------------------------------------------------------------------|
| wordpress | 6.7     | cms      | 0.85       | asset_url | asset: …/wp-content/themes/storefront/style.css?ver=6.7, meta-generator: WordPress 6.7 |

## Recommendations
1. Improve Largest Contentful Paint
   Priority: high · Impact: 60 · Source: lh_pack_fallback
   Largest Contentful Paint is 7.2 s (score 0.00) on mobile; the target is under 2.5 s.
2. Reduce third-party overhead from googletagmanager.com
   Priority: medium · Impact: 42 · Source: lh_pack_fallback
   Sample: `https://www.googletagmanager.com/gtm.js` — 200.0 KB
3. Improve Total Blocking Time
   Priority: low · Impact: 28.9 · Source: lh_pack_fallback
   Total Blocking Time is 671 ms (score 0.00) on mobile; the target is under 200 ms.
4. Remove unused plugin CSS from global stylesheets
   Priority: low · Impact: 22.9 · Source: custom_preset
   Sample: `https://…/wp-content/plugins/…/style.css` — 79.0 KB

(no version-matrix warning: 6.7 satisfies ">=5.0.0 <7.0.0")
```

> The stack row keeps `source: asset_url` at `0.85` while still reporting `Version 6.7`: on this page the
> `<meta name="generator">` sits past the prober's 512-byte `HTMLSnippet` window
> (`internal/prober/prober.go:207-213`), so detection falls back to the `/wp-content/` asset signal and the
> version is recovered from the `meta-generator` header the prober already extracted from the full body
> (`:217-219`). Both facts are stated separately rather than one being invented from the other.
>
> These four numbers are derived from the frozen `40·byteShare + 40·timeShare + 20·deficit` formula with
> page weight `932382` B, so they can be re-derived by hand: LCP `40·1.0 + 20·1.0 = 60`; GTM
> `40·(204800/932382) + 40·(990/3000) + 20·1.0 = 41.98`; TBT `40·(671/3000) + 20·1.0 = 28.9`; CSS
> `40·(80896/932382) + 40·(780/3000) + 20·0.45 = 22.9`. The ordering is the point: the 200 KB GTM asset
> (42) outranks the 79 KB CSS asset (22.9), which it did **not** do before (40.4 vs 41.99 — inverted).
>
> The WordPress plugin recommendation is emitted with `source: custom_preset` and no third-party URL in
> its `offendingItems`. LCP and TBT are no longer silent. LCP leads because its metric value saturates
> the time term — which is exactly what "7.2 s is poor" should mean.

---

## 🌊 3b. Parallel Multi-Agent Execution Waves (DAG Matrix)

Waves are derived from **exclusive file ownership**, verified against the target list:

- `internal/rules/engine.go` is touched by Phase 02, 04, 05 → **cannot parallelise**.
- `internal/detector/detector.go` is touched by Phase 02 and 03 → Phase 03 must finish first.
- `internal/normalizer/normalizer.go` is touched by Phase 01, 04, 05 → serial after Wave 1.
- `internal/contract/psiraw.go` is touched by Phase 01 and 04 → serial after Wave 1.
- Phase 01 and Phase 03 share **zero** files → the only genuinely parallel pair.

```mermaid
graph TD
    classDef done fill:#0d592b,stroke:#2ecc71,stroke-width:2px,color:#fff;
    classDef ready fill:#1a365d,stroke:#3182ce,stroke-width:2px,color:#fff;
    classDef gate fill:#5c2d91,stroke:#9b59b6,stroke-width:2px,color:#fff;

    subgraph W1 ["Wave 1 — parallel (disjoint files)"]
        P1["Phase 01: Data Integrity & Provenance<br/><code>normalizer · psiraw · engine · formatter/shared</code>"]:::ready
        P3["Phase 03: Detector Evidence & Version<br/><code>formatter/markdown · formatter/pretty · detector/*</code>"]:::ready
    end
    subgraph W2 ["Wave 2 — serial (owns rules/engine.go)"]
        P2["Phase 02: Version Matrix Tri-State<br/><code>packs/embed · rules/engine · detector/detector</code>"]:::ready
    end
    subgraph W3 ["Wave 3 — serial (owns rules/engine.go + filter.go)"]
        P4["Phase 04: Third-Party Guard & Edge Conflict<br/><code>rules/filter · rules/engine · psiraw · normalizer</code>"]:::ready
    end
    subgraph W4 ["Wave 4 — serial (owns rules/engine.go + constants)"]
        P5["Phase 05: Impact Ranking & Coverage<br/><code>rules/engine · constants · normalizer · stack-packs.json</code>"]:::ready
    end
    subgraph FinalGate ["Wave 5 — Verification Gate"]
        P6["Phase 06: Final E2E & Golden Reconciliation<br/><code>fixtures · goldens · docs</code>"]:::gate
    end

    P1 --> P2
    P3 --> P2
    P2 --> P4
    P4 --> P5
    P5 --> P6
    P1 --> P6
    P3 --> P6
```

**Exclusive file ownership per wave (air-gap contract):**

| Wave | Phases | Files owned in this wave (no other wave may touch them) |
|---|---|---|
| **1** | 01 ∥ 03 | **01:** `internal/normalizer/normalizer.go`, `internal/contract/psiraw.go`, `internal/contract/constants.go`, `internal/engine/engine.go`, `internal/formatter/shared.go` · **03:** `internal/formatter/markdown.go`, `internal/formatter/pretty.go`, `internal/detector/signatures.go`, `internal/detector/detector.go` |
| **2** | 02 | `internal/packs/embed.go`, `internal/rules/engine.go`, `internal/detector/detector.go` |
| **3** | 04 | `internal/rules/filter.go`, `internal/rules/engine.go`, `internal/contract/psiraw.go`, `internal/normalizer/normalizer.go`, `internal/engine/engine.go` |
| **4** | 05 | `internal/rules/engine.go`, `internal/contract/constants.go`, `internal/normalizer/normalizer.go`, `internal/packs/stack-packs.json` (`internal/contract/report.go` is **read-only** in this wave — see the boundary reduction note above) |
| **5** | 06 | `internal/test/fixtures/*`, `internal/formatter/testdata/*`, `internal/formatter/markdown_test.go`, `internal/formatter/pretty_test.go`, `internal/engine/engine_test.go`, `internal/contract/schema_test.go`, `docs/`, `CHANGELOG.md` |

**Boundary reduction (flagged, not silent).** The brief's provisional list assigns
`internal/contract/report.go` to Phase 05. **This plan deliberately does not modify it.** Ranking needs
no new field: `Audit.MetricSavings` (`report.go:120-126`) and `Audit.NumericValue` already exist and are
already populated by the normalizer. Adding a ranking field to `Recommendation` would break
`engine-report.v1.schema.json`'s `additionalProperties: false` and require a schema version bump — both
explicitly forbidden by §11. Phase 05's DoD asserts `report.go` is unchanged.

**Boundary extension (flagged, not silent).** The brief's provisional file list assigns Phase 04
`internal/rules/filter.go`, `internal/rules/engine.go`, `internal/contract/psiraw.go` and
`internal/normalizer/normalizer.go`. This plan **adds `internal/engine/engine.go` to Phase 04** for one
reason: the blueprint's domain comparison needs `rules.Input.PageURL`, and the only place that can be
populated is `AnalyzeFromRawPSI`, which lives in `engine.go`. The edit is 5 lines and it is safe under the
air-gap because Phase 01 (the other `engine.go` owner) finished in Wave 1 and released the file. If the
founder prefers the brief's exact list, drop `PageURL` from Phase 04 entirely — the observed defect (the
`totalBytes` share bug) is still fixed, and only the latent "PSI omits entities" hardening is lost.

**Cross-phase handoff (explicit, so it is not mistaken for an air-gap violation):**
Phase 01 changes the **body** of `formatFloatTrim` inside `internal/formatter/shared.go` so that it
rounds to at most one decimal. Both call sites (`markdown.go:163`, `pretty.go:181`) inherit the fix
without being edited. Phase 01 therefore does **not** need `markdown.go`/`pretty.go`, and Phase 03 does
**not** need `shared.go`. The KPI that proves the handoff (`Impact: 42`, `Impact: 22.9`) is asserted in
Phase 01 and re-asserted end-to-end in Phase 06.

---

## 📋 4. Sub-Phase Breakdown Table (Air-Gapped Boundaries)

| Phase | Title | File Plan | Target File Boundaries (Air-Gapped) | Parallel Wave | Status |
|---|---|---|---|---|---|
| **Phase 01** | Data Integrity & Provenance | `phase-01-data-integrity-and-provenance.md` | `internal/normalizer/normalizer.go`, `internal/contract/psiraw.go`, `internal/contract/constants.go`, `internal/engine/engine.go`, `internal/formatter/shared.go` (+ tests) | **Wave 1** | 🟡 Ready |
| **Phase 02** | Version Matrix Tri-State | `phase-02-version-matrix-tri-state.md` | `internal/packs/embed.go`, `internal/rules/engine.go`, `internal/detector/detector.go` (+ tests) | **Wave 2** | 🔲 Blocked by W1 |
| **Phase 03** | Detector Evidence & Version | `phase-03-detector-evidence-and-version.md` | `internal/formatter/markdown.go`, `internal/formatter/pretty.go`, `internal/detector/signatures.go`, `internal/detector/detector.go` (+ tests) | **Wave 1** | 🟡 Ready |
| **Phase 04** | Third-Party Guard & Edge Conflict | `phase-04-third-party-guard-and-edge-conflict.md` | `internal/rules/filter.go`, `internal/rules/engine.go`, `internal/contract/psiraw.go`, `internal/normalizer/normalizer.go`, `internal/engine/engine.go` (+ tests) | **Wave 3** | 🔲 Blocked by W2 |
| **Phase 05** | Impact Ranking & Coverage | `phase-05-impact-ranking-and-coverage.md` | `internal/rules/engine.go`, `internal/contract/constants.go`, `internal/normalizer/normalizer.go`, `internal/packs/stack-packs.json` (+ tests; `report.go` read-only) | **Wave 4** | 🔲 Blocked by W3 |
| **Phase 06** | Final E2E & Golden Reconciliation | `phase-06-final-e2e-and-golden-reconciliation.md` | `internal/test/fixtures/*`, `internal/formatter/testdata/*`, `internal/formatter/markdown_test.go`, `internal/formatter/pretty_test.go`, `internal/engine/engine_test.go`, `internal/contract/schema_test.go`, `docs/`, `CHANGELOG.md` | **Wave 5 (Final Gate)** | 🔲 Blocked by W4 |

---

## 🗂️ 5. Comprehensive Directory & Codebase Impact Tree (Blast Radius Map)

```text
velomet-core/
├── internal/
│   ├── normalizer/
│   │   ├── normalizer.go                 # [MODIFIED] CLS hundredths→unitless (P01); IsThirdParty nil-able (P04); top-N sort by effective bytes (P05)
│   │   └── normalizer_test.go            # [MODIFIED] P01/P04/P05 regression guards
│   ├── contract/
│   │   ├── psiraw.go                     # [MODIFIED] decode fetchTime/lighthouseVersion/locale/finalUrl (P01); IsThirdParty *bool (P04)
│   │   ├── contract_test.go              # [MODIFIED] decode assertions (P01)
│   │   ├── constants.go                  # [MODIFIED] CLS scale constant (P01); impact formula docs + weight invariant (P05)
│   │   ├── report.go                     # [UNCHANGED] ranking inputs already exist on Audit.MetricSavings / NumericValue (P05)
│   │   └── engine-report.v1.schema.json  # [MODIFIED] description-only annotation on FieldMetric.p75 (P01) — no shape change
│   ├── engine/
│   │   ├── engine.go                     # [MODIFIED] provenance/timing/finalUrl (P01); pass rules.Input.PageURL (P04)
│   │   └── engine_test.go                # [MODIFIED] provenance + timing assertions (P01)
│   ├── formatter/
│   │   ├── shared.go                     # [MODIFIED] rounded impact formatting (P01)
│   │   ├── shared_test.go                # [NEW] rounding unit test (P01)
│   │   ├── markdown.go                   # [MODIFIED] 7-column stack table + scope in field header (P03)
│   │   ├── pretty.go                     # [MODIFIED] version column in stack table (P03)
│   │   ├── markdown_test.go              # [MODIFIED] non-integer impact golden (P03/P06)
│   │   └── pretty_test.go                # [MODIFIED] non-integer impact golden (P03/P06)
│   ├── detector/
│   │   ├── signatures.go                 # [MODIFIED] ?ver= + meta-generator header extraction (P03)
│   │   ├── detector.go                   # [MODIFIED] read probe.CDN (P03); preset version preservation (P02)
│   │   └── *_test.go                     # [MODIFIED] version/evidence cases
│   ├── packs/
│   │   ├── embed.go                      # [MODIFIED] tri-state version verdict (P02)
│   │   ├── stack-packs.json              # [MODIFIED] only if a metric entry already exists in shape (P05)
│   │   └── embed_test.go                 # [MODIFIED] tri-state matrix (P02)
│   ├── rules/
│   │   ├── engine.go                     # [MODIFIED] tri-state gate (P02); matched items + PageURL (P04); absolute impact + coverage (P05)
│   │   ├── filter.go                     # [MODIFIED] fallback exemption removed, totalBytes fallback, page-host compare, edge by auditId (P04)
│   │   └── *_test.go                     # [MODIFIED] all three phases
│   └── test/fixtures/
│       ├── psi_reference_mobile.json     # [NEW] scrubbed live-run fixture (P06)
│       ├── html_reference.html           # [NEW] scrubbed live HTML with meta-generator + ?ver= (P06)
│       └── report_reference.golden.*     # [NEW] json/md/pretty goldens (P06)
├── docs/
│   └── CLI-REFERENCE.md                  # [MODIFIED] document version/evidence columns + scope marker (P06)
└── CHANGELOG.md                          # [MODIFIED] [0.1.1] entry (P06)
```

---

## 🎯 6. Measurable KPIs & Success Criteria (MANDATORY)

| Dimensi | Parameter Target | Baseline (Before) | Target Sukses (After) | Cara Verifikasi (*Verification Method*) |
|---|---|---|---|---|
| **Data integrity (CLS)** | Field CLS unit conversion | `percentile: 50` renders `50.00` | `percentile: 50` renders `0.50`; `percentile: 4` renders `0.04` | `TestFieldCLSIsUnitless` on `psi_ok_mobile.json` + a `percentile: 50` literal; asserts `p75 == 0.50` and `distributions[0].max == 0.10` |
| **Provenance (version)** | Version source | `Lighthouse 12.6.0` hardcoded | `lighthouseVersion` decoded from `lighthouseResult.lighthouseVersion`; a fixture saying `9.9.9` renders `9.9.9` | `TestMetaProvenanceFromPSI` feeds `9.9.9`/`de-DE` and asserts both appear in `report.Meta` |
| **Provenance (timing)** | Wall-clock duration | `Duration 1ms` vs `elapsed=21.26s` | `analysisDurationMs ≥` measured elapsed of `AnalyzeURL` | `TestDurationSpansNetwork` with a stub PSI that sleeps 40 ms; asserts `AnalysisDurationMs >= 40` |
| **Provenance (URL)** | Final URL | `FinalURL == rawURL` always | `FinalURL` equals PSI `finalUrl` when present, else probe final URL, else requested URL | `TestFinalURLPrefersPSI` + `TestFinalURLFallsBackToRequested` |
| **Recommendation tier** | Tier-1 reachability | 0 of 6 WordPress preset rules can run when version is unknown | ≥1 recommendation with `source == "custom_preset"` on the reference fixture | `TestUnknownVersionStillUsesPreset`; reference golden contains `source: custom_preset` |
| **Anti-hallucination** | Third-party containment | `googletagmanager.com` URL under a WordPress-plugin-titled rec | Zero third-party URLs inside any recommendation whose `source == custom_preset` | `TestPresetRecHasNoThirdPartyItems` (Phase 04 assertion, surfaced here as the reference golden check): every `offendingItems[].url` host of a `custom_preset` rec is the page host or an entity marked `isFirstParty` |
| **Ranking fidelity** | Monotonic in absolute bytes | 200 KB GTM ranked **below** 79 KB CSS | Ranking monotonic in absolute `wastedBytes`/`totalBytes`: doubling an item's bytes never lowers its score | `TestImpactMonotonicInBytes`: two audits differing only in bytes → impact strictly ordered |
| **Coverage** | Silent drops | LCP 7.2 s and TBT 671 ms → 0 recs, 0 warnings | Every audit with `score < 1.0` yields a recommendation **or** a `rules: no rule for audit <id>` warning; LCP + TBT yield recs | `TestNoSilentAuditDrop`: count `score<1.0` audits == recs + `no rule` warnings; `TestMetricAuditProducesRecommendation` |
| **Evidence surface** | Detector proof rendered | stack row has 4 of 8 fields | Markdown + pretty render `Version` and `Evidence`; JSON keeps all 8 | `TestMarkdownStackTableRendersVersionAndEvidence`, `TestPrettyStackTableRendersVersion` |
| **Number formatting** | Float precision | `Impact: 41.985091694549155` | `Impact: 42` (from `41.985…`); `Impact: 22.9` (from `22.871…`) | `TestImpactRenderedRounded` on `formatFloatTrim` |
| **Contract validity** | JSON schema conformance | Not asserted on the live shape | Reference report validates against `engine-report.v1.schema.json` (`additionalProperties: false` holds) | `TestReferenceReportMatchesSchema` using the existing test-only `jsonschema/v6` validator |
| **Determinism** | Byte-stable output | – | `go test -count=50 ./...` identical output | `go test -count=50 ./...` in Phase 06 DoD |

### 🧭 6.1 Formal Traceability Matrix (Defect ➔ Phase ➔ Deterministic Assertion)

Every defect A–G maps to exactly one owning phase; every phase owns at least one defect. No orphans.

| Defect | Ringkasan | Phase | File:Line Ground Truth | Deterministic Assertion |
|---|---|---|---|---|
| **A** | Version gate disables tier 1 | **02** | `internal/rules/engine.go:72`, `internal/packs/embed.go:157-175` | `TestUnknownVersionStillUsesPreset` → `source == custom_preset`; `TestOutOfRangeSkipsPreset` → no `custom_preset`; `TestVersionVerdictTriState` covers `satisfied / unknown / rejected` |
| **B** | Field CLS ×100 corruption | **01** | `internal/normalizer/normalizer.go:141,146-158` | `TestFieldCLSIsUnitless` → `p75 == 0.50`, `max == 0.10`; `TestLabCLSUnchanged` → lab CLS still `0.00` |
| **C** | Detector evidence + version dropped | **03** | `internal/formatter/markdown.go:92-105`, `internal/detector/signatures.go:150-165` | `TestMarkdownStackTableRendersVersionAndEvidence`; `TestExtractVersionFromCoreAssetVer` → `"6.7"`; `TestExtractVersionIgnoresPluginVer` → `nil` |
| **D** | Third-party guard scoped away / fails open | **04** | `internal/rules/filter.go:36,78-97,122-125`, `internal/rules/engine.go:28-36,134-148` | `TestFallbackRecIsFiltered`; `TestTotalBytesOnlyAuditComputesShare`; `TestUnknownHostComparedToPageHost`; `TestEdgeGuardSuppressesByAuditID` |
| **E** | Impact measures shares, not savings | **05** | `internal/contract/constants.go:88-98`, `internal/rules/engine.go:261-276` | `TestImpactMonotonicInBytes`; `TestImpactUsesPageWeight`; `TestMetricSavingsInfluenceImpact` |
| **F** | Coverage ceiling silently discards audits | **05** | `internal/rules/engine.go:192-194,150-160` | `TestNoSilentAuditDrop`; `TestMetricAuditProducesRecommendation` (LCP, TBT); `TestTopNItemsSortByEffectiveBytes`; `TestInformativeAuditsExcluded` |
| **G** | Fabricated provenance + float precision | **01** (+03 call site) | `internal/engine/engine.go:28-31,114,179,199`, `internal/formatter/shared.go:170`, `internal/formatter/markdown.go:128-136` | `TestMetaProvenanceFromPSI`; `TestDurationSpansNetwork`; `TestFinalURLPrefersPSI`; `TestImpactRenderedRounded`; `TestMarkdownFieldDataScopeMarker` (render site in 03, asserted in 06) |

**Orphan check:** A→02, B→01, C→03, D→04, E→05, F→05, G→01. Phases 01–05 each own ≥1 defect;
Phase 06 owns none by design — it is the reconciliation gate that proves 01–05 hold simultaneously.
No defect is unassigned; no phase lacks a defect except the mandated final gate.

---

## 🧪 7. Concrete End-to-End Test Scenarios (MANDATORY)

All scenarios run through `engine.AnalyzeFromRawPSI(ctx, raw, probe, opts)` — the pure, network-free
seam the blueprint defines — with fixtures under `internal/test/fixtures/`. No live network in CI.

### Skenario 1: WordPress reference site — full integrity path (Happy Path)
1. **Given**: `psi_reference_mobile.json` (CLS `percentile: 50`, LCP `7200`, TBT `671`, GTM 200 KB
   `isThirdParty: true`, WordPress CSS 79 KB first-party, `entities` listing `googletagmanager.com`)
   and `html_reference.html` (`<meta name="generator" content="WordPress 6.7">` + `style.css?ver=6.7`).
2. **When**: `AnalyzeFromRawPSI` runs with a fixed `Clock` and `PresetID: "auto"`.
3. **Then**:
   - `Metrics.Field.CLS.P75 == 0.50` and `Metrics.Lab.CLS == 0.00`.
   - `DetectedStacks[0].Version == "6.7"`, `len(Evidence) >= 1`, `Name == "WordPress"`.
   - `Meta.LighthouseVersion` equals the fixture value, not the hardcoded `"12.6.0"`.
   - ≥1 recommendation with `Source == "custom_preset"`; none of its items has a
     `googletagmanager.com` URL.
   - The GTM recommendation's `ImpactScore` > the CSS recommendation's `ImpactScore`.
   - LCP and TBT each produce a recommendation.
   - `Warnings` contains **no** "does not satisfy preset range" line.

### Skenario 2: Unknown version — fallback, not rejection (Error Boundary)
1. **Given**: the same PSI fixture but a probe with no `meta-generator` and no `?ver=` asset.
2. **When**: `AnalyzeFromRawPSI` runs with `PresetID: "auto"`.
3. **Then**:
   - `DetectedStacks[0].Version == nil`.
   - `Warnings` contains exactly one line matching `version unknown; preset applied as best-effort`.
   - ≥1 recommendation with `Source == "custom_preset"` (tier 1 still reached).
   - No line contains `does not satisfy preset range` — that wording is reserved for a known,
     out-of-range version.

### Skenario 3: Known out-of-range version — tier 1 skipped (Error Boundary)
1. **Given**: probe with `meta-generator: WordPress 7.1` (outside `">=5.0.0 <7.0.0"`).
2. **When**: `AnalyzeFromRawPSI` runs.
3. **Then**:
   - `Warnings` contains one line matching `wordpress version 7.1 does not satisfy preset range`.
   - No recommendation has `Source == "custom_preset"` for `stackId == "wordpress"`.
   - Tier 2/3 recommendations still exist — the engine does not go silent.

### Skenario 4: PSI omits `entities` — guard must not fail open (Resilience)
1. **Given**: PSI fixture with `entities: []`, an item URL `https://www.googletagmanager.com/gtm.js`
   and `isThirdParty` absent, plus `rules.Input.PageURL == "https://onelifeadventures.com/"`.
2. **When**: `rules.Evaluate` runs.
3. **Then**:
   - `thirdPartyByteShare` > 0.50 for the `total-byte-weight` audit (host ≠ page host).
   - The framework-titled recommendation is replaced by a third-party recommendation.
   - A warning names the host: `third-party filter: … googletagmanager.com`.

### Skenario 5: Edge cache present — double-caching advice suppressed everywhere (Resilience)
1. **Given**: `ProbeData.Headers["cf-cache-status"] = "HIT"` and cache recommendations sourced from
   `custom_preset` (`wp-page-cache-plugin`), `psi_stack_pack` (`uses-long-cache-ttl`) and
   `lh_pack_fallback` (`uses-long-cache-ttl`).
2. **When**: `rules.Evaluate` runs.
3. **Then**:
   - All three cache recommendations are suppressed — matched by rule ID **or** audit ID.
   - Exactly one warning lists `cf-cache-status` and all three suppressed IDs, sorted.
   - Non-cache recommendations are untouched.

### Skenario 6: Degraded probe — no fabricated HTTP status (Error Boundary)
1. **Given**: `AnalyzeURL` with a stub PSI that succeeds and a prober returning `Degraded: true`.
2. **When**: the run completes.
3. **Then**:
   - `PageSummary.HTTPStatus == 0` **and** a warning explicitly says the probe was degraded and the
     status is unknown — no silent zero.
   - `Meta.AnalysisDurationMs` is still ≥ the stub's elapsed time.
   - The report is valid and the exit path is `0`.

---

## 📦 8. Artifact Contract & Verification Matrix (Input ➔ Action ➔ Evidence)

| Wave & Phase | Input Artefak | Tindakan Eksekusi Agen | Output & Bukti Terverifikasi (*Verifiable Evidence*) |
|---|---|---|---|
| **Wave 1 / Phase 01** | `psi_ok_mobile.json` (CLS `percentile: 4`), a `percentile: 50` literal, raw with `lighthouseVersion`/`locale`/`fetchTime`/`finalUrl` | TDD RGR on normalizer, psiraw, engine, formatter/shared | `TestFieldCLSIsUnitless`, `TestMetaProvenanceFromPSI`, `TestDurationSpansNetwork`, `TestImpactRenderedRounded` PASS; `go vet ./...` clean; schema still validates |
| **Wave 1 / Phase 03** | `html_wordpress.html` (`?ver=6.7`), probe with `CDN: "cloudflare"` | TDD RGR on signatures + 2 formatters | `TestExtractVersionFromCoreAssetVer`, `TestExtractVersionIgnoresPluginVer`, `TestMarkdownStackTableRendersVersionAndEvidence` PASS; golden md/pretty diffs reviewed |
| **Wave 2 / Phase 02** | preset range `">=5.0.0 <7.0.0"`; versions `"6.7"`, `nil`, `"7.1"` | TDD RGR on tri-state verdict + engine gate | `TestVersionVerdictTriState`, `TestUnknownVersionStillUsesPreset`, `TestOutOfRangeSkipsPreset` PASS; `go test ./internal/packs/... ./internal/rules/...` green |
| **Wave 3 / Phase 04** | PSI fixture with `entities: []`, items with `totalBytes` only, probe with `cf-cache-status` | TDD RGR on filter + engine + pointer plumbing | `TestFallbackRecIsFiltered`, `TestTotalBytesOnlyAuditComputesShare`, `TestUnknownHostComparedToPageHost`, `TestEdgeGuardSuppressesByAuditID` PASS |
| **Wave 4 / Phase 05** | audits with unequal absolute bytes, LCP/TBT metric audits, 12-item `total-byte-weight` | TDD RGR on impact formula + coverage + top-N sort | `TestImpactMonotonicInBytes`, `TestMetricSavingsInfluenceImpact`, `TestNoSilentAuditDrop`, `TestMetricAuditProducesRecommendation` PASS |
| **Wave 5 / Phase 06** | all fixtures + goldens | Full `go test ./...`, `go test -count=50 ./...`, `golangci-lint run`, static build, schema validation, golden reconciliation | `VERDICT: PASS(100%)` from the independent verifier; reference golden shows `CLS 0.50`, `custom_preset`, `Impact: 42`, LCP+TBT recs; `[0.1.1]` CHANGELOG entry |

---

## 🛡️ 9. Failure Modes, Edge Cases & Autonomous Recovery Playbook

1. **Failure Mode (a): CLS value change breaks a downstream consumer or golden.**
   - *Penyebab*: every existing golden, and any external consumer holding `50.00`, now receives `0.50`.
   - *Aksi Mandiri Agen*: this is a **correctness fix, not a schema break** — `p75` stays `number`,
     required fields unchanged, `additionalProperties: false` unaffected. Regenerate goldens in the
     **same commit** as the normalizer change and add `TestLabCLSUnchanged` to prove the lab path
     (`normalizer.go:94`) was not double-converted. If a golden diff shows a change in any field other
     than `metrics.field.cls.*`, treat it as a regression and stop (2-Strike Rule).
2. **Failure Mode (b): tri-state change breaks existing `AppliesToVersion` callers.**
   - *Penyebab*: `AppliesToVersion` is exported from `internal/packs`; Phase 02 changes the gate's
     semantics, and a blind signature change ripples into `embed_test.go` and any unseen caller.
   - *Aksi Mandiri Agen*: **add** `VersionVerdict(version string) VersionState` and keep
     `AppliesToVersion` as a one-line wrapper returning `VersionVerdict(v) == VersionSatisfied`
     (behaviour-preserving). The engine switches to the new method; nothing else changes. If
     `go build ./...` reports a caller outside the 3 owned files, do **not** widen the air-gap — return
     to the orchestrator for a re-partition.
3. **Failure Mode (c): fixture drift.**
   - *Penyebab*: `psi_ok_mobile.json` is shared by normalizer, engine and integration tests; editing it
     to add a `percentile: 50` case silently changes unrelated assertions.
   - *Aksi Mandiri Agen*: never mutate a shared fixture to prove new behaviour. Add a **new** fixture or
     a table-driven in-test literal. Phase 06 owns the only sanctioned fixture rewrites, and only after
     all wave gates pass.
4. **Failure Mode (d): `?ver=` mis-inference for plugin assets.**
   - *Penyebab*: `?ver=` is a WordPress convention whose value may be the plugin's own version
     (`woocommerce.css?ver=8.4.0`), not the CMS version. Naively parsing any `?ver=` would report
     "WordPress 8.4.0" — a fabricated fact, exactly the class of bug this suite removes.
   - *Aksi Mandiri Agen*: restrict `?ver=` extraction to assets under `/wp-includes/` (core-shipped) and
     explicitly **reject** `/wp-content/plugins/`. Precedence: `meta-generator` > `/wp-includes/`
     `?ver=` > `/wp-content/themes/` `?ver=` > nil. `TestExtractVersionIgnoresPluginVer` is the
     permanent guard. When only a theme `?ver=` is available the value is accepted, but the evidence
     string names its source (`asset: …?ver=6.7`) so provenance stays auditable.
5. **Failure Mode (e): guard fails closed and causes under-reporting.**
   - *Penyebab*: Phase 04 changes "unknown third-party status" from *first-party* to *compare against
     page host*. A page served from a CDN on a different host (`www` vs apex, or a proxy) would then
     classify its **own** assets as third-party and suppress every framework recommendation.
   - *Aksi Mandiri Agen*: compare hosts suffix-insensitively
     (`host == pageHost || strings.HasSuffix(host, "."+pageHost) || strings.HasSuffix(pageHost, "."+host)`)
     and never suppress when the share is `<= 0.50` (existing `ThirdPartyMajority`). Emit a warning
     whenever a suppression occurs, so under-reporting is visible, never silent. If a scenario shows
     *all* recommendations suppressed, that is a hard failure: revert the chunk and re-dispatch.
6. **Failure Mode (f): metric-audit synthesis floods the report.**
   - *Penyebab*: dropping `len(Items) > 0` from `isOffending` (Phase 05) makes every non-perfect audit
     eligible, including `informative`/`notApplicable` display modes.
   - *Aksi Mandiri Agen*: keep the gate at `Score != nil && *Score < 1.0` **and** require
     `ScoreDisplayMode` ∈ {`numeric`, `metricSavings`, `binary`}. Cap emitted metric recommendations at
     `contract.TopNItems` by absolute numeric value. `informative`/`notApplicable` audits are excluded
     by construction and are not "silent drops" — assert this in `TestInformativeAuditsExcluded`.
7. **Failure Mode (g): impact reformulation makes priorities look worse.**
   - *Penyebab*: switching the byte-share denominator from audit-local to page weight reduces every
     `impactScore`; users may read the drop as a regression.
   - *Aksi Mandiri Agen*: the `CHANGELOG.md` `[0.1.1]` entry states "impactScore is now measured against
     page weight, so absolute values are lower and no longer comparable to `0.1.0`". The KPI is
     *ordering*, not magnitude. Do not rescale to preserve old numbers.

---

## 🛑 10. Hard Governance Rules & OPSEC

1. **Hard Gate 2 — STOP.** **NO Go source file is modified until the founder explicitly approves this
   blueprint.** Authoring stops at the seven `.md` files in this directory. Any dispatch before
   approval is a governance violation, not a shortcut.
2. **Zero Secret Leak.** The PSI key is supplied only via `--api-key-file` (mode `0600`, already gated
   in `v0.1.0`) or the `PSI_API_KEY` environment variable. Never in argv, never in a fixture, never in
   a log, never in a golden file. Fixtures are scrubbed: no API keys, no cookies, no auth headers, no
   private hostnames.
3. **Zero Console Flashing.** Any subprocess stays headless (`CREATE_NO_WINDOW` / `windowsHide`).
4. **Strict Air-Gapped Wave Boundaries.** Ownership is exclusive **within a wave**, not across the whole
   plan: two phases running concurrently may never share a file. A file may be revisited by a *later*
   wave only after the earlier wave's Hard Gate 3 has passed — which is why `internal/rules/engine.go`
   legitimately appears in Waves 2, 3 and 4. What is forbidden is two phases in the **same** wave
   touching the same file. If that happens, stop and re-partition.
5. **Atomic Commit per Phase.** `git add <explicit files> && git commit -m "fix(<scope>): <subject>
   [phase-NN]" -m "Phase: phase-NN"`. No directory-wide `git add .`. No commit spanning two phases.
6. **TDD Red-Green-Refactor is mandatory** (CLAUDE.md): failing test first, minimal implementation,
   refactor green. A chunk whose test passes before the implementation is a rejected chunk.
7. **Session-Isolated Watchdog.** Heartbeat every 5 min; SLA 5m validation / 10m warning / 15m action;
   2-Strike Rule abort. Orchestrator is isolated per `CLAUDE_SESSION_ID`.
8. **Budgets.** ≤50 LOC/function, ≤3 nesting, 300 LOC/file recommended (500 max). If a chunk would
   exceed these, the chunk is wrong — split it, do not widen it.

---

## 🚫 11. Non-Goals & Anti-Over-Engineering Mandate

Founder's explicit instruction: **"don't over-engineering, don't overcomplicate things."**

This suite is a **bug-fix programme**, not a redesign. The following are **forbidden** and will be
rejected at Hard Gate 3 even if they would be "cleaner":

1. **No new packages and no new abstractions.** Every fix lands in an **existing** file. The only new
   files permitted are test files and fixtures (`shared_test.go`, `psi_reference_mobile.json`, …).
   No `internal/scoring`, no `internal/provenance`, no `internal/version`, no interface with exactly one
   implementation.
2. **No new schema version.** Not `v1.1.0`, not `1.1.0`. All fixes are value/behaviour corrections
   inside the existing `1.0.0` shape. `FieldMetric.p75` may gain a `description` string (an annotation
   that does not affect validation); it may **not** gain a `unit` enum, a `$ref`, or a required field.
3. **No configuration system, no plugin registry, no rule DSL.** The preset YAML already exists and is
   already sufficient. Do not add `rules.d/`, `matchers:`, `priority:`, or a template language.
4. **No ~20 new audit recommendation templates.** Phase 05 fixes the **mechanism** (coverage + one
   metric-audit synthesis path + explicit drop warnings), **not the catalogue**. Hand-writing an entry
   for each of `bootup-time`, `mainthread-work-breakdown`, `legacy-javascript`, … is explicitly out of
   scope. The catalogue is a content problem; this is an engine problem.
5. **No refactoring for elegance.** No renaming sprees, no interface extraction, no moving files, no
   "while I'm here" cleanups. Minimal diffs only. A reviewer must be able to read each phase diff in
   under five minutes.
6. **No new third-party dependencies.** Stdlib only, per blueprint P4. `golang.org/x/net/html`,
   `yaml.v3` and the test-only `jsonschema/v6` are already present; nothing else is added.
7. **No speculative features.** `--min-score`, `serve`, `--runs`, Astro/CodeIgniter presets and
   multi-preset support stay deferred exactly as `v0.1.0` left them.
8. **No changing the confirmed non-bug.** `length=unknown bytes=932382` is correct (gzip/chunked ⇒ no
   `Content-Length`; `bytes` is the decoded body). Do not "fix" it, do not add a `Content-Length`
   fallback, do not re-label it as an error.
9. **Prefer the 5-line fix.** Where a defect is fixable in ≤5 lines inside an existing function, write
   those 5 lines. Each phase names its 5-line fixes explicitly. A helper is justified only when the same
   logic is needed in ≥2 call sites within the same phase.

---

## 🛡️ 12. Hard Gate Status

| Gate | Requirement | Status | Evidence |
|---|---|---|---|
| **Hard Gate 1** | Independent re-audit of blueprint vs live AST, confidence ≥97% | ✅ PASS (2026-12-12, 97%) | All 7 anchor `file:line` citations re-verified on disk; `go build`/`go vet`/`go test` clean (11/11); caller grep for `AppliesToVersion`/`VersionVerdict` = 1 production call site, zero unseen callers. Residual risk deferred to Phase 06 E2E (Hard Gate 3 scope). |
| **Hard Gate 1B** | Post-review re-audit after feedback | 🔲 RE-AUDIT REQUIRED | Gate 1B ran 2026-12-12: `REJECT` on 6 items (1 header-consistency FAIL + 5 factual-precision defects). All 6 applied to this file and `phase-03`. Re-run pending. |
| **Hard Gate 2** | Founder/PM approval before any code mutation | 🔲 **AWAITING APPROVAL** | This is a STOP point. No `.go` file has been touched. |
| **Hard Gate 3** | Per-wave independent verifier, `PASS(100%)` or `REJECT` with `file:line` | 🔲 PENDING | Waves 1–5 each require a verifier run before the next unlocks. |

**Current state:** 7 planning documents authored (this file + 6 phase specs). Hard Gate 1 PROVISIONALLY PASSED at 97% by Gate 1 re-audit on 2026-12-12 (see header rationale). Zero source changes. Awaiting Hard Gate 2 (founder approval).
