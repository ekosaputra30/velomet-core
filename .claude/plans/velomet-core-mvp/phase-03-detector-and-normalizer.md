# Phase 03: Stack Detector & Normalizer

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/detector/detector.go`, `internal/detector/signatures.go`, `internal/detector/detector_test.go`, `internal/detector/signatures_test.go`, `internal/normalizer/normalizer.go`, `internal/normalizer/normalizer_test.go`
**Parallel Wave:** Wave 2B (paralel dengan 2A dan 2C)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** ✅ Done (`91d7915`)
**Completed Date:** 2026-12-03 (UTC+8)
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Mengubah sinyal mentah (prober) dan respons PSI menjadi model ternormalisasi yang siap dipakai rule engine. Dua paket, keduanya **murni** — nol I/O jaringan, nol pembacaan file, nol waktu sistem.

- **In-Scope**:
  - [x] `internal/detector`: multi-layer deteksi (backend/frontend/cms/edge), confidence bertingkat, `--preset` override.
  - [x] `internal/normalizer`: 7 lab metric, field (CrUX opsional), audit `details.items` top-10 dengan `metricSavings`.
- **Out-of-Scope**:
  - Pemuatan preset YAML (Phase 04) — detector menerima `presetID` sebagai string, bukan file.
  - Penyusunan rekomendasi (Phase 04).
  - Penentuan `scores` dari audit (normalizer meneruskan skor mentah; agregasi di Phase 06).

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `schemas/engine-report.v1.schema.json` L120–148: `DetectedStack` wajib punya `id`, `name`, `category`, `confidence`, `source`, `evidence`; `version` opsional (`["string","null"]`); `source` enum 7 nilai (`manual_override`, `psi_stack_pack`, `http_header`, `http_cookie`, `html_meta`, `dom_marker`, `asset_url`); `confidence` 0–1.
2. `schemas/...L127`: `category` enum `backend|frontend|cms|edge|other`. WordPress = `cms` (bukan `backend`) — diputuskan, dicatat untuk menghindari drift antar agen.
3. `schemas/...L68–81`: `metrics.lab` mewajibkan 7 key (`fcpMs`, `lcpMs`, `tbtMs`, `cls`, `siMs`, `ttiMs`, `ttfbMs`), masing-masing `["number","null"]` → Go `*float64` untuk `cls`, `*int64` untuk ms (diputuskan: semua `*float64` agar konsisten dan menghindari pembulatan dini).
4. `schemas/...L82–99`: `metrics.field` wajib punya `available`, `originFallback`, `overallCategory`; metrik individual (`lcp`,`inp`,`cls`,`fcp`,`ttfb`) opsional.
5. `schemas/...L286–299`: `AuditItem` punya 7 field opsional; `isThirdParty` boolean; semua angka `["integer","null"]`/`["number","null"]`.

### Detector: tabel sinyal & confidence
> Nilai `confidence` di tabel ini **wajib** anggota himpunan beku `constants.go` `{1.00, 0.95, 0.90, 0.85, 0.70, 0.50}` (SSOT P01). Confidence di-assign per **sinyal** (bukan per `source`), sehingga sinyal asset-URL unik (mis. `/_next/static/`) boleh `0.95` sementara asset generik `0.70` — lihat catatan revisi G4 di bawah.
| Lapis | Sinyal | Confidence | `source` |
|---|---|---|---|
| manual_override | `--preset <id>` | **1.00** | `manual_override` |
| backend | `x-powered-by: PHP/*` | 0.95 | `http_header` |
| backend | `x-powered-by: Express` | 0.90 | `http_header` |
| cms | `meta[name=generator]` mengandung `WordPress` | 0.95 | `html_meta` |
| cms | `/wp-content/` atau `/wp-includes/` di aset | 0.85 | `asset_url` |
| cms | cookie `PHPSESSID` / `ci_session` / `laravel_session` | 0.70 | `http_cookie` |
| frontend | `/_next/static/` | 0.95 | `asset_url` |
| frontend | `data-v-` attribute / `/_astro/` | 0.85 | `asset_url` |
| frontend | `/build/assets/` + cookie `laravel_session` | 0.90 | `asset_url` |
| edge | `server: cloudflare` atau `cf-ray` | 0.95 | `http_header` |
| edge | `x-vercel-id` | 0.95 | `http_header` |
| edge | `x-litespeed-cache` | 0.90 | `http_header` |

Aturan agregasi: satu stack boleh punya banyak `evidence[]`; `confidence` = maksimum dari sinyal yang cocok; daftar diurutkan deterministik (lihat §5). Deteksi dengan confidence `< 0.50` dibuang. `--preset` **tidak** menghapus deteksi lain — ia menambah entry ber-confidence 1.0 dan mengubah `meta.presetMode` menjadi `manual`.

> **Catatan revisi G4 (2026-11-29).** Sebelumnya `constants.go` memaku `asset_url = 0.70` dan tak memuat `0.90`, sehingga tabel ini drift (audit Bram G4). Rekonsiliasi: himpunan beku diperluas ke 6 nilai dan confidence menjadi per-sinyal. Nilai pada tabel tidak diubah (semua kini sah); yang ditambahkan adalah guard test `TestConfidenceValuesInFrozenSet` yang menolak nilai di luar himpunan, mencegah drift berulang.

### Normalizer
- `RawPSIResponse.LighthouseResult.Categories.<cat>.Score` (0–1) → `CategoryScore.Score` = `round(score*100)`, `Grade` dari tabel konstanta.
- `LighthouseResult.Audits[id].Score` 0–1 dipertahankan sebagai float untuk audit; `AuditItem` diekstrak dari `details.items` dengan pemetaan:
  `url`, `entity` (dari `.entity` atau matriks entities), `isThirdParty`, `totalBytes`, `wastedBytes`, `wastedMs`, `nodeSelector`.
- `metricSavings` diambil dari `audit.details.overallSavingsMs`/`overallSavingsBytes` bila ada; bila hanya `overallSavingsMs`, isi `LCP`/`FCP` sesuai `audit.id`.
- Pemotongan top-N: sortir `items` dengan urutan deterministik (Lousie: `wastedBytes` desc, `url` asc, `nodeSelector` asc) lalu ambil **10**. Ini dipotong **sebelum** append (REQ-28), bukan sesudah.
- Field data: bila `loadingExperience.metrics` kosong → `available=false`, `overallCategory="NONE"`; bila hanya `originLoadingExperience` → `available=true`, `originFallback=true`.

### `pageSummary` — siapa mengisi apa (koreksi audit)
Schema mewajibkan `totalBytes`, `requestCount`, `redirectCount`, `httpStatus` (`schemas/…:105`), tetapi sampai audit ini **tidak ada fase yang memproduksinya**. Pembagian yang mengikat:

| Field | Produsen | Sumber |
|---|---|---|
| `totalBytes` | **P03 (normalizer)** | audit `total-byte-weight`, `numericValue` (byte) → `int64` |
| `requestCount` | **P03** | `len(network-requests.details.items)`; `items` sudah memuat dokumen + redirect sebagai baris terpisah, jadi **jangan** menambah `redirectCount` lagi |
| `redirectCount` | **P03** | baris redirect di `network-requests` |
| `server`, `cdn`, `httpStatus` | **P06 (engine)** | dari `ProbeData.Server`, `.CDN`, `.HTTPStatus` — P03 tidak punya `ProbeData` |

Bila audit `total-byte-weight`/`network-requests` absen (mis. PSI error parsial): isi `0` dan tambahkan satu `warnings[]`, jangan mengarang angka. Konversi wajib eksplisit: `numericValue` bertipe `*float64`, `pageSummary` bertipe `int64`.

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge
```text
 velomet · detect + normalize
 [ backend | frontend | cms | edge ]
```

#### 2. Tampilan Terminal Output Eksekusi Realistis
```text
$ go test -v -run TestDetector /internal/detector/...
=== RUN   TestDetectWordPress
--- PASS: TestDetectWordPress (0.00s)
    cases: wordpress_cms, php_backend, cloudflare_edge, woocommerce_other
=== RUN   TestPresetOverride
--- PASS: TestPresetOverride (0.00s)
    confidence 1.00 source manual_override
=== RUN   TestConfidenceFloor
--- PASS: TestConfidenceFloor (0.00s)
    dropped: 2 stacks below 0.50
PASS
ok  	velomet-core/internal/detector	0.004s

$ go test -v -run TestNormalize ./internal/normalizer/...
=== RUN   TestNormalizeNoField
--- PASS: TestNormalizeNoField (0.00s)
    field.available=false overallCategory=NONE lab=7/7
=== RUN   TestTopNTen
--- PASS: TestTopNTen (0.00s)
    50000 items -> 10 kept
```

---

## 📋 4. Technical Contracts & Data Schemas

```go
// internal/detector
type Input struct {
    Probe    *contract.ProbeData
    PSI      *contract.RawPSIResponse // boleh nil (jalur AnalyzeFromRawPSI dengan probe saja)
    PresetID string                   // "" = auto
}
// Detect mengembalikan slice TERSORTIR dan bukan nil.
func Detect(in Input) []contract.DetectedStack

// internal/normalizer
type Input struct {
    PSI *contract.RawPSIResponse
}
type Output struct {
    Scores      contract.Scores
    Metrics     contract.Metrics
    PageSummary contract.PageSummary // httpStatus diisi Phase 06 dari prober
    Audits      []contract.Audit
    Warnings    []string
}
func Normalize(in Input) (Output, error)
```

Kontrak beku: `Detect` deterministik untuk input identik (dibuktikan `-count=50`); `Normalize` tidak pernah mengembalikan slice nil; `Audits` terurut `id` asc.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `detector_test.go`: `TestDetectWordPress` (fixture `cases/wordpress.json` → 4 stack, `wordpress.category=="cms"`), `TestDetectNextJSVercel`, `TestDetectVueVite` (`data-v-`), `TestDetectLaravel` (`/build/assets/` + `laravel_session`), `TestUnknownSite` (slice kosong, bukan nil), `TestPresetOverride` (confidence tepat 1.0, source `manual_override`, stack lain tetap ada), `TestConfidenceFloor` (0.49 dibuang, 0.50 diterima), `TestDeterministicOrder` (`-count=50` byte-identical).
   - `signatures_test.go`: setiap entri tabel cocok ke stack yang dideklarasikan, dan tidak ada pola yang cocok ke >1 stack (uji anti-tabrakan). `TestConfidenceValuesInFrozenSet`: setiap nilai `confidence` di tabel detektor adalah anggota himpunan beku `constants.go` `{1.00,0.95,0.90,0.85,0.70,0.50}` (gate anti-drift G4).
   - `normalizer_test.go`: `TestLabMetricsAllSeven`, `TestNullMetric` (audit tanpa numericValue → null, tidak 0), `TestCategoryGrade` (score 0.68 → 68/"C"), `TestNoFieldData` (`available=false`, `overallCategory=NONE`), `TestOriginFallback` (`originFallback=true`), `TestTopNTen` (50.000 item → 10), `TestItemSortTiebreak` (wastedBytes sama → url asc → nodeSelector asc), `TestAuditIDOrder`.
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi sampai hijau.
3. **Langkah 3 (REFACTOR)** — tabel signature dipisah dari logika; file ≤300 LOC.

---

## 📦 5b. Micro-Chunk Dispatch Units

### 📦 Chunk 1: Detector signatures
- **Target File(s):** `internal/detector/signatures.go` [NEW], `internal/detector/signatures_test.go` [NEW]
- **Domain:** `velomet-core/internal/detector`

### 📦 Chunk 2: Detector logic + case fixtures
- **Target File(s):** `internal/detector/detector.go` [NEW], `internal/detector/detector_test.go` [NEW], `internal/detector/cases/*.json` [NEW]
- **Domain:** `velomet-core/internal/detector`
- **Scope Boundary:** `cases/` dimiliki fase ini (tidak ada fase lain menyentuhnya). Satu file per stack: `wordpress.json`, `nextjs.json`, `vue.json`, `laravel.json`, `cloudflare-only.json`, `unknown.json`. Bentuk: `{"probe": {...ProbeData...}, "psi": {...RawPSIResponse ringkas...}, "want": [ {"id","category","minConfidence","source"} ]}` — dibaca tabel `TestDetect*` sebagai input.

### 📦 Chunk 3: Normalizer
- **Target File(s):** `internal/normalizer/normalizer.go` [NEW], `internal/normalizer/normalizer_test.go` [NEW]
- **Domain:** `velomet-core/internal/normalizer`

> Fase ini hanya 3 chunk (batas P9 = 4). Tidak ada chunk keempat karena normalizer menggabungkan metrik + audit dan memecahnya akan melanggar homogenitas domain.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Test deteksi ditulis lebih dulu dan terbukti GAGAL.
- [x] `go test -race -count=1 ./internal/detector/... ./internal/normalizer/...` 100% pass, 0 skip.
- [x] `go test -count=50 ./internal/detector/...` byte-identical (determinisme terbukti).
- [x] `wordpress.category == "cms"` diuji eksplisit.
- [x] `TestConfidenceValuesInFrozenSet` membuktikan tidak ada nilai confidence di luar himpunan beku `constants.go` (G4).
- [x] `TestTopNTen` membuktikan pemotongan sebelum append.
- [x] Tidak ada I/O jaringan/file/waktu di kedua paket (`grep -rn "os\.\|net\.\|time\.Now" internal/detector internal/normalizer` → 0 selain `time` untuk tipe).
- [x] `gofmt -l`, `go vet`, `golangci-lint` bersih.
- [x] Atomic commit: `feat(detect): add multi-layer stack detector and normalizer [phase-03]`.
