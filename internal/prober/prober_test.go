package prober

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/netguard"
)

func TestBodyCapAndEncoding(t *testing.T) {
	large := bytes.Repeat([]byte("A"), 300*1024)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(bytes.Repeat([]byte("B"), 2*1024*1024))
	_ = zw.Close()

	cases := []struct {
		name       string
		encoding   string
		body       []byte
		lyingLen   int64
		maxAllowed int64
	}{
		{"plain_bomb", "", large, 0, contract.ProberMaxHTMLBytes},
		{"gzip_bomb", "gzip", gz.Bytes(), 0, 1024},
		{"brotli_bomb", "br", large, 0, 1024},
		{"lying_content_length", "", large, 10 * 1024 * 1024, contract.ProberMaxHTMLBytes},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.encoding != "" {
					w.Header().Set("Content-Encoding", tc.encoding)
				}
				if tc.lyingLen > 0 {
					w.Header().Set("Content-Length", "10485760")
				}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(tc.body)
			}))
			defer srv.Close()

			pd, err := Probe(context.Background(), srv.URL, Options{HTTP: srv.Client()})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if int64(pd.TotalBytes) > tc.maxAllowed {
				t.Fatalf("read %d bytes, exceeds cap %d", pd.TotalBytes, tc.maxAllowed)
			}
		})
	}
}

func TestCookieValueNeverPersisted(t *testing.T) {
	const sentinel = "SENTINEL_COOKIE_VALUE_DO_NOT_LEAK"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "laravel_session", Value: sentinel, Path: "/", HttpOnly: true})
		http.SetCookie(w, &http.Cookie{Name: "XSRF-TOKEN", Value: sentinel, Path: "/"})
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()

	pd, err := Probe(context.Background(), srv.URL, Options{HTTP: srv.Client()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pd.CookieNames) != 2 {
		t.Fatalf("expected 2 cookie names, got %v", pd.CookieNames)
	}
	blob, err := json.Marshal(pd)
	if err != nil {
		t.Fatalf("marshal probe data: %v", err)
	}
	if strings.Contains(string(blob), sentinel) {
		t.Fatalf("cookie value leaked into ProbeData: %s", blob)
	}
}

func TestDegradeOnTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := srv.Client()
	client.Timeout = 40 * time.Millisecond
	pd, err := Probe(context.Background(), srv.URL, Options{HTTP: client})
	if err != nil {
		t.Fatalf("timeout must degrade, not fail: %v", err)
	}
	if pd == nil || !pd.Degraded {
		t.Fatalf("expected degraded ProbeData, got %+v", pd)
	}
	if pd.DegradedWhy == "" {
		t.Fatal("expected a degradation reason")
	}
}

func TestFatalOnSSRF(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var accepts atomic.Int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()

	pd, err := Probe(context.Background(), "http://"+ln.Addr().String()+"/", Options{})
	if !errors.Is(err, netguard.ErrSSRF) {
		t.Fatalf("expected ErrSSRF, got %v", err)
	}
	if pd != nil {
		t.Fatalf("expected nil ProbeData on SSRF, got %+v", pd)
	}
	if got := accepts.Load(); got != 0 {
		t.Fatalf("expected 0 accepted connections, got %d", got)
	}
}

func TestSignalExtraction(t *testing.T) {
	html := `<!doctype html><html><head>
<meta name="generator" content="WordPress 6.7">
<script src="/_next/static/chunks/main.js"></script>
<link rel="stylesheet" href="/wp-content/themes/storefront/style.css">
<link rel="stylesheet" href="/_astro/app.css">
<script src="/build/assets/app.js"></script>
</head><body><div data-v-abc123 class="x">hi</div></body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "cloudflare")
		w.Header().Set("X-Powered-By", "PHP/8.2.18")
		w.Header().Set("CF-Cache-Status", "HIT")
		w.Header().Set("CF-Ray", "8a1b2c3d4e5f-SIN")
		w.Header().Set("X-LiteSpeed-Cache", "hit")
		w.Header().Set("X-Vercel-Id", "sin1::abc")
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	pd, err := Probe(context.Background(), srv.URL, Options{HTTP: srv.Client()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pd.HTTPStatus != http.StatusOK {
		t.Fatalf("expected 200, got %d", pd.HTTPStatus)
	}
	if pd.Server != "cloudflare" {
		t.Fatalf("expected server cloudflare, got %q", pd.Server)
	}
	if pd.CDN != "cloudflare" {
		t.Fatalf("expected CDN cloudflare, got %q", pd.CDN)
	}
	for header, want := range map[string]string{
		"x-powered-by":      "PHP/8.2.18",
		"cf-cache-status":   "HIT",
		"cf-ray":            "8a1b2c3d4e5f-SIN",
		"x-litespeed-cache": "hit",
		"x-vercel-id":       "sin1::abc",
	} {
		if got := pd.Headers[header]; got != want {
			t.Fatalf("header %s: expected %q, got %q", header, want, got)
		}
	}
	if !strings.Contains(pd.Headers["meta-generator"], "WordPress") {
		t.Fatalf("expected meta generator signal, got %q", pd.Headers["meta-generator"])
	}
	for _, token := range []string{"/_next/static/", "/wp-content/", "/_astro/", "/build/assets/", "data-v-"} {
		if !containsToken(pd.AssetURLs, token) {
			t.Fatalf("expected asset signal %q in %v", token, pd.AssetURLs)
		}
	}
	if pd.TotalBytes == 0 || pd.RequestCount == 0 {
		t.Fatalf("expected populated byte/request counters, got %+v", pd)
	}
}

func containsToken(values []string, token string) bool {
	for _, v := range values {
		if strings.Contains(v, token) {
			return true
		}
	}
	return false
}

func TestDefaultOptions(t *testing.T) {
	if got := normalizeOptions(Options{}); got.Timeout != contract.ProberTimeout || got.MaxHTMLBytes != contract.ProberMaxHTMLBytes {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

// stepClock returns t0 on the first call and t0+step on every later call,
// making TTFB deterministic without touching the real clock.
type stepClock struct {
	mu    sync.Mutex
	base  time.Time
	step  time.Duration
	calls int
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.calls == 1 {
		return c.base
	}
	return c.base.Add(c.step)
}

func TestProbeTTFBUsesInjectedClock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()

	clock := &stepClock{base: time.Unix(1_700_000_000, 0), step: 85 * time.Millisecond}
	pd, err := Probe(context.Background(), srv.URL, Options{HTTP: srv.Client(), Clock: clock})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pd.TTFBms != 85 {
		t.Fatalf("expected deterministic TTFBms 85, got %d", pd.TTFBms)
	}
}

func TestRedirectToLoopbackIsFatal(t *testing.T) {
	var target *httptest.Server
	target = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	hop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer hop.Close()

	pd, err := Probe(context.Background(), hop.URL, Options{HTTP: hop.Client()})
	if !errors.Is(err, netguard.ErrSSRF) {
		t.Fatalf("expected ErrSSRF on redirect to loopback, got %v", err)
	}
	if pd != nil {
		t.Fatalf("expected nil ProbeData, got %+v", pd)
	}
}

func TestProberErrorFormatting(t *testing.T) {
	err := &Error{Code: contract.CodeURLInvalid, Msg: "prober: bad url"}
	if err.Error() != "prober: bad url" || err.Code != contract.CodeURLInvalid {
		t.Fatalf("unexpected error formatting: %+v", err)
	}
}

func TestDetectCDNVariants(t *testing.T) {
	cases := []struct {
		headers map[string]string
		want    string
	}{
		{map[string]string{"cf-ray": "x"}, "cloudflare"},
		{map[string]string{"cf-cache-status": "HIT"}, "cloudflare"},
		{map[string]string{"x-vercel-id": "sin1::x"}, "vercel"},
		{map[string]string{"x-litespeed-cache": "hit"}, "litespeed"},
		{map[string]string{"server": "Cloudflare"}, "cloudflare"},
		{map[string]string{"server": "nginx"}, ""},
	}
	for _, tc := range cases {
		if got := detectCDN(tc.headers); got != tc.want {
			t.Fatalf("headers %v: expected %q, got %q", tc.headers, tc.want, got)
		}
	}
}

func TestGuardedClientEnforcesNetguardFirst(t *testing.T) {
	base := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}
	var redirects int
	client := guardedClient(base, &redirects)

	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if err := client.CheckRedirect(req, []*http.Request{{}}); !errors.Is(err, netguard.ErrSSRF) {
		t.Fatalf("expected netguard to win over caller chain, got %v", err)
	}
	if redirects != 1 {
		t.Fatalf("expected redirect counted, got %d", redirects)
	}
	if base.CheckRedirect == nil {
		t.Fatal("guardedClient must not mutate the injected client")
	}
}

func TestGuardedClientRunsBaseChainAfterGuard(t *testing.T) {
	sentinel := errors.New("base chain")
	base := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return sentinel }}
	var redirects int
	client := guardedClient(base, &redirects)

	req, err := http.NewRequest(http.MethodGet, "https://93.184.216.34/", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if err := client.CheckRedirect(req, nil); !errors.Is(err, sentinel) {
		t.Fatalf("expected base chain error, got %v", err)
	}
}
