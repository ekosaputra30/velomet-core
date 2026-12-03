# Phase 02: PSI Client, NetGuard & Pre-flight Prober

**Parent Plan:** [`index.md`](./index.md)
**Target Modul / File:** `internal/netguard/guard.go`, `internal/netguard/guard_test.go`, `internal/psi/client.go`, `internal/psi/backoff.go`, `internal/psi/client_test.go`, `internal/psi/backoff_test.go`, `internal/prober/prober.go`, `internal/prober/prober_test.go`
**Parallel Wave:** Wave 2A (paralel dengan 2B dan 2C)
**Author:** Anke van der Meer & Lead Orchestrator
**Authoring CLI:** `claude`
**Status:** ✅ Done (`32dbb95`)
**Completed Date:** 2026-12-03 (UTC+8)
**Created:** 2026-11-29 09:34 (UTC+8)
**Duration:** –

---

## 🎯 1. Objective & Scope

Satu-satunya fase yang boleh membuka koneksi jaringan keluar. Menghasilkan dua sumber data mentah untuk pipeline: respons PSI v5 dan sinyal prober HTTP, plus guard SSRF yang menjadi gerbang tunggal kedua aliran tersebut.

- **In-Scope**:
  - [x] `internal/netguard/`: guard SSRF dial-time + per-hop redirect, dipakai prober **dan** opsional oleh PSI client.
  - [x] `internal/psi/`: client PSI v5 dengan BYOK header-only, backoff 429/500, injeksi clock/sleeper, injeksi `*http.Client`.
  - [x] `internal/prober/`: HEAD + GET ≤128 KB, ekstraksi sinyal, benzinkan degradasi vs fatal.
- **Out-of-Scope**:
  - Klasifikasi stack (Phase 03) — prober hanya mengumpulkan sinyal mentah.
  - Normalisasi metrik (Phase 03).
  - Wiring CLI (Phase 06) — fase ini unit-test only, tidak ada `main`.

---

## 🏛️ 2. Architectural Design & Implementation Detail

Ground-Truth Baseline:
1. Tipe `ProbeData` dan `RawPSIResponse` dibekukan di Phase 01; fase ini **hanya mengonsumsi**, tidak mengubah (pelanggaran = kembali ke Wave 1).
2. PDF §3.2 mewajibkan blokir `127.0.0.0/8`, `::1`, `169.254.0.0/16`, dan metadata endpoint. Temuan security (Dirk): guard naif "resolve → cek → dial dengan hostname" dapat ditembus DNS rebinding, sehingga validasi **wajib** terjadi di dalam `Dialer.Control` (dipanggil setelah resolusi, per koneksi) dan diulang per hop lewat `CheckRedirect`.
3. Rujukan: `.agents/rules/anti-leak-compliance.md` §1, §3.

### Desain guard SSRF (`internal/netguard/guard.go`)
```go
// Guard dipasang pada Transport. Dua lapis, keduanya wajib.
func NewTransport(base *http.Transport) *http.Transport
//   base.DialContext = (&net.Dialer{Timeout: 5 * time.Second,
//       Control: rejectNonPublicControl}).DialContext
//   CheckRedirect: validasi scheme == http|https, lalu validasi host
//                  (guard per-hop; jangan mengizinkan 302 -> metadata)

func rejectNonPublicControl(network, address string, _ syscall.RawConn) error
//   ip := netip.ParseAddr(hostFromAddress(address))
//   ip = ip.Unmap()                      // ::ffff:127.0.0.1 -> 127.0.0.1
//   if !ip.IsValid()           -> ErrSSRF
//   if ip.IsLoopback()         -> ErrSSRF  (127/8, ::1)
//   if ip.IsPrivate()          -> ErrSSRF  (10/8, 172.16/12, 192.168/16)
//   if ip.IsLinkLocalUnicast() -> ErrSSRF  (169.254/16, fe80::/10)
//   if ip.IsLinkLocalMulticast()||ip.IsInterfaceLocalMulticast() -> ErrSSRF
//   if isCGNAT(ip)             -> ErrSSRF  (100.64.0.0/10)
//   if isNAT64(ip)             -> ErrSSRF  (64:ff9b::/96)
//   if ip.IsUnspecified()      -> ErrSSRF  (0.0.0.0, ::)
//   return nil
```
**Aturan keras:** validasi dilakukan pada `netip.Addr` hasil resolusi, **tidak pernah** pada string host.

**Koreksi klaim (audit NIT):** bentuk `2130706433` dan `0x7f.1` **tidak** ternormalisasi oleh resolver pure-Go di bawah `CGO_ENABLED=0` — resolver sistem (cgo) yang mengurai bentuk aneh itu, dan build kita cgo-free. Karena itu kasus-kasus ini **wajib diuji di lapisan `netip.ParseAddr` secara eksplisit**, bukan diklaim "otomatis ternormalisasi oleh resolusi". `[::ffff:127.0.0.1]` tetap tertangani karena `Unmap()` bekerja pada `netip.Addr`. Bila `netip.ParseAddr` menolak bentuk desimal/hex, itu perilaku yang benar: input tidak valid ditolak, bukan ditebak.

### Desain PSI client (`internal/psi/client.go`)
- Endpoint: `https://www.googleapis.com/pagespeedonline/v5/runPagespeed`.
- Parameter: `url`, `strategy`, `category=performance&category=accessibility&category=best-practices&category=seo`.
- Key: header `X-Goog-Api-Key` **saja** (REQ-07/D6). Tidak pernah `?key=`.
- Redaksi: semua error dibungkus `redact(err, key)` sebelum keluar; tidak pernah memformat `*url.Error` mentah.
- Presedensi (D6, satu urutan saja — versi lama kontradiktif): **`--api-key-file` > `--api-key` > `PSI_API_KEY`**. Sumber eksplisit mengalahkan env; env hanya dipakai bila tidak ada flag sama sekali. `PSI_API_KEY` wajib muncul di permukaan flag `velomet analyze --help`.
- Timeout: dari flag `--timeout` (default 60 s) lewat `context.WithTimeout`.

### Desain backoff (`internal/psi/backoff.go`)
```go
type Sleeper interface{ Sleep(ctx context.Context, d time.Duration) error }
// Rand adalah seam injektabel; default (nil) -> math/rand.Float64.
// Sumber rand GLOBAL dilarang di code-path backoff — jitter harus dapat
// dideterministikkan oleh test (G7).
// attempt 0..2: delay = min(MaxBackoff, BaseBackoff * 2^attempt) * jitter
// jitter = 0.5 + opts.rand()*0.5   -> rentang [0.5, 1.0) * base
//   rand()==0  -> jitter 0.5  (batas bawah, delay == 0.5*base)
//   rand()->1  -> jitter -> 1.0 (batas atas, delay -> 1.0*base, eksklusif)
```
Retry hanya untuk 429 dan 500. 400/403/404 langsung `E_PSI_UPSTREAM` tanpa retry.

> **Catatan revisi G7 (2026-11-29) — seam rand injektabel.** Audit Bram
> (`docs/audit/hg1b-bram-audit.md`, G7) menemukan jitter memakai `rand.Float64()` global
> sementara `psi.Options` hanya mengekspos `Sleep`/`Clock` — tak ada seam rand, sehingga
> `TestJitterLowerBound`/`TestJitterUpperBound` tidak dapat mengontrol rand dan output
> nondeterministik. Ditambahkan field `Rand func() float64` ke `psi.Options` (nil ⇒
> `math/rand.Float64`); test menyuntik `Rand: func() float64 { return 0 }` dan
> `func() float64 { return math.Nextafter(1, 0) }` untuk mengunci kedua batas.

### Desain prober (`internal/prober/prober.go`)
- Paralel dengan PSI (PDF §3.2) — pemanggilan paralel dilakukan di Phase 06; prober sendiri sinkron.
- `DisableCompression = true`, `Accept-Encoding: identity`.
- Bila server tetap mengirim `Content-Encoding`, decode dibatasi `io.LimitReader(body, 1024)` lalu dibuang.
- Cap total body: `io.LimitReader(resp.Body, 131072)`.
- Ekstraksi sinyal: `Server`, `X-Powered-By`, `CF-Cache-Status`, `CF-Ray`, `X-LiteSpeed-Cache`, `X-Vercel-Id`, `Set-Cookie` → **nama saja**; HTML `<meta name="generator">`, path `/_next/static/`, `/wp-content/`, `/_astro/`, `/build/assets/`, `data-v-*`.
- Klasifikasi hasil (D5 — **satu mekanisme saja, tidak ada `ErrCode`**):
  - Signature: `func Probe(ctx context.Context, rawURL string, opts Options) (*contract.ProbeData, error)`.
  - Guard menolak → kembalikan `netguard.ErrSSRF` sebagai `error` (fatal). `ProbeData` tidak dikembalikan; pemanggil → exit 2, `errors[].code = E_SSRF_BLOCKED`.
  - Timeout/TLS/dial gagal → kembalikan `(&contract.ProbeData{Degraded: true, DegradedWhy: "..."}, nil)`. Not a fatal error; pemanggil → `warnings[]`, exit 0.
  - **`contract.ProbeData` sengaja tidak punya field `ErrCode`** — mekanisme ganda (field + error) adalah sumber bug dan sudah dihapus oleh audit T-series. P06 yang memetakan `netguard.ErrSSRF` → `contract.CodeSSRFBlocked`.

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge
```text
 velomet · probe + psi
 [=====>            ]  fetching signals
```

#### 2. Tampilan Terminal Output Eksekusi Realistis
```text
$ go test -run TestSSRF -v ./internal/netguard/
=== RUN   TestSSRFBlocked
=== RUN   TestSSRFBlocked/loopback_v4
=== RUN   TestSSRFBlocked/loopback_v6
=== RUN   TestSSRFBlocked/link_local_metadata
=== RUN   TestSSRFBlocked/decimal_encoded
=== RUN   TestSSRFBlocked/redirect_to_metadata
--- PASS: TestSSRFBlocked (0.00s)
    --- PASS: TestSSRFBlocked/loopback_v4
    --- PASS: TestSSRFBlocked/loopback_v6
    --- PASS: TestSSRFBlocked/link_local_metadata
    --- PASS: TestSSRFBlocked/decimal_encoded
    --- PASS: TestSSRFBlocked/redirect_to_metadata
PASS
ok  	velomet-core/internal/netguard	0.012s

$ go test -run TestBodyCap -v ./internal/prober/
--- PASS: TestBodyCapAndEncoding (0.00s)
    --- PASS: .../plain_bomb
    --- PASS: .../gzip_bomb
    --- PASS: .../lying_content_length
```

---

## 📋 4. Technical Contracts & Data Schemas

```go
// internal/netguard
var ErrSSRF = errors.New("netguard: target resolves to a non-public address")

// internal/psi
type Options struct {
    APIKey   string
    FileKey  string
    Strategy string            // "mobile"|"desktop"
    Timeout  time.Duration
    BaseURL  string            // injectable for tests
    HTTP     *http.Client      // injectable; nil -> netguard transport
    Sleep    Sleeper           // injectable
    Clock    Clock             // injectable
    Rand     func() float64    // injectable jitter seam (G7); nil -> math/rand.Float64
}

func (c *Client) Fetch(ctx context.Context, url string, opts Options) (*contract.RawPSIResponse, error)

// internal/prober
type Options struct {
    Timeout      time.Duration // default 5s
    MaxHTMLBytes int64         // default 131072
    HTTP         *http.Client
}
func Probe(ctx context.Context, rawURL string, opts Options) (*contract.ProbeData, error)
```

Kontrak perilaku yang **tidak boleh berubah** setelah fase ini:
- Prober tidak pernah menulis nilai cookie ke `ProbeData`.
- PSI client tidak pernah menaruh key di URL, error, atau log.
- Retry maksimum 3 attempt, hanya 429/500.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

1. **Langkah 1 (RED)**:
   - `internal/netguard/guard_test.go`:
     - `TestSSRFBlocked` tabel 14 kasus: `127.0.0.1`, `127.1`, `[::1]`, `10.0.0.5`, `172.16.0.1`, `192.168.1.1`, `169.254.169.254`, `[fe80::1]`, `100.64.0.1`, `[64:ff9b::7f00:1]`, `0.0.0.0`, `2130706433`, `[::ffff:127.0.0.1]`, `0x7f.1`. Setiap kasus: diasumsikan satu listener `httptest` dihitung; assert **0 accept**.
     - `TestRedirectToMetadata`: publik 302 → metadata; assert ditolak di hop 2, 0 koneksi.
     - `TestAllowsPublic`: `93.184.216.34` lolos.
   - `internal/psi/client_test.go`: `TestRedactionOnPSIError` (fake PSI echo key di 429), `TestKeyHeaderOnly` (assert request tidak punya query `key`), `Test429RetryThenSuccess`, `Test500RetryThenSuccess`, `Test400NoRetry`, `TestRetriesExhausted` (attempt == 3, code `E_PSI_RATE_LIMIT`), `TestTimeout` (`E_PSI_TIMEOUT`).
   - `internal/psi/backoff_test.go`: `TestJitterLowerBound` (`Rand: func() float64 { return 0 }` → delay == 0.5*base, deterministik), `TestJitterUpperBound` (`Rand: func() float64 { return math.Nextafter(1, 0) }` → delay < base), `TestContextCancelDuringSleep`. Seam `Options.Rand` membuat kedua batas jitter deterministik (G7); tanpa injeksi, default `math/rand.Float64`.
   - `internal/prober/prober_test.go`: `TestBodyCapAndEncoding` (plain/gzip/brotli/lying-length: byte dibaca ≤1024 untuk encoded), `TestCookieValueNeverPersisted` (sentinel), `TestDegradeOnTimeout` (Degraded=true, tidak fatal), `TestFatalOnSSRF`, `TestSignalExtraction` (header + meta generator + asset path).
   - Jalankan → GAGAL.
2. **Langkah 2 (GREEN)** — implementasi minimal per paket sampai hijau.
3. **Langkah 3 (REFACTOR)** — `gofmt`, file ≤300 LOC, tidak ada `net/http.Get` global, semua transport terinjeksi.

---

## 📦 5b. Micro-Chunk Dispatch Units

### 📦 Chunk 1: SSRF guard
- **Target File(s):** `internal/netguard/guard.go` [NEW], `internal/netguard/guard_test.go` [NEW]
- **Domain:** `velomet-core/internal/netguard`

### 📦 Chunk 2: PSI client + redaction
- **Target File(s):** `internal/psi/client.go` [NEW], `internal/psi/client_test.go` [NEW]
- **Domain:** `velomet-core/internal/psi`

### 📦 Chunk 3: Backoff
- **Target File(s):** `internal/psi/backoff.go` [NEW], `internal/psi/backoff_test.go` [NEW]
- **Domain:** `velomet-core/internal/psi`

### 📦 Chunk 4: Prober
- **Target File(s):** `internal/prober/prober.go` [NEW], `internal/prober/prober_test.go` [NEW]
- **Domain:** `velomet-core/internal/prober`

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Setiap paket dimulai dari test yang terbukti GAGAL (TDD RED).
- [x] `go test -race -count=1 ./internal/netguard/... ./internal/psi/... ./internal/prober/...` 100% pass, 0 skip.
- [x] Tidak ada unit test yang membuka koneksi non-loopback (dibuktikan dengan dial-blocker helper).
- [x] `TestSSRFBlocked` menutup 14 kasus; `TestRedirectToMetadata` membuktikan 0 accept.
- [x] `TestCookieValueNeverPersisted` hijau; grep sentinel di output JSON = 0.
- [x] `TestKeyHeaderOnly` membuktikan key tidak pernah di query string.
- [x] `gofmt -l`, `go vet`, `golangci-lint` bersih.
- [x] Tidak ada file di luar batas air-gapped fase ini.
- [x] Atomic commit: `feat(psi): add ssrf guard, psi client and bounded prober [phase-02]`.
