# Phase 06a: Engine Orchestration & CLI Wiring

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/engine/engine.go`, `internal/engine/engine_test.go`, `cmd/velomet/analyze.go`, `cmd/velomet/run.go`, `cmd/velomet/run_test.go`, `cmd/velomet/main.go` **[AMEND]**, `cmd/velomet/version.go` **[AMEND]**
**Parallel Wave:** Wave 4a (butuh Phase 04b dan Phase 05; mendahului Phase 06b secara berurutan)
**Author:** Daan Soedirman (architect, Divisi 1) & Anke van der Meer
**Authoring CLI:** `claude`
**Status:** ✅ Done (`16436f5`)
**Completed Date:** 2026-12-03 (UTC+8)
**Created:** 2026-11-29 (UTC+8)
**Duration:** –

> **Catatan revisi G2 (2026-11-29).** Fase ini adalah paruh **engine + CLI** dari pemisahan
> `phase-06` lama (`phase-06` kini SUPERSEDED). Audit Bram (`docs/audit/hg1b-bram-audit.md`, G2):
> `phase-06` memuat 6 chunk / ~16 file, melanggar P9, dan harus dipecah seperti preseden D11.
> Dipecah menjadi `phase-06a` (ini: engine orchestration + CLI wiring, termasuk AMEND D9
> `main.go`/`version.go`) + `phase-06b` (fixtures + E2E + release + docs/hygiene).

---

## 🎯 1. Objective & Scope

Merangkai paket-paket Wave 1–3 menjadi satu pipeline orkestrasi yang dapat dijalankan: engine murni
(`AnalyzeURL` + `AnalyzeFromRawPSI`) dan lapisan CLI (`run`/`analyze`) yang menegakkan disiplin
stdout/stderr dan exit code 0/2.

- **In-Scope**:
  - [x] `internal/engine`: `AnalyzeURL` (PSI + prober paralel) dan `AnalyzeFromRawPSI` (tanpa jaringan).
  - [x] `cmd/velomet`: wiring flag, stdout/stderr discipline, exit code 0/2; AMEND D9 `main.go`/`version.go`.
- **Out-of-Scope**:
  - Fixture E2E, skenario E2E index §7, release workflow, docs/repo hygiene — semuanya **Phase 06b**.
  - `velomet serve`, `--runs 3`, `--min-score` (v0.2+).

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `internal/engine` memegang satu-satunya komposisi orkestrasi; **tidak** boleh ada paket lain yang memanggil PSI+prober bersamaan.
2. PDF §2 "Dual Entry Point Engine": `AnalyzeURL(ctx, opts)` menjalankan `psi.Client` dan `prober.Probe` **paralel**; `AnalyzeFromRawPSI(...)` mengevaluasi ulang tanpa memanggil Google (jalur regression-test utama).
3. D5: prober transient → `warnings[]` + exit 0; SSRF → exit 2. D4: exit hanya 0 atau 2.
4. `pageSummary.httpStatus` dari `ProbeData.HTTPStatus`; bila degraded, `0`.
5. Dependensi CLI: `flag` stdlib — subcommand dari `os.Args[1]` (`analyze`, `version`, `schema`).

### Pipeline `AnalyzeURL`
```text
1. validateURL(raw)                    -> E_URL_INVALID
2. plan: goroutine A = psi.Client.Fetch ; goroutine B = prober.Probe
3. on A error: classify (rate limit/upstream/timeout) -> exit 2
4. on B error: netguard.ErrSSRF -> exit 2 ; transient (Degraded:true, err nil) -> warning
5. report := engine.AnalyzeFromRawPSI(rawPSI, probeData, opts)   // EngineReport, tanpa writer
6. return report                                                  // TIDAK ada formatter.Write di sini
```
Kemudian di `cmd/velomet/run.go`:
```text
7. fill pageSummary.server/cdn/httpStatus dari ProbeData
8. formatter.Write(stdout, format, report)
9. exit 0
```

**Invarian pure-library (D10):** `internal/engine` **dilarang** meng-import `internal/formatter`. `AnalyzeURL` mengembalikan `(contract.EngineReport, error)` tanpa `io.Writer`.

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
Presedensi key (D6): `--api-key-file` > `--api-key` > `PSI_API_KEY`.

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge
```text
 velomet · engine + cli
 AnalyzeURL || AnalyzeFromRawPSI  ->  run() -> exit {0,2}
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

type PSIClient interface {
    Fetch(ctx context.Context, rawURL string, o psi.Options) (*contract.RawPSIResponse, error)
}

type Prober interface {
    Probe(ctx context.Context, rawURL string, o prober.Options) (*contract.ProbeData, error)
}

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
    Clock      contract.Clock   // satu-satunya mekanisme waktu (G8); tidak ada `Now func()`
}
```

Kontrak beku: `run` adalah satu-satunya tempat yang menyentuh `os.Exit`/`os.Args` (via `main`), sehingga `run_test.go` menguji exit code tanpa subprocess.

> **Catatan revisi G8 (2026-11-29) — kolaps mekanisme waktu ganda.** Audit Bram
> (`docs/audit/hg1b-bram-audit.md`, G8) menemukan `Deps` lama memegang **dua** mekanisme waktu
> (`Clock Clock` + `Now func() time.Time`) — anti-pola sinyal-ganda kelas B2 yang bertentangan dengan
> §10.6 (injeksi tunggal). Diselesaikan: `Deps` kini hanya memegang satu `Clock contract.Clock`;
> field `Now func()` dihapus total. Seluruh kode `run()`/engine mengambil waktu lewat `deps.Clock.Now()`
> saja. Tidak ada rujukan `Now func()` tersisa di `phase-06a`/`phase-06b`/`index.md`.

### AMEND D9 (eksplisit, bukan edit senyap)
- `cmd/velomet/main.go` **[AMEND]** (lahir di Phase 01b): ganti stub `analyze` dengan dispatch ke `run()`.
- `cmd/velomet/version.go` **[AMEND]** (lahir di Phase 01b): naikkan metadata versi ke `0.1.0`.
- Tidak ada file `internal/contract/*` yang boleh disentuh. Pelanggaran = Hard Gate 3 REJECT.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `engine_test.go`: `TestAnalyzeFromRawPSIWordPress` (golden, transport yang panic bila dipakai), `TestNoNetworkOnRawPath` (dial blocker), `TestProberDegradedProducesWarning`, `TestSSRFPropagatesError`, `TestClockInjection` (fetchedAt == fixed, duration == delta).
   - `run_test.go`: `TestExitZeroOnSuccess`, `TestExitTwoOnInvalidURL`, `TestExitTwoOnSSRF`, `TestStdoutPurityJSON`, `TestFlagDefaults` (preset auto, strategy mobile, format pretty, timeout 60s), `TestVersionBanner`, `TestSchemaSubcommandValid`, `TestApiKeyDeprecationWarning`, `TestApiKeyFilePermissions` (0644 → exit 2), `TestExitNeverOne`, `TestReportHasNoSecret` (G6 — sentinel key).
     - **`TestReportHasNoSecret` (G6, KPI §6 / OPSEC §10.1):** jalankan `run()` dengan sentinel API key (mis. `SENTINEL_PSI_KEY_DO_NOT_LEAK`) via `--api-key`/`PSI_API_KEY` dan transport fake PSI yang meng-echo key pada jalur sukses **dan** jalur error. Assert sentinel **tidak muncul** di seluruh keluaran terender: stdout (pretty/json/md), stderr, dan `errors[].message`. `run_test.go` dipilih sebagai rumah karena titik ini satu-satunya yang mengamati output penuh (stdout+stderr+exit) secara serempak. Melengkapi `TestRedactionOnPSIError` (phase-02, `internal/psi/client_test.go`) yang menutup redaksi pada lapis klien PSI.
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi sampai hijau.
3. **Langkah 3 (REFACTOR)** — `analyze.go` ≤300 LOC; pisahkan validasi URL ke helper.

---

## 📦 5b. Micro-Chunk Dispatch Units

> Batas P9: ≤4 chunk/fase, ≤2 file/chunk, 1 domain/chunk.

### 📦 Chunk 1: Engine orchestration
- **Target File(s):** `internal/engine/engine.go` [NEW], `internal/engine/engine_test.go` [NEW]
- **Domain:** `velomet-core/internal/engine`
- **Scope Boundary:** `ProbeFunc` adapter + interface `PSIClient`/`Prober`. Tanpa import `internal/formatter`.

### 📦 Chunk 2: CLI run core
- **Target File(s):** `cmd/velomet/run.go` [NEW], `cmd/velomet/run_test.go` [NEW]
- **Domain:** `velomet-core/cmd`
- **Scope Boundary:** `run(args, stdout, stderr, deps) int`, exit 0/2, stdout purity, flag defaults, formatter.Write dipanggil di sini (D10). **Termasuk `TestReportHasNoSecret` (G6)** di `run_test.go` — satu-satunya titik yang mengamati stdout+stderr+`errors[]` penuh untuk membuktikan tiada kebocoran sentinel key (KPI §6 / §10.1).

### 📦 Chunk 3: analyze wiring + main AMEND
- **Target File(s):** `cmd/velomet/analyze.go` [NEW], `cmd/velomet/main.go` **[AMEND]**
- **Domain:** `velomet-core/cmd`
- **Scope Boundary:** `analyze.go` membangun `engine.Options` dari flag; **[AMEND]** `main.go` (P01b) mengganti stub `analyze` dengan dispatch ke `run()` (D9).

### 📦 Chunk 4: version AMEND
- **Target File(s):** `cmd/velomet/version.go` **[AMEND]**
- **Domain:** `velomet-core/cmd`
- **Scope Boundary:** **[AMEND]** metadata versi `0.1.0` (D9). Satu file; test banner tetap `version_test.go` milik P01b.

**Verifikasi P9:** 4 chunk, ≤2 file/chunk, domain `engine` (C1) + `cmd` (C2–C4). Chunk 2–4 homogen di `cmd/velomet`. ✅

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Seluruh test fase ini ditulis lebih dulu dan terbukti GAGAL.
- [x] `go test -race -count=1 ./internal/engine/... ./cmd/...` 100% pass, 0 skip.
- [x] `TestExitNeverOne` membuktikan binary memancarkan exit 0 atau 2 saja.
- [x] `TestStdoutPurityJSON` membuktikan stdout hanya berisi report.
- [x] `TestReportHasNoSecret` (G6) membuktikan sentinel key tidak muncul di stdout (pretty/json/md), stderr, maupun `errors[].message` (KPI §6 / OPSEC §10.1).
- [x] AMEND D9 `main.go`/`version.go` eksplisit; tidak ada `internal/contract/*` tersentuh.
- [x] `internal/engine` tidak meng-import `internal/formatter` (grep gate).
- [x] `gofmt -l`, `go vet` bersih. — `golangci-lint` TIDAK dieksekusi di host ini (binary absen); gate itu milik CI runner. Bukan PASS palsu.
- [x] Atomic commit: `feat(engine): wire analyze pipeline and cli dispatch [phase-06a]` (`16436f5`).
