# Velomet Core MVP v0.1 — Master PRD

**Target Repositori:** `/home/koko/apps/velomet-core`
**Stack Teknologi:** Go 1.23+ (stdlib-first, `CGO_ENABLED=0`, single static binary), `golang.org/x/net/html`, `gopkg.in/yaml.v3`
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Current Version:** `0.0.0`
**Target Release Version:** `0.1.0` (MINOR — first public MVP release of the PSI-to-framework-recommendation engine)
**Status:** 🟡 PROPOSED (0/6 PHASES COMPLETED)
**Target Delivery:** Multi-Phase Modular Architecture, 4 execution waves
**Confidence Score:** 92% (self-assessed; Hard Gate 1 re-audit pending — see §10)
**Baseline Audit Reference:** Tidak ada laporan audit formal. Baseline ground-truth = [`docs/master-prd-blueprint-velomet-core.pdf`](../../docs/master-prd-blueprint-velomet-core.pdf) (4 hlm, §1–§5) + probe disk langsung 2026-11-29 (0 file `*.go`, Kanban kosong, `go.mod` berisi cobra + modernc/sqlite, `web/` hanya `package.json`).
**Created:** 2026-11-29 09:34 (UTC+8)
**Completed Date:** –
**Duration:** –
**Last Updated:** 2026-11-29 09:34 (UTC+8)
**Verification Verdict:** ⏳ PENDING — Hard Gate 1 belum dijalankan. Autoritas isi: 5 laporan spesialis (analyst, architect-ABORTED, security, test-engineer, ui-designer) + 4 keputusan scope terkuis dari user.
**Next Milestone:** Hard Gate 1 (architect/critic re-audit ≥97%) → Hard Gate 2 (approval) → Wave 2 dispatch
**Primary Keywords:** `velomet`, `psi-api-v5`, `engine-report`, `framework-detection`, `ssrf-guard`, `recommendation-engine`, `stack-packs`, `byok`

---

## 🎯 1. Executive Summary & Root Cause Analysis

### Konteks
`velomet-core` adalah **pure performance recommendation engine + CLI** yang mengonversi laporan generik Google PageSpeed Insights (PSI API v5) menjadi rekomendasi perbaikan spesifik framework. Repo saat ini adalah **greenfield**: blueprint PDF sudah ada, kontrak keluaran sudah ada (`schemas/engine-report.v1.schema.json`), tetapi **nol baris kode Go** ditulis.

### Masalah Utama (Current Pain Points)
1. **Kontrak tanpa implementasi**: `schemas/engine-report.v1.schema.json` (v1.0.0, `additionalProperties: false`, 10 field required) belum punya padanan tipe Go, sehingga tidak ada yang bisa memvalidasi kepatuhan produksi.
2. **Blueprint bertentangan dengan disk**: PDF menuntut stdlib-first (~10–18 MB static binary) sementara `go.mod` membawa `spf13/cobra` + `modernc.org/sqlite` (+~8 MB dan lapisan side-effect); PDF menyatakan 100% CLI sementara `web/` menyimpan scaffold React 19 + Vite 6 + Radix + TanStack + Zustand; PDF menuntut Go 1.23+ sementara `go.mod` menulis `go 1.22`.
3. **Rekomendasi generik tidak dapat ditindaklanjuti**: keluaran PSI menyebut "reduce unused JavaScript" tanpa menyebut file, framework, atau pemilik aset. Tanpa deteksi stack + filter pihak-ketiga, pengguna menerima nasihat yang salah sasaran (mis. menyuruh refactor framework padahal 80% byte berasal dari GTM).

### Visi Arsitektur Solutif (Desired End State)
1. **Contract-first engine**: satu paket `internal/contract` yang memetakan 1:1 ke `engine-report.v1.schema.json` + subset DTO raw PSI + `ProbeData`, dibekukan di Wave 1 dan dipakai semua paket lain. Satu-satunya kontak keluar adalah `EngineReport`.
2. **Deterministik byte-for-byte**: keluaran JSON identik lintas 50 run (`go test -count=50`), tanpa iterasi map, dengan clock terinjeksi dan scrub `fetchedAt`/`analysisDurationMs` untuk golden test.
3. **Anti-halusinasi**: 3-tier resolusi rekomendasi (`custom_preset` → `psi_stack_pack` → `lh_pack_fallback`), filter 1st-vs-3rd-party, Edge Conflict Guard, dan version matrix SemVer — setiap rekomendasi selalu menyebut stack + bukti + tingkat keyakinan.

### Keputusan Scope Terkunci (2026-11-29)
| # | Keputusan | Dampak |
|---|---|---|
| D1 | PDF menang: `spf13/cobra` dan `modernc.org/sqlite` **dihapus**; CLI pakai `flag` stdlib; deps baru hanya `x/net/html` + `yaml.v3`; `go 1.23`; module path `github.com/ekosaputra30/velomet-core` | Phase 01 menulis ulang `go.mod`; `internal/server/` dihapus |
| D2 | `web/` **dihapus** dari blast radius MVP | Tidak ada langkah build web di CI; UI/`velomet serve` deferred v0.2+ |
| D3 | `meta.presetMode` tetap enum `auto\|manual`; **nama preset diderivasi** dari entry `detectedStacks` ber-`source=manual_override`. Tidak ada field baru, schema tetap **1.0.0** | Phase 01 tidak menyentuh schema |
| D4 | **Exit 1 reserved & unreachable** di v0.1 (`--min-score` deferred v0.2+). MVP hanya mengeluarkan **0** atau **2** | Test CLI mengunci dua nilai saja |
| D5 | Prober gagal dipisah: **SSRF/privat = fatal exit 2**; **transient (timeout/TLS/dial) = degrade**, `warnings[]`, `detectedStacks` dari prober kosong, exit 0 | Phase 02 mendefinisikan matriks perilaku |
| D6 | **BYOK**: keyless diizinkan + warning stderr; `--api-key` dipertahankan **plus** `--api-key-file`; key dikirim **header `X-Goog-Api-Key` saja** (tidak pernah `?key=`); warning bahwa nilai flag terlihat di `ps` | Phase 02 + Phase 05 wiring |

---

## 🗺️ 2. Lead Orchestrator Command Map & Governance Pillars

```text
                      ┌─────────────────────────────────────────┐
                      │     LEAD ORCHESTRATOR COMMAND MAP       │
                      └─────────────────────────────────────────┘
                                           │
         ┌──────────────────┬──────────────┴──────────────┬──────────────────┐
         ▼                  ▼                             ▼                  ▼
  [1. ARCHITECT]     [2. DISPATCHER]               [3. WATCHDOG]      [4. GATEKEEPER]
  DAG 4 wave,        P9 chunk, 4-anchor           5m checkpoint      Verifier per wave,
  file air-gapped    per sub-agent                SLA 15m, 2-strike  PASS(100%) atau REJECT
         │                  │                             │                  │
         └──────────────────┼─────────────────────────────┼──────────────────┘
                            ▼                             ▼
                    [5. COMMIT MASTER]            [6. RECONCILER]
                    commit atomik per chunk       PRD status, Kanban, CHANGELOG
                    `[phase-NN]`
```

### 6 Pilar Otoritatif
1. **Architect & Topologist** — partisi file air-gapped di §4/§5; satu file hanya boleh punya satu pemilik wave.
2. **Task Dispatcher & Scoper** — setiap dispatch wajib membawa 4 anchor (workspace path, ground-truth, file boundaries, template contract); mega-prompt dilarang.
3. **Proactive Watchdog** — checkpoint 5m/10m/15m, 2-Strike Rule, hard SLA 15m. (Preseden PRD ini: sub-agent architect dihentikan di menit 16 tanpa output; DAG disusun ulang oleh Lead Orchestrator dari laporan 4 spesialis lain — dicatat sebagai deviasi audit trail.)
4. **Hard Gate 3 Gatekeeper** — `verifier` independen per wave; wave berikutnya tetap terkunci sampai `VERDICT: PASS(100%)`.
5. **Atomic Commit Master** — commit lokal per chunk dengan tag `[phase-NN]`; bekerja di PRD (`docs(plans):`).
6. **Release & Governance Reconciler** — SemVer `0.0.0 → 0.1.0`, CHANGELOG berformat `YYYY-MM-DD HH:MM (UTC+8)`, sinkronisasi Kanban.

---

## 🎨 3. Visual & Interface Design: Before vs After

> Kategori A (CLI/engine) — SATU-SATUNYA kategori yang berlaku. Mockup web DILARANG untuk MVP (D2).

### ❌ BEFORE (kondisi disk hari ini)
```text
$ go run ./cmd/velomet analyze https://example.com
no Go files in /home/koko/apps/velomet-core/cmd/velomet

$ ls internal/
server/          <- kosong, tidak pernah dipakai, dibawa oleh go.mod yang salah
```

### ✅ AFTER (`velomet analyze` — report ke stdout, progres ke stderr)
```text
$ velomet analyze https://example.com --preset wordpress --format pretty
velomet: probing https://example.com
velomet: probe ok  status 200  ttfb 118 ms  redirects 2  2.4 MB html cap not hit
velomet: preset wordpress (manual, confidence 1.00)
velomet: PSI mobile run 1 of 1
velomet: PSI run 1 ok  18.4s
velomet: normalizing audits (52 kept, 6 not applicable)
velomet: ranking recommendations (impactScore desc)

VELOMET REPORT
============================================================================
url        https://example.com
final      https://example.com/            http 200   2 redirects
strategy   mobile                          preset wordpress (manual)
fetched    2026-11-29 14:32:07 +0800       duration 18.4s
psi 5.0    lighthouse 12.6.0               schema 1.0.0

DETECTED STACKS
  stack        category   confidence   source            evidence
  wordpress    cms          1.00       manual_override   --preset wordpress
  php          backend      0.72       http_header       x-powered-by: PHP/8.2.18
  cloudflare   edge         0.58       http_header       server: cloudflare, cf-ray

SCORE
  performance      68   C
  accessibility    91   A
  best-practices   87   B
  seo              96   A

CORE WEB VITALS  (lab, mobile)
  metric    value     rating
  FCP       1.8 s     good
  LCP       3.4 s     needs work
  TBT       310 ms    needs work
  CLS       0.04      good
  SI        3.9 s     needs work
  TTI       4.6 s     needs work
  TTFB      118 ms    good

RECOMMENDATIONS  (ranked by impactScore)
  1  critical   impact 92   custom_preset
     Eliminate render-blocking CSS in theme assets
     sample   /wp-content/themes/storefront/style.css   1,240 ms   84.2 KB
     fix      4 steps   (full recipe: --format md)

  2  high       impact 74   psi_stack_pack
     Serve modern image formats for hero media
     sample   /wp-content/uploads/2026/11/hero.jpg   620 ms   412.8 KB

  3  high       impact 61   lh_pack_fallback
     Reduce unused JavaScript in bundled plugins
     sample   /wp-content/plugins/woocommerce

RESULT  audit completed, score gate not set (exit 0)
============================================================================
```

Banner `velomet version` (ASCII 7-bit, ≤8 baris):
```text
 __   __ ___  _     ___   __  __ ___  _____
 \ \ / /| __| | |   / _ \ |  \/  || __||_   _|
  \ V / | _|  | |_ | (_) || |\/| || _|   | |
   \_/  |___| |___| \___/ |_|  |_||___|  |_|
```

**No-color invariant:** `NO_COLOR=1`, `CLICOLOR=0`, `TERM=dumb`, non-TTY, atau `--format json|md` → byte-identik minus SGR. Tanpa karakter box-drawing, sehingga alignment kolom tidak bergeser. Baris `RESULT` selalu menyatakan verdict dalam kata.

---

## 🌊 3b. Parallel Multi-Agent Execution Waves (DAG Matrix)

Pola: **Contract-First** (Wave 1 membekukan kontrak, Wave 2+ paralel di atas kontrak beku).

```mermaid
graph TD
    classDef done fill:#0d592b,stroke:#2ecc71,stroke-width:2px,color:#fff;
    classDef ready fill:#1a365d,stroke:#3182ce,stroke-width:2px,color:#fff;
    classDef gate fill:#5c2d91,stroke:#9b59b6,stroke-width:2px,color:#fff;

    subgraph W1 ["Wave 1 — Contract Freeze (blocking)"]
        P1["Phase 01: Foundation & Contract<br/><code>internal/contract/*, go.mod, cmd/velomet/main.go</code>"]:::ready
    end
    subgraph W2 ["Wave 2 — Parallel Air-Gapped Tracks"]
        P2["Phase 02: PSI Client, NetGuard & Prober<br/><code>internal/netguard/*, internal/psi/*, internal/prober/*</code>"]:::ready
        P3["Phase 03: Detector & Normalizer<br/><code>internal/detector/*, internal/normalizer/*</code>"]:::ready
        P5["Phase 05: Formatters<br/><code>internal/formatter/*</code>"]:::ready
    end
    subgraph W3 ["Wave 3 — Rules & Packs"]
        P4["Phase 04: Rule Engine & MVP Presets<br/><code>internal/rules/*, internal/packs/*</code>"]:::ready
    end
    subgraph W4 ["Wave 4 — Integration & Release"]
        P6["Phase 06: Engine Wiring, E2E & Release<br/><code>internal/engine/*, cmd/velomet/*, .github/workflows/*</code>"]:::gate
    end
    subgraph Gate ["Hard Gate 3 — Final Verifier"]
        V["Full suite + live E2E + leak scan"]:::gate
    end

    P1 --> P2
    P1 --> P3
    P1 --> P5
    P2 --> P4
    P3 --> P4
    P4 --> P6
    P5 --> P6
    P6 --> V
```

**Aturan pembekuan (Wave 1 = SSOT):** setelah Phase 01 selesai, tipe berikut TIDAK BOLEH berubah di wave mana pun tanpa kembali ke Wave 1 + re-approval:
- `internal/contract/report.go` → `EngineReport`, `Meta`, `Scores`, `CategoryScore`, `Metrics`, `LabMetrics`, `FieldMetrics`, `FieldMetric`, `PageSummary`, `DetectedStack`, `Audit`, `AuditItem`, `Recommendation`, `ReportError`
- `internal/contract/psiraw.go` → `RawPSIResponse`, `RawAudit`, `RawAuditItem`, `RawEntity`, `RawLoadingExperience`
- `internal/contract/probe.go` → `ProbeData`, `ProbeSignals`
- `internal/contract/constants.go` → `SchemaVersion`, grade threshold, impactScore formula, priority threshold, confidence tier, top-N = 10, majority-3P threshold = >50%
- `internal/contract/errors.go` → error code taxonomy

---

## 📋 4. Sub-Phase Breakdown Table (Air-Gapped Boundaries)

| Phase | Title | File Plan | Target File Boundaries (Air-Gapped) | Parallel Wave | Status |
|---|---|---|---|---|---|
| **Phase 01** | Foundation & Contract Freeze | `phase-01-foundation-and-contract.md` | `go.mod`, `go.sum`, `internal/contract/*`, `cmd/velomet/main.go`, `cmd/velomet/version.go` | **Wave 1 (blocking)** | 🟡 Ready |
| **Phase 02** | PSI Client, NetGuard & Prober | `phase-02-psi-client-and-prober.md` | `internal/netguard/*`, `internal/psi/*`, `internal/prober/*` | **Wave 2A** | 🔲 Blocked by P01 |
| **Phase 03** | Stack Detector & Normalizer | `phase-03-detector-and-normalizer.md` | `internal/detector/*`, `internal/normalizer/*` | **Wave 2B** | 🔲 Blocked by P01 |
| **Phase 05** | Output Formatters | `phase-05-formatters.md` | `internal/formatter/*` | **Wave 2C** | 🔲 Blocked by P01 |
| **Phase 04** | Rule Engine & MVP Presets | `phase-04-rule-engine-and-presets.md` | `internal/rules/*`, `internal/packs/*` | **Wave 3** | 🔲 Blocked by P02+P03 |
| **Phase 06** | Engine Wiring, E2E & Release | `phase-06-engine-integration-release.md` | `internal/engine/*`, `cmd/velomet/analyze.go`, `cmd/velomet/run.go`, `internal/test/fixtures/*`, `.github/workflows/release.yml` | **Wave 4 (final)** | 🔲 Blocked by P04+P05 |

**Catatan penomoran:** dokumen file memakai nomor fase; pipeline eksekusi memakai wave. Phase 05 dieksekusi di Wave 2 meski bernomor lebih besar — penomoran mengikuti urutan logis PDF §5, wave mengikuti DAG.

---

## 🗂️ 5. Comprehensive Directory & Codebase Impact Tree (Blast Radius Map)

```text
velomet-core/
├── go.mod                                          # [MODIFIED] hapus cobra + modernc/sqlite; go 1.23; +x/net +yaml.v3
├── go.sum                                          # [MODIFIED] regenerasi
├── internal/
│   ├── contract/
│   │   ├── report.go                               # [NEW] EngineReport + seluruh sub-tipe (1:1 schema)
│   │   ├── report_test.go                          # [NEW] conformance terhadap schema + golden round-trip
│   │   ├── psiraw.go                               # [NEW] subset DTO raw PSI v5 (dibekukan)
│   │   ├── probe.go                                # [NEW] ProbeData + ProbeSignals (dibekukan)
│   │   ├── constants.go                            # [NEW] grade/impact/priority/confidence/top-N thresholds
│   │   └── errors.go                               # [NEW] error code taxonomy + ExitCode mapping
│   ├── netguard/
│   │   ├── guard.go                                # [NEW] dial-time Control + CheckRedirect per-hop SSRF guard
│   │   └── guard_test.go                           # [NEW] matriks 9 kelas + obfuskasi IP
│   ├── psi/
│   │   ├── client.go                               # [NEW] PSI v5 HTTP client (header-only BYOK)
│   │   ├── client_test.go                          # [NEW] 429/500/400/timeout, redaction
│   │   ├── backoff.go                              # [NEW] exponential backoff + jitter (sleep terinjeksi)
│   │   └── backoff_test.go                         # [NEW] batas jitter, attempt count, ctx cancel
│   ├── prober/
│   │   ├── prober.go                               # [NEW] HEAD+GET ≤128KB, sinyal header/cookie/HTML/asset
│   │   └── prober_test.go                          # [NEW] cap, gzip bomb, degrade vs fatal, cookie name-only
│   ├── detector/
│   │   ├── detector.go                             # [NEW] multi-layer detect + confidence + preset override
│   │   ├── detector_test.go                        # [NEW] tier 0.5–1.0, konflik stack, kategori
│   │   ├── signatures.go                           # [NEW] tabel tanda tangan per stack
│   │   └── signatures_test.go                      # [NEW] setiap signature cocok 1 stack saja
│   ├── normalizer/
│   │   ├── normalizer.go                           # [NEW] raw PSI → NormalizedAudits (7 lab, field, audits)
│   │   └── normalizer_test.go                      # [NEW] null semantics, top-10, metricSavings
│   ├── rules/
│   │   ├── engine.go                               # [NEW] resolusi 3-tier + impact ranking
│   │   ├── engine_test.go                          # [NEW] tier1/tier2/tier3/none, tie-break
│   │   ├── filter.go                               # [NEW] 1st vs 3rd-party + Edge Conflict Guard
│   │   └── filter_test.go                          # [NEW] 50/50, 51%, CF HIT/MISS, LiteSpeed
│   ├── packs/
│   │   ├── embed.go                                # [NEW] //go:embed presets + stack-packs
│   │   ├── embed_test.go                           # [NEW] 4 preset parse, SemVer range, embed-only
│   │   ├── stack-packs.json                        # [NEW] snapshot lighthouse-stack-packs
│   │   ├── stack-packs.meta.json                   # [NEW] provenance: repo, commitSha, snapshotDate
│   │   └── presets/
│   │       ├── wordpress.yaml                      # [NEW] baseline stack-pack + slug extraction + edge guard
│   │       ├── nextjs.yaml                         # [NEW] _next/static/chunks + 1st-party image check
│   │       ├── vue.yaml                            # [NEW] bundle chunking, unused JS, render-blocking SPA
│   │       └── laravel.yaml                        # [NEW] /build/assets, session/csrf, TTFB, OPcache│   ├── formatter/
│   │   ├── json.go                                 # [NEW] EngineReport → 1 baris JSON (tanpa noise)
│   │   ├── json_test.go                            # [NEW] golden + scrub determinisme
│   │   ├── pretty.go                               # [NEW] tabel terminal ASCII (no box-drawing)
│   │   ├── pretty_test.go                          # [NEW] golden, NO_COLOR byte-identity
│   │   ├── markdown.go                             # [NEW] laporan md + recipe penuh
│   │   └── markdown_test.go                        # [NEW] golden
│   ├── engine/
│   │   ├── engine.go                               # [NEW] AnalyzeURL + AnalyzeFromRawPSI (orchestrasi)
│   │   └── engine_test.go                          # [NEW] raw-PSI path tanpa dial, clock terinjeksi
│   ├── test/fixtures/                              # [NEW] psi_ok_mobile.json, psi_no_field.json,
│   │                                               #       tower_429.json, html_wordpress.html,
│   │                                               #       gzip_bomb.bin, engine_report_wordpress.json
│   └── server/                                     # [DELETED] kosong; sisa D1 (sqlite/serve v0.2)
├── cmd/velomet/
│   ├── main.go                                     # [NEW] entrypoint, flag parsing stdlib
│   ├── version.go                                  # [NEW] banner ASCII + build metadata
│   ├── analyze.go                                  # [NEW] wiring analyze (Phase 06)
│   ├── run.go                                      # [NEW] run(args) → exit code, DI clock/http
│   └── run_test.go                                 # [NEW] exit 0/2, stdout purity, flag default
├── web/                                            # [DELETED] scaffold React tanpa src; D2, defer v0.2+
└── .github/workflows/release.yml                   # [NEW] cross-compile static binary + publish schema
```

---

## 🎯 6. Measurable KPIs & Success Criteria (MANDATORY)

| Dimensi | Parameter Target | Baseline (Before) | Target Sukses (After) | Cara Verifikasi |
|---|---|---|---|---|
| **Binary size** | Ukuran binary static | n/a (belum buildable) | ≤ 18 MB `linux/amd64`, 0 CGO | `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tmp/velomet ./cmd/velomet && ls -l /tmp/velomet` |
| **Cold start / idle RSS** | Waktu `version` dan RSS proses | n/a | `version` ≤ 50 ms; RSS `analyze` puncak ≤ 30 MB | `time /tmp/velomet version`; sampel `VmHWM` dari `/proc/<pid>/status` di E2E |
| **Determinisme report** | Byte-identical lintas run | n/a | 50/50 run identik | `go test -count=50 ./internal/formatter/... ./internal/engine/...` |
| **Contract conformance** | Validitas terhadap schema | 0 implementasi | 100% golden valid, 0 unknown key | `go test ./internal/contract/...` (validator JSON Schema in-process) |
| **Test coverage** | Agregat `-cover` | 0% | ≥ 85% agregat; `contract` 100%, `prober`/`rules`/`detector` ≥ 90%, `psi`/`formatter`/`normalizer` ≥ 85%, `packs`/`engine` ≥ 80%, `cmd` ≥ 70% | `go test -race -coverprofile=c.out ./... && go tool cover -func=c.out` |
| **Lint / vet** | Pelanggaran statis | n/a | 0 `golangci-lint`, 0 `go vet`, 0 `gofmt` diff | `gofmt -l .` kosong; `go vet ./...`; `golangci-lint run` |
| **Dependency minimalism** | Direct deps | 4 (cobra, sqlite, +2 indirect berat) | 2 (`golang.org/x/net`, `gopkg.in/yaml.v3`) | `go list -m -f '{{if not .Indirect}}{{.Path}}{{end}}' all` |
| **Zero secret leak** | Sentinel key di output | n/a | 0 hit di pretty/json/md/stderr/errors[].message | `TestReportHasNoSecret` + `TestRedactionOnPSIError` + `grep -r KEY` gate |
| **SSRF coverage** | Kelas alamat diblokir | n/a | 100% dari 9 kelas + obfuscation (decimal/hex/octal/IPv6-mapped/NAT64/CGNAT) | `go test -run TestSSRF ./internal/netguard/...` |
| **Detector accuracy** | Klasifikasi fixture | n/a | 6/6 fixture site benar (WP, Next, Vue, Laravel, CF-only, unknown) | `go test ./internal/detector/...` tabel `cases/*.json` |
| **Prober cap** | Byte dibaca | n/a | ≤ 1024 byte untuk gzip/brotli bomb; ≤ 128 KB +1 untuk plain | `go test -run TestBodyCap ./internal/prober/...` |

---

## 🧪 7. Concrete End-to-End Test Scenarios (MANDATORY)

### Skenario 1: WordPress + Cloudflare (Happy Path)
1. **Given**: fixture `engine_report_wordpress.json` disusun dari `psi_ok_mobile.json` + `html_wordpress.html`, edge `CF-Cache-Status: HIT`, fixed clock.
2. **When**: `velomet analyze https://example.com --preset wordpress --format json` dijalankan dengan transport terinjeksi (nol jaringan).
3. **Then**:
   - Exit 0; stdout valid terhadap `engine-report.v1.schema.json`, satu baris, tanpa log.
   - `detectedStacks` memuat `wordpress` (`source=manual_override`, `confidence=1`) dan `cloudflare` (`source=http_header`).
   - Rekomendasi tier-1 (`custom_preset`) menunjuk path `/wp-content/themes/...`; rekomendasi "install plugin page cache" **tersuppress** karena CF HIT.
   - Golden byte-identical setelah scrub.

### Skenario 2: Next.js dengan mayoritas byte pihak ketiga
1. **Given**: fixture Next.js + header Vercel, 75% `totalBytes` berasal dari `googletagmanager.com`.
2. **When**: `velomet analyze --format json`.
3. **Then**:
   - `nextjs` dan `vercel` terdeteksi; `AuditItem.isThirdParty=true` pada aset GTM.
   - Rekomendasi refactor framework (mis. "split vendor bundle Next.js") **tersuppress** oleh 1st-vs-3rd-party filter.
   - Rekomendasi pengurangan pihak ketiga **tetap muncul** dan diberi `impactScore` tertinggi.

### Skenario 3: CrUX field data absen
1. **Given**: fixture `psi_no_field.json` tanpa `loadingExperience` dan tanpa `originLoadingExperience`.
2. **When**: `velomet analyze --format pretty`.
3. **Then**:
   - `metrics.field.available=false`, `originFallback=false`, `overallCategory=NONE`.
   - `metrics.lab` tetap utuh (7 metrik); stderr menampilkan `velomet: warning: field data unavailable for this origin. Field metrics omitted.`
   - Exit 0.

### Skenario 4: Error boundary PSI (non-publik + retry habis)
1. **Given**: fake PSI mengembalikan 400 untuk URL non-publik, lalu 429 tiga kali berturut-turut.
2. **When**: `velomet analyze http://localhost:8080/ --format json`.
3. **Then**:
   - Exit 2; **stdout kosong**; stderr satu baris terstruktur.
   - `errors[].code` = `E_URL_NOT_PUBLIC` (bila guard lokal menangkap lebih dulu) atau `E_PSI_RATE_LIMIT` setelah 3 attempt; jumlah attempt tepat 3.
   - Tidak ada key API di stderr, `warnings[]`, maupun `errors[].message`.

### Skenario 5: Prober gagal transient, PSI sukses
1. **Given**: PSI sukses penuh; prober kena timeout 5 detik pada GET.
2. **When**: `velomet analyze --format json`.
3. **Then**:
   - Exit 0 (D5: degrade, bukan fatal).
   - `warnings[]` memuat satu entri degradasi; `detectedStacks` hanya dari sumber PSI (prober kosong); `pageSummary.httpStatus=0`.
   - Laporan tetap valid terhadap schema.

### Skenario 6: SSRF redirect ke metadata endpoint
1. **Given**: URL publik 302 → `http://169.254.169.254/latest/meta-data/`.
2. **When**: `velomet analyze`.
3. **Then**:
   - Exit 2, `errors[].code=E_SSRF_BLOCKED`; **nol koneksi TCP** ke alamat tujuan (dibuktikan dengan listener counter).
   - Stderr: `velomet: refused: resolved address 169.254.169.254 is link-local. Only public URLs are analyzed.`

---

## 📦 8. Artifact Contract & Verification Matrix (Input ➔ Action ➔ Evidence)

| Wave & Phase | Input Artefak | Tindakan Eksekusi Agen | Output & Bukti Terverifikasi |
|---|---|---|---|
| **W1 · Phase 01** | `schemas/engine-report.v1.schema.json`, PDF §2, D1/D3/D4 | TDD RGR: tulis `report_test.go` gagal → implementasi `internal/contract/*`; tulis ulang `go.mod` | `go build ./...` hijau; `go test ./internal/contract/...` 100% pass; `gofmt -l` kosong; `go list -m` = hanya x/net + yaml.v3 |
| **W2A · Phase 02** | tipe beku `contract/psiraw.go`, `contract/probe.go` | TDD RGR netguard → psi → backoff → prober | `go test -race ./internal/netguard/... ./internal/psi/... ./internal/prober/...` hijau; SSRF matrix 100%; nol dial jaringan di unit test |
| **W2B · Phase 03** | tipe beku `contract/psiraw.go`, fixture `psi_*.json` | TDD RGR detector → normalizer | `go test -race ./internal/detector/... ./internal/normalizer/...` hijau; 6/6 fixture terklasifikasi |
| **W2C · Phase 05** | tipe beku `contract/report.go` | TDD RGR json → pretty → markdown (golden first) | `go test -count=50 ./internal/formatter/...` hijau; NO_COLOR byte-identity |
| **W3 · Phase 04** | `contract/constants.go`, `normalizer` output, snapshot stack-packs | TDD RGR packs → rules engine → filter | `go test -race ./internal/packs/... ./internal/rules/...` hijau; 3-tier ordering terbukti; edge guard 4 kasus |
| **W4 · Phase 06** | semua paket di atas | Wiring `internal/engine` + `cmd/velomet`; E2E 6 skenario; release workflow | `go test -race -count=1 ./...` 100%; 0 skip; `CGO_ENABLED=0` build ≤18 MB; binary memancarkan exit 0/2 saja |
| **Final Gate** | binary hasil build + golden | Verifier independen `model: opus` | `VERDICT: PASS(100%)`; walkthrough terlampir di Kanban Tab 4 |

---

## 🛡️ 9. Failure Modes, Edge Cases & Autonomous Recovery Playbook

1. **PSI 429 berulang (kuota habis)**
   - *Penyebab*: keyless atau kuota key habis.
   - *Aksi Mandiri Agen*: 3 attempt dengan exponential backoff + jitter (batas atas 8 s), lalu `exit 2` dengan `E_PSI_RATE_LIMIT` dan saran `--api-key`/`PSI_API_KEY`. Tidak pernah retry tanpa batas.
2. **PSI 500 (undocumented throttling)**
   - *Penyebab*: throttle internal Google.
   - *Aksi*: perlakukan sama seperti 429 (backoff + retry 3x). 4xx lain (400/403) **tidak** di-retry, langsung `exit 2`.
3. **DNS rebinding pada prober**
   - *Penyebab*: hostname resolve publik saat validasi, privat saat connect.
   - *Aksi*: guard dijalankan **di dalam dial `Control`** (setelah resolusi, per koneksi) dan divalidasi ulang per hop di `CheckRedirect`. `Dialer.Timeout ≤ 5s` memperkecil jendela TOCTOU.
4. **Gzip/Brotli body bomb**
   - *Penyebab*: `Content-Encoding` membuat cap 128 KB diukur pada byte terkompresi.
   - *Aksi*: `DisableCompression=true`, kirim `Accept-Encoding: identity`; bila server tetap mengembalikan encoding, decode dibatasi `io.LimitReader` 1 KB dan body dibuang.
5. **Cookie rahasia bocor ke report**
   - *Penyebab*: PDF §3.2 menyuruh menangkap `Set-Cookie` (`laravel_session`, `XSRF-TOKEN`).
   - *Aksi*: yang diekstrak **hanya NAMA cookie**, nilai tidak pernah disimpan; `evidence[]` diisi `cookie:<name>` tanpa nilai. Diuji dengan sentinel.
6. **Preset YAML rusak / SemVer range tidak cocok**
   - *Penyebab*: snapshot stack-packs drift.
   - *Aksi*: `embed_test` mem-parse seluruh preset saat test; kegagalan parse = build merah. Bila versi terdeteksi di luar `appliesTo`, jatuh ke tier 2/3 dan tambahkan `warnings[]` "version matrix: no rule applies to <stack> <version>".
7. **Detected stacks kosong**
   - *Penyebab*: situs tanpa header/marker yang dikenal.
   - *Aksi*: tetap keluarkan report dengan `detectedStacks: []` dan rekomendasi berbasis `lh_pack_fallback` (stackId = `"generic"`), plus warning. Tidak pernah crash.
8. **Sub-agent melewati SLA 15 menit**
   - *Preseden nyata di PRD ini*: architect tidak merespons dua nudge pada menit 11 dan 13 → dihentikan menit 16, DAG disusun ulang oleh Lead Orchestrator dari laporan 4 spesialis lain. Setiap deviasi dicatat di walkthrough Kanban.

---

## 🛑 10. Hard Governance Rules & OPSEC

1. **Zero Secret Leak** — API key hanya dari `--api-key-file` (mode 0600, ditolak bila group/world-readable), `PSI_API_KEY`, atau `--api-key` (deprecated-in-warning). Key dikirim **hanya** sebagai header `X-Goog-Api-Key`; tidak pernah di query string, tidak pernah masuk `EngineReport`, `warnings[]`, `errors[].message`, atau stderr. Dibuktikan oleh `TestReportHasNoSecret` + `TestRedactionOnPSIError`.
2. **Zero Console Flashing** — semua subprocess/platform helper memakai `CREATE_NO_WINDOW` / `windowsHide`; tidak ada shell-out di code path MVP.
3. **Zero Insecure TLS** — `InsecureSkipVerify` dilarang (gate grep = 0 hit); `MinVersion: TLS1.2`.
4. **Air-Gapped Wave Boundaries** — agen di wave berbeda dilarang menyentuh file yang sama. Satu file = satu pemilik (lihat §4/§5). Pelanggaran = Hard Gate 3 REJECT.
5. **Fail-Closed Dispatch** — dispatch tanpa 4 anchor (workspace path, ground-truth, file boundaries, template contract) wajib ditolak, bukan ditebak.
6. **Determinisme adalah kontrak** — tidak boleh ada iterasi map, `time.Now()` langsung, atau `os.Getenv` di dalam paket `internal/*` selain lewat injeksi di `cmd/`.
7. **Hard Gate Discipline** — Hard Gate 1 (re-audit ≥97%) → Hard Gate 2 (approval user) → eksekusi wave. **PRD ini berhenti di Hard Gate 1**; tidak ada mutasi kode yang diizinkan sebelum approval.
8. **Historical Immutability** — PRD yang sudah di-approve tidak diedit diam-diam; perubahan = revisi berversi + catatan di walkthrough.

---

## 📎 11. Requirement Traceability Index (REQ ➔ Phase)

Sumber: dekomposisi analyst (Puck) atas PDF §1–§5 + pointer skema `engine-report.v1.schema.json`.

| REQ | Ringkasan | Phase |
|---|---|---|
| REQ-01 | Core = pure library, tanpa CLI/DB/UI | 01, 06 |
| REQ-02 | EngineReport JSON = satu-satunya output berversi | 01, 05, 06 |
| REQ-03 | 100% PSI API v5, tanpa Lighthouse lokal | 02 |
| REQ-04 | Stdlib-first, deps minimal | 01 |
| REQ-05 | Preset + snapshot stack-packs via `//go:embed` | 04 |
| REQ-06 | Dual entry: `AnalyzeURL` + `AnalyzeFromRawPSI` | 06 |
| REQ-07 | BYOK (`PSI_API_KEY` / `--api-key` / `--api-key-file`) | 02, 06 |
| REQ-08 | Backoff + jitter untuk 429 dan 500 | 02 |
| REQ-09 | Non-public URL → error terstruktur, exit 2 | 02, 06 |
| REQ-10 | CrUX opsional → `field.available` / `originFallback` | 03 |
| REQ-11 | Prober HEAD + GET ≤128KB, 5s, paralel | 02 |
| REQ-12 | SSRF guard (private/loopback/link-local/metadata) | 02 |
| REQ-13 | Ambil sinyal header/cookie/HTML/asset | 02, 03 |
| REQ-14 | `DetectedStack` = 7 field, confidence 0–1 | 01, 03 |
| REQ-15 | `--preset` override → confidence 1.0, `manual_override` | 03 |
| REQ-16 | Normalisasi 7 lab metric + field + audits | 03 |
| REQ-17 | `details.items` top-N ≤10 dengan metricSavings | 03 |
| REQ-18 | 3-tier: `custom_preset` → `psi_stack_pack` → `lh_pack_fallback` | 04 |
| REQ-19 | Filter 1st vs 3rd-party | 04 |
| REQ-20 | Edge Conflict Guard (CF/LiteSpeed) | 04 |
| REQ-21 | `appliesTo` SemVer + fallback lintas versi | 04 |
| REQ-22 | Ranking `recommendations` by `impactScore` | 04 |
| REQ-23 | Flag `analyze`: preset/strategy/format/api-key/timeout | 06 |
| REQ-24 | stdout report only, stderr log, exit 0/1/2 (1 reserved) | 05, 06 |
| REQ-25 | Preset MVP: WordPress, Next.js, Vue/Vite, Laravel | 04 |
| REQ-26 | SSRF guard dial-time + per-hop redirect (temuan security) | 02 |
| REQ-27 | Cookie **name-only** di `evidence[]` (temuan security) | 02 |
| REQ-28 | Cap `details.items` di normalizer sebelum append (temuan security) | 03 |

---

## 🛡️ 12. Hard Gate Status

| Gate | Status | Catatan |
|---|---|---|
| **Hard Gate 1** — Baseline re-audit ≥97% | 🔲 PENDING | Self-assessed 92%. Butuh sub-agent `architect`/`critic` independen memverifikasi terhadap disk. **Belum boleh eksekusi.** |
| **Hard Gate 1B** — Re-audit pasca-revisi | 🔲 PENDING | Dipicu bila Gate 1 menemukan gap. |
| **Hard Gate 2** — Stop & approval | 🔲 PENDING | Menunggu user (CEO) menyetujui PRD ini. |
| **Hard Gate 3** — Verifier per wave | 🔲 LOCKED | Dibuka hanya setelah Gate 2. |

**Deviasi yang harus diketahui reviewer:** sub-agent architect (Daan) dihentikan pada SLA 16 menit tanpa output; DAG §3b/§4/§5 disusun oleh Lead Orchestrator dari laporan analyst, security, test-engineer, dan ui-designer. Layer arsitektur yang belum divalidasi independen: pembagian file air-gapped dan posisi `internal/engine`. Keduanya adalah item wajib Hard Gate 1.
