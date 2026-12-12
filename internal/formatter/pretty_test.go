package formatter

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

const goldenPretty = `VELOMET REPORT
============================================================================
url        https://example.com
final      https://example.com/   http 200   2 redirects
strategy   mobile   preset wordpress (manual)
fetched    2026-11-29T09:34:00Z   duration 1.8s
psi 5.0   lighthouse 12.6.0   schema 1.0.0

DETECTED STACKS
  stack       version  category  confidence  source           evidence
  wordpress   -        cms       1.00        manual_override  --preset
                                                              wordpress
  php         -        backend   0.70        http_header      x-powered-by:
                                                              PHP
  cloudflare  -        edge      0.50        http_header      server:
                                                              cloudflare,
                                                              cf-ray

SCORE
  performance     68     C
  accessibility   91     A
  best-practices  87     B
  seo             96     A

CORE WEB VITALS  (lab, mobile)
  metric  value   rating
  FCP     1.8 s   good
  LCP     3.4 s   needs work
  TBT     310 ms  needs work
  CLS     0.04    good
  SI      3.9 s   needs work
  TTI     4.6 s   needs work
  TTFB    118 ms  good

FIELD DATA  (p75, page)
  metric  value   category
  LCP     3.4 s   AVERAGE
  INP     180 ms  FAST

RECOMMENDATIONS  (ranked by impactScore)
  1  critical   impact 92   custom_preset
     Eliminate render-blocking CSS in theme assets
     sample   /wp-content/themes/storefront/style.css   1,240 ms   84.2 KB
     fix      4 steps   (full recipe: --format md)

  2  high       impact 74   psi_stack_pack
     Serve modern image formats for hero media
     sample   /wp-content/uploads/2026/11/hero.jpg   620 ms   412.8 KB
     fix      2 steps   (full recipe: --format md)

  3  high       impact 61   lh_pack_fallback
     Reduce unused JavaScript in bundled plugins
     sample   /wp-content/plugins/woocommerce
     fix      1 step   (full recipe: --format md)

WARNINGS
  - W_PROBER_DEGRADED

RESULT  audit completed, score gate not set (exit 0)
============================================================================
`

func renderPretty(t *testing.T, report contract.EngineReport) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WritePretty(&buf, report); err != nil {
		t.Fatalf("WritePretty: %v", err)
	}
	return buf.Bytes()
}

func TestGoldenPretty(t *testing.T) {
	out := renderPretty(t, wordpressReport())
	if string(out) != goldenPretty {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", out, goldenPretty)
	}
}

// TestPrettyGoldenReference freezes the reference report in pretty output,
// proving the rounded fractions render at one decimal place.
func TestPrettyGoldenReference(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "report_reference.golden.txt"))
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	out := renderPretty(t, referenceReport())
	if string(out) != string(data) {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", out, data)
	}
}

// TestPrettyImpactRenderedRoundedGolden proves the two fractional impact scores
// render as the rounded fractions, matching the markdown path.
func TestPrettyImpactRenderedRoundedGolden(t *testing.T) {
	out := string(renderPretty(t, referenceReport()))
	for _, want := range []string{"impact 42   ", "impact 22.9 "} {
		if !strings.Contains(out, want) {
			t.Errorf("pretty output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "41.985") {
		t.Error("pretty output leaked full float precision")
	}
}

var sgrPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestNoColorByteIdentity(t *testing.T) {
	baseline := renderPretty(t, wordpressReport())
	if loc := sgrPattern.FindIndex(baseline); loc != nil {
		t.Fatalf("MVP must not emit SGR escapes, found at byte %d", loc[0])
	}

	envs := []struct{ key, value string }{
		{"NO_COLOR", "1"},
		{"TERM", "dumb"},
		{"CLICOLOR", "0"},
		{"CLICOLOR_FORCE", "0"},
	}
	for _, env := range envs {
		t.Run(env.key+"="+env.value, func(t *testing.T) {
			t.Setenv(env.key, env.value)
			got := renderPretty(t, wordpressReport())
			if !bytes.Equal(got, baseline) {
				t.Fatalf("output differs under %s=%s", env.key, env.value)
			}
			stripped := sgrPattern.ReplaceAll(baseline, nil)
			if !bytes.Equal(stripped, baseline) {
				t.Fatal("stripping SGR changed the output; byte identity is not trivial")
			}
		})
	}
}

func TestASCIIOnly(t *testing.T) {
	out := renderPretty(t, wordpressReport())
	for i, b := range out {
		if b >= 0x80 {
			t.Fatalf("non-ASCII byte 0x%02x at offset %d", b, i)
		}
	}
}

func TestWidth76(t *testing.T) {
	out := renderPretty(t, wordpressReport())
	for i, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if len(line) > 76 {
			t.Fatalf("line %d is %d chars (>76): %q", i+1, len(line), line)
		}
	}
}

func TestBoxDrawingAbsent(t *testing.T) {
	out := renderPretty(t, wordpressReport())
	for _, r := range string(out) {
		if strings.ContainsRune("─│┌┐└┘├┤┬┴┼", r) {
			t.Fatalf("box-drawing rune %q found in pretty output", r)
		}
	}
}

func TestNullMetricsPrinted(t *testing.T) {
	report := contract.NewEmptyReport()
	out := string(renderPretty(t, report))
	for _, metric := range []string{"FCP", "LCP", "TBT", "CLS", "SI", "TTI", "TTFB"} {
		if !strings.Contains(out, metric) {
			t.Errorf("expected metric row %s even when nil", metric)
		}
	}
	if !strings.Contains(out, "n/a") {
		t.Fatalf("expected n/a for nil metrics, got:\n%s", out)
	}
}

func TestPresetDerivedFromManualOverride(t *testing.T) {
	out := string(renderPretty(t, wordpressReport()))
	if !strings.Contains(out, "preset wordpress (manual)") {
		t.Fatalf("expected derived preset label, got:\n%s", out)
	}
}

func TestPresetAutoWhenAbsent(t *testing.T) {
	report := contract.NewEmptyReport()
	report.DetectedStacks = []contract.DetectedStack{
		{ID: "nextjs", Name: "Next.js", Category: "frontend", Confidence: 0.95, Source: "asset_url"},
	}
	out := string(renderPretty(t, report))
	if !strings.Contains(out, "preset auto") {
		t.Fatalf("expected preset auto, got:\n%s", out)
	}
}

func TestResultLineStatesExitOutcome(t *testing.T) {
	out := string(renderPretty(t, wordpressReport()))
	var result string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "RESULT") {
			result = line
			break
		}
	}
	if result == "" {
		t.Fatalf("RESULT line missing:\n%s", out)
	}
	for _, want := range []string{"audit completed", "score gate not set", "exit 0"} {
		if !strings.Contains(result, want) {
			t.Errorf("RESULT line %q missing %q", result, want)
		}
	}
}

func TestPrettyStackTableRendersVersion(t *testing.T) {
	report := contract.NewEmptyReport()
	report.DetectedStacks = []contract.DetectedStack{
		{
			ID: "wordpress", Category: "cms", Confidence: 0.95, Source: "asset_url",
			Version: strPtr("6.7"), Evidence: []string{"asset: style.css?ver=6.7"},
		},
	}
	out := string(renderPretty(t, report))
	if !strings.Contains(out, "version") {
		t.Errorf("pretty stack table missing version header:\n%s", out)
	}
	if !strings.Contains(out, "6.7") {
		t.Errorf("pretty stack table missing version value:\n%s", out)
	}
}

func TestPrettyDeterministic(t *testing.T) {
	first := renderPretty(t, wordpressReport())
	for i := 0; i < 50; i++ {
		if got := renderPretty(t, wordpressReport()); !bytes.Equal(got, first) {
			t.Fatalf("run %d differs", i)
		}
	}
}

func TestPrettyNilPointersDoNotPanic(t *testing.T) {
	report := contract.EngineReport{}
	out := renderPretty(t, report)
	if len(out) == 0 {
		t.Fatal("expected non-empty pretty output")
	}
}

// longURL is the real-world offending sample: a long path with no spaces, so
// the only space inside the first prettyWidth bytes is the continuation indent.
const longURL = "https://onelifeadventures.com/wp-content/themes/Divi/core/admin/fonts/modules/all/modules.woff"

func longURLReport() contract.EngineReport {
	report := contract.NewEmptyReport()
	report.Meta.RequestedURL = "https://example.com"
	report.Recommendations = []contract.Recommendation{
		{
			Priority:    "high",
			ImpactScore: 74,
			Title:       "Preload web fonts",
			Source:      "custom_preset",
			OffendingItems: []contract.AuditItem{
				{URL: strPtr(longURL)},
			},
		},
	}
	return report
}

var errOutputLimit = errors.New("limited buffer: output limit exceeded")

// limitedBuffer caps total bytes so a runaway render fails instead of growing
// memory without bound. It is not safe for concurrent use; each render owns one.
type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errOutputLimit
	}
	return b.Buffer.Write(p)
}

// TestPrettyLongUnbrokenURLTerminates guards the infinite-loop regression: the
// wrap loop must consume input on every iteration, even when the only space in
// the window is the two-space continuation indent.
func TestPrettyLongUnbrokenURLTerminates(t *testing.T) {
	const (
		timeout  = 2 * time.Second
		maxLines = 200
		maxBytes = 64 << 10
	)
	type renderResult struct {
		out []byte
		err error
	}
	done := make(chan renderResult, 1)
	go func() {
		buf := &limitedBuffer{limit: maxBytes}
		err := WritePretty(buf, longURLReport())
		done <- renderResult{out: buf.Bytes(), err: err}
	}()

	var res renderResult
	select {
	case res = <-done:
	case <-time.After(timeout):
		t.Fatalf("WritePretty did not terminate within %s on a long space-free URL", timeout)
	}
	if res.err != nil {
		t.Fatalf("WritePretty: %v", res.err)
	}

	lines := strings.Split(strings.TrimSuffix(string(res.out), "\n"), "\n")
	if len(lines) > maxLines {
		t.Fatalf("rendered %d lines, want at most %d", len(lines), maxLines)
	}
	for i, line := range lines {
		if len(line) > prettyWidth {
			t.Fatalf("line %d is %d chars (>%d): %q", i+1, len(line), prettyWidth, line)
		}
	}

	// Whitespace is the only thing wrapping may drop, so the URL must survive
	// intact once whitespace is removed from the rendered output.
	strippedOut := strings.Join(strings.Fields(string(res.out)), "")
	if !strings.Contains(strippedOut, longURL) {
		t.Fatalf("wrapped output lost URL content; want substring %q in %q", longURL, strippedOut)
	}
}

func TestPrettyProseWrapsWithinWidth(t *testing.T) {
	report := contract.NewEmptyReport()
	report.Recommendations = []contract.Recommendation{
		{
			Priority:    "high",
			ImpactScore: 61,
			Title:       strings.TrimSpace(strings.Repeat("render blocking stylesheet ", 8)),
			Source:      "custom_preset",
		},
	}
	out := string(renderPretty(t, report))
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	for i, line := range lines {
		if len(line) > prettyWidth {
			t.Fatalf("line %d is %d chars (>%d): %q", i+1, len(line), prettyWidth, line)
		}
	}
	if !strings.Contains(strings.Join(strings.Fields(out), " "), "render blocking stylesheet") {
		t.Fatalf("wrapped prose lost content:\n%s", out)
	}
}

// TestWrapTextTerminatesAndPreservesContent documents that wrapText's hard-cut
// loop shrinks the word by width on every pass for all widths used in practice
// (writeTable clamps width to at least 8).
func TestWrapTextTerminatesAndPreservesContent(t *testing.T) {
	const width = 8
	longWord := strings.Repeat("x", 53)
	done := make(chan []string, 1)
	go func() { done <- wrapText("alpha "+longWord+" omega", width) }()

	var chunks []string
	select {
	case chunks = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("wrapText did not terminate")
	}
	for i, chunk := range chunks {
		if len(chunk) > width {
			t.Fatalf("chunk %d is %d chars (>%d): %q", i, len(chunk), width, chunk)
		}
	}
	if got := strings.Join(chunks, ""); got != "alpha"+longWord+"omega" {
		t.Fatalf("wrapText lost content: got %q", got)
	}
}
