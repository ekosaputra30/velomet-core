package formatter

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

func goldenMarkdownText() string {
	return strings.Join([]string{
		"# Velomet Report — https://example.com",
		"",
		"| Field | Value |",
		"|---|---|",
		"| Strategy | mobile |",
		"| Preset | wordpress (manual) |",
		"| Schema | 1.0.0 |",
		"| Final URL | https://example.com/ |",
		"| HTTP Status | 200 |",
		"| Fetched At | 2026-11-29T09:34:00Z |",
		"| Duration | 1.8s |",
		"| PSI | 5.0 |",
		"| Lighthouse | 12.6.0 |",
		"| Locale | en-US |",
		"",
		"## Detected Stacks",
		"",
		"| Stack | Version | Category | Confidence | Source | Evidence |",
		"|---|---|---|---|---|---|",
		"| wordpress | — | cms | 1.00 | manual_override | --preset wordpress |",
		"| php | — | backend | 0.70 | http_header | x-powered-by: PHP |",
		"| cloudflare | — | edge | 0.50 | http_header | server: cloudflare, cf-ray |",
		"",
		"## Score",
		"",
		"| Category | Score | Grade |",
		"|---|---|---|",
		"| performance | 68 | C |",
		"| accessibility | 91 | A |",
		"| best-practices | 87 | B |",
		"| seo | 96 | A |",
		"",
		"## Core Web Vitals",
		"",
		"| Metric | Value | Rating |",
		"|---|---|---|",
		"| FCP | 1.8 s | good |",
		"| LCP | 3.4 s | needs work |",
		"| TBT | 310 ms | needs work |",
		"| CLS | 0.04 | good |",
		"| SI | 3.9 s | needs work |",
		"| TTI | 4.6 s | needs work |",
		"| TTFB | 118 ms | good |",
		"",
		"## Field Data (p75, page)",
		"",
		"| Metric | P75 | Category |",
		"|---|---|---|",
		"| LCP | 3.4 s | AVERAGE |",
		"| INP | 180 ms | FAST |",
		"",
		"## Recommendations",
		"",
		"### 1. Eliminate render-blocking CSS in theme assets",
		"",
		"- Priority: critical · Impact: 92 · Source: custom_preset",
		"- Sample: `/wp-content/themes/storefront/style.css` — 1,240 ms, 84.2 KB",
		"",
		"Render-blocking stylesheets delay First Contentful Paint on the critical path.",
		"",
		"1. Identify the blocking stylesheet in the offending sample path.",
		"2. Enqueue it with `wp_enqueue_style` and a deferred loading strategy.",
		"3. Preload the critical CSS subset in the theme header.",
		"4. Re-run `velomet analyze` and confirm the audit score improves.",
		"",
		"```html",
		"<link rel=\"preload\" href=\"/wp-content/themes/storefront/style.css\" as=\"style\" />",
		"```",
		"",
		"Docs: https://developer.wordpress.org/reference/functions/wp_enqueue_style/",
		"",
		"### 2. Serve modern image formats for hero media",
		"",
		"- Priority: high · Impact: 74 · Source: psi_stack_pack",
		"- Sample: `/wp-content/uploads/2026/11/hero.jpg` — 620 ms, 412.8 KB",
		"",
		"The hero image is served as JPEG instead of WebP or AVIF.",
		"",
		"1. Regenerate the hero attachment in WebP and AVIF.",
		"2. Serve the modern variant with a `<picture>` fallback.",
		"",
		"### 3. Reduce unused JavaScript in bundled plugins",
		"",
		"- Priority: high · Impact: 61 · Source: lh_pack_fallback",
		"- Sample: `/wp-content/plugins/woocommerce`",
		"",
		"Plugin bundles ship code that is never executed on this page.",
		"",
		"1. Audit plugin bundles and remove unused entry points.",
		"",
		"## Warnings",
		"",
		"- W_PROBER_DEGRADED",
		"",
		"## Result",
		"",
		"audit completed, score gate not set (exit 0)",
		"",
	}, "\n")
}

// referenceReport is the frozen reconciliation fixture. It carries fractional
// impact scores (42, 22.9) so the renderers are proven against the rounded
// format, and a detected WordPress version so the stack table shows provenance.
func referenceReport() contract.EngineReport {
	report := contract.NewEmptyReport()
	report.Meta = contract.Meta{
		RequestedURL:       "https://example.com",
		FinalURL:           "https://example.com/",
		Strategy:           "mobile",
		FetchedAt:          "2026-12-05T04:00:00Z",
		AnalysisDurationMs: 2100,
		PSIVersion:         "5.0",
		LighthouseVersion:  "12.6.0",
		Locale:             "en-US",
		PresetMode:         "auto",
	}
	report.Scores = contract.Scores{
		Performance: contract.CategoryScore{Score: intPtr(55), Grade: contract.GradeC},
	}
	report.Metrics = contract.Metrics{
		Lab: contract.LabMetrics{
			FCPMs:  floatPtr(2000),
			LCPMs:  floatPtr(7200),
			TBTMs:  floatPtr(671),
			CLS:    floatPtr(0.50),
			SIMs:   floatPtr(4200),
			TTIMs:  floatPtr(5300),
			TTFBMs: floatPtr(500),
		},
		Field: contract.FieldMetrics{
			Available:       true,
			OverallCategory: "SLOW",
			CLS: &contract.FieldMetric{
				P75:      0.50,
				Category: "SLOW",
				Distributions: []contract.FieldDistribution{
					{Min: 0, Max: floatPtr(0.10), Proportion: 0.40},
					{Min: 0.10, Proportion: 0.60},
				},
			},
			LCP: &contract.FieldMetric{
				P75:      7200,
				Category: "SLOW",
				Distributions: []contract.FieldDistribution{
					{Min: 4000, Proportion: 0.60},
				},
			},
		},
	}
	report.PageSummary = contract.PageSummary{
		TotalBytes:   932382,
		RequestCount: 2,
		HTTPStatus:   200,
	}
	report.DetectedStacks = []contract.DetectedStack{
		{
			ID:         "wordpress",
			Name:       "WordPress",
			Category:   "cms",
			Confidence: contract.ConfidenceExplicitStrong,
			Source:     "html_meta",
			Version:    strPtr("6.7"),
			Evidence: []string{
				"meta generator: WordPress",
				"meta-generator: WordPress 6.7",
				"asset: https://example.com/wp-content/themes/reference/style.css?ver=6.7",
			},
		},
	}
	report.Recommendations = []contract.Recommendation{
		{
			ID:          "generic-largest-contentful-paint",
			StackID:     "generic",
			AuditID:     "largest-contentful-paint",
			Priority:    contract.PriorityHigh,
			ImpactScore: 60,
			Title:       "Improve Largest Contentful Paint",
			Summary:     "Largest Contentful Paint is 7.2 s (score 0.00); reduce it to improve the LCP-driven experience.",
			RecipeSteps: []string{
				"Identify the slow render or blocking task named in the audit.",
				"Reduce blocking work on the critical path for this metric.",
				"Re-run velomet analyze and confirm the metric improves.",
			},
			OffendingItems: []contract.AuditItem{},
			Source:         "lh_pack_fallback",
		},
		{
			ID:          "third-party-wordpress-total-byte-weight",
			StackID:     "wordpress",
			AuditID:     "total-byte-weight",
			Priority:    contract.PriorityMedium,
			ImpactScore: 41.985091694549155,
			Title:       "Reduce third-party overhead for total-byte-weight",
			Summary:     "Third-party domains account for 50% of wasted bytes in this audit; fix them before refactoring the framework.",
			RecipeSteps: []string{
				"Identify the third-party scripts listed in the offending items.",
				"Defer or remove third-party scripts that the initial view does not need.",
				"Verify the audit score improves after the change.",
			},
			OffendingItems: []contract.AuditItem{
				{
					URL:          strPtr("https://www.googletagmanager.com/gtm.js"),
					Entity:       strPtr("Google Tag Manager"),
					IsThirdParty: boolPtr(true),
					TotalBytes:   int64Ptr(204800),
				},
			},
			Source: "lh_pack_fallback",
		},
		{
			ID:          "wp-split-plugin-css",
			StackID:     "wordpress",
			AuditID:     "unused-css-rules",
			Priority:    contract.PriorityLow,
			ImpactScore: 22.87100203930743,
			Title:       "Remove unused plugin CSS from global stylesheets",
			Summary:     "Plugin stylesheets are enqueued site-wide but used on few pages.",
			RecipeSteps: []string{
				"Identify the plugin stylesheet in the offending sample path.",
				"Switch the stylesheet to conditional enqueue per page template.",
				"Verify visual regressions before removing the global enqueue.",
			},
			OffendingItems: []contract.AuditItem{
				{
					URL:          strPtr("https://example.com/wp-content/plugins/reference/style.css"),
					Entity:       strPtr("example.com"),
					IsThirdParty: boolPtr(false),
					TotalBytes:   int64Ptr(80896),
				},
			},
			Source: "custom_preset",
		},
	}
	report.Warnings = []string{
		"third-party filter: 50% of wasted bytes are third-party; suppressed \"wp-reduce-total-bytes\" in favour of \"third-party-wordpress-total-byte-weight\"",
	}
	return report
}

func readGolden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(data)
}

func renderMarkdown(t *testing.T, report contract.EngineReport) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteMarkdown(&buf, report); err != nil {
		t.Fatalf("WriteMarkdown: %v", err)
	}
	return buf.Bytes()
}

// TestMarkdownGoldenReference freezes the reference report as a golden, proving
// the rounded impact scores and the 6-column stack table together.
func TestMarkdownGoldenReference(t *testing.T) {
	out := renderMarkdown(t, referenceReport())
	if want := readGolden(t, "report_reference.golden.md"); string(out) != want {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", out, want)
	}
}

// TestImpactRenderedRoundedGolden proves the two fractional impact scores render
// as the rounded fractions, not full precision.
func TestImpactRenderedRoundedGolden(t *testing.T) {
	out := string(renderMarkdown(t, referenceReport()))
	for _, want := range []string{"Impact: 42 ", "Impact: 22.9 "} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "41.985") {
		t.Error("markdown output leaked full float precision")
	}
}

// TestMarkdownStackGolden pins the version+evidence row for the reference stack.
func TestMarkdownStackGolden(t *testing.T) {
	out := string(renderMarkdown(t, referenceReport()))
	want := "| wordpress | 6.7 | cms | 0.95 | html_meta | meta generator: WordPress, meta-generator: WordPress 6.7, asset: https://example.com/wp-content/themes/reference/style.css?ver=6.7 |"
	if !strings.Contains(out, want) {
		t.Errorf("markdown stack row missing:\nwant %q\nin:\n%s", want, out)
	}
}

func TestGoldenMarkdown(t *testing.T) {
	out := renderMarkdown(t, wordpressReport())
	if string(out) != goldenMarkdownText() {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", out, goldenMarkdownText())
	}
}

func TestRecipeFullSteps(t *testing.T) {
	out := string(renderMarkdown(t, wordpressReport()))
	for _, rec := range wordpressReport().Recommendations {
		for _, step := range rec.RecipeSteps {
			if !strings.Contains(out, step) {
				t.Errorf("recipe step missing from markdown: %q", step)
			}
		}
	}
}

func TestGFTablesWellFormed(t *testing.T) {
	out := string(renderMarkdown(t, wordpressReport()))
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		if i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "|---") {
			continue // not a header row
		}
		want := strings.Count(line, "|")
		if got := strings.Count(lines[i+1], "|"); got != want {
			t.Errorf("separator at line %d has %d pipes, header has %d", i+2, got, want)
		}
		for j := i + 2; j < len(lines) && strings.HasPrefix(lines[j], "|"); j++ {
			if got := strings.Count(lines[j], "|"); got != want {
				t.Errorf("row at line %d has %d pipes, header has %d", j+1, got, want)
			}
		}
	}
}

func TestMarkdownStackTableRendersVersionAndEvidence(t *testing.T) {
	report := contract.NewEmptyReport()
	report.DetectedStacks = []contract.DetectedStack{
		{
			ID:         "wordpress",
			Name:       "WordPress",
			Category:   "cms",
			Confidence: 0.95,
			Source:     "asset_url",
			Version:    strPtr("6.7"),
			Evidence:   []string{"asset: https://example.com/wp-content/themes/storefront/style.css?ver=6.7", "meta-generator: WordPress 6.7"},
		},
	}
	out := string(renderMarkdown(t, report))
	for _, want := range []string{
		"| Stack | Version | Category | Confidence | Source | Evidence |",
		"| wordpress | 6.7 | cms | 0.95 | asset_url |",
		"asset: https://example.com/wp-content/themes/storefront/style.css?ver=6.7",
		"meta-generator: WordPress 6.7",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown output missing %q:\n%s", want, out)
		}
	}
}

func TestMarkdownStackNilVersionRendersDash(t *testing.T) {
	report := contract.NewEmptyReport()
	report.DetectedStacks = []contract.DetectedStack{
		{ID: "php", Category: "backend", Confidence: 0.70, Source: "http_header", Evidence: []string{"x-powered-by: PHP"}},
	}
	out := string(renderMarkdown(t, report))
	if !strings.Contains(out, "| php | — | backend | 0.70 | http_header |") {
		t.Errorf("nil version should render an em dash:\n%s", out)
	}
}

func TestMarkdownFieldDataScopeMarker(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fallback bool
		want     string
	}{
		{"page", false, "## Field Data (p75, page)"},
		{"origin", true, "## Field Data (p75, origin)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := contract.NewEmptyReport()
			report.Metrics.Field.Available = true
			report.Metrics.Field.OriginFallback = tc.fallback
			out := string(renderMarkdown(t, report))
			if !strings.Contains(out, tc.want) {
				t.Errorf("markdown field heading missing %q:\n%s", tc.want, out)
			}
		})
	}
}

func TestMarkdownDeterministic(t *testing.T) {
	first := renderMarkdown(t, wordpressReport())
	for i := 0; i < 50; i++ {
		if got := renderMarkdown(t, wordpressReport()); !bytes.Equal(got, first) {
			t.Fatalf("run %d differs", i)
		}
	}
}

func TestMarkdownEmptyReport(t *testing.T) {
	out := string(renderMarkdown(t, contract.EngineReport{}))
	for _, want := range []string{"# Velomet Report", "## Detected Stacks", "## Recommendations", "## Result"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected section %q in empty report output:\n%s", want, out)
		}
	}
}
