# Phase 01b: Schema Embed & CLI Skeleton

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/contract/schema.go`, `internal/contract/schema_test.go`, `internal/contract/engine-report.v1.schema.json`, `cmd/velomet/main.go`, `cmd/velomet/version.go`, `cmd/velomet/version_test.go`
**Parallel Wave:** Wave 1b (sequential setelah Phase 01; Wave 2 tetap terkunci sampai **keduanya** selesai)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** ✅ Done (`9cba8ce`)
**Completed Date:** –
**Created:** 2026-11-29 11:05 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Menutup paruh kedua Wave 1: schema yang bisa di-embed ke binary, dan kerangka CLI yang menghasilkan binary pertama yang bisa dijalankan.

**Alasan fase ini terpisah dari Phase 01** (keputusan D11, `index.md` §1): P9 membatasi ≤4 chunk per fase dan ≤2 file per chunk. Kontrak inti saja sudah menghabiskan 4 chunk. Menyatukan schema embed + CLI skeleton ke dalamnya menghasilkan 7 chunk dan melanggar aturan yang mengatur seluruh DAG. Auditor independen (`daan-audit-2`) menolak tumpukan 7-chunk dan merekomendasikan pemisahan ini. Wave 2 tetap terkunci sampai Phase 01 **dan** 01b keduanya PASS Hard Gate 3.

- **In-Scope**:
  - [x] `internal/contract/engine-report.v1.schema.json` — salinan mirror dari `schemas/`, dibuat dengan `cp`, **tidak pernah** ditulis tangan.
  - [x] `internal/contract/schema.go` — `//go:embed` salinan itu, plus aksesor `SchemaJSON() []byte`.
  - [x] `internal/contract/schema_test.go` — membuktikan salinan byte-identik dengan sumber kanonik.
  - [x] `cmd/velomet/main.go` — entrypoint, dispatch subcommand (`analyze`/`version`/`schema`), stub `analyze` → `E_NOT_IMPLEMENTED` exit 2.
  - [x] `cmd/velomet/version.go` + `version_test.go` — banner ASCII, metadata build.
- **Out-of-Scope**:
  - Logika `analyze` sebenarnya (Phase 06; P06 akan **[AMEND]** `main.go` dan `version.go`).
  - Validasi schema runtime (Phase 01 sudah memuat validator test-only).
  - Warna ANSI (MVP tidak memancarkan SGR).

---

## 🏛️ 2. Architectural Design & Implementation Detail

1. **`//go:embed` tidak boleh mengandung `..`.** Pola embed di-resolve relatif terhadap direktori paket, dan segmen `..` ditolak compiler. Karena itu `schemas/engine-report.v1.schema.json` di root repo **tidak bisa** di-embed langsung dari `internal/contract/`. Salinan mirror di dalam paket adalah satu-satunya jalan yang legal.
2. **Drift adalah risiko utama.** Dua salinan schema bisa menyimpang. Mitigasi: `schema_test.go` membaca `../../schemas/engine-report.v1.schema.json` lewat `os.ReadFile` (path filesystem biasa, bukan embed) dan membandingkan byte demi byte dengan hasil embed. Bila tidak identik, test GAGAL dengan pesan yang menyuruh menjalankan ulang `cp`.
3. **CLI memakai `flag` stdlib** (D1), bukan cobra. Subcommand dipilih dari `os.Args[1]` secara eksplisit.
4. **`analyze` masih stub.** Phase 06 yang menyambungkannya. Stub ini mengembalikan `E_NOT_IMPLEMENTED` dengan exit 2 supaya binary tidak pernah tampak "berhasil" padahal belum melakukan apa pun.
5. **Banner ASCII 7-bit, ≤8 baris, tanpa box-drawing** — konsisten dengan invarian terminal Phase 05.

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

version     0.1.0-dev
commit      unknown
build       2026-11-29 (linux/amd64)
go          go1.23.4
schema      1.0.0   engine-report.v1

$ velomet schema | head -c 60
{"$schema":"https://json-schema.org/draft/2020-12/schema",
$ echo $?
0

$ velomet analyze https://example.com
velomet: error: analyze is not implemented yet (phase 06).
$ echo $?
2

$ velomet bogus
velomet: error: unknown command "bogus". Available: analyze, version, schema.
$ echo $?
2
```

---

## 📋 4. Technical Contracts & Data Schemas

```go
// internal/contract/schema.go
package contract

import _ "embed"

// Salinan mirror berada DI DALAM paket karena //go:embed menolak pola yang
// mengandung "..". schema_test.go menjaga kesetiaan byte dengan sumber kanonik.
//
//go:embed engine-report.v1.schema.json
var schemaJSON []byte

// SchemaJSON mengembalikan salinan schema untuk `velomet schema`.
// Pemanggil tidak boleh memodifikasi slice yang dikembalikan.
func SchemaJSON() []byte { return schemaJSON }
```

```go
// cmd/velomet/main.go — Phase 01b menulis ini; Phase 06 [AMEND] menggantinya.
func main() { os.Exit(runVersion(os.Args[1:])) }
// dispatch:
//   "" | "version"      -> version
//   "schema"            -> contract.SchemaJSON() ke stdout
//   "analyze"           -> E_NOT_IMPLEMENTED, exit 2
//   lainnya             -> unknown command, exit 2
```

```go
// internal/contract/schema_test.go — kontrak anti-drift
func TestSchemaMirrorMatchesCanonical(t *testing.T) {
    // baca ../../schemas/engine-report.v1.schema.json via os.ReadFile
    // bandingkan dengan SchemaJSON(); bila beda -> t.Fatalf dengan instruksi `cp`
}
```

**Kontrak beku:** `SchemaJSON()` mengembalikan `[]byte` non-nil; `velomet schema` menulis byte itu **apa adanya** ke stdout tanpa wrapping, tanpa tambahan `\n`; exit code hanya 0 atau 2.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `internal/contract/schema_test.go`: `TestSchemaMirrorMatchesCanonical` (byte-identik), `TestSchemaIsValidJSON` (unmarshal ke `map[string]any`), `TestSchemaRootRequiresTenKeys` (10 key required hadir). Harus GAGAL karena `schemaJSON` belum ada.
   - `cmd/velomet/version_test.go`: `TestBannerIsASCIIOnly` (semua byte < 0x80), `TestVersionMetadataComplete` (5 baris metadata), `TestSchemaSubcommandEmitsEmbeddedBytes` (stdout == `contract.SchemaJSON()`), `TestUnknownCommandExitTwo`, `TestAnalyzeStubExitTwo`.
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — `cp schemas/engine-report.v1.schema.json internal/contract/`, implementasikan `schema.go`, `main.go`, `version.go`.
3. **Langkah 3 (REFACTOR)** — file ≤300 LOC; tidak ada `time.Now()` atau `os.Getenv` di `internal/contract/`.

---

## 📦 5b. Micro-Chunk Dispatch Units

### 📦 Chunk 1: Schema embed + mirror
- **Target File(s):** `internal/contract/schema.go` [NEW], `internal/contract/engine-report.v1.schema.json` [NEW]
- **Domain:** `velomet-core/internal/contract`
- **Scope Boundary:** embed + salinan. Salinan dibuat dengan `cp`, bukan ditulis tangan.

### 📦 Chunk 2: Anti-drift & CLI tests
- **Target File(s):** `internal/contract/schema_test.go` [NEW], `cmd/velomet/version_test.go` [NEW]
- **Domain:** `velomet-core` (dua paket, keduanya test-only tanpa logika produksi)
- **Scope Boundary:** test ditulis **sebelum** implementasi di Chunk 3.

### 📦 Chunk 3: CLI skeleton
- **Target File(s):** `cmd/velomet/main.go` [NEW], `cmd/velomet/version.go` [NEW]
- **Domain:** `velomet-core/cmd`
- **Scope Boundary:** dispatch, banner, metadata, stub `analyze`. Tidak ada logika analisis.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] `TestSchemaMirrorMatchesCanonical` ditulis lebih dulu dan terbukti GAGAL (TDD RED).
- [x] Salinan schema dibuat dengan `cp`; `diff schemas/engine-report.v1.schema.json internal/contract/engine-report.v1.schema.json` kosong.
- [x] `go build ./...` hijau dengan `CGO_ENABLED=0`.
- [x] `go test ./internal/contract/... ./cmd/...` 100% pass, 0 skip.
- [x] `velomet version` mencetak banner ASCII-only (semua byte < 0x80) + 5 baris metadata.
- [x] `velomet schema` memancarkan byte identik dengan `contract.SchemaJSON()`, exit 0.
- [x] `velomet analyze` → `E_NOT_IMPLEMENTED`, exit 2; `velomet bogus` → exit 2.
- [x] `gofmt -l .` kosong; `go vet ./...` bersih; `golangci-lint run` 0 issue.
- [x] `grep -rn "time.Now()\|os.Getenv" internal/contract/` → 0 hasil.
- [x] Tidak ada file di luar batas air-gapped fase ini.
- [x] Atomic commit: `feat(contract): embed engine report schema and add cli skeleton [phase-01b]`.
