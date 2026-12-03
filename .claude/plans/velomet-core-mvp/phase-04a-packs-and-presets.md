# Phase 04a: Packs, Presets & Stack-Pack Snapshot

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/packs/embed.go`, `internal/packs/embed_test.go`, `internal/packs/presets/wordpress.yaml`, `internal/packs/presets/nextjs.yaml`, `internal/packs/presets/vue.yaml`, `internal/packs/presets/laravel.yaml`, `internal/packs/stack-packs.json`, `internal/packs/stack-packs.meta.json`
**Parallel Wave:** Wave 3a (butuh Phase 02 dan Phase 03 selesai; mendahului Phase 04b secara berurutan)
**Author:** Daan Soedirman (architect, Divisi 1) & Anke van der Meer
**Authoring CLI:** `claude`
**Status:** ✅ Done (`b1181c9`)
**Completed Date:** 2026-12-03 (UTC+8)
**Created:** 2026-11-29 (UTC+8)
**Duration:** –

> **Catatan revisi G1/G3 (2026-11-29).** Fase ini adalah paruh **packs** dari pemisahan `phase-04`
> lama. Audit Bram (`docs/audit/hg1b-bram-audit.md`, G1) menetapkan `phase-04` melanggar P9
> (6 chunk; satu chunk memuat 4 file) dan harus dipecah seperti preseden Wave 1 (D11).
> `phase-04` lama kini **SUPERSEDED** → lihat `phase-04a` (ini, packs) + `phase-04b` (rules + filter).
> Air-gap dipertahankan: fase ini memiliki domain tunggal `internal/packs/*`.

---

## 🎯 1. Objective & Scope

Menyediakan seluruh aset data yang di-embed ke binary: 4 preset YAML MVP, snapshot
`lighthouse-stack-packs`, dan provenance-nya, serta aksesor Go untuk memuatnya dari embed saja
(nol fetch jaringan di build maupun runtime).

- **In-Scope**:
  - [ ] `internal/packs/embed.go`: `//go:embed` preset + stack-packs; aksesor `LoadPreset`, `StackPack`, `Fallback`.
  - [ ] 4 preset YAML MVP: WordPress, Next.js, Vue/Vite, Laravel.
  - [ ] `stack-packs.json` (snapshot) + `stack-packs.meta.json` (provenance: repo, commitSha, snapshotDate).
- **Out-of-Scope**:
  - Rule engine 3-tier, impact ranking, filter 1st-vs-3rd-party, Edge Conflict Guard — semuanya **Phase 04b** (`internal/rules/*`).
  - Preset Astro & CodeIgniter (PDF §5, deferred v0.2+).

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `schemas/engine-report.v1.schema.json` L192–236: `Recommendation.source` enum `custom_preset|psi_stack_pack|lh_pack_fallback`; preset menghasilkan tier-1 (`custom_preset`), snapshot stack-packs menghasilkan tier-2 (`psi_stack_pack`). Konsumen keduanya adalah Phase 04b.
2. `//go:embed` menolak pola ber-`..`; semua aset WAJIB berada di dalam `internal/packs/` (mirror pola Phase 01b untuk schema).
3. Snapshot stack-packs adalah **manual refresh only** — tidak ada network fetch di build maupun runtime (OPSEC §10).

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
    match:
      urlPrefixes: ["/wp-content/themes/", "/wp-content/plugins/"]
    docsUrl: "https://developer.wordpress.org/reference/functions/wp_enqueue_style/"
  - id: wp-page-cache-plugin
    auditId: uses-long-cache-ttl
    edgeConflictSuppress: true    # dikonsumsi Edge Conflict Guard di Phase 04b
    ...
```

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
 velomet · packs
 presets[4] + stack-packs snapshot (embed-only, no network)
```

#### 2. Tampilan Terminal Output Eksekusi Realistis
```text
$ go test -v -run TestFourPresetsParse ./internal/packs/...
=== RUN   TestFourPresetsParse/wordpress
=== RUN   TestFourPresetsParse/nextjs
=== RUN   TestFourPresetsParse/vue
=== RUN   TestFourPresetsParse/laravel
--- PASS: TestFourPresetsParse
=== RUN   TestStackPackProvenance
--- PASS: TestStackPackProvenance (commitSha non-empty)
PASS
ok  	velomet-core/internal/packs	0.006s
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

// RuleSpec dan StackPackAudit dibekukan di sini (defect audit R-10):
// sebelumnya hanya muncul sebagai YAML tanpa definisi Go.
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

type StackPackAudit struct {
    Title       string   `yaml:"title"`
    Description string   `yaml:"description"`
    URL         *string  `yaml:"url"`
    Steps       []string `yaml:"steps"`
}

func LoadPreset(id string) (*Preset, error)  // hanya dari embed; unknown id -> error
func StackPack(id string) (map[string]StackPackAudit, bool)
func Fallback(auditID string) (string, []string, bool) // title, steps, ok
```

Kontrak beku: aksesor hanya membaca dari embed; `LoadPreset` untuk id tak dikenal mengembalikan error (tidak panic). Tipe `RuleSpec`/`RuleMatch`/`StackPackAudit`/`Preset` dikonsumsi Phase 04b tanpa modifikasi.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)** — `embed_test.go`:
   - `TestFourPresetsParse` (WordPress, Next.js, Vue, Laravel semua parse).
   - `TestSemVerRangeMatches` (dalam/luar rentang, versi kosong).
   - `TestUnknownPresetErrors` (id tak dikenal → error).
   - `TestStackPackProvenance` (`commitSha` non-kosong).
   - `TestRecipeStepsImperative` (setiap step diawali kata kerja dari daftar izin).
   - `TestEmbedOnly` (tidak ada akses filesystem di luar embed).
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi sampai hijau.
3. **Langkah 3 (REFACTOR)** — file ≤300 LOC.

---

## 📦 5b. Micro-Chunk Dispatch Units

> Batas P9: ≤4 chunk/fase, ≤2 file/chunk, 1 domain/chunk. Domain tunggal fase ini: `internal/packs`.
> Aset data dipisah per chunk mengikuti preseden Phase 01b (schema embed) dan ruling audit Bram (G1).

### 📦 Chunk 1: Embed loader
- **Target File(s):** `internal/packs/embed.go` [NEW], `internal/packs/embed_test.go` [NEW]
- **Domain:** `velomet-core/internal/packs`
- **Scope Boundary:** `//go:embed` + aksesor `LoadPreset`/`StackPack`/`Fallback`; seluruh test §5.

### 📦 Chunk 2: Preset YAML — WordPress & Next.js
- **Target File(s):** `internal/packs/presets/wordpress.yaml` [NEW], `internal/packs/presets/nextjs.yaml` [NEW]
- **Domain:** `velomet-core/internal/packs`

### 📦 Chunk 3: Preset YAML — Vue & Laravel
- **Target File(s):** `internal/packs/presets/vue.yaml` [NEW], `internal/packs/presets/laravel.yaml` [NEW]
- **Domain:** `velomet-core/internal/packs`

### 📦 Chunk 4: Stack-packs snapshot & provenance
- **Target File(s):** `internal/packs/stack-packs.json` [NEW], `internal/packs/stack-packs.meta.json` [NEW]
- **Domain:** `velomet-core/internal/packs`
- **Scope Boundary:** snapshot + metadata provenance; `commitSha` wajib non-kosong (diuji di Chunk 1).

**Verifikasi P9:** 4 chunk, 2 file/chunk, 1 domain. ✅

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] `embed_test.go` ditulis lebih dulu dan terbukti GAGAL (TDD RED).
- [x] `go test -race -count=1 ./internal/packs/...` 100% pass, 0 skip.
- [x] Empat preset MVP ada, masing-masing punya ≥3 rule, semuanya memuat `auditId` yang eksis di fixture Phase 03.
- [x] `stack-packs.meta.json` punya `commitSha` non-kosong (diuji).
- [x] Tidak ada akses jaringan/filesystem di luar embed.
- [x] `gofmt -l`, `go vet` bersih. — `golangci-lint` TIDAK dieksekusi di host ini (binary absen); gate itu milik CI runner (preseden Wave 1c Group B). Bukan PASS palsu.
- [x] Atomic commit: `feat(packs): add embed-only presets and lighthouse stack-pack snapshot [phase-04a]` (`b1181c9`; judul sedikit berbeda dari draf rencana, tag fase tetap).
