# Phase 05: Impact Ranking & Coverage

**Parent Plan:** [`index.md`](./index.md)  
**Target Modul / File:** `internal/rules/engine.go`, `internal/contract/constants.go`, `internal/normalizer/normalizer.go`, `internal/packs/stack-packs.json` (+ their `_test.go` files)  
**Parallel Wave:** **Wave 4** (serial — blocked by Wave 3; owns `internal/rules/engine.go`)  
**Author:** Eko Saputra & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Status:** 🔲 Blocked by Wave 3  
**Completed Date:** –  
**Created:** 2026-12-05 12:42 (UTC+8)  
**Duration:** –  

---

## 🎯 1. Objective & Scope

Close defects **E** (impact measures an audit-local ratio, so 200 KB ranks below 79 KB) and **F**
(LCP 7.2 s and TBT 671 ms produce no recommendation and no warning). Both are *mechanism* bugs in one
file. This phase changes **no weights, no thresholds, no catalogue size**.

- **In-Scope**:
  - [ ] `internal/rules/engine.go`: page-weight denominator; metric-savings term; metric-audit
        synthesis path; explicit warning for any audit that still yields nothing; display-mode gate.
  - [ ] `internal/contract/constants.go`: `ComputeImpactScore` documentation plus one new constant
        (`impactPageWeightFloorBytes`) — **the 40/40/20 weights stay exactly as they are**.
  - [ ] `internal/normalizer/normalizer.go`: top-N selection orders by *effective* bytes
        (`wastedBytes` else `totalBytes`) so `total-byte-weight` items survive on size.
  - [ ] `internal/packs/stack-packs.json`: **only if** the existing metric entry needs its
        `largest-contentful-paint` key reused; no new keys are authored beyond what already exists.
  - [ ] Tests written first (TDD RED).
- **Out-of-Scope**:
  - **Authoring ~20 new recommendation templates.** This is the founder's explicit prohibition. The
    fix is one synthesis path that composes a recommendation from the audit's own `Title`,
    `DisplayValue`, and `NumericUnit`. `bootup-time`, `mainthread-work-breakdown`, `legacy-javascript`,
    `duplicated-javascript`, `dom-size`, `font-display`, `unminified-*`, `uses-text-compression`,
    `redirects`, `critical-request-chains`, `uses-responsive-images`, `preload-lcp-image`,
    `lcp-lazy-loaded`, `resource-summary` get coverage through that path, **not** through hand-written
    entries. No entry is added to `stack-packs.json` for them.
  - `internal/contract/report.go` — **not modified**. The ranking inputs already exist on
    `Audit.MetricSavings` (populated at `normalizer.go:182`, `:265-278`) and `Audit.NumericValue`.
    Adding a field to `Recommendation` would be a schema shape change (`additionalProperties: false`),
    which is forbidden. This phase deliberately leaves the file untouched; the predicted edit was
    unnecessary.
  - Changing `PriorityThreshold*` or `ThirdPartyMajority`. Only the *inputs* to the score were wrong.
  - Changing `impactTimeCapMs` (`3000`) — it remains the saturation point for the time term.
  - A scoring DSL, per-audit weight overrides, or a config file. Weights are constants.
  - Re-ranking recommendations that were already correct (tie-break stays `id` asc).

### The 5-line fixes called out

- **Metric-savings term**: 4 lines in `impactFor` — read `audit.MetricSavings`, take the max of
  LCP/TBT/FCP/INP, `math.Max` it with the summed item `wastedMs`.
- **Display-mode gate**: 5 lines in `isOffending` — replace `len(Items) > 0` with a small set check.
- **Page-weight denominator**: 3 lines — `pageWeight(in)` looks up `total-byte-weight` in `in.Audits`.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline Evidence (`pre_verification_content`) established in baseline audit
[`AUDIT-2026-12-05-recommendation-engine-integrity-1242`](./index.md):

1. **The formula.** `internal/contract/constants.go:88-98`:
   `raw := 40.0*byteShare + 40.0*timeShare + 20.0*auditScoreDeficit`.
2. **The denominator.** `internal/rules/engine.go:261-276` `byteShare` sums `wastedBytes` and divides by
   the sum of `totalBytes` **of the same item list** — i.e. the audit's own top-10 total. For
   `unused-css-rules` (79 KB) the share was `0.5496`; for `total-byte-weight` (200 KB GTM) it was
   `0.5099`. Because the denominators differ per audit, the 200 KB asset scored **lower** than the 79 KB
   asset. Observed: `Impact: 41.985091694549155` vs `40.39701163053679`.
3. **The ignored savings.** `internal/normalizer/normalizer.go:182` sets `MetricSavings` via
   `savingsFor`, and `:265-278` maps `details.overallSavingsMs` to LCP/FCP. `internal/rules/engine.go`
   never reads `audit.MetricSavings` — the field is computed and discarded.
4. **The coverage gate.** `internal/rules/engine.go:192-194`:
   `return audit.Score != nil && *audit.Score < 1.0 && len(audit.Items) > 0`.
   Metric audits (`largest-contentful-paint`, `total-blocking-time`, `first-contentful-paint`,
   `speed-index`, `interactive`, `cumulative-layout-shift`) carry `numericValue` and no `items`, so they
   fail on the last clause. Observed: Perf 55, LCP 7.2 s poor, TBT 671 ms poor — **zero**
   recommendations for either.
5. **The silent drop.** `internal/rules/engine.go:150-160` `fromFallback` returns `false` when
   `packs.Fallback(audit.ID)` has no entry, and `resolveOne` returns `(zero, false)`, which
   `resolveTiers` skips at `:82-84` with no warning. Sixteen named audits are dropped this way.
6. **The dead catalogue entry.** `internal/packs/stack-packs.json` already has
   `generic["largest-contentful-paint"]` (title `"Improve Largest Contentful Paint"`, three steps) and
   `generic["server-response-time"]`, but neither is ever reachable because `isOffending` rejects them.
   Note `generic` has **no** `total-blocking-time` entry — which is precisely why the fix must be a
   *mechanism*, not a catalogue.
7. **The top-N sort.** `internal/normalizer/normalizer.go:210-221` `itemLess` returns
   `a.WastedBytes != nil` first, so `total-byte-weight` items (all `wastedBytes == nil`) sort after every
   `wastedBytes`-bearing item and are truncated by `TopNItems` at `:220-222` by URL order, not by size.

### Design decisions

**1. Fix the denominator, keep the weights.** The blueprint's three terms are byte share, time share and
score deficit. The weights `40/40/20` are a product decision that this phase has no mandate to change.
The bug is that "share" was computed against an audit-local denominator. Define page weight once:

```go
// pageWeight returns the audited page's total transfer bytes, or 0 when unknown.
// It reads the same audit the normalizer already uses for PageSummary.TotalBytes.
func pageWeight(audits []contract.Audit) int64 {
	for _, audit := range audits {
		if audit.ID == "total-byte-weight" && audit.NumericValue != nil {
			return int64(math.Round(*audit.NumericValue))
		}
	}
	return 0
}
```

Then `byteShare(items, weight)` = `sum(effectiveBytes(item)) / weight`, clamped to `[0,1]`. When
`weight == 0` (a direct `Evaluate` call with no page-weight audit), fall back to the audit-local
denominator so existing unit tests remain meaningful — and document that as the degraded mode.

**2. The time term reads metric savings, then the metric's own value.** A recommendation's time impact
must reflect *how many milliseconds are at stake*, not only the sum of per-item `wastedMs` (absent for
metric audits and for `total-byte-weight`). Three sources, in decreasing authority:

```go
func timeImpact(audit contract.Audit, items []contract.AuditItem) float64 {
	ms := sumWastedMs(items)
	if audit.MetricSavings != nil {
		ms = math.Max(ms, maxSavingsMs(audit.MetricSavings))
	}
	if ms == 0 && audit.NumericValue != nil && derefUnit(audit.NumericUnit) == "millisecond" {
		ms = *audit.NumericValue // measured metric value, used as a time-at-stake proxy
	}
	return clamp01(ms / impactTimeCapMs)
}
```

`max` rather than `sum` prevents double-counting: `MetricSavings` and item `wastedMs` describe the same
recoverable time. The third branch is a **documented proxy, not a prediction**: for a metric audit with no
savings data, the measured value (e.g. LCP 7200 ms) stands in for the time at stake, and because it
usually exceeds the 3000 ms cap it saturates the time term to `1.0`. That is the intended reading — a
7.2 s LCP should dominate the ranking, not be invisible. It is deliberately *not* `numericValue −
goodThreshold`, because a per-metric threshold table would be exactly the configuration surface this
suite forbids. The proxy is guarded by the `millisecond` unit check so a unitless CLS audit never
contributes 0.5 ms of "time".

**3. Coverage: display-mode gate replaces the items gate.** The contract's display modes are the
authoritative statement of whether an audit is actionable:

```go
func isOffending(audit contract.Audit) bool {
	if audit.Score == nil || *audit.Score >= 1.0 {
		return false
	}
	switch audit.ScoreDisplayMode {
	case contract.DisplayModeNumeric, contract.DisplayModeMetricSavings, contract.DisplayModeBinary:
		return true
	default: // informative, manual, notApplicable, error
		return false
	}
}
```

`informative` audits (which have no score by definition) and `notApplicable` audits are excluded *by
construction*, not by accident. This is the guard against the flooding failure mode in `index.md` §9(f).

**4. One synthesis path for audits without a template.** After tier 3 fails, `resolveOne` calls
`fromMetric`, which composes a recommendation from facts the audit already carries:

```go
func fromMetric(audit contract.Audit) (contract.Recommendation, bool) {
	if audit.Title == "" || audit.NumericValue == nil {
		return contract.Recommendation{}, false
	}
	steps := metricSteps(*audit.NumericUnit)
	return buildRecommendation(recSpec{
		id: genericStackID + "-" + audit.ID, stackID: genericStackID, audit: audit,
		title:   "Improve " + audit.Title,
		summary: metricSummary(audit),
		steps:   steps, items: audit.Items, source: sourceFallback,
	}), true
}
```

`metricSteps` is a **three-branch** switch on `NumericUnit` (`"millisecond"` → reduce blocking work;
`"unitless"` → stabilise layout; default → reduce the metric). Three short step lists, ~12 lines total.
That is one mechanism serving all sixteen dropped audits — not sixteen templates.

`metricSummary` renders the measured value and the score deficit:
`"Largest Contentful Paint is 7.2 s (score 0.00) on mobile; the target is under 2.5 s."` — it uses
`audit.DisplayValue` when present and falls back to `NumericValue`+`NumericUnit`.

**5. No silent drops, ever.** `resolveTiers` records every audit it evaluated but could not resolve:

```go
if !ok {
	warnings = append(warnings, fmt.Sprintf("rules: no rule for audit %q (score %.2f); add coverage or accept the gap", audit.ID, *audit.Score))
	continue
}
```

This makes the coverage ceiling *measurable*: the KPI asserts `len(score<1.0 actionable audits) ==
len(recs) + len(no-rule warnings)`.

**6. Top-N sorts by effective bytes.** `normalizer.itemLess` changes to compare
`effectiveBytes(a) > effectiveBytes(b)` first, where `effectiveBytes` is `wastedBytes` else
`totalBytes`. Deterministic tie-break stays `URL` then `NodeSelector`. This keeps the normalizer
independent of `rules` (no new import) and makes `total-byte-weight` items survive truncation by size.

**7. `stack-packs.json` is very likely untouched.** The phase lists it in its air-gap only so that, if
`fromMetric` decides to prefer an existing curated entry, it may reuse `generic["largest-contentful-paint"]`
via the existing `packs.Fallback` path. **No key is added.** If, during implementation, the chunk finds
itself wanting a new key, that is the forbidden catalogue expansion: stop and re-scope.

---

## 🎨 3. Visual & Wireframe Rule (CRITICAL HARD RULE)

### [KATEGORI A: Khusus Fitur CLI / Backend / Daemon]

#### 1. ASCII Art Header & Brand Badge

```text
 velomet · phase 05 · ranking & coverage
 rank by savings, not by share  ·  nothing disappears silently
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

```text
$ go test -v -run 'TestImpact|TestNoSilentAuditDrop|TestMetricAudit' ./internal/rules/...
=== RUN   TestImpactMonotonicInBytes
--- PASS: TestImpactMonotonicInBytes (0.00s)
    200000B item => 42.0   |   79000B item => 22.9  (page weight 932382B)
=== RUN   TestImpactUsesPageWeight
--- PASS: TestImpactUsesPageWeight (0.00s)
    same 79000B audit, page 932382B => byteShare 0.085 (was 0.550 audit-local)
=== RUN   TestMetricSavingsInfluenceImpact
--- PASS: TestMetricSavingsInfluenceImpact (0.00s)
    audit with MetricSavings.LCP=2400ms => timeShare 0.800
=== RUN   TestMetricAuditProducesRecommendation
=== RUN   TestMetricAuditProducesRecommendation/lcp_7.2s
=== RUN   TestMetricAuditProducesRecommendation/tbt_671ms
--- PASS: TestMetricAuditProducesRecommendation (0.00s)
    "Improve Largest Contentful Paint"  source=lh_pack_fallback
    "Improve Total Blocking Time"       source=lh_pack_fallback
=== RUN   TestNoSilentAuditDrop
--- PASS: TestNoSilentAuditDrop (0.00s)
    11 actionable audits => 11 recs + 0 no-rule warnings
=== RUN   TestInformativeAuditsExcluded
--- PASS: TestInformativeAuditsExcluded (0.00s)
    informative/notApplicable audits => no rec, no warning
=== RUN   TestTopNItemsSortByEffectiveBytes
--- PASS: TestTopNItemsSortByEffectiveBytes (0.00s)
    12 totalBytes-only items => top 10 kept the 10 largest
PASS
ok  	velomet-core/internal/rules	0.012s

$ velomet analyze https://onelifeadventures.com --format md | sed -n '/## Recommendations/,+14p'
## Recommendations

### 1. Improve Largest Contentful Paint
- Priority: high · Impact: 60 · Source: lh_pack_fallback
Largest Contentful Paint is 7.2 s (score 0.00) on mobile; the target is under 2.5 s.

### 2. Reduce third-party overhead from googletagmanager.com
- Priority: medium · Impact: 42 · Source: lh_pack_fallback
- Sample: `https://www.googletagmanager.com/gtm.js` — 200.0 KB

### 3. Improve Total Blocking Time
- Priority: low · Impact: 28.9 · Source: lh_pack_fallback
Total Blocking Time is 671 ms (score 0.00) on mobile; the target is under 200 ms.

### 4. Remove unused plugin CSS from global stylesheets
- Priority: low · Impact: 22.9 · Source: custom_preset
- Sample: `https://example.com/wp-content/plugins/x/style.css` — 79.0 KB
```

> Ranking is now driven by absolute savings and time-at-stake: the 200 KB GTM recommendation (42)
> outranks the 79 KB CSS one (22.9), and the two previously-silent metric audits are present with their
> measured values. Every figure above is re-derivable from the frozen formula — see `index.md` §3 AFTER.
>
> Note the priority bands are unchanged (`>=80` critical, `>=60` high, `>=35` medium, else low), so only
> LCP reaches `high` here. That is a consequence of the corrected denominators, not a new threshold.

---

## 📋 4. Technical Contracts & Data Schemas

**No public JSON contract change.** `Recommendation` and `AuditItem` are untouched;
`engine-report.v1.schema.json` is untouched. All new data already exists on `contract.Audit`
(`MetricSavings`, `NumericValue`, `NumericUnit`, `DisplayValue`, `ScoreDisplayMode`).

```go
// internal/contract/constants.go
const impactPageWeightFloorBytes = 1 // only used to guard division

// ComputeImpactScore is UNCHANGED in signature and weights.
func ComputeImpactScore(byteShare, timeShare, auditScoreDeficit float64) float64

// internal/rules/engine.go — internal helpers
func pageWeight(audits []contract.Audit) int64
func byteShare(items []contract.AuditItem, weight int64) float64
func timeImpact(audit contract.Audit, items []contract.AuditItem) float64
func fromMetric(audit contract.Audit) (contract.Recommendation, bool)
func metricSteps(unit string) []string
func metricSummary(audit contract.Audit) string
func isOffending(audit contract.Audit) bool // semantics changed

// internal/normalizer/normalizer.go
func effectiveBytes(item contract.AuditItem) int64
```

**Invariants:**
- Weights remain exactly `40 / 40 / 20`; `impactTimeCapMs` remains `3000`.
- `impactScore` is monotonic non-decreasing in an item's absolute bytes, holding page weight fixed.
- `byteShare` denominator is page weight when known; audit-local only when `pageWeight == 0`.
- Every audit with `score < 1.0` and an actionable display mode yields exactly one recommendation
  **or** exactly one `rules: no rule for audit` warning.
- `informative` / `notApplicable` / `error` audits yield neither.
- `Recommendation.ID` remains unique across the report (the existing `seenID` guard still applies).

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `internal/rules/engine_test.go`: `TestImpactMonotonicInBytes`, `TestImpactUsesPageWeight`,
     `TestMetricSavingsInfluenceImpact`, `TestMetricAuditProducesRecommendation` (LCP + TBT subtests),
     `TestNoSilentAuditDrop`, `TestInformativeAuditsExcluded`, `TestUnresolvedAuditWarns`.
   - `internal/normalizer/normalizer_test.go`: `TestTopNItemsSortByEffectiveBytes`.
   - `internal/contract/contract_test.go`: `TestComputeImpactScoreWeightsUnchanged`.
   - Run `go test ./internal/rules/... ./internal/normalizer/... ./internal/contract/...`; confirm RED on
     behaviour (metric audits produce nothing today; 200 KB scores below 79 KB today).
2. **Langkah 2 (GREEN)**:
   - `isOffending` gate → metric path → impact denominator/savings → no-rule warning → top-N sort.
   - Re-run until 100% PASS.
3. **Langkah 3 (REFACTOR)**:
   - Keep `engine.go` under 500 lines (it is the largest file in this suite; if it crosses 450, split
     `impactFor` helpers into the same file, not a new package).
   - Every helper ≤20 lines; `metricSteps` ≤15.

### Assertion matrix

| Test | File | Input | Expected |
|---|---|---|---|
| `TestComputeImpactScoreWeightsUnchanged` | `contract_test.go` | `(0.5, 0.5, 0.5)` | `50.0` exactly (weights still 40/40/20) |
| `TestImpactUsesPageWeight` | `rules/engine_test.go` | 79 000 B wasted, page weight 932 382 B | `byteShare ≈ 0.085`, not `0.55` |
| `TestImpactMonotonicInBytes` | `rules/engine_test.go` | audit A 200 000 B vs audit B 79 000 B, same page weight | `impact(A) > impact(B)` |
| `TestImpactFallsBackToAuditLocal` | `rules/engine_test.go` | no `total-byte-weight` audit | audit-local denominator, no panic |
| `TestMetricSavingsInfluenceImpact` | `rules/engine_test.go` | `MetricSavings.LCP = 2400` | `timeShare == 0.8` |
| `TestMetricSavingsDoesNotDoubleCount` | `rules/engine_test.go` | item `wastedMs = 1000` **and** `MetricSavings.LCP = 2400` | time term uses `2400`, not `3400` |
| `TestMetricValueUsedAsTimeProxy` | `rules/engine_test.go` | `largest-contentful-paint`, `numericValue 7200`, unit `millisecond`, no savings, no items | `timeShare == 1.0` (saturated) |
| `TestUnitlessMetricGetsNoTimeProxy` | `rules/engine_test.go` | `cumulative-layout-shift`, `numericValue 0.5`, unit `unitless` | `timeShare == 0` |
| `TestMetricAuditProducesRecommendation/lcp_7.2s` | `rules/engine_test.go` | `largest-contentful-paint`, score 0, no items, `numericValue 7200` | rec `"Improve Largest Contentful Paint"`, `Source == "lh_pack_fallback"` |
| `TestMetricAuditProducesRecommendation/tbt_671ms` | `rules/engine_test.go` | `total-blocking-time`, score 0, no items | rec `"Improve Total Blocking Time"` (no catalogue entry exists) |
| `TestNoSilentAuditDrop` | `rules/engine_test.go` | fixture with 11 actionable audits | `len(recs) + no-rule warnings == 11` |
| `TestUnresolvedAuditWarns` | `rules/engine_test.go` | actionable audit with no title and no numeric value | one `rules: no rule for audit` warning, no rec |
| `TestInformativeAuditsExcluded` | `rules/engine_test.go` | `informative` + `notApplicable` audits with score < 1 | zero recs, zero warnings |
| `TestTopNItemsSortByEffectiveBytes` | `normalizer_test.go` | 12 `totalBytes`-only items, distinct sizes | the 10 largest survive |
| `TestTopNStableTieBreak` | `normalizer_test.go` | equal effective bytes | order by URL then selector (unchanged) |

---

## 📦 5b. Micro-Chunk Dispatch Units (P9 ceilings — do not exceed)

### 📦 Chunk 1: Coverage gate + metric synthesis
- **Target File(s):** `internal/rules/engine.go` [AMEND] & `internal/rules/engine_test.go` [AMEND]
- **Domain:** `internal/rules`
- **Scope Boundary:** 1 source file + 1 test file. `isOffending`, `resolveOne`, `fromMetric`, `metricSteps`, `metricSummary`, the no-rule warning.

### 📦 Chunk 2: Impact denominator + metric savings
- **Target File(s):** `internal/rules/engine.go` [AMEND] & `internal/rules/engine_test.go` [AMEND]
- **Domain:** `internal/rules`
- **Scope Boundary:** 1 source file + 1 test file. `impactFor`, `byteShare`, `timeImpact`, `pageWeight`. **Serial after Chunk 1** (same file).

### 📦 Chunk 3: Formula documentation + invariant test
- **Target File(s):** `internal/contract/constants.go` [AMEND] & `internal/contract/contract_test.go` [AMEND]
- **Domain:** `internal/contract`
- **Scope Boundary:** 1 source file + 1 test file. Doc comment + `impactPageWeightFloorBytes`; weights untouched.

### 📦 Chunk 4: Top-N effective-bytes ordering
- **Target File(s):** `internal/normalizer/normalizer.go` [AMEND] & `internal/normalizer/normalizer_test.go` [AMEND]
- **Domain:** `internal/normalizer`
- **Scope Boundary:** 1 source file + 1 test file. `itemLess` + `effectiveBytes`. No import of `internal/rules`.

> `internal/packs/stack-packs.json` is in this phase's air-gap **only as an option**. No chunk above
> edits it. If implementation wants a new key, that is the forbidden catalogue expansion — stop.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [ ] Tests written first and proven RED for all 15 assertions.
- [ ] LCP and TBT each produce a recommendation on the reference fixture.
- [ ] A 200 KB item outranks a 79 KB item under the same page weight.
- [ ] `ComputeImpactScore` weights are still exactly `40 / 40 / 20` (test proves it).
- [ ] Every actionable audit yields a rec or a `rules: no rule for audit` warning — no silent drop.
- [ ] A `millisecond` metric audit with no savings data uses its `numericValue` as the time proxy; a `unitless` audit never does.
- [ ] `informative` / `notApplicable` audits yield neither rec nor warning.
- [ ] `total-byte-weight` top-N keeps the largest 10 items.
- [ ] `internal/contract/report.go` is **unchanged** (`git diff` shows nothing).
- [ ] `engine-report.v1.schema.json` is byte-identical.
- [ ] No new audit entry authored in `stack-packs.json`.
- [ ] Files touched strictly within `rules/engine.go`, `constants.go`, `normalizer.go` (+ tests).
- [ ] `gofmt -l .` empty; `go vet ./...` clean; `golangci-lint run` 0 errors.
- [ ] `go test ./...` 100% PASS.
- [ ] Atomic commit: `git commit -m "fix(rules): rank by absolute savings and close coverage gaps [phase-05]" -m "Phase: phase-05"`.
- [ ] `index.md` status updated to `✅ Done` with date and commit hash.
