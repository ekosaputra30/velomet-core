# Phase 01c: Repo Tooling Gate

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `.github/workflows/ci.yml`, `.golangci.yml`, `justfile`, `.editorconfig`
**Parallel Wave:** Wave 1c (sequential setelah Phase 01b; **blocking** untuk Wave 2)
**Author:** Daan Soedirman (architect, Divisi 1) & Anke van der Meer
**Authoring CLI:** `claude`
**Status:** 🟢 Executed (Group A green; Group B deferred to CI runner)
**Completed Date:** 2026-12-01 (UTC+8)
**Created:** 2026-12-01 (UTC+8)
**Duration:** –

> **Catatan revisi D15 (2026-12-01).** Fase ini menutup **tiga artefak toolchain yang tidak punya pemilik di seluruh PRD** — `.github/workflows/ci.yml` yang sempat dilempar ke Phase 06b, `.golangci.yml` yang tidak pernah disebut, dan `justfile` yang mandatnya hidup di `.agents/rules/investigation-protocol.md` tetapi tidak pernah ditugaskan ke fase mana pun — plus `.editorconfig` yang juga yatim. Proposal awal (menarik chunk 2/3/4 `phase-06b` maju ke Wave 1) ditolak oleh critic (Thijs Hendrawan) dengan `VERDICT: REJECT`; lihat `index.md` §1 baris D15 untuk catatan revisi lengkap. Scope akhirnya dipersempit ke opsi minimal-diff atas arahan user: `phase-06b` **tidak disentuh** (tetap 4 chunk) dan `web/`/`biome.json` tetap dihapus di Phase 06.

---

## 🎯 1. Objective & Scope

Menutup celah tooling: memberi repo **gate kualitas yang dapat dieksekusi sejak Wave 1** tanpa satu baris pun kode produk. Fase ini murni kontrak toolchain — empat file konfigurasi di root repo.

**Mengapa fase ini ada.** `index.md` §5 (blast-radius tree), seluruh daftar chunk §5b di setiap fase, dan matriks §8 tidak pernah memberi pemilik untuk `.golangci.yml`, `justfile`, maupun `.editorconfig`. `ci.yml` sendiri sempat diklaim `phase-06b:15` (Chunk 2), tetapi itu berarti gate kualitas baru hidup di Wave 4 — tiga wave eksekusi berjalan tanpa lint, tanpa race test, tanpa vet di CI. Fase 01c memindahkan **kepemilikan** `ci.yml` ke Wave 1c selagi `release.yml` tetap milik `phase-06b`.

- **In-Scope**:
  - [x] `.github/workflows/ci.yml` — vet + gofmt + golangci-lint + `go test -race` + static build, dengan `CGO_ENABLED=0` **hanya** di langkah build (C1).
  - [x] `.golangci.yml` — konfigurasi deterministik untuk `golangci-lint run`.
  - [x] `justfile` — target `fmt`, `vet`, `lint`, `test`, `race`, `build`, `clean`, plus `dev` stub eksplisit.
  - [x] `.editorconfig` — tab-for-Go, 2-space YAML/JSON, UTF-8, final newline.
- **Out-of-Scope**:
  - `.github/workflows/release.yml` (tetap milik `phase-06b` C2).
  - `web/` dan `biome.json` (tetap dihapus di Phase 06; blast radius git terpisah).
  - `CLAUDE.md` (tetap di-AMEND `phase-06b` C4).
  - Wiring `run()` untuk target `just dev` (Phase 06a).
  - `actionlint` (tidak terpasang di host; C4).

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:

1. **`CGO_ENABLED=0` dan `go test -race` saling bertentangan secara prinsip.** `go test -race` menuntut cgo (`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`), sementara KPI `index.md` §6 menuntut binary statis `CGO_ENABLED=0`. Resolusi: workflow menjalankan keduanya sebagai **langkah terpisah dengan env berbeda**. `CGO_ENABLED: 0` dipasang sebagai `env:` tingkat-langkah pada langkah build saja. **Dilarang** menaruhnya di `env:` tingkat job atau workflow — itu akan mematikan langkah `-race`.
2. **`./internal/test/...` belum ada.** Paket itu lahir di `phase-06b` dan filenya membawa build tag `integration`. Menjalankan `go test ./internal/test/...` hari ini keluar 1 dengan `matched no packages`. Workflow memakai `./...` saja; direktori yang seluruh filenya dikecualikan build tag dilewati tanpa error.
3. **Versi linter dipin.** `golangci/golangci-lint-action` diberi input `version: v1.62.2`. `.golangci.yml` memakai skema **v1** (`run:`, `linters: enable:`) — konsisten dengan pin v1. Bila suatu saat pin naik ke v2, `version: "2"` **dan** skema config harus berubah bersamaan (C3).
4. **`gofmt -l .` gagal keras bila ada output.** Langkah CI berbentuk `test -z "$(gofmt -l .)"`, bukan sekadar mencetak daftar file (C5).
5. **`justfile` adalah entrypoint lokal opsional.** Host tidak memasang `just` (terverifikasi via `which just`), sehingga target runner hanya diverifikasi di CI. `dev` sengaja stub `exit 2` sampai `run()` disambungkan Phase 06a — target yang "sukses diam-diam" lebih berbahaya daripada target yang menolak.
6. **`.editorconfig` menetapkan tab untuk Go.** `gofmt` menghasilkan indentasi tab; editor yang memaksa spasi memicu diff `gofmt -l` palsu. `.editorconfig` menghapus kelas drift itu di tingkat editor.
7. **Tidak ada kode produk.** Fase ini tidak menambah file `*.go`; tidak ada `internal/**`, `cmd/**`, atau source yang disentuh.

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge

```text
 velomet · repo tooling gate
 wave 1c -> lint + vet + race + static build (CI) | justfile + editorconfig (local)
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

Verifikasi Group A pada host (tanpa `just`, `golangci-lint`, `actionlint`):

```text
$ python3 -c "import yaml; yaml.safe_load(open('.github/workflows/ci.yml'))"; echo $?
0

$ python3 -c "import yaml; yaml.safe_load(open('.golangci.yml'))"; echo $?
0

$ grep -c '^root = true$' .editorconfig
1

$ grep -oE '^(fmt|vet|lint|test|race|build|clean|dev):' justfile | wc -l
8

$ go vet ./... && echo VET_OK
VET_OK

$ go build ./... && echo BUILD_OK
BUILD_OK

$ go test -race ./... 2>&1 | tail -n 3
ok  	github.com/ekosaputra30/velomet-core/internal/contract	...
ok  	github.com/ekosaputra30/velomet-core/cmd/velomet	...

$ gofmt -l . | wc -l
0

$ grep -nE '^\s*CGO_ENABLED' .github/workflows/ci.yml
      CGO_ENABLED: "0"        # hanya di dalam blok step build, bukan job/workflow
```

Urutan baris log job CI yang diharapkan pada runner (Group B, belum dieksekusi di gate lokal):

```text
Run actions/checkout@v4
Run actions/setup-go@v5
  go-version: 1.23
Run gofmt check            # test -z "$(gofmt -l .)" -> lulus
Run go vet ./...           # lulus
Run golangci/golangci-lint-action@v6   # version v1.62.2 -> 0 issue
Run go test -race ./...    # ok
Run static build           # CGO_ENABLED=0 go build ... -> dist/velomet
```

---

## 📋 4. Technical Contracts & Data Schemas

Tidak ada tipe Go. Kontrak berbentuk file konfigurasi. Domain: `velomet-core/build`.

**Mengapa file-file ini tidak dimiliki fase lain.** `index.md` §5 (blast-radius tree) hanya memiliki entri untuk `internal/`, `cmd/`, `web/`, `biome.json`, `CLAUDE.md`, dan `.github/workflows/{release,ci}.yml`; tidak ada baris untuk `.golangci.yml`, `justfile`, atau `.editorconfig`. Seluruh daftar chunk §5b (Phase 01, 01b, 02, 03, 05, 04a, 04b, 06a, 06b) dan matriks verifikasi §8 juga tidak menyebut ketiganya. `ci.yml` satu-satunya yang punya klaim (di `phase-06b` C2), dan fase ini mengambil alih kepemilikannya ke Wave 1c.

### 4.1 `.github/workflows/ci.yml` — kontrak workflow

| Aspek | Nilai |
|---|---|
| Trigger | `push` ke `main`, semua `pull_request` |
| `permissions` | `contents: read` |
| Runner | `ubuntu-latest` |
| Langkah | `checkout@v4` → `setup-go@v5` (`go-version: "1.23"`, `cache: true`) → gofmt → `go vet ./...` → `golangci-lint-action@v6` (`version: v1.62.2`) → `go test -race ./...` → static build |
| Env `CGO_ENABLED` | `"0"` **hanya** sebagai `env:` pada langkah static build (C1) |
| Path test | `./...` saja — **tidak pernah** `./internal/test/...` (C2) |
| gofmt gate | `test -z "$(gofmt -l .)"` (C5) |

### 4.2 `.golangci.yml` — skema v1

Skema **v1** (`run:`, `linters: enable:`), cocok dengan pin `v1.62.2`.

```yaml
run:
  timeout: 5m
  tests: true

linters:
  enable:
    - errcheck
    - govet
    - ineffassign
    - staticcheck
    - unused
    - misspell

issues:
  max-issues-per-linter: 0
  max-same-issues: 0
```

### 4.3 `justfile` — tabel target

| Target | Recipe | Catatan |
|---|---|---|
| `fmt` | `gofmt -l . && test -z "$(gofmt -l .)"` | gagal bila ada diff |
| `vet` | `go vet ./...` | |
| `lint` | `golangci-lint run` | binary absen di host → Group B |
| `test` | `go test ./...` | |
| `race` | `go test -race ./...` | membuktikan langkah CI |
| `build` | `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/velomet ./cmd/velomet` | |
| `clean` | `rm -rf dist` | |
| `dev` | stub: `echo ... >&2; exit 2` | disambungkan ke `run()` di Phase 06a |

`justfile` memakai sintaks recipe (indentasi tab), **bukan** YAML — lihat DoD Group A untuk substitusi assertion.

### 4.4 `.editorconfig` — tabel kunci

| Scope | Kunci | Nilai |
|---|---|---|
| `[*]` | `charset` | `utf-8` |
| `[*]` | `end_of_line` | `lf` |
| `[*]` | `insert_final_newline` | `true` |
| `[*.go]` | `indent_style` | `tab` |
| `[*.{yml,yaml,json}]` | `indent_style` / `indent_size` | `space` / `2` |
| (root) | `root` | `true` |

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

**Red-Green-Refactor tidak berlaku.** Fase ini tidak menulis satu baris kode Go; tidak ada unit yang bisa dibuat merah. Menciptakan file `_test.go` semu akan melanggar YAGNI dan membuat klaim TDD palsu.

**Substitusi verifikasi (tiga langkah):**
1. **Tulis empat file** sesuai §4 (`ci.yml`, `.golangci.yml`, `justfile`, `.editorconfig`).
2. **Jalankan setiap assertion Group A** (§6) di host dan rekam output nyata — ini menggantikan langkah GREEN.
3. **Run pertama workflow CI di runner** adalah bukti integrasi: `golangci-lint run` dan `just test` baru tereksekusi di sana (Group B), bukan di gate lokal. Gate PASS tidak boleh diklaim atas langkah Group B.

Tidak ada file test Go yang diciptakan di fase ini.

---

## 📦 5b. Micro-Chunk Dispatch Units

> Batas P9: ≤4 chunk/fase, ≤2 file/chunk, 1 domain/chunk. Fase ini 2 chunk, domain tunggal `velomet-core/build`.

### 📦 Chunk 1: CI gate
- **Target File(s):** `.github/workflows/ci.yml` [NEW], `.golangci.yml` [NEW]
- **Domain:** `velomet-core/build`
- **Scope Boundary:** CI menjalankan vet + gofmt + golangci-lint + race test + static build. `.golangci.yml` adalah config yang membuat `golangci-lint run` deterministik. Tidak ada kode produk.

### 📦 Chunk 2: Task runner & editor contract
- **Target File(s):** `justfile` [NEW], `.editorconfig` [NEW]
- **Domain:** `velomet-core/build`
- **Scope Boundary:** `justfile` menyediakan target `fmt`, `vet`, `lint`, `test`, `race`, `build`, `clean`, plus `dev` stub eksplisit sampai Phase 06a menyambungkan `run()`. `.editorconfig` memaku tab-for-Go, 2-space YAML/JSON, UTF-8, final newline.

**Verifikasi P9:** 2 chunk, ≤2 file/chunk, 1 domain. ✅

---

## ✅ 6. Definition of Done (DoD) Checklist

DoD dipisah **tegas** menjadi dua grup. Host memiliki `go`, `git`, `python3`; **tidak** memiliki `just`, `golangci-lint`, `actionlint` (terverifikasi via `which`). Verifier **dilarang** menandai gate PASS atas langkah Group B yang belum tereksekusi.

**Group A — terverifikasi lokal (semua wajib lulus):**
- [x] `.github/workflows/ci.yml` eksis dan ter-parse: `python3 -c "import yaml,sys; yaml.safe_load(open('.github/workflows/ci.yml'))"` keluar 0.
- [x] `.golangci.yml` eksis dan ter-parse YAML dengan metode yang sama.
- [x] `justfile` eksis dan memuat 8 nama target (`fmt`, `vet`, `lint`, `test`, `race`, `build`, `clean`, `dev`) — assertion substitusi karena sintaks recipe justfile bukan YAML; `just --list` ditunda ke Group B.
- [x] `.editorconfig` eksis dan memuat `root = true`.
- [x] `go vet ./...` bersih.
- [x] `go build ./...` bersih.
- [x] `go test -race ./...` hijau (membuktikan langkah test CI akan bekerja).
- [x] `gofmt -l .` tidak menghasilkan output.
- [x] Tidak ada file di repo yang menaruh `CGO_ENABLED=0` di level job/workflow (assertion grep: hanya di dalam blok step build).

**Group B — ditunda ke CI runner (BUKAN bagian gate fase ini):**
- `golangci-lint run` — binary absen di host; dipasang oleh action di runner.
- `just test` — binary absen di host.
- `actionlint` — binary absen di host dan sengaja tidak ditambahkan (C4).

- [x] Tidak ada file `.go`, `internal/**`, atau `cmd/**` yang dibuat/diubah fase ini.
- [ ] Atomic commit: `chore(build): add ci gate, golangci config, justfile and editorconfig [phase-01c]`.
