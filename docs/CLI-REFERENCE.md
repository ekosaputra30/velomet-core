# velomet CLI Reference

Complete command-line reference for `velomet` v0.1.1.

> **Changed in 0.1.1.** Field CLS is now unitless (CrUX hundredths are converted
> once, at the boundary): `percentile: 50` renders `0.50`, not `50.00`. The
> stack tables gained `Version` and `Evidence` columns. `impactScore` is now
> measured against **page weight** rather than the audit's own top-10 total, so
> absolute values are lower and **not comparable to `0.1.0`** — the ordering is
> the contract, not the magnitude. The field-data header states its scope
> (`p75, page` or `p75, origin`). No schema change: `engine-report.v1` stays
> `1.0.0`.

> Every example below uses `https://example.com`. It is a real public URL and the
> commands are copy-paste runnable, but replace it with the public URL you
> actually want to analyze. `velomet` analyzes exactly one URL per invocation.

## Contents

- [Synopsis](#synopsis)
- [Global behaviour](#global-behaviour)
- [Subcommands](#subcommands)
  - [`velomet analyze`](#velomet-analyze)
  - [`velomet version`](#velomet-version)
  - [`velomet schema`](#velomet-schema)
- [`analyze` flags](#analyze-flags)
- [Output formats](#output-formats)
- [Progress and PSI diagnostics](#progress-and-psi-diagnostics)
- [Error codes](#error-codes)
- [API key setup (BYOK)](#api-key-setup-byok)
- [Troubleshooting](#troubleshooting)
- [Not implemented in v0.1](#not-implemented-in-v01)

## Synopsis

```text
velomet analyze <url> [flags]
velomet version
velomet schema
velomet
```

`velomet` with no arguments prints the same output as `velomet version` and exits
`0`. Any other first token is rejected as an unknown command (exit `2`).

## Global behaviour

### Streams

| Stream | Contents |
|---|---|
| stdout | The report only — `pretty`, one-line `json`, or `md`. Nothing else is ever written here. |
| stderr | Progress lines, PSI attempt diagnostics, warnings, and structured errors. |

Because the report is isolated on stdout, redirection and piping are safe:

```sh
velomet analyze https://example.com --format json > report.json
```

### Exit codes

| Code | Meaning |
|---|---|
| `0` | Success. The report was written to stdout. A degraded probe is a warning, not a failure. |
| `2` | Fatal. One structured `velomet: error: <CODE>: <message>` line on stderr and an empty stdout. |
| `1` | Reserved and unreachable in v0.1. It exists for the deferred `--min-score` gate (v0.2). |

Warnings (for example `W_PROBER_DEGRADED`) never change the exit code from `0`.

Note: `velomet analyze --help` (and `-h`) prints the usage text to **stderr** and
exits `2`, because Go's `flag` package treats help as a parse error. The help
text is still complete; only the exit code is unusual.

### Determinism

Reports are byte-reproducible for the same PSI payload. Ordering is stable and
the clock is injected. Timestamp and duration fields vary per run and are the
only fields expected to differ: scrub `meta.fetchedAt` and
`meta.analysisDurationMs` before comparing two reports.

### One URL, no crawling

`velomet` analyzes a single URL. It does not crawl, follow links, or discover
additional pages. The probe issues a bounded HEAD/GET against that one URL.

## Subcommands

### `velomet analyze`

Fetches a Google PageSpeed Insights (PSI API v5) report and probes the target
page concurrently, then writes one report to stdout.

```sh
velomet analyze https://example.com
```

Requires exactly one positional URL. Flags may appear before or after the URL,
and `--` terminates flag parsing.

### `velomet version`

Prints a 7-bit ASCII banner followed by version, commit, build target, Go
version, and schema version.

```sh
velomet version
```

Example output shape:

```text
version     0.1.0
commit      unknown
build       unknown (linux/amd64)
go          go1.23.12
schema      1.0.0   engine-report.v1
```

Exit `0`.

### `velomet schema`

Writes the embedded `engine-report.v1.schema.json` verbatim to stdout. The bytes
are identical to [`schemas/engine-report.v1.schema.json`](../schemas/engine-report.v1.schema.json)
(schema `1.0.0`).

```sh
velomet schema > engine-report.v1.schema.json
```

Exit `0`.

## `analyze` flags

All flags accept both `-flag value` and `--flag=value` spellings. Every flag
takes a value; there are no boolean flags.

| Flag | Type | Default | Allowed values | What it does |
|---|---|---|---|---|
| `--preset` | string | `auto` | `auto`, `wordpress`, `nextjs`, `vue`, `laravel` | Manual stack override. A named preset forces that stack at confidence `1.00` with source `manual_override`. `auto` detects the stack from probe signals plus PSI data. |
| `--strategy` | string | `mobile` | `mobile`, `desktop` | PSI strategy. Affects the Lighthouse run and the lab metrics reported. |
| `--format` | string | `pretty` | `pretty`, `json`, `md` | Output format. `pretty` is an ASCII terminal report, `json` is a single line that validates against the schema, `md` is a GFM document with full fix recipes. |
| `--api-key` | string | *(empty)* | any non-empty string | PSI API key passed inline. **Deprecated:** the value is visible in `ps` and shell history. Using it prints a warning on stderr. |
| `--api-key-file` | string | *(empty)* | path to a file with mode `0600` | Reads the PSI key from a file. Group/world-readable files are rejected before any network call. |
| `--timeout` | duration | `1m0s` | any positive Go duration (`30s`, `90s`, `1m30s`) | Request timeout for the PSI call and the overall analysis, including the probe. A full PSI run commonly takes 20–40 s, so keep the default unless you have a reason to change it. |

Validation is strict and happens before any network I/O. An out-of-range value
exits `2` with a plain message, for example:

```text
velomet: error: invalid --format "bogus": want pretty|json|md
velomet: error: invalid --preset "nope": want auto|wordpress|nextjs|vue|laravel
velomet: error: invalid --strategy "tablet": want mobile|desktop
velomet: error: invalid --timeout: must be positive
```

## Output formats

### `pretty` (default)

Human-readable ASCII report for a terminal. Sections include detected stacks,
category scores, lab Core Web Vitals, optional CrUX field data, and ranked
recommendations with recipe steps.

The **Detected Stacks** table renders `Version` and `Evidence` alongside the
stack, category, confidence and source: a stack whose version was recovered from
a `?ver=` core asset or a `meta-generator` tag shows it, and a stack with no
known version shows `-`. Field data (CrUX p75) is scoped explicitly: the header
reads `FIELD DATA (p75, page)` for page data or `(p75, origin)` when only origin
data is available. Field CLS is unitless (`0.50`, not `50.00`).

`impactScore` in the **Recommendations** section is page-weight-relative — it
measures absolute savings against the audited page's total bytes, rounded to at
most one decimal (`42`, `22.9`). Because the denominator changed in 0.1.1,
scores are lower than in 0.1.0 and are not directly comparable across versions;
the ranking order is stable and is the intended contract.

```sh
velomet analyze https://example.com --format pretty
```

Write it to a file the same way you would any command's stdout:

```sh
velomet analyze https://example.com --format pretty > report.txt
```

### `json`

Exactly one line of JSON terminated by a newline, matching the
`engine-report.v1` schema. HTML escaping is disabled so URLs and snippets stay
readable, and empty collections are emitted as `[]` rather than `null`.

```sh
velomet analyze https://example.com --format json > report.json
```

Validate the result against the embedded contract:

```sh
velomet schema > engine-report.v1.schema.json
velomet analyze https://example.com --format json > report.json
```

### `md`

A GitHub-Flavored Markdown document. Every recommendation keeps its complete
recipe as a numbered list; nothing is truncated. Like `pretty`, the **Detected
Stacks** table includes `Version` and `Evidence` columns (an em dash `—` when a
version is unknown), the field-data heading states its scope (`(p75, page)` or
`(p75, origin)`), and `impactScore` is page-weight-relative and rounded to at
most one decimal.

```sh
velomet analyze https://example.com --format md > report.md
```

## Progress and PSI diagnostics

Every run writes progress to stderr. A successful run looks like this (values
vary with the target):

```text
velomet: analyzing (strategy=mobile)
velomet: psi attempt 1/3 start
velomet: psi attempt 1/3 status=200 type=application/json length=unknown bytes=1015123 elapsed=30.4s outcome=ok
velomet: warning: version matrix: wordpress version unknown does not satisfy preset range ">=5.0.0 <7.0.0"; using stack pack fallback
velomet: analysis complete (recommendations=3, warnings=1)
```

Line by line:

- `analyzing (strategy=...)` — the run started, before any network call.
- `psi attempt N/3 start` — a PSI request is about to be issued. Up to 3
  attempts are made, with backoff on retry-eligible responses.
- `psi attempt N/3 status=... type=... length=... bytes=... elapsed=... outcome=...`
  — one line per finished attempt.
- `warning: ...` — one line per report warning. Warnings do not change the exit
  code.
- `analysis complete (recommendations=N, warnings=M)` — printed after the
  report is written to stdout.

### Reading an attempt line

| Field | Meaning |
|---|---|
| `status` | HTTP status code from the PSI endpoint. `0` means no response was received (transport or read failure). |
| `type` | Normalized `Content-Type` (for example `application/json`), or `unknown` when the header is absent. |
| `length` | Declared `Content-Length`, or `unknown` when the server did not declare one (common for chunked responses). |
| `bytes` | Number of body bytes actually read, capped at 8 MiB + 1 for detection. |
| `elapsed` | Wall time for that attempt. |
| `outcome` | Deterministic classification of the attempt end (below). |

### `outcome` values

| Outcome | Meaning |
|---|---|
| `ok` | `200` with a body that decoded as the expected JSON. |
| `oversized` | The response exceeded the 8 MiB read cap. Treated as `E_PSI_MALFORMED`. |
| `html_like` | Google returned an HTML page instead of JSON — usually an authentication or quota problem. Treated as `E_PSI_MALFORMED`. |
| `invalid_json` | A `200` response whose body was JSON that the schema could not accept, or non-HTML bytes that did not parse. Treated as `E_PSI_MALFORMED`. |
| `http_error` | Any non-`200` status other than `429`/`500`. Treated as `E_PSI_UPSTREAM`. |
| `retry` | A retry-eligible status (`429` or `500`). If all 3 attempts end this way, the run fails with `E_PSI_RATE_LIMIT`. |
| `read_error` | The request failed at the transport layer or the body could not be read. Treated as `E_PSI_UPSTREAM` (or `E_PSI_TIMEOUT` for deadline failures). |

### Privacy of diagnostics

Diagnostics are allowlisted and contain **no** API key, **no** target URL, and
**no** response body. Only status, media type, lengths, byte count, elapsed
time, and the fixed outcome label are printed. This makes stderr safe to attach
to CI logs and bug reports.

## Error codes

On failure the process exits `2` and prints exactly one structured line:

```text
velomet: error: <CODE>: <message>
```

| Code | Cause | Fix |
|---|---|---|
| `E_URL_INVALID` | The argument is not a parseable `http`/`https` URL, or has no host. The probe also returns this when it cannot complete for a non-SSRF reason. | Pass a full URL including scheme, for example `https://example.com`. |
| `E_URL_NOT_PUBLIC` | Reserved in the v0.1 taxonomy for a non-public target. It is defined but not emitted by the current code path; non-public targets surface as `E_SSRF_BLOCKED`. | Nothing to do — see `E_SSRF_BLOCKED`. |
| `E_SSRF_BLOCKED` | The target resolves to a non-public address (loopback, private, link-local, CGNAT, metadata, multicast, unspecified, or NAT64). Refused at dial time before connecting. | Analyze a public URL. To test local or staging builds, expose them through a public tunnel or reverse proxy first. |
| `E_PSI_RATE_LIMIT` | All 3 PSI attempts were retry-eligible (`429`/`500`) and exhausted. Keyless calls usually land here. | Supply a PSI API key (see below) and retry after a short wait. Quotas are per Google Cloud project. |
| `E_PSI_UPSTREAM` | PSI returned a non-`200` status other than `429`/`500`, or the request/response failed at the transport layer. | Check the key and project configuration; retry. If it persists, confirm the PSI API is enabled for your project. |
| `E_PSI_TIMEOUT` | The PSI request exceeded `--timeout` (or the context deadline). | Retry; if it recurs, raise `--timeout` (a full PSI run commonly takes 20–40 s). |
| `E_PSI_MALFORMED` | A `200` body could not be used: `oversized` (>8 MiB), `html_like` (HTML instead of JSON), or `invalid_json`. | Usually an auth/quota problem if `html_like`; otherwise retry. See Troubleshooting. |
| `E_NOT_IMPLEMENTED` | Reserved in the v0.1 taxonomy for features deferred to later versions. It is defined but not emitted by any current command. | None — the feature does not exist in v0.1. |

A degraded probe is not an error. It produces the warning
`W_PROBER_DEGRADED: prober degraded (<reason>); continuing without probe signals`
on stderr, the report falls back to PSI-only stack detection, and the exit code
stays `0`.

## API key setup (BYOK)

A PSI API key is optional. Keyless requests are allowed but quota-limited by
Google, so expect `E_PSI_RATE_LIMIT` under load.

### Precedence

Exactly one key wins, in this order:

1. `--api-key-file`
2. `--api-key`
3. `PSI_API_KEY` environment variable

The key is sent only in the `X-Goog-Api-Key` request header. It is never placed
in a query string, the report, warnings, errors, or stderr.

### Creating a `0600` key file

The key file must not be readable by group or others. `velomet` rejects any file
whose mode has group/world bits set:

```sh
mkdir -p ~/.config/velomet
printf '%s' "$MY_PSI_KEY" > ~/.config/velomet/psi.key
chmod 600 ~/.config/velomet/psi.key
velomet analyze https://example.com --api-key-file ~/.config/velomet/psi.key
```

If the mode is too open you get a fatal error before any network call:

```text
velomet: error: --api-key-file: permissions 0644 are too open; require 0600
```

Other key-file failures: a missing file (`cannot stat file`), an unreadable file
(`cannot read file`), and an empty file (`file is empty`).

### Environment variable

```sh
export PSI_API_KEY="$MY_PSI_KEY"
velomet analyze https://example.com
```

### Inline flag (deprecated)

```sh
velomet analyze https://example.com --api-key "$MY_PSI_KEY"
```

This prints a warning because the key is visible in `ps` and shell history:

```text
velomet: warning: --api-key is visible in ps and shell history. Prefer --api-key-file or PSI_API_KEY.
```

## Troubleshooting

### `E_PSI_RATE_LIMIT` on every run

You are almost certainly keyless. Google allows keyless PSI calls but throttles
them aggressively. Create a key for a Google Cloud project with the PageSpeed
Insights API enabled and pass it with `--api-key-file` or `PSI_API_KEY`. Quotas
are per project, so a key shared across many CI jobs will also hit the limit.
Retry after a short wait.

### `E_PSI_UPSTREAM` with status `400` or `403`

The key is invalid, restricted, or the API is not enabled for the project. In
the diagnostics you will typically see `outcome=http_error`. Verify the key in
Google Cloud Console and confirm the PageSpeed Insights API is enabled.

### `E_SSRF_BLOCKED` on a local or staging URL

`velomet` refuses loopback, private, link-local, CGNAT, and metadata addresses
before connecting. This is deliberate and cannot be disabled in v0.1.
`localhost`, `127.0.0.1`, `10.x`, `192.168.x`, `172.16–31.x`, `169.254.169.254`,
and `100.64.0.0/10` all fail this way. Expose the build through a public tunnel
or reverse proxy and analyze the public URL.

### `outcome=oversized`

The PSI response exceeded the 8 MiB read cap and was rejected as
`E_PSI_MALFORMED`. This is rare. Retry; if it persists, the target is likely
producing an unusually large audit payload.

### `outcome=html_like`

Google returned an HTML page where JSON was expected. This almost always means
an authentication or quota problem — the HTML is an error or sign-in page, not a
PSI result. Check your key, project quota, and that the API is enabled. The
report fails with `E_PSI_MALFORMED`.

### Slow runs or `E_PSI_TIMEOUT`

A full PSI run commonly takes 20–40 s. The default `--timeout` is `1m0s`, which
is usually enough. If you see `E_PSI_TIMEOUT`, retry once; if it persists, raise
the timeout:

```sh
velomet analyze https://example.com --timeout 2m
```

### Degraded probe warning but a valid report

`W_PROBER_DEGRADED` means the direct probe (HEAD/GET) timed out or failed TLS,
but PSI succeeded. The report is still produced with PSI-only stack detection
and exit code `0`. If stack detection looks weaker than expected, rerun later
or verify the target serves a fast, TLS-valid response.

### stdout is empty but the command "worked"

The report is on stdout; progress and errors are on stderr. If you redirected
only stderr, or the run failed, stdout will be empty. Check the exit code and the
single `velomet: error:` line on stderr.

## Not implemented in v0.1

These are intentionally absent. Do not rely on them:

- `--min-score` and any score gate. Exit code `1` is reserved for it but
  unreachable in v0.1.
- A `serve` mode, daemon, or HTTP server.
- Crawling or multi-URL / batch analysis. Exactly one URL per invocation.
- Disabling the SSRF guard.
- Any flag not listed in the [flags table](#analyze-flags).
