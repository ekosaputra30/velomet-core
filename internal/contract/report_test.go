package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func intPtr(v int) *int           { return &v }
func int64Ptr(v int64) *int64     { return &v }
func floatPtr(v float64) *float64 { return &v }
func strPtr(v string) *string     { return &v }
func boolPtr(v bool) *bool        { return &v }

func goldenReport() EngineReport {
	return EngineReport{
		SchemaVersion: SchemaVersion,
		Meta: Meta{
			RequestedURL:       "https://example.com",
			FinalURL:           "https://example.com/",
			Strategy:           "mobile",
			FetchedAt:          "2026-11-29T09:34:00Z",
			AnalysisDurationMs: 1250,
			PSIVersion:         "v5",
			LighthouseVersion:  "12.0.0",
			Locale:             "en-US",
			PresetMode:         "auto",
		},
		Scores: Scores{
			Performance:   CategoryScore{Score: intPtr(85), Grade: "B"},
			Accessibility: &CategoryScore{Score: intPtr(92), Grade: "A"},
			BestPractices: &CategoryScore{Score: intPtr(100), Grade: "A"},
			SEO:           &CategoryScore{Score: intPtr(90), Grade: "A"},
		},
		Metrics: Metrics{
			Lab: LabMetrics{
				FCPMs:  floatPtr(1200.5),
				LCPMs:  floatPtr(2100.0),
				TBTMs:  floatPtr(150.0),
				CLS:    floatPtr(0.05),
				SIMs:   floatPtr(1800.0),
				TTIMs:  floatPtr(2500.0),
				TTFBMs: floatPtr(320.0),
			},
			Field: FieldMetrics{
				Available:       true,
				OriginFallback:  false,
				OverallCategory: "FAST",
				LCP: &FieldMetric{
					P75:      2100,
					Category: "FAST",
					Distributions: []FieldDistribution{
						{Min: 0, Max: floatPtr(2500), Proportion: 0.75},
						{Min: 2500, Max: floatPtr(4000), Proportion: 0.15},
						{Min: 4000, Proportion: 0.10},
					},
				},
				INP: &FieldMetric{
					P75:      120,
					Category: "FAST",
					Distributions: []FieldDistribution{
						{Min: 0, Max: floatPtr(200), Proportion: 0.85},
						{Min: 200, Proportion: 0.15},
					},
				},
				CLS: &FieldMetric{
					P75:      0.05,
					Category: "FAST",
					Distributions: []FieldDistribution{
						{Min: 0, Max: floatPtr(0.1), Proportion: 0.90},
						{Min: 0.1, Proportion: 0.10},
					},
				},
				FCP: &FieldMetric{
					P75:      1100,
					Category: "FAST",
					Distributions: []FieldDistribution{
						{Min: 0, Max: floatPtr(1800), Proportion: 0.80},
						{Min: 1800, Proportion: 0.20},
					},
				},
				TTFB: &FieldMetric{
					P75:      300,
					Category: "FAST",
					Distributions: []FieldDistribution{
						{Min: 0, Max: floatPtr(800), Proportion: 0.88},
						{Min: 800, Proportion: 0.12},
					},
				},
			},
		},
		PageSummary: PageSummary{
			TotalBytes:    512000,
			RequestCount:  42,
			RedirectCount: 1,
			HTTPStatus:    200,
			Server:        strPtr("cloudflare"),
			CDN:           strPtr("Cloudflare"),
		},
		DetectedStacks: []DetectedStack{
			{
				ID:         "nextjs",
				Name:       "Next.js",
				Category:   "frontend",
				Confidence: 0.95,
				Source:     "asset_url",
				Version:    strPtr("14.2.0"),
				Evidence:   []string{"/_next/static/chunks/main.js"},
			},
		},
		Audits: []Audit{
			{
				ID:               "render-blocking-resources",
				Title:            "Eliminate render-blocking resources",
				Score:            floatPtr(0.5),
				ScoreDisplayMode: DisplayModeMetricSavings,
				DisplayValue:     strPtr("Potential savings of 300 ms"),
				NumericValue:     floatPtr(300),
				NumericUnit:      strPtr("millisecond"),
				MetricSavings: &MetricSavings{
					LCP: floatPtr(300),
					FCP: floatPtr(150),
				},
				Items: []AuditItem{
					{
						URL:          strPtr("https://example.com/app.css"),
						Entity:       strPtr("example.com"),
						IsThirdParty: boolPtr(false),
						TotalBytes:   int64Ptr(24576),
						WastedBytes:  int64Ptr(12288),
						WastedMs:     floatPtr(300),
						NodeSelector: strPtr("link[rel=stylesheet]"),
					},
				},
			},
		},
		Recommendations: []Recommendation{
			{
				ID:          "rec-nextjs-render-blocking-resources",
				StackID:     "nextjs",
				AuditID:     "render-blocking-resources",
				Priority:    "high",
				ImpactScore: 72.5,
				Title:       "Defer non-critical CSS in Next.js",
				Summary:     "Render-blocking stylesheets delay First Contentful Paint.",
				RecipeSteps: []string{
					"Move component styles into CSS Modules.",
					"Preload critical stylesheets in app/layout.tsx.",
				},
				CodeSnippet: strPtr("<link rel=\"preload\" href=\"/app.css\" as=\"style\" />"),
				OffendingItems: []AuditItem{
					{
						URL:        strPtr("https://example.com/app.css"),
						TotalBytes: int64Ptr(24576),
						WastedMs:   floatPtr(300),
					},
				},
				Source:  "custom_preset",
				DocsURL: strPtr("https://nextjs.org/docs/app/building-your-application/optimizing"),
			},
		},
		Warnings: []string{CodeProberDegraded},
		Errors: []ReportError{
			{
				Code:    CodePSIUpstream,
				Message: "upstream warning recorded for test",
			},
		},
	}
}

func TestEngineReportConformsToSchema(t *testing.T) {
	report := goldenReport()
	payload, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal goldenReport: %v", err)
	}

	schemaPath := filepath.Join("..", "..", "schemas", "engine-report.v1.schema.json")
	schemaBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read schema %s: %v", schemaPath, err)
	}

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaBytes))
	if err != nil {
		t.Fatalf("unmarshal schema json: %v", err)
	}

	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("schema.json", doc); err != nil {
		t.Fatalf("add schema resource: %v", err)
	}

	sch, err := compiler.Compile("schema.json")
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}

	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("unmarshal report json: %v", err)
	}

	if err := sch.Validate(inst); err != nil {
		t.Fatalf("schema validation failed: %v", err)
	}

	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	var roundTrip EngineReport
	if err := dec.Decode(&roundTrip); err != nil {
		t.Fatalf("round-trip decode with DisallowUnknownFields failed: %v", err)
	}
}

func TestNoNilSlices(t *testing.T) {
	empty := NewEmptyReport()
	payload, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal empty report: %v", err)
	}
	raw := string(payload)

	requiredEmptyArrays := []string{
		`"detectedStacks":[]`,
		`"audits":[]`,
		`"recommendations":[]`,
		`"warnings":[]`,
		`"errors":[]`,
	}
	for _, want := range requiredEmptyArrays {
		if !strings.Contains(raw, want) {
			t.Errorf("expected JSON to contain %s, got: %s", want, raw)
		}
	}
}

func TestDisallowUnknownFields(t *testing.T) {
	payload, err := json.Marshal(goldenReport())
	if err != nil {
		t.Fatalf("marshal goldenReport: %v", err)
	}

	var generic map[string]any
	if err := json.Unmarshal(payload, &generic); err != nil {
		t.Fatalf("unmarshal into map: %v", err)
	}
	generic["bogusField"] = 123

	mutated, err := json.Marshal(generic)
	if err != nil {
		t.Fatalf("marshal mutated map: %v", err)
	}

	dec := json.NewDecoder(bytes.NewReader(mutated))
	dec.DisallowUnknownFields()
	var target EngineReport
	if err := dec.Decode(&target); err == nil {
		t.Fatal("expected error when decoding unknown field bogusField, got nil")
	}
}

func TestGradeThresholds(t *testing.T) {
	cases := []struct {
		name  string
		score *int
		want  string
	}{
		{name: "90 is A", score: intPtr(90), want: "A"},
		{name: "89 is B", score: intPtr(89), want: "B"},
		{name: "75 is B", score: intPtr(75), want: "B"},
		{name: "74 is C", score: intPtr(74), want: "C"},
		{name: "50 is C", score: intPtr(50), want: "C"},
		{name: "49 is D", score: intPtr(49), want: "D"},
		{name: "25 is D", score: intPtr(25), want: "D"},
		{name: "24 is F", score: intPtr(24), want: "F"},
		{name: "nil is N/A", score: nil, want: "N/A"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := GradeForScore(tc.score); got != tc.want {
				t.Errorf("GradeForScore(%v) = %q, want %q", tc.score, got, tc.want)
			}
		})
	}
}

func TestExitCodeMapping(t *testing.T) {
	if got := ExitCodeForError(CodeProberDegraded); got != 0 {
		t.Errorf("ExitCodeForError(%q) = %d, want 0", CodeProberDegraded, got)
	}

	codes := AllErrorCodes()
	if len(codes) == 0 {
		t.Fatal("AllErrorCodes() returned empty slice")
	}

	for _, code := range codes {
		got := ExitCodeForError(code)
		if got == 1 {
			t.Errorf("ExitCodeForError(%q) mapped to forbidden exit code 1", code)
		}
		if strings.HasPrefix(code, "E_") && got != ExitFatal {
			t.Errorf("ExitCodeForError(%q) = %d, want %d (ExitFatal)", code, got, ExitFatal)
		}
	}
}
