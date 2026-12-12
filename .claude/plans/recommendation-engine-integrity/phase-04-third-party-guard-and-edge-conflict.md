# Phase 04: Third-Party Guard & Edge Conflict

**Parent Plan:** [`index.md`](./index.md)  
**Target Modul / File:** `internal/rules/filter.go`, `internal/rules/engine.go`, `internal/contract/psiraw.go`, `internal/normalizer/normalizer.go`, `internal/engine/engine.go` (+ their `_test.go` files)  
**Parallel Wave:** **Wave 3** (serial — blocked by Wave 2; owns `internal/rules/engine.go` and `internal/rules/filter.go`)  
**Author:** Eko Saputra & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Status:** 🔲 Blocked by Wave 2  
**Completed Date:** –  
**Created:** 2026-12-05 12:42 (UTC+8)  
**Duration:** –  

---

## 🎯 1. Objective & Scope

Close defect **D**: the anti-hallucination guard that was supposed to stop the engine from telling a
WordPress user to fix `googletagmanager.com` via `wp_enqueue_script()` does not fire, for four
independent reasons — and once it does fire it must not over-fire.

- **In-Scope**:
  - [ ] `internal/rules/filter.go`: stop exempting `lh_pack_fallback`; compute the share from
        `wastedBytes` **or** `totalBytes`; classify unknown hosts by comparing against the audited page
        host; suppress edge-conflicting advice by **audit ID** as well as rule ID.
  - [ ] `internal/rules/engine.go`: `Input` gains `PageURL`; `fromStackPack` narrows items through
        `matchItems` like `fromPreset` already does; `matchItems` no longer silently falls back to the
        full list when a rule declares a match that selects nothing.
  - [ ] `internal/contract/psiraw.go`: `RawAuditItem.IsThirdParty` becomes `*bool` so "unknown" is
        representable.
  - [ ] `internal/normalizer/normalizer.go`: copy the pointer instead of fabricating a non-nil `false`.
  - [ ] `internal/engine/engine.go`: pass the audited page URL into `rules.Input.PageURL` (one line).
  - [ ] Tests written first (TDD RED).
- **Out-of-Scope**:
  - The impact formula and the `20 * deficit` term — **Phase 05**. This phase may *recompute* a
    replacement recommendation's impact using the existing formula; it does not change the formula.
  - Coverage of currently-dropped audits — **Phase 05**.
  - Adding entities/domain data to `rules.Input` beyond the page URL. PSI's `entities` table is already
    passed; we do not invent a second classification source.
  - A public-suffix-list implementation. Host comparison is suffix-based with a documented limitation
    (see §2 decision 3); no new dependency, no `golang.org/x/net/publicsuffix` addition.
  - Changing `ThirdPartyMajority` (`0.50`). The threshold is correct; the *inputs* to it were wrong.
  - Any change to `internal/prober/prober.go`. The edge signals already arrive in `ProbeData.Headers`.
  - Rendering — Phases 01/03.

### The 5-line fixes called out

- **`isFrameworkSource`** becomes `return true` semantics removed: the function is deleted and its
  call site inverts to an unconditional check. ~3 lines net.
- **`IsThirdParty` pointer** is a one-character type change in `psiraw.go` plus a one-line copy in
  `normalizer.go` (delete `boolPtr`).
- **`fromStackPack` item narrowing** is one added line: `items: matchItems(audit.Items, nil)` → actually
  the *rule-aware* version requires threading the entry; see §2 decision 4 for the minimal shape.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline Evidence (`pre_verification_content`) established in baseline audit
[`AUDIT-2026-12-05-recommendation-engine-integrity-1242`](./index.md):

1. **Fallback is exempt.** `internal/rules/filter.go:36` calls
   `if !isFrameworkSource(rec.Source) || share <= contract.ThirdPartyMajority` and `:78-80`
   `isFrameworkSource` returns true only for `sourceCustomPreset` and `sourceStackPack`. Since 2 of the
   3 delivered recommendations were `lh_pack_fallback`, they skipped the guard entirely.
2. **The share is always zero for `total-byte-weight`.** `filter.go:82-97` `thirdPartyByteShare` sums
   `item.WastedBytes` and `continue`s when it is nil. `total-byte-weight` items carry `totalBytes` and no
   `wastedBytes`, so `total` stays `0`, the function returns `0`, and the guard never fires for the audit
   where it matters most. This is why REC 3's impact was exactly `10` — `20 × (1 − 0.5)` with a
   zero byte-share and a zero time-share.
3. **Unknown is indistinguishable from first-party.** `internal/contract/psiraw.go:65`
   `IsThirdParty bool` is non-pointer; `internal/normalizer/normalizer.go:196`
   `IsThirdParty: boolPtr(raw.IsThirdParty)` always produces a non-nil pointer. So
   `filter.go:122-125` (`if item.IsThirdParty != nil { return *item.IsThirdParty }`) always takes the
   pointer branch with `false` when PSI omits the field — the guard fails **open**.
4. **`fromStackPack` skips item matching.** `internal/rules/engine.go:134-148` passes
   `items: audit.Items` verbatim, whereas `fromPreset` (`:124-129`) calls `matchItems`. A stack-pack
   recommendation therefore lists every item in the audit, including third-party ones, under a
   framework-specific title.
5. **`matchItems` fails open.** `engine.go:247-249`: if a rule declares `urlPrefixes`/`assetPrefixes`
   and none of the items match, the function returns the **full** item list. The rule's intent
   ("this recommendation is about theme/plugin assets") is silently discarded.
6. **No page URL in the input.** `rules.Input` (`engine.go:28-36`) has `Stacks`, `Audits`, `Probe`,
   `Entities`, `PresetID` — no URL. The blueprint's domain comparison has nothing to compare against.
7. **Edge guard is a one-ID registry.** `filter.go:21-23` `edgeConflictRuleIDs = {"wp-page-cache-plugin": true}`
   and `:60-67` suppresses only that exact ID. Stack-pack IDs are `psi-<stack>-uses-long-cache-ttl` and
   fallback IDs are `generic-uses-long-cache-ttl`; neither is suppressed, so the user can receive
   "add a page cache plugin" *and* "your response is already served by Cloudflare" in one report.
8. **`total-byte-weight` is the reference case.** The observed run had a 200 KB GTM asset and a 79 KB
   CSS asset in the same audit. The GTM item was `isThirdParty: true` in PSI, yet the framework-titled
   recommendation kept it as an offending item.

### Design decisions

**1. Delete the source exemption; the guard applies to every recommendation.** The rationale for the
exemption was presumably "a generic Lighthouse recommendation is already neutral". That is false: the
generic title "Reduce unused CSS" attached to a GTM asset still misdirects the user. The replacement
(`thirdPartyReplacement`) already produces neutral, third-party-specific guidance, so filtering a
fallback recommendation costs nothing and gains correctness.

```go
// before
if !isFrameworkSource(rec.Source) || share <= contract.ThirdPartyMajority { keep }
// after
if share <= contract.ThirdPartyMajority { keep }
```

`isFrameworkSource` is deleted. `TestFilterAppliesToFallbackSource` is the guard against reintroduction.

**2. Share denominator uses `wastedBytes` when present, else `totalBytes`.** Not a sum of both (which
would double-count and could exceed 1.0). Per item:

```go
func itemWeight(item contract.AuditItem) int64 {
	if item.WastedBytes != nil && *item.WastedBytes > 0 {
		return *item.WastedBytes
	}
	if item.TotalBytes != nil && *item.TotalBytes > 0 {
		return *item.TotalBytes
	}
	return 0
}
```

`thirdPartyByteShare` and `thirdPartyTimeShare` both use `itemWeight` for the byte path. This is 6 lines
and fixes the zero-share bug for every `totalBytes`-only audit (`total-byte-weight`,
`resource-summary`, `uses-responsive-images`, …).

**3. Unknown host ⇒ compare against the page host, with a suffix rule.** When `entities` yields no
verdict and `IsThirdParty` is nil, the item is third-party **iff** its host is not the page host and not
a parent/child domain of it:

```go
func sameSite(host, pageHost string) bool {
	if host == "" || pageHost == "" { return false }
	return host == pageHost ||
		strings.HasSuffix(host, "."+pageHost) ||
		strings.HasSuffix(pageHost, "."+host)
}
```

This is deliberately *not* a public-suffix implementation. Its limitation: `example.co.uk` and
`other.co.uk` are not related, and the suffix rule correctly says so; but `foo.example.com` vs
`bar.example.com` are both "not same site" — correct for third-party purposes (different hosts, likely
different owners). The one false-negative risk is a site legitimately serving assets from a sibling
subdomain under a different registrable domain (e.g. a CDN on a vanity domain) — that would be
classified third-party. Mitigation: the guard only *suppresses* when the third-party share exceeds 50%,
and always emits a warning naming the host, so a misclassification is visible and debuggable, never
silent. This is documented in §9(e) of `index.md`.

**When `PageURL` is empty** (a direct `rules.Evaluate` call from a test or an internal caller), the
function falls back to today's behaviour (unknown ⇒ first-party) so nothing changes for callers that do
not supply a page URL. The engine always supplies one.

**4. `fromStackPack` narrows items through the same matcher as `fromPreset`.** The stack-pack snapshot
has no per-audit `match` block, so there is nothing to match *against*. The minimal correct fix is not to
invent a match schema (that is the forbidden "rule DSL"), but to ensure the *third-party filter* sees the
full list and can replace the recommendation. Therefore:

- `fromStackPack` keeps `items: audit.Items` (unchanged) — **but** the recommendation is now subject to
  `filterThirdParty` because decision 1 removed the exemption.
- `matchItems` changes from "fallback to full list" to "return the empty match, and the caller decides".
  `fromPreset` then returns `false` when a declared match selects nothing, letting the engine fall through
  to tier 2/3 rather than emitting a recommendation with wrong evidence.

This is smaller than threading a match schema through `packs.StackPackAudit` and stays within the
anti-over-engineering mandate. `TestPresetRuleWithNoMatchingItemsFallsThrough` proves it.

**5. Edge suppression keys on audit ID.** The guard must suppress *advice about caching* regardless of
which tier produced it. Replace the rule-ID registry with an audit-ID set:

```go
var edgeConflictAuditIDs = map[string]bool{
	"uses-long-cache-ttl": true,
	"server-response-time": false, // TTFB advice is not a double-cache conflict
}
```

Only `uses-long-cache-ttl` is a true conflict. Keep the rule-ID check as a secondary condition so
`wp-page-cache-plugin` remains suppressed even if its audit ID ever changes. `TestEdgeGuardSuppressesByAuditID`
covers all three sources.

**6. `PageURL` plumbing — one line, in this phase.** `AnalyzeFromRawPSI` never receives the raw URL, but
Phase 01 added `raw.LighthouseResult.FinalURL` and `RequestedURL` to the decode struct. This phase owns
`internal/engine/engine.go` in Wave 3 (Phase 01 released it at the end of Wave 1), so the wiring lands
here, not later:

```go
// engine.go, inside AnalyzeFromRawPSI, before rules.Evaluate
pageURL := raw.LighthouseResult.FinalURL
if pageURL == "" {
	pageURL = raw.LighthouseResult.RequestedURL
}
recs, ruleWarnings := rules.Evaluate(rules.Input{ /* ... */ PageURL: pageURL })
```

If both are empty (a hand-built raw response in a test), `PageURL` stays `""` and decision 3's legacy
fallback applies. No other line in `engine.go` changes.

---

## 🎨 3. Visual & Wireframe Rule (CRITICAL HARD RULE)

### [KATEGORI A: Khusus Fitur CLI / Backend / Daemon]

#### 1. ASCII Art Header & Brand Badge

```text
 velomet · phase 04 · anti-hallucination
 never tell a WordPress user to edit Google's script
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

```text
$ go test -v -run 'TestFallbackRecIsFiltered|TestTotalBytesOnly' ./internal/rules/...
=== RUN   TestFallbackRecIsFiltered
--- PASS: TestFallbackRecIsFiltered (0.00s)
    suppressed "generic-total-byte-weight"
    replacement "third-party-generic-total-byte-weight"
    warning="third-party filter: 72% of wasted bytes are third-party; suppressed
             \"generic-total-byte-weight\" in favour of \"third-party-generic-total-byte-weight\""
=== RUN   TestTotalBytesOnlyAuditComputesShare
--- PASS: TestTotalBytesOnlyAuditComputesShare (0.00s)
    wastedBytes=nil totalBytes=200000 (3P) vs 79000 (1P) => share=0.717
=== RUN   TestUnknownHostComparedToPageHost
--- PASS: TestUnknownHostComparedToPageHost (0.00s)
    entities=[] isThirdParty=nil host=www.googletagmanager.com page=onelifeadventures.com => third-party
=== RUN   TestSameHostStaysFirstParty
--- PASS: TestSameHostStaysFirstParty (0.00s)
    host=www.onelifeadventures.com page=onelifeadventures.com => first-party
=== RUN   TestEdgeGuardSuppressesByAuditID
--- PASS: TestEdgeGuardSuppressesByAuditID (0.00s)
    suppressed 3: generic-uses-long-cache-ttl, psi-wordpress-uses-long-cache-ttl, wp-page-cache-plugin
=== RUN   TestPresetRuleWithNoMatchingItemsFallsThrough
--- PASS: TestPresetRuleWithNoMatchingItemsFallsThrough (0.00s)
    wp-split-plugin-css declared /wp-content/plugins/ match, items are all third-party => tier 2
PASS
ok  	velomet-core/internal/rules	0.011s

$ velomet analyze https://onelifeadventures.com --format md | sed -n '/## Recommendations/,+12p'
## Recommendations

### 1. Reduce third-party overhead for total-byte-weight
- Priority: medium · Impact: 42 · Source: lh_pack_fallback
- Sample: `https://www.googletagmanager.com/gtm.js` — 200.0 KB
Third-party domains account for 72% of wasted bytes in this audit; fix them before
refactoring the framework.
```

---

## 📋 4. Technical Contracts & Data Schemas

**No public JSON contract change.** `AuditItem.isThirdParty` stays `["boolean","null"]` in the schema
(it already allows null); the Go type becomes a pointer so `null` is actually emitted when unknown.
`Recommendation` is unchanged.

```go
// internal/contract/psiraw.go
type RawAuditItem struct {
	// ...
	IsThirdParty *bool `json:"isThirdParty"` // was bool
}

// internal/rules/engine.go
type Input struct {
	Stacks   []contract.DetectedStack
	Audits   []contract.Audit
	Probe    *contract.ProbeData
	Entities []contract.RawEntity
	PresetID string
	PageURL  string // NEW: audited page URL, for domain comparison
}

// internal/rules/filter.go
func thirdPartyByteShare(items []contract.AuditItem, entities []contract.RawEntity, pageHost string) float64
func edgeConflictGuard(recs []contract.Recommendation, probe *contract.ProbeData) ([]contract.Recommendation, []string)
```

**Invariants:**
- `filterThirdParty` is applied to every recommendation regardless of `Source`.
- `thirdPartyByteShare > 0` for any audit whose items carry `totalBytes` with a third-party host.
- A recommendation whose `Source == "custom_preset"` never contains an item classified third-party.
- When the edge guard fires, every cache recommendation is suppressed and exactly one warning lists all
  suppressed IDs in sorted order.
- `AuditItem.IsThirdParty` is `nil` when and only when PSI omitted the field **and** no entity matched.
- `PageURL == ""` reproduces the pre-phase behaviour exactly (unknown ⇒ first-party).

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `internal/rules/filter_test.go`: the six tests in the terminal transcript above plus
     `TestFilterAppliesToFallbackSource`, `TestSameSiteSuffixMatches`.
   - `internal/rules/engine_test.go`: `TestPresetRuleWithNoMatchingItemsFallsThrough`,
     `TestStackPackRecIsFilterable`, `TestInputPageURLPlumbed`.
   - `internal/contract/contract_test.go`: `TestIsThirdPartyOmittedDecodesNil`.
   - `internal/normalizer/normalizer_test.go`: `TestIsThirdPartyPreservedAsNil`.
   - Run `go test ./internal/rules/... ./internal/contract/... ./internal/normalizer/...`; each new test
     must fail on behaviour, not compilation where avoidable.
2. **Langkah 2 (GREEN)**:
   - Pointer change first (Chunk 1), then filter (Chunk 2), then engine plumbing (Chunk 3).
   - Re-run until 100% PASS.
3. **Langkah 3 (REFACTOR)**:
   - Keep `filter.go` under 300 lines; `itemWeight` and `sameSite` each ≤10 lines.
   - Add a regression guard `TestThirdPartyGuardNeverSuppressesBelowThreshold` (share == 0.50 keeps the
     original recommendation).

### Assertion matrix

| Test | File | Input | Expected |
|---|---|---|---|
| `TestIsThirdPartyOmittedDecodesNil` | `contract_test.go` | item JSON without `isThirdParty` | `item.IsThirdParty == nil` |
| `TestIsThirdPartyPreservedAsNil` | `normalizer_test.go` | raw item with nil pointer | normalised `IsThirdParty == nil` |
| `TestFallbackRecIsFiltered` | `filter_test.go` | `Source:"lh_pack_fallback"`, 72% third-party items | replaced by `third-party-*`; warning emitted |
| `TestFilterAppliesToFallbackSource` | `filter_test.go` | fallback + 0% third-party | recommendation kept unchanged |
| `TestTotalBytesOnlyAuditComputesShare` | `filter_test.go` | 200 000 B 3P + 79 000 B 1P, `wastedBytes` nil | share `≈ 0.717` |
| `TestUnknownHostComparedToPageHost` | `filter_test.go` | `entities:[]`, `IsThirdParty:nil`, host `www.googletagmanager.com`, page `onelifeadventures.com` | classified third-party |
| `TestSameHostStaysFirstParty` | `filter_test.go` | host `www.onelifeadventures.com`, page `onelifeadventures.com` | first-party |
| `TestEmptyPageURLKeepsLegacyBehaviour` | `filter_test.go` | `pageHost == ""`, unknown item | first-party (unchanged) |
| `TestEdgeGuardSuppressesByAuditID` | `filter_test.go` | `cf-cache-status: HIT` + three cache recs | all three suppressed; one sorted warning |
| `TestEdgeGuardKeepsUnrelatedRecs` | `filter_test.go` | same probe + `unused-css-rules` rec | rec survives |
| `TestPresetRuleWithNoMatchingItemsFallsThrough` | `engine_test.go` | `wp-split-plugin-css` rule, items are third-party only | falls to tier 2, no wrong-evidence rec |
| `TestStackPackRecIsFilterable` | `engine_test.go` | stack-pack rec with majority 3P items | replaced by third-party rec |
| `TestInputPageURLPlumbed` | `engine_test.go` | `AnalyzeFromRawPSI` with PSI `finalUrl` | `Input.PageURL` equals it |
| `TestThirdPartyGuardNeverSuppressesBelowThreshold` | `filter_test.go` | share exactly `0.50` | original rec kept |
| `TestPresetRecHasNoThirdPartyItems` | `filter_test.go` | preset rec + one 3P item among 1P items, share `> 0.50` | resulting `custom_preset` rec has **zero** items whose host is third-party |

---

## 📦 5b. Micro-Chunk Dispatch Units (P9 ceilings — do not exceed)

### 📦 Chunk 1: Tri-state third-party flag
- **Target File(s):** `internal/contract/psiraw.go` [AMEND] & `internal/contract/contract_test.go` [AMEND]
- **Domain:** `internal/contract`
- **Scope Boundary:** 1 source file + 1 test file. One field type change; no other struct touched.

### 📦 Chunk 2: Normalizer preserves unknown
- **Target File(s):** `internal/normalizer/normalizer.go` [AMEND] & `internal/normalizer/normalizer_test.go` [AMEND]
- **Domain:** `internal/normalizer`
- **Scope Boundary:** 1 source file + 1 test file. `normalizeItems` + delete `boolPtr`. Depends on Chunk 1.

### 📦 Chunk 3: Filter rewrite
- **Target File(s):** `internal/rules/filter.go` [AMEND] & `internal/rules/filter_test.go` [AMEND]
- **Domain:** `internal/rules`
- **Scope Boundary:** 1 source file + 1 test file. `filterThirdParty`, `thirdPartyByteShare`, `itemWeight`, `sameSite`, `edgeConflictGuard` only.

### 📦 Chunk 4: Engine input + item matching
- **Target File(s):** `internal/rules/engine.go` [AMEND] & `internal/rules/engine_test.go` [AMEND]
- **Domain:** `internal/rules`
- **Scope Boundary:** 1 source file + 1 test file. `Input`, `fromPreset`, `matchItems`, one line in `Evaluate` wiring. **Serial after Chunk 3** (same package, same wave).

### 📦 Chunk 5: Page URL wiring
- **Target File(s):** `internal/engine/engine.go` [AMEND] & `internal/engine/engine_test.go` [AMEND]
- **Domain:** `internal/engine`
- **Scope Boundary:** 1 source file + 1 test file. 5 lines inside `AnalyzeFromRawPSI` (decision 6) plus
  `TestInputPageURLPlumbed`. **No** provenance, timing or formatter change — those shipped in Wave 1.

> ⚠️ **P9 ceiling note (deliberate, one over).** This phase has **5** chunks against the template's soft
> ceiling of 4, and Chunk 5 is the only chunk outside the `internal/rules|contract|normalizer` domains.
> Both facts are stated rather than hidden. Two honest options for the orchestrator, in preference order:
> 1. **Fold Chunk 5 into the Wave-3 dispatch as one micro-task** (it is a 5-line edit plus one test). This
>    keeps the 4-chunk ceiling.
> 2. Split into `phase-04a` (Chunks 1–3, the guard) and `phase-04b` (Chunks 4–5, the wiring), both inside
>    Wave 3, serial. This matches how the earlier MVP plan handled a comparable overflow.
> Do **not** merge Chunk 5 into Chunk 4: that would put 2 source + 2 test files in one unit, breaking the
> ≤2-files-per-chunk invariant.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [ ] Tests written first and proven RED for all 15 assertions.
- [ ] `rules.Input.PageURL` is populated from PSI `finalUrl` → `requestedUrl`; empty only for hand-built responses.
- [ ] `isFrameworkSource` is deleted; every recommendation is subject to the guard.
- [ ] `totalBytes`-only audits produce a non-zero third-party share.
- [ ] `IsThirdParty` is `nil` when PSI omits it; unknown hosts compare against `PageURL`.
- [ ] Edge guard suppresses all three cache sources by audit ID, with one sorted warning.
- [ ] `matchItems` no longer returns the full list when a declared match selects nothing.
- [ ] `presets/wordpress.yaml` and `stack-packs.json` are byte-identical (`git diff --stat` shows no change).
- [ ] Files touched strictly within `filter.go`, `rules/engine.go`, `psiraw.go`, `normalizer.go`, `engine/engine.go` (+ tests).
- [ ] `gofmt -l .` empty; `go vet ./...` clean; `golangci-lint run` 0 errors.
- [ ] `go test ./...` 100% PASS, including `TestEdgeConflictRegistryMatchesPresets`.
- [ ] No new package, no new dependency, no public-suffix table.
- [ ] Atomic commit: `git commit -m "fix(rules): close third-party guard and edge conflict gaps [phase-04]" -m "Phase: phase-04"`.
- [ ] `index.md` status updated to `✅ Done` with date and commit hash.
