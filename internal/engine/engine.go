// Package engine composes the PSI fetch, probe, detection, normalization and
// rule evaluation into one deterministic report. It is a pure library: it never
// formats output (D10) and never reads the wall clock directly (G8).
package engine

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/detector"
	"github.com/ekosaputra30/velomet-core/internal/netguard"
	"github.com/ekosaputra30/velomet-core/internal/normalizer"
	"github.com/ekosaputra30/velomet-core/internal/prober"
	"github.com/ekosaputra30/velomet-core/internal/psi"
	"github.com/ekosaputra30/velomet-core/internal/rules"
)

const (
	defaultStrategy = "mobile"
	presetAuto      = "auto"
	presetManual    = "manual"

	psiVersion        = "5.0"
	lighthouseVersion = "12.6.0"
	locale            = "en-US"
)

// PSIClient is the PSI consumer seam owned by this package.
type PSIClient interface {
	Fetch(ctx context.Context, rawURL string, o psi.Options) (*contract.RawPSIResponse, error)
}

// Prober is the probe consumer seam owned by this package.
type Prober interface {
	Probe(ctx context.Context, rawURL string, o prober.Options) (*contract.ProbeData, error)
}

// ProbeFunc adapts the package-level prober.Probe function to Prober.
type ProbeFunc func(context.Context, string, prober.Options) (*contract.ProbeData, error)

// Probe satisfies Prober.
func (f ProbeFunc) Probe(ctx context.Context, u string, o prober.Options) (*contract.ProbeData, error) {
	return f(ctx, u, o)
}

// Options configures an analysis run.
type Options struct {
	Strategy string
	PresetID string // D8: singular; "auto" or empty means automatic detection.
	Clock    contract.Clock
	PSI      PSIClient
	Prober   Prober
	Timeout  time.Duration
	// StartedAt is the wall-clock instant the network phase began. Zero means
	// AnalyzeFromRawPSI uses Clock.Now().
	StartedAt time.Time
}

// Error is a coded engine failure that never carries the API key.
type Error struct {
	Code string
	Msg  string
	Err  error
}

func (e *Error) Error() string { return e.Msg }
func (e *Error) Unwrap() error { return e.Err }

// CodeOf extracts the report error code from err, if any.
func CodeOf(err error) string {
	var ee *Error
	if errors.As(err, &ee) {
		return ee.Code
	}
	return ""
}

// clockFunc adapts a plain function to contract.Clock. It is used only as the
// injectable default so production code never calls the wall clock inline.
type clockFunc func() time.Time

func (f clockFunc) Now() time.Time { return f() }

var defaultClock contract.Clock = clockFunc(time.Now)

// AnalyzeURL validates the URL, fetches PSI and probes the page concurrently,
// then delegates to AnalyzeFromRawPSI. It returns a coded error on failure.
func AnalyzeURL(ctx context.Context, rawURL string, opts Options) (contract.EngineReport, error) {
	if err := validateURL(rawURL); err != nil {
		return contract.NewEmptyReport(), err
	}
	if opts.PSI == nil {
		return contract.NewEmptyReport(), &Error{Code: contract.CodePSIUpstream, Msg: "engine: no PSI client configured"}
	}
	opts = withDefaults(opts)
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}

	start := opts.Clock.Now()
	opts.StartedAt = start
	raw, probe, probeWarn, err := fetchBoth(ctx, rawURL, opts)
	if err != nil {
		return contract.NewEmptyReport(), err
	}

	report, err := AnalyzeFromRawPSI(ctx, raw, probe, opts)
	if err != nil {
		return contract.NewEmptyReport(), err
	}
	report.Meta.RequestedURL = rawURL
	report.Meta.FinalURL = finalURL(raw, rawURL)
	applyProbeSummary(&report, probe)
	if probeWarn != "" {
		report.Warnings = append(report.Warnings, probeWarn)
	}
	return report, nil
}

// finalURL prefers PSI's post-redirect URL and falls back to the requested URL.
func finalURL(raw *contract.RawPSIResponse, rawURL string) string {
	if raw != nil && raw.LighthouseResult.FinalURL != "" {
		return raw.LighthouseResult.FinalURL
	}
	return rawURL
}

// fetchBoth runs the PSI fetch and the page probe concurrently. A PSI failure
// is fatal; an SSRF rejection is fatal; a degraded probe yields a warning.
func fetchBoth(ctx context.Context, rawURL string, opts Options) (*contract.RawPSIResponse, *contract.ProbeData, string, error) {
	var (
		wg       sync.WaitGroup
		raw      *contract.RawPSIResponse
		probe    *contract.ProbeData
		psiErr   error
		probeErr error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		raw, psiErr = opts.PSI.Fetch(ctx, rawURL, psi.Options{Strategy: opts.Strategy, Timeout: opts.Timeout})
	}()
	go func() {
		defer wg.Done()
		if opts.Prober == nil {
			return
		}
		probe, probeErr = opts.Prober.Probe(ctx, rawURL, prober.Options{})
	}()
	wg.Wait()

	// A refusal is the most specific verdict about the target; report it before
	// any upstream failure so a non-public URL never reads as a PSI problem.
	if probeErr != nil && errors.Is(probeErr, netguard.ErrSSRF) {
		return nil, nil, "", &Error{
			Code: contract.CodeSSRFBlocked,
			Msg:  "refused: target resolves to a non-public address. Only public URLs are analyzed.",
			Err:  netguard.ErrSSRF,
		}
	}
	if psiErr != nil {
		code := psi.CodeOf(psiErr)
		if code == "" {
			code = contract.CodePSIUpstream
		}
		return nil, nil, "", &Error{Code: code, Msg: psiErr.Error(), Err: psiErr}
	}
	if probeErr != nil {
		return nil, nil, "", &Error{Code: contract.CodeURLInvalid, Msg: probeErr.Error(), Err: probeErr}
	}
	if probe != nil && probe.Degraded {
		return raw, probe, degradedWarning(probe), nil
	}
	return raw, probe, "", nil
}

// AnalyzeFromRawPSI evaluates an already-fetched PSI response. It performs no
// network I/O and is the primary regression path.
func AnalyzeFromRawPSI(ctx context.Context, raw *contract.RawPSIResponse,
	probe *contract.ProbeData, opts Options) (contract.EngineReport, error) {
	if raw == nil {
		return contract.NewEmptyReport(), &Error{Code: contract.CodePSIMalformed, Msg: "engine: nil PSI response"}
	}
	opts = withDefaults(opts)
	start := opts.StartedAt
	if start.IsZero() {
		start = opts.Clock.Now()
	}
	normalized, err := normalizer.Normalize(normalizer.Input{PSI: raw})
	if err != nil {
		return contract.NewEmptyReport(), &Error{Code: contract.CodePSIMalformed, Msg: err.Error(), Err: err}
	}
	presetID := normalizePreset(opts.PresetID)
	stacks := detector.Detect(detector.Input{Probe: probe, PSI: raw, PresetID: presetID})
	pageURL := raw.LighthouseResult.FinalURL
	if pageURL == "" {
		pageURL = raw.LighthouseResult.RequestedURL
	}
	recs, ruleWarnings := rules.Evaluate(rules.Input{
		Stacks:   stacks,
		Audits:   normalized.Audits,
		Probe:    probe,
		Entities: raw.LighthouseResult.Entities,
		PresetID: presetID,
		PageURL:  pageURL,
	})
	end := opts.Clock.Now()

	report := contract.NewEmptyReport()
	report.Meta = contract.Meta{
		Strategy:           opts.Strategy,
		FetchedAt:          fetchedAt(raw, start),
		AnalysisDurationMs: end.Sub(start).Milliseconds(),
		PSIVersion:         psiVersion,
		LighthouseVersion:  metaString(raw.LighthouseResult.LighthouseVersion, lighthouseVersion),
		Locale:             metaString(localeFromRaw(raw), locale),
		PresetMode:         presetMode(presetID),
	}
	report.Scores = normalized.Scores
	report.Metrics = normalized.Metrics
	report.PageSummary = normalized.PageSummary
	report.DetectedStacks = stacks
	report.Audits = normalized.Audits
	report.Recommendations = recs
	report.Warnings = append(report.Warnings, normalized.Warnings...)
	report.Warnings = append(report.Warnings, ruleWarnings...)
	return report, nil
}

// metaString returns value when PSI supplied one, otherwise the documented
// last-resort constant.
func metaString(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func localeFromRaw(raw *contract.RawPSIResponse) string {
	if raw.LighthouseResult.ConfigSettings != nil {
		return raw.LighthouseResult.ConfigSettings.Locale
	}
	return ""
}

// fetchedAt uses PSI's fetchTime when present, otherwise the start instant.
func fetchedAt(raw *contract.RawPSIResponse, start time.Time) string {
	if raw.LighthouseResult.FetchTime != "" {
		return raw.LighthouseResult.FetchTime
	}
	return start.UTC().Format(time.RFC3339)
}

func withDefaults(opts Options) Options {
	if opts.Strategy == "" {
		opts.Strategy = defaultStrategy
	}
	if opts.Clock == nil {
		opts.Clock = defaultClock
	}
	return opts
}

func validateURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return &Error{Code: contract.CodeURLInvalid, Msg: "invalid URL: " + rawURL, Err: err}
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return &Error{Code: contract.CodeURLInvalid, Msg: "invalid URL: " + rawURL}
	}
	return nil
}

func normalizePreset(id string) string {
	if id == presetAuto {
		return ""
	}
	return id
}

func presetMode(id string) string {
	if id == "" {
		return presetAuto
	}
	return presetManual
}

func applyProbeSummary(report *contract.EngineReport, probe *contract.ProbeData) {
	if probe == nil {
		return
	}
	if probe.Degraded {
		reason := probe.DegradedWhy
		if reason == "" {
			reason = "unknown cause"
		}
		report.Warnings = append(report.Warnings,
			fmt.Sprintf("page summary: probe degraded (%s); httpStatus unknown (0)", reason))
		return
	}
	report.PageSummary.HTTPStatus = int64(probe.HTTPStatus)
	report.PageSummary.RedirectCount = int64(probe.Redirects)
	if probe.Server != "" {
		server := probe.Server
		report.PageSummary.Server = &server
	}
	if probe.CDN != "" {
		cdn := probe.CDN
		report.PageSummary.CDN = &cdn
	}
}

func degradedWarning(probe *contract.ProbeData) string {
	reason := probe.DegradedWhy
	if reason == "" {
		reason = "unknown cause"
	}
	return fmt.Sprintf("%s: prober degraded (%s); continuing without probe signals",
		contract.CodeProberDegraded, reason)
}
