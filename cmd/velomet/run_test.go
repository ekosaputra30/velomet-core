package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/netguard"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const sentinelKey = "SENTINEL_PSI_KEY_DO_NOT_LEAK"

const psiOKJSON = `{
  "lighthouseResult": {
    "categories": {
      "performance": {"score": 0.68},
      "accessibility": {"score": 0.91}
    },
    "audits": {
      "render-blocking-resources": {
        "id": "render-blocking-resources",
        "title": "Eliminate render-blocking resources",
        "score": 0.5,
        "scoreDisplayMode": "metricSavings",
        "details": {
          "items": [{
            "url": "/wp-content/themes/storefront/style.css",
            "totalBytes": 86220,
            "wastedBytes": 86220,
            "wastedMs": 1240
          }],
          "overallSavingsMs": 1240
        }
      },
      "total-byte-weight": {"id": "total-byte-weight", "numericValue": 512000},
      "network-requests": {"id": "network-requests", "details": {"items": [{"url": "/"}]}}
    },
    "entities": [{"name": "example.com", "isFirstParty": true, "domains": ["example.com"]}]
  }
}`

const probeHTML = `<html><head><meta name="generator" content="WordPress 6.4">` +
	`</head><body><link href="/wp-content/themes/storefront/style.css"></body></html>`

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respond(status int, body string, header http.Header) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{
		StatusCode: status,
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    &http.Request{},
	}
}

// fakeClient answers PSI requests with psiBody and page probes with probeHTML.
func fakeClient(psiStatus int, psiBody string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Host, "googleapis") {
			return respond(psiStatus, psiBody, http.Header{"Content-Type": {"application/json"}}), nil
		}
		header := http.Header{"Server": {"nginx"}, "Cf-Ray": {"abc123"}}
		return respond(http.StatusOK, probeHTML, header), nil
	})}
}

func ssrfClient() *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Host, "googleapis") {
			return respond(http.StatusOK, psiOKJSON, nil), nil
		}
		return nil, netguard.ErrSSRF
	})}
}

func runCLI(t *testing.T, args []string, client *http.Client) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr, Deps{HTTPClient: client})
	return code, stdout.String(), stderr.String()
}

func TestExitZeroOnSuccess(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	var report map[string]any
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
	summary, _ := report["pageSummary"].(map[string]any)
	if summary["httpStatus"] != float64(200) {
		t.Errorf("pageSummary.httpStatus = %v, want 200", summary["httpStatus"])
	}
	if summary["server"] != "nginx" {
		t.Errorf("pageSummary.server = %v, want nginx", summary["server"])
	}
}

func TestExitTwoOnInvalidURL(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"not-a-url"}, fakeClient(200, psiOKJSON))
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on error", stdout)
	}
	if stderr == "" {
		t.Error("stderr is empty, want a structured error line")
	}
}

func TestExitTwoOnSSRF(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, ssrfClient())
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on SSRF", stdout)
	}
	if !strings.Contains(stderr, contract.CodeSSRFBlocked) {
		t.Errorf("stderr = %q, want code %s", stderr, contract.CodeSSRFBlocked)
	}
}

func TestStdoutPurityJSON(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	if strings.Contains(stdout, "velomet:") {
		t.Errorf("stdout contains log noise:\n%s", stdout)
	}
	var report contract.EngineReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not a single JSON report: %v\n%s", err, stdout)
	}
	if report.SchemaVersion != contract.SchemaVersion {
		t.Errorf("schemaVersion = %q, want %q", report.SchemaVersion, contract.SchemaVersion)
	}
	assertConformsToSchema(t, stdout)
}

// assertConformsToSchema proves the emitted JSON satisfies the frozen
// engine-report.v1 schema, not merely that it parses.
func assertConformsToSchema(t *testing.T, payload string) {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(string(contract.SchemaJSON())))
	if err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("schema.json", doc); err != nil {
		t.Fatalf("add schema resource: %v", err)
	}
	schema, err := compiler.Compile("schema.json")
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(payload))
	if err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if err := schema.Validate(instance); err != nil {
		t.Fatalf("report violates engine-report.v1 schema: %v\n%s", err, payload)
	}
}

func TestFlagDefaults(t *testing.T) {
	cfg, err := parseAnalyze([]string{"https://example.com"}, io.Discard)
	if err != nil {
		t.Fatalf("parseAnalyze() error = %v", err)
	}
	if cfg.Preset != "auto" {
		t.Errorf("preset = %q, want auto", cfg.Preset)
	}
	if cfg.Strategy != "mobile" {
		t.Errorf("strategy = %q, want mobile", cfg.Strategy)
	}
	if cfg.Format != "pretty" {
		t.Errorf("format = %q, want pretty", cfg.Format)
	}
	if cfg.Timeout.String() != "1m0s" {
		t.Errorf("timeout = %v, want 60s", cfg.Timeout)
	}
}

func TestVersionBanner(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := dispatch([]string{"version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dispatch(version) = %d, want 0", code)
	}
	if !strings.HasPrefix(stdout.String(), strings.SplitN(bannerArt, "\n", 2)[0]) {
		t.Errorf("stdout does not start with banner: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "version     0.1.0") {
		t.Errorf("version line missing 0.1.0: %q", stdout.String())
	}
}

func TestSchemaSubcommandValid(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := dispatch([]string{"schema"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dispatch(schema) = %d, want 0", code)
	}
	var schema map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &schema); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
	if schema["title"] != "VelometEngineReport" {
		t.Errorf("schema title = %v, want VelometEngineReport", schema["title"])
	}
}

func TestApiKeyDeprecationWarning(t *testing.T) {
	code, _, stderr := runCLI(t, []string{
		"https://example.com", "--format", "json", "--api-key", "AIza-plaintext-value",
	}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	if !strings.Contains(stderr, "--api-key") {
		t.Errorf("stderr = %q, want a --api-key deprecation warning", stderr)
	}
	if strings.Contains(stderr, "AIza-plaintext-value") {
		t.Error("stderr leaked the API key value")
	}
}

func TestApiKeyFilePermissions(t *testing.T) {
	dir := t.TempDir()
	loose := filepath.Join(dir, "loose.key")
	if err := os.WriteFile(loose, []byte("file-key"), 0o644); err != nil {
		t.Fatalf("write key file: %v", err)
	}
	code, stdout, stderr := runCLI(t, []string{"https://example.com", "--api-key-file", loose}, fakeClient(200, psiOKJSON))
	if code != 2 {
		t.Fatalf("exit = %d, want 2 for world-readable key file", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(strings.ToLower(stderr), "permission") && !strings.Contains(stderr, "0600") {
		t.Errorf("stderr = %q, want a permission error", stderr)
	}

	strict := filepath.Join(dir, "strict.key")
	if err := os.WriteFile(strict, []byte("file-key"), 0o600); err != nil {
		t.Fatalf("write key file: %v", err)
	}
	code, _, stderr = runCLI(t, []string{"https://example.com", "--format", "json", "--api-key-file", strict}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 for 0600 key file; stderr=%q", code, stderr)
	}
}

func TestExitNeverOne(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"success", []string{"https://example.com", "--format", "json"}},
		{"invalid url", []string{"not-a-url"}},
		{"missing url", []string{}},
		{"unknown format", []string{"https://example.com", "--format", "yaml"}},
		{"bad strategy", []string{"https://example.com", "--strategy", "tablet"}},
		{"bad preset", []string{"https://example.com", "--preset", "drupal"}},
		{"bad flag", []string{"https://example.com", "--nope"}},
		{"ssrf", []string{"https://example.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := fakeClient(200, psiOKJSON)
			if tc.name == "ssrf" {
				client = ssrfClient()
			}
			code, _, _ := runCLI(t, tc.args, client)
			if code != 0 && code != 2 {
				t.Fatalf("exit = %d, want only 0 or 2 (D4)", code)
			}
		})
	}
}

func TestReportHasNoSecret(t *testing.T) {
	formats := []string{"pretty", "json", "md"}
	for _, format := range formats {
		t.Run("success/"+format, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, []string{
				"https://example.com", "--format", format, "--api-key", sentinelKey,
			}, fakeClient(200, psiOKJSON))
			if code != 0 {
				t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
			}
			assertNoSecret(t, stdout, stderr)
		})
	}

	t.Run("env key", func(t *testing.T) {
		t.Setenv("PSI_API_KEY", sentinelKey)
		code, stdout, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, fakeClient(200, psiOKJSON))
		if code != 0 {
			t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
		}
		assertNoSecret(t, stdout, stderr)
	})

	t.Run("error path", func(t *testing.T) {
		code, stdout, stderr := runCLI(t, []string{
			"https://example.com", "--format", "json", "--api-key", sentinelKey,
		}, fakeClient(400, `{"error":"invalid key `+sentinelKey+`"}`))
		if code != 2 {
			t.Fatalf("exit = %d, want 2", code)
		}
		assertNoSecret(t, stdout, stderr)
	})
}

func assertNoSecret(t *testing.T, streams ...string) {
	t.Helper()
	for _, stream := range streams {
		if strings.Contains(stream, sentinelKey) {
			t.Fatalf("sentinel API key leaked in output:\n%s", stream)
		}
	}
}

func TestPresetModeManual(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{
		"https://example.com", "--format", "json", "--preset", "wordpress",
	}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	var report contract.EngineReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not valid JSON: %v", err)
	}
	if report.Meta.PresetMode != "manual" {
		t.Errorf("meta.presetMode = %q, want manual", report.Meta.PresetMode)
	}
	found := false
	for _, stack := range report.DetectedStacks {
		if stack.Source == "manual_override" && stack.ID == "wordpress" {
			found = true
		}
	}
	if !found {
		t.Errorf("detectedStacks = %+v, want a manual_override wordpress entry", report.DetectedStacks)
	}
}

func TestPresetModeAuto(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	var report contract.EngineReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not valid JSON: %v", err)
	}
	if report.Meta.PresetMode != "auto" {
		t.Errorf("meta.presetMode = %q, want auto", report.Meta.PresetMode)
	}
}

func TestFieldDataWarningReachesStderr(t *testing.T) {
	code, _, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	const want = "velomet: warning: field data unavailable for this origin. Field metrics omitted."
	if !strings.Contains(stderr, want) {
		t.Fatalf("stderr = %q, want %q", stderr, want)
	}
}

func TestProgressOnStderrSuccess(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, fakeClient(200, psiOKJSON))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	var report contract.EngineReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not the report: %v\n%s", err, stdout)
	}
	wants := []string{
		"velomet: analyzing (strategy=mobile)",
		"velomet: psi attempt 1/3 start",
		"velomet: psi attempt 1/3 status=200",
		"outcome=ok",
		"velomet: analysis complete (recommendations=",
		"warnings=",
	}
	for _, want := range wants {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want progress fragment %q", stderr, want)
		}
	}
	if strings.Contains(stdout, "velomet:") {
		t.Errorf("stdout carries progress noise:\n%s", stdout)
	}
}

func TestProgressOnStderrMalformed(t *testing.T) {
	code, stdout, stderr := runCLI(t, []string{"https://example.com", "--format", "json"}, fakeClient(200, "not-json"))
	if code != 2 {
		t.Fatalf("exit = %d, want 2; stderr=%q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on fatal error", stdout)
	}
	wants := []string{
		"velomet: psi attempt 1/3 start",
		"velomet: psi attempt 1/3 status=200",
		"outcome=invalid_json",
		contract.CodePSIMalformed,
	}
	for _, want := range wants {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want attempt diagnostic %q", stderr, want)
		}
	}
}

func TestNilClockEmitsAttemptEvents(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"https://example.com", "--format", "json"}, &stdout, &stderr,
		Deps{HTTPClient: fakeClient(200, psiOKJSON)})
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr=%q", code, stderr)
	}
	if got := strings.Count(stderr.String(), "psi attempt 1/3 start"); got != 1 {
		t.Errorf("start events = %d, want 1; stderr=%q", got, stderr.String())
	}
	if got := strings.Count(stderr.String(), "psi attempt 1/3 status="); got != 1 {
		t.Errorf("end events = %d, want 1; stderr=%q", got, stderr.String())
	}
}

func TestProgressRedactsSentinels(t *testing.T) {
	const querySentinel = "SENTINEL_QUERY_DO_NOT_LEAK"
	const bodySentinel = "SENTINEL_BODY_DO_NOT_LEAK"
	target := "https://example.com/path?token=" + querySentinel
	code, stdout, stderr := runCLI(t, []string{
		target, "--format", "json", "--api-key", sentinelKey,
	}, fakeClient(200, bodySentinel+" not-json"))
	if code != 2 {
		t.Fatalf("exit = %d, want 2; stderr=%q", code, stderr)
	}
	if !strings.Contains(stderr, "velomet: psi attempt 1/3 status=") {
		t.Fatalf("stderr = %q, want attempt diagnostics present", stderr)
	}
	for _, sentinel := range []string{sentinelKey, querySentinel, bodySentinel, "example.com"} {
		if strings.Contains(stdout, sentinel) {
			t.Errorf("stdout leaked %q: %s", sentinel, stdout)
		}
		if strings.Contains(stderr, sentinel) {
			t.Errorf("stderr leaked %q: %s", sentinel, stderr)
		}
	}
}
