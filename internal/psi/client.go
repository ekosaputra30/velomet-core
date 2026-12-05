package psi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/netguard"
)

const (
	defaultBaseURL  = "https://www.googleapis.com/pagespeedonline/v5/runPagespeed"
	defaultTimeout  = 60 * time.Second
	defaultStrategy = "mobile"
	apiKeyHeader    = "X-Goog-Api-Key"
	redacted        = "[REDACTED]"
	maxBodyBytes    = 8 << 20
)

var categories = []string{"performance", "accessibility", "best-practices", "seo"}

// Options configures the PSI client. Zero values fall back to defaults.
type Options struct {
	APIKey   string
	FileKey  string
	Strategy string
	Timeout  time.Duration
	BaseURL  string
	HTTP     *http.Client
	Sleep    Sleeper
	Clock    contract.Clock
	Rand     func() float64
	// Env resolves PSI_API_KEY when neither FileKey nor APIKey is set.
	// Nil falls back to the process environment.
	Env func(string) string
	// Observe receives attempt diagnostics. Nil emits no events.
	Observe Observer
}

// Stage is a fixed lifecycle label. Only these values are emitted.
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

// Event is the allowlisted diagnostic payload for one PSI attempt. Every field
// is a primitive or a fixed enum label, so an Event is always safe to format.
type Event struct {
	Stage          Stage
	Attempt        int
	MaxAttempts    int
	HTTPStatus     int
	MediaType      string
	DeclaredLength int64
	HasLength      bool
	BytesRead      int64
	Elapsed        time.Duration
	Outcome        Outcome
}

// Observer receives diagnostic events. A nil Observer emits nothing.
type Observer func(Event)

// Error is a structured PSI failure carrying a report error code.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// CodeOf extracts the structured code from err, if any.
func CodeOf(err error) string {
	var pe *Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// Client is a PSI v5 API client with header-only BYOK and bounded retries.
type Client struct {
	opts Options
	http *http.Client
}

// New builds a Client, defaulting HTTP to an SSRF-guarded transport.
func New(opts Options) *Client {
	opts = withDefaults(opts)
	c := &Client{opts: opts}
	if opts.HTTP != nil {
		c.http = opts.HTTP
	} else {
		c.http = &http.Client{
			Transport:     netguard.NewTransport(nil),
			CheckRedirect: netguard.CheckRedirect,
		}
	}
	return c
}

func withDefaults(opts Options) Options {
	if opts.Strategy == "" {
		opts.Strategy = defaultStrategy
	}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if opts.BaseURL == "" {
		opts.BaseURL = defaultBaseURL
	}
	if opts.Sleep == nil {
		opts.Sleep = realSleeper{}
	}
	if opts.Rand == nil {
		opts.Rand = rand.Float64
	}
	if opts.Clock == nil {
		opts.Clock = realClock{}
	}
	return opts
}

// realClock is the production clock used when no seam is injected.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// merge overlays non-zero per-call options onto the client defaults.
func (c *Client) merge(call Options) Options {
	merged := c.opts
	if call.APIKey != "" {
		merged.APIKey = call.APIKey
	}
	if call.FileKey != "" {
		merged.FileKey = call.FileKey
	}
	if call.Strategy != "" {
		merged.Strategy = call.Strategy
	}
	if call.Timeout > 0 {
		merged.Timeout = call.Timeout
	}
	if call.BaseURL != "" {
		merged.BaseURL = call.BaseURL
	}
	if call.Sleep != nil {
		merged.Sleep = call.Sleep
	}
	if call.Clock != nil {
		merged.Clock = call.Clock
	}
	if call.Rand != nil {
		merged.Rand = call.Rand
	}
	if call.Observe != nil {
		merged.Observe = call.Observe
	}
	return merged
}

// resolveKey applies precedence FileKey > APIKey > PSI_API_KEY.
func resolveKey(opts Options) string {
	if opts.FileKey != "" {
		return opts.FileKey
	}
	if opts.APIKey != "" {
		return opts.APIKey
	}
	if opts.Env != nil {
		return opts.Env("PSI_API_KEY")
	}
	return os.Getenv("PSI_API_KEY")
}

// Fetch performs the PSI request with retry only for 429 and 500.
func (c *Client) Fetch(ctx context.Context, target string, opts Options) (*contract.RawPSIResponse, error) {
	merged := c.merge(opts)
	key := resolveKey(merged)
	ctx, cancel := context.WithTimeout(ctx, merged.Timeout)
	defer cancel()

	bo := newBackoff(merged.Sleep, merged.Rand)
	for attempt := 0; attempt < contract.PSIMaxAttempts; attempt++ {
		raw, retry, err := c.attempt(ctx, target, merged, key, attempt+1)
		if err == nil {
			return raw, nil
		}
		if !retry {
			return nil, err
		}
		if attempt == contract.PSIMaxAttempts-1 {
			return nil, redactError(&Error{
				Code: contract.CodePSIRateLimit,
				Msg:  "psi: rate limited after maximum attempts",
			}, key)
		}
		if waitErr := bo.wait(ctx, attempt); waitErr != nil {
			return nil, redactError(timeoutError(waitErr), key)
		}
	}
	return nil, &Error{Code: contract.CodePSIRateLimit, Msg: "psi: retries exhausted"}
}

// attempt issues a single request, reporting whether a retry is warranted.
func (c *Client) attempt(ctx context.Context, target string, opts Options, key string, attempt int) (*contract.RawPSIResponse, bool, error) {
	started := opts.Clock.Now()
	opts.emit(Event{Stage: StageAttemptStart, Attempt: attempt, MaxAttempts: contract.PSIMaxAttempts})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildURL(opts, target), nil)
	if err != nil {
		opts.emitEnd(attempt, started, Event{Outcome: OutcomeHTTPError})
		return nil, false, &Error{Code: contract.CodePSIUpstream, Msg: "psi: build request failed"}
	}
	req.Header.Set("Accept", "application/json")
	if key != "" {
		req.Header.Set(apiKeyHeader, key)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		opts.emitEnd(attempt, started, Event{Outcome: OutcomeReadError})
		return nil, false, redactError(classifyTransportError(err), key)
	}
	defer resp.Body.Close()

	meta := responseMeta(resp)
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	meta.BytesRead = int64(len(body))
	if readErr != nil {
		meta.Outcome = OutcomeReadError
		opts.emitEnd(attempt, started, meta)
		return nil, false, redactError(&Error{Code: contract.CodePSIUpstream, Msg: "psi: read response failed"}, key)
	}

	// Status is decided before any body classification: a retry-eligible
	// status must retry regardless of how large the body is.
	if outcome, retry, statusErr := statusOutcome(resp.StatusCode); outcome != "" {
		meta.Outcome = outcome
		opts.emitEnd(attempt, started, meta)
		return nil, retry, statusErr
	}
	return decodeBody(opts, attempt, started, meta, body)
}

// decodeBody classifies a 200 response body, emitting the attempt outcome.
func decodeBody(opts Options, attempt int, started time.Time, meta Event, body []byte) (*contract.RawPSIResponse, bool, error) {
	if int64(len(body)) > maxBodyBytes {
		meta.Outcome = OutcomeOversized
		opts.emitEnd(attempt, started, meta)
		return nil, false, malformedError()
	}
	var raw contract.RawPSIResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		meta.Outcome = classifyMalformed(body, meta.MediaType)
		opts.emitEnd(attempt, started, meta)
		return nil, false, malformedError()
	}
	meta.Outcome = OutcomeOK
	opts.emitEnd(attempt, started, meta)
	return &raw, false, nil
}

// statusOutcome maps an HTTP status to its diagnostic outcome. An empty
// outcome means the body should be decoded.
func statusOutcome(status int) (Outcome, bool, error) {
	switch status {
	case http.StatusTooManyRequests, http.StatusInternalServerError:
		return OutcomeRetry, true, &Error{
			Code: contract.CodePSIRateLimit,
			Msg:  fmt.Sprintf("psi: upstream returned %d", status),
		}
	case http.StatusOK:
		return "", false, nil
	default:
		return OutcomeHTTPError, false, &Error{
			Code: contract.CodePSIUpstream,
			Msg:  fmt.Sprintf("psi: upstream returned %d", status),
		}
	}
}

// classifyMalformed distinguishes HTML-like payloads from other invalid JSON.
func classifyMalformed(body []byte, mediaType string) Outcome {
	if isHTMLMediaType(mediaType) || hasHTMLPrefix(body) {
		return OutcomeHTMLLike
	}
	return OutcomeInvalidJSON
}

// isHTMLMediaType reports whether a normalized media type is HTML-like.
func isHTMLMediaType(mediaType string) bool {
	return mediaType == "text/html" || mediaType == "application/xhtml+xml"
}

// hasHTMLPrefix checks the first 512 bytes for an anchored HTML signature,
// ignoring leading whitespace and an optional UTF-8 BOM.
func hasHTMLPrefix(body []byte) bool {
	if len(body) > 512 {
		body = body[:512]
	}
	trimmed := bytes.TrimLeft(body, " \t\r\n")
	trimmed = bytes.TrimPrefix(trimmed, []byte("\ufeff"))
	trimmed = bytes.TrimLeft(trimmed, " \t\r\n")
	lower := bytes.ToLower(trimmed)
	return bytes.HasPrefix(lower, []byte("<!doctype html")) || bytes.HasPrefix(lower, []byte("<html"))
}

// normalizeMediaType returns the bare lowercased media type, or "" when absent.
func normalizeMediaType(raw string) string {
	if idx := strings.IndexByte(raw, ';'); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

// responseMeta captures allowlisted response metadata, never raw headers.
func responseMeta(resp *http.Response) Event {
	meta := Event{
		HTTPStatus: resp.StatusCode,
		MediaType:  normalizeMediaType(resp.Header.Get("Content-Type")),
	}
	if resp.ContentLength >= 0 {
		meta.DeclaredLength = resp.ContentLength
		meta.HasLength = true
	}
	return meta
}

// emit delivers an event only when an observer is configured.
func (o Options) emit(ev Event) {
	if o.Observe != nil {
		o.Observe(ev)
	}
}

// emitEnd stamps and delivers an attempt-end event.
func (o Options) emitEnd(attempt int, started time.Time, ev Event) {
	if o.Observe == nil {
		return
	}
	ev.Stage = StageAttemptEnd
	ev.Attempt = attempt
	ev.MaxAttempts = contract.PSIMaxAttempts
	ev.Elapsed = o.Clock.Now().Sub(started)
	o.Observe(ev)
}

// malformedError returns the frozen malformed-response error.
func malformedError() error {
	return &Error{Code: contract.CodePSIMalformed, Msg: "psi: malformed JSON response"}
}

func buildURL(opts Options, target string) string {
	values := url.Values{}
	values.Set("url", target)
	values.Set("strategy", opts.Strategy)
	for _, category := range categories {
		values.Add("category", category)
	}
	return opts.BaseURL + "?" + values.Encode()
}

// classifyTransportError converts a transport failure into a coded error
// without formatting the raw *url.Error (which may embed the key).
func classifyTransportError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return timeoutError(err)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Timeout() {
		return timeoutError(err)
	}
	return &Error{Code: contract.CodePSIUpstream, Msg: "psi: request failed"}
}

// timeoutError returns a fixed-message timeout error. It deliberately never
// formats the underlying *url.Error, which can embed sensitive request detail.
func timeoutError(error) error {
	return &Error{Code: contract.CodePSITimeout, Msg: "psi: request timed out"}
}

// redactError scrubs the API key from any error message before it escapes.
func redactError(err error, key string) error {
	if key == "" {
		return err
	}
	var pe *Error
	if errors.As(err, &pe) {
		return &Error{Code: pe.Code, Msg: strings.ReplaceAll(pe.Msg, key, redacted)}
	}
	return errors.New(strings.ReplaceAll(err.Error(), key, redacted))
}
