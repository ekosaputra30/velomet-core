package psi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

const sentinelKey = "SENTINEL_PSI_KEY_DO_NOT_LEAK"

type fakeResponse struct {
	status int
	body   string
	delay  time.Duration
}

func fakePSI(t *testing.T, responses ...fakeResponse) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(calls.Add(1)) - 1
		if n >= len(responses) {
			n = len(responses) - 1
		}
		resp := responses[n]
		if resp.delay > 0 {
			select {
			case <-time.After(resp.delay):
			case <-r.Context().Done():
				return
			}
		}
		w.WriteHeader(resp.status)
		_, _ = w.Write([]byte(resp.body))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func okBody() string {
	return `{"lighthouseResult":{"categories":{"performance":{"score":0.9}}}}`
}

func testClient(t *testing.T, srv *httptest.Server, opts Options) *Client {
	t.Helper()
	opts.BaseURL = srv.URL
	opts.HTTP = srv.Client()
	opts.Sleep = &recordingSleeper{}
	opts.Rand = func() float64 { return 0 }
	if opts.Clock == nil {
		opts.Clock = fixedClock{}
	}
	return New(opts)
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Unix(0, 0) }

func TestKeyHeaderOnly(t *testing.T) {
	var gotKey, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Goog-Api-Key")
		gotQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(okBody()))
	}))
	t.Cleanup(srv.Close)

	client := testClient(t, srv, Options{APIKey: sentinelKey, Strategy: "mobile"})
	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotKey != sentinelKey {
		t.Fatalf("expected key in X-Goog-Api-Key header, got %q", gotKey)
	}
	values, err := url.ParseQuery(gotQuery)
	if err != nil {
		t.Fatalf("parse query: %v", err)
	}
	if _, exists := values["key"]; exists {
		t.Fatal("API key must never appear in query string")
	}
	if values.Get("strategy") != "mobile" {
		t.Fatalf("expected strategy=mobile, got %q", values.Get("strategy"))
	}
	if got := len(values["category"]); got != 4 {
		t.Fatalf("expected 4 categories, got %d", got)
	}
	if values.Get("url") != "https://example.com" {
		t.Fatalf("expected url param, got %q", values.Get("url"))
	}
}

func TestKeyPrecedence(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Goog-Api-Key")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(okBody()))
	}))
	t.Cleanup(srv.Close)

	t.Setenv("PSI_API_KEY", "env-key")
	client := testClient(t, srv, Options{APIKey: "flag-key", FileKey: "file-key"})
	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotKey != "file-key" {
		t.Fatalf("expected FileKey to win, got %q", gotKey)
	}
}

func TestRedactionOnPSIError(t *testing.T) {
	srv, _ := fakePSI(t, fakeResponse{
		status: http.StatusTooManyRequests,
		body:   fmt.Sprintf(`{"error":"quota exceeded for %s"}`, sentinelKey),
	})
	client := testClient(t, srv, Options{APIKey: sentinelKey})

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), sentinelKey) {
		t.Fatalf("API key leaked in error: %v", err)
	}
	if CodeOf(err) != contract.CodePSIRateLimit {
		t.Fatalf("expected %s, got %s", contract.CodePSIRateLimit, CodeOf(err))
	}
}

func Test429RetryThenSuccess(t *testing.T) {
	srv, calls := fakePSI(t,
		fakeResponse{status: http.StatusTooManyRequests},
		fakeResponse{status: http.StatusOK, body: okBody()},
	)
	client := testClient(t, srv, Options{APIKey: "k"})

	raw, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw == nil {
		t.Fatal("expected parsed response")
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
}

func Test500RetryThenSuccess(t *testing.T) {
	srv, calls := fakePSI(t,
		fakeResponse{status: http.StatusInternalServerError},
		fakeResponse{status: http.StatusOK, body: okBody()},
	)
	client := testClient(t, srv, Options{APIKey: "k"})

	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
}

func Test400NoRetry(t *testing.T) {
	srv, calls := fakePSI(t, fakeResponse{status: http.StatusBadRequest})
	client := testClient(t, srv, Options{APIKey: "k"})

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	if CodeOf(err) != contract.CodePSIUpstream {
		t.Fatalf("expected %s, got %s", contract.CodePSIUpstream, CodeOf(err))
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 attempt, got %d", got)
	}
}

func TestRetriesExhausted(t *testing.T) {
	srv, calls := fakePSI(t, fakeResponse{status: http.StatusTooManyRequests})
	client := testClient(t, srv, Options{APIKey: "k"})

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	if got := calls.Load(); got != int64(contract.PSIMaxAttempts) {
		t.Fatalf("expected %d attempts, got %d", contract.PSIMaxAttempts, got)
	}
	if CodeOf(err) != contract.CodePSIRateLimit {
		t.Fatalf("expected %s, got %s", contract.CodePSIRateLimit, CodeOf(err))
	}
}

func TestTimeout(t *testing.T) {
	srv, _ := fakePSI(t, fakeResponse{status: http.StatusOK, body: okBody(), delay: time.Second})
	client := testClient(t, srv, Options{APIKey: "k"})

	_, err := client.Fetch(context.Background(), "https://example.com", Options{Timeout: 40 * time.Millisecond})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if CodeOf(err) != contract.CodePSITimeout {
		t.Fatalf("expected %s, got %s", contract.CodePSITimeout, CodeOf(err))
	}
}

func TestMalformedResponse(t *testing.T) {
	srv, _ := fakePSI(t, fakeResponse{status: http.StatusOK, body: "not-json"})
	client := testClient(t, srv, Options{APIKey: "k"})

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if CodeOf(err) != contract.CodePSIMalformed {
		t.Fatalf("expected %s, got %s", contract.CodePSIMalformed, CodeOf(err))
	}
}

func TestRequestUsesInjectedContext(t *testing.T) {
	var hadDeadline atomic.Bool
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		_, ok := req.Context().Deadline()
		hadDeadline.Store(ok)
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(okBody())),
			Header:     make(http.Header),
		}, nil
	})

	client := New(Options{
		APIKey: "k",
		HTTP:   &http.Client{Transport: transport},
		Sleep:  &recordingSleeper{},
		Rand:   func() float64 { return 0 },
	})
	if _, err := client.Fetch(context.Background(), "https://example.com", Options{Timeout: time.Second}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !hadDeadline.Load() {
		t.Fatal("expected request context to carry the configured timeout")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestParsedResponseShape(t *testing.T) {
	srv, _ := fakePSI(t, fakeResponse{status: http.StatusOK, body: okBody()})
	client := testClient(t, srv, Options{APIKey: "k"})

	raw, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var want contract.RawPSIResponse
	if err := json.Unmarshal([]byte(okBody()), &want); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	got := raw.LighthouseResult.Categories["performance"].Score
	if got == nil || *got != 0.9 {
		t.Fatalf("unexpected performance score: %+v", got)
	}
}

func TestAPIKeyFromEnv(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Goog-Api-Key")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(okBody()))
	}))
	t.Cleanup(srv.Close)

	t.Setenv("PSI_API_KEY", "")
	client := testClient(t, srv, Options{Env: func(k string) string {
		if k == "PSI_API_KEY" {
			return "env-key"
		}
		return ""
	}})
	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotKey != "env-key" {
		t.Fatalf("expected env key, got %q", gotKey)
	}
}

func TestKeylessSendsNoHeader(t *testing.T) {
	var present bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, present = r.Header["X-Goog-Api-Key"]
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(okBody()))
	}))
	t.Cleanup(srv.Close)

	t.Setenv("PSI_API_KEY", "")
	client := testClient(t, srv, Options{Env: func(string) string { return "" }})
	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if present {
		t.Fatal("expected no X-Goog-Api-Key header for keyless runs")
	}
}

func TestForbiddenNoRetry(t *testing.T) {
	srv, calls := fakePSI(t, fakeResponse{status: http.StatusForbidden})
	client := testClient(t, srv, Options{APIKey: "k"})

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if CodeOf(err) != contract.CodePSIUpstream {
		t.Fatalf("expected %s, got %s", contract.CodePSIUpstream, CodeOf(err))
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 attempt, got %d", got)
	}
}

func TestTransportFailureIsUpstream(t *testing.T) {
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})
	client := New(Options{APIKey: "k", HTTP: &http.Client{Transport: transport}, Rand: func() float64 { return 0 }})
	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if CodeOf(err) != contract.CodePSIUpstream {
		t.Fatalf("expected %s, got %s", contract.CodePSIUpstream, CodeOf(err))
	}
}

func TestContextCancelDuringRetryWait(t *testing.T) {
	srv, _ := fakePSI(t, fakeResponse{status: http.StatusTooManyRequests})
	ctx, cancel := context.WithCancel(context.Background())
	sleeper := &cancelingSleeper{cancel: cancel}
	client := New(Options{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client(), Sleep: sleeper, Rand: func() float64 { return 0 }})

	_, err := client.Fetch(ctx, "https://example.com", Options{})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if CodeOf(err) != contract.CodePSITimeout {
		t.Fatalf("expected %s, got %s", contract.CodePSITimeout, CodeOf(err))
	}
}

func TestCodeOfPlainError(t *testing.T) {
	if got := CodeOf(errors.New("plain")); got != "" {
		t.Fatalf("expected empty code, got %q", got)
	}
}

func TestFetchDefaultsStrategyAndBaseURL(t *testing.T) {
	opts := withDefaults(Options{})
	if opts.Strategy != "mobile" || opts.Timeout != 60*time.Second || opts.BaseURL != defaultBaseURL {
		t.Fatalf("unexpected defaults: %+v", opts)
	}
	if opts.Sleep == nil || opts.Rand == nil {
		t.Fatal("expected default sleeper and rand seams")
	}
}
