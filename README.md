# velomet

`velomet` turns a generic Google PageSpeed Insights (PSI API v5) report into
framework-specific performance recommendations. Instead of "reduce unused
JavaScript", it names the stack, the offending asset and the exact fix — and it
refuses to give framework advice when most of the wasted bytes come from
third-party tags.

- **Single static binary.** Go standard library first, `CGO_ENABLED=0`, no
  runtime dependencies, no local Lighthouse install.
- **Contract-first output.** Every report is validated against
  [`schemas/engine-report.v1.schema.json`](schemas/engine-report.v1.schema.json)
  (schema `1.0.0`).
- **Anti-hallucination by design.** Three-tier recommendation resolution
  (`custom_preset` → `psi_stack_pack` → `lh_pack_fallback`), first-vs-third-party
  filtering, an edge-cache conflict guard, and a SemVer matrix per preset.
- **Deterministic.** Injected clock and stable ordering make reports
  byte-reproducible after scrubbing `fetchedAt` and `analysisDurationMs`.

## Requirements

- Go 1.23 or newer (build from source)
- A PSI API key is optional. Keyless requests are allowed but rate-limited by
  Google; expect `E_PSI_RATE_LIMIT` under load.

## Install (build from source)

```sh
git clone https://github.com/ekosaputra30/velomet-core.git
cd velomet-core
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o velomet ./cmd/velomet
```

That produces a self-contained binary (well under the 18 MB budget). Move it
anywhere on your `PATH`.

## Usage

`velomet analyze <url>` turns one public URL into one report. Full flag table,
worked examples, error codes and troubleshooting live in the
**[CLI reference](docs/CLI-REFERENCE.md)**.

See [docs/CLI-REFERENCE.md](docs/CLI-REFERENCE.md) for the full command reference.

```text
velomet analyze <url> [flags]
velomet version
velomet schema
```

### `velomet analyze`

Fetches PSI data and probes the page concurrently, then writes one report to
stdout. Logs, warnings and errors go to stderr, so stdout stays machine-safe.

| Flag | Values | Default | Meaning |
|---|---|---|---|
| `--preset` | `auto`, `wordpress`, `nextjs`, `vue`, `laravel` | `auto` | Manual override; forces a stack at confidence 1.00 with source `manual_override`. `auto` detects from probe signals. |
| `--strategy` | `mobile`, `desktop` | `mobile` | PSI strategy. |
| `--format` | `pretty`, `json`, `md` | `pretty` | `pretty` is an ASCII terminal report, `json` is one line matching the schema, `md` is a GFM document with full recipes. |
| `--api-key` | string | — | PSI API key. Deprecated: the value is visible in `ps` and shell history. |
| `--api-key-file` | path | — | Read the key from a file. The file must be mode `0600` (group/world-readable files are rejected). |
| `--timeout` | duration | `60s` | Request timeout for PSI and the probe. |

Flags may appear before or after the URL.

```sh
# JSON report for CI
velomet analyze https://example.com --format json > report.json

# WordPress-specific terminal report
velomet analyze https://example.com --preset wordpress --format pretty

# Markdown report with full fix recipes
velomet analyze https://example.com --format md > report.md
```

### Progress on stderr

Every run writes progress and per-attempt PSI diagnostics to stderr, so stdout
stays report-only. A successful run looks like:

```text
velomet: analyzing (strategy=mobile)
velomet: psi attempt 1/3 start
velomet: psi attempt 1/3 status=200 type=application/json length=unknown bytes=1015123 elapsed=30.4s outcome=ok
velomet: analysis complete (recommendations=3, warnings=1)
```

The `outcome` label is one of `ok`, `oversized`, `html_like`, `invalid_json`,
`http_error`, `retry` or `read_error`. Diagnostics never contain the API key,
the target URL, or any response body. See
[Progress and PSI diagnostics](docs/CLI-REFERENCE.md#progress-and-psi-diagnostics)
for what each field and outcome means.

### BYOK precedence

Exactly one key wins, in this order:

1. `--api-key-file`
2. `--api-key`
3. `PSI_API_KEY` environment variable

The key is sent only in the `X-Goog-Api-Key` request header. It is never placed
in a query string, the report, warnings, errors or stderr.

```sh
printf '%s' "$MY_KEY" > ~/.config/velomet/psi.key
chmod 600 ~/.config/velomet/psi.key
velomet analyze https://example.com --api-key-file ~/.config/velomet/psi.key
```

### `velomet version`

Prints a 7-bit ASCII banner plus version, commit, build target, Go version and
schema version.

### `velomet schema`

Emits the embedded `engine-report.v1.schema.json` verbatim on stdout, byte
identical to the file in [`schemas/`](schemas/). Pipe it to a file to pin the
contract in your own tooling:

```sh
velomet schema > engine-report.v1.schema.json
```

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Analysis completed. The report was written to stdout. A degraded probe is a warning, not a failure. |
| `1` | Reserved and unreachable in v0.1 (`--min-score` is deferred to v0.2). |
| `2` | Fatal. One structured `velomet: error: <CODE>: <message>` line on stderr and an empty stdout. |

Fatal codes include `E_URL_INVALID`, `E_URL_NOT_PUBLIC`, `E_SSRF_BLOCKED`,
`E_PSI_RATE_LIMIT`, `E_PSI_UPSTREAM`, `E_PSI_TIMEOUT`, `E_PSI_MALFORMED` and
`E_NOT_IMPLEMENTED`.

## Architecture

```text
cmd/velomet        flag parsing, dispatch, exit codes (formatting happens here only)
internal/contract  frozen report + raw PSI DTOs, constants, error taxonomy, embedded schema
internal/psi       PSI v5 client: header-only BYOK, 3 attempts, backoff+jitter on 429/500
internal/netguard  dial-time SSRF guard + per-redirect-hop policy
internal/prober    HEAD/GET probe, 128 KiB cap, 1 KiB encoded-body cap, name-only cookies
internal/detector  multi-signal stack detection with per-signal confidence
internal/normalizer raw PSI -> 7 lab metrics, optional CrUX field data, top-N audit items
internal/packs     embedded presets (WordPress, Next.js, Vue, Laravel) + stack-pack snapshot
internal/rules     three-tier resolution, third-party filter, edge conflict guard, ranking
internal/engine    orchestration; pure library, no I/O beyond injected seams
internal/formatter pretty / json / markdown renderers
```

The engine is a pure library: it never formats output and never reads the wall
clock directly. `run()` injects the clock and HTTP client, formats the report,
and maps errors to exit codes.

## Development

```sh
go fmt ./...
go vet ./...
golangci-lint run
go test -race ./...
go test -tags integration ./internal/test/...   # 6 end-to-end scenarios
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/velomet
```

Integration tests use local fixtures under `internal/test/fixtures/` and an
injected transport; they make no network calls.

## License

See [LICENSE](LICENSE).
