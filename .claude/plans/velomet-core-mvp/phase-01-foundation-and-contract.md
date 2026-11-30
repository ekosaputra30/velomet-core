# Phase 01: Foundation & Contract Freeze

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `go.mod`, `go.sum`, `internal/contract/report.go`, `internal/contract/report_test.go`, `internal/contract/contract_test.go`, `internal/contract/psiraw.go`, `internal/contract/probe.go`, `internal/contract/clock.go`, `internal/contract/constants.go`, `internal/contract/errors.go`
**Parallel Wave:** Wave 1a (blocking — Wave 2 terkunci sampai Phase 01 **dan** 01b selesai)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** ✅ Done (commit `d2a9416`)
**Completed Date:** 2026-11-30 23:32 (UTC+8)
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** ~24m (4 micro-chunks + verifier + git-master)

---

## 🎯 1. Objective & Scope

Membekukan seluruh kontrak lintas-paket sehingga Wave 2 dapat berjalan paralel tanpa risiko merge conflict. Keluaran fase ini adalah kode yang **belum berperilaku** (tipe + error + konstanta + skeleton CLI) tetapi sudah **lolos build dan conformance test**.

- **In-Scope**:
  - [x] `go.mod` ditulis ulang: module path `github.com/ekosaputra30/velomet-core` (per PDF header; mengalahkan `module velomet-core` di disk), `go 1.23`, hapus `github.com/spf13/cobra` + `modernc.org/sqlite`, tambah `golang.org/x/net` + `gopkg.in/yaml.v3` + `github.com/santhosh-tekuri/jsonschema/v6` (test-only).
  - [x] `internal/contract/report.go`: seluruh tipe keluaran, 1:1 dengan `schemas/engine-report.v1.schema.json` (§4 berisi blok tipe lengkap).
  - [x] `internal/contract/psiraw.go`: subset DTO raw PSI v5 yang benar-benar dipakai.
  - [x] `internal/contract/probe.go`: `ProbeData`, `ProbeSignals`.
  - [x] `internal/contract/clock.go`: interface `Clock` — dipakai P02 dan P06, **tidak boleh** didefinisikan di wave lain.
  - [x] `internal/contract/constants.go`: threshold + formula beku.
  - [x] `internal/contract/errors.go`: taksonomi error + mapping exit code.
  - [x] `internal/server/` dihapus (kosong, sisa go.mod lama).
  - [x] **Bukan** scope fase ini: `schema.go`, salinan schema, `main.go`, `version.go`, `version_test.go` — semuanya milik [`phase-01b`](./phase-01b-contract-embed-and-cli.md). Pemisahan ini ada karena P9 menuntut ≤4 chunk/fase dan ≤2 file/chunk; kontrak inti saja sudah 4 chunk.
- **Out-of-Scope**:
  - Perilaku `analyze` (Phase 06). Fase ini hanya mendaftarkan flag, tidak mengeksekusinya — `analyze` mengembalikan `E_NOT_IMPLEMENTED` exit 2.
  - Perubahan `schemas/engine-report.v1.schema.json` (D3: schema tetap 1.0.0).
  - Penghapusan `web/` — dilakukan di Phase 06 agar blast radius git terpisah dan mudah di-revert.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline Evidence dari probe disk 2026-11-29:

1. `find . -name '*.go'` → **0 hasil**. Tidak ada kode untuk dipertahankan; tidak ada risiko regresi perilaku.
2. `go.mod` live: `module velomet-core`, `go 1.22`, `require ( modernc.org/sqlite v1.33.1; github.com/spf13/cobra v1.8.1 )` — bertentangan dengan PDF §1 (stdlib-first) dan menambah ~8 MB.
3. `schemas/engine-report.v1.schema.json` L8–19: 10 key root required; `additionalProperties: false` di root dan hampir semua objek — artinya tipe Go **wajib** memakai tag `json:"..."` tanpa `omitempty` pada field required, dan **wajib** menolak key tak dikenal saat unmarshal (gunakan `json.Decoder.DisallowUnknownFields()` di test conformance).
4. `schemas/...L260`: `CategoryScore.score` bertipe `["integer","null"]` → Go `*int`, bukan `int`. `L262` `grade` enum `A|B|C|D|F|N/A` → tipe string ber-konstanta.
5. `schemas/...L91`: `overallCategory` enum `FAST|AVERAGE|SLOW|NONE`; `FieldMetric.category` hanya `FAST|AVERAGE|SLOW` (`NONE` tidak valid di dalam `FieldMetric`).
6. `internal/server/` ada di disk tapi kosong dan hanya masuk akal bersama `serve.go` (deferred v0.2+).

### Pembekuan konstanta (`internal/contract/constants.go`)
| Konstanta | Nilai | Alasan |
|---|---|---|
| `SchemaVersion` | `"1.0.0"` | Sesuai schema, pattern `^1\.\d+\.\d+$` |
| `TopNItems` | `10` | PDF §3.4 "maks 10 per audit lengkap" |
| `ThirdPartyMajority` | `> 0.50` | Ambigu PDF "mayoritas" → diputuskan 50% eksklusif |
| Grade A | `>= 90` | Lighthouse convention |
| Grade B | `>= 75` | |
| Grade C | `>= 50` | |
| Grade D | `>= 25` | |
| Grade F | `>= 0` | |
| Grade N/A | score nil | `CategoryScore.grade = "N/A"` |
| Priority `critical` | `impactScore >= 80` | |
| Priority `high` | `>= 60` | |
| Priority `medium` | `>= 35` | |
| Priority `low` | `< 35` | |
| `impactScore` | `clamp(0,100, 40*byteShare + 40*timeShare + 20*auditScoreDeficit)` | Diputuskan; formula deterministik, input sudah dinormalisasi |
| Himpunan nilai confidence (BEKU, SSOT) | `{1.00, 0.95, 0.90, 0.85, 0.70, 0.50}` — confidence di-assign per **sinyal**, bukan satu nilai per `source`; setiap nilai di tabel detektor P03 WAJIB anggota himpunan ini. Makna acuan: `1.00` preset override · `0.95` sinyal eksplisit kuat (header/meta/asset unik) · `0.90` sinyal kuat sekunder · `0.85` marker kuat · `0.70` asset generik · `0.50` lemah/ambigu. `constants.go` meng-ekspor himpunan ini (mis. `ValidConfidence()`), dipakai guard test P03. | PDF §3.3 rentang 0–1; himpunan dinaikkan 5→6 nilai (tambah `0.90`) untuk mempertahankan gradasi kekuatan sinyal detektor — rekonsiliasi G4, lihat catatan revisi |
| Prober `MaxHTMLBytes` | `131072` (128 KB) | PDF §3.2 |
| Prober `Timeout` | `5s` | PDF §3.2 |
| PSI `MaxAttempts` | `3` | PDF §3.1 "jitter untuk 429/500" tanpa angka |
| PSI `BaseBackoff` / `MaxBackoff` | `300ms` / `8s` | Diputuskan |

> **Catatan revisi G4 (2026-11-29) — rekonsiliasi drift confidence P01↔P03.**
> Audit Bram (`docs/audit/hg1b-bram-audit.md`, G4) menemukan tabel detektor P03 memakai `0.90`
> (di luar himpunan lama) dan menempatkan `0.95`/`0.85` pada `source=asset_url` yang dulu dipatok `0.70`.
> Dipilih **Opsi A: perluas himpunan beku** menjadi `{1.00, 0.95, 0.90, 0.85, 0.70, 0.50}` dan ubah model
> dari "satu nilai per source" menjadi "nilai per sinyal, di-tag source". Alasan: nilai bertingkat meng-encode
> kekuatan sinyal yang menggerakkan KPI akurasi detektor 6/6 (§6); men-*snap* asset_url ke `0.70` datar akan
> meratakan marker kuat-unik (`/_next/static/`=0.95) dengan marker lemah dan menurunkan akurasi klasifikasi.
> `constants.go` tetap SSOT; P03 menambahkan guard test `TestConfidenceValuesInFrozenSet` agar drift tak berulang diam-diam.

### Konstanta enum tampilan (T4 — `internal/contract/constants.go`)
`Audit.ScoreDisplayMode` tetap `string`, tetapi nilainya HARUS dari himpunan beku ini.
P03 wajib menolak nilai di luar himpunan (schema L159-170 mendeklarasikan 7 nilai):
`DisplayModeNumeric`, `DisplayModeBinary`, `DisplayModeMetricSavings`,
`DisplayModeManual`, `DisplayModeInformative`, `DisplayModeNotApplicable`,
`DisplayModeError`.

### Taksonomi error (`internal/contract/errors.go`)
```go
type ReportError struct {
    Code    string `json:"code"`
    Message string `json:"message"`
}

const (
    CodeURLInvalid     = "E_URL_INVALID"
    CodeURLNotPublic   = "E_URL_NOT_PUBLIC"
    CodeSSRFBlocked    = "E_SSRF_BLOCKED"
    CodePSIRateLimit   = "E_PSI_RATE_LIMIT"
    CodePSIUpstream    = "E_PSI_UPSTREAM"
    CodePSITimeout     = "E_PSI_TIMEOUT"
    CodePSIMalformed   = "E_PSI_MALFORMED"
    CodeProberDegraded = "W_PROBER_DEGRADED" // warning, bukan error
    CodeNotImplemented = "E_NOT_IMPLEMENTED"
)
```
Exit mapping (D4): `CodeProberDegraded` → exit 0; semua `E_*` → exit 2. **Exit 1 tidak pernah dipancarkan.**

### Peta tipe ↔ schema
| Go type | Schema path |
|---|---|
| `EngineReport` | root (10 required key) |
| `Meta` | `meta` |
| `Scores` | `scores` |
| `CategoryScore` | `$defs/CategoryScore` |
| `Metrics` / `LabMetrics` / `FieldMetrics` | `metrics` / `metrics.lab` / `metrics.field` |
| `FieldMetric` | `$defs/FieldMetric` |
| `PageSummary` | `pageSummary` |
| `DetectedStack` | `detectedStacks.items` |
| `Audit` | `audits.items` |
| `AuditItem` | `$defs/AuditItem` |
| `Recommendation` | `recommendations.items` |
| `ReportError` | `errors.items` |

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge
```text
 __   __ ___  _     ___   __  __ ___  _____
 \ \ / /| __| | |   / _ \ |  \/  || __||_   _|
  \ V / | _|  | |_ | (_) || |\/| || _|   | |
   \_/  |___| |___| \___/ |_|  |_||___|  |_|
```

#### 2. Tampilan Terminal Output Eksekusi Realistis
```text
$ velomet version
 __   __ ___  _     ___   __  __ ___  _____
 \ \ / /| __| | |   / _ \ |  \/  || __||_   _|
  \ V / | _|  | |_ | (_) || |\/| || _|   | |
   \_/  |___| |___| \___/ |_|  |_||___|  |_|

version     0.1.0
commit      a41f7c9
build       2026-11-29 (linux/amd64)
go          go1.23.4
schema      1.0.0   engine-report.v1

$ velomet analyze https://example.com
velomet: error: analyze is not implemented yet (phase 06). exit 2
$ echo $?
2
```

---

## 📋 4. Technical Contracts & Data Schemas

> **Blok di bawah ini adalah SSOT.** Semua tipe yang disebut di daftar freeze `index.md` §3b WAJIB lahir di sini dengan bentuk persis seperti tertulis. Wave lain tidak boleh mengarang tipe yang belum ada di sini — bila butuh field baru, kembali ke Wave 1.

```go
// internal/contract/report.go — FROZEN after this phase.
package contract

type EngineReport struct {
    SchemaVersion   string           `json:"schemaVersion"`
    Meta            Meta             `json:"meta"`
    Scores          Scores           `json:"scores"`
    Metrics         Metrics          `json:"metrics"`
    PageSummary     PageSummary      `json:"pageSummary"`
    DetectedStacks  []DetectedStack  `json:"detectedStacks"`
    Audits          []Audit          `json:"audits"`
    Recommendations []Recommendation `json:"recommendations"`
    Warnings        []string         `json:"warnings"`
    Errors          []ReportError    `json:"errors"`
}

// Non-nil slice invariant: setiap slice HARUS diinisialisasi empty ([]T{}),
// tidak pernah nil, agar JSON menjadi [] bukan null (schema requires array).

type Meta struct {
    RequestedURL       string `json:"requestedUrl"`
    FinalURL           string `json:"finalUrl"`
    Strategy           string `json:"strategy"`            // mobile|desktop
    FetchedAt          string `json:"fetchedAt"`           // RFC3339, dari Clock
    AnalysisDurationMs int64  `json:"analysisDurationMs"`
    PSIVersion         string `json:"psiVersion"`
    LighthouseVersion  string `json:"lighthouseVersion"`
    Locale             string `json:"locale"`
    PresetMode         string `json:"presetMode"`          // auto|manual (D3: nama preset TIDAK di sini)
}

type Scores struct {
    Performance   CategoryScore  `json:"performance"`
    Accessibility *CategoryScore `json:"accessibility,omitempty"`
    BestPractices *CategoryScore `json:"bestPractices,omitempty"`
    SEO           *CategoryScore `json:"seo,omitempty"`
}

type CategoryScore struct {
    Score *int   `json:"score"` // nil -> null, grade "N/A"
    Grade string `json:"grade"` // A|B|C|D|F|N/A
}

type Metrics struct {
    Lab   LabMetrics   `json:"lab"`
    Field FieldMetrics `json:"field"`
}

type LabMetrics struct {
    FCPMs  *float64 `json:"fcpMs"`
    LCPMs  *float64 `json:"lcpMs"`
    TBTMs  *float64 `json:"tbtMs"`
    CLS    *float64 `json:"cls"`
    SIMs   *float64 `json:"siMs"`
    TTIMs  *float64 `json:"ttiMs"`
    TTFBMs *float64 `json:"ttfbMs"`
}

type FieldMetrics struct {
    Available       bool         `json:"available"`
    OriginFallback  bool         `json:"originFallback"`
    OverallCategory string       `json:"overallCategory"` // FAST|AVERAGE|SLOW|NONE
    LCP             *FieldMetric `json:"lcp,omitempty"`
    INP             *FieldMetric `json:"inp,omitempty"`
    CLS             *FieldMetric `json:"cls,omitempty"`
    FCP             *FieldMetric `json:"fcp,omitempty"`
    TTFB            *FieldMetric `json:"ttfb,omitempty"`
}

type FieldMetric struct {
    P75           float64             `json:"p75"`
    Category      string              `json:"category"` // FAST|AVERAGE|SLOW (NONE ILLEGAL here)
    Distributions []FieldDistribution `json:"distributions"`
}

type FieldDistribution struct {
    Min        float64  `json:"min"`
    Max        *float64 `json:"max,omitempty"` // T6: DIPERIKSA & BENAR — schema L279 `max` plain "number", hanya min+proportion required. JANGAN "diperbaiki".
    Proportion float64  `json:"proportion"`
}

type PageSummary struct {
    // Hanya totalBytes/requestCount/redirectCount/httpStatus yang ada di
    // pageSummary.required (schema L105). server/cdn opsional -> omitempty
    // wajib, kalau tidak pointer akan memancarkan "server":null.
    TotalBytes    int64   `json:"totalBytes"`
    RequestCount  int64   `json:"requestCount"`
    RedirectCount int64   `json:"redirectCount"`
    HTTPStatus    int64   `json:"httpStatus"`
    Server        *string `json:"server,omitempty"`
    CDN           *string `json:"cdn,omitempty"`
}

type DetectedStack struct {
    ID         string   `json:"id"`
    Name       string   `json:"name"`
    Category   string   `json:"category"` // backend|frontend|cms|edge|other
    Confidence float64  `json:"confidence"`
    Source     string   `json:"source"`   // 7 nilai enum beku
    Version    *string  `json:"version,omitempty"` // T7: optional per schema L120/L141
    Evidence   []string `json:"evidence"`          // WAJIB non-omitempty (required L120)
}

type Audit struct {
    ID               string          `json:"id"`
    Title            string          `json:"title"`
    Score            *float64        `json:"score"`
    ScoreDisplayMode string          `json:"scoreDisplayMode"` // T4: enum 7 nilai, pakai konstanta DisplayMode*
    DisplayValue     *string         `json:"displayValue,omitempty"`
    NumericValue     *float64        `json:"numericValue,omitempty"`
    NumericUnit      *string         `json:"numericUnit,omitempty"`
    MetricSavings    *MetricSavings  `json:"metricSavings,omitempty"` // T3: struct, BUKAN map
    Items            []AuditItem     `json:"items"`            // WAJIB non-omitempty (required L154)
}

// T3 — schema L174-184 mendeklarasikan metricSavings dengan additionalProperties:false
// atas tepat lima key. map[string]float64 akan memancarkan key sembarang dan
// menghasilkan JSON yang ditolak kontrak. Wajib struct.
type MetricSavings struct {
    LCP *float64 `json:"LCP,omitempty"`
    FCP *float64 `json:"FCP,omitempty"`
    CLS *float64 `json:"CLS,omitempty"`
    TBT *float64 `json:"TBT,omitempty"`
    INP *float64 `json:"INP,omitempty"`
}

// T5 — $defs/AuditItem (schema L289-297) TIDAK punya array `required`, jadi
// setiap field opsional dan WAJIB omitempty. IsThirdParty menjadi *bool agar
// tidak memancarkan `false` yang mengklaim fakta yang belum tentu diketahui.
type AuditItem struct {
    URL          *string  `json:"url,omitempty"`
    Entity       *string  `json:"entity,omitempty"`
    IsThirdParty *bool    `json:"isThirdParty,omitempty"`
    TotalBytes   *int64   `json:"totalBytes,omitempty"`
    WastedBytes  *int64   `json:"wastedBytes,omitempty"`
    WastedMs     *float64 `json:"wastedMs,omitempty"`
    NodeSelector *string  `json:"nodeSelector,omitempty"`
}

type Recommendation struct {
    ID             string      `json:"id"`
    StackID        string      `json:"stackId"`   // TIDAK PERNAH kosong; "generic" bila tak terdeteksi
    AuditID        string      `json:"auditId"`
    Priority       string      `json:"priority"`  // critical|high|medium|low
    ImpactScore    float64     `json:"impactScore"` // 0..100
    Title          string      `json:"title"`
    Summary        string      `json:"summary"`
    RecipeSteps    []string    `json:"recipeSteps"`
    CodeSnippet    *string     `json:"codeSnippet,omitempty"`
    OffendingItems []AuditItem `json:"offendingItems"`
    Source         string      `json:"source"`    // custom_preset|psi_stack_pack|lh_pack_fallback
    DocsURL        *string     `json:"docsUrl,omitempty"`
}
```

```go
// internal/contract/psiraw.go — FROZEN. T8 (BLOCKING): kelima tipe ini disebut
// di daftar freeze index.md §3b tetapi tidak pernah didefinisikan. P02 (psi.Options
// / Fetch) dan P03 (detector.Input.PSI, normalizer.Input) merujuknya dan tidak
// akan compile tanpa blok ini.
type RawPSIResponse struct {
    LighthouseResult        RawLighthouseResult   `json:"lighthouseResult"`
    LoadingExperience       *RawLoadingExperience `json:"loadingExperience"`
    OriginLoadingExperience *RawLoadingExperience `json:"originLoadingExperience"`
}

type RawLighthouseResult struct {
    Categories map[string]RawCategory `json:"categories"`
    Audits     map[string]RawAudit    `json:"audits"`
    Entities   []RawEntity            `json:"entities"`
    StackPacks []RawStackPack         `json:"stackPacks"`
}

type RawCategory struct {
    Score *float64 `json:"score"`
}

type RawStackPack struct {
    ID           string            `json:"id"`
    Title        string            `json:"title"`
    IconDataURL  string            `json:"iconDataURL"`
    Descriptions map[string]string `json:"descriptions"`
}

type RawAudit struct {
    ID               string           `json:"id"`
    Title            string           `json:"title"`
    Score            *float64         `json:"score"`
    ScoreDisplayMode *string          `json:"scoreDisplayMode"`
    DisplayValue     *string          `json:"displayValue"`
    NumericValue     *float64         `json:"numericValue"`
    NumericUnit      *string          `json:"numericUnit"`
    Details          *RawAuditDetails `json:"details"`
    MetricSavings    *MetricSavings   `json:"metricSavings"` // T3: reuse struct
}

type RawAuditDetails struct {
    Type                string         `json:"type"`
    Items               []RawAuditItem `json:"items"`
    OverallSavingsMs    float64        `json:"overallSavingsMs"`
    OverallSavingsBytes float64        `json:"overallSavingsBytes"`
}

type RawAuditItem struct {
    URL          *string  `json:"url"`
    Entity       *string  `json:"entity"`
    IsThirdParty bool     `json:"isThirdParty"`
    TotalBytes   *float64 `json:"totalBytes"`  // PSI mengirim float di sini
    WastedBytes  *float64 `json:"wastedBytes"`
    WastedMs     *float64 `json:"wastedMs"`
    NodeSelector *string  `json:"nodeSelector"`
}

type RawEntity struct {
    Name         string   `json:"name"`
    IsFirstParty bool     `json:"isFirstParty"`
    Domains      []string `json:"domains"`
}

type RawLoadingExperience struct {
    Metrics         map[string]RawMetric `json:"metrics"`
    OverallCategory string               `json:"overall_category"`
}

type RawMetric struct {
    Percentile    float64           `json:"percentile"`
    Category      string            `json:"category"`
    Distributions []RawDistribution `json:"distributions"`
}

type RawDistribution struct {
    Min        float64  `json:"min"`
    Max        *float64 `json:"max"`
    Proportion float64  `json:"proportion"`
}
```

```go
// internal/contract/clock.go — dipakai P02 (backoff) dan P06 (fetchedAt/duration).
// TIDAK ADA pemanggilan time.Now() di paket internal/* selain lewat interface ini.
type Clock interface{ Now() time.Time }
```

```go
// internal/contract/probe.go
type ProbeData struct {
    HTTPStatus   int
    Server       string
    CDN          string
    Headers      map[string]string // canonical lowercase key
    CookieNames  []string          // NAMA saja — nilai DILARANG disimpan (REQ-27)
    HTMLSnippet  string            // <= 128 KB
    AssetURLs    []string
    TTFBms       int
    Redirects    int
    TotalBytes   int               // dari Content-Length atau byte terbaca
    RequestCount int               // 1 + jumlah redirect pada rantai yang diikuti
    Degraded     bool
    DegradedWhy  string
}

// ProbeSignals adalah himpunan sinyal mentah yang diekstrak prober,
// dipisah dari ProbeData agar detector punya kontrak input yang eksplisit.
type ProbeSignals struct {
    ServerHeader   string
    PoweredBy      string
    EdgeCacheState string   // CF-Cache-Status / X-LiteSpeed-Cache / X-Vercel-Id
    GeneratorMeta  string   // <meta name="generator">
    AssetPaths     []string // /wp-content/, /_next/static/, /_astro/, /build/assets/
    CookieNames    []string
    DomMarkers     []string // data-v-*, dll
}
```

**Signalling D5 (satu mekanisme saja):** `Probe` mengembalikan `(*ProbeData, error)`. Kegagalan SSRF = error bertipe `netguard.ErrSSRF` (fatal, exit 2). Kegagalan transient = `ProbeData{Degraded: true, DegradedWhy: "..."}` dengan `err == nil`. **Tidak ada field `ErrCode` di `ProbeData`** — sinyal ganda adalah sumber bug.

**`pageSummary` producer (B5):** `TotalBytes` ← audit `total-byte-weight` (`numericValue`), `RequestCount` ← audit `network-requests` (jumlah `items`). Keduanya diisi di normalizer (P03), bukan dikarang formatter. Bila audit tidak ada, nilai `0` + warning.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)** — tulis `internal/contract/report_test.go`:
   - `TestEngineReportConformsToSchema`: marshal `goldenReport()` lalu validasi terhadap `schemas/engine-report.v1.schema.json` dengan validator in-process. Harus GAGAL karena tipe belum ada.
   - `TestNoNilSlices`: marshal report kosong → assert `"detectedStacks":[]` bukan `null`, untuk 4 slice array.
   - `TestDisallowUnknownFields`: decode JSON dengan key ekstra → harus error.
   - `TestGradeThresholds`: tabel 8 kasus batas grade (90, 89, 75, 74, 50, 49, 25, 24, nil).
   - `TestExitCodeMapping`: `CodeProberDegraded` → 0; 6 kode `E_*` → 2; assert tidak ada kode yang memetakan ke 1.
   - Jalankan `go test ./internal/contract/...` → GAGAL.
2. **Langkah 2 (GREEN)** — implementasikan `report.go`, `psiraw.go`, `probe.go`, `clock.go`, `constants.go`, `errors.go`, `schema.go`, salinan mirror `engine-report.v1.schema.json`, dan (di Phase 01b) `main.go` + `version.go`, secara minimal sampai hijau.
3. **Langkah 3 (REFACTOR)** — pecah file >300 LOC; jalankan `gofmt -l .` harus kosong; pastikan tidak ada `time.Now()` atau `os.Getenv` di `internal/contract/`.

---

## 📦 5b. Micro-Chunk Dispatch Units

> Batas P9: ≤4 chunk per fase, ≤2 file per chunk, 1 domain per chunk.
> Audit `daan-audit-2` menolak repartisi 4-chunk sebelumnya karena Chunk 2 dan Chunk 3
> sama-sama mengklaim `clock.go`, Chunk 3 menjadi 6 target, dan Chunk 4 melintasi dua domain.
> Keputusan: **Wave 1 dipecah menjadi Phase 01 + Phase 01b** (lihat `index.md` D11).
> Fase ini hanya memuat kontrak inti = tepat 4 chunk.

### 📦 Chunk 1: Dependency & module reset
- **Target File(s):** `go.mod` [MODIFIED], `go.sum` [MODIFIED] (+ hapus direktori kosong `internal/server/`)
- **Domain:** `velomet-core/build`
- **Scope Boundary:** module path `github.com/ekosaputra30/velomet-core`, hapus cobra + sqlite, set `go 1.23`, tambah 3 require, `go mod tidy`, hapus direktori kosong.

### 📦 Chunk 2: Report contract
- **Target File(s):** `internal/contract/report.go` [NEW], `internal/contract/report_test.go` [NEW]
- **Domain:** `velomet-core/internal/contract`
- **Scope Boundary:** seluruh blok tipe report §4 (EngineReport … Recommendation, MetricSavings, AuditItem).

### 📦 Chunk 3: Raw DTOs, probe & clock
- **Target File(s):** `internal/contract/psiraw.go` [NEW], `internal/contract/probe.go` [NEW], `internal/contract/clock.go` [NEW], `internal/contract/contract_test.go` [NEW]
- **Domain:** `velomet-core/internal/contract`
- **Scope Boundary:** blok T8 raw PSI + `ProbeData`/`ProbeSignals` + `Clock` + satu test. `clock.go` muncul **hanya di sini**, tidak di chunk lain.

### 📦 Chunk 4: Constants & errors
- **Target File(s):** `internal/contract/constants.go` [NEW], `internal/contract/errors.go` [NEW]
- **Domain:** `velomet-core/internal/contract`
- **Scope Boundary:** threshold beku, konstanta `DisplayMode*` (T4), taksonomi error, mapping exit code. Tanpa logika.

> `schema.go`, salinan schema, `main.go`, `version.go`, `version_test.go` sengaja **tidak** ada di sini — dimiliki `phase-01b`.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] `TestEngineReportConformsToSchema` ditulis lebih dulu dan terbukti GAGAL (TDD RED).
- [x] `go build ./...` hijau dengan `CGO_ENABLED=0`.
- [x] `go test ./internal/contract/... ./cmd/...` 100% pass, 0 skip.
- [x] `go list -m -f '{{if not .Indirect}}{{.Path}}{{end}}' all` hanya memuat `golang.org/x/net`, `gopkg.in/yaml.v3`, dan `github.com/santhosh-tekuri/jsonschema/v6` (test-only).
- [x] `gofmt -l .` kosong; `go vet ./...` bersih; `golangci-lint run` 0 issue.
- [x] `grep -rn "time.Now()\|os.Getenv" internal/contract/` → 0 hasil.
- [x] Tidak ada file yang disentuh di luar batas air-gapped fase ini.
- [x] Atomic commit lokal: `feat(contract): freeze engine report and PSI DTOs [phase-01]` dengan trailer `Phase: phase-01`.
- [x] `index.md` diperbarui ke Phase 01 ✅ Done + hash commit.
