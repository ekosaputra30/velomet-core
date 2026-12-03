package formatter

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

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
  stack       category  confidence  source           evidence
  wordpress   cms       1.00        manual_override  --preset wordpress
  php         backend   0.70        http_header      x-powered-by: PHP
  cloudflare  edge      0.50        http_header      server: cloudflare,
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
