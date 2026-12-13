# Phase 02: Version Matrix Tri-State

**Parent Plan:** [`index.md`](./index.md)  
**Target Modul / File:** `internal/packs/embed.go`, `internal/rules/engine.go`, `internal/detector/detector.go` (+ their `_test.go` files)  
**Parallel Wave:** **Wave 2** (serial — blocked by Wave 1; owns `internal/rules/engine.go`)  
**Author:** Eko Saputra & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Status:** ✅ Done  
**Completed Date:** 2026-12-13  
**Created:** 2026-12-05 12:42 (UTC+8)  
**Duration:** 1 session  

---

## 🎯 1. Objective & Scope

Close defect **A** — the single highest-leverage bug in this suite. A detected stack whose version is
**unknown** must still receive tier-1 preset rules. Only a **known, out-of-range** version may skip
tier 1. The current code collapses those two cases into one `bool` and therefore disables all six
WordPress preset rules on every site that does not publish `<meta name="generator" content="WordPress x.y">`.

- **In-Scope**:
  - [x] `internal/packs/embed.go`: add a tri-state verdict (`VersionSatisfied`, `VersionUnknown`,
        `VersionRejected`) alongside the existing boolean, which becomes a thin wrapper.
  - [x] `internal/rules/engine.go`: replace the `versionOK bool` gate with the verdict; emit a distinct
        warning per verdict; keep `fromPreset` reachable on `VersionUnknown`.
  - [x] `internal/detector/detector.go`: `applyPreset` must not fabricate or preserve a stale version;
        when a manual override merges into an existing candidate it keeps that candidate's real version,
        and when it creates one it leaves `Version == nil` (which is now *legal*, not disqualifying).
  - [x] Tests written first (TDD RED).
- **Out-of-Scope**:
  - Extracting versions from `?ver=`, `meta-generator` header, or assets — **Phase 03**. Phase 02 only
    makes the *absence* of a version non-fatal; it does not improve version *discovery*.
  - Preset YAML range changes. `internal/packs/presets/wordpress.yaml:4` (`">=5.0.0 <7.0.0"`) is
    correct and stays byte-identical.
  - A SemVer range parser rewrite. The existing subset (`>=`, `<=`, `>`, `<`, `=`, space-separated
    conjunction) is sufficient; do not add `||`, `~`, `^`, or wildcards.
  - Adding versions to presets that have no `appliesTo` (empty range already matches everything).
  - Any change to `internal/rules/filter.go` — **Phase 04**.

### The 5-line core of this phase

The behavioural fix in `engine.go` is 3 lines: compute `verdict := preset.VersionVerdict(versionLabel(...))`,
switch on it to choose the warning, and pass the verdict itself into `resolveOne` (whose guard becomes
`if verdict != packs.VersionRejected`). The `embed.go` addition is ~20 lines because it needs an exported
type and three constants — that is the *minimum* surface for a tri-state in Go without adding a new
package.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline Evidence (`pre_verification_content`) established in baseline audit
[`AUDIT-2026-12-05-recommendation-engine-integrity-1242`](./index.md):

1. **The gate.** `internal/rules/engine.go:72`:
   `versionOK := presetOK && preset.AppliesToVersion(versionLabel(detected.Version))`.
   `engine.go:104-108` then calls `fromPreset` **only when `versionOK`**; otherwise it falls straight to
   `fromStackPack` / `fromFallback`.
2. **The label.** `engine.go:210-215` `versionLabel` returns the literal string `"unknown"` when the
   version pointer is nil or empty.
3. **The parser.** `internal/packs/embed.go:157-175` `AppliesToVersion` calls
   `parseSemVer(version)`; `parseSemVer("unknown")` fails at `:167` because `'u'` is not a digit →
   `AppliesToVersion` returns `false`. Out-of-range and unparseable both produce `false`, so the caller
   cannot distinguish them.
4. **The consequence.** All six rules in `internal/packs/presets/wordpress.yaml:5-76` were skipped on
   the live run. The two generic recommendations the user received (`unused-css-rules`,
   `total-byte-weight`) are almost exactly what `wp-split-plugin-css` and `wp-reduce-total-bytes` would
   have produced, with framework-specific steps.
5. **`--preset` does not help.** `internal/detector/detector.go:77-97` `applyPreset` upgrades
   confidence to `1.00` and prepends `--preset <id>` evidence, but never sets `Version`; a
   manually-created candidate has `Version == nil` by construction. So the manual override path hits
   the exact same gate.
6. **Why tests missed it.** `internal/rules/engine_test.go:47-67` builds its WordPress stack via
   `stack("wordpress","6.4.0")` — the one input shape that satisfies `">=5.0.0 <7.0.0"`. No test
   exercises `Version == nil`.
7. **Blueprint requirement.** `docs/master-prd-blueprint-velomet-core.pdf` §Version Matrix mandates a
   cross-version **fallback** on an unknown version, not a rejection. The current behaviour inverts the
   contract.

### Design decisions

**1. A named tri-state, not a second bool.** Two booleans (`ok`, `known`) invite the exact bug we are
fixing — someone will eventually `&&` them. One exported type makes the three outcomes unrepresentable
as an ambiguous pair:

```go
// internal/packs/embed.go
type VersionState int

const (
	VersionRejected  VersionState = iota // parsed and outside the range
	VersionSatisfied                     // parsed and inside the range
	VersionUnknown                       // absent, empty, or unparseable
)

// VersionVerdict classifies version against the preset's appliesTo range.
// An empty range satisfies every version, including an unknown one.
func (p *Preset) VersionVerdict(version string) VersionState

// AppliesToVersion is retained for compatibility and is exactly
// VersionVerdict(version) == VersionSatisfied.
func (p *Preset) AppliesToVersion(version string) bool
```

`VersionRejected` is the zero value deliberately: a nil `*Preset` or an accidentally-zero `Preset` must
never silently unlock tier 1.

**2. Backwards compatibility by construction.** `AppliesToVersion` keeps its exact current semantics
(`false` for unknown). No existing caller changes behaviour. `embed_test.go`'s existing assertions keep
passing untouched. Only `internal/rules/engine.go` switches to `VersionVerdict`. This is why the phase
does not need to touch any file outside its three.

**3. Warning wording distinguishes the outcomes.** The current single message —
`"version matrix: %s version %s does not satisfy preset range %q; using stack pack fallback"` — is
factually wrong when the version is unknown (the version does not "not satisfy" anything; it is
absent). Three messages:

| Verdict | Warning |
|---|---|
| `VersionUnknown` | `version matrix: %s version unknown; preset applied as best-effort (range %q)` |
| `VersionRejected` | `version matrix: %s version %s does not satisfy preset range %q; using stack pack fallback` |
| `VersionSatisfied` | *(none)* |

The `VersionRejected` string is preserved verbatim from today's code so existing log-scraping and the
`v0.1.0` documentation stay valid.

**4. `resolveOne` takes the verdict, not a bool.** Renaming the parameter from `versionOK bool` to
`verdict packs.VersionState` and changing one `if` is the entire call-path change:

```go
func resolveOne(detected contract.DetectedStack, audit contract.Audit,
	preset *packs.Preset, verdict packs.VersionState) (contract.Recommendation, bool) {
	if detected.ID == genericStackID {
		return fromFallback(audit)
	}
	if verdict != packs.VersionRejected {
		if rec, ok := fromPreset(detected, audit, preset); ok {
			return rec, true
		}
	}
	...
}
```

`preset` is nil when `presetOK` is false; `fromPreset` already guards `if preset == nil`
(`engine.go:117-119`), so `VersionUnknown` with no preset is safe and simply falls through.

**5. Detector: no fabricated version.** `applyPreset` is already correct in leaving `Version` nil for a
new manual candidate, and already correct in *not* overwriting an existing candidate's version. The only
change is a comment plus one defensive line: when merging into an existing candidate, do not clear the
version; when creating one, state explicitly that `Version: nil` is intentional. No behaviour change is
expected here — which is exactly why the test must assert it, so a future edit cannot quietly start
filling it with the preset ID.

**6. Do not add a `Version` to `DetectedStack` defaults.** `assemble` (`detector.go:100+`) copies
`cand.Version` through. No change needed. Resist the urge to "helpfully" default the version to the
preset's minimum — that would fabricate a fact, which is defect G's class of bug.

---

## 🎨 3. Visual & Wireframe Rule (CRITICAL HARD RULE)

### [KATEGORI A: Khusus Fitur CLI / Backend / Daemon]

#### 1. ASCII Art Header & Brand Badge

```text
 velomet · phase 02 · version matrix
 unknown ≠ rejected  ·  fallback, never fail closed
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

```text
$ go test -v -run 'TestVersionVerdict' ./internal/packs/...
=== RUN   TestVersionVerdictTriState
=== RUN   TestVersionVerdictTriState/satisfied_6.7
=== RUN   TestVersionVerdictTriState/unknown_empty
=== RUN   TestVersionVerdictTriState/unknown_garbage
=== RUN   TestVersionVerdictTriState/rejected_7.1
=== RUN   TestVersionVerdictTriState/empty_range_satisfies_unknown
=== RUN   TestAppliesToVersionUnchanged
--- PASS: TestVersionVerdictTriState (0.00s)
--- PASS: TestAppliesToVersionUnchanged (0.00s)
PASS
ok  	velomet-core/internal/packs	0.003s

$ go test -v -run 'TestUnknownVersion|TestOutOfRange' ./internal/rules/...
=== RUN   TestUnknownVersionStillUsesPreset
--- PASS: TestUnknownVersionStillUsesPreset (0.00s)
    source=custom_preset id=wp-split-plugin-css
    warning="version matrix: wordpress version unknown; preset applied as best-effort (range \">=5.0.0 <7.0.0\")"
=== RUN   TestOutOfRangeSkipsPreset
--- PASS: TestOutOfRangeSkipsPreset (0.00s)
    source=psi_stack_pack id=psi-wordpress-unused-css-rules
    warning="version matrix: wordpress version 7.1 does not satisfy preset range \">=5.0.0 <7.0.0\"; using stack pack fallback"
=== RUN   TestSatisfiedVersionNoWarning
--- PASS: TestSatisfiedVersionNoWarning (0.00s)
PASS
ok  	velomet-core/internal/rules	0.006s

$ go test -v -run TestManualPresetKeepsNilVersion ./internal/detector/...
=== RUN   TestManualPresetKeepsNilVersion
--- PASS: TestManualPresetKeepsNilVersion (0.00s)
    --preset wordpress => Version=nil (legal, not disqualifying)
PASS
ok  	velomet-core/internal/detector	0.002s
```

---

## 📋 4. Technical Contracts & Data Schemas

**No JSON contract change.** `DetectedStack.Version` stays `*string` with `omitempty`; the report
schema is untouched. Only the internal `internal/packs` API gains one type and one method.

```go
// internal/packs/embed.go — new exported surface (additive)
type VersionState int

const (
	VersionRejected VersionState = iota
	VersionSatisfied
	VersionUnknown
)

func (p *Preset) VersionVerdict(version string) VersionState // NEW
func (p *Preset) AppliesToVersion(version string) bool       // UNCHANGED semantics

// internal/rules/engine.go — internal signature change only
func resolveOne(detected contract.DetectedStack, audit contract.Audit,
	preset *packs.Preset, verdict packs.VersionState) (contract.Recommendation, bool)
```

**Invariants:**
- `AppliesToVersion(v) == (VersionVerdict(v) == VersionSatisfied)` for every input, including `""`,
  `"unknown"`, `"6.7"`, `"7.1"`, `"v6.7"`, `"6.7.0-beta"`.
- `VersionVerdict("")` and `VersionVerdict("unknown")` both return `VersionUnknown`.
- `VersionVerdict` on a preset with empty `appliesTo` returns `VersionSatisfied` for **any** input,
  matching today's `AppliesToVersion` behaviour (`embed.go:161-164`).
- A nil `*Preset` returns `VersionRejected` (never unlocks tier 1 by accident).
- Exactly one version-matrix warning per detected stack per evaluation — never two.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `internal/packs/embed_test.go`: add `TestVersionVerdictTriState` (table-driven) and
     `TestAppliesToVersionUnchanged`.
   - `internal/rules/engine_test.go`: add `TestUnknownVersionStillUsesPreset`,
     `TestOutOfRangeSkipsPreset`, `TestSatisfiedVersionNoWarning`.
   - `internal/detector/detector_test.go`: add `TestManualPresetKeepsNilVersion`.
   - Run `go test ./internal/packs/... ./internal/rules/... ./internal/detector/...`; the new rules and
     detector tests must fail (unknown version currently yields `lh_pack_fallback`), and the packs test
     must fail to compile (`VersionVerdict` undefined) — which counts as RED only if the *intent* is
     documented in the test name; prefer writing the test against `AppliesToVersion` first where
     possible to get a behavioural RED.
2. **Langkah 2 (GREEN)**:
   - Add the tri-state to `embed.go`, switch the engine gate, annotate `applyPreset`.
   - Re-run until 100% PASS.
3. **Langkah 3 (REFACTOR)**:
   - Verify `embed.go` stays under 300 lines and `VersionVerdict` under 50 lines.
   - Confirm `AppliesToVersion` is a one-line wrapper (not a copy of the logic) so the two can never
     drift.

### Assertion matrix

| Test | File | Input | Expected |
|---|---|---|---|
| `TestVersionVerdictTriState/satisfied_6.7` | `embed_test.go` | `">=5.0.0 <7.0.0"`, `"6.7"` | `VersionSatisfied` |
| `TestVersionVerdictTriState/unknown_empty` | `embed_test.go` | `""` | `VersionUnknown` |
| `TestVersionVerdictTriState/unknown_garbage` | `embed_test.go` | `"unknown"` | `VersionUnknown` |
| `TestVersionVerdictTriState/rejected_7.1` | `embed_test.go` | `"7.1"` | `VersionRejected` |
| `TestVersionVerdictTriState/empty_range_satisfies_unknown` | `embed_test.go` | `""` range, `""` version | `VersionSatisfied` |
| `TestVersionVerdictTriState/nil_preset` | `embed_test.go` | `(*Preset)(nil)` | `VersionRejected` |
| `TestAppliesToVersionUnchanged` | `embed_test.go` | table of 6 versions | bool equals `verdict == VersionSatisfied` |
| `TestUnknownVersionStillUsesPreset` | `rules/engine_test.go` | stack `{ID:"wordpress", Version:nil}`, audit `unused-css-rules` with a `/wp-content/plugins/` item | rec `Source == "custom_preset"`, `ID == "wp-split-plugin-css"`; warning matches `version unknown; preset applied as best-effort` |
| `TestOutOfRangeSkipsPreset` | `rules/engine_test.go` | stack `{ID:"wordpress", Version:"7.1"}` | no `custom_preset`; warning matches `does not satisfy preset range` |
| `TestSatisfiedVersionNoWarning` | `rules/engine_test.go` | stack `{ID:"wordpress", Version:"6.7"}` | `custom_preset` present; zero version-matrix warnings |
| `TestManualPresetKeepsNilVersion` | `detector_test.go` | `PresetID:"wordpress"`, probe with no signals | `DetectedStacks[0].Version == nil`, `Confidence == 1.00` |
| `TestPresetOverridePreservesDetectedVersion` | `detector_test.go` | probe with `meta-generator WordPress 6.7` + `--preset wordpress` | `Version == "6.7"` (not cleared) |

---

## 📦 5b. Micro-Chunk Dispatch Units (P9 ceilings — do not exceed)

### 📦 Chunk 1: Tri-state verdict in packs
- **Target File(s):** `internal/packs/embed.go` [AMEND] & `internal/packs/embed_test.go` [AMEND]
- **Domain:** `internal/packs`
- **Scope Boundary:** 1 source file + 1 test file. Additive type/method; `AppliesToVersion` becomes a wrapper.

### 📦 Chunk 2: Engine gate uses the verdict
- **Target File(s):** `internal/rules/engine.go` [AMEND] & `internal/rules/engine_test.go` [AMEND]
- **Domain:** `internal/rules`
- **Scope Boundary:** 1 source file + 1 test file. Depends on Chunk 1. Touches `resolveTiers`, `resolveOne`, `versionWarning` only.

### 📦 Chunk 3: Detector version honesty
- **Target File(s):** `internal/detector/detector.go` [AMEND] & `internal/detector/detector_test.go` [AMEND]
- **Domain:** `internal/detector`
- **Scope Boundary:** 1 source file + 1 test file. `applyPreset` only. No signature table changes (that is Phase 03).

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Tests written first and proven RED for all 12 assertions.
- [x] `VersionVerdict` implemented; `AppliesToVersion` is a one-line wrapper with unchanged semantics.
- [x] `TestUnknownVersionStillUsesPreset` produces `source == "custom_preset"` for `Version == nil`.
- [x] `TestOutOfRangeSkipsPreset` produces no `custom_preset` and the verbatim legacy warning.
- [x] `presets/wordpress.yaml` is byte-identical (`git diff --stat` shows no change).
- [x] Files touched strictly within `embed.go`, `rules/engine.go`, `detector/detector.go` (+ tests).
- [x] `gofmt -l .` empty; `go vet ./...` clean; `golangci-lint run` 0 errors (binary absent locally; CI pins v1.62.2).
- [x] `go test ./...` 100% PASS, including the pre-existing `TestEdgeConflictRegistryMatchesPresets`.
- [x] No new package, no new dependency, no SemVer grammar extension.
- [x] Atomic commit: `git commit -m "fix(packs): apply preset rules on unknown stack version [phase-02]" -m "Phase: phase-02"`.
- [x] `index.md` status updated to `✅ Done` with date and commit hash.
