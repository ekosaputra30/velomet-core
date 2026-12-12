# Phase 06: Final E2E & Golden Reconciliation

**Parent Plan:** [`index.md`](./index.md)  
**Target Modul / File:** `internal/test/fixtures/*`, `internal/formatter/testdata/*`, `internal/formatter/markdown_test.go`, `internal/formatter/pretty_test.go`, `internal/engine/engine_test.go`, `internal/contract/schema_test.go`, `docs/CLI-REFERENCE.md`, `CHANGELOG.md`  
**Parallel Wave:** **Wave 5 — Final Gate** (blocked by Waves 1–4)  
**Author:** Eko Saputra & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Status:** 🔲 Blocked by Wave 4  
**Completed Date:** –  
**Created:** 2026-12-05 12:42 (UTC+8)  
**Duration:** –  

---

## 🎯 1. Objective & Scope

Prove that Waves 1–4 hold **simultaneously** on one realistic report, freeze that report as a golden, and
reconcile the documentation and changelog. This phase authors **no production logic**. If a defect
surfaces here, it is fixed in the owning phase's file by re-opening that phase — never by patching it
from here.

- **In-Scope**:
  - [ ] `internal/test/fixtures/psi_reference_mobile.json`: a **scrubbed** fixture reproducing the
        observed failure (CLS `percentile: 50`, LCP 7200, TBT 671, 200 KB third-party GTM, 79 KB
        first-party WordPress CSS, `entities` listing `googletagmanager.com`).
  - [ ] `internal/test/fixtures/html_reference.html`: scrubbed HTML with
        `<meta name="generator" content="WordPress 6.7">` and `?ver=6.7` on core assets.
  - [ ] `internal/formatter/testdata/report_reference.golden.json` + `.md` + `.txt` (pretty).
  - [ ] `internal/formatter/markdown_test.go`, `internal/formatter/pretty_test.go`: replace the
        whole-number-only impact assertions (`markdown_test.go:68`, `pretty_test.go:51`) with the
        rounded-fraction goldens.
  - [ ] `internal/engine/engine_test.go`: one full-path `AnalyzeFromRawPSI` scenario test using the new
        fixtures (the six scenarios in `index.md` §7).
  - [ ] `docs/CLI-REFERENCE.md`: document the new `Version`/`Evidence` columns, the field-data scope
        marker, and that `impactScore` is now page-weight-relative.
  - [ ] `CHANGELOG.md`: `[0.1.1]` entry with the impact-semantics note.
- **Out-of-Scope**:
  - Any `.go` file outside the two `*_test.go` files named above. If a test exposes a bug, re-open the
    owning phase.
  - Mutating existing shared fixtures (`psi_ok_mobile.json`, `html_wordpress.html`, `tower_429.json`,
    `psi_no_field.json`). They keep their current bytes; new behaviour gets **new** files.
  - Schema version bump. `engine-report.v1.schema.json` stays `1.0.0`.
  - Tagging `v0.1.1` or pushing. The phase ends at a verified local commit; release is a separate
    founder decision.
  - Live-network validation. Every assertion runs through `AnalyzeFromRawPSI` with fixtures.
  - `--min-score`, `serve`, `--runs`. Still deferred.

### The 5-line fixes called out

None. This phase is verification, goldens and documentation. Any temptation to "just tweak the engine
here" is a signal to re-open Phase 01/02/03/04/05 instead.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline Evidence (`pre_verification_content`) established in baseline audit
[`AUDIT-2026-12-05-recommendation-engine-integrity-1242`](./index.md):

1. **Goldens only cover whole numbers.** `internal/formatter/markdown_test.go:68` and
   `internal/formatter/pretty_test.go:51` assert on an `impactScore` that happens to be integral, so
   the `FormatFloat(v,'f',-1,64)` defect at `internal/formatter/shared.go:170` never showed up in CI.
   The live run's `41.985091694549155` was the first time a fractional score reached a renderer.
2. **The observed failure is not reproducible from existing fixtures.** `psi_ok_mobile.json` has CLS
   `percentile: 4` (correct by luck), a single 98 KB first-party item, and no third-party entities
   beyond `example.com`. It cannot demonstrate the guard, the ranking inversion, or the metric-audit
   silence. A purpose-built fixture is required.
3. **The purity seam exists and is used.** `internal/engine/engine_test.go` already has `panicPSI`
   (which fails the test if the network path is entered) and `AnalyzeFromRawPSI` is the documented
   no-I/O entry point. Phase 06 extends that harness rather than inventing one.
4. **Schema validation tooling exists.** `internal/contract/schema_test.go` uses
   `github.com/santhosh-tekuri/jsonschema/v6` (test-only) and already asserts the embedded mirror is
   byte-identical to `schemas/engine-report.v1.schema.json`. The reference report can be validated
   against the same document without adding a dependency.
5. **The canonical schema lives at the repo root.** `schemas/engine-report.v1.schema.json` is the SSOT;
   `internal/contract/engine-report.v1.schema.json` is a byte-identical mirror enforced by
   `TestSchemaMirrorMatchesCanonical`. Any schema edit must touch both files or the test fails. **This
   phase makes no schema edit**, so both stay untouched.

### Design decisions

**1. One fixture, many assertions.** A single `psi_reference_mobile.json` drives every scenario. This
keeps the golden small and makes the "all fixes hold together" claim checkable in one diff. The fixture
is a hand-authored, scrubbed reproduction — not a captured live response — so it contains no cookies, no
API key, no real user data, and no hostname that could be mistaken for a live target. It uses
`example.com` for the page and `googletagmanager.com` for the third party (the latter is a public,
generic domain and is the actual host named in the baseline audit).

**2. Goldens are regenerated once, in this phase, and reviewed by eye.** The `-update` flag pattern
(if the repo has one) or a one-off regeneration command is run, then the diff is read line by line
against the KPIs in `index.md` §6. A golden that differs in a field not covered by a KPI is a
regression, not a new baseline.

**3. The reference report is validated against the schema in a test, not in CI YAML.** Adding a
`TestReferenceReportMatchesSchema` keeps the guarantee inside `go test ./...` where every other
guarantee lives. No workflow change.

**4. The full-path scenario asserts *relationships*, not magic numbers.** Where a number depends on the
Phase 05 weights (which are deliberately unchanged), the test asserts ordering and bounds
(`gtm.ImpactScore > css.ImpactScore`) rather than an exact value. Exact values live only in the golden,
which is regenerated when weights change by an explicit decision.

**5. Documentation states the semantic change loudly.** `docs/CLI-REFERENCE.md` gains a short
"Changed in 0.1.1" note; `CHANGELOG.md` gets the standard entry. Users who scripted against
`impactScore` magnitudes must be told the scale moved.

---

## 🎨 3. Visual & Wireframe Rule (CRITICAL HARD RULE)

### [KATEGORI A: Khusus Fitur CLI / Backend / Daemon]

#### 1. ASCII Art Header & Brand Badge

```text
 velomet · phase 06 · final gate
 one fixture, every fix, zero network
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

```text
$ go test -v -run 'TestReference' ./internal/engine/...
=== RUN   TestReferenceReportEndToEnd
=== RUN   TestReferenceReportEndToEnd/cls_is_unitless
=== RUN   TestReferenceReportEndToEnd/version_and_evidence_present
=== RUN   TestReferenceReportEndToEnd/provenance_decoded
=== RUN   TestReferenceReportEndToEnd/preset_tier_reached
=== RUN   TestReferenceReportEndToEnd/gtm_outranks_css
=== RUN   TestReferenceReportEndToEnd/lcp_and_tbt_recommended
=== RUN   TestReferenceReportEndToEnd/no_version_rejection_warning
=== RUN   TestReferenceReportEndToEnd/no_silent_drop
--- PASS: TestReferenceReportEndToEnd (0.01s)
PASS
ok  	velomet-core/internal/engine	0.014s

$ go test -v -run 'TestReferenceReportMatchesSchema|TestSchemaMirror' ./internal/contract/...
=== RUN   TestReferenceReportMatchesSchema
--- PASS: TestReferenceReportMatchesSchema (0.02s)
=== RUN   TestSchemaMirrorMatchesCanonical
--- PASS: TestSchemaMirrorMatchesCanonical (0.00s)
PASS
ok  	velomet-core/internal/contract	0.023s

$ go test -count=50 ./... | tail -4
ok  	velomet-core/internal/rules	0.402s
ok  	velomet-core/internal/formatter	0.311s
ok  	velomet-core/internal/engine	0.688s
ok  	velomet-core/internal/contract	0.455s

$ golangci-lint run
(no output, exit 0)

$ CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/velomet ./cmd/velomet && ls -l dist/velomet
-rwxr-xr-x 1 user user 6264512 Dec  5 12:42 dist/velomet

$ ./dist/velomet analyze https://example.com --format md | head -20
## Summary
| Field      | Value          |
|------------|----------------|
| Duration   | 1.2s           |
| Lighthouse | 12.6.0         |
| Locale     | en-US          |
| Final URL  | https://example.com/ |

## Field Data (p75, page)
| Metric | P75   | Category |
|--------|-------|----------|
| CLS    | 0.50  | SLOW     |

## Detected Stacks
| Stack     | Version | Category | Confidence | Source    | Evidence                 |
|-----------|---------|----------|------------|-----------|--------------------------|
| wordpress | 6.7     | cms      | 0.95       | html_meta | meta generator: WordPress |
```

> The final command is illustrative of the *shape*; the gate itself is the `AnalyzeFromRawPSI` suite,
> which needs no network.

---

## 📋 4. Technical Contracts & Data Schemas

**No schema change.** The reference report must validate against the unchanged
`engine-report.v1.schema.json` (`1.0.0`, `additionalProperties: false`).

Fixture shape (abridged):

```json
{
  "lighthouseResult": {
    "requestedUrl": "https://example.com/",
    "finalUrl": "https://example.com/",
    "fetchTime": "2026-12-05T04:00:00Z",
    "lighthouseVersion": "12.6.0",
    "configSettings": { "locale": "en-US" },
    "categories": { "performance": { "score": 0.55 } },
    "audits": {
      "cumulative-layout-shift": { "score": 0.0, "scoreDisplayMode": "numeric", "numericValue": 0.0 },
      "largest-contentful-paint": { "score": 0.0, "scoreDisplayMode": "numeric",
                                    "numericValue": 7200, "numericUnit": "millisecond",
                                    "displayValue": "7.2 s" },
      "total-blocking-time": { "score": 0.0, "scoreDisplayMode": "numeric",
                               "numericValue": 671, "numericUnit": "millisecond",
                               "displayValue": "671 ms" },
      "total-byte-weight": {
        "score": 0.6, "scoreDisplayMode": "numeric", "numericValue": 932382,
        "details": { "type": "table", "items": [
          { "url": "https://www.googletagmanager.com/gtm.js", "totalBytes": 204800, "isThirdParty": true },
          { "url": "https://example.com/wp-content/plugins/x/style.css", "totalBytes": 80896, "isThirdParty": false }
        ]}
      }
    },
    "entities": [
      { "name": "example.com", "isFirstParty": true, "domains": ["example.com"] },
      { "name": "Google Tag Manager", "isFirstParty": false, "domains": ["googletagmanager.com"] }
    ]
  },
  "loadingExperience": {
    "metrics": {
      "CUMULATIVE_LAYOUT_SHIFT_SCORE": {
        "percentile": 50, "category": "SLOW",
        "distributions": [ { "min": 0, "max": 10, "proportion": 0.4 }, { "min": 10, "proportion": 0.6 } ]
      }
    },
    "overall_category": "SLOW"
  }
}
```

**Invariants the golden must satisfy:**
- `meta.lighthouseVersion` == `"12.6.0"` **and** is read from the fixture (proved by a second test that
  changes it to `"9.9.9"` and sees `"9.9.9"`).
- `metrics.field.cls.p75` == `0.50`; `metrics.lab.cls` == `0.00`.
- `detectedStacks[0]` has `version: "6.7"` and a non-empty `evidence` array.
- At least one recommendation with `source: "custom_preset"`.
- The third-party recommendation's `impactScore` > the preset recommendation's.
- Recommendations exist for `largest-contentful-paint` and `total-blocking-time`.
- No warning contains `does not satisfy preset range`.
- The report validates against the schema.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

Phase 06 is a gate, so its "RED" is structural: the new fixtures and the full-path test are authored
first and **must fail** against the pre-Phase-01 code (they will, because CLS is `50.00`, no version is
detected, and LCP/TBT are absent). Its "GREEN" is the accumulated Wave 1–4 work. No production code is
written here.

1. **Langkah 1 (RED)**:
   - Author the two fixtures and `TestReferenceReportEndToEnd` plus its subtests, and
     `TestReferenceReportMatchesSchema`.
   - Run against a checkout of the Wave 1 base (or simply confirm on the current branch before the
     fixes are merged) that the subtests fail for the documented reasons.
2. **Langkah 2 (GREEN)**:
   - With Waves 1–4 applied, all subtests pass. Regenerate goldens.
   - Read every golden diff against the KPI table; any unexplained diff = stop.
3. **Langkah 3 (REFACTOR)**:
   - Replace the two whole-number impact assertions with the rounded goldens.
   - Confirm `go test -count=50 ./...` is byte-identical across runs (determinism).
   - Confirm the static build size is within the blueprint's ~10–18 MB envelope.

### Assertion matrix

| Test | File | Input | Expected |
|---|---|---|---|
| `TestReferenceReportEndToEnd/cls_is_unitless` | `engine_test.go` | `percentile: 50` | `Field.CLS.P75 == 0.50` |
| `.../version_and_evidence_present` | `engine_test.go` | generator meta + `?ver=6.7` | `Version == "6.7"`, `len(Evidence) >= 1` |
| `.../provenance_decoded` | `engine_test.go` | fixture `fetchTime`/`locale` | `Meta.FetchedAt`/`.Locale` match fixture |
| `.../preset_tier_reached` | `engine_test.go` | unknown version path (second fixture variant) | ≥1 `custom_preset` |
| `.../gtm_outranks_css` | `engine_test.go` | 200 KB 3P vs 79 KB 1P | GTM rec impact > CSS rec impact |
| `.../lcp_and_tbt_recommended` | `engine_test.go` | metric audits, no items | two recs present |
| `.../no_version_rejection_warning` | `engine_test.go` | version known | zero `does not satisfy preset range` |
| `.../no_silent_drop` | `engine_test.go` | fixture audits | recs + no-rule warnings == actionable count |
| `TestReferenceReportMatchesSchema` | `contract/schema_test.go` | golden JSON | `jsonschema` validation passes |
| `TestImpactRenderedRoundedGolden` | `markdown_test.go` | golden report | output contains `Impact: 42` and `Impact: 22.9` |
| `TestPrettyImpactRenderedRoundedGolden` | `pretty_test.go` | golden report | same, pretty format |
| `TestMarkdownStackGolden` | `markdown_test.go` | golden report | `\| wordpress \| 6.7 \| cms \|` row present |
| `TestGoldenDeterministic` | `formatter` | 50 runs | identical bytes |

---

## 📦 5b. Micro-Chunk Dispatch Units (P9 ceilings — do not exceed)

### 📦 Chunk 1: Reference fixtures
- **Target File(s):** `internal/test/fixtures/psi_reference_mobile.json` [NEW] & `internal/test/fixtures/html_reference.html` [NEW]
- **Domain:** `internal/test/fixtures`
- **Scope Boundary:** two data files only. Scrubbed; no secrets, no real hostnames beyond `example.com`
  and `googletagmanager.com`.

### 📦 Chunk 2: Full-path scenario test
- **Target File(s):** `internal/engine/engine_test.go` [AMEND] & `internal/contract/schema_test.go` [AMEND]
- **Domain:** `internal/engine`
- **Scope Boundary:** test files only. `TestReferenceReportEndToEnd` + `TestReferenceReportMatchesSchema`.
  No production code.

### 📦 Chunk 3: Formatter goldens
- **Target File(s):** `internal/formatter/markdown_test.go` [AMEND] & `internal/formatter/testdata/report_reference.golden.md` [NEW]
- **Domain:** `internal/formatter`
- **Scope Boundary:** one test file + one golden. Replace the whole-number impact assertion.

### 📦 Chunk 4: Docs & changelog
- **Target File(s):** `docs/CLI-REFERENCE.md` [AMEND] & `CHANGELOG.md` [AMEND]
- **Domain:** `docs`
- **Scope Boundary:** two documentation files. No code.

> `internal/formatter/pretty_test.go` and its golden are folded into Chunk 3's domain and dispatched as a
> second turn of the same chunk (still ≤2 files per turn). If the orchestrator prefers strict one-chunk
> granularity, split it into 3b — but do not merge it with Chunk 2.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [ ] Reference fixtures authored, scrubbed, and reviewed for secrets (no key, cookie, auth header, private host).
- [ ] All 13 assertions pass through `AnalyzeFromRawPSI` with **zero network access**.
- [ ] Reference report validates against `engine-report.v1.schema.json` (`1.0.0`, unchanged).
- [ ] `TestSchemaMirrorMatchesCanonical` still passes — no schema drift.
- [ ] Existing shared fixtures are byte-identical (`git diff --stat` shows only new files).
- [ ] Goldens regenerated and every diff line explained against `index.md` §6 KPIs.
- [ ] `go test -count=50 ./...` produces identical output (determinism).
- [ ] `gofmt -l .` empty; `go vet ./...` clean; `golangci-lint run` 0 errors.
- [ ] `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w"` succeeds; binary size within ~10–18 MB.
- [ ] `CHANGELOG.md` has a `[0.1.1]` entry including the impact-semantics change note.
- [ ] `docs/CLI-REFERENCE.md` documents the new columns and the scope marker.
- [ ] Independent `verifier` returns `VERDICT: PASS(100%)`.
- [ ] Files touched strictly within the fixtures, the four named `*_test.go` files (`markdown_test.go`, `pretty_test.go`, `engine_test.go`, `schema_test.go`), goldens, `docs/`, `CHANGELOG.md`.
- [ ] Atomic commit: `git commit -m "test(e2e): reconcile reference report and goldens [phase-06]" -m "Phase: phase-06"`.
- [ ] `index.md` status updated to `✅ Done`; suite status set to ✅ COMPLETED with duration.
- [ ] No tag pushed; release remains a founder decision.
