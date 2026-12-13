package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/netguard"
	"github.com/ekosaputra30/velomet-core/internal/prober"
	"github.com/ekosaputra30/velomet-core/internal/psi"
)

const fixedFetchedAt = "2026-11-29T09:34:00Z"

func ptr[T any](v T) *T { return &v }

func findRec(recs []contract.Recommendation, id string) *contract.Recommendation {
	for i := range recs {
		if recs[i].ID == id {
			return &recs[i]
		}
	}
	return nil
}

// fixedClock always reports the same instant.
type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// stepClock reports each configured instant in order, repeating the last.
type stepClock struct {
	times []time.Time
	index int
}

func (c *stepClock) Now() time.Time {
	if len(c.times) == 0 {
		return time.Time{}
	}
	t := c.times[min(c.index, len(c.times)-1)]
	c.index++
	return t
}

// panicPSI fails the test if the network path is ever entered.
type panicPSI struct{ t *testing.T }

func (p panicPSI) Fetch(context.Context, string, psi.Options) (*contract.RawPSIResponse, error) {
	p.t.Fatal("AnalyzeFromRawPSI must not call the PSI client")
	return nil, nil
}

type stubPSI struct {
	raw *contract.RawPSIResponse
	err error
}

func (s stubPSI) Fetch(context.Context, string, psi.Options) (*contract.RawPSIResponse, error) {
	return s.raw, s.err
}

func wordpressRaw() *contract.RawPSIResponse {
	networkItems := make([]contract.RawAuditItem, 42)
	return &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{
			Categories: map[string]contract.RawCategory{
				"performance":    {Score: ptr(0.68)},
				"accessibility":  {Score: ptr(0.91)},
				"best-practices": {Score: ptr(0.87)},
				"seo":            {Score: ptr(0.96)},
			},
			Audits: map[string]contract.RawAudit{
				"render-blocking-resources": {
					ID:               "render-blocking-resources",
					Title:            "Eliminate render-blocking resources",
					Score:            ptr(0.5),
					ScoreDisplayMode: ptr(contract.DisplayModeMetricSavings),
					Details: &contract.RawAuditDetails{
						Items: []contract.RawAuditItem{{
							URL:         ptr("/wp-content/themes/storefront/style.css"),
							TotalBytes:  ptr(86220.0),
							WastedBytes: ptr(86220.0),
							WastedMs:    ptr(1240.0),
						}},
						OverallSavingsMs: 1240,
					},
				},
				"total-byte-weight": {
					ID:           "total-byte-weight",
					NumericValue: ptr(512000.0),
				},
				"network-requests": {
					ID:      "network-requests",
					Details: &contract.RawAuditDetails{Items: networkItems},
				},
				"first-contentful-paint": {ID: "first-contentful-paint", NumericValue: ptr(1800.0)},
				"largest-contentful-paint": {
					ID: "largest-contentful-paint", NumericValue: ptr(3400.0),
				},
				"total-blocking-time":     {ID: "total-blocking-time", NumericValue: ptr(310.0)},
				"cumulative-layout-shift": {ID: "cumulative-layout-shift", NumericValue: ptr(0.04)},
				"speed-index":             {ID: "speed-index", NumericValue: ptr(3900.0)},
				"interactive":             {ID: "interactive", NumericValue: ptr(4600.0)},
				"server-response-time":    {ID: "server-response-time", NumericValue: ptr(118.0)},
			},
			Entities: []contract.RawEntity{{
				Name: "example.com", IsFirstParty: true, Domains: []string{"example.com"},
			}},
		},
	}
}

func fixedOpts(t *testing.T) Options {
	t.Helper()
	return Options{
		Strategy: "mobile",
		PresetID: "wordpress",
		Clock:    fixedClock{t: time.Date(2026, 11, 29, 9, 34, 0, 0, time.UTC)},
		PSI:      panicPSI{t: t},
		Prober:   ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) { return nil, nil }),
		Timeout:  time.Minute,
	}
}

func TestAnalyzeFromRawPSIWordPress(t *testing.T) {
	report, err := AnalyzeFromRawPSI(context.Background(), wordpressRaw(), nil, fixedOpts(t))
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}

	if report.SchemaVersion != contract.SchemaVersion {
		t.Errorf("schemaVersion = %q, want %q", report.SchemaVersion, contract.SchemaVersion)
	}
	if report.Meta.Strategy != "mobile" {
		t.Errorf("meta.strategy = %q, want mobile", report.Meta.Strategy)
	}
	if report.Meta.PresetMode != "manual" {
		t.Errorf("meta.presetMode = %q, want manual", report.Meta.PresetMode)
	}
	if report.Meta.FetchedAt != fixedFetchedAt {
		t.Errorf("meta.fetchedAt = %q, want %q", report.Meta.FetchedAt, fixedFetchedAt)
	}
	if report.Scores.Performance.Score == nil || *report.Scores.Performance.Score != 68 {
		t.Errorf("performance score = %v, want 68", report.Scores.Performance.Score)
	}
	if report.PageSummary.TotalBytes != 512000 {
		t.Errorf("pageSummary.totalBytes = %d, want 512000", report.PageSummary.TotalBytes)
	}
	if report.PageSummary.RequestCount != 42 {
		t.Errorf("pageSummary.requestCount = %d, want 42", report.PageSummary.RequestCount)
	}

	var wordpress *contract.DetectedStack
	for i := range report.DetectedStacks {
		if report.DetectedStacks[i].ID == "wordpress" {
			wordpress = &report.DetectedStacks[i]
		}
	}
	if wordpress == nil {
		t.Fatalf("detectedStacks = %+v, want a wordpress entry", report.DetectedStacks)
	}
	if wordpress.Source != "manual_override" {
		t.Errorf("wordpress.source = %q, want manual_override", wordpress.Source)
	}
	if wordpress.Confidence != contract.ConfidencePresetOverride {
		t.Errorf("wordpress.confidence = %v, want %v", wordpress.Confidence, contract.ConfidencePresetOverride)
	}
	if len(report.Recommendations) == 0 {
		t.Fatal("recommendations is empty, want at least one framework recommendation")
	}
	if report.Warnings == nil || report.Errors == nil {
		t.Error("warnings/errors must be non-nil slices")
	}
}

func TestNoNetworkOnRawPath(t *testing.T) {
	opts := fixedOpts(t)
	opts.Prober = ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
		t.Fatal("AnalyzeFromRawPSI must not call the prober")
		return nil, nil
	})

	if _, err := AnalyzeFromRawPSI(context.Background(), wordpressRaw(), nil, opts); err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}
}

func TestProberDegradedProducesWarning(t *testing.T) {
	opts := Options{
		Strategy: "mobile",
		Clock:    fixedClock{t: time.Date(2026, 11, 29, 9, 34, 0, 0, time.UTC)},
		PSI:      stubPSI{raw: wordpressRaw()},
		Prober: ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
			return &contract.ProbeData{Degraded: true, DegradedWhy: "timeout"}, nil
		}),
		Timeout: time.Minute,
	}

	report, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if err != nil {
		t.Fatalf("AnalyzeURL() error = %v, want degraded success", err)
	}
	if report.PageSummary.HTTPStatus != 0 {
		t.Errorf("pageSummary.httpStatus = %d, want 0 when degraded", report.PageSummary.HTTPStatus)
	}
	found := false
	for _, warning := range report.Warnings {
		if strings.Contains(strings.ToLower(warning), "degraded") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %q, want a prober degraded entry", report.Warnings)
	}
}

func TestMetaProvenanceFromPSI(t *testing.T) {
	raw := wordpressRaw()
	raw.LighthouseResult.FetchTime = "2026-12-05T04:00:00Z"
	raw.LighthouseResult.LighthouseVersion = "9.9.9"
	raw.LighthouseResult.ConfigSettings = &contract.RawConfigSettings{Locale: "de-DE"}

	report, err := AnalyzeFromRawPSI(context.Background(), raw, nil, fixedOpts(t))
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}
	if report.Meta.LighthouseVersion != "9.9.9" {
		t.Errorf("meta.lighthouseVersion = %q, want 9.9.9", report.Meta.LighthouseVersion)
	}
	if report.Meta.Locale != "de-DE" {
		t.Errorf("meta.locale = %q, want de-DE", report.Meta.Locale)
	}
	if report.Meta.FetchedAt != "2026-12-05T04:00:00Z" {
		t.Errorf("meta.fetchedAt = %q, want 2026-12-05T04:00:00Z", report.Meta.FetchedAt)
	}
}

func TestMetaFallsBackToConstants(t *testing.T) {
	report, err := AnalyzeFromRawPSI(context.Background(), wordpressRaw(), nil, fixedOpts(t))
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}
	if report.Meta.LighthouseVersion != "12.6.0" {
		t.Errorf("meta.lighthouseVersion = %q, want fallback 12.6.0", report.Meta.LighthouseVersion)
	}
	if report.Meta.Locale != "en-US" {
		t.Errorf("meta.locale = %q, want fallback en-US", report.Meta.Locale)
	}
	if report.Meta.FetchedAt != fixedFetchedAt {
		t.Errorf("meta.fetchedAt = %q, want clock fallback %q", report.Meta.FetchedAt, fixedFetchedAt)
	}
}

// slowPSI sleeps before returning, standing in for the network fetch.
type slowPSI struct {
	raw   *contract.RawPSIResponse
	sleep time.Duration
}

func (s slowPSI) Fetch(context.Context, string, psi.Options) (*contract.RawPSIResponse, error) {
	time.Sleep(s.sleep)
	return s.raw, nil
}

func TestDurationSpansNetwork(t *testing.T) {
	opts := fixedOpts(t)
	opts.Clock = defaultClock
	opts.Prober = nil
	opts.PSI = slowPSI{raw: wordpressRaw(), sleep: 40 * time.Millisecond}

	report, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if err != nil {
		t.Fatalf("AnalyzeURL() error = %v", err)
	}
	if report.Meta.AnalysisDurationMs < 40 {
		t.Errorf("meta.analysisDurationMs = %d, want >= 40 (must span the fetch)", report.Meta.AnalysisDurationMs)
	}
}

func TestFinalURLPrefersPSI(t *testing.T) {
	raw := wordpressRaw()
	raw.LighthouseResult.FinalURL = "https://example.com/home"
	opts := fixedOpts(t)
	opts.PSI = stubPSI{raw: raw}
	opts.Prober = nil

	report, err := AnalyzeURL(context.Background(), "https://example.com/pref", opts)
	if err != nil {
		t.Fatalf("AnalyzeURL() error = %v", err)
	}
	if report.Meta.FinalURL != "https://example.com/home" {
		t.Errorf("meta.finalUrl = %q, want https://example.com/home", report.Meta.FinalURL)
	}
	if report.Meta.RequestedURL != "https://example.com/pref" {
		t.Errorf("meta.requestedUrl = %q, want the raw input", report.Meta.RequestedURL)
	}
}

func TestFinalURLFallsBackToRequested(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{raw: wordpressRaw()}
	opts.Prober = nil

	report, err := AnalyzeURL(context.Background(), "https://example.com/raw", opts)
	if err != nil {
		t.Fatalf("AnalyzeURL() error = %v", err)
	}
	if report.Meta.FinalURL != "https://example.com/raw" {
		t.Errorf("meta.finalUrl = %q, want raw URL fallback", report.Meta.FinalURL)
	}
}

func TestDegradedProbeWarns(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{raw: wordpressRaw()}
	opts.Prober = ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
		return &contract.ProbeData{Degraded: true, DegradedWhy: "timeout"}, nil
	})

	report, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if err != nil {
		t.Fatalf("AnalyzeURL() error = %v", err)
	}
	joined := strings.Join(report.Warnings, "\n")
	if !strings.Contains(joined, "probe degraded (timeout)") {
		t.Errorf("warnings = %v, want a probe degraded (timeout) entry", report.Warnings)
	}
	if !strings.Contains(joined, "httpStatus unknown") {
		t.Errorf("warnings = %v, want an httpStatus unknown entry", report.Warnings)
	}
	if report.PageSummary.HTTPStatus != 0 {
		t.Errorf("pageSummary.httpStatus = %d, want 0 when degraded", report.PageSummary.HTTPStatus)
	}
}

func TestSSRFPropagatesError(t *testing.T) {
	opts := Options{
		Strategy: "mobile",
		Clock:    fixedClock{t: time.Date(2026, 11, 29, 9, 34, 0, 0, time.UTC)},
		PSI:      stubPSI{raw: wordpressRaw()},
		Prober: ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
			return nil, netguard.ErrSSRF
		}),
		Timeout: time.Minute,
	}

	_, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if err == nil {
		t.Fatal("AnalyzeURL() error = nil, want netguard.ErrSSRF")
	}
	if !errors.Is(err, netguard.ErrSSRF) {
		t.Errorf("error = %v, want errors.Is(netguard.ErrSSRF)", err)
	}
	if code := CodeOf(err); code != contract.CodeSSRFBlocked {
		t.Errorf("CodeOf(error) = %q, want %q", code, contract.CodeSSRFBlocked)
	}
}

func TestClockInjection(t *testing.T) {
	start := time.Date(2026, 11, 29, 9, 34, 0, 0, time.UTC)
	clock := &stepClock{times: []time.Time{start, start.Add(1500 * time.Millisecond)}}
	opts := fixedOpts(t)
	opts.Clock = clock

	report, err := AnalyzeFromRawPSI(context.Background(), wordpressRaw(), nil, opts)
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}
	if report.Meta.FetchedAt != start.Format(time.RFC3339) {
		t.Errorf("meta.fetchedAt = %q, want %q", report.Meta.FetchedAt, start.Format(time.RFC3339))
	}
	if report.Meta.AnalysisDurationMs != 1500 {
		t.Errorf("meta.analysisDurationMs = %d, want 1500", report.Meta.AnalysisDurationMs)
	}
}

func TestEngineDoesNotImportFormatter(t *testing.T) {
	source, err := os.ReadFile("engine.go")
	if err != nil {
		t.Fatalf("read engine.go: %v", err)
	}
	// Built from parts so the D10 guard itself is not a grep hit.
	forbidden := "internal" + "/" + "formatter"
	if strings.Contains(string(source), forbidden) {
		t.Fatal("engine.go imports the formatter package; D10 requires a pure library")
	}
}

func TestSSRFWinsOverPSIError(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{err: &psi.Error{Code: contract.CodePSIRateLimit, Msg: "psi: rate limited"}}
	opts.Prober = ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
		return nil, netguard.ErrSSRF
	})
	_, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if CodeOf(err) != contract.CodeSSRFBlocked {
		t.Fatalf("CodeOf(error) = %q, want %q", CodeOf(err), contract.CodeSSRFBlocked)
	}
}

func TestAnalyzeURLRejectsBadInput(t *testing.T) {
	opts := fixedOpts(t)
	cases := []struct {
		name string
		url  string
		want string
	}{
		{"no scheme", "example.com", contract.CodeURLInvalid},
		{"bad scheme", "ftp://example.com", contract.CodeURLInvalid},
		{"control char", "https://exa mple.com", contract.CodeURLInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := AnalyzeURL(context.Background(), tc.url, opts)
			if CodeOf(err) != tc.want {
				t.Fatalf("CodeOf(error) = %q, want %q (err=%v)", CodeOf(err), tc.want, err)
			}
		})
	}
}

func TestAnalyzeURLRequiresPSIClient(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = nil
	_, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if CodeOf(err) != contract.CodePSIUpstream {
		t.Fatalf("CodeOf(error) = %q, want %q", CodeOf(err), contract.CodePSIUpstream)
	}
}

func TestAnalyzeURLPSIErrorIsFatal(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{err: &psi.Error{Code: contract.CodePSIRateLimit, Msg: "psi: rate limited"}}
	_, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if CodeOf(err) != contract.CodePSIRateLimit {
		t.Fatalf("CodeOf(error) = %q, want %q", CodeOf(err), contract.CodePSIRateLimit)
	}
}

func TestAnalyzeURLPSIErrorWithoutCode(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{err: errors.New("boom")}
	_, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if CodeOf(err) != contract.CodePSIUpstream {
		t.Fatalf("CodeOf(error) = %q, want %q", CodeOf(err), contract.CodePSIUpstream)
	}
}

func TestAnalyzeURLProberTransientErrorIsFatal(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{raw: wordpressRaw()}
	opts.Prober = ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
		return nil, &prober.Error{Code: contract.CodeURLInvalid, Msg: "prober: build request failed"}
	})
	_, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if CodeOf(err) != contract.CodeURLInvalid {
		t.Fatalf("CodeOf(error) = %q, want %q", CodeOf(err), contract.CodeURLInvalid)
	}
}

func TestAnalyzeURLFillsProbeSummary(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{raw: wordpressRaw()}
	opts.Prober = ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) {
		return &contract.ProbeData{HTTPStatus: 200, Redirects: 2, Server: "nginx", CDN: "cloudflare"}, nil
	})
	report, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if err != nil {
		t.Fatalf("AnalyzeURL() error = %v", err)
	}
	if report.PageSummary.HTTPStatus != 200 || report.PageSummary.RedirectCount != 2 {
		t.Errorf("pageSummary = %+v, want status 200 and 2 redirects", report.PageSummary)
	}
	if report.PageSummary.Server == nil || *report.PageSummary.Server != "nginx" {
		t.Errorf("pageSummary.server = %v, want nginx", report.PageSummary.Server)
	}
	if report.PageSummary.CDN == nil || *report.PageSummary.CDN != "cloudflare" {
		t.Errorf("pageSummary.cdn = %v, want cloudflare", report.PageSummary.CDN)
	}
	if report.Meta.RequestedURL != "https://example.com" {
		t.Errorf("meta.requestedUrl = %q, want the raw URL", report.Meta.RequestedURL)
	}
}

func TestAnalyzeURLWithoutProber(t *testing.T) {
	opts := fixedOpts(t)
	opts.PSI = stubPSI{raw: wordpressRaw()}
	opts.Prober = nil
	report, err := AnalyzeURL(context.Background(), "https://example.com", opts)
	if err != nil {
		t.Fatalf("AnalyzeURL() error = %v", err)
	}
	if report.PageSummary.HTTPStatus != 0 {
		t.Errorf("pageSummary.httpStatus = %d, want 0 without a prober", report.PageSummary.HTTPStatus)
	}
}

func TestPresetModes(t *testing.T) {
	cases := []struct {
		preset string
		mode   string
	}{
		{"auto", "auto"},
		{"", "auto"},
		{"wordpress", "manual"},
	}
	for _, tc := range cases {
		t.Run(tc.mode+"/"+tc.preset, func(t *testing.T) {
			opts := fixedOpts(t)
			opts.PresetID = tc.preset
			report, err := AnalyzeFromRawPSI(context.Background(), wordpressRaw(), nil, opts)
			if err != nil {
				t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
			}
			if report.Meta.PresetMode != tc.mode {
				t.Errorf("meta.presetMode = %q, want %q", report.Meta.PresetMode, tc.mode)
			}
		})
	}
}

func TestAnalyzeFromRawPSINil(t *testing.T) {
	_, err := AnalyzeFromRawPSI(context.Background(), nil, nil, fixedOpts(t))
	if CodeOf(err) != contract.CodePSIMalformed {
		t.Fatalf("CodeOf(error) = %q, want %q", CodeOf(err), contract.CodePSIMalformed)
	}
}

// referenceRaw decodes the frozen reference PSI fixture.
func referenceRaw(t *testing.T) *contract.RawPSIResponse {
	t.Helper()
	data, err := os.ReadFile("../test/fixtures/psi_reference_mobile.json")
	if err != nil {
		t.Fatalf("read reference fixture: %v", err)
	}
	var raw contract.RawPSIResponse
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode reference fixture: %v", err)
	}
	return &raw
}

// referenceProbe drives the real prober over the reference HTML fixture so the
// detector sees the same signals a live run would.
func referenceProbe(t *testing.T, clock contract.Clock) *contract.ProbeData {
	t.Helper()
	page, err := os.ReadFile("../test/fixtures/html_reference.html")
	if err != nil {
		t.Fatalf("read reference html: %v", err)
	}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{},
			Body:       io.NopCloser(bytes.NewReader(page)),
			Request:    &http.Request{URL: &urlURL},
		}, nil
	})}
	probe, err := prober.Probe(context.Background(), "https://example.com/", prober.Options{HTTP: client, Clock: clock})
	if err != nil {
		t.Fatalf("probe reference html: %v", err)
	}
	return probe
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var urlURL = url.URL{Scheme: "https", Host: "example.com", Path: "/"}

// referenceOpts pins Auto preset, a fixed clock and the no-network seam.
func referenceOpts(t *testing.T) Options {
	t.Helper()
	return Options{
		Strategy: "mobile",
		PresetID: "auto",
		Clock:    fixedClock{t: time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC)},
		PSI:      panicPSI{t: t},
		Prober:   ProbeFunc(func(context.Context, string, prober.Options) (*contract.ProbeData, error) { return nil, nil }),
		Timeout:  time.Minute,
	}
}

func recsForAudit(recs []contract.Recommendation, auditID string) []contract.Recommendation {
	out := []contract.Recommendation{}
	for _, rec := range recs {
		if rec.AuditID == auditID {
			out = append(out, rec)
		}
	}
	return out
}

func containsWarning(warnings []string, substr string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, substr) {
			return true
		}
	}
	return false
}

// TestReferenceReportEndToEnd proves Waves 1-4 hold simultaneously on one
// realistic report: CLS unit conversion, decoded provenance, version+evidence,
// tier-1 reachability, absolute-bytes ranking, metric-audit coverage and the
// absence of version-rejection noise.
func TestReferenceReportEndToEnd(t *testing.T) {
	opts := referenceOpts(t)
	clock := opts.Clock
	report, err := AnalyzeFromRawPSI(context.Background(), referenceRaw(t), referenceProbe(t, clock), opts)
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}

	t.Run("cls_is_unitless", func(t *testing.T) {
		if report.Metrics.Field.CLS == nil || report.Metrics.Field.CLS.P75 != 0.50 {
			t.Fatalf("field.cls.p75 = %+v, want 0.50", report.Metrics.Field.CLS)
		}
		if report.Metrics.Lab.CLS == nil || *report.Metrics.Lab.CLS != 0.00 {
			t.Fatalf("lab.cls = %v, want 0.00", report.Metrics.Lab.CLS)
		}
	})

	t.Run("version_and_evidence_present", func(t *testing.T) {
		if len(report.DetectedStacks) == 0 {
			t.Fatal("detectedStacks is empty")
		}
		stack := report.DetectedStacks[0]
		if stack.Name != "WordPress" {
			t.Errorf("stack.name = %q, want WordPress", stack.Name)
		}
		if stack.Version == nil || *stack.Version != "6.7" {
			t.Errorf("stack.version = %v, want 6.7", stack.Version)
		}
		if len(stack.Evidence) < 1 {
			t.Errorf("stack.evidence = %v, want at least one entry", stack.Evidence)
		}
	})

	t.Run("provenance_decoded", func(t *testing.T) {
		if report.Meta.FetchedAt != "2026-12-05T04:00:00Z" {
			t.Errorf("meta.fetchedAt = %q, want 2026-12-05T04:00:00Z", report.Meta.FetchedAt)
		}
		if report.Meta.Locale != "en-US" {
			t.Errorf("meta.locale = %q, want en-US", report.Meta.Locale)
		}
		if report.Meta.LighthouseVersion != "12.6.0" {
			t.Errorf("meta.lighthouseVersion = %q, want 12.6.0", report.Meta.LighthouseVersion)
		}
	})

	t.Run("preset_tier_reached", func(t *testing.T) {
		found := false
		for _, rec := range report.Recommendations {
			if rec.Source == "custom_preset" {
				found = true
			}
		}
		if !found {
			t.Fatalf("recommendations = %+v, want at least one custom_preset", report.Recommendations)
		}
	})

	t.Run("gtm_outranks_css", func(t *testing.T) {
		third := recsForAudit(report.Recommendations, "total-byte-weight")
		css := recsForAudit(report.Recommendations, "unused-css-rules")
		if len(third) == 0 || len(css) == 0 {
			t.Fatalf("recommendations = %+v, want total-byte-weight and unused-css-rules", report.Recommendations)
		}
		var thirdRec, cssRec *contract.Recommendation
		for i := range report.Recommendations {
			if report.Recommendations[i].ID == "third-party-wordpress-total-byte-weight" {
				thirdRec = &report.Recommendations[i]
			}
			if report.Recommendations[i].ID == "wp-split-plugin-css" {
				cssRec = &report.Recommendations[i]
			}
		}
		if thirdRec == nil || cssRec == nil {
			t.Fatalf("recommendations = %+v, want third-party-wordpress-total-byte-weight and wp-split-plugin-css", report.Recommendations)
		}
		if thirdRec.ImpactScore <= cssRec.ImpactScore {
			t.Errorf("GTM impact %.2f must outrank CSS impact %.2f", thirdRec.ImpactScore, cssRec.ImpactScore)
		}
	})

	t.Run("lcp_and_tbt_recommended", func(t *testing.T) {
		if len(recsForAudit(report.Recommendations, "largest-contentful-paint")) == 0 {
			t.Errorf("recommendations = %+v, want a largest-contentful-paint entry", report.Recommendations)
		}
		if len(recsForAudit(report.Recommendations, "total-blocking-time")) == 0 {
			t.Errorf("recommendations = %+v, want a total-blocking-time entry", report.Recommendations)
		}
	})

	t.Run("no_version_rejection_warning", func(t *testing.T) {
		if containsWarning(report.Warnings, "does not satisfy preset range") {
			t.Errorf("warnings = %v, want no version-rejection line", report.Warnings)
		}
	})

	t.Run("no_silent_drop", func(t *testing.T) {
		actionable := 0
		for _, audit := range report.Audits {
			if audit.Score != nil && *audit.Score < 1.0 {
				switch audit.ScoreDisplayMode {
				case contract.DisplayModeNumeric, contract.DisplayModeMetricSavings, contract.DisplayModeBinary:
					actionable++
				}
			}
		}
		noRule := 0
		for _, warning := range report.Warnings {
			if strings.Contains(warning, "rules: no rule for audit") {
				noRule++
			}
		}
		if got := len(report.Recommendations) + noRule; got != actionable {
			t.Errorf("recs(%d) + no-rule warnings(%d) = %d, want actionable audits %d",
				len(report.Recommendations), noRule, got, actionable)
		}
	})
}

// TestReferenceLighthouseVersionFromFixture proves the lighthouseVersion is read
// from the PSI payload, not the hardcoded fallback: 9.9.9 changes through.
func TestReferenceLighthouseVersionFromFixture(t *testing.T) {
	raw := referenceRaw(t)
	raw.LighthouseResult.LighthouseVersion = "9.9.9"

	report, err := AnalyzeFromRawPSI(context.Background(), raw, nil, referenceOpts(t))
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}
	if report.Meta.LighthouseVersion != "9.9.9" {
		t.Errorf("meta.lighthouseVersion = %q, want 9.9.9", report.Meta.LighthouseVersion)
	}
}

// TestInputPageURLPlumbed proves PSI's finalUrl reaches rules.Input.PageURL: the
// audit items carry no entity verdict and no per-item flag, so only the page-host
// comparison can classify the GTM asset as third-party.
func TestInputPageURLPlumbed(t *testing.T) {
	raw := wordpressRaw()
	raw.LighthouseResult.FinalURL = "https://example.com/home"
	raw.LighthouseResult.RequestedURL = "https://example.com/"
	raw.LighthouseResult.Entities = nil
	raw.LighthouseResult.Audits["total-byte-weight"] = contract.RawAudit{
		ID: "total-byte-weight", Score: ptr(0.5),
		ScoreDisplayMode: ptr(contract.DisplayModeNumeric),
		Details: &contract.RawAuditDetails{Items: []contract.RawAuditItem{
			{URL: ptr("https://www.googletagmanager.com/gtm.js"), TotalBytes: ptr(200000.0)},
			{URL: ptr("https://example.com/app.css"), TotalBytes: ptr(79000.0)},
		}},
	}

	report, err := AnalyzeFromRawPSI(context.Background(), raw, nil, fixedOpts(t))
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}
	if findRec(report.Recommendations, "wp-reduce-total-bytes") != nil {
		t.Fatalf("page-host comparison must suppress the framework total-bytes advice: %+v", report.Recommendations)
	}
	if findRec(report.Recommendations, "third-party-wordpress-total-byte-weight") == nil {
		t.Fatalf("recommendations = %+v, want third-party-wordpress-total-byte-weight", report.Recommendations)
	}
}

// TestPageURLFallsBackToRequestedURL proves the wiring uses requestedUrl when
// finalUrl is absent.
func TestPageURLFallsBackToRequestedURL(t *testing.T) {
	raw := wordpressRaw()
	raw.LighthouseResult.RequestedURL = "https://example.com/"
	raw.LighthouseResult.Entities = nil
	raw.LighthouseResult.Audits["total-byte-weight"] = contract.RawAudit{
		ID: "total-byte-weight", Score: ptr(0.5),
		ScoreDisplayMode: ptr(contract.DisplayModeNumeric),
		Details: &contract.RawAuditDetails{Items: []contract.RawAuditItem{
			{URL: ptr("https://www.googletagmanager.com/gtm.js"), TotalBytes: ptr(200000.0)},
			{URL: ptr("https://example.com/app.css"), TotalBytes: ptr(79000.0)},
		}},
	}

	report, err := AnalyzeFromRawPSI(context.Background(), raw, nil, fixedOpts(t))
	if err != nil {
		t.Fatalf("AnalyzeFromRawPSI() error = %v", err)
	}
	if findRec(report.Recommendations, "third-party-wordpress-total-byte-weight") == nil {
		t.Fatalf("requestedUrl fallback not applied, got %+v", report.Recommendations)
	}
}
