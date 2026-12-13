package formatter

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

//go:embed testdata/report_wordpress.golden.json
var goldenJSON []byte

//go:embed testdata/report_reference.golden.json
var goldenReferenceJSON []byte

func intPtr(v int) *int           { return &v }
func int64Ptr(v int64) *int64     { return &v }
func floatPtr(v float64) *float64 { return &v }
func strPtr(v string) *string     { return &v }
func boolPtr(v bool) *bool        { return &v }

// wordpressReport is the canonical formatter fixture. It is built only from
// frozen contract types so this package never depends on sibling packages.
func wordpressReport() contract.EngineReport {
	report := contract.NewEmptyReport()
	report.Meta = contract.Meta{
		RequestedURL:       "https://example.com",
		FinalURL:           "https://example.com/",
		Strategy:           "mobile",
		FetchedAt:          "2026-11-29T09:34:00Z",
		AnalysisDurationMs: 1840,
		PSIVersion:         "5.0",
		LighthouseVersion:  "12.6.0",
		Locale:             "en-US",
		PresetMode:         "manual",
	}
	report.Scores = contract.Scores{
		Performance:   contract.CategoryScore{Score: intPtr(68), Grade: contract.GradeC},
		Accessibility: &contract.CategoryScore{Score: intPtr(91), Grade: contract.GradeA},
		BestPractices: &contract.CategoryScore{Score: intPtr(87), Grade: contract.GradeB},
		SEO:           &contract.CategoryScore{Score: intPtr(96), Grade: contract.GradeA},
	}
	report.Metrics = contract.Metrics{
		Lab: contract.LabMetrics{
			FCPMs:  floatPtr(1800),
			LCPMs:  floatPtr(3400),
			TBTMs:  floatPtr(310),
			CLS:    floatPtr(0.04),
			SIMs:   floatPtr(3900),
			TTIMs:  floatPtr(4600),
			TTFBMs: floatPtr(118),
		},
		Field: contract.FieldMetrics{
			Available:       true,
			OriginFallback:  false,
			OverallCategory: "AVERAGE",
			LCP: &contract.FieldMetric{
				P75:      3400,
				Category: "AVERAGE",
				Distributions: []contract.FieldDistribution{
					{Min: 0, Max: floatPtr(2500), Proportion: 0.55},
					{Min: 2500, Max: floatPtr(4000), Proportion: 0.30},
					{Min: 4000, Proportion: 0.15},
				},
			},
			INP: &contract.FieldMetric{
				P75:      180,
				Category: "FAST",
				Distributions: []contract.FieldDistribution{
					{Min: 0, Max: floatPtr(200), Proportion: 0.90},
					{Min: 200, Proportion: 0.10},
				},
			},
		},
	}
	report.PageSummary = contract.PageSummary{
		TotalBytes:    512000,
		RequestCount:  42,
		RedirectCount: 2,
		HTTPStatus:    200,
		Server:        strPtr("cloudflare"),
		CDN:           strPtr("Cloudflare"),
	}
	report.DetectedStacks = []contract.DetectedStack{
		{
			ID:         "wordpress",
			Name:       "WordPress",
			Category:   "cms",
			Confidence: contract.ConfidencePresetOverride,
			Source:     "manual_override",
			Evidence:   []string{"--preset wordpress"},
		},
		{
			ID:         "php",
			Name:       "PHP",
			Category:   "backend",
			Confidence: contract.ConfidenceGenericAsset,
			Source:     "http_header",
			Evidence:   []string{"x-powered-by: PHP"},
		},
		{
			ID:         "cloudflare",
			Name:       "Cloudflare",
			Category:   "edge",
			Confidence: contract.ConfidenceWeakSignal,
			Source:     "http_header",
			Evidence:   []string{"server: cloudflare", "cf-ray"},
		},
	}
	report.Audits = []contract.Audit{
		{
			ID:               "render-blocking-resources",
			Title:            "Eliminate render-blocking resources",
			Score:            floatPtr(0.5),
			ScoreDisplayMode: contract.DisplayModeMetricSavings,
			DisplayValue:     strPtr("Potential savings of 1,240 ms"),
			NumericValue:     floatPtr(1240),
			NumericUnit:      strPtr("millisecond"),
			MetricSavings: &contract.MetricSavings{
				LCP: floatPtr(1240),
				FCP: floatPtr(620),
			},
			Items: []contract.AuditItem{
				{
					URL:          strPtr("/wp-content/themes/storefront/style.css"),
					Entity:       strPtr("example.com"),
					IsThirdParty: boolPtr(false),
					TotalBytes:   int64Ptr(86220),
					WastedBytes:  int64Ptr(86220),
					WastedMs:     floatPtr(1240),
					NodeSelector: strPtr("link[rel=stylesheet]"),
				},
			},
		},
	}
	report.Recommendations = []contract.Recommendation{
		{
			ID:          "rec-wordpress-render-blocking-resources",
			StackID:     "wordpress",
			AuditID:     "render-blocking-resources",
			Priority:    contract.PriorityCritical,
			ImpactScore: 92,
			Title:       "Eliminate render-blocking CSS in theme assets",
			Summary:     "Render-blocking stylesheets delay First Contentful Paint on the critical path.",
			RecipeSteps: []string{
				"Identify the blocking stylesheet in the offending sample path.",
				"Enqueue it with `wp_enqueue_style` and a deferred loading strategy.",
				"Preload the critical CSS subset in the theme header.",
				"Re-run `velomet analyze` and confirm the audit score improves.",
			},
			CodeSnippet: strPtr("<link rel=\"preload\" href=\"/wp-content/themes/storefront/style.css\" as=\"style\" />"),
			OffendingItems: []contract.AuditItem{
				{
					URL:         strPtr("/wp-content/themes/storefront/style.css"),
					TotalBytes:  int64Ptr(86220),
					WastedBytes: int64Ptr(86220),
					WastedMs:    floatPtr(1240),
				},
			},
			Source:  "custom_preset",
			DocsURL: strPtr("https://developer.wordpress.org/reference/functions/wp_enqueue_style/"),
		},
		{
			ID:          "rec-wordpress-modern-images",
			StackID:     "wordpress",
			AuditID:     "modern-image-formats",
			Priority:    contract.PriorityHigh,
			ImpactScore: 74,
			Title:       "Serve modern image formats for hero media",
			Summary:     "The hero image is served as JPEG instead of WebP or AVIF.",
			RecipeSteps: []string{
				"Regenerate the hero attachment in WebP and AVIF.",
				"Serve the modern variant with a `<picture>` fallback.",
			},
			OffendingItems: []contract.AuditItem{
				{
					URL:         strPtr("/wp-content/uploads/2026/11/hero.jpg"),
					TotalBytes:  int64Ptr(422707),
					WastedBytes: int64Ptr(301934),
					WastedMs:    floatPtr(620),
				},
			},
			Source: "psi_stack_pack",
		},
		{
			ID:          "rec-generic-unused-js",
			StackID:     "generic",
			AuditID:     "unused-javascript",
			Priority:    contract.PriorityHigh,
			ImpactScore: 61,
			Title:       "Reduce unused JavaScript in bundled plugins",
			Summary:     "Plugin bundles ship code that is never executed on this page.",
			RecipeSteps: []string{
				"Audit plugin bundles and remove unused entry points.",
			},
			OffendingItems: []contract.AuditItem{
				{
					URL: strPtr("/wp-content/plugins/woocommerce"),
				},
			},
			Source: "lh_pack_fallback",
		},
	}
	report.Warnings = []string{contract.CodeProberDegraded}
	return report
}

func renderJSON(t *testing.T, report contract.EngineReport) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteJSON(&buf, report); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	return buf.Bytes()
}

func TestJSONSingleLine(t *testing.T) {
	out := renderJSON(t, wordpressReport())
	if got := bytes.Count(out, []byte("\n")); got != 1 {
		t.Fatalf("expected exactly one newline, got %d: %q", got, out)
	}
	if out[len(out)-1] != '\n' {
		t.Fatalf("expected output to end with a newline, got %q", out)
	}
}

func TestJSONValidatesAgainstSchema(t *testing.T) {
	out := renderJSON(t, wordpressReport())
	validateAgainstSchema(t, out)
}

func validateAgainstSchema(t *testing.T, payload []byte) {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(contract.SchemaJSON()))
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
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if err := schema.Validate(instance); err != nil {
		t.Fatalf("schema validation failed: %v\npayload: %s", err, payload)
	}
}

func TestJSONNoHTMLEscape(t *testing.T) {
	out := string(renderJSON(t, wordpressReport()))
	if !strings.Contains(out, "<link") {
		t.Fatalf("expected literal <link in output, got %q", out)
	}
	backslash := string(rune(92))
	for _, escaped := range []string{backslash + "u003c", backslash + "u003e", backslash + "u0026"} {
		if strings.Contains(out, escaped) {
			t.Fatalf("output contains HTML-escaped sequence %q: %q", escaped, out)
		}
	}
}

func TestJSONEmptySlicesAsArrays(t *testing.T) {
	out := string(renderJSON(t, contract.EngineReport{}))
	for _, want := range []string{
		`"detectedStacks":[]`,
		`"audits":[]`,
		`"recommendations":[]`,
		`"warnings":[]`,
		`"errors":[]`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %s in output, got %q", want, out)
		}
	}
}

func TestJSONGolden(t *testing.T) {
	out := renderJSON(t, wordpressReport())
	if !bytes.Equal(out, goldenJSON) {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", out, goldenJSON)
	}
}

func TestJSONGoldenReference(t *testing.T) {
	out := renderJSON(t, referenceReport())
	if !bytes.Equal(out, goldenReferenceJSON) {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", out, goldenReferenceJSON)
	}
	validateAgainstSchema(t, out)
}

func TestJSONDeterministic(t *testing.T) {
	first := renderJSON(t, wordpressReport())
	for i := 0; i < 50; i++ {
		got := renderJSON(t, wordpressReport())
		if !bytes.Equal(got, first) {
			t.Fatalf("run %d differs from first run", i)
		}
	}
}

func TestWriteUnknownFormatWritesNothing(t *testing.T) {
	var buf bytes.Buffer
	err := Write(&buf, Format("xml"), wordpressReport())
	if err == nil {
		t.Fatal("expected error for unknown format")
	}
	if buf.Len() != 0 {
		t.Fatalf("expected zero bytes written on unknown format, got %d", buf.Len())
	}
}

func TestWriteDispatches(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, FormatJSON, wordpressReport()); err != nil {
		t.Fatalf("Write json: %v", err)
	}
	if !bytes.Equal(buf.Bytes(), goldenJSON) {
		t.Fatal("Write(FormatJSON) differs from WriteJSON")
	}
}

func TestJSONNilPointersDoNotPanic(t *testing.T) {
	report := contract.NewEmptyReport()
	report.Scores.Accessibility = nil
	report.Meta.FetchedAt = ""
	out := renderJSON(t, report)
	if len(out) == 0 {
		t.Fatal("expected non-empty JSON output")
	}
	var decoded map[string]any
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
}
