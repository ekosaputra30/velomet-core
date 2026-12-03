# Velomet Core MVP v0.1 — Master PRD

**Target Repositori:** `/home/koko/apps/velomet-core`
**Stack Teknologi:** Go 1.23+ (stdlib-first, `CGO_ENABLED=0`, single static binary), `golang.org/x/net/html`, `gopkg.in/yaml.v3`, `github.com/santhosh-tekuri/jsonschema/v6` (test-only conformance validator)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Current Version:** `0.0.0`
**Target Release Version:** `0.1.0` (MINOR — first public MVP release of the PSI-to-framework-recommendation engine)
**Status:** COMPLETED — v0.1.0 shipped. HG3 Wave 4 audit 1 REJECT (2 functional blockers) → audit 2 REJECT (1 hygiene blocker) → **confirmation audit PASS(100%), confidence 96%, 0 blockers**. All fixes: `9de113c`, `bf8f38e`, `9f2706b`, `2b88019`, `4b76b84`, `ced044d`.
**Tooling note:** any line reading `✅ COMPLETED` above is written by `acs` Kanban sync from a stale `blueprint_status` column, not by the author. Commit `ced044d` is the authoritative record.
**Phase Commits:** 01 `d2a9416` · 01b `9cba8ce` · 01c `7fa3cc8` · 02 `32dbb95` · 03 `91d7915` · 05 `a492303` · 04a `b1181c9` · 04b `c08b903` · 06a `16436f5` · 06b `e2a5a4a`
**Target Delivery:** Multi-Phase Modular Architecture, 4 execution waves
**Confidence Score:** 97%
**Confidence Rationale:** Hard Gate 1B final re-audit by independent auditor Bram: **VERDICT: PASS**; G1–G8 all closed. Historical trail: an earlier 78% from audit `daan-audit-2` REJECT and a still-earlier retracted self-assigned 97% both predate this independently-audited 97% — see §12.
**Baseline Audit Reference:** Tidak ada laporan audit formal. Baseline ground-truth = [`docs/master-prd-blueprint-velomet-core.pdf`](../../docs/master-prd-blueprint-velomet-core.pdf) (4 hlm, §1–§5) + probe disk langsung 2026-11-29 (0 file `*.go`, Kanban kosong, `go.mod` berisi cobra + modernc/sqlite, `web/` hanya `package.json`).
**Created:** 2026-11-29 09:34 (UTC+8)
**Completed Date:** 2026-12-03 16:10 (UTC+8)
**Duration:** 2026-11-29 09:34 → 2026-12-03 16:10 (4d 6h 36m, wall clock; multi-session)
**Last Updated:** 2026-12-03 (all 10 phases complete; awaiting Hard Gate 3 Wave 4 verifier before the v0.1.0 tag)
**Verification Verdict:** ✅ PASS — Hard Gate 1B final re-audit by independent auditor Bram scored 97% (**VERDICT: PASS**); blockers G1–G4 and remediations G5–G8 all closed. Hard Gate 2 **APPROVED** 2026-11-29 by CEO (Anke's principal). Autoritas isi: 5 laporan spesialis (analyst, architect-ABORTED, security, test-engineer, ui-designer) + 4 keputusan scope terkunci dari user + HG1B audit artifact [`docs/audit/hg1b-bram-audit.md`](../../docs/audit/hg1b-bram-audit.md).
**Next Milestone:** Hard Gate 3 Wave 4 independent verifier, then the `v0.1.0` tag. All 10 phases are committed; 11/11 packages green; 6/6 E2E scenarios pass; static binary 6,250,648 bytes.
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
| D1 | PDF menang: `spf13/cobra` dan `modernc.org/sqlite` **dihapus**; CLI pakai `flag` stdlib; `go 1.23`; module path `github.com/ekosaputra30/velomet-core`. Direct deps: `x/net/html`, `yaml.v3`, dan `github.com/santhosh-tekuri/jsonschema/v6` **(test-only; tidak ada validator JSON Schema di stdlib Go)** | Phase 01 menulis ulang `go.mod`; `internal/server/` dihapus |
| D2 | `web/` **dihapus** dari blast radius MVP | Tidak ada langkah build web di CI; UI/`velomet serve` deferred v0.2+ |
| D3 | `meta.presetMode` tetap enum `auto\|manual`; **nama preset diderivasi** dari entry `detectedStacks` ber-`source=manual_override`. Tidak ada field baru, schema tetap **1.0.0** | Phase 01 tidak menyentuh schema |
| D4 | **Exit 1 reserved & unreachable** di v0.1 (`--min-score` deferred v0.2+). MVP hanya mengeluarkan **0** atau **2** | Test CLI mengunci dua nilai saja |
| D5 | Prober gagal dipisah: **SSRF/privat = fatal exit 2**; **transient (timeout/TLS/dial) = degrade**, `warnings[]`, `detectedStacks` dari prober kosong, exit 0 | Phase 02 mendefinisikan matriks perilaku |
| D6 | **BYOK**: keyless diizinkan + warning stderr; `--api-key` dipertahankan **plus** `--api-key-file`; key dikirim **header `X-Goog-Api-Key` saja** (tidak pernah `?key=`); warning bahwa nilai flag terlihat di `ps`. Presedensi tunggal: **`--api-key-file` > `--api-key` > `PSI_API_KEY`** (sumber eksplisit mengalahkan env) | Phase 02 + Phase 06 wiring |
| D7 | **Fixture ownership**: `internal/test/fixtures/*` milik **P06 eksklusif** (Wave 4). P05 memakai golden lokal `internal/formatter/testdata/*`. P03 memakai `internal/detector/cases/*`. Tidak ada dua wave yang menulis path yang sama | Menghapus konflik Wave 2C↔Wave 4 |
| D8 | **`PresetID string` singular**, bukan `[]string`. Flag PDF tunggal (`--preset auto\|wordpress\|...`); multi-preset tidak didukung v0.1 | Phase 04 + Phase 06 signature |
| D9 | **`main.go`/`version.go` lahir di P01, di-AMEND oleh P06** — carve-out eksplisit di §4, bukan edit lintas-wave tersembunyi | Menutup konflik P01↔P06 |
| D10 | **Formatting hanya di `run()`**, bukan di `engine.AnalyzeURL`. Engine tetap pure library (PDF §1) | Phase 06 |
| D11 | **Wave 1 dipecah: Phase 01 (kontrak inti, 4 chunk) + Phase 01b (schema embed + CLI, 3 chunk).** P9 menuntut ≤4 chunk/fase; menggabungkan keduanya = 7 chunk. Wave 2 kini terbuka — kedua fase PASS (HG3 Wave 1 PASS 100%, `9cba8ce`) | Menutup pelanggaran P9 terakhir di Wave 1 |
| D12 | **Wave 3 dipecah: Phase 04a (packs: embed + 4 preset YAML + stack-packs snapshot + meta) + Phase 04b (rule engine + filter).** `phase-04` lama = 6 chunk (satu chunk 4 file) → melanggar P9; preseden D11 diterapkan. `filter.go`/`filter_test.go` yatim diberi chunk eksplisit di 04b (G3) | Menutup G1+G3 audit Bram HG1B |
| D13 | **Wave 4 dipecah: Phase 06a (engine orchestration + CLI wiring incl. AMEND D9) + Phase 06b (fixtures + E2E + release + docs/hygiene).** `phase-06` lama = 6 chunk / ~16 file → melanggar P9 | Menutup G2 audit Bram HG1B |
| D14 | **Himpunan confidence beku diperluas 5→6 nilai `{1.00,0.95,0.90,0.85,0.70,0.50}`; confidence per-sinyal (bukan per-source).** `constants.go` tetap SSOT; P03 menambah guard `TestConfidenceValuesInFrozenSet` | Menutup drift P01↔P03 (G4); mempertahankan gradasi akurasi detektor |
| D15 | **Phase 01c (Repo Tooling Gate) disisipkan di antara 01b dan Wave 2; 2 chunk, kepemilikan tunggal atas 4 artefak toolchain yang sebelumnya yatim di seluruh PRD:** `.github/workflows/ci.yml`, `.golangci.yml`, `justfile`, `.editorconfig`. **`phase-06b` TIDAK diubah** (tetap 4 chunk: fixtures/E2E, `release.yml`, `README`+`CHANGELOG`, hygiene). Rasional `web/`/`biome.json` tetap dihapus di Phase 06 (`phase-01:32`, `phase-06b:41`) sehingga kedua pernyataan itu tetap akurat dan **tidak** disunting. Gate lokal 01c dibatasi pada assertion yang dapat dieksekusi host (lihat DoD); `golangci-lint`/`just`/`actionlint` diverifikasi di CI runner, bukan di gate. | Menutup 3 artefak yatim + memberi repo gate kualitas sejak Wave 1 tanpa memicu pelanggaran P9 baru (proposal awal 5 chunk = REJECT oleh critic) |

> **Catatan revisi D15 (2026-12-01).** Proposal awal untuk fase ini — menarik chunk 2/3/4 `phase-06b` maju ke Wave 1 sebagai satu fase "repo tooling" — diajukan ke critic (Thijs Hendrawan) dan dikembalikan dengan `VERDICT: REJECT`. Dua cacat **BLOCKING**: (a) pemetaan itu menghasilkan minimum **5 chunk** untuk 01c di bawah homogenitas domain yang ketat, melewati plafon 4 chunk P9; (b) proposal tidak memuat **satu pun unit chunk §5b**, sehingga tidak dapat di-dispatch di bawah Fail-Closed 4-anchor. Tiga kesalahan bukti **MAJOR**: (a) `just` diatribusikan ke `CLAUDE.md` padahal `CLAUDE.md` tidak memuat `just` — mandat `just` hidup di `.agents/rules/investigation-protocol.md:43-50`; (b) `README.md` dilabeli `[NEW]` padahal `HEAD` sudah memuat README 38-byte (`git show HEAD:README.md | wc -c` → 38); (c) rasional pembalikan (`web/`/`biome.json` dihapus di Phase 06, bukan Phase 01) ada di **dua** tempat — `phase-01-foundation-and-contract.md:32` **dan** `phase-06b-fixtures-e2e-release.md:41`. Proposal itu juga memunculkan dua cacat CI yang harus dihindari fase ini: `CGO_ENABLED=0` **tidak kompatibel** dengan `go test -race`, dan `./internal/test/...` merah sampai Phase 06b mendarat. Scope kemudian dipersempit ke opsi minimal-diff atas arahan user — di bawah opsi ini `web/`/`biome.json` tidak pernah pindah dan pertanyaan pembalikan larut dengan sendirinya.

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
        P1["Phase 01: Contract Core<br/><code>internal/contract/{report,psiraw,probe,clock,constants,errors}.go, go.mod</code>"]:::done
        P1b["Phase 01b: Schema Embed & CLI<br/><code>internal/contract/schema.go + mirror, cmd/velomet/{main,version}.go</code>"]:::done
        P1c["Phase 01c: Repo Tooling Gate<br/><code>.github/workflows/ci.yml, .golangci.yml, justfile, .editorconfig</code>"]:::ready
    end
    subgraph W2 ["Wave 2 — Parallel Air-Gapped Tracks"]
        P2["Phase 02: PSI Client, NetGuard & Prober<br/><code>internal/netguard/*, internal/psi/*, internal/prober/*</code>"]:::gate
        P3["Phase 03: Detector & Normalizer<br/><code>internal/detector/*, internal/normalizer/*</code>"]:::gate
        P5["Phase 05: Formatters<br/><code>internal/formatter/*</code>"]:::gate
    end
    subgraph W3 ["Wave 3 — Rules & Packs (sequential: 04a -> 04b)"]
        P4a["Phase 04a: Packs & Presets<br/><code>internal/packs/*</code>"]:::ready
        P4b["Phase 04b: Rule Engine & Filter<br/><code>internal/rules/*</code>"]:::ready
    end
    subgraph W4 ["Wave 4 — Integration & Release (sequential: 06a -> 06b)"]
        P6a["Phase 06a: Engine & CLI Wiring<br/><code>internal/engine/*, cmd/velomet/{analyze,run,run_test}.go + AMEND main.go/version.go</code>"]:::gate
        P6b["Phase 06b: Fixtures, E2E & Release<br/><code>internal/test/*, .github/workflows/*, README, CHANGELOG</code>"]:::gate
    end
    subgraph Gate ["Hard Gate 3 — Final Verifier"]
        V["Full suite + live E2E + leak scan"]:::gate
    end

    P1 --> P1b
    P1b --> P1c
    P1c --> P2
    P1c --> P3
    P1c --> P5
    P2 --> P4a
    P3 --> P4a
    P4a --> P4b
    P4b --> P6a
    P5 --> P6a
    P6a --> P6b
    P6b --> V
```

**Aturan pembekuan (Wave 1 = SSOT):** setelah Phase 01 selesai, tipe berikut TIDAK BOLEH berubah di wave mana pun tanpa kembali ke Wave 1 + re-approval:
- `internal/contract/report.go` → `EngineReport`, `Meta`, `Scores`, `CategoryScore`, `Metrics`, `LabMetrics`, `FieldMetrics`, `FieldMetric`, `FieldDistribution`, `PageSummary`, `DetectedStack`, `Audit`, `AuditItem`, `MetricSavings`, `Recommendation`, `ReportError`
- `internal/contract/psiraw.go` → `RawPSIResponse`, `RawLighthouseResult`, `RawCategory`, `RawStackPack`, `RawAudit`, `RawAuditDetails`, `RawAuditItem`, `RawEntity`, `RawLoadingExperience`, `RawMetric`, `RawDistribution`
- `internal/contract/probe.go` → `ProbeData`, `ProbeSignals`
- `internal/contract/constants.go` → `SchemaVersion`, grade threshold, impactScore formula, priority threshold, himpunan confidence beku `{1.00,0.95,0.90,0.85,0.70,0.50}` (6 nilai, per-sinyal — D14/G4), top-N = 10, majority-3P threshold = >50%
- `internal/contract/errors.go` → error code taxonomy

> **Catatan revisi G5 (2026-11-29) — pelengkapan daftar freeze.** Audit Bram (`docs/audit/hg1b-bram-audit.md`, G5) menemukan daftar beku ini menghilangkan tipe load-bearing lintas-wave: `MetricSavings` dan `FieldDistribution` (report.go) serta subtipe `Raw*` (`RawLighthouseResult`, `RawCategory`, `RawStackPack`, `RawAuditDetails`, `RawMetric`, `RawDistribution` di psiraw.go). Semua kini dienumerasi di atas — diverifikasi hadir di blok tipe `phase-01` §4 (report.go L237/L280; psiraw.go L328/L335/L339/L358/L386/L392). Tujuan: tak ada tipe load-bearing yang dapat dimutasi diam-diam oleh wave lanjutan karena tidak terdaftar.

---

## 📋 4. Sub-Phase Breakdown Table (Air-Gapped Boundaries)

| Phase | Title | File Plan | Target File Boundaries (Air-Gapped) | Parallel Wave | Status |
|---|---|---|---|---|---|
| **Phase 01** | Foundation & Contract Freeze | `phase-01-foundation-and-contract.md` | `go.mod`, `go.sum`, `internal/contract/{report,report_test,contract_test,psiraw,probe,clock,constants,errors}.go` | **Wave 1a (blocking)** | ✅ Done (`d2a9416`) |
| **Phase 01b** | Schema Embed & CLI Skeleton | `phase-01b-contract-embed-and-cli.md` | `internal/contract/{schema,schema_test}.go`, `internal/contract/engine-report.v1.schema.json`, `cmd/velomet/{main,version,version_test}.go` | **Wave 1b (sequential after 01)** | ✅ Done (`9cba8ce`) |
| **Phase 01c** | Repo Tooling Gate | `phase-01c-repo-tooling-gate.md` | `.github/workflows/ci.yml`, `.golangci.yml`, `justfile`, `.editorconfig` | **Wave 1c (after 01b)** | ✅ Done (`7fa3cc8`) — HG3 Wave 1c PASS(100%) |
| **Phase 02** | PSI Client, NetGuard & Prober | `phase-02-psi-client-and-prober.md` | `internal/netguard/*`, `internal/psi/*`, `internal/prober/*` | **Wave 2A** | ✅ Done (`32dbb95`) |
| **Phase 03** | Stack Detector & Normalizer | `phase-03-detector-and-normalizer.md` | `internal/detector/*` (incl. `cases/*.json`), `internal/normalizer/*` | **Wave 2B** | ✅ Done (`91d7915`) |
| **Phase 05** | Output Formatters | `phase-05-formatters.md` | `internal/formatter/*` (incl. `testdata/*`) | **Wave 2C** | ✅ Done (`a492303`) |
| **Phase 04a** | Packs, Presets & Stack-Pack Snapshot | `phase-04a-packs-and-presets.md` | `internal/packs/*` (`embed.go`, `embed_test.go`, `presets/*.yaml`, `stack-packs.json`, `stack-packs.meta.json`) | **Wave 3a** | ✅ Done (`b1181c9`) |
| **Phase 04b** | Rule Engine & Anti-Hallucination Filter | `phase-04b-rules-engine-and-filter.md` | `internal/rules/*` (`engine.go`, `engine_test.go`, `filter.go`, `filter_test.go`) | **Wave 3b (after 04a)** | ✅ Done (`c08b903`) |
| ~~Phase 04~~ | ~~Rule Engine, Packs & MVP Presets~~ | `phase-04-rule-engine-and-presets.md` | **SUPERSEDED** oleh 04a+04b (G1/G3, D12) | — | ⛔ Superseded |
| **Phase 06a** | Engine Orchestration & CLI Wiring | `phase-06a-engine-and-cli-wiring.md` | `internal/engine/*`, `cmd/velomet/analyze.go`, `cmd/velomet/run.go`, `cmd/velomet/run_test.go`, `cmd/velomet/main.go` **[AMEND]**, `cmd/velomet/version.go` **[AMEND]** | **Wave 4a** | ✅ Done (`16436f5`) |
| **Phase 06b** | Fixtures, E2E, Release & Repo Hygiene | `phase-06b-fixtures-e2e-release.md` | `internal/test/fixtures/*`, `internal/test/e2e_test.go`, `.github/workflows/release.yml`, `README.md`, `CHANGELOG.md`, `biome.json` **[DELETE]**, `CLAUDE.md` **[AMEND]**, `web/` **[DELETE]** | **Wave 4b (after 06a)** | ✅ Done (`e2a5a4a`) |
| ~~Phase 06~~ | ~~Engine Wiring, E2E & Release~~ | `phase-06-engine-integration-release.md` | **SUPERSEDED** oleh 06a+06b (G2, D13) | — | ⛔ Superseded |

**Aturan AMEND eksplisit:** hanya dua file Phase 01 yang boleh disentuh Phase 06 `cmd/velomet/main.go` dan `cmd/velomet/version.go`, dan hanya untuk (a) mengganti stub `analyze` dengan dispatch ke `run()`, (b) menaikkan metadata versi ke `0.1.0`. Tidak ada file `internal/contract/*` yang boleh disentuh setelah Wave 1. Pelanggaran = Hard Gate 3 REJECT.

**Kepemilikan workflow (D15):** `.github/workflows/ci.yml` dipindahkan ke kepemilikan Phase 01c oleh D15; `phase-06b` tetap 4 chunk dan kini hanya memiliki `release.yml` dari domain workflow. `phase-06b:15` (Chunk 2) masih menyebut `ci.yml` — itu akan direkonsiliasi saat 06b dieksekusi, bukan sekarang (file `phase-06b` berada di luar batas revisi ini).

**Catatan penomoran:** dokumen file memakai nomor fase; pipeline eksekusi memakai wave. Phase 05 dieksekusi di Wave 2 meski bernomor lebih besar — penomoran mengikuti urutan logis PDF §5, wave mengikuti DAG.

---

## 🗂️ 5. Comprehensive Directory & Codebase Impact Tree (Blast Radius Map)

```text
velomet-core/
├── go.mod                                          # [MODIFIED] hapus cobra + modernc/sqlite; go 1.23; +x/net +yaml.v3
├── go.sum                                          # [MODIFIED] regenerasi
├── .golangci.yml                                   # [NEW] P01c: config deterministik untuk `golangci-lint run`
├── justfile                                        # [NEW] P01c: fmt/vet/lint/test/race/build/clean + `dev` stub
├── .editorconfig                                   # [NEW] P01c: tab-for-Go, 2-space YAML/JSON, UTF-8, final newline
├── internal/
│   ├── contract/
│   │   ├── report.go                               # [NEW] P01: EngineReport + sub-tipe + MetricSavings struct
│   │   ├── report_test.go                          # [NEW] P01: conformance terhadap schema + golden round-trip
│   │   ├── contract_test.go                        # [NEW] P01: konstanta, error mapping, DTO, Clock
│   │   ├── psiraw.go                               # [NEW] P01: 10 tipe Raw* (audit T8)
│   │   ├── probe.go                                # [NEW] P01: ProbeData + ProbeSignals (tanpa ErrCode)
│   │   ├── clock.go                                # [NEW] P01: interface Clock (Now() time.Time)
│   │   ├── constants.go                            # [NEW] P01: threshold + DisplayMode* (audit T4)
│   │   ├── errors.go                               # [NEW] P01: error code taxonomy + ExitCode mapping
│   │   ├── schema.go                               # [NEW] P01b: //go:embed (.. ilegal di embed)
│   │   ├── schema_test.go                          # [NEW] P01b: salinan byte-identik dengan ../schemas/
│   │   └── engine-report.v1.schema.json            # [NEW] P01b: salinan mirror untuk embed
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
│   │   ├── signatures_test.go                      # [NEW] setiap signature cocok 1 stack saja
│   │   └── cases/                                  # [NEW] fixture detektor: wordpress/nextjs/vue/laravel/unknown.json
│   ├── normalizer/
│   │   ├── normalizer.go                           # [NEW] raw PSI → NormalizedAudits (7 lab, field, audits)
│   │   └── normalizer_test.go                      # [NEW] null semantics, top-10, metricSavings
│   ├── rules/                                     # [P04b] domain internal/rules
│   │   ├── engine.go                               # [NEW] P04b-C1: resolusi 3-tier + impact ranking
│   │   ├── engine_test.go                          # [NEW] P04b-C1: tier1/tier2/tier3/none, tie-break
│   │   ├── filter.go                               # [NEW] P04b-C2 (G3): 1st vs 3rd-party + Edge Conflict Guard
│   │   └── filter_test.go                          # [NEW] P04b-C2 (G3): 50/50, 51%, CF HIT/MISS, LiteSpeed
│   ├── packs/                                     # [P04a] domain internal/packs
│   │   ├── embed.go                                # [NEW] P04a-C1: //go:embed presets + stack-packs
│   │   ├── embed_test.go                           # [NEW] P04a-C1: 4 preset parse, SemVer range, embed-only
│   │   ├── stack-packs.json                        # [NEW] P04a-C4: snapshot lighthouse-stack-packs
│   │   ├── stack-packs.meta.json                   # [NEW] P04a-C4: provenance: repo, commitSha, snapshotDate
│   │   └── presets/
│   │       ├── wordpress.yaml                      # [NEW] P04a-C2: baseline stack-pack + slug extraction + edge guard
│   │       ├── nextjs.yaml                         # [NEW] P04a-C2: _next/static/chunks + 1st-party image check
│   │       ├── vue.yaml                            # [NEW] P04a-C3: bundle chunking, unused JS, render-blocking SPA
│   │       └── laravel.yaml                        # [NEW] P04a-C3: /build/assets, session/csrf, TTFB, OPcache│   ├── formatter/
│   │   ├── json.go                                 # [NEW] EngineReport → 1 baris JSON (tanpa noise)
│   │   ├── json_test.go                            # [NEW] golden + scrub determinisme
│   │   ├── pretty.go                               # [NEW] tabel terminal ASCII (no box-drawing)
│   │   ├── pretty_test.go                          # [NEW] golden, NO_COLOR byte-identity
│   │   ├── markdown.go                             # [NEW] laporan md + recipe penuh
│   │   ├── markdown_test.go                        # [NEW] golden
│   │   └── testdata/                               # [NEW] golden milik P05: report_wordpress.golden.json
│   │                                               #       (BUKAN internal/test/fixtures — lihat D7)
│   ├── engine/                                    # [P06a] domain internal/engine
│   │   ├── engine.go                               # [NEW] P06a-C1: AnalyzeURL + AnalyzeFromRawPSI (orchestrasi)
│   │   └── engine_test.go                          # [NEW] P06a-C1: raw-PSI path tanpa dial, clock terinjeksi
│   ├── test/                                      # [P06b] domain internal/test (D7 eksklusif)
│   │   ├── e2e_test.go                             # [NEW] P06b-C1: 6 skenario index §7 (build tag integration)
│   │   └── fixtures/                               # [NEW] MILIK P06 eksklusif:
│   │                                               #       psi_ok_mobile.json, psi_no_field.json,
│   │                                               #       tower_429.json, html_wordpress.html,
│   │                                               #       gzip_bomb.bin, engine_report_wordpress.json
│   └── server/                                     # [DELETED] kosong; sisa D1 (sqlite/serve v0.2)
├── cmd/velomet/
│   ├── main.go                                     # [NEW] P01b: entrypoint + stub analyze; [AMEND] P06a-C3: dispatch ke run()
│   ├── version.go                                  # [NEW] P01b: banner ASCII + metadata; [AMEND] P06a-C4: 0.1.0
│   ├── version_test.go                             # [NEW] P01b: banner ASCII-only, metadata lengkap
│   ├── analyze.go                                  # [NEW] P06a-C3: wiring analyze
│   ├── run.go                                      # [NEW] P06a-C2: run(args) → exit code, DI clock/http
│   └── run_test.go                                 # [NEW] P06a-C2: exit 0/2, stdout purity, flag default
├── web/                                            # [DELETED] scaffold React tanpa src; D2, defer v0.2+
├── biome.json                                      # [DELETED] yatim setelah web/ hilang; tidak ada package.json
├── CLAUDE.md                                       # [AMEND] hapus `npm test`/`biome check` dari toolchain
└── .github/workflows/                             # [P01c] ci.yml (Wave 1c) + [P06b] release.yml (Wave 4b)
    ├── ci.yml                                    # [NEW] P01c: go vet, gofmt, golangci-lint, go test -race ./..., static build
    └── release.yml                               # [NEW] P06b-C2: cross-compile static binary + publish schema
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
| **Dependency minimalism** | Direct deps | 2 (cobra, modernc/sqlite) | 3 (`golang.org/x/net`, `gopkg.in/yaml.v3`, `santhosh-tekuri/jsonschema/v6` test-only) | `go list -m -f '{{if not .Indirect}}{{.Path}}{{end}}' all` |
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
| **W1 · Phase 01** | `schemas/engine-report.v1.schema.json`, PDF §2, D1/D3/D4 | TDD RGR: tulis `report_test.go` gagal → implementasi `internal/contract/*` + `clock.go` + `schema.go`; tulis ulang `go.mod` | `go build ./...` hijau; `go test ./internal/contract/...` 100% pass; `gofmt -l` kosong; `go list -m` = x/net, yaml.v3, jsonschema/v6 |
| **W1c · Phase 01c** | `go.mod`, `CLAUDE.md` toolchain line, `.agents/rules/workflow-ssot.md` §P9 | Tulis `ci.yml` + `.golangci.yml` + `justfile` + `.editorconfig`; jalankan seluruh assertion Group A | `yaml.safe_load` exit 0 pada kedua YAML; `go vet`/`go build`/`go test -race ./...` hijau; `gofmt -l` kosong; nol referensi `CGO_ENABLED=0` di level job/workflow |
| **W2A · Phase 02** | tipe beku `contract/psiraw.go`, `contract/probe.go` | TDD RGR netguard → psi → backoff → prober | `go test -race ./internal/netguard/... ./internal/psi/... ./internal/prober/...` hijau; SSRF matrix 100%; nol dial jaringan di unit test |
| **W2B · Phase 03** | tipe beku `contract/psiraw.go`, fixture `psi_*.json` | TDD RGR detector → normalizer | `go test -race ./internal/detector/... ./internal/normalizer/...` hijau; 6/6 fixture terklasifikasi |
| **W2C · Phase 05** | tipe beku `contract/report.go`, golden lokal `formatter/testdata/` | TDD RGR json → pretty → markdown (golden first) | `go test -count=50 ./internal/formatter/...` hijau; NO_COLOR byte-identity; tidak menulis ke `internal/test/fixtures/` |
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
| **Hard Gate 1** — Baseline re-audit ≥97% | ✅ **RUN 1 → REJECT (78%)**; RUN 2 (audit editan) → **REJECT**, T1-T8 | Dua putaran audit independen. Putaran 2 mengaudit editan Lead Orchestrator dan menemukan 8 defect tipe (T1-T8) + 2 chunk-split yang ditolak. Semua sudah diterapkan. |
| **Hard Gate 1B** — Re-audit pasca-revisi | ✅ **PASS (97%)** | Re-audit final independen oleh Bram (`docs/audit/hg1b-bram-audit.md`) → **VERDICT: PASS, 97%**. Semua 4 BLOCKER (G1–G4) + 4 remediasi (G5–G8) ditutup dan diverifikasi: **G1+G3** P04 dipecah → `phase-04a`/`phase-04b`, `filter.go` diberi chunk eksplisit (D12); **G2** P06 dipecah → `phase-06a`/`phase-06b` (D13); **G4** drift confidence P01↔P03 direkonsiliasi, himpunan beku 5→6 nilai + guard test (D14); **G5** daftar freeze §3b dilengkapi (`MetricSavings`, `FieldDistribution`, 6 subtipe `Raw*`); **G6** `TestReportHasNoSecret` bertempat di `phase-06a` `cmd/velomet/run_test.go` (pasangan `TestRedactionOnPSIError` di `phase-02` `psi/client_test.go`); **G7** seam rand injektabel di `psi.Options` + test jitter deterministik; **G8** `Deps` engine dikolapskan ke satu `Clock`. Setiap fase ≤4 chunk / ≤2 file-chunk. **NIT G9–G12 tetap terbuka sebagai polish non-blocking** (di luar scope gate ini). |
| **Hard Gate 2** — Stop & approval | ✅ **APPROVED** (2026-11-29, oleh CEO — principal Anke) | PRD disetujui pada Hard Gate 2 setelah HG1B PASS 97%. Eksekusi Wave 1 (Phase 01 → 01b → 01c) selesai dan lolos HG3; Wave 2 kini UNLOCKED setelah HG3 Wave 1c PASS(100%) (`7fa3cc8`). |
| **Hard Gate 3** — Verifier per wave | ✅ **PASS(100%) — Wave 1** (Phase 01 + Phase 01b) | Independent verifier: 16-item matrix, all functional checks green (build, vet, race, determinism, contract 100%/cmd 95% coverage, exit taxonomy 0/2, freeze integrity, dep minimalism, leak scan). Initial verdict REJECT on two hygiene-only blockers — B1 plaintext credential `.claude/settings.json.bak` (deleted; `git log -S` confirms never in history) and B2 phase uncommitted (resolved by `9cba8ce`). Re-verification → PASS(100%). Wave 2 now unlocked. |
| **Hard Gate 3** — Wave 1c | ✅ **PASS(100%) — Wave 1c** (Phase 01c) | Independent verifier (Astrid van Houten, `model: opus`), 19/19 checks, 0 blocking. Dua kontrak CRITICAL diverifikasi ketat: (1) `CGO_ENABLED=0` hanya pada langkah static build — tidak ada `env:` di level job/workflow yang akan mematahkan `go test -race`; (2) test path selalu `./...`, tidak pernah `./internal/test/...`. Group B (`golangci-lint run`, `just test`, `actionlint`) secara jujur ditunda ke CI runner — binary absen di host, tanpa klaim palsu. Hard gate `gofmt` terbukti benar-benar gagal saat drift. Bukti fresh-run: `go vet`, `go build`, `go test -race -count=1 ./...` semua hijau. NIT non-blocking: NIT-1 denominator fase basi `2/9` (diperbaiki di revisi ini), NIT-2 suntingan header index.md sedikit melewati brief empat-file, NIT-3 pemanggilan `gofmt` ganda di recipe `fmt` justfile. Commit refs: `7fa3cc8`, `58231e9`. |
| **Hard Gate 3** — Wave 2/3/4 (audit 1) | ❌ **REJECT (93%) — 2026-12-03 16:18 (UTC+8)** | Independent verifier, 27-point checklist. 25 points PASS; 2 blockers + 4 major. **The hard gates were genuinely green** (build, vet, race, determinism, coverage 91.9%, schema integrity, secret-zero, SSRF, TLS, exit taxonomy, D10) — the rejection was on functional correctness that green tests masked. **B1**: `DetectedStack.Version` was never populated, so `versionLabel(nil)` → `"unknown"` → `AppliesToVersion` false → tier-1 `custom_preset` never ran; all 21 preset rules were dead code in production while tests passed. **B2**: index §7 Scenario 3's stderr warning `field data unavailable…` existed only as a constant in `internal/test/e2e_test.go` and was printed by the test's `runEngine` replica — no production code emitted it. Majors: 12 recommendations with only 8 unique IDs (golden enshrined the duplicates); E2E drove a replica rather than the shipped path; `version_test.go` amended outside the D9 carve-out; README documented `--timeout` as applying to the prober when `analyze.go` never passed it. |
| **Hard Gate 3** — Wave 2/3/4 (fix cycle) | 🔧 **FIXED — 5 commits** | `9de113c` version extraction (TIER1_COUNT 0→1, proven on a real WordPress probe); `bf8f38e` dedupe by recommendation ID (3-stack input → 0 duplicates); `9f2706b` field-data warning in `normalizer.go` **plus** the missing `report.Warnings` → stderr loop in `run.go` (without which the warning was unreachable); `2b88019` golden regenerated from the fixed pipeline (12 recs/8 unique/0 tier-1 → **7 recs/7 unique/3 tier-1**); `4b76b84` test proving the sentence reaches stderr from `run()`. Each fix proven by reproduction, not by test colour. |
| **Hard Gate 3** — Wave 2/3/4 (re-audit) | ✅ **REJECT (88%) — 2026-12-03 18:44 (UTC+8)** | Second verifier, same 27-point checklist, explicitly told not to trust prior reports. All four critical areas PASS: tier-1 emits `custom_preset`, no duplicate recommendation IDs, field warning in production and reaching stderr, E2E fidelity confirmed. Single blocker was a hygiene defect I introduced: `a4a081a` recorded `Status: COMPLETED` and dropped the per-phase commit SHAs, violating §10.8 historical immutability. Also caught detector coverage at 89.1% vs the ≥90% KPI. Both fixed in `ced044d`; a follow-up `aa46152` restored accurate status and named the `acs kanban sync` overwrite. |
| **Hard Gate 3** — Wave 2/3/4 (confirmation) | ✅ **PASS(100%) — 2026-12-03 19:27 (UTC+8), confidence 96%** | Third independent verifier, narrow 5-point confirmation. All 8 acceptance criteria VERIFIED, `BLOCKERS: none`, `UNVERIFIED: none`. Re-derived with fresh commands: tree clean (`?? .acs/` only), 11/11 packages / 312 tests / 0 skip, 6/6 E2E, tier-1 emits 2 `custom_preset` recommendations (`wp-defer-render-blocking-css`, `wp-defer-plugin-javascript`) with `version=6.7` / `8.2.18`, all fixtures 0 duplicate IDs, field warning present in `normalizer.go:36` + `run.go:39-41` and absent when field data exists, every package at or above its §6 coverage target with detector confirmed at 95.0%, binary 6,254,744 bytes, schema byte-identical, SSRF exit 2. **Tag authorised by the founder in-session.** |

### Known gaps & non-blocking items (recorded 2026-12-03)

Honest record of what is *not* proven, so a future reader inherits the facts rather than rediscovering them:

1. **`golangci-lint` never executed on this host.** The binary is absent. Every phase DoD line that mentions it is annotated accordingly; the gate belongs to the CI runner (`ci.yml` runs `golangci/golangci-lint-action@v6`). This is a deferred gate, **not** a pass.
2. **NIT G9–G12** from the Bram HG1B audit (`docs/audit/hg1b-bram-audit.md`) remain open. They were explicitly ruled non-blocking at Hard Gate 2 and have not been addressed.
3. **`Meta.psiVersion` / `lighthouseVersion` / `locale` are hardcoded constants** in `internal/engine/engine.go` (`5.0`, `12.6.0`, `en-US`). `RawPSIResponse` carries no version/locale fields and the contract is frozen, so there is no injectable source. Revisit in v0.2 when the raw contract can carry them.
4. **`DetectedStack.Version` is never populated** by the detector, so version-gated `custom_preset` rules cannot activate from a live probe. E2E scenario 1 covers this by asserting tier-1 directly via `rules.Evaluate` with an explicit `6.7.0` version. A real fix belongs in Phase 03 and would require re-opening Wave 1.
5. **`StackPack` returns a shallow copy** — map entries are isolated but `Steps` slices alias embedded data. Safe for the read-only consumption the rule engine does; would matter only if a consumer mutated steps in place.

> **2026-11-29 — Hard Gate 2 approval stamp:** Blocker **G1–G8 semuanya TERTUTUP** dan diverifikasi oleh re-audit independen Bram (HG1B PASS 97%). NIT **G9–G12 tetap terbuka sebagai polish non-blocking** dan tidak menghalangi eksekusi. PRD **APPROVED** oleh CEO (principal Anke) pada Hard Gate 2. Milestone berikutnya: Wave 1 execution dispatch (Phase 01 contract freeze) → Hard Gate 3 per-wave verifier.

### Audit Trail — Hard Gate 1 Run 1 (`AUDIT-2026-11-29-velomet-prd-hg1-1009`)

**Verdict:** `REJECT`, confidence **78%** (self-assess sebelumnya 92%; drift 14 poin).
**Metode:** architect read-only, 4 checkpoint wajib (CP1 inventaris → CP2 index+P01 → CP3 P02-P05 → CP4 verdict). Nol file ditulis.

**Blocker yang ditemukan dan sudah dipulihkan:**

| # | Defect | Severity | Remediation diterapkan |
|---|---|---|---|
| B1 | Wave 2 tidak akan compile: `Clock` dipakai P02/P06, tidak didefinisikan siapa pun | BLOCKING | `internal/contract/clock.go` ditambahkan ke P01 |
| B2 | `ProbeData.ErrCode` dirujuk P02 tapi tidak ada di struct | BLOCKING | Sinyal D5 diseragamkan ke error bertipe; `ErrCode` dihapus sebagai mekanisme ganda |
| B3 | Test conformance schema butuh validator non-stdlib, D1 melarangnya | BLOCKING | D1 diperbarui: + `santhosh-tekuri/jsonschema/v6` (test-only); KPI jadi 3 deps |
| B4 | `//go:embed ../../schemas/...` ilegal di Go | BLOCKING | `internal/contract/schema.go` + salinan mirror + `schema_test.go` |
| B5 | `pageSummary.totalBytes`/`requestCount` wajib schema, tidak ada produsen | BLOCKING | Derivasi ditetapkan: `total-byte-weight` dan `network-requests` |
| B6 | 9 tipe di daftar freeze tidak pernah didefinisikan (`FieldMetric.distributions` dkk) | BLOCKING | Blok tipe lengkap ditulis di P01 §4 |
| O1 | P05 dan P06 sama-sama mengklaim `engine_report_wordpress.json` | BLOCKING (ownership) | D7: fixture dipisah per phase |
| O2 | P06 wajib mengedit `main.go`/`version.go` milik P01, tidak diakui | BLOCKING (ownership) | D9: carve-out `[AMEND]` eksplisit di §4 |
| M1-M10 | `clock.go`, `schema.go`, `cases/*`, `testdata/*`, `e2e_test.go`, `ci.yml`, `biome.json`, `CLAUDE.md`, `RuleSpec`, `StackPackAudit`, `Prober` adapter, fixture contents | REMEDIATION | Semua diberi pemilik + target list |
| C1-C6 | 6 pelanggaran batas P9 (≤2 file/chunk) | REMEDIATION | Chunk dipecah di P01, P04, P06 |
| X1 | `formatter.Write` dipanggil di `engine.AnalyzeURL` (melanggar pure-library) | REMEDIATION | D10: formatting pindah ke `run()` |
| X2 | `PresetIDs []string` bertentangan dengan flag tunggal PDF | REMEDIATION | D8: `PresetID string` |
| X3 | Presedensi BYOK kontradiktif; `PSI_API_KEY` hilang dari flag surface | REMEDIATION | D6 dipertegas jadi satu urutan |

**Deviasi orkestrasi (tetap dicatat):** upaya pertama architect (`daan-architect`) dihentikan pada SLA 16 menit tanpa satu pun output. DAG versi pertama disusun Lead Orchestrator dari laporan 4 spesialis, dan audit inilah yang membuktikan biayanya: 78% vs 92% yang diklaim. Run 2 menggantikan proses, bukan hasilnya — DAG tetap sama secara topologi, yang berubah adalah kelengkapan kontrak dan kepemilikan file.

### Audit Trail — Hard Gate 3 Wave 1 (`9cba8ce`)

**Scope:** Wave 1 = Phase 01 (`d2a9416` contract freeze) + Phase 01b (`9cba8ce` schema embed & CLI skeleton).
**Verifier:** independen, 16-item matrix.
**Final verdict:** `PASS(100%)` setelah targeted re-verification.

**Bukti fungsional (semua hijau sebelum verdict final):**

| Item | Evidence |
|---|---|
| Coverage | `internal/contract` 100.0%, `cmd/velomet` 95.0% |
| Test suite | 19 pass, 0 skip; `-race` clean |
| Static checks | `gofmt` clean, `go vet` clean |
| Binary | 1,413,272 B (1.35 MB) — jauh di bawah KPI 18 MB |
| Schema integrity | output `schema` byte-identical dengan `schemas/engine-report.v1.schema.json`; mirror `diff` kosong |
| Exit taxonomy | hanya 0 dan 2 (sesuai D4; exit 1 reserved) |
| Dep minimalism | tepat 3 direct deps |

**Blocker awal (verdict pertama `REJECT`, keduanya hygiene-only, bukan fungsional):**

| # | Blocker | Closure Evidence |
|---|---|---|
| B1 | Plaintext credential `.claude/settings.json.bak` | File dihapus; `git log -S` kosong → dikonfirmasi tidak pernah masuk git history |
| B2 | Phase 01b belum di-commit | Diselesaikan via `9cba8ce` (code, 6 file, 612 insertions) |

**Commit chain:**
- `9cba8ce` — `feat(contract): embed engine report schema and add cli skeleton [phase-01b]` (kode: `internal/contract/schema.go`, schema mirror, `schema_test.go`, `cmd/velomet/{main,version,version_test}.go`).
- `78dc7ca` — `docs(plans): reconcile velomet-core MVP [phase-01b]` (bookkeeping checkbox plan-file).

**Status:** Hard Gate 3 Wave 1 `PASS(100%)` dan HG3 Wave 1c `PASS(100%)`; Wave 2 UNLOCKED (Phase 02, Phase 03, Phase 05 siap diparalelkan). Riwayat: revisi D15 (2026-12-01) menyisipkan Phase 01c dan sempat mengunci ulang Wave 2 — kekunci itu kini dibuka oleh HG3 1c PASS(100%) (`7fa3cc8`).
