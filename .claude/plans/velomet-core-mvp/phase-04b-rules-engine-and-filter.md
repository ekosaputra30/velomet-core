# Phase 04b: Rule Engine & Anti-Hallucination Filter

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/rules/engine.go`, `internal/rules/engine_test.go`, `internal/rules/filter.go`, `internal/rules/filter_test.go`
**Parallel Wave:** Wave 3b (berurutan setelah Phase 04a; butuh Phase 02, Phase 03, Phase 04a selesai)
**Author:** Daan Soedirman (architect, Divisi 1) & Anke van der Meer
**Authoring CLI:** `claude`
**Status:** ✅ Done (`c08b903`)
**Completed Date:** 2026-12-03 (UTC+8)
**Created:** 2026-11-29 (UTC+8)
**Duration:** –

> **Catatan revisi G1/G3 (2026-11-29).** Fase ini adalah paruh **rules** dari pemisahan `phase-04`
> lama (`phase-04` kini SUPERSEDED). Audit Bram (`docs/audit/hg1b-bram-audit.md`):
> - **G1** — `phase-04` melanggar P9; dipecah menjadi `phase-04a` (packs) + `phase-04b` (ini).
> - **G3** — `internal/rules/filter.go`/`filter_test.go` ada di daftar target header `phase-04`
>   lama tetapi **tidak ditugaskan ke chunk §5b mana pun** (yatim, tidak dapat di-dispatch di bawah
>   aturan 4-anchor). `filter.go` adalah inti nilai produk (filter 1st-vs-3rd-party + Edge Conflict
>   Guard, §1). Di fase ini ia menjadi **Chunk 2 yang eksplisit dan dapat di-dispatch** — G3 ditutup.
> Air-gap dipertahankan: domain tunggal `internal/rules/*`.

---

## 🎯 1. Objective & Scope

Mengubah audit ternormalisasi + preset/stack-packs (dari Phase 04a) menjadi rekomendasi spesifik
framework lewat resolusi 3-tier, filter anti-halusinasi, dan peringkat dampak.

- **In-Scope**:
  - [x] `internal/rules/engine.go`: resolusi tier 1 → 2 → 3, agregasi, ranking `impactScore`.
  - [x] `internal/rules/filter.go`: filter 1st-vs-3rd-party dan Edge Conflict Guard.
- **Out-of-Scope**:
  - Pemuatan preset/stack-packs — milik Phase 04a (`internal/packs/*`); fase ini mengonsumsinya lewat aksesor `packs.LoadPreset`/`packs.StackPack`/`packs.Fallback`.
  - `--runs 3` median aggregation, `--min-score` budget gate (deferred, D4).

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `schemas/engine-report.v1.schema.json` L192–236: `Recommendation` mewajibkan `id`, `stackId`, `auditId`, `priority`, `impactScore`, `title`, `summary`, `recipeSteps`, `offendingItems`, `source`. `source` enum: `custom_preset|psi_stack_pack|lh_pack_fallback`. `impactScore` 0–100.
2. `schemas/...L211`: `stackId` wajib `minLength:1` — fallback `stackId = "generic"`.
3. PDF §3.5 urutan tier eksplisit; filter pihak ketiga memakai `LighthouseResult.entities` + perbandingan domain pada `details.items`.
4. Ambigu yang diputuskan di Phase 01: `ThirdPartyMajority > 0.50`, formula `impactScore` deterministik (`constants.go`).

### Resolusi 3-tier (deterministik)
```text
for each detected stack S (sorted):
  for each audit A with score < 1.0 and offending items:
    tier1: preset[S.id].rules where auditId == A.id and appliesTo matches S.version
           -> source = "custom_preset"
    tier2: stackPacks[S.id].audits[A.id] (from embedded snapshot, Phase 04a)
           -> source = "psi_stack_pack"
    tier3: lhPackFallback[A.id] (generic lighthouse guidance)
           -> source = "lh_pack_fallback"
    emit first tier that yields a rule; never emit duplicates for the same (stackId, auditId)
```
Kontrak: satu pasangan `(stackId, auditId)` menghasilkan **paling banyak satu** rekomendasi.

### Filter anti-halusinasi (`filter.go` — G3 chunk eksplisit)
1. **1st vs 3rd-party**: `byteShare = sum(wastedBytes for 3P items) / sum(wastedBytes for all items)`. Bila `> 0.50` **dan** rekomendasi berasal dari preset framework (bukan `lh_pack_fallback`), suppress dan ganti dengan rekomendasi pihak-ketiga.
2. **Edge Conflict Guard**: bila prober melihat `CF-Cache-Status` (nilai apa pun) atau `X-LiteSpeed-Cache`, suppress semua rule ber-`edgeConflictSuppress: true` dan tambahkan `warnings[]` penjelas.
3. **Version matrix**: bila `S.version` tidak cocok `appliesTo`, lewati tier 1 dan turun ke tier 2/3; tulis warning satu baris.
4. **Impact ranking**: `impactScore` dari konstanta Phase 01; sortir `desc`, tie-break `id` asc.

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge
```text
 velomet · rules
 tier1 custom_preset > tier2 psi_stack_pack > tier3 lh_pack_fallback
```

#### 2. Tampilan Terminal Output Eksekusi Realistis
```text
$ go test -v -run TestTierResolution ./internal/rules/...
=== RUN   TestTierResolution/custom_preset_wins
--- PASS: TestTierResolution/custom_preset_wins
=== RUN   TestTierResolution/psi_stack_pack_fallback
--- PASS: TestTierResolution/psi_stack_pack_fallback
=== RUN   TestTierResolution/lh_pack_fallback
--- PASS: TestTierResolution/lh_pack_fallback
=== RUN   TestTierResolution/no_duplicate_per_stack_audit
--- PASS: TestTierResolution/no_duplicate_per_stack_audit
PASS
ok  	velomet-core/internal/rules	0.009s

$ go test -v -run TestEdgeConflict ./internal/rules/...
=== RUN   TestEdgeConflict/cloudflare_hit
--- PASS: TestEdgeConflict/cloudflare_hit
    suppressed 1 rule: wp-page-cache-plugin
=== RUN   TestEdgeConflict/litespeed
--- PASS: TestEdgeConflict/litespeed
=== RUN   TestEdgeConflict/no_edge
--- PASS: TestEdgeConflict/no_edge
```

---

## 📋 4. Technical Contracts & Data Schemas

```go
// internal/rules
type Input struct {
    Stacks   []contract.DetectedStack
    Audits   []contract.Audit
    Probe    *contract.ProbeData
    PresetID string // D8: singular. Flag PDF tunggal; multi-preset tidak didukung v0.1.
}
func Evaluate(in Input) ([]contract.Recommendation, []string) // recs sorted, warnings

// filter.go (G3 — unit dispatch eksplisit)
// Filter dipanggil oleh Evaluate setelah resolusi tier, sebelum ranking final.
func filterThirdParty(recs []contract.Recommendation, entities []contract.RawEntity) ([]contract.Recommendation, []string)
func edgeConflictGuard(recs []contract.Recommendation, probe *contract.ProbeData) ([]contract.Recommendation, []string)
```

Kontrak beku: `Evaluate` deterministik; `source` hanya 3 nilai enum; `stackId` tidak pernah kosong; `recipeSteps` minimal 1 dan setiap langkah diawali kata kerja imperatif. `filter.go` tidak meng-import `internal/packs` secara langsung — ia bekerja pada `[]Recommendation` + sinyal probe/entities.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `engine_test.go`: `TestTierResolution` (tier1 menang, tier2 bila tier1 tak ada, tier3 bila keduanya tak ada, tidak ada duplikat per `(stackId,auditId)`), `TestVersionMatrixFallback`, `TestImpactRanking` (monotonik, clamp 0/100, tie-break `id`), `TestPriorityThresholds` (79→high, 80→critical), `TestEmptyStacks` (`stackId="generic"`, tidak panic).
   - `filter_test.go`: `TestThirdParty80Pct` (framework rec suppressed), `TestFirstParty90Pct` (retained), `TestExactFiftyFifty` (retained), `TestFiftyOneSuppressed`, `TestUnknownEntity` (dianggap first-party), `TestEdgeConflict` (CF HIT/MISS/DYNAMIC, LiteSpeed, keduanya, tidak ada), `TestEdgeGuardAdmitsWarning`.
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi sampai hijau.
3. **Langkah 3 (REFACTOR)** — pisahkan tabel tier dan filter; file ≤300 LOC.

---

## 📦 5b. Micro-Chunk Dispatch Units

> Batas P9: ≤4 chunk/fase, ≤2 file/chunk, 1 domain/chunk. Domain tunggal fase ini: `internal/rules`.

### 📦 Chunk 1: Rule engine (3-tier resolver)
- **Target File(s):** `internal/rules/engine.go` [NEW], `internal/rules/engine_test.go` [NEW]
- **Domain:** `velomet-core/internal/rules`
- **Scope Boundary:** resolusi tier 1→2→3, agregasi, impact ranking, tie-break. Memanggil filter (Chunk 2) sebagai dependensi dalam-paket.

### 📦 Chunk 2: Anti-hallucination filter (G3)
- **Target File(s):** `internal/rules/filter.go` [NEW], `internal/rules/filter_test.go` [NEW]
- **Domain:** `velomet-core/internal/rules`
- **Scope Boundary:** filter 1st-vs-3rd-party (byteShare > 0.50) + Edge Conflict Guard (CF/LiteSpeed). **Inilah unit yatim yang dulu tak punya chunk (audit G3) — kini dapat di-dispatch.**

**Verifikasi P9:** 2 chunk, 2 file/chunk, 1 domain. ✅ (`filter.go` kini terdaftar di satu chunk eksplisit — G3 ditutup.)

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Test 3-tier dan filter ditulis lebih dulu dan terbukti GAGAL.
- [x] `go test -race -count=1 ./internal/rules/...` 100% pass, 0 skip.
- [x] `go test -count=50 ./internal/rules/...` deterministik.
- [x] 3-tier ordering terbukti (tier1 menang, fallback ke tier2/3).
- [x] Filter pihak ketiga terbukti di 50/50 dan 51%.
- [x] Edge guard terbukti menekan `wp-page-cache-plugin` pada CF HIT.
- [x] `stackId` tidak pernah kosong (diuji pada `detectedStacks` kosong).
- [x] `gofmt -l`, `go vet` bersih. — `golangci-lint` TIDAK dieksekusi di host ini (binary absen); gate itu milik CI runner. Bukan PASS palsu.
- [x] Atomic commit: `feat(rules): add 3-tier rule engine and anti-hallucination filter [phase-04b]` (`c08b903`).
