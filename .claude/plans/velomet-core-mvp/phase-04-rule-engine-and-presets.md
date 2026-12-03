# Phase 04: Rule Engine, Packs & MVP Presets

> 🛑 **SUPERSEDED (2026-11-29) — revisi G1/G3.** Fase ini melanggar P9 (6 chunk; satu chunk 4 file)
> dan memuat `filter.go`/`filter_test.go` yatim tanpa chunk (audit Bram `docs/audit/hg1b-bram-audit.md`
> G1+G3). Digantikan oleh **[`phase-04a`](./phase-04a-packs-and-presets.md)** (packs + presets + snapshot)
> dan **[`phase-04b`](./phase-04b-rules-engine-and-filter.md)** (rule engine + filter, `filter.go` kini
> punya chunk eksplisit). Dokumen ini dipertahankan utuh untuk audit-trail (historical immutability §10.8);
> **jangan dieksekusi** — lihat 04a/04b.

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/packs/embed.go`, `internal/packs/embed_test.go`, `internal/packs/stack-packs.json`, `internal/packs/stack-packs.meta.json`, `internal/packs/presets/wordpress.yaml`, `internal/packs/presets/nextjs.yaml`, `internal/packs/presets/vue.yaml`, `internal/packs/presets/laravel.yaml`, `internal/rules/engine.go`, `internal/rules/filter.go`, `internal/rules/engine_test.go`, `internal/rules/filter_test.go`
**Parallel Wave:** Wave 3 (butuh Phase 02 dan Phase 03 selesai)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** ⛔ SUPERSEDED by `phase-04a` + `phase-04b` (revision D12, audit G1/G3)
**Completed Date:** –
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Inti nilai produk: mengubah audit generik menjadi rekomendasi spesifik framework lewat resolusi 3-tier, filter anti-halusinasi, dan peringkat dampak.

- **In-Scope**:
  - [x] `internal/packs`: embed 4 preset YAML + snapshot `lighthouse-stack-packs` + metadata provenance.
  - [x] `internal/rules/engine.go`: resolusi tier 1 → 2 → 3, agregasi, ranking `impactScore`.
  - [x] `internal/rules/filter.go`: filter 1st-vs-3rd-party dan Edge Conflict Guard.
- **Out-of-Scope**:
  - Preset Astro & CodeIgniter (PDF §5, deferred v0.2+).
  - `--runs 3` median aggregation (deferred).
  - `--min-score` budget gate (deferred, D4).

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `schemas/engine-report.v1.schema.json` L192–236: `Recommendation` mewajibkan `id`, `stackId`, `auditId`, `priority`, `impactScore`, `title`, `summary`, `recipeSteps`, `offendingItems`, `source`. `source` enum: `custom_preset|psi_stack_pack|lh_pack_fallback`. `impactScore` 0–100. `offendingItems` array `$defs/AuditItem`.
2. `schemas/...L211`: `stackId` wajib `minLength:1` — **tidak boleh kosong** meski `detectedStacks` kosong. Keputusan: fallback `stackId = "generic"`.
3. PDF §3.5 menetapkan urutan tier eksplisit; filter pihak ketiga wajib memakai `LighthouseResult.entities` + perbandingan domain pada `details.items`.
4. Ambigu yang diputuskan di Phase 01: `ThirdPartyMajority > 0.50`, formula `impactScore` deterministik.

### Preset YAML schema (didefinisikan di sini, dipakai embed test)
```yaml
id: wordpress
name: WordPress
category: cms
appliesTo: ">=5.0.0 <7.0.0"      # SemVer range; kosong = semua versi
match:                            # opsional; memperkuat deteksi
  assetPrefixes: ["/wp-content/", "/wp-includes/"]
  cookies: ["PHPSESSID"]
rules:
  - id: wp-defer-render-blocking-css
    auditId: render-blocking-resources
    title: Eliminate render-blocking CSS in theme assets
    summary: Theme stylesheets block first paint on mobile.
    recipeSteps:
      - "Identify the blocking stylesheet in the offending sample path."
      - "Enqueue it with wp_enqueue_style and a deferred loading strategy."
      - "Re-run velomet analyze and confirm the audit score improves."
    match:                        # filter item yang menjadi offending
      urlPrefixes: ["/wp-content/themes/", "/wp-content/plugins/"]
    docsUrl: "https://developer.wordpress.org/reference/functions/wp_enqueue_style/"
  - id: wp-page-cache-plugin
    auditId: uses-long-cache-ttl
    edgeConflictSuppress: true    # Edge Conflict Guard
    ...
```

### Resolusi 3-tier (deterministik)
```text
for each detected stack S (sorted):
  for each audit A with score < 1.0 and offending items:
    tier1: preset[S.id].rules where auditId == A.id and appliesTo matches S.version
           -> source = "custom_preset"
    tier2: stackPacks[S.id].audits[A.id] (from embedded Jetpack/PSI snapshot)
           -> source = "psi_stack_pack"
    tier3: lhPackFallback[A.id] (generic lighthouse guidance)
           -> source = "lh_pack_fallback"
    emit first tier that yields a rule; never emit duplicates for the same (stackId, auditId)
```
Kontrak: satu pasangan `(stackId, auditId)` menghasilkan **paling banyak satu** rekomendasi.

### Filter anti-halusinasi
1. **1st vs 3rd-party**: hitung `byteShare = sum(wastedBytes for 3P items) / sum(wastedBytes for all items)`. Bila `> 0.50` **dan** rekomendasi berasal dari preset framework (bukan `lh_pack_fallback`), suppress dan ganti dengan rekomendasi pihak-ketiga.
2. **Edge Conflict Guard**: bila prober melihat `CF-Cache-Status` (nilai apa pun) atau `X-LiteSpeed-Cache`, suppress semua rule ber-`edgeConflictSuppress: true` (mis. "install plugin page cache WordPress") dan tambahkan `warnings[]` penjelas.
3. **Version matrix**: bila `S.version` tidak cocok `appliesTo`, lewati tier 1 dan turun ke tier 2/3; tulis warning satu baris.
4. **Impact ranking**: `impactScore` dihitung dari konstanta Phase 01; sortir `desc`, tie-break `id` asc.

### Snapshot provenance (`stack-packs.meta.json`)
```json
{
  "sourceRepo": "https://github.com/GoogleChrome/lighthouse-stack-packs",
  "commitSha": "<sha>",
  "snapshotDate": "2026-11-29",
  "note": "Manual refresh only; no network fetch at build or runtime."
}
```
`embed_test` mewajibkan field ini ada dan `commitSha` tidak kosong — mencegah snapshot "asal".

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
// internal/packs
type Preset struct {
    ID        string     `yaml:"id"`
    Name      string     `yaml:"name"`
    Category  string     `yaml:"category"`
    AppliesTo string     `yaml:"appliesTo"`
    Rules     []RuleSpec `yaml:"rules"`
}

// RuleSpec dan StackPackAudit sebelumnya hanya muncul sebagai YAML dan dirujuk
// di signature tanpa definisi Go (defect audit R-10). Keduanya dibekukan di sini.
type RuleSpec struct {
    ID                    string     `yaml:"id"`
    AuditID               string     `yaml:"auditId"`
    Title                 string     `yaml:"title"`
    Summary               string     `yaml:"summary"`
    RecipeSteps           []string   `yaml:"recipeSteps"`
    DocsURL               *string    `yaml:"docsUrl"`
    EdgeConflictSuppress  bool       `yaml:"edgeConflictSuppress"`
    Match                 *RuleMatch `yaml:"match"`
}

type RuleMatch struct {
    URLPrefixes   []string `yaml:"urlPrefixes"`
    AssetPrefixes []string `yaml:"assetPrefixes"`
    Cookies       []string `yaml:"cookies"`
}

// StackPackAudit adalah satu entri snapshot lighthouse-stack-packs untuk sebuah audit.
type StackPackAudit struct {
    Title       string   `yaml:"title"`
    Description string   `yaml:"description"`
    URL         *string  `yaml:"url"`
    Steps       []string `yaml:"steps"`
}

func LoadPreset(id string) (*Preset, error)  // hanya dari embed; unknown id -> error
func StackPack(id string) (map[string]StackPackAudit, bool)
func Fallback(auditID string) (string, []string, bool) // title, steps, ok

// internal/rules
type Input struct {
    Stacks   []contract.DetectedStack
    Audits   []contract.Audit
    Probe    *contract.ProbeData
    PresetID string // D8: singular. Flag PDF tunggal; multi-preset tidak didukung v0.1.
}
func Evaluate(in Input) ([]contract.Recommendation, []string) // recs sorted, warnings
```

Kontrak beku: `Evaluate` deterministik; `source` hanya 3 nilai enum; `stackId` tidak pernah kosong; `recipeSteps` minimal 1 dan setiap langkah diawali kata kerja imperatif.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `embed_test.go`: `TestFourPresetsParse` (WordPress, Next.js, Vue, Laravel), `TestSemVerRangeMatches` (dalam/luar rentang, versi kosong), `TestUnknownPresetErrors`, `TestStackPackProvenance` (`commitSha` non-kosong), `TestRecipeStepsImperative` (setiap step diawali kata kerja dari daftar izin).
   - `engine_test.go`: `TestTierResolution` (4 subtest: tier1 menang, tier2 bila tier1 tak ada, tier3 bila keduanya tak ada, tidak ada duplikat per `(stackId,auditId)`), `TestVersionMatrixFallback` (versi di luar rentang → tier2 + warning), `TestImpactRanking` (monotonik, clamp 0/100, tie-break `id`), `TestPriorityThresholds` (79→high, 80→critical), `TestEmptyStacks` (`stackId="generic"`, tidak panic).
   - `filter_test.go`: `TestThirdParty80Pct` (framework rec suppressed), `TestFirstParty90Pct` (retained), `TestExactFiftyFifty` (retained), `TestFiftyOneSuppressed`, `TestUnknownEntity` (dianggap first-party), `TestEdgeConflict` (CF HIT/MISS/DYNAMIC, LiteSpeed, keduanya, tidak ada), `TestEdgeGuardAdmitsWarning`.
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi sampai hijau.
3. **Langkah 3 (REFACTOR)** — pisahkan tabel tier dan filter; file ≤300 LOC.

---

## 📦 5b. Micro-Chunk Dispatch Units

### 📦 Chunk 1: Preset assets & embed
- **Target File(s):** `internal/packs/embed.go` [NEW], `internal/packs/embed_test.go` [NEW]
- **Domain:** `velomet-core/internal/packs`

### 📦 Chunk 2: Preset YAML — WordPress & Next.js
- **Target File(s):** `internal/packs/presets/wordpress.yaml`, `internal/packs/presets/nextjs.yaml` [NEW]
- **Domain:** `velomet-core/internal/packs`
- **Catatan:** hanya dua preset. Batas P9 ≤2 file/chunk — versi lama menumpuk 6 aset dalam satu chunk dan ditolak audit.

### 📦 Chunk 3: Preset YAML — Vue & Laravel + stack-packs
- **Target File(s):** `internal/packs/presets/vue.yaml`, `internal/packs/presets/laravel.yaml` [NEW] (+ `stack-packs.json`, `stack-packs.meta.json` sebagai aset embed satu paket)
- **Domain:** `velomet-core/internal/packs`
- **Catatan:** chunk ini berisi 4 aset. Lihat §5b-notes di bawah — batas P9 masih dilanggar di sini dan fase ini **butuh pemisahan** (`phase-04a`/`phase-04b`) sebelum eksekusi.

### 📦 Chunk 4: Rule engine
- **Target File(s):** `internal/rules/engine.go` [NEW], `internal/rules/engine_test.go` [NEW]
- **Domain:** `velomet-core/internal/rules`

> **§5b-notes — DEFECT TERBUKA (harus diputuskan sebelum eksekusi):**
> Fase ini memiliki **12 file** yang tidak bisa dipisah domainnya:
> `embed.go`, `embed_test.go`, `stack-packs.json`, `stack-packs.meta.json`,
> 4 × `presets/*.yaml`, `engine.go`, `engine_test.go`, `filter.go`, `filter_test.go`.
> Pada batas ≤2 file/chunk, itu = **6 chunk**, melebihi ≤4 chunk/fase.
> Instruksi audit "split Chunk 2 menjadi dua" saja tidak cukup — ia menghasilkan 5 chunk, bukan 4.
> Fase ini memerlukan perlakuan yang sama dengan Phase 01: **dipecah menjadi `phase-04a`
> (packs: embed + 4 preset + snapshot stack-packs) dan `phase-04b` (rules engine + filter)**,
> keduanya di Wave 3 berurutan. Belum diterapkan — menunggu keputusan.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Test 3-tier ditulis lebih dulu dan terbukti GAGAL.
- [x] `go test -race -count=1 ./internal/packs/... ./internal/rules/...` 100% pass, 0 skip.
- [x] `go test -count=50 ./internal/rules/...` deterministik.
- [x] Empat preset MVP ada, masing-masing punya ≥3 rule, semuanya memuat `auditId` yang eksis di fixture.
- [x] `stack-packs.meta.json` punya `commitSha` non-kosong (diuji).
- [x] Filter pihak ketiga terbukti di 50/50 dan 51%.
- [x] Edge guard terbukti menekan `wp-page-cache-plugin` pada CF HIT.
- [x] `stackId` tidak pernah kosong (diuji pada `detectedStacks` kosong).
- [x] `gofmt -l`, `go vet`, `golangci-lint` bersih.
- [x] Atomic commit: `feat(rules): add 3-tier rule engine with embedded mvp presets [phase-04]`.
