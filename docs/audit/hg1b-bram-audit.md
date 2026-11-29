# Hard Gate 1B — Baseline Re-Audit: velomet-core MVP v0.1 PRD

**Document ID:** `AUDIT-2026-11-29-VELOMET-PRD-HG1B-REAUDIT`
**Date:** 2026-11-29
**Author:** Bramantyo van Dijk (auditor, Divisi 1) — independent Hard Gate 1B re-audit
**Status:** COMPLETE
**Scope:** `.claude/plans/velomet-core-mvp/{index,phase-01,phase-01b,phase-02,phase-03,phase-04,phase-05,phase-06}.md`, `schemas/engine-report.v1.schema.json`, CLAUDE.md invariant P9
**Classification:** Internal Architectural Governance
**Method:** READ-ONLY. Zero PRD/source mutations. No build/test run (greenfield, 0 `*.go`). All §12 remediation claims re-verified independently, not trusted.

---

## Executive Summary

The prior session's claim — "only 2 cosmetic gaps remain, proceed to execution" — is **rejected on both severity and count**. The two chunk-ceiling violations are **governance BLOCKERS, not cosmetic**, and they are not the only open defects. Findings: **4 BLOCKING, 4 REMEDIATION, 4 NIT.**

The B/O/M/C/X remediation classes in index.md §12 are genuinely closed (re-verified below), which is why confidence sits above the self-assessed 78%. But the gate is 97% and four blockers stand: two admitted-and-unapplied chunk splits (G1, G2), one homeless core-value file (G3, `filter.go`), and one live frozen-constant drift (G4).

**Confidence in execution-readiness: 82%. VERDICT: REJECT.**

---

## 1. Numbered Gap/Defect Table

| # | Finding | Severity | Evidence (file:line) | Remediation |
|---|---------|----------|----------------------|-------------|
| G1 | **P04 breaches P9.** §5b lists 4 chunks but C3 packs 4 files (`vue.yaml`, `laravel.yaml`, `stack-packs.json`, `stack-packs.meta.json`) vs ≤2/chunk; author states real count = 6 and phase "butuh pemisahan … Belum diterapkan." | **BLOCKING** | `phase-04.md:212-216,221-229`; `index.md:492`; CLAUDE P9 | Split into `phase-04a` (packs) + `phase-04b` (rules), each ≤4 chunks / ≤2 files. |
| G2 | **P06 breaches P9.** 6 chunks declared; C6 bundles 5 files; ~16 files total; author: "harus dipecah … Belum diterapkan." | **BLOCKING** | `phase-06.md:176-181,203-212`; `index.md:492` | Split into `phase-06a` (engine+CLI) + `phase-06b` (fixtures+E2E+release+docs). |
| G3 | **NEW P04 defect: `filter.go`/`filter_test.go` are in the phase header target list but assigned to NO §5b chunk.** The 1st/3rd-party filter + Edge Conflict Guard (the product's core anti-hallucination value, §1) has no dispatch unit — cannot be dispatched under the 4-anchor rule. | **BLOCKING** | header `phase-04.md:4` vs chunks `phase-04.md:203-220` | Assign filter.go/filter_test.go to a dedicated chunk in `phase-04b`. |
| G4 | **Contract drift P01↔P03** (the freeze is meant to prevent exactly this). Frozen tiers `constants.go` = {1.00, 0.95-header, 0.85-marker, 0.70-assetURL, 0.50-weak}. Detector table uses **0.90** (Express, LiteSpeed, build+cookie) — not in the set — and assigns **0.95/0.85 to `asset_url`** where constants peg asset_url = 0.70. | **BLOCKING** | `phase-01.md:64` vs `phase-03.md:40-52` | Reconcile: either extend frozen constant set and tag each source, or snap detector table to frozen tiers. P01 constants are SSOT. |
| G5 | **§3b freeze list incomplete.** Omits `MetricSavings`, `FieldDistribution`, and `RawLighthouseResult/RawCategory/RawStackPack/RawAuditDetails/RawMetric/RawDistribution` — all depended on cross-wave. Wave 2 could "legally" mutate an unlisted-but-load-bearing type. | REMEDIATION | `index.md:209-214` vs `phase-01.md:228,271,319-387` | Enumerate every de-facto-frozen type in §3b. |
| G6 | **Orphan leak test.** `TestReportHasNoSecret` is mandated by KPI §6 and §10.1 but assigned to no phase/chunk/file. End-to-end no-leak claim is therefore aspirational, not enforced. | REMEDIATION | `index.md:336,439`; absent from all phase test lists | Assign to `phase-06` `run_test.go`/`engine_test.go` with sentinel key. |
| G7 | **Backoff nondeterminism / untestable seam.** Jitter uses global `rand.Float64()`; `psi.Options` exposes `Sleep`/`Clock` but **no rand seam**, yet tests assert `rand=0`→0.5·base and `rand→1`. As written, tests cannot control rand and output is nondeterministic. | REMEDIATION | `phase-02.md:74-76,172`; Options `phase-02.md:135-144` | Add injectable rand source (func/seeded) to `psi.Options`; update tests. |
| G8 | **Dual time mechanism in engine `Deps`** — holds both `Clock Clock` and `Now func() time.Time`. Reintroduces the B2-class "dual signal = bug source" anti-pattern and contradicts §10.6 single-injection. | REMEDIATION | `phase-06.md:151-155` | Collapse to one `Clock`. |
| G9 | AMEND note says "dua file **Phase 01**"; the files (`main.go`, `version.go`) are **Phase 01b** artifacts. | NIT | `index.md:230` | Correct to Phase 01b. |
| G10 | `errors[]` in `EngineReport` is effectively unreachable in v0.1: all `E_*` are fatal exit-2 with empty stdout (no report emitted), so the field, `ReportError`, and exit-mapping ship as near-dead code. | NIT | `phase-01.md:96`; `index.md:374`; §7 scenario 4 | Document that `errors[]` is reserved/always-empty in v0.1, or emit report-with-errors on a defined path. |
| G11 | JSON-Schema draft 2020-12 treats `format` as annotation by default; `jsonschema/v6` won't assert `format:uri`/`date-time` unless format-assertion is enabled. Conformance test may give false confidence on `requestedUrl`/`finalUrl`/`fetchedAt`. | NIT | schema L41,44,233; `phase-01.md:436` | Enable format assertion in the test validator. |
| G12 | Scenario-4 error-code assertion is ambiguous for `http://localhost:8080` — expects `E_URL_NOT_PUBLIC` or `E_PSI_RATE_LIMIT`, but loopback is caught by netguard as `ErrSSRF`→`E_SSRF_BLOCKED` per P02. TDD red-first cannot pin the expected code. | NIT | `index.md:374-375` vs `phase-02.md:87`; `phase-06.md:96-97` | Disambiguate expected code; decide guard-vs-PSI precedence for local hosts. |

Totals: **4 BLOCKING, 4 REMEDIATION, 4 NIT.**

---

## 2. Verdict + Confidence

**VERDICT: REJECT**

**Confidence in execution-readiness: 82%.**

Justification: The B/O/M/C/X remediation classes in index.md §12 are *genuinely* closed — each re-verified independently (B1 Clock defined `phase-01.md:391-393`; B2 ErrCode removed `phase-01.md:427`, `phase-02.md:85-89`; B3 validator test-only `index.md:41`; B4 embed mirror `phase-01b.md:36,88-103`; B5 pageSummary producer assigned `phase-03.md:64-74`; B6 freeze types present `phase-01.md:152-388`; O1 fixture split via D7; O2 AMEND carve-out `index.md:230`). Air-gap holds; no undefined cross-wave type reference; build-graph sound. That floor is why confidence exceeds the self-assessed 78%, not near zero. But the gate is 97% and **four blockers stand** (G1, G2, G3, G4). 82% < 97% → REJECT. Execution remains gated at Hard Gate 1B.

---

## 3. Ordered Change List to Reach PASS(≥97%)

Blockers first; the gate cannot clear until 1–4 land.

1. **Split phase-04** → `phase-04a` (packs: embed + 4 presets + stack-packs snapshot) and `phase-04b` (rules engine + filter), each ≤4 chunks / ≤2 files / 1 domain. **Explicitly assign `filter.go`+`filter_test.go` to a `phase-04b` chunk** (closes G1 + G3). Update `index.md` §3b DAG, §4 table, §5 tree.
2. **Split phase-06** → `phase-06a` (engine + CLI wiring, incl. AMENDs) and `phase-06b` (fixtures + E2E + release + docs/hygiene), each ≤4 chunks (closes G2). Update `index.md` §3b/§4/§5.
3. **Reconcile confidence tiers** (G4): make `constants.go` the SSOT — add the missing 0.90 tier and per-source asset values, or snap the P03 detector table to the frozen set. Add a test asserting every detector confidence ∈ frozen set.
4. **Assign `TestReportHasNoSecret`** to a concrete phase/file with sentinel (G6).
5. Add injectable rand seam to `psi.Options`/backoff; align the jitter tests (G7).
6. Collapse engine `Deps` to a single `Clock` (G8).
7. Complete the §3b freeze list — add `MetricSavings`, `FieldDistribution`, all `Raw*` subtypes (G5).

(Then clear NITs G9–G12, and run a further independent Hard Gate 1B round-2 re-audit before Hard Gate 2.)

---

## 4. Detail: P03 Confidence Drift (G4) + New P04 Gap (G3)

### G4 — P01↔P03 confidence drift (BLOCKING)

Phase 01 froze the detection confidence tiers as named constants (`internal/contract/constants.go`, `phase-01.md:64`):
`1.00` preset override · `0.95` explicit header · `0.85` strong marker · `0.70` asset URL · `0.50` weak/ambiguous.
That is the complete frozen set: **{1.00, 0.95, 0.85, 0.70, 0.50}**, and it pegs the `asset_url` source at **0.70**.

The Phase 03 detector table (`phase-03.md:40-52`) contradicts the freeze in two ways:

- **Introduces a 0.90 value that is not in the frozen set** — used for `x-powered-by: Express` (L41), `x-litespeed-cache` (L52), and `/build/assets/` + `laravel_session` (L49).
- **Assigns 0.95 and 0.85 to `source=asset_url`** — `/wp-content/` at 0.85 (L45), `/_next/static/` at 0.95 (L47), `data-v-`/`/_astro/` at 0.85 (L48) — while the frozen constant for asset_url is 0.70.

This is precisely the failure the Wave-1 freeze exists to prevent: a downstream wave consuming a frozen constant with different literals. Prior audits missed it. P01 constants are SSOT; either the frozen set must be extended (add 0.90, tag confidence per *source* not per tier) or the detector table must snap to the frozen values. Add a test asserting every detector confidence is a member of the frozen set, else drift recurs silently.

### G3 — new P04 gap, found independently (BLOCKING)

The Phase 04 header target list (`phase-04.md:4`) includes `internal/rules/filter.go` and `internal/rules/filter_test.go`. The §5b Micro-Chunk Dispatch Units (`phase-04.md:203-220`) enumerate Chunk 1 (embed), Chunk 2 (wordpress+nextjs yaml), Chunk 3 (vue+laravel+stack-packs), Chunk 4 (engine.go+engine_test.go). **`filter.go` and `filter_test.go` appear in no chunk.** They are homeless — not dispatchable under the fail-closed 4-anchor rule (§10.5), because a dispatch requires file boundaries that no chunk provides for them.

This is not merely a bookkeeping miss: `filter.go` *is* the anti-hallucination engine — the 1st-vs-3rd-party filter and Edge Conflict Guard described in §1 as the core product value ("setiap rekomendasi selalu menyebut stack + bukti"). The product's differentiator has no execution unit. The author's own §5b-notes (`phase-04.md:221-229`) correctly counts the *visible* chunk arithmetic as 6 but does **not** flag that filter.go fell off the chunk list entirely — so this is independent of the already-documented chunk-ceiling defect. It must be assigned to a dedicated chunk in `phase-04b`.

---

## 5. Ruling: P04/P06 6-Chunk Violation — Cosmetic vs BLOCKER

**Ruling: a real governance BLOCKER. Not cosmetic. The phases MUST be split (phase-04a/04b, phase-06a/06b) before execution. Annotation is not remediation.**

### Invariant text this ruling is based on

- **CLAUDE.md / task governance invariant P9 (verbatim):** "Max 4 chunks/phase; max 2 files/chunk (1 core + 1 test); 1 domain/chunk." This is an unconditioned hard limit — it carries no "unless annotated" or "unless documented" exception.
- **index.md:51 (D11), verbatim:** "**Wave 1 dipecah: Phase 01 (kontrak inti, 4 chunk) + Phase 01b (schema embed + CLI, 3 chunk).** P9 menuntut ≤4 chunk/fase; menggabungkan keduanya = 7 chunk." — The PRD *itself* already established the binding precedent: a chunk-ceiling breach is remediated by **splitting the phase**, not by annotating it. P04 and P06 are the identical fault, untreated.
- **index.md:492 (Hard Gate 1B row), verbatim:** "Dua fase (P04, P06) masih melanggar batas chunk dan butuh pemisahan. **Eksekusi belum diizinkan.**"
- **phase-04.md:227-229, verbatim:** "**dipecah menjadi `phase-04a` … dan `phase-04b` …** keduanya di Wave 3 berurutan. Belum diterapkan — menunggu keputusan."
- **phase-06.md:179-181, verbatim:** "Fase ini **harus dipecah** menjadi `phase-06a` … dan `phase-06b` … Belum diterapkan — menunggu keputusan."
- **§2 Pillar 2 (Task Dispatcher & Scoper):** enforces "P9 chunk, 4-anchor per sub-agent" at *dispatch time*. A phase over the ceiling cannot be dispatched without breaching the invariant on every sub-agent hand-off.

### Adjudication

The prior session reframed these as "cosmetic because they sit inside a `§5b-notes — DEFECT TERBUKA` block." That inverts the meaning. The block's own text says "DEFECT TERBUKA (harus diputuskan sebelum eksekusi)" — *open defect, must be decided before execution* — and "Belum diterapkan" — *not yet applied*. An author-annotated, explicitly-unapplied, pre-execution defect is the definition of an open blocker. Annotation documents a defect; it does not close it. The PRD convicts the prior session with its own D11 precedent and its own Hard Gate 1B status line. **Author is right; prior session is wrong.** The violations block, and splitting is mandatory before any execution dispatch.

---

## Verification Evidence

- `ls .claude/plans/velomet-core-mvp/` → 8 `.md` files (index + 7 phases); read in full.
- Greenfield confirmed: 0 `*.go`; `go.mod` present. No build/test run (greenfield; READ-ONLY).
- P04 chunk arithmetic: header target list = 12 files (`phase-04.md:4`); §5b chunks C1–C4 enumerate only 10 files, C3 holding 4 (`phase-04.md:213`); `filter.go`,`filter_test.go` in no chunk.
- P06 chunk count: C1–C6 explicit (`phase-06.md:183-212`); note "6 chunk melebihi batas ≤4 … harus dipecah … Belum diterapkan" (`phase-06.md:176-181,212`).
- Confidence drift: frozen tiers `phase-01.md:64` = {1.00,0.95,0.85,0.70,0.50}; detector uses 0.90 and 0.95/0.85-for-asset_url at `phase-03.md:44,47,48,49,52`.
- PRD self-status: `index.md:11` (78%, retracts 97%), `index.md:492` ("Eksekusi belum diizinkan").

---

**VERDICT: REJECT — confidence 82% (gate 97%). 4 BLOCKING (G1 P04 chunk-split, G2 P06 chunk-split, G3 homeless filter.go, G4 P01↔P03 confidence drift), 4 REMEDIATION, 4 NIT. Execution remains gated; apply ordered changes 1–7 then re-audit.**
