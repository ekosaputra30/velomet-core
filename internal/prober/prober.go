package prober

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/netguard"
)

const (
	encodedBodyLimit = 1024
	snippetLimit     = 512
)

var (
	attrURLPattern  = regexp.MustCompile(`(?i)(?:src|href)\s*=\s*["']([^"']+)["']`)
	dataVuePattern  = regexp.MustCompile(`data-v-[A-Za-z0-9]+`)
	generatorFirst  = regexp.MustCompile(`(?i)<meta[^>]*name=["']generator["'][^>]*content=["']([^"']*)["']`)
	generatorSecond = regexp.MustCompile(`(?i)<meta[^>]*content=["']([^"']*)["'][^>]*name=["']generator["']`)
)

var assetTokens = []string{"/_next/static/", "/wp-content/", "/_astro/", "/build/assets/"}

var signalHeaders = []string{
	"server",
	"x-powered-by",
	"cf-cache-status",
	"cf-ray",
	"x-litespeed-cache",
	"x-vercel-id",
}

// Options configures the prober. Zero values fall back to contract defaults.
type Options struct {
	Timeout      time.Duration
	MaxHTMLBytes int64
	HTTP         *http.Client
	// Clock measures TTFB. Nil falls back to the real clock.
	Clock contract.Clock
}

// realClock is the production clock used when Options.Clock is nil.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func normalizeOptions(opts Options) Options {
	if opts.Timeout <= 0 {
		opts.Timeout = contract.ProberTimeout
	}
	if opts.MaxHTMLBytes <= 0 {
		opts.MaxHTMLBytes = contract.ProberMaxHTMLBytes
	}
	return opts
}

func defaultClient(timeout time.Duration) *http.Client {
	transport := netguard.NewTransport(nil)
	transport.DisableCompression = true
	return &http.Client{
		Transport:     transport,
		CheckRedirect: netguard.CheckRedirect,
		Timeout:       timeout,
	}
}

// guardedClient wraps the active client so every redirect hop is validated and
// counted, even when the caller injected its own *http.Client. The netguard
// policy is always enforced; any caller-supplied chain runs only after it.
func guardedClient(base *http.Client, redirects *int) *http.Client {
	client := *base
	chain := base.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		*redirects = len(via)
		if err := netguard.CheckRedirect(req, via); err != nil {
			return err
		}
		if chain != nil {
			return chain(req, via)
		}
		return nil
	}
	return &client
}

// Probe fetches a page and extracts raw signals. Guard rejection is fatal
// (netguard.ErrSSRF, nil data); transient transport failures degrade instead.
func Probe(ctx context.Context, rawURL string, opts Options) (*contract.ProbeData, error) {
	opts = normalizeOptions(opts)
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	client := opts.HTTP
	if client == nil {
		client = defaultClient(opts.Timeout)
	}
	var redirects int
	client = guardedClient(client, &redirects)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, &Error{Code: contract.CodeURLInvalid, Msg: "prober: build request failed"}
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Encoding", "identity")

	clock := opts.Clock
	if clock == nil {
		clock = realClock{}
	}
	start := clock.Now()
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, netguard.ErrSSRF) {
			return nil, netguard.ErrSSRF
		}
		return degraded("transport failure: " + err.Error()), nil
	}
	defer resp.Body.Close()

	pd := &contract.ProbeData{
		HTTPStatus: resp.StatusCode,
		Headers:    make(map[string]string),
		TTFBms:     int(clock.Now().Sub(start).Milliseconds()),
		Redirects:  redirects,
	}
	collectHeaders(pd, resp)
	pd.CDN = detectCDN(pd.Headers)

	body, err := readBody(resp, opts.MaxHTMLBytes)
	if err != nil {
		return degraded("body read failure: " + err.Error()), nil
	}
	pd.TotalBytes = len(body)
	pd.RequestCount = 1
	if resp.Header.Get("Content-Encoding") == "" {
		collectHTML(pd, body)
	}
	return pd, nil
}

// Error is a structured prober error carrying a report code.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func degraded(reason string) *contract.ProbeData {
	return &contract.ProbeData{Degraded: true, DegradedWhy: reason}
}

// readBody caps the read; encoded responses are drained through a tiny limit
// so a gzip/brotli bomb cannot inflate into memory.
func readBody(resp *http.Response, maxBytes int64) ([]byte, error) {
	limit := maxBytes
	if resp.Header.Get("Content-Encoding") != "" {
		limit = encodedBodyLimit
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, err
	}
	// Discard anything beyond the limit so the connection can be reused.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, encodedBodyLimit))
	return body, nil
}

func collectHeaders(pd *contract.ProbeData, resp *http.Response) {
	for _, name := range signalHeaders {
		if value := resp.Header.Get(name); value != "" {
			pd.Headers[name] = value
		}
	}
	if pd.Server == "" {
		pd.Server = resp.Header.Get("server")
	}
	for _, cookie := range resp.Cookies() {
		if cookie.Name != "" {
			pd.CookieNames = append(pd.CookieNames, cookie.Name)
		}
	}
}

func detectCDN(headers map[string]string) string {
	switch {
	case headers["cf-ray"] != "" || headers["cf-cache-status"] != "":
		return "cloudflare"
	case headers["x-vercel-id"] != "":
		return "vercel"
	case headers["x-litespeed-cache"] != "":
		return "litespeed"
	case strings.Contains(strings.ToLower(headers["server"]), "cloudflare"):
		return "cloudflare"
	default:
		return ""
	}
}

func collectHTML(pd *contract.ProbeData, body []byte) {
	html := string(body)
	if len(html) > snippetLimit {
		pd.HTMLSnippet = html[:snippetLimit]
	} else {
		pd.HTMLSnippet = html
	}
	// ProbeData has no dedicated generator field; record it alongside the
	// extracted signal headers so downstream detection can read it without
	// re-parsing HTMLSnippet.
	if gen := extractGenerator(html); gen != "" {
		pd.Headers["meta-generator"] = gen
	}
	pd.AssetURLs = extractAssets(html)
}

func extractGenerator(html string) string {
	if match := generatorFirst.FindStringSubmatch(html); len(match) == 2 {
		return match[1]
	}
	if match := generatorSecond.FindStringSubmatch(html); len(match) == 2 {
		return match[1]
	}
	return ""
}

func extractAssets(html string) []string {
	seen := make(map[string]struct{})
	var assets []string
	add := func(value string) {
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		assets = append(assets, value)
	}
	for _, match := range attrURLPattern.FindAllStringSubmatch(html, -1) {
		if len(match) == 2 && hasAssetToken(match[1]) {
			add(match[1])
		}
	}
	for _, marker := range dataVuePattern.FindAllString(html, -1) {
		add(marker)
	}
	return assets
}

func hasAssetToken(value string) bool {
	for _, token := range assetTokens {
		if strings.Contains(value, token) {
			return true
		}
	}
	return false
}
