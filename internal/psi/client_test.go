package psi

import (
	"bytes"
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
	if opts.Sleep == nil || opts.Rand == nil || opts.Clock == nil {
		t.Fatal("expected default sleeper, rand, and clock seams")
	}
}

type eventLog struct {
	events []Event
}

func (l *eventLog) observe(ev Event) { l.events = append(l.events, ev) }

func (l *eventLog) end(t *testing.T) Event {
	t.Helper()
	for i := len(l.events) - 1; i >= 0; i-- {
		if l.events[i].Stage == StageAttemptEnd {
			return l.events[i]
		}
	}
	t.Fatalf("no %s event in %+v", StageAttemptEnd, l.events)
	return Event{}
}

func (l *eventLog) starts() int {
	n := 0
	for _, ev := range l.events {
		if ev.Stage == StageAttemptStart {
			n++
		}
	}
	return n
}

func staticTransport(resp *http.Response) http.RoundTripper {
	return roundTripFunc(func(*http.Request) (*http.Response, error) { return resp, nil })
}

func staticClient(opts Options, resp *http.Response) *Client {
	opts.BaseURL = "https://psi.example.invalid"
	opts.HTTP = &http.Client{Transport: staticTransport(resp)}
	opts.Sleep = &recordingSleeper{}
	opts.Rand = func() float64 { return 0 }
	if opts.Clock == nil {
		opts.Clock = fixedClock{}
	}
	return New(opts)
}

func jsonResponse(status int, contentType, body string) *http.Response {
	header := make(http.Header)
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	return &http.Response{
		StatusCode:    status,
		Header:        header,
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

func TestInvalidJSONDiagnostics(t *testing.T) {
	log := &eventLog{}
	client := staticClient(Options{APIKey: "k", Observe: log.observe}, jsonResponse(http.StatusOK, "application/json; charset=utf-8", "not-json"))

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if CodeOf(err) != contract.CodePSIMalformed {
		t.Fatalf("expected %s, got %s", contract.CodePSIMalformed, CodeOf(err))
	}
	if err.Error() != "psi: malformed JSON response" {
		t.Fatalf("malformed message changed: %q", err.Error())
	}
	if got := len(log.events); got != 2 {
		t.Fatalf("expected start+end events, got %d: %+v", got, log.events)
	}
	start := log.events[0]
	if start.Stage != StageAttemptStart || start.Attempt != 1 || start.MaxAttempts != contract.PSIMaxAttempts {
		t.Fatalf("unexpected start event: %+v", start)
	}
	end := log.end(t)
	if end.Outcome != OutcomeInvalidJSON {
		t.Fatalf("expected %s, got %s", OutcomeInvalidJSON, end.Outcome)
	}
	if end.HTTPStatus != http.StatusOK || end.MediaType != "application/json" {
		t.Fatalf("unexpected status/media type: %+v", end)
	}
	if !end.HasLength || end.DeclaredLength != int64(len("not-json")) {
		t.Fatalf("unexpected declared length: %+v", end)
	}
	if end.BytesRead != int64(len("not-json")) {
		t.Fatalf("expected bytesRead %d, got %d", len("not-json"), end.BytesRead)
	}
	if end.Attempt != 1 || end.MaxAttempts != contract.PSIMaxAttempts {
		t.Fatalf("unexpected attempt numbering: %+v", end)
	}
}

func TestOversizedBodyDiagnostics(t *testing.T) {
	body := bytes.Repeat([]byte("x"), maxBodyBytes+1)
	cases := []struct {
		name        string
		contentLen  int64
		wantHas     bool
		wantDeclare int64
	}{
		{name: "absent declared length", contentLen: -1, wantHas: false, wantDeclare: 0},
		{name: "misleading declared length", contentLen: 100, wantHas: true, wantDeclare: 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			log := &eventLog{}
			resp := &http.Response{
				StatusCode:    http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"application/json"}},
				Body:          io.NopCloser(bytes.NewReader(body)),
				ContentLength: tc.contentLen,
			}
			client := staticClient(Options{APIKey: "k", Observe: log.observe}, resp)

			_, err := client.Fetch(context.Background(), "https://example.com", Options{})
			if CodeOf(err) != contract.CodePSIMalformed {
				t.Fatalf("expected %s, got %s", contract.CodePSIMalformed, CodeOf(err))
			}
			end := log.end(t)
			if end.Outcome != OutcomeOversized {
				t.Fatalf("expected %s, got %s", OutcomeOversized, end.Outcome)
			}
			if end.BytesRead != int64(maxBodyBytes)+1 {
				t.Fatalf("expected bytesRead %d, got %d", int64(maxBodyBytes)+1, end.BytesRead)
			}
			if end.HasLength != tc.wantHas || end.DeclaredLength != tc.wantDeclare {
				t.Fatalf("unexpected declared length: %+v", end)
			}
		})
	}
}

func TestHTMLLikeClassification(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        string
		want        Outcome
	}{
		{name: "html media type", contentType: "text/HTML; charset=utf-8", body: "not-json", want: OutcomeHTMLLike},
		{name: "doctype prefix", contentType: "application/json", body: "<!DOCTYPE html><html></html>", want: OutcomeHTMLLike},
		{name: "bom and whitespace prefix", contentType: "", body: "\ufeff  \n<HTML><body></body></HTML>", want: OutcomeHTMLLike},
		{name: "plain invalid json", contentType: "application/json", body: "not-json", want: OutcomeInvalidJSON},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			log := &eventLog{}
			client := staticClient(Options{APIKey: "k", Observe: log.observe}, jsonResponse(http.StatusOK, tc.contentType, tc.body))

			_, err := client.Fetch(context.Background(), "https://example.com", Options{})
			if CodeOf(err) != contract.CodePSIMalformed {
				t.Fatalf("expected %s, got %s", contract.CodePSIMalformed, CodeOf(err))
			}
			if end := log.end(t); end.Outcome != tc.want {
				t.Fatalf("expected %s, got %s", tc.want, end.Outcome)
			}
		})
	}
}

func TestOversizedWinsOverHTMLPrefix(t *testing.T) {
	body := append([]byte("<!doctype html>"), bytes.Repeat([]byte("x"), maxBodyBytes)...)
	log := &eventLog{}
	resp := &http.Response{
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": []string{"text/html"}},
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
	client := staticClient(Options{APIKey: "k", Observe: log.observe}, resp)

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if CodeOf(err) != contract.CodePSIMalformed {
		t.Fatalf("expected %s, got %s", contract.CodePSIMalformed, CodeOf(err))
	}
	end := log.end(t)
	if end.Outcome != OutcomeOversized {
		t.Fatalf("expected %s to win, got %s", OutcomeOversized, end.Outcome)
	}
	if end.BytesRead != int64(maxBodyBytes)+1 {
		t.Fatalf("expected bytesRead %d, got %d", int64(maxBodyBytes)+1, end.BytesRead)
	}
}

func TestRetryStatusPrecedesOversize(t *testing.T) {
	oversized := strings.Repeat("x", maxBodyBytes+1)
	srv, calls := fakePSI(t,
		fakeResponse{status: http.StatusInternalServerError, body: oversized},
		fakeResponse{status: http.StatusOK, body: okBody()},
	)
	log := &eventLog{}
	client := testClient(t, srv, Options{APIKey: "k", Observe: log.observe})

	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected 2 attempts, got %d", got)
	}
	if log.starts() != 2 {
		t.Fatalf("expected 2 start events, got %d: %+v", log.starts(), log.events)
	}
	firstEnd := log.events[1]
	if firstEnd.Stage != StageAttemptEnd || firstEnd.Outcome != OutcomeRetry {
		t.Fatalf("expected first end to be %s, got %+v", OutcomeRetry, firstEnd)
	}
	if firstEnd.HTTPStatus != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", firstEnd.HTTPStatus)
	}
	for _, ev := range log.events {
		if ev.Outcome == OutcomeOversized {
			t.Fatalf("500 over-cap body must never be oversized: %+v", ev)
		}
	}
	if last := log.end(t); last.Outcome != OutcomeOK {
		t.Fatalf("expected final outcome %s, got %s", OutcomeOK, last.Outcome)
	}
}

func TestNilObserverNoEvents(t *testing.T) {
	srv, _ := fakePSI(t, fakeResponse{status: http.StatusOK, body: okBody()})
	client := testClient(t, srv, Options{APIKey: "k"})

	raw, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw == nil {
		t.Fatal("expected parsed response")
	}
}

func TestDiagnosticsRedactSentinels(t *testing.T) {
	const querySentinel = "SENTINEL_QUERY_DO_NOT_LEAK"
	const bodySentinel = "SENTINEL_BODY_DO_NOT_LEAK"
	log := &eventLog{}
	client := staticClient(Options{APIKey: sentinelKey, Observe: log.observe},
		jsonResponse(http.StatusOK, "application/json", bodySentinel+" not-json"))

	target := "https://example.com/path?token=" + querySentinel
	_, err := client.Fetch(context.Background(), target, Options{})
	if err == nil {
		t.Fatal("expected error")
	}
	for _, sentinel := range []string{sentinelKey, querySentinel, bodySentinel, "example.com"} {
		if strings.Contains(err.Error(), sentinel) {
			t.Fatalf("error leaked %q: %v", sentinel, err)
		}
		for _, ev := range log.events {
			if got := fmt.Sprintf("%+v", ev); strings.Contains(got, sentinel) {
				t.Fatalf("event leaked %q: %s", sentinel, got)
			}
		}
	}
}

type advancingClock struct {
	now  time.Time
	step time.Duration
}

func (c *advancingClock) Now() time.Time {
	t := c.now
	c.now = c.now.Add(c.step)
	return t
}

func TestAdvancingClockElapsed(t *testing.T) {
	clock := &advancingClock{now: time.Unix(100, 0), step: 250 * time.Millisecond}
	log := &eventLog{}
	client := staticClient(Options{APIKey: "k", Observe: log.observe, Clock: clock},
		jsonResponse(http.StatusOK, "application/json", okBody()))

	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	end := log.end(t)
	if end.Elapsed != 250*time.Millisecond {
		t.Fatalf("expected 250ms elapsed, got %s", end.Elapsed)
	}
	if start := log.events[0]; start.Elapsed != 0 {
		t.Fatalf("expected zero elapsed on start event, got %s", start.Elapsed)
	}
}

func TestNilClockDoesNotPanic(t *testing.T) {
	log := &eventLog{}
	opts := Options{APIKey: "k", Observe: log.observe}
	opts.BaseURL = "https://psi.example.invalid"
	opts.HTTP = &http.Client{Transport: staticTransport(jsonResponse(http.StatusOK, "application/json", okBody()))}
	opts.Sleep = &recordingSleeper{}
	opts.Rand = func() float64 { return 0 }
	client := New(opts)

	if _, err := client.Fetch(context.Background(), "https://example.com", Options{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(log.events) != 2 {
		t.Fatalf("expected start+end events, got %d", len(log.events))
	}
	if log.end(t).Outcome != OutcomeOK {
		t.Fatalf("expected %s, got %s", OutcomeOK, log.end(t).Outcome)
	}
}

func TestReadErrorOutcome(t *testing.T) {
	log := &eventLog{}
	resp := &http.Response{
		StatusCode:    http.StatusOK,
		Header:        make(http.Header),
		Body:          io.NopCloser(errReader{}),
		ContentLength: -1,
	}
	client := staticClient(Options{APIKey: "k", Observe: log.observe}, resp)

	_, err := client.Fetch(context.Background(), "https://example.com", Options{})
	if CodeOf(err) != contract.CodePSIUpstream {
		t.Fatalf("expected %s, got %s", contract.CodePSIUpstream, CodeOf(err))
	}
	if end := log.end(t); end.Outcome != OutcomeReadError {
		t.Fatalf("expected %s, got %s", OutcomeReadError, end.Outcome)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }
