# Phase 06b: Fixtures, E2E, Release & Repo Hygiene

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/test/e2e_test.go`, `internal/test/fixtures/*`, `.github/workflows/release.yml`, `.github/workflows/ci.yml`, `README.md`, `CHANGELOG.md`, `CLAUDE.md` **[AMEND]**, `biome.json` **[DELETE]**, `web/` **[DELETE]**
**Parallel Wave:** Wave 4b (berurutan setelah Phase 06a — butuh pipeline engine+CLI selesai)
**Author:** Daan Soedirman (architect, Divisi 1) & Anke van der Meer
**Authoring CLI:** `claude`
**Status:** ✅ Done (`e2a5a4a`)
**Completed Date:** 2026-12-03 (UTC+8)
**Created:** 2026-11-29 (UTC+8)
**Duration:** –

> **Catatan revisi G2 (2026-11-29).** Fase ini adalah paruh **fixtures + E2E + release + docs** dari
> pemisahan `phase-06` lama (`phase-06` kini SUPERSEDED). Lihat `phase-06a` untuk engine + CLI.
> Audit Bram (`docs/audit/hg1b-bram-audit.md`, G2) menetapkan pemisahan ini wajib untuk mematuhi P9.

---

## 🎯 1. Objective & Scope

Membuktikan keenam skenario E2E index §7 dengan fixture lengkap, mem-publikasikan rilis 0.1.0 +
schema, dan membersihkan sisa repo (`web/`, `biome.json`, `CLAUDE.md`).

- **In-Scope**:
  - [x] Fixture E2E lengkap + 6 skenario index §7 (`e2e_test.go`, build tag `integration`).
  - [x] Release workflow cross-compile static + publikasi schema; CI (`go vet`, `golangci-lint`, `go test -race`).
  - [x] `README.md` + `CHANGELOG.md` entri `0.1.0`.
  - [x] `web/` [DELETE] (D2), `biome.json` [DELETE] (yatim), `CLAUDE.md` [AMEND] (hapus `npm test`/`biome check`).
- **Out-of-Scope**:
  - Engine/CLI wiring — milik Phase 06a.
  - Homebrew/npm packaging; `velomet serve` (v0.2+).

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. `internal/test/fixtures/*` milik **P06 eksklusif** (D7) — tidak ada wave lain menulis path ini. Dipegang oleh fase 06b.
2. E2E memakai build tag `integration`; menjalankan binary hasil `run()` (Phase 06a) terhadap transport terinjeksi.
3. Release workflow mem-build 4 platform (linux/darwin × amd64/arm64), `CGO_ENABLED=0`, dan mengunggah `schemas/engine-report.v1.schema.json`.
4. `web/` dan `biome.json` dihapus di sini (bukan Phase 01) agar blast radius git terpisah dan mudah di-revert.

### Leak scan (G6 — RESOLVED, dicatat di sini untuk jejak audit)
`TestReportHasNoSecret` (KPI §6 / §10.1) kini **bertempat di `phase-06a` `cmd/velomet/run_test.go`**
dengan pendekatan sentinel key — bukan di fase ini — karena `run()` adalah satu-satunya titik yang
mengamati stdout+stderr+`errors[]` penuh. Pasangannya `TestRedactionOnPSIError` bertempat di `phase-02`
`internal/psi/client_test.go`. E2E fase ini tetap boleh menegaskan ulang ketiadaan sentinel pada jalur
integrasi, tetapi penegakan unit kebocoran adalah milik `phase-06a` (G6).

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge
```text
 velomet · e2e + release
 6 scenarios -> static binary (4 platforms) + schema publish
```

#### 2. Tampilan Terminal Output Eksekusi Realistis
```text
$ go test -tags integration -run TestE2E ./internal/test/...
=== RUN   TestE2E/wordpress_cloudflare_happy_path
=== RUN   TestE2E/nextjs_third_party_majority
=== RUN   TestE2E/crux_field_absent
=== RUN   TestE2E/psi_error_boundary
=== RUN   TestE2E/prober_transient_degrade
=== RUN   TestE2E/ssrf_redirect_metadata
--- PASS: TestE2E
PASS
ok  	velomet-core/internal/test	1.284s

$ CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tmp/velomet ./cmd/velomet && ls -l /tmp/velomet
-rwxr-xr-x 1 user user 12.4M /tmp/velomet
```

---

## 📋 4. Technical Contracts & Data Schemas

Tidak ada tipe Go baru di fase ini — hanya aset data (fixture JSON/HTML/bin), workflow YAML, dan docs.
Fixture mengikuti bentuk yang dikonsumsi `e2e_test.go` dan engine (`RawPSIResponse`, `ProbeData`).

Fixture yang dimiliki (D7, eksklusif):
`psi_ok_mobile.json`, `psi_no_field.json`, `tower_429.json`, `html_wordpress.html`,
`gzip_bomb.bin`, `engine_report_wordpress.json`.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)** — `e2e_test.go` (build tag `integration`): 6 skenario index §7, ditulis lebih dulu, GAGAL tanpa fixture + binary.
2. **Langkah 2 (GREEN)** — tambahkan fixture; keenam skenario hijau.
3. **Langkah 3 (REFACTOR)** — workflow idempoten; docs sinkron dengan flag surface final.

---

## 📦 5b. Micro-Chunk Dispatch Units

> Batas P9: ≤4 chunk/fase, ≤2 file/chunk, 1 domain/chunk. Fixture dihitung sebagai aset data yang
> menemani file test pada chunk yang sama (sesuai preseden §5b Phase 06 lama).

### 📦 Chunk 1: E2E suite + fixtures
- **Target File(s):** `internal/test/e2e_test.go` [NEW], `internal/test/fixtures/*` [NEW]
- **Domain:** `velomet-core/internal/test`
- **Scope Boundary:** 6 skenario index §7 + seluruh fixture (D7 eksklusif). Aset data menemani file test.

### 📦 Chunk 2: Release & CI workflow
- **Target File(s):** `.github/workflows/release.yml` [NEW], `.github/workflows/ci.yml` [NEW]
- **Domain:** `velomet-core/release`
- **Scope Boundary:** `release.yml` cross-compile 4 platform + publish schema; `ci.yml` = go vet + golangci-lint + go test -race.

### 📦 Chunk 3: Docs
- **Target File(s):** `README.md` [NEW], `CHANGELOG.md` [NEW]
- **Domain:** `velomet-core/release`
- **Scope Boundary:** `CHANGELOG.md` entri `0.1.0` timestamp `YYYY-MM-DD HH:MM (UTC+8)`.

### 📦 Chunk 4: Repo hygiene
- **Target File(s):** `CLAUDE.md` **[AMEND]** (+ `web/` [DELETE], `biome.json` [DELETE])
- **Domain:** `velomet-core/release`
- **Scope Boundary:** hapus `web/` (D2) dan `biome.json` (yatim); `CLAUDE.md` kehilangan `npm test`/`biome check`. File inti yang di-edit = `CLAUDE.md`; dua lainnya penghapusan.

**Verifikasi P9:** 4 chunk, ≤2 file inti/chunk (fixture = aset data menemani test; penghapusan = non-core). ✅

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] `e2e_test.go` ditulis lebih dulu dan terbukti GAGAL.
- [x] Enam skenario E2E index §7 lolos; log dilampirkan ke Kanban Tab 4.
- [x] `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/velomet` sukses, ukuran ≤18 MB. — 6,250,648 bytes.
- [x] `web/` terhapus; `git status` bersih setelah commit.
- [x] `velomet schema` memancarkan schema identik byte dengan `schemas/engine-report.v1.schema.json`.
- [x] Release workflow mem-build 4 platform (linux/darwin × amd64/arm64) + mengunggah schema.
- [x] `CHANGELOG.md` entri `0.1.0` dengan timestamp `YYYY-MM-DD HH:MM (UTC+8)`.
- [x] Atomic commit: `chore(release): add e2e suite, release workflow and repo hygiene [phase-06b]` (`e2a5a4a`; gofmt lanjutan `ef8fabc`, kompaksi test `72de0ea`).
- [x] `index.md` status ✅ COMPLETED + tanggal + duration (fase terakhir Wave 4).
