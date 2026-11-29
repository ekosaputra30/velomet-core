# Phase 06: Engine Wiring, E2E & Release

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/engine/engine.go`, `internal/engine/engine_test.go`, `cmd/velomet/analyze.go`, `cmd/velomet/run.go`, `cmd/velomet/run_test.go`, `internal/test/fixtures/*`, `.github/workflows/release.yml`, `README.md`, `CHANGELOG.md`
**Parallel Wave:** Wave 4 (final — butuh Phase 04 dan Phase 05)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** 🟡 Ready
**Completed Date:** –
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Merangkai seluruh paket menjadi satu binary yang bisa dipakai, membuktikan keenam skenario E2E, dan mempublikasikan rilis 0.1.0 beserta schema.

- **In-Scope**:
  - [ ] `internal/engine`: `AnalyzeURL` (PSI + prober paralel) dan `AnalyzeFromRawPSI` (tanpa jaringan).
  - [ ] `cmd/velomet`: wiring flag, stdout/stderr discipline, exit code 0/2.
  - [ ] Fixture E2E lengkap + 6 skenario index §7.
  - [ ] `web/` dihapus (D2) dan `internal/server/` sudah dihapus di Phase 01.
  - [ ] Release workflow cross-compile static + publikasi schema.
  - [ ] `README.md` + `CHANGELOG.md`.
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
4. on B error: SSRF -> exit 2 ; transient -> ProbeData{Degraded:true} + warning
5. contract := engine.AnalyzeFromRawPSI(rawPSI, probeData, opts)
6. formatter.Write(stdout, format, report)
7. exit 0
```
`AnalyzeFromRawPSI` adalah fungsi murni: detector → normalizer → rules → assembly, `clock.Now()` hanya lewat parameter `Clock`.

### Flag surface (final)
```text
velomet analyze <url> [flags]
  --preset   auto|wordpress|nextjs|vue|laravel   (default auto)
  --strategy mobile|desktop                      (default mobile)
  --format   pretty|json|md                      (default pretty)
  --api-key  <key>                               (deprecated warning; visible in ps)
  --api-key-file <path>                          (0600 required)
  --timeout  <duration>                          (default 60s)
velomet version
velomet schema            # prints embedded schemas/engine-report.v1.schema.json
```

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
    Strategy  string
    PresetIDs []string
    Clock     Clock
    PSI       PSIClient  // interface
    Prober    Prober     // interface
    Timeout   time.Duration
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

### 📦 Chunk 1: Engine orchestration
- **Target File(s):** `internal/engine/engine.go` [NEW], `internal/engine/engine_test.go` [NEW]
- **Domain:** `velomet-core/internal/engine`

### 📦 Chunk 2: CLI wiring
- **Target File(s):** `cmd/velomet/analyze.go`, `cmd/velomet/run.go` [NEW], `cmd/velomet/run_test.go` [NEW]
- **Domain:** `velomet-core/cmd`

### 📦 Chunk 3: Fixtures & E2E
- **Target File(s):** `internal/test/fixtures/*` [NEW], `internal/test/e2e_test.go` [NEW]
- **Domain:** `velomet-core/internal/test`

### 📦 Chunk 4: Release & docs
- **Target File(s):** `.github/workflows/release.yml`, `README.md`, `CHANGELOG.md` [NEW], `web/` [DELETED]
- **Domain:** `velomet-core/release`

---

## ✅ 6. Definition of Done (DoD) Checklist

- [ ] Seluruh test fase ini ditulis lebih dulu dan terbukti GAGAL.
- [ ] `go test -race -count=1 ./...` 100% pass, 0 skip.
- [ ] Enam skenario E2E index §7 lolos; log dilampirkan ke Kanban Tab 4.
- [ ] `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/velomet` sukses, ukuran ≤18 MB.
- [ ] Binary memancarkan exit 0 atau 2 saja (dibuktikan `TestExitNeverOne`).
- [ ] `TestStdoutPurityJSON` membuktikan stdout hanya berisi report.
- [ ] `web/` terhapus; `git status` bersih setelah commit.
- [ ] `velomet schema` memancarkan schema yang identik byte dengan `schemas/engine-report.v1.schema.json`.
- [ ] Release workflow mem-build 4 platform (linux/darwin × amd64/arm64) + mengunggah schema.
- [ ] `CHANGELOG.md` entri `0.1.0` dengan timestamp `YYYY-MM-DD HH:MM (UTC+8)`.
- [ ] Atomic commit: `feat(engine): wire analyze pipeline, e2e suite and v0.1.0 release [phase-06]`.
- [ ] `index.md` status ✅ COMPLETED + tanggal + duration.
