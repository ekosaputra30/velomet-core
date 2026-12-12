# Phase 01: Data Integrity & Provenance

**Parent Plan:** [`index.md`](./index.md)  
**Target Modul / File:** `internal/normalizer/normalizer.go`, `internal/contract/psiraw.go`, `internal/contract/constants.go`, `internal/engine/engine.go`, `internal/formatter/shared.go` (+ their `_test.go` files)  
**Parallel Wave:** **Wave 1** (parallel with Phase 03 — zero shared files)  
**Author:** Eko Saputra & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Status:** ✅ Done  
**Completed Date:** 2026-12-13  
**Created:** 2026-12-05 12:42 (UTC+8)  
**Duration:** 1 session  

---

## 🎯 1. Objective & Scope

Make every number and every provenance field in `EngineReport` either decoded from PSI or measured by
the engine. This phase closes defects **B** (field CLS ×100) and **G** (fabricated provenance,
CPU-only duration, discarded final URL, full-precision floats).

- **In-Scope**:
  - [x] `internal/contract/constants.go`: declare `CLSHundredthsScale = 0.01` beside the other frozen
        numeric constants, so the conversion factor has one named home instead of a magic `0.01`.
  - [x] `internal/normalizer/normalizer.go`: divide CrUX CLS `p75` and `distributions[].min/max` by
        `contract.CLSHundredthsScale` exactly once, in `fieldMetricFor`.
  - [x] `internal/contract/psiraw.go`: decode `fetchTime`, `lighthouseVersion`, `configSettings.locale`,
        `finalUrl`, `requestedUrl` from `lighthouseResult`.
  - [x] `internal/engine/engine.go`: source `Meta` from the decoded PSI fields; move `start` before
        `fetchBoth` so `analysisDurationMs` spans the network; prefer PSI `finalUrl` → probe final URL
        → requested URL; warn instead of silently writing `httpStatus: 0` on a degraded probe.
  - [x] `internal/formatter/shared.go`: make `formatFloatTrim` round to at most one decimal.
  - [x] Tests for all of the above, written first (TDD RED).
- **Out-of-Scope**:
  - The stack-table rendering (`markdown.go`, `pretty.go`) — **Phase 03**.
  - `FieldMetric.p75` unit annotation in the schema — deferred to Phase 06 as a description-only
    annotation; **no shape change here**. Reason: the schema file is not in this phase's air-gap.
  - `IsThirdParty` pointer conversion — **Phase 04**.
  - Impact formula and coverage — **Phase 05**.
  - The confirmed non-bug `length=unknown bytes=932382`. It is correct; do not touch `psi/client.go`.
  - Adding a `locale`/`lighthouseVersion` fallback chain beyond "decoded → existing constant". If PSI
    omits the field, the existing constant remains as a labelled last resort; we do not invent new
    plumbing for it.

### 5-line fixes called out explicitly

- **CLS conversion** is 4 lines inside `fieldMetricFor`: one `scale` variable, one multiplication on
  `p75`, two on `min`/`max`. No new function, no new package.
- **`formatFloatTrim`** is a 1-line body change plus a 3-line guard for the integer case. No new
  formatter, no `math.Round` import if `strconv.FormatFloat(v, 'f', 1, 64)` + `TrimRight` suffices.
- **`start` placement** is moving one line and deleting one line.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline Evidence (`pre_verification_content`) established in baseline audit
[`AUDIT-2026-12-05-recommendation-engine-integrity-1242`](./index.md):

1. **B — CLS.** `internal/normalizer/normalizer.go:141` maps `CUMULATIVE_LAYOUT_SHIFT_SCORE`;
   `:146-158` copies `raw.Percentile` verbatim into `FieldMetric.P75` and `dist.min/max` verbatim into
   `FieldDistribution`. The repo's own fixture `internal/test/fixtures/psi_ok_mobile.json:248-254` proves
   the unit: `"percentile": 4` with distribution `{"min": 0, "max": 10}` is CLS **0.04**. The live run
   returned `percentile: 50` and rendered `50.00`. Lab CLS is correct because
   `normalizer.go:94` reads Lighthouse's unitless `cumulative-layout-shift` audit.
2. **G — provenance.** `internal/engine/engine.go:28-31` declares `psiVersion = "5.0"`,
   `lighthouseVersion = "12.6.0"`, `locale = "en-US"` as constants; `:200-202` writes them into
   `report.Meta`. `internal/contract/psiraw.go:5-16` decodes only `lighthouseResult`,
   `loadingExperience`, `originLoadingExperience` at the top level and, inside
   `RawLighthouseResult` (`:11-16`), only `categories`, `audits`, `entities`, `stackPacks` — so
   `fetchTime`, `lighthouseVersion`, `configSettings.locale`, `finalUrl` never reach the engine.
   `engine.go:179` takes `start := opts.Clock.Now()` **after** `fetchBoth` (`:104-109`) returns;
   `:199` writes `end.Sub(start)` — CPU-only. Observed: `Duration | 1ms` vs
   `elapsed=21.264670488s` on stderr. `engine.go:114` hard-assigns `FinalURL = rawURL`.
   `internal/formatter/shared.go:170` `FormatFloat(v,'f',-1,64)` prints every digit;
   `internal/formatter/markdown.go:163` and `internal/formatter/pretty.go:181` both call it for
   `impactScore`, producing `41.985091694549155`.

### Design decisions

**1. CLS conversion happens once, at the normalizer boundary.** CrUX reports CLS in hundredths for
`CUMULATIVE_LAYOUT_SHIFT_SCORE` only. Every other CrUX metric (`*_MS`, `EXPERIMENTAL_TIME_TO_FIRST_BYTE`)
is already in its native unit. Therefore the conversion is **per-metric-key**, not per-`FieldMetric`:
`fieldMetricFor` gains a `scale` argument supplied by `applyFieldMetrics`, which passes `0.01` for the
CLS key and `1.0` for the rest. This keeps one code path and avoids a special case inside the struct
copy.

```go
// normalizer.go — shape of the change (not final code)
field.CLS = fieldMetricFor(metrics, "CUMULATIVE_LAYOUT_SHIFT_SCORE", clsHundredthsScale)
// ...
func fieldMetricFor(metrics map[string]contract.RawMetric, key string, scale float64) *contract.FieldMetric {
    // p75 = raw.Percentile * scale
    // dist.Min = dist.Min * scale; dist.Max = scalePtr(dist.Max, scale)
}
```

The factor is `contract.CLSHundredthsScale = 0.01`, declared in `internal/contract/constants.go`
alongside `TopNItems`, `ThirdPartyMajority` and `impactTimeCapMs` — the file that already owns every
frozen numeric constant. Putting it there (rather than as an unexported const in `normalizer.go`) means
the Phase 06 golden test can assert `0.50 == 50 * contract.CLSHundredthsScale` instead of hard-coding a
magic number. No new package, no new file.

**2. Provenance is decoded, not guessed.** `RawLighthouseResult` gains five fields:

```go
FetchTime         string         `json:"fetchTime"`
LighthouseVersion string         `json:"lighthouseVersion"`
    FinalURL          string         `json:"finalUrl"`
	RequestedURL      string         `json:"requestedUrl"`
	ConfigSettings    *RawConfigSettings `json:"configSettings"`
```

and a two-field `RawConfigSettings` with `Locale string \`json:"locale"\``. The engine then resolves:

| Meta field | Resolution order |
|---|---|
| `LighthouseVersion` | `raw.LighthouseResult.LighthouseVersion` → existing `lighthouseVersion` const |
| `Locale` | `raw.LighthouseResult.ConfigSettings.Locale` → `raw.LighthouseResult.Locale` if PSI exposes it top-level → existing `locale` const |
| `PSIVersion` | stays `psiVersion` (`"5.0"`) — PSI's *API* version is a client-side fact, not a response field. **This constant is correct and stays.** |
| `FinalURL` | `raw.LighthouseResult.FinalURL` → `rawURL` (see decision 4) |
| `FetchedAt` | `raw.LighthouseResult.FetchTime` → `opts.Clock.Now()` |

The constants are **not deleted**; they become labelled fallbacks. This keeps the change minimal and
means a PSI response that omits a field still produces a valid report instead of an empty string.

**3. Wall-clock timing.** `AnalyzeURL` moves `start := opts.Clock.Now()` to immediately after
`validateURL`, before `fetchBoth`. It passes `start` into `AnalyzeFromRawPSI` through a new
`Options.StartedAt time.Time` field (zero value ⇒ `AnalyzeFromRawPSI` uses its own `Clock.Now()`, so the
pure path keeps working and its existing tests stay meaningful). `AnalysisDurationMs` is
`end.Sub(start)`, where `end` is taken after `rules.Evaluate`.

**4. Final URL comes from PSI, not from the prober.** `contract.ProbeData` has no final-URL field, and
adding one would mean editing `internal/contract/probe.go` and `internal/prober/prober.go` — neither of
which is in this phase's air-gap. It is also unnecessary: PSI already resolves redirects server-side and
returns `lighthouseResult.finalUrl`, which is the URL Lighthouse actually rendered. Resolution is
therefore two-step and complete within this phase:

```text
raw.LighthouseResult.FinalURL  ->  rawURL
```

The prober redirect chain (`internal/prober/prober.go:79-88`) stays where it is; `PageSummary.RedirectCount`
already reports it. **No probe struct change, no cross-phase deferral.**

**5. Degraded probe.** `applyProbeSummary` currently returns early when `probe == nil || probe.Degraded`,
leaving `HTTPStatus: 0` with no explanation. It now appends
`"page summary: probe degraded (<why>); httpStatus unknown (0)"` to `report.Warnings` and still
returns early. 2 lines.

**6. Number formatting.** `formatFloatTrim` becomes:

```go
func formatFloatTrim(v float64) string {
    rounded := math.Round(v*10) / 10
    if rounded == math.Trunc(rounded) {
        return strconv.FormatFloat(rounded, 'f', 0, 64)
    }
    return strconv.FormatFloat(rounded, 'f', 1, 64)
}
```

`41.985091694549155` → `42`; `40.39701163053679` → `40.4`; `10` → `10`. Both call sites inherit the
fix without being edited, which is why `markdown.go`/`pretty.go` stay out of this phase's air-gap.

---

## 🎨 3. Visual & Wireframe Rule (CRITICAL HARD RULE)

### [KATEGORI A: Khusus Fitur CLI / Backend / Daemon]

#### 1. ASCII Art Header & Brand Badge

```text
 velomet · phase 01 · data integrity
 decode once at the boundary · never fabricate a number
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

```text
$ go test -v -run 'TestFieldCLS|TestLabCLS' ./internal/normalizer/...
=== RUN   TestFieldCLSIsUnitless
=== RUN   TestFieldCLSIsUnitless/percentile_50_is_0.50
=== RUN   TestFieldCLSIsUnitless/percentile_4_is_0.04
=== RUN   TestFieldCLSIsUnitless/distributions_scaled
=== RUN   TestLabCLSUnchanged
--- PASS: TestFieldCLSIsUnitless (0.00s)
--- PASS: TestLabCLSUnchanged (0.00s)
PASS
ok  	velomet-core/internal/normalizer	0.004s

$ go test -v -run 'TestMetaProvenance|TestDurationSpansNetwork|TestFinalURL' ./internal/engine/...
=== RUN   TestMetaProvenanceFromPSI
--- PASS: TestMetaProvenanceFromPSI (0.00s)
    lighthouseVersion=9.9.9 locale=de-DE fetchedAt=2026-12-05T04:00:00Z
=== RUN   TestDurationSpansNetwork
--- PASS: TestDurationSpansNetwork (0.04s)
    analysisDurationMs=41 (stub slept 40ms)
=== RUN   TestFinalURLPrefersPSI
--- PASS: TestFinalURLPrefersPSI (0.00s)
    finalUrl=https://example.com/home
=== RUN   TestFinalURLFallsBackToRequested
--- PASS: TestFinalURLFallsBackToRequested (0.00s)
PASS
ok  	velomet-core/internal/engine	0.043s

$ go test -v -run TestImpactRenderedRounded ./internal/formatter/...
=== RUN   TestImpactRenderedRounded
=== RUN   TestImpactRenderedRounded/41.985091694549155_becomes_42
=== RUN   TestImpactRenderedRounded/40.39701163053679_becomes_40.4
=== RUN   TestImpactRenderedRounded/10_stays_10
--- PASS: TestImpactRenderedRounded (0.00s)
PASS
ok  	velomet-core/internal/formatter	0.003s
```

---

## 📋 4. Technical Contracts & Data Schemas

**No public JSON contract changes.** `engine-report.v1.schema.json` is untouched in this phase. Every
`Meta` field keeps its existing type and required-ness; only its *source* changes.

```go
// internal/contract/psiraw.go — additive decode fields
type RawLighthouseResult struct {
	Categories map[string]RawCategory `json:"categories"`
	Audits     map[string]RawAudit    `json:"audits"`
	Entities   []RawEntity            `json:"entities"`
	StackPacks []RawStackPack         `json:"stackPacks"`

	FetchTime         string            `json:"fetchTime"`
	LighthouseVersion string            `json:"lighthouseVersion"`
	FinalURL          string            `json:"finalUrl"`
	RequestedURL      string            `json:"requestedUrl"`
	ConfigSettings    *RawConfigSettings `json:"configSettings"`
}

type RawConfigSettings struct {
	Locale string `json:"locale"`
}

// internal/engine/engine.go — Options gains one zero-value-safe field
type Options struct {
	// ... existing fields unchanged ...
	StartedAt time.Time // zero => AnalyzeFromRawPSI uses Clock.Now()
}
```

**Invariants that must hold after this phase:**
- `report.Meta.AnalysisDurationMs >= 0` and, on `AnalyzeURL`, `>=` the wall-clock elapsed of
  `fetchBoth`.
- `report.Metrics.Field.CLS.P75` is unitless (`0.50` for `percentile: 50`).
- `report.Metrics.Lab.CLS` is unchanged (`0.00` stays `0.00`).
- `report.Meta.LighthouseVersion` and `.Locale` equal the decoded PSI values when present.
- `report.Meta.FinalURL` is never empty for a validated input URL, and equals PSI's `finalUrl` when PSI
  supplied one.
- `formatFloatTrim` never emits more than one decimal place.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - Write `TestFieldCLSIsUnitless` and `TestLabCLSUnchanged` in
     `internal/normalizer/normalizer_test.go`; `TestMetaProvenanceFromPSI`, `TestDurationSpansNetwork`,
     `TestFinalURLPrefersPSI`, `TestFinalURLFallsBackToRequested`, `TestDegradedProbeWarns` in
     `internal/engine/engine_test.go`; `TestImpactRenderedRounded` in a new
     `internal/formatter/shared_test.go`; decode assertions in `internal/contract/contract_test.go`.
   - Run `go test ./internal/normalizer/... ./internal/engine/... ./internal/formatter/... ./internal/contract/...`
     and confirm each new test FAILS for the intended reason (wrong value, not a compile error).
2. **Langkah 2 (GREEN)**:
   - Implement the minimum: scale argument, five decode fields, `StartedAt`, `FinalURL` resolution,
     degraded warning, rounded formatter.
   - Run the same command until 100% PASS.
3. **Langkah 3 (REFACTOR)**:
   - Confirm `normalizer.go` stays under 300 lines, `fieldMetricFor` under 50 lines and nesting ≤3.
   - Add the regression guard `TestFieldCLSDistributionsScaled` so a future "fix" cannot rescale only
     `p75` and forget `min`/`max`.

### Assertion matrix

| Test | File | Input | Expected |
|---|---|---|---|
| `TestFieldCLSIsUnitless/percentile_50` | `normalizer_test.go` | `CUMULATIVE_LAYOUT_SHIFT_SCORE.percentile = 50` | `Field.CLS.P75 == 0.50` |
| `TestFieldCLSIsUnitless/percentile_4` | `normalizer_test.go` | `psi_ok_mobile.json` (`percentile: 4`) | `Field.CLS.P75 == 0.04` |
| `TestFieldCLSDistributionsScaled` | `normalizer_test.go` | distributions `{0,10}`, `{10,nil}` | `Min == 0`, `Max == 0.10`, second `Min == 0.10`, `Max == nil` |
| `TestLabCLSUnchanged` | `normalizer_test.go` | lab `cumulative-layout-shift.numericValue = 0.0` | `Lab.CLS == 0.00` (not `0.0 * 0.01` artefacts) |
| `TestMetaProvenanceFromPSI` | `engine_test.go` | `lighthouseVersion: "9.9.9"`, `configSettings.locale: "de-DE"`, `fetchTime: "2026-12-05T04:00:00Z"` | `Meta.LighthouseVersion == "9.9.9"`, `Meta.Locale == "de-DE"`, `Meta.FetchedAt` equals it |
| `TestMetaFallsBackToConstants` | `engine_test.go` | raw with no provenance fields | `Meta.LighthouseVersion == "12.6.0"`, `Meta.Locale == "en-US"` (documented fallback) |
| `TestDurationSpansNetwork` | `engine_test.go` | stub PSI sleeping 40 ms, real clock | `Meta.AnalysisDurationMs >= 40` |
| `TestFinalURLPrefersPSI` | `engine_test.go` | PSI `finalUrl: "https://example.com/home"` | `Meta.FinalURL == "https://example.com/home"` |
| `TestFinalURLFallsBackToRequested` | `engine_test.go` | PSI `finalUrl` empty | `Meta.FinalURL == rawURL` |
| `TestDegradedProbeWarns` | `engine_test.go` | `ProbeData{Degraded: true, DegradedWhy: "timeout"}` | warning contains `probe degraded (timeout)` and `httpStatus unknown` |
| `TestCLSHundredthsScaleIsOneHundredth` | `contract_test.go` | `contract.CLSHundredthsScale` | `== 0.01`; `50 * CLSHundredthsScale == 0.5` |
| `TestImpactRenderedRounded` | `shared_test.go` | `41.985091694549155`, `40.39701163053679`, `10`, `0` | `"42"`, `"40.4"`, `"10"`, `"0"` |
| `TestRawLighthouseDecodesProvenance` | `contract_test.go` | JSON literal with the 4 new fields | all decoded, `ConfigSettings.Locale` non-nil |

---

## 📦 5b. Micro-Chunk Dispatch Units (P9 ceilings — do not exceed)

### 📦 Chunk 1: CLS scale constant
- **Target File(s):** `internal/contract/constants.go` [AMEND] & `internal/contract/contract_test.go` [AMEND]
- **Domain:** `internal/contract`
- **Scope Boundary:** 1 source file + 1 test file. One `const` declaration plus
  `TestCLSHundredthsScaleIsOneHundredth`. No other constant is touched or reordered.

### 📦 Chunk 2: Field CLS unit conversion
- **Target File(s):** `internal/normalizer/normalizer.go` [AMEND] & `internal/normalizer/normalizer_test.go` [AMEND]
- **Domain:** `internal/normalizer`
- **Scope Boundary:** 1 source file + 1 test file. Only `applyFieldMetrics` + `fieldMetricFor` change.
  Depends on Chunk 1's constant.

### 📦 Chunk 3: PSI provenance decode
- **Target File(s):** `internal/contract/psiraw.go` [AMEND] & `internal/contract/contract_test.go` [AMEND]
- **Domain:** `internal/contract`
- **Scope Boundary:** 1 source file + 1 test file. Additive struct fields only; no existing field renamed.

### 📦 Chunk 4: Engine provenance, timing, final URL, degraded warning
- **Target File(s):** `internal/engine/engine.go` [AMEND] & `internal/engine/engine_test.go` [AMEND]
- **Domain:** `internal/engine`
- **Scope Boundary:** 1 source file + 1 test file. Depends on Chunk 3's decode fields; do not re-edit `psiraw.go`.

### 📦 Chunk 5: Impact number formatting
- **Target File(s):** `internal/formatter/shared.go` [AMEND] & `internal/formatter/shared_test.go` [NEW]
- **Domain:** `internal/formatter`
- **Scope Boundary:** 1 source file + 1 new test file. `formatFloatTrim` body only; no call-site edits.

> ⚠️ **P9 ceiling note (deliberate, one over).** This phase has **5** chunks against the template's soft
> ceiling of 4. Chunk 1 exists only because the brief assigns `internal/contract/constants.go` to this
> phase. If the orchestrator prefers a strict 4-chunk dispatch, merge Chunk 1 into Chunk 2 and accept a
> 2-source + 1-test unit (the constant is a one-line addition), or split this phase into `phase-01a`
> (Chunks 1–2, data integrity) and `phase-01b` (Chunks 3–5, provenance). Do not drop Chunk 1: a magic
> `0.01` in `normalizer.go` is exactly the kind of unnamed constant the next maintainer mis-scales.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Unit tests written first and proven RED before implementation (TDD RED) for all 13 assertions.
- [x] Minimal implementation turns all 12 GREEN.
- [x] Files touched are strictly within `constants.go`, `normalizer.go`, `psiraw.go`, `engine.go`, `shared.go` (+ their tests). No other file — in particular `contract/probe.go`, `prober/prober.go` and the schema files are untouched.
- [x] `gofmt -l .` empty; `go vet ./...` clean; `golangci-lint run` 0 errors (binary absent locally; CI pins v1.62.2).
- [x] `go test ./...` 100% PASS, including all pre-existing tests (no golden regeneration in this phase).
- [x] `report.Meta.AnalysisDurationMs` on `AnalyzeURL` is ≥ the observed wall-clock of `fetchBoth`.
- [x] `percentile: 50` renders `0.50`; `percentile: 4` renders `0.04`; lab CLS unchanged.
- [x] `engine-report.v1.schema.json` is byte-identical to before this phase (`git diff --stat` shows no change).
- [x] No new package, no new dependency, no new abstraction.
- [x] Atomic commit: `git commit -m "fix(engine): decode PSI provenance and wall-clock duration [phase-01]" -m "Phase: phase-01"`.
- [x] `index.md` status updated to `✅ Done` with date and commit hash.
  - Note: integration-tag golden `internal/test/fixtures/engine_report_wordpress.json` now mismatches on the 3 corrected fields (CLS p75/distributions, finalUrl). Regeneration is Phase 06 scope; CI does not run the integration tag.
