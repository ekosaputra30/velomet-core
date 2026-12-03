package psi

import (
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
}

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
	return opts
}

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
		raw, retry, err := c.attempt(ctx, target, merged, key)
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
func (c *Client) attempt(ctx context.Context, target string, opts Options, key string) (*contract.RawPSIResponse, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buildURL(opts, target), nil)
	if err != nil {
		return nil, false, &Error{Code: contract.CodePSIUpstream, Msg: "psi: build request failed"}
	}
	req.Header.Set("Accept", "application/json")
	if key != "" {
		req.Header.Set(apiKeyHeader, key)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, false, redactError(classifyTransportError(err), key)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, false, redactError(&Error{Code: contract.CodePSIUpstream, Msg: "psi: read response failed"}, key)
	}

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusInternalServerError {
		return nil, true, &Error{
			Code: contract.CodePSIRateLimit,
			Msg:  fmt.Sprintf("psi: upstream returned %d", resp.StatusCode),
		}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, &Error{
			Code: contract.CodePSIUpstream,
			Msg:  fmt.Sprintf("psi: upstream returned %d", resp.StatusCode),
		}
	}

	var raw contract.RawPSIResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, false, &Error{Code: contract.CodePSIMalformed, Msg: "psi: malformed JSON response"}
	}
	return &raw, false, nil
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
