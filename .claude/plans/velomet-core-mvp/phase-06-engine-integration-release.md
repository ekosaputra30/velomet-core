# Phase 06: Engine Wiring, E2E & Release

> 🛑 **SUPERSEDED (2026-11-29) — revisi G2.** Fase ini 6 chunk / ~16 file, melanggar P9
> (audit Bram `docs/audit/hg1b-bram-audit.md` G2). Digantikan oleh
> **[`phase-06a`](./phase-06a-engine-and-cli-wiring.md)** (engine orchestration + CLI wiring incl. AMEND D9)
> dan **[`phase-06b`](./phase-06b-fixtures-e2e-release.md)** (fixtures + E2E + release + docs/hygiene).
> Dokumen ini dipertahankan utuh untuk audit-trail (historical immutability §10.8); **jangan dieksekusi** — lihat 06a/06b.

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/engine/engine.go`, `internal/engine/engine_test.go`, `cmd/velomet/analyze.go`, `cmd/velomet/run.go`, `cmd/velomet/run_test.go`, `cmd/velomet/main.go` **[AMEND]**, `cmd/velomet/version.go` **[AMEND]**, `internal/test/fixtures/*`, `internal/test/e2e_test.go`, `.github/workflows/release.yml`, `.github/workflows/ci.yml`, `README.md`, `CHANGELOG.md`, `biome.json` **[DELETED]**, `CLAUDE.md` **[AMEND]**, `web/` **[DELETED]**
**Parallel Wave:** Wave 4 (final — butuh Phase 04 dan Phase 05)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** ⛔ SUPERSEDED by `phase-06a` + `phase-06b` (revision D13, audit G2)
**Completed Date:** –
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Merangkai seluruh paket menjadi satu binary yang bisa dipakai, membuktikan keenam skenario E2E, dan mempublikasikan rilis 0.1.0 beserta schema.

- **In-Scope**:
  - [x] `internal/engine`: `AnalyzeURL` (PSI + prober paralel) dan `AnalyzeFromRawPSI` (tanpa jaringan).
  - [x] `cmd/velomet`: wiring flag, stdout/stderr discipline, exit code 0/2.
  - [x] Fixture E2E lengkap + 6 skenario index §7.
  - [x] `web/` dihapus (D2) dan `internal/server/` sudah dihapus di Phase 01.
  - [x] Release workflow cross-compile static + publikasi schema.
  - [x] `README.md` + `CHANGELOG.md`.
- **Out-of-Scope**:
  - `velomet serve` (HTTP/unix socket), `--runs 3`, `--min-score` — semuanya v0.2+.
  - Homebrew/npm packaging.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `internal/engine` belum ada di disk; ia memegang satu-satunya komposisi orkestrasi sehingga **tidak** boleh ada paket lain yang memanggil PSI+prober bersamaan.
2. PDF §2 "Dual Entry Point Engine": `AnalyzeURL(ctx, opts)` menjalankan `psi.Client` dan `prober.Probe` **secara paralel**, lalu `AnalyzeFromRawPSI(ctx, rawPSI, probeData, opts)` mengevaluasi ulang tanpa memanggil Google. Jalur kedua adalah regression-test path utama.
3. Keputusan D5: prober transient → `warnings[]` + exit 0; SSRF → exit 2.
4. Keputusan D4: exit hanya 0 atau 2.
5. `pageSummary.httpStatus` diisi dari `ProbeData.HTTPStatus`; bila prober degraded, `0`.
6. Dependensi CLI: `flag` stdlib — subcommand dipilih dari `os.Args[1]` manual (`analyze`, `version`, `schema`).

### Pipeline `AnalyzeURL`
```text
1. validateURL(raw)                    -> E_URL_INVALID
2. plan: goroutine A = psi.Client.Fetch ; goroutine B = prober.Probe
3. on A error: classify (rate limit/upstream/timeout) -> exit 2
4. on B error: netguard.ErrSSRF -> exit 2 ; transient (Degraded:true, err nil) -> warning
5. report := engine.AnalyzeFromRawPSI(rawPSI, probeData, opts)   // pulang EngineReport, tanpa writer
6. return report                                                   // TIDAK ada formatter.Write di sini
```
Kemudian di `cmd/velomet/run.go`:
```text
7. fill pageSummary.server/cdn/httpStatus dari ProbeData
8. formatter.Write(stdout, format, report)
9. exit 0
```

**Invarian pure-library (D10):** `internal/engine` **dilarang** meng-import `internal/formatter`. `AnalyzeURL` mengembalikan `(contract.EngineReport, error)` tanpa `io.Writer`. Versi lama memanggil `formatter.Write(stdout, ...)` di dalam `AnalyzeURL` padahal signature-nya tidak punya writer — itu defect audit R-20 dan melanggar batas pure library PDF §1.

`AnalyzeFromRawPSI` adalah fungsi murni: detector → normalizer → rules → assembly, `clock.Now()` hanya lewat parameter `Clock`.

### Flag surface (final)
```text
velomet analyze <url> [flags]
  --preset   auto|wordpress|nextjs|vue|laravel   (default auto)   // D8: singular
  --strategy mobile|desktop                      (default mobile)
  --format   pretty|json|md                      (default pretty)
  --api-key  <key>                               (deprecated warning; visible in ps)
  --api-key-file <path>                          (0600 required, mode checked)
  --timeout  <duration>                          (default 60s)
  env PSI_API_KEY                                (dipakai bila tidak ada --api-key-file/--api-key)
velomet version
velomet schema            # prints embedded engine-report.v1.schema.json (Phase 01b)
```
Presedensi key (D6, sama dengan Phase 02): `--api-key-file` > `--api-key` > `PSI_API_KEY`.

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
$ velomet analyze https://example.com --format json | jq -r '.recommendations[0].title'
Eliminate render-blocking CSS in theme assets
$ echo ${PIPESTATUS[0]}
0

$ velomet analyze http://localhost:8080/ --format pretty
velomet: refused: http://localhost:8080 is not a public URL. Local, loopback, link-local, and intranet hosts are out of scope.
$ echo $?
2

$ velomet analyze https://example.com --api-key AIza...
velomet: warning: --api-key is visible in ps and shell history. Prefer --api-key-file or PSI_API_KEY.
velomet: probing https://example.com
...
0

$ velomet schema | jq -r '.title'
VelometEngineReport
```

---

## 📋 4. Technical Contracts & Data Schemas

```go
// internal/engine
type Options struct {
    Strategy string
    PresetID string // D8: singular, sama dengan rules.Input.PresetID
    Clock    contract.Clock
    PSI      PSIClient
    Prober   Prober
    Timeout  time.Duration
}

// Interface dideklarasikan di sini (consumer), bukan di paket implementasi.
type PSIClient interface {
    Fetch(ctx context.Context, rawURL string, o psi.Options) (*contract.RawPSIResponse, error)
}

// Prober tidak bisa dipenuhi langsung oleh func Probe tingkat paket.
// Adapter tipis ini wajib ada dan dimiliki Phase 06:
type Prober interface {
    Probe(ctx context.Context, rawURL string, o prober.Options) (*contract.ProbeData, error)
}

// ProbeFunc mengadaptasi func Probe ke interface Prober.
// Pemakaian: Options{Prober: prober.ProbeFunc(prober.Probe)}
type ProbeFunc func(context.Context, string, prober.Options) (*contract.ProbeData, error)

func (f ProbeFunc) Probe(ctx context.Context, u string, o prober.Options) (*contract.ProbeData, error) {
    return f(ctx, u, o)
}

func AnalyzeURL(ctx context.Context, rawURL string, opts Options) (contract.EngineReport, error)
func AnalyzeFromRawPSI(ctx context.Context, raw *contract.RawPSIResponse,
    probe *contract.ProbeData, opts Options) (contract.EngineReport, error)

// cmd/velomet
func run(args []string, stdout, stderr io.Writer, deps Deps) int  // returns exit code
type Deps struct {
    HTTPClient *http.Client
    Clock      Clock
    Now        func() time.Time
}
```

Kontrak beku: `run` adalah satu-satunya tempat yang menyentuh `os.Exit`/`os.Args` (via `main`), sehingga `run_test.go` bisa menguji exit code tanpa subprocess.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `engine_test.go`: `TestAnalyzeFromRawPSIWordPress` (golden, tanpa dial — transport yang panic bila dipakai), `TestNoNetworkOnRawPath` (dial blocker), `TestProberDegradedProducesWarning` (exit-path data), `TestSSRFPropagatesError`, `TestClockInjection` (fetchedAt == fixed, duration == delta).
   - `run_test.go`: `TestExitZeroOnSuccess`, `TestExitTwoOnInvalidURL`, `TestExitTwoOnSSRF`, `TestStdoutPurityJSON` (stdout parseable, tidak ada baris `velomet:`), `TestFlagDefaults` (preset auto, strategy mobile, format pretty, timeout 60s), `TestVersionBanner`, `TestSchemaSubcommandValid`, `TestApiKeyDeprecationWarning`, `TestApiKeyFilePermissions` (0644 → exit 2), `TestExitNeverOne` (semua jalur yang diuji menghasilkan 0 atau 2).
   - E2E (`e2e_test.go`, build tag `integration`): 6 skenario index §7.
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi sampai hijau.
3. **Langkah 3 (REFACTOR)** — `analyze.go` ≤300 LOC; pisahkan validasi URL ke helper.

---

## 📦 5b. Micro-Chunk Dispatch Units

> **§5b-notes — DEFECT TERBUKA:** fase ini kini 6 chunk (batas ≤4). File yang harus
> disentuh: engine.go+test, analyze.go, run.go, run_test.go, 3 fixture, e2e_test.go,
> 2 workflow, README, CHANGELOG, delete web/biome, AMEND CLAUDE.md = ~16 file.
> Tidak mungkin sah dalam 4 chunk × 2 file. Fase ini **harus dipecah** menjadi
> `phase-06a` (engine + CLI wiring) dan `phase-06b` (fixtures + E2E + release + docs),
> berurutan di Wave 4. Belum diterapkan — menunggu keputusan.

### 📦 Chunk 1: Engine orchestration
- **Target File(s):** `internal/engine/engine.go` [NEW], `internal/engine/engine_test.go` [NEW]
- **Domain:** `velomet-core/internal/engine`
- **Scope Boundary:** termasuk `ProbeFunc` adapter + interface `PSIClient`/`Prober`. Tanpa import `internal/formatter`.

### 📦 Chunk 2: CLI wiring
- **Target File(s):** `cmd/velomet/analyze.go`, `cmd/velomet/run.go` [NEW], `cmd/velomet/run_test.go` [NEW]
- **Domain:** `velomet-core/cmd`
- **Scope Boundary:** **[AMEND]** `cmd/velomet/main.go` (P01b) untuk mengganti stub `analyze` dengan dispatch ke `run()`; **[AMEND]** `cmd/velomet/version.go` (P01b) untuk metadata `0.1.0`. Dua file AMEND ini eksplisit, bukan edit senyap.

### 📦 Chunk 3: Fixtures
- **Target File(s):** `internal/test/fixtures/psi_ok_mobile.json`, `internal/test/fixtures/psi_no_field.json` [NEW]
- **Domain:** `velomet-core/internal/test`
- **Scope Boundary:** fixture adalah aset data; chunk ditamani file test di chunk 4. `internal/test/fixtures/*` milik fase ini eksklusif (D7).

### 📦 Chunk 4: E2E + remaining fixtures
- **Target File(s):** `internal/test/e2e_test.go` [NEW], `internal/test/fixtures/tower_429.json` [NEW]
- **Domain:** `velomet-core/internal/test`
- **Scope Boundary:** `e2e_test.go` masuk target list header fase ini (sebelumnya tidak tercantum).

### 📦 Chunk 5: Release workflow & docs
- **Target File(s):** `.github/workflows/release.yml`, `.github/workflows/ci.yml` [NEW]
- **Domain:** `velomet-core/release`
- **Scope Boundary:** `ci.yml` = go vet + golangci-lint + go test -race (sebelumnya tidak bertuan).

### 📦 Chunk 6: Docs & repo hygiene
- **Target File(s):** `README.md`, `CHANGELOG.md` [NEW] (+ `web/` [DELETED], `biome.json` [DELETED], `CLAUDE.md` [AMEND])
- **Domain:** `velomet-core/release`
- **Scope Boundary:** hapus `web/` dan `biome.json` yang menjadi yatim; `CLAUDE.md` kehilangan `npm test`/`biome check`.
- **Catatan:** 6 chunk melebihi batas ≤4. Lihat §5b-notes — fase ini juga memerlukan pemisahan sebelum eksekusi.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Seluruh test fase ini ditulis lebih dulu dan terbukti GAGAL.
- [x] `go test -race -count=1 ./...` 100% pass, 0 skip.
- [x] Enam skenario E2E index §7 lolos; log dilampirkan ke Kanban Tab 4.
- [x] `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/velomet` sukses, ukuran ≤18 MB.
- [x] Binary memancarkan exit 0 atau 2 saja (dibuktikan `TestExitNeverOne`).
- [x] `TestStdoutPurityJSON` membuktikan stdout hanya berisi report.
- [x] `web/` terhapus; `git status` bersih setelah commit.
- [x] `velomet schema` memancarkan schema yang identik byte dengan `schemas/engine-report.v1.schema.json`.
- [x] Release workflow mem-build 4 platform (linux/darwin × amd64/arm64) + mengunggah schema.
- [x] `CHANGELOG.md` entri `0.1.0` dengan timestamp `YYYY-MM-DD HH:MM (UTC+8)`.
- [x] Atomic commit: `feat(engine): wire analyze pipeline, e2e suite and v0.1.0 release [phase-06]`.
- [x] `index.md` status ✅ COMPLETED + tanggal + duration.
