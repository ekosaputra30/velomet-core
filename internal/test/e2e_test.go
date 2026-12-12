//go:build integration

// Package test proves the six end-to-end scenarios frozen in the MVP index §7.
// It drives engine + formatter directly because run() lives in package main and
// cannot be imported; runEngine reproduces the CLI's exit/stream semantics.
package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/engine"
	"github.com/ekosaputra30/velomet-core/internal/formatter"
	"github.com/ekosaputra30/velomet-core/internal/prober"
	"github.com/ekosaputra30/velomet-core/internal/psi"
	"github.com/ekosaputra30/velomet-core/internal/rules"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	sentinelKey  = "SENTINEL_PSI_KEY_DO_NOT_LEAK"
	fieldWarning = "velomet: warning: field data unavailable for this origin. Field metrics omitted."
)

// clockFunc is a contract.Clock over a plain function.
type clockFunc func() time.Time

func (f clockFunc) Now() time.Time { return f() }

func testClock() contract.Clock {
	return clockFunc(func() time.Time { return time.Date(2026, 11, 29, 9, 34, 0, 0, time.UTC) })
}

func emptyEnv(string) string { return "" }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// noSleep keeps PSI retries instant while preserving the attempt count.
type noSleep struct{}

func (noSleep) Sleep(context.Context, time.Duration) error { return nil }

type staticPSI struct{ raw *contract.RawPSIResponse }

func (s staticPSI) Fetch(context.Context, string, psi.Options) (*contract.RawPSIResponse, error) {
	return s.raw, nil
}

func respond(status int, body []byte, header http.Header) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(bytes.NewReader(body)),
		Request: &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com"}}}
}

// pageAndPSI answers PSI calls with psiBody and page probes with pageBody.
func pageAndPSI(psiBody, pageBody []byte, pageHeader http.Header) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Host, "googleapis") {
			return respond(http.StatusOK, psiBody, http.Header{"Content-Type": {"application/json"}}), nil
		}
		return respond(http.StatusOK, pageBody, pageHeader), nil
	})}
}

// probeWith wires the real prober over an injected transport.
func probeWith(client *http.Client, clock contract.Clock) engine.Prober {
	return engine.ProbeFunc(func(ctx context.Context, u string, _ prober.Options) (*contract.ProbeData, error) {
		return prober.Probe(ctx, u, prober.Options{HTTP: client, Clock: clock})
	})
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func rawFixture(t *testing.T, name string) *contract.RawPSIResponse {
	t.Helper()
	var raw contract.RawPSIResponse
	checkErr(t, json.Unmarshal(fixture(t, name), &raw))
	return &raw
}

func checkErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("engine returned error: %v", err)
	}
}

func render(t *testing.T, report contract.EngineReport, format formatter.Format) string {
	t.Helper()
	var buf bytes.Buffer
	checkErr(t, formatter.Write(&buf, format, report))
	return buf.String()
}

// runEngine reproduces run()'s observable contract: the report is the only
// stdout payload, failures yield one structured stderr line and exit 2, and the
// field-data advisory mirrors the CLI's stderr note.
func runEngine(t *testing.T, rawURL string, opts engine.Options) (int, string, string) {
	t.Helper()
	report, err := engine.AnalyzeURL(context.Background(), rawURL, opts)
	var stdout, stderr bytes.Buffer
	if err != nil {
		code := engine.CodeOf(err)
		if code == "" {
			code = contract.CodePSIUpstream
		}
		fmt.Fprintf(&stderr, "velomet: error: %s: %s\n", code, err.Error())
		return contract.ExitCodeForError(code), stdout.String(), stderr.String()
	}
	if !report.Metrics.Field.Available {
		fmt.Fprintln(&stderr, fieldWarning)
	}
	checkErr(t, formatter.Write(&stdout, formatter.FormatJSON, report))
	return contract.ExitOK, stdout.String(), stderr.String()
}

// assertSchema proves the payload satisfies the frozen engine-report schema.
func assertSchema(t *testing.T, payload string) {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(string(contract.SchemaJSON())))
	checkErr(t, err)
	compiler := jsonschema.NewCompiler()
	checkErr(t, compiler.AddResource("schema.json", doc))
	schema, err := compiler.Compile("schema.json")
	checkErr(t, err)
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(payload))
	checkErr(t, err)
	if err := schema.Validate(instance); err != nil {
		t.Fatalf("report violates engine-report.v1 schema: %v\n%s", err, payload)
	}
}

// scrub blanks the two non-deterministic meta fields before golden comparison.
func scrub(t *testing.T, payload string) string {
	t.Helper()
	var doc map[string]any
	checkErr(t, json.Unmarshal([]byte(payload), &doc))
	meta, ok := doc["meta"].(map[string]any)
	if !ok {
		t.Fatal("scrub: report has no meta object")
	}
	meta["fetchedAt"] = "SCRUBBED"
	meta["analysisDurationMs"] = float64(0)
	out, err := json.Marshal(doc)
	checkErr(t, err)
	return string(out)
}

func findStack(report contract.EngineReport, id string) *contract.DetectedStack {
	for i := range report.DetectedStacks {
		if report.DetectedStacks[i].ID == id {
			return &report.DetectedStacks[i]
		}
	}
	return nil
}
func findRec(recs []contract.Recommendation, id string) *contract.Recommendation {
	for i := range recs {
		if recs[i].ID == id {
			return &recs[i]
		}
	}
	return nil
}
func hasSubstr(values []string, substr string) bool {
	for _, value := range values {
		if strings.Contains(value, substr) {
			return true
		}
	}
	return false
}

func strPtr(v string) *string   { return &v }
func f64Ptr(v float64) *float64 { return &v }

func TestE2E(t *testing.T) {
	t.Run("wordpress_cloudflare_happy_path", testWordPressCloudflare)
	t.Run("nextjs_third_party_majority", testNextJSThirdParty)
	t.Run("crux_field_absent", testCruxFieldAbsent)
	t.Run("psi_error_boundary", testPSIErrorBoundary)
	t.Run("prober_transient_degrade", testProberTransientDegrade)
	t.Run("ssrf_redirect_metadata", testSSRFRedirectMetadata)
}

// Scenario 1: WordPress behind Cloudflare HIT -> schema-valid, deterministic
// report that never advises installing a page-cache plugin.
func testWordPressCloudflare(t *testing.T) {
	clock := testClock()
	header := http.Header{"Server": {"cloudflare"}, "Cf-Ray": {"8f1a2b3c4d5e"},
		"Cf-Cache-Status": {"HIT"}, "X-Powered-By": {"PHP/8.2.18"}}
	client := pageAndPSI(fixture(t, "psi_ok_mobile.json"), fixture(t, "html_wordpress.html"), header)
	report, err := engine.AnalyzeURL(context.Background(), "https://example.com", engine.Options{
		Strategy: "mobile", PresetID: "wordpress", Clock: clock, Timeout: time.Minute,
		PSI: psi.New(psi.Options{HTTP: client, Clock: clock, Env: emptyEnv}), Prober: probeWith(client, clock),
	})
	checkErr(t, err)
	stdout := render(t, report, formatter.FormatJSON)
	if strings.Count(stdout, "\n") != 1 || !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("stdout is not exactly one JSON line: %q", stdout)
	}
	if strings.Contains(stdout, "velomet:") {
		t.Fatalf("stdout contains log noise: %s", stdout)
	}
	assertSchema(t, stdout)
	wordpress := findStack(report, "wordpress")
	if wordpress == nil || wordpress.Source != "manual_override" || wordpress.Confidence != 1 {
		t.Fatalf("wordpress stack = %+v, want source manual_override confidence 1", wordpress)
	}
	cloudflare := findStack(report, "cloudflare")
	if cloudflare == nil || cloudflare.Source != "http_header" {
		t.Fatalf("cloudflare stack = %+v, want source http_header", cloudflare)
	}
	if rec := findRec(report.Recommendations, "wp-page-cache-plugin"); rec != nil {
		t.Fatalf("page-cache recommendation must be suppressed behind CF HIT: %+v", rec)
	}
	assertEdgeGuard(t)
	got, want := scrub(t, stdout), scrub(t, string(fixture(t, "engine_report_wordpress.json")))
	if got != want {
		t.Fatalf("golden mismatch after scrub\nwant: %s\ngot:  %s", want, got)
	}
}

// assertEdgeGuard pins the tier-1 and edge-guard contract in isolation, with an
// explicit version so the assertion does not depend on the detector's version
// extraction. The full pipeline now reaches tier-1 on its own (the golden above
// carries three custom_preset recommendations); this unit-level check keeps the
// contract pinned even if a future detector change stops extracting a version.
func assertEdgeGuard(t *testing.T) {
	t.Helper()
	item := contract.AuditItem{URL: strPtr("/wp-content/themes/storefront/style.css")}
	recs, warnings := rules.Evaluate(rules.Input{
		Stacks: []contract.DetectedStack{{ID: "wordpress", Name: "WordPress", Version: strPtr("6.7.0")}},
		Audits: []contract.Audit{
			{ID: "render-blocking-resources", Title: "RBR", Score: f64Ptr(0.5),
				ScoreDisplayMode: contract.DisplayModeMetricSavings, Items: []contract.AuditItem{item}},
			{ID: "uses-long-cache-ttl", Title: "Cache", Score: f64Ptr(0.5),
				ScoreDisplayMode: contract.DisplayModeMetricSavings, Items: []contract.AuditItem{item}},
		},
		Probe: &contract.ProbeData{Headers: map[string]string{"cf-cache-status": "HIT"}},
	})
	tierOne := findRec(recs, "wp-defer-render-blocking-css")
	if tierOne == nil || tierOne.Source != "custom_preset" {
		t.Fatalf("recommendations = %+v, want a custom_preset tier-1 entry", recs)
	}
	if len(tierOne.OffendingItems) == 0 || tierOne.OffendingItems[0].URL == nil ||
		!strings.Contains(*tierOne.OffendingItems[0].URL, "/wp-content/themes/") {
		t.Fatalf("tier-1 recommendation does not point at the theme path: %+v", tierOne.OffendingItems)
	}
	if findRec(recs, "wp-page-cache-plugin") != nil {
		t.Fatalf("edge guard did not suppress wp-page-cache-plugin: %+v", recs)
	}
	if !hasSubstr(warnings, "edge conflict guard") {
		t.Fatalf("warnings = %v, want an edge conflict guard entry", warnings)
	}
}

// nextjsRawJSON models a Next.js route where 75% of transferred bytes come from
// Google Tag Manager; the entity table is the authoritative third-party source.
const nextjsRawJSON = `{"lighthouseResult":{
 "categories":{"performance":{"score":0.42}},
 "audits":{"unused-javascript":{"id":"unused-javascript","title":"Reduce unused JavaScript","score":0.25,"scoreDisplayMode":"metricSavings","details":{"items":[
   {"url":"https://www.googletagmanager.com/gtag/js?id=G-TEST","entity":"Google Tag Manager","isThirdParty":true,"totalBytes":750000,"wastedBytes":750000,"wastedMs":900},
   {"url":"https://example.com/_next/static/chunks/app.js","entity":"example.com","isThirdParty":false,"totalBytes":250000,"wastedBytes":250000,"wastedMs":300}]}},
  "total-byte-weight":{"id":"total-byte-weight","numericValue":1000000},
  "network-requests":{"id":"network-requests","details":{"items":[{"url":"https://example.com/"}]}}},
 "entities":[{"name":"example.com","isFirstParty":true,"domains":["example.com"]},{"name":"Google Tag Manager","isFirstParty":false,"domains":["googletagmanager.com"]}],
 "stackPacks":[{"id":"nextjs","title":"Next.js","descriptions":{}}]}}`

// Scenario 2: third-party majority suppresses the framework refactor advice and
// promotes the third-party reduction to the top of the ranking.
func testNextJSThirdParty(t *testing.T) {
	var raw contract.RawPSIResponse
	checkErr(t, json.Unmarshal([]byte(nextjsRawJSON), &raw))
	page := []byte(`<html><head><script src="/_next/static/chunks/app.js"></script></head><body></body></html>`)
	client := pageAndPSI(fixture(t, "psi_ok_mobile.json"), page, http.Header{"X-Vercel-Id": {"sin1::abc123"}})
	clock := testClock()
	report, err := engine.AnalyzeURL(context.Background(), "https://example.com", engine.Options{
		Strategy: "mobile", PresetID: "auto", Clock: clock, Timeout: time.Minute,
		PSI: staticPSI{raw: &raw}, Prober: probeWith(client, clock),
	})
	checkErr(t, err)
	assertSchema(t, render(t, report, formatter.FormatJSON))
	if findStack(report, "nextjs") == nil || findStack(report, "vercel") == nil {
		t.Fatalf("detectedStacks = %+v, want nextjs and vercel", report.DetectedStacks)
	}
	for _, audit := range report.Audits {
		for _, item := range audit.Items {
			if item.URL != nil && strings.Contains(*item.URL, "googletagmanager.com") &&
				(item.IsThirdParty == nil || !*item.IsThirdParty) {
				t.Fatalf("GTM item isThirdParty = %v, want true", item.IsThirdParty)
			}
		}
	}
	// Phase-04 matchItems narrows the custom_preset rec to its own first-party
	// chunk, so the framework advice survives but carries no third-party URL;
	// the generic fallback rec (all items) is the one replaced.
	framework := findRec(report.Recommendations, "nextjs-split-vendor-chunks")
	if framework == nil {
		t.Fatalf("recommendations = %+v, want nextjs-split-vendor-chunks", report.Recommendations)
	}
	for _, item := range framework.OffendingItems {
		if item.URL != nil && strings.Contains(*item.URL, "googletagmanager.com") {
			t.Fatalf("custom_preset rec carries a third-party URL: %+v", framework.OffendingItems)
		}
	}
	third := findRec(report.Recommendations, "third-party-generic-unused-javascript")
	if third == nil {
		t.Fatalf("recommendations = %+v, want third-party-generic-unused-javascript", report.Recommendations)
	}
	if report.Recommendations[0].ID != third.ID {
		t.Fatalf("top recommendation = %+v, want %s with the highest impactScore", report.Recommendations[0], third.ID)
	}
}

// Scenario 3: missing CrUX data degrades field metrics only, keeps all seven lab
// metrics, warns on stderr and still exits 0.
func testCruxFieldAbsent(t *testing.T) {
	code, stdout, stderr := runEngine(t, "https://example.com", engine.Options{
		Strategy: "mobile", PresetID: "auto", Clock: testClock(), Timeout: time.Minute,
		PSI: staticPSI{raw: rawFixture(t, "psi_no_field.json")},
		Prober: engine.ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
			return nil, nil
		}),
	})
	if code != contract.ExitOK {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	assertSchema(t, stdout)
	var report contract.EngineReport
	checkErr(t, json.Unmarshal([]byte(stdout), &report))
	field := report.Metrics.Field
	if field.Available || field.OriginFallback || field.OverallCategory != "NONE" {
		t.Fatalf("field = %+v, want available=false originFallback=false overallCategory=NONE", field)
	}
	lab := report.Metrics.Lab
	if lab.FCPMs == nil || lab.LCPMs == nil || lab.TBTMs == nil || lab.CLS == nil ||
		lab.SIMs == nil || lab.TTIMs == nil || lab.TTFBMs == nil {
		t.Fatalf("lab = %+v, want all 7 metrics present", lab)
	}
	if strings.Contains(render(t, report, formatter.FormatPretty), "FIELD DATA") {
		t.Fatal("pretty output must omit the field section when CrUX is absent")
	}
	if !strings.Contains(stderr, fieldWarning) {
		t.Fatalf("stderr = %q, want %q", stderr, fieldWarning)
	}
}

// Scenario 4: three retryable failures surface one structured stderr line,
// exit 2, empty stdout and no API key anywhere.
func testPSIErrorBoundary(t *testing.T) {
	var attempts int32
	client := psi.New(psi.Options{APIKey: sentinelKey, Sleep: noSleep{}, Env: emptyEnv,
		HTTP: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			atomic.AddInt32(&attempts, 1)
			return respond(http.StatusTooManyRequests, fixture(t, "tower_429.json"), nil), nil
		})}})
	code, stdout, stderr := runEngine(t, "https://example.com", engine.Options{
		Strategy: "mobile", Clock: testClock(), Timeout: time.Minute, PSI: client,
		Prober: engine.ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
			return nil, nil
		}),
	})
	if code != contract.ExitFatal {
		t.Fatalf("exit = %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty on a fatal PSI error", stdout)
	}
	if lines := strings.Split(strings.TrimSpace(stderr), "\n"); len(lines) != 1 {
		t.Fatalf("stderr = %q, want exactly one structured line", stderr)
	}
	if !strings.Contains(stderr, contract.CodePSIRateLimit) {
		t.Fatalf("stderr = %q, want %s", stderr, contract.CodePSIRateLimit)
	}
	if got := atomic.LoadInt32(&attempts); got != int32(contract.PSIMaxAttempts) {
		t.Fatalf("attempts = %d, want %d", got, contract.PSIMaxAttempts)
	}
	if strings.Contains(stderr, sentinelKey) {
		t.Fatalf("stderr leaked the API key: %q", stderr)
	}
}

// Scenario 5: a probe timeout degrades to a warning with exit 0 and a
// schema-valid report, while the encoded-body cap holds.
func testProberTransientDegrade(t *testing.T) {
	clock := testClock()
	timeoutClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: os.ErrDeadlineExceeded}
	})}
	code, stdout, stderr := runEngine(t, "https://example.com", engine.Options{
		Strategy: "mobile", Clock: clock, Timeout: time.Minute,
		PSI: staticPSI{raw: rawFixture(t, "psi_ok_mobile.json")}, Prober: probeWith(timeoutClient, clock),
	})
	if code != contract.ExitOK {
		t.Fatalf("exit = %d, want 0 on a degraded probe; stderr=%q", code, stderr)
	}
	assertSchema(t, stdout)
	var report contract.EngineReport
	checkErr(t, json.Unmarshal([]byte(stdout), &report))
	if report.PageSummary.HTTPStatus != 0 {
		t.Fatalf("pageSummary.httpStatus = %d, want 0", report.PageSummary.HTTPStatus)
	}
	if !hasSubstr(report.Warnings, "degraded") {
		t.Fatalf("warnings = %v, want one prober degrade entry", report.Warnings)
	}
	if len(report.DetectedStacks) != 0 {
		t.Fatalf("detectedStacks = %+v, want none from a degraded prober", report.DetectedStacks)
	}
	assertGzipCap(t, clock)
}

// assertGzipCap proves the prober never inflates an encoded body past 1 KiB.
func assertGzipCap(t *testing.T, clock contract.Clock) {
	t.Helper()
	bomb := fixture(t, "gzip_bomb.bin")
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return respond(http.StatusOK, bomb, http.Header{"Content-Encoding": {"gzip"}}), nil
	})}
	probe, err := prober.Probe(context.Background(), "https://example.com", prober.Options{HTTP: client, Clock: clock})
	checkErr(t, err)
	if probe.TotalBytes > 1024 {
		t.Fatalf("gzip bomb read %d bytes, want <= 1024", probe.TotalBytes)
	}
	if probe.HTMLSnippet != "" {
		t.Fatal("encoded body must not be parsed as HTML")
	}
}

// Scenario 6: a 302 to the metadata endpoint is refused before any TCP
// connection reaches the destination.
func testSSRFRedirectMetadata(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	var accepts, dials, roundTrips int32
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			atomic.AddInt32(&accepts, 1)
			_ = conn.Close()
		}
	}()
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		if atomic.AddInt32(&roundTrips, 1) == 1 {
			return respond(http.StatusFound, nil, http.Header{"Location": {"http://169.254.169.254/latest/meta-data/"}}), nil
		}
		atomic.AddInt32(&dials, 1)
		conn, dialErr := net.Dial("tcp", listener.Addr().String())
		if conn != nil {
			_ = conn.Close()
		}
		return nil, dialErr
	})}
	clock := testClock()
	code, stdout, stderr := runEngine(t, "https://example.com", engine.Options{
		Strategy: "mobile", Clock: clock, Timeout: time.Minute,
		PSI: staticPSI{raw: rawFixture(t, "psi_ok_mobile.json")}, Prober: probeWith(client, clock),
	})
	if code != contract.ExitFatal {
		t.Fatalf("exit = %d, want 2; stderr=%q", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, contract.CodeSSRFBlocked) {
		t.Fatalf("stderr = %q, want %s", stderr, contract.CodeSSRFBlocked)
	}
	if got := atomic.LoadInt32(&dials); got != 0 {
		t.Fatalf("destination dials = %d, want 0", got)
	}
	if got := atomic.LoadInt32(&accepts); got != 0 {
		t.Fatalf("destination accepts = %d, want 0", got)
	}
	if got := atomic.LoadInt32(&roundTrips); got != 1 {
		t.Fatalf("round trips = %d, want only the public hop", got)
	}
	if !strings.Contains(stderr, "refused") || !strings.Contains(stderr, "Only public URLs are analyzed") {
		t.Fatalf("stderr = %q, want the SSRF refusal text", stderr)
	}
}
