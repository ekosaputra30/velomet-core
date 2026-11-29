# Phase 01: Foundation & Contract Freeze

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `go.mod`, `go.sum`, `internal/contract/report.go`, `internal/contract/psiraw.go`, `internal/contract/probe.go`, `internal/contract/constants.go`, `internal/contract/errors.go`, `internal/contract/report_test.go`, `cmd/velomet/main.go`, `cmd/velomet/version.go`
**Parallel Wave:** Wave 1 (blocking — semua wave lain menunggu)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** 🟡 Ready
**Completed Date:** –
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Membekukan seluruh kontrak lintas-paket sehingga Wave 2 dapat berjalan paralel tanpa risiko merge conflict. Keluaran fase ini adalah kode yang **belum berperilaku** (tipe + error + konstanta + skeleton CLI) tetapi sudah **lolos build dan conformance test**.

- **In-Scope**:
  - [ ] `go.mod` ditulis ulang: module path `github.com/ekosaputra30/velomet-core` (per PDF header; mengalahkan `module velomet-core` di disk), `go 1.23`, hapus `github.com/spf13/cobra` + `modernc.org/sqlite`, tambah `golang.org/x/net` + `gopkg.in/yaml.v3`.
  - [ ] `internal/contract/report.go`: seluruh tipe keluaran, 1:1 dengan `schemas/engine-report.v1.schema.json`.
  - [ ] `internal/contract/psiraw.go`: subset DTO raw PSI v5 yang benar-benar dipakai.
  - [ ] `internal/contract/probe.go`: `ProbeData`, `ProbeSignals`.
  - [ ] `internal/contract/constants.go`: threshold + formula beku.
  - [ ] `internal/contract/errors.go`: taksonomi error + mapping exit code.
  - [ ] `cmd/velomet/main.go` + `version.go`: entrypoint + banner, flag parsing stdlib.
  - [ ] `internal/server/` dihapus (kosong, sisa go.mod lama).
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
| Confidence tier deteksi | `0.95` explicit header · `0.85` strong marker · `0.70` asset URL · `0.50` weak/ambiguous · `1.00` preset override | PDF §3.3 menyebut rentang 0–1 tanpa tabel |
| Prober `MaxHTMLBytes` | `131072` (128 KB) | PDF §3.2 |
| Prober `Timeout` | `5s` | PDF §3.2 |
| PSI `MaxAttempts` | `3` | PDF §3.1 "jitter untuk 429/500" tanpa angka |
| PSI `BaseBackoff` / `MaxBackoff` | `300ms` / `8s` | Diputuskan |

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

```go
// internal/contract/report.go — FRENCH-FROZEN after this phase.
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

type CategoryScore struct {
    Score *int   `json:"score"` // nil -> null, grade "N/A"
    Grade string `json:"grade"` // A|B|C|D|F|N/A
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
    Degraded     bool
    DegradedWhy  string
}
```

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)** — tulis `internal/contract/report_test.go`:
   - `TestEngineReportConformsToSchema`: marshal `goldenReport()` lalu validasi terhadap `schemas/engine-report.v1.schema.json` dengan validator in-process. Harus GAGAL karena tipe belum ada.
   - `TestNoNilSlices`: marshal report kosong → assert `"detectedStacks":[]` bukan `null`, untuk 4 slice array.
   - `TestDisallowUnknownFields`: decode JSON dengan key ekstra → harus error.
   - `TestGradeThresholds`: tabel 8 kasus batas grade (90, 89, 75, 74, 50, 49, 25, 24, nil).
   - `TestExitCodeMapping`: `CodeProberDegraded` → 0; 6 kode `E_*` → 2; assert tidak ada kode yang memetakan ke 1.
   - Jalankan `go test ./internal/contract/...` → GAGAL.
2. **Langkah 2 (GREEN)** — implementasikan `report.go`, `psiraw.go`, `probe.go`, `constants.go`, `errors.go`, `main.go`, `version.go` secara minimal sampai hijau.
3. **Langkah 3 (REFACTOR)** — pecah file >300 LOC; jalankan `gofmt -l .` harus kosong; pastikan tidak ada `time.Now()` atau `os.Getenv` di `internal/contract/`.

---

## 📦 5b. Micro-Chunk Dispatch Units

### 📦 Chunk 1: Dependency & module reset
- **Target File(s):** `go.mod` [MODIFIED], `go.sum` [MODIFIED], `internal/server/` [DELETED]
- **Domain:** `velomet-core/build`
- **Scope Boundary:** set module path `github.com/ekosaputra30/velomet-core`, hapus 2 require, set `go 1.23`, tambah 2 require, `go mod tidy`; hapus direktori kosong.

### 📦 Chunk 2: Report contract
- **Target File(s):** `internal/contract/report.go` [NEW], `internal/contract/report_test.go` [NEW]
- **Domain:** `velomet-core/internal/contract`
- **Scope Boundary:** 1 file + 1 test; hanya tipe + grade.

### 📦 Chunk 3: Frozen DTOs, constants, errors
- **Target File(s):** `internal/contract/psiraw.go`, `internal/contract/probe.go`, `internal/contract/constants.go`, `internal/contract/errors.go` [NEW], `internal/contract/contract_test.go` [NEW]
- **Domain:** `velomet-core/internal/contract`
- **Scope Boundary:** 4 file sumber kecil + 1 test; tidak ada logika I/O.

### 📦 Chunk 4: CLI skeleton
- **Target File(s):** `cmd/velomet/main.go`, `cmd/velomet/version.go` [NEW], `cmd/velomet/version_test.go` [NEW]
- **Domain:** `velomet-core/cmd`
- **Scope Boundary:** entrypoint + banner + `analyze` stub `E_NOT_IMPLEMENTED`.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [ ] `TestEngineReportConformsToSchema` ditulis lebih dulu dan terbukti GAGAL (TDD RED).
- [ ] `go build ./...` hijau dengan `CGO_ENABLED=0`.
- [ ] `go test ./internal/contract/... ./cmd/...` 100% pass, 0 skip.
- [ ] `go list -m -f '{{if not .Indirect}}{{.Path}}{{end}}' all` hanya memuat `golang.org/x/net` dan `gopkg.in/yaml.v3`.
- [ ] `gofmt -l .` kosong; `go vet ./...` bersih; `golangci-lint run` 0 issue.
- [ ] `grep -rn "time.Now()\|os.Getenv" internal/contract/` → 0 hasil.
- [ ] Tidak ada file yang disentuh di luar batas air-gapped fase ini.
- [ ] Atomic commit lokal: `feat(contract): freeze engine report and PSI DTOs [phase-01]` dengan trailer `Phase: phase-01`.
- [ ] `index.md` diperbarui ke Phase 01 ✅ Done + hash commit.
