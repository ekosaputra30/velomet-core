# Phase 05: Output Formatters (json / pretty / markdown)

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/formatter/json.go`, `internal/formatter/pretty.go`, `internal/formatter/markdown.go`, `internal/formatter/json_test.go`, `internal/formatter/pretty_test.go`, `internal/formatter/markdown_test.go`
**Parallel Wave:** Wave 2C (paralel dengan 2A dan 2B — hanya bergantung pada `contract/report.go`)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** ✅ Done (`a492303`)
**Completed Date:** 2026-12-03 (UTC+8)
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Menyajikan `EngineReport` dalam tiga format tanpa mengubah isi. Fase ini bisa paralel dengan Phase 02/03 karena hanya mengonsumsi tipe beku dari Phase 01 dan fixture statis.

- **In-Scope**:
  - [x] `json.go`: satu baris JSON, valid terhadap schema, nol noise.
  - [x] `pretty.go`: tabel terminal ASCII, tanpa box-drawing, byte-identik saat NO_COLOR.
  - [x] `markdown.go`: laporan md dengan recipe penuh (langkah lengkap, bukan dipotong).
- **Out-of-Scope**:
  - Penentuan isi report (Phase 06).
  - Warna ANSI/SGR: MVP **tidak mengimplementasikan warna** (keputusan: menghindari divergensi byte; grade/priority dibawa teks). Ini menyederhanakan invariant NO_COLOR menjadi no-op yang tetap diuji.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `schemas/engine-report.v1.schema.json` `additionalProperties:false` → `json.go` tidak boleh menambah `_meta` atau field pembantu apa pun di output.
2. Keputusan D4: exit 1 tidak pernah dipancarkan, jadi `pretty.go` **tidak** mencetak baris berbasis threshold; baris `RESULT` hanya varian "score gate not set".
3. Keputusan D3: nama preset tidak ada di JSON; `pretty.go` menampilkan `preset <id> (manual)` dengan menurunkan id dari `detectedStacks` ber-`source=manual_override`, dan menampilkan `auto` bila tidak ada.
4. Determinisme: formatter tidak boleh menyortir ulang — urutan sudah dijamin Phase 03/04. Formatter hanya membaca.
5. Non-nil slice: `nil` slice dicetak `[]` oleh encoder karena Phase 01 menjamin inisialisasi.

### Kunci perilaku
| Aspek | Aturan |
|---|---|
| JSON | `json.Encoder` dengan `SetEscapeHTML(false)`, satu `Encode` (bukan `MarshalIndent`), diakhiri `\n` |
| Pretty lebar | 76 kolom hard wrap; kolom dipisah 2 spasi; tidak ada karakter > U+007F |
| Pretty urutan | `url`, `final`, `strategy`/`preset`, `fetched`/`duration`, `psi`/`lighthouse`/`schema`, lalu DETECTED STACKS, SCORE, CORE WEB VITALS, FIELD DATA (bila `available`), RECOMMENDATIONS, WARNINGS (bila ada), RESULT |
| Null handling | metrik nil dicetak `–` (en dash diganti `-` karena ASCII-only: cetak `n/a`) |
| Markdown | H1 judul, H2 per seksi, tabel GFM, recipe sebagai numbered list penuh |
| Selalu | nol output ke stderr dari paket ini; pemanggil (Phase 06) yang mengarahkan |

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge
```text
 velomet · format
 pretty | json | md
```

#### 2. Tampilan Terminal Output Eksekusi Realistis
```text
$ go test -v -run TestNoColor ./internal/formatter/...
=== RUN   TestNoColorByteIdentity
--- PASS: TestNoColorByteIdentity (0.00s)
    colored==plain: true (MVP emits no SGR at all)
=== RUN   TestGoldenPretty
--- PASS: TestGoldenPretty (0.00s)
=== RUN   TestJSONSingleLine
--- PASS: TestJSONSingleLine (0.00s)
    lines: 1  schema_valid: true

$ go test -count=50 ./internal/formatter/...
ok  	velomet-core/internal/formatter	0.481s
```

Contoh keluaran `--format md` (potongan):
```markdown
# Velomet Report — https://example.com

| Field | Value |
|---|---|
| Strategy | mobile |
| Preset | wordpress (manual) |
| Schema | 1.0.0 |

## Detected Stacks
| Stack | Category | Confidence | Source |
|---|---|---|---|
| wordpress | cms | 1.00 | manual_override |
| php | backend | 0.72 | http_header |

## Recommendations

### 1. Eliminate render-blocking CSS in theme assets
- Priority: critical · Impact: 92 · Source: custom_preset
- Sample: `/wp-content/themes/storefront/style.css` — 1,240 ms, 84.2 KB

1. Identify the blocking stylesheet in the offending sample path.
2. Enqueue it with `wp_enqueue_style` and a deferred loading strategy.
3. Re-run `velomet analyze` and confirm the audit score improves.
```

---

## 📋 4. Technical Contracts & Data Schemas

```go
package formatter

type Format string
const (
    FormatPretty Format = "pretty"
    FormatJSON   Format = "json"
    FormatMarkdown Format = "md"
)

// Write tidak pernah menulis ke stderr dan tidak pernah mengembalikan error
// selain kegagalan writer.
func Write(w io.Writer, f Format, r contract.EngineReport) error
```

Kontrak beku: `Write` deterministik; `Format` tak dikenal → error sebelum menulis apa pun; `Write` dengan `FormatJSON` menghasilkan tepat satu baris + `\n`.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `json_test.go`: `TestJSONSingleLine`, `TestJSONValidatesAgainstSchema` (validator in-process), `TestJSONNoHTMLEscape` (`<` tidak menjadi `<`), `TestJSONEmptySlicesAsArrays`, `TestGoldenJSON` (scrub `fetchedAt`, `analysisDurationMs`).
   - `pretty_test.go`: `TestGoldenPretty`, `TestNoColorByteIdentity` (MVP tidak memancarkan SGR; environment `NO_COLOR`, `TERM`, `CLICOLOR` divariasikan → byte identik), `TestASCIIOnly` (assert semua byte < 0x80), `TestWidth76` (tidak ada baris >76), `TestNullMetricsPrinted` (`n/a`), `TestPresetDerivedFromManualOverride`, `TestPresetAutoWhenAbsent`, `TestResultLineStatesExitOutcome`.
   - `markdown_test.go`: `TestGoldenMarkdown`, `TestRecipeFullSteps` (semua langkah muncul, bukan dipotong), `TestGFTablesWellFormed`.
   - `TestDeterminism` di ketiga format dengan `-count=50`.
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi sampai hijau menggunakan golden **milik fase ini**: `internal/formatter/testdata/report_wordpress.golden.json`. Fase ini **tidak memiliki** dan **tidak pernah menulis** `internal/test/fixtures/engine_report_wordpress.json` — path itu milik Phase 06 eksklusif (D7). Versi lama menyebut fixture "dipakai ulang Phase 06", yang justru merupakan klaim artefak bersama yang dilarang D7.
3. **Langkah 3 (REFACTOR)** — pisahkan helper padding kolom; file ≤300 LOC; golden di `internal/formatter/testdata/`.

---

## 📦 5b. Micro-Chunk Dispatch Units

### 📦 Chunk 1: JSON formatter + golden
- **Target File(s):** `internal/formatter/json.go` [NEW], `internal/formatter/json_test.go` [NEW], `internal/formatter/testdata/report_wordpress.golden.json` [NEW]
- **Domain:** `velomet-core/internal/formatter`
- **Scope Boundary:** `testdata/` dimiliki fase ini (D7). Tidak ada penulisan ke `internal/test/fixtures/`.

### 📦 Chunk 2: Pretty formatter
- **Target File(s):** `internal/formatter/pretty.go` [NEW], `internal/formatter/pretty_test.go` [NEW]
- **Domain:** `velomet-core/internal/formatter`

### 📦 Chunk 3: Markdown formatter
- **Target File(s):** `internal/formatter/markdown.go` [NEW], `internal/formatter/markdown_test.go` [NEW]
- **Domain:** `velomet-core/internal/formatter`

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Golden test ditulis lebih dulu dan terbukti GAGAL.
- [x] `go test -race -count=1 ./internal/formatter/...` 100% pass, 0 skip.
- [x] `go test -count=50 ./internal/formatter/...` byte-identical untuk ketiga format.
- [x] `TestASCIIOnly` membuktikan tidak ada byte ≥ 0x80 pada pretty.
- [x] `TestJSONValidatesAgainstSchema` hijau.
- [x] `TestNoColorByteIdentity` hijau di `NO_COLOR`, `TERM=dumb`, `CLICOLOR=0`, dan non-TTY.
- [x] Golden files di-commit pada `internal/formatter/testdata/`.
- [x] `gofmt -l`, `go vet`, `golangci-lint` bersih.
- [x] Atomic commit: `feat(format): add json, pretty and markdown report writers [phase-05]`.
