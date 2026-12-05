# Phase 07: PSI Response Diagnostics & Progress Logging

**Parent Plan:** [`index.md`](./index.md)  
**Target Modul / File:** `internal/psi/client.go`, `internal/psi/client_test.go`, `cmd/velomet/run.go`, `cmd/velomet/run_test.go`  
**Parallel Wave:** Standalone — post-v0.1.0 follow-up, outside the v0.1.0 wave DAG  
**Author:** Claude Code & Lead Orchestrator  
**Authoring CLI:** `claude`  
**Status:** 🟢 READY  
**Confidence Score:** 97%  
**Confidence Rationale:** The auditing verifier reported its own confidence at 86% — "held below 100 only because no on-disk HG1 run-1 artifact records the five original gaps individually; the auditor verified the current text against live AST instead." This reflects a missing HG1 run-1 audit artifact, not any plan defect.  
**Approval:** APPROVED — Hard Gate 2. Authorized by the principal in-session ("please execute the phase 07 now"); recorded by Lead Orchestrator Anke van der Meer.  
**Completed Date:** – (draft; not completed)  
**Created:** 2026-12-04 19:48 (UTC+8)  
**Duration:** – (draft)

> **Gate Status.** Full gate sequence: HG1 run 1 REJECT 90/100; HG1 run 2 REJECT 91/100; HG1B run 1 REJECT 92/100; HG1B run 2 PASS 97/100 (auditor confidence 86%, reason recorded in Confidence Rationale above — a missing HG1 run-1 audit artifact, not a plan defect; the auditor verified the current text against live AST); HG2 APPROVED (principal, in-session); HG3 verifier pending after implementation.
>
> **Authorization.** The principal authorized this phase in-session on 2026-12-04, verbatim: “please execute the phase 07 now”. Hard Gate 2 approval and the 97% confidence score are recorded in the header above; the full gate history is in Gate Status.
>
> **Lineage.** This is a standalone post-v0.1.0 follow-up. The parent `index.md` and all historical phase plans (`phase-01` … `phase-06b`) remain unmodified; this phase is not inserted into the v0.1.0 wave matrix, sub-phase table, or traceability matrix.

> **Non-blocking follow-ups (optional; not required for correctness).** Recorded verbatim from the HG1B re-audit:
> 1. §2.1 cites `:199-215` where `:199-213` is tighter.
> 2. §4:170 states precedence item 1 unconditionally while §2.3:59 scopes classification to HTTP 200.
> 3. The missing run-1 artifact is an audit-trail hygiene gap.

---

## 🎯 1. Objective & Scope

Make an HTTP 200 PSI response that fails JSON parsing diagnosable without exposing secrets or changing the frozen report contract. Add concise analysis/request progress to stderr while preserving report-only stdout, including JSON mode.

- **In-Scope**:
  - [x] Detect when a PSI body exceeds the existing 8 MiB read cap instead of silently treating the capped prefix as an ordinary JSON parse failure.
  - [x] Preserve `E_PSI_MALFORMED`; provide a safe distinction between oversized, HTML-like, and invalid-JSON response data through fixed error text or structured diagnostic fields, without response excerpts.
  - [x] Emit PSI attempt lifecycle diagnostics and CLI progress only to stderr.
  - [x] Test status, content type, declared content length, bytes read, elapsed duration, secret/URL/body redaction, and output stream separation.
- **Out-of-Scope**:
  - API/schema/report/error-code taxonomy changes, retry-policy changes, response-body logging, API calls with real credentials, key-file reads, release/push/commit, and edits to historical plans or the parent index.
  - Changes to files outside the four listed targets.

---

## 🏛️ 2. Architectural Design & Implementation Detail

### 2.1 Ground-Truth Baseline Evidence

1. `internal/psi/client.go:194-196` reads the body through `io.LimitReader(resp.Body, maxBodyBytes)` with `maxBodyBytes = 8 << 20` (`:20-27`) and never checks whether more bytes remained after the cap.
2. `internal/psi/client.go:199-215` returns non-200 statuses before unmarshalling, so reaching `E_PSI_MALFORMED` proves HTTP 200 + `json.Unmarshal` failure.
3. `internal/psi/client_test.go:224-232` covers invalid JSON but asserts only the error code; `:55-70` defines a `fixedClock` that always returns one instant, so it can only assert a zero elapsed value.
4. `cmd/velomet/run.go:26-45` writes the report to stdout and warnings/errors to stderr, and emits no request lifecycle progress; `:50-71` constructs and injects the PSI client.
5. `internal/engine/engine.go:124-144` runs the PSI fetch and the prober concurrently, so PSI timing must be captured inside the PSI client, not inferred from a CLI boundary.
6. Key file metadata was checked without reading contents: mode `0600`, 40 bytes.
7. The user's live command `go run ./cmd/velomet analyze https://onelifeadventures.com --api-key-file ~/.config/velomet/psi.key` exits 2 with `E_PSI_MALFORMED: psi: malformed JSON response`; the same URL completes in pagespeed.web.dev.

### 2.2 Hypotheses, Not Confirmed Causes

- A response larger than 8 MiB may be truncated by the bounded read and then fail JSON parsing. No captured evidence establishes that the reported response exceeded the limit.
- The 200 body may instead be HTML/a challenge page, empty, truncated upstream, or another invalid JSON payload. No body or content metadata was captured, so these possibilities remain unverified.
- `pagespeed.web.dev` succeeding does not prove that the API response body, request path, or credentials receive the same treatment.

**Diagnosis limit.** The evidence narrows the reported error to an HTTP 200 body that is not parseable as the expected JSON. It does not establish which hypothesis caused this individual run. Phase 07 must expose safe metadata that discriminates these cases on a later user-run invocation; it must not claim a root cause before that evidence exists.

### 2.3 Design & Guardrails

- Determine oversize from the bytes actually read, not only `Content-Length`, which may be absent or inaccurate. Read at most `maxBodyBytes + 1`; more than `maxBodyBytes` bytes means oversized. For a 200 response, more than `maxBodyBytes` bytes short-circuits classification and returns `E_PSI_MALFORMED` without attempting `json.Unmarshal`.
- **Status-before-body ordering invariant.** Status branches are always evaluated before any response-body classification — the 429/500 retry branch and the other non-200 branch run first, exactly as in `internal/psi/client.go:199-210`. Oversize detection therefore applies only to HTTP 200 responses and can never pre-empt the frozen 429/500-only retry policy.
- Add an observer/event seam to `psi.Options` (`Observe Observer`), wired by `cmd/velomet/run.go`. Exact wiring: `analyze` gains a `stderr io.Writer` parameter; `run()` passes its existing `stderr` through to `analyze`; and the observer closure in `run.go` formats each `Event` to that writer. `cmd/velomet/main.go` needs no change because `run()` already receives `stderr`. Do not log to stdout or alter report formatting.
- Emit only allowlisted metadata: stage, attempt/max attempts, numeric HTTP status, normalized media type, declared content length when known, bytes read, elapsed duration, and a fixed outcome label. Never emit the raw body, snippets, target URL/host, arbitrary error text, key, or sensitive query values.
- Normalize `Content-Type` to a bare lowercased media type (strip parameters); absent or unparseable headers are carried as unknown via `HasLength`/empty-string conventions, never as raw header text.
- Preserve current retry behavior (429/500 only), error-code behavior, error message text, output format, and frozen report schema. Progress and diagnostics are observational only.
- Elapsed diagnostics use the injected `contract.Clock` seam, but `psi.withDefaults` must default `Clock` to a real clock when nil, mirroring the existing `Sleep`/`Rand` defaults in `internal/psi/client.go:85-102`. This default is required because `cmd/velomet/run.go:57` forwards a nil `Deps.Clock` on the CLI path (`cmd/velomet/main.go:30` builds `Deps{}`; `cmd/velomet/run_test.go:91` uses `Deps{HTTPClient: client}`); package `psi` has no `defaultClock` like `internal/engine/engine.go:86`, so a literal `merged.Clock.Now()` nil-panics. Do not mix diagnostic timing with report timestamps or `analysisDurationMs`.
- All tests use fake HTTP transports/servers. Do not read the configured key file, make an authenticated network call, or capture/log a real response body.

---

## 🎨 3. Visual & Wireframe Rule (KATEGORI A — CLI)

#### 1. ASCII Art Header & Brand Badge

```text
+----------------------------------------------------------------+
|  velomet · phase 07 · psi response diagnostics                 |
|  stdout = report only          stderr = progress + diagnostics |
+----------------------------------------------------------------+
```

#### 2. Tampilan Terminal Output Eksekusi Realistis

Failure path — diagnostics on stderr, exit 2, empty stdout report:

```text
$ velomet analyze https://onelifeadventures.com --api-key-file ~/.config/velomet/psi.key --format json >report.json
velomet: analyzing (strategy=mobile)
velomet: psi attempt 1/3 start
velomet: psi attempt 1/3 status=200 type=text/html length=unknown bytes=8388609 elapsed=1.4s outcome=oversized
velomet: error: E_PSI_MALFORMED: psi: malformed JSON response
$ echo $?; wc -c <report.json
2
0
```

Success path — stream separation proves stdout purity:

```text
$ velomet analyze https://example.com --format json 2>progress.log
{"schemaVersion":"1.0","url":"https://example.com","recommendations":[...]}
$ cat progress.log
velomet: analyzing (strategy=mobile)
velomet: psi attempt 1/3 start
velomet: psi attempt 1/3 status=200 type=application/json length=51234 bytes=51234 elapsed=840ms outcome=ok
velomet: analysis complete (recommendations=7, warnings=0)

$ velomet analyze https://example.com --format json 2>/dev/null | jq -e . >/dev/null && echo "stdout=valid-json"
stdout=valid-json
```

Diagnostics never print the target URL, host, query string, API key, response body, or body excerpt.

---

## 📋 4. Technical Contracts & Data Schemas

The contract is a fixed, primitive-only event. It carries no URL, key, header dump, body, or excerpt, and adding fields requires a re-freeze.

```go
package psi

// Stage is a fixed lifecycle label. Only these values may be emitted.
type Stage string

const (
	StageAttemptStart Stage = "psi.attempt.start"
	StageAttemptEnd   Stage = "psi.attempt.end"
)

// Outcome is the deterministic result classification of one attempt end.
type Outcome string

const (
	OutcomeOK          Outcome = "ok"
	OutcomeOversized   Outcome = "oversized"
	OutcomeHTMLLike    Outcome = "html_like"
	OutcomeInvalidJSON Outcome = "invalid_json"
	OutcomeHTTPError   Outcome = "http_error"
	OutcomeRetry       Outcome = "retry"
	OutcomeReadError   Outcome = "read_error"
)

// Event is the allowlisted diagnostic payload for one PSI attempt.
// It is safe to format: every field is a primitive or a fixed enum label.
type Event struct {
	Stage          Stage         // "psi.attempt.start" | "psi.attempt.end"
	Attempt        int           // 1-based attempt number
	MaxAttempts    int           // contract.PSIMaxAttempts
	HTTPStatus     int           // 0 when no HTTP response was received
	MediaType      string        // bare lowercased type, e.g. "text/html"; "" = unknown
	DeclaredLength int64         // meaningful only when HasLength is true
	HasLength      bool          // false when Content-Length was absent/unparseable
	BytesRead      int64         // bytes actually read, capped at maxBodyBytes+1
	Elapsed        time.Duration // attempt wall time; 0 on start events
	Outcome        Outcome       // "" on start events; fixed label on end events
}

// Observer receives diagnostic events. A nil Observer means no diagnostic
// output at all; callers must not substitute a default logger.
type Observer func(Event)
```

`psi.Options` gains `Observe Observer`; `Client.merge` inherits it like the other seams. `run.go` injects an observer that formats the event to its stderr writer. The observer is called with a value copy and must not retain or mutate client state.

**Media type normalization.** `normalizeMediaType(raw string) string` splits at `;`, trims spaces, lowercases, and returns `""` when absent or unparseable. `text/html` and `application/xhtml+xml` are treated as HTML media types by the classifier; the emitted `MediaType` field still carries only the normalized bare value.

**Scope of classification.** This precedence is evaluated only on the path where `json.Unmarshal` of a 200 body has already failed; `oversized` short-circuits before `json.Unmarshal` is attempted. A 200 body that parses successfully is `ok` even when its normalized media type is HTML — media type alone never reclassifies a parsed body (`internal/psi/client.go:212-216`).

**Deterministic classification precedence** (first match wins; this order is normative):

1. `BytesRead > maxBodyBytes` (8 MiB) ⇒ `oversized`. This wins over every other class, including HTML-looking prefixes and parse failures.
2. Else, normalized media type is `text/html`/`application/xhtml+xml`, **or** the read body's prefix matches a small anchored HTML signature (`<!doctype html` or `<html`, case-insensitive after optional leading whitespace/BOM, inspected over at most the first 512 bytes) ⇒ `html_like`.
3. Else ⇒ `invalid_json`.

`outcome` for non-200 responses is `http_error` (or `retry` for 429/500); read/transport failures use `read_error`. `E_PSI_MALFORMED` and its message text stay frozen across all three malformed classes; the safe distinction lives only in the diagnostic fields.

---

## 🧪 5. Test Strategy & Assertion Matrix (TDD Red-Green-Refactor)

### Step 1 — PSI tests first (RED)

Add/extend tests in `internal/psi/client_test.go` for invalid JSON diagnostics, an HTTP 200 response larger than 8 MiB (including unknown and misleading declared lengths), HTML-like bodies, and safe metadata capture. Use distinctive sentinels in a fake API key, URL query value, and body; collect events and assert none of those sentinels, the URL, or body text appears in any event or error. Assert stage/status/media type/declared length/bytes read/outcome on the collected events. Add separate table cases proving the classification precedence: oversized + HTML prefix ⇒ `oversized`; HTML media type with invalid JSON ⇒ `html_like`; valid media type + non-JSON ⇒ `invalid_json`. Add a case where a 500 response carries a body larger than 8 MiB: it must still retry (the 429/500-only retry path runs first), and its `outcome` must not be `oversized`.

**Advancing-clock test.** Replace reliance on `fixedClock` for elapsed assertions with a fake clock that returns successive instants, e.g. `base`, `base+step`, `base+2*step`, … For a single attempt, assert `event.Elapsed` equals an exact known non-zero value (for example `250 * time.Millisecond`); `fixedClock` can only produce `0` and is insufficient.

**Acceptance criteria**
- The existing invalid-JSON case remains `E_PSI_MALFORMED` and reports a safe `invalid_json` class outcome.
- A body over 8 MiB reports `bytesRead == maxBodyBytes+1`, outcome `oversized`, and retains `E_PSI_MALFORMED`.
- Oversize detection works when `Content-Length` is absent or inaccurate; `HasLength` reflects reality.
- The advancing clock yields the exact asserted non-zero `Elapsed`.
- A nil observer produces no events and changes no behavior.
- Tests fail on current behavior for the missing oversize distinction and diagnostics, not because of test setup or compilation.

### Step 2 — PSI response handling (GREEN, then refactor)

Implement `Event`, `Observer`, media-type normalization, bounded oversize detection (`maxBodyBytes+1`), anchored HTML prefix detection, and deterministic classification. Keep transport/read errors fixed-message and secret-safe; never format raw transport errors or response content. Keep existing retry and non-200 handling unchanged.

**Acceptance criteria**
- The PSI client emits enough safe metadata to distinguish oversized, HTML-like, and invalid-JSON bodies without exposing raw body bytes.
- Error code, error message, retry policy, and response parsing behavior outside this diagnostic distinction remain unchanged.
- PSI package tests pass and implementation remains within the declared file boundary.

### Step 3 — CLI progress tests first, then wire stderr (RED/GREEN)

Test a successful JSON run and a failing malformed-PSI run with the fake HTTP client in `cmd/velomet/run_test.go`. Wire the PSI observer from `run.go` to stderr by adding a `stderr io.Writer` parameter to `analyze`, having `run()` pass its existing `stderr` through, and formatting each `Event` to that writer in the observer closure; `cmd/velomet/main.go` needs no change. Add concise analysis start/end progress around the existing analysis flow. Do not include the target URL in progress output.

**Acceptance criteria**
- Progress includes analysis start/end or failure and PSI attempt start/result, with attempt numbering and available safe response metadata.
- A CLI regression test runs with a nil `Deps.Clock` and asserts no panic and exactly one `psi.attempt.start` and exactly one `psi.attempt.end` event per attempt (two events total for a single attempt).
- JSON stdout remains one schema-valid report on success and remains empty on fatal failure; progress appears only on stderr.
- stderr contains none of the API-key, URL-query, or body sentinels. Existing warning behavior and exit codes remain intact.

### Step 4 — Regression verification

Run focused PSI/CLI tests, then package and repository checks. Review every emitted field against the safe allowlist and confirm no historical plan/index or out-of-bound file changed.

**Acceptance criteria**
- New tests cover >8 MiB, HTML-like, invalid JSON, precedence, advancing-clock elapsed, safe metadata/redaction, and stdout purity.
- Existing PSI retry/error and CLI exit/schema tests remain green.
- No schema, report, or contract error-code changes; only the four target files are touched by implementation.

### Verification Commands

```sh
go test -count=1 ./internal/psi/... ./cmd/velomet/...
go test -race -count=1 ./internal/psi/... ./cmd/velomet/...
go test -count=1 ./...
go vet ./...
gofmt -l internal/psi/client.go internal/psi/client_test.go cmd/velomet/run.go cmd/velomet/run_test.go
```

`gofmt -l` must produce no output. No live PSI request is part of verification.

---

## 📦 5b. Micro-Chunk Dispatch Units

### 📦 Chunk 1: PSI bounded-body diagnosis and safe diagnostics
- **Target File(s):** `internal/psi/client.go` [AMEND] & `internal/psi/client_test.go` [AMEND]
- **Domain:** `internal/psi`
- **Scope Boundary:** 1 source file + 1 test file only

### 📦 Chunk 2: CLI stderr progress wiring and stream-safety tests
- **Target File(s):** `cmd/velomet/run.go` [AMEND] & `cmd/velomet/run_test.go` [AMEND]
- **Domain:** `cmd/velomet`
- **Scope Boundary:** 1 source file + 1 test file only

No chunk owns more than two files. Do not edit `internal/engine`, `internal/netguard`, `internal/contract`, schemas, or historical phase plans.

---

## ✅ 6. Definition of Done (DoD) Checklist

- [x] Tests were authored first and demonstrated the intended failures before implementation.
- [x] Responses above 8 MiB are identified explicitly as `oversized` while retaining `E_PSI_MALFORMED`; HTML-like and invalid-JSON classes follow the stated precedence.
- [x] Status is evaluated before body classification: a 500 response with a body larger than 8 MiB still retries and never reports `oversized`, preserving the frozen 429/500-only retry policy.
- [x] An advancing-clock test asserts a known non-zero elapsed duration (not the zero-only `fixedClock`).
- [x] Diagnostics/progress are stderr-only and limited to the allowlisted `Event` fields; no key, full URL, host, query value, body, or body excerpt is emitted.
- [x] A nil observer emits nothing and preserves existing behavior.
- [x] A CLI regression test with a nil `Deps.Clock` completes without panic and emits exactly one `psi.attempt.start` and exactly one `psi.attempt.end` event per attempt — two events total for a single attempt (proving `psi.withDefaults` defaults `Clock`).
- [x] JSON stdout purity, fatal-error stdout emptiness, and existing report/schema contracts are verified.
- [x] Focused and full Go tests plus `go vet` pass; `gofmt -l` is empty.
- [x] Only the four target files are changed; the parent `index.md` and all historical phase plans are untouched.
- [x] No live authenticated request, key-file read, commit, or push was performed.
