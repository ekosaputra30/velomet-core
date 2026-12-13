package normalizer

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

func f64(v float64) *float64 { return &v }
func s(v string) *string     { return &v }
func b(v bool) *bool         { return &v }

func audit(id string) contract.RawAudit {
	return contract.RawAudit{ID: id, Title: id}
}

func labAudits() map[string]contract.RawAudit {
	return map[string]contract.RawAudit{
		"first-contentful-paint":   {ID: "first-contentful-paint", NumericValue: f64(1800)},
		"largest-contentful-paint": {ID: "largest-contentful-paint", NumericValue: f64(3400)},
		"total-blocking-time":      {ID: "total-blocking-time", NumericValue: f64(310)},
		"cumulative-layout-shift":  {ID: "cumulative-layout-shift", NumericValue: f64(0.04)},
		"speed-index":              {ID: "speed-index", NumericValue: f64(3900)},
		"interactive":              {ID: "interactive", NumericValue: f64(4600)},
		"server-response-time":     {ID: "server-response-time", NumericValue: f64(118)},
	}
}

func TestLabMetricsAllSeven(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: labAudits()},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	lab := out.Metrics.Lab
	checks := []struct {
		name string
		got  *float64
		want float64
	}{
		{"fcpMs", lab.FCPMs, 1800},
		{"lcpMs", lab.LCPMs, 3400},
		{"tbtMs", lab.TBTMs, 310},
		{"cls", lab.CLS, 0.04},
		{"siMs", lab.SIMs, 3900},
		{"ttiMs", lab.TTIMs, 4600},
		{"ttfbMs", lab.TTFBMs, 118},
	}
	for _, check := range checks {
		if check.got == nil {
			t.Errorf("%s is nil, want %v", check.name, check.want)
			continue
		}
		if *check.got != check.want {
			t.Errorf("%s = %v, want %v", check.name, *check.got, check.want)
		}
	}
}

func TestNullMetric(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"first-contentful-paint": {ID: "first-contentful-paint"},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if out.Metrics.Lab.FCPMs != nil {
		t.Errorf("missing numericValue must stay nil, got %v", *out.Metrics.Lab.FCPMs)
	}
	if out.Metrics.Lab.LCPMs != nil {
		t.Errorf("absent audit must stay nil, got %v", *out.Metrics.Lab.LCPMs)
	}
}

func TestCategoryGrade(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Categories: map[string]contract.RawCategory{
			"performance":   {Score: f64(0.68)},
			"accessibility": {Score: f64(0.91)},
			"seo":           {Score: f64(0.96)},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	perf := out.Scores.Performance
	if perf.Score == nil || *perf.Score != 68 || perf.Grade != "C" {
		t.Fatalf("performance = %+v, want 68/C", perf)
	}
	if out.Scores.Accessibility == nil || *out.Scores.Accessibility.Score != 91 {
		t.Fatalf("accessibility = %+v, want 91", out.Scores.Accessibility)
	}
	if out.Scores.BestPractices != nil {
		t.Errorf("bestPractices absent in raw must stay nil, got %+v", out.Scores.BestPractices)
	}
}

func TestNoFieldData(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	field := out.Metrics.Field
	if field.Available {
		t.Error("field.available must be false without loadingExperience")
	}
	if field.OriginFallback {
		t.Error("field.originFallback must be false")
	}
	if field.OverallCategory != "NONE" {
		t.Errorf("overallCategory = %q, want NONE", field.OverallCategory)
	}
	if field.LCP != nil || field.INP != nil {
		t.Error("field metrics must stay nil without data")
	}
}

func TestOriginFallback(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		OriginLoadingExperience: &contract.RawLoadingExperience{
			OverallCategory: "AVERAGE",
			Metrics: map[string]contract.RawMetric{
				"LARGEST_CONTENTFUL_PAINT_MS": {
					Percentile: 3100, Category: "AVERAGE",
					Distributions: []contract.RawDistribution{{Min: 0, Max: f64(2500), Proportion: 0.6}},
				},
			},
		},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	field := out.Metrics.Field
	if !field.Available || !field.OriginFallback {
		t.Fatalf("expected available origin fallback, got %+v", field)
	}
	if field.OverallCategory != "AVERAGE" {
		t.Errorf("overallCategory = %q, want AVERAGE", field.OverallCategory)
	}
	if field.LCP == nil || field.LCP.P75 != 3100 || field.LCP.Category != "AVERAGE" {
		t.Fatalf("LCP field metric = %+v", field.LCP)
	}
	if len(field.LCP.Distributions) != 1 || field.LCP.Distributions[0].Proportion != 0.6 {
		t.Errorf("distributions = %+v", field.LCP.Distributions)
	}
	if field.INP != nil || field.TTFB != nil {
		t.Error("absent CrUX keys must stay nil")
	}
}

func TestFieldDataAllCrUXKeys(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LoadingExperience: &contract.RawLoadingExperience{
			OverallCategory: "FAST",
			Metrics: map[string]contract.RawMetric{
				"LARGEST_CONTENTFUL_PAINT_MS":     {Percentile: 1800, Category: "FAST"},
				"INTERACTION_TO_NEXT_PAINT":       {Percentile: 120, Category: "FAST"},
				"CUMULATIVE_LAYOUT_SHIFT_SCORE":   {Percentile: 0.05, Category: "FAST"},
				"FIRST_CONTENTFUL_PAINT_MS":       {Percentile: 1100, Category: "FAST"},
				"EXPERIMENTAL_TIME_TO_FIRST_BYTE": {Percentile: 300, Category: "FAST"},
			},
		},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	field := out.Metrics.Field
	if !field.Available || field.OriginFallback {
		t.Fatalf("expected page-level field data, got %+v", field)
	}
	if field.LCP == nil || field.INP == nil || field.CLS == nil || field.FCP == nil || field.TTFB == nil {
		t.Fatalf("expected all five field metrics, got %+v", field)
	}
	if field.INP.P75 != 120 || field.TTFB.P75 != 300 {
		t.Errorf("unexpected field values: inp=%v ttfb=%v", field.INP.P75, field.TTFB.P75)
	}
}

func TestFieldCLSIsUnitless(t *testing.T) {
	cases := []struct {
		name       string
		percentile float64
		want       float64
	}{
		{"percentile_50_is_0.50", 50, 0.50},
		{"percentile_4_is_0.04", 4, 0.04},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
				LoadingExperience: &contract.RawLoadingExperience{
					OverallCategory: "FAST",
					Metrics: map[string]contract.RawMetric{
						"CUMULATIVE_LAYOUT_SHIFT_SCORE": {Percentile: tc.percentile, Category: "FAST"},
					},
				},
			}})
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			cls := out.Metrics.Field.CLS
			if cls == nil {
				t.Fatal("field CLS is nil")
			}
			if math.Abs(cls.P75-tc.want) > 1e-9 {
				t.Errorf("Field.CLS.P75 = %v, want %v (raw percentile %v)", cls.P75, tc.want, tc.percentile)
			}
		})
	}
}

// TestFieldCLSFixture proves the repo's own PSI fixture (percentile: 4) lands
// on CLS 0.04 end-to-end through the normalizer.
func TestFieldCLSFixture(t *testing.T) {
	payload, err := os.ReadFile("../test/fixtures/psi_ok_mobile.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var raw contract.RawPSIResponse
	if err := json.Unmarshal(payload, &raw); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	out, err := Normalize(Input{PSI: &raw})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	cls := out.Metrics.Field.CLS
	if cls == nil || math.Abs(cls.P75-0.04) > 1e-9 {
		t.Fatalf("fixture Field.CLS = %+v, want P75 0.04", cls)
	}
}

func TestFieldCLSDistributionsScaled(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LoadingExperience: &contract.RawLoadingExperience{
			OverallCategory: "FAST",
			Metrics: map[string]contract.RawMetric{
				"CUMULATIVE_LAYOUT_SHIFT_SCORE": {
					Percentile: 4, Category: "FAST",
					Distributions: []contract.RawDistribution{
						{Min: 0, Max: f64(10), Proportion: 0.82},
						{Min: 10, Max: nil, Proportion: 0.18},
					},
				},
			},
		},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	cls := out.Metrics.Field.CLS
	if cls == nil || len(cls.Distributions) != 2 {
		t.Fatalf("field CLS distributions = %+v, want two entries", cls)
	}
	first, second := cls.Distributions[0], cls.Distributions[1]
	if math.Abs(first.Min-0) > 1e-9 || first.Max == nil || math.Abs(*first.Max-0.10) > 1e-9 {
		t.Errorf("distribution[0] = %+v, want min 0 max 0.10", first)
	}
	if math.Abs(second.Min-0.10) > 1e-9 {
		t.Errorf("distribution[1].Min = %v, want 0.10", second.Min)
	}
	if second.Max != nil {
		t.Errorf("distribution[1].Max = %v, want nil", *second.Max)
	}
}

// TestLabCLSUnchanged proves the lab CLS audit is already unitless and must not
// be rescaled by the field-metric fix.
func TestLabCLSUnchanged(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"cumulative-layout-shift": {ID: "cumulative-layout-shift", NumericValue: f64(0.0)},
		}},
		LoadingExperience: &contract.RawLoadingExperience{
			OverallCategory: "FAST",
			Metrics: map[string]contract.RawMetric{
				"CUMULATIVE_LAYOUT_SHIFT_SCORE": {Percentile: 50, Category: "FAST"},
			},
		},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if out.Metrics.Lab.CLS == nil || *out.Metrics.Lab.CLS != 0.0 {
		t.Fatalf("Lab.CLS = %v, want 0.00", out.Metrics.Lab.CLS)
	}
}

func TestTopNTen(t *testing.T) {
	items := make([]contract.RawAuditItem, 0, 50000)
	for i := 0; i < 50000; i++ {
		items = append(items, contract.RawAuditItem{
			URL: s("https://example.com/asset.js"), WastedBytes: f64(float64(i)),
		})
	}
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"unused-javascript": {
				ID:      "unused-javascript",
				Details: &contract.RawAuditDetails{Items: items},
			},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if len(out.Audits) != 1 {
		t.Fatalf("expected 1 audit, got %d", len(out.Audits))
	}
	got := out.Audits[0].Items
	if len(got) != contract.TopNItems {
		t.Fatalf("kept %d items, want %d", len(got), contract.TopNItems)
	}
	if got[0].WastedBytes == nil || *got[0].WastedBytes != 49999 {
		t.Errorf("top item wastedBytes = %v, want 49999", got[0].WastedBytes)
	}
}

func TestItemSortTiebreak(t *testing.T) {
	audit := contract.RawAudit{
		ID: "unused-css-rules",
		Details: &contract.RawAuditDetails{Items: []contract.RawAuditItem{
			{URL: s("https://b.example/x.css"), NodeSelector: s("div#b"), WastedBytes: f64(100)},
			{URL: s("https://a.example/x.css"), NodeSelector: s("div#z"), WastedBytes: f64(100)},
			{URL: s("https://a.example/x.css"), NodeSelector: s("div#a"), WastedBytes: f64(100)},
			{URL: s("https://c.example/x.css"), NodeSelector: s("div#c"), WastedBytes: f64(200)},
			{URL: s("https://nil.example/x.css"), WastedBytes: nil},
		}},
	}
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"unused-css-rules": audit,
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	got := out.Audits[0].Items
	wantURLs := []string{
		"https://c.example/x.css",
		"https://a.example/x.css",
		"https://a.example/x.css",
		"https://b.example/x.css",
		"https://nil.example/x.css",
	}
	if len(got) != len(wantURLs) {
		t.Fatalf("got %d items, want %d", len(got), len(wantURLs))
	}
	for i, want := range wantURLs {
		if deref(got[i].URL) != want {
			t.Errorf("item[%d].url = %q, want %q", i, deref(got[i].URL), want)
		}
	}
	if deref(got[1].NodeSelector) != "div#a" || deref(got[2].NodeSelector) != "div#z" {
		t.Errorf("nodeSelector tie-break wrong: %q then %q", deref(got[1].NodeSelector), deref(got[2].NodeSelector))
	}
}

func TestAuditIDOrder(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"zebra": audit("zebra"),
			"alpha": audit("alpha"),
			"mike":  audit("mike"),
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	order := []string{"alpha", "mike", "zebra"}
	for i, want := range order {
		if out.Audits[i].ID != want {
			t.Errorf("audit[%d] = %q, want %q", i, out.Audits[i].ID, want)
		}
	}
	if out.Audits[0].ScoreDisplayMode != contract.DisplayModeInformative {
		t.Errorf("nil display mode must become informative, got %q", out.Audits[0].ScoreDisplayMode)
	}
	if out.Audits[0].Items == nil {
		t.Error("items must be non-nil")
	}
}

func TestPageSummaryFromAudits(t *testing.T) {
	audit := contract.RawAudit{
		ID: "network-requests",
		Details: &contract.RawAuditDetails{Items: []contract.RawAuditItem{
			{URL: s("https://example.com/")},
			{URL: s("https://example.com/a.css")},
			{URL: s("https://example.com/b.js")},
		}},
	}
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"total-byte-weight": {ID: "total-byte-weight", NumericValue: f64(2400000.4)},
			"network-requests":  audit,
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if out.PageSummary.TotalBytes != 2400000 {
		t.Errorf("totalBytes = %d, want 2400000", out.PageSummary.TotalBytes)
	}
	if out.PageSummary.RequestCount != 3 {
		t.Errorf("requestCount = %d, want 3 (no redirect addition)", out.PageSummary.RequestCount)
	}
	summaryWarnings := 0
	for _, warning := range out.Warnings {
		if strings.HasPrefix(warning, "normalizer:") {
			summaryWarnings++
		}
	}
	if summaryWarnings != 0 {
		t.Errorf("unexpected pageSummary warnings: %v", out.Warnings)
	}
	if out.PageSummary.HTTPStatus != 0 || out.PageSummary.Server != nil || out.PageSummary.CDN != nil {
		t.Errorf("httpStatus/server/cdn must stay zero (Phase 06 owns them): %+v", out.PageSummary)
	}
}

func TestPageSummaryMissingAuditsWarns(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if out.PageSummary.TotalBytes != 0 || out.PageSummary.RequestCount != 0 {
		t.Errorf("missing audits must default to 0, got %+v", out.PageSummary)
	}
	summaryWarnings := 0
	for _, warning := range out.Warnings {
		if strings.HasPrefix(warning, "normalizer:") {
			summaryWarnings++
		}
	}
	if summaryWarnings != 2 {
		t.Fatalf("expected exactly 2 warnings (one per missing audit), got %d: %v", summaryWarnings, out.Warnings)
	}
}

func TestFieldDataUnavailableWarning(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LoadingExperience:       &contract.RawLoadingExperience{},
		OriginLoadingExperience: &contract.RawLoadingExperience{},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if out.Metrics.Field.Available {
		t.Fatal("field.available must be false without metrics")
	}
	const want = "field data unavailable for this origin. Field metrics omitted."
	if !contains(out.Warnings, want) {
		t.Fatalf("warnings = %v, want %q", out.Warnings, want)
	}
}

func TestNoFieldWarningWhenAvailable(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LoadingExperience: &contract.RawLoadingExperience{
			OverallCategory: "FAST",
			Metrics: map[string]contract.RawMetric{
				"LARGEST_CONTENTFUL_PAINT_MS": {Percentile: 1800, Category: "FAST"},
			},
		},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if !out.Metrics.Field.Available {
		t.Fatal("field.available must be true with loadingExperience metrics")
	}
	const unwanted = "field data unavailable for this origin. Field metrics omitted."
	if contains(out.Warnings, unwanted) {
		t.Fatalf("warnings = %v, must not contain %q", out.Warnings, unwanted)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// TestTopNItemsSortByEffectiveBytes proves total-byte-weight items survive the
// top-N truncation on size (totalBytes), not on the presence of wastedBytes.
func TestTopNItemsSortByEffectiveBytes(t *testing.T) {
	items := make([]contract.RawAuditItem, 0, 12)
	for i := 0; i < 12; i++ {
		items = append(items, contract.RawAuditItem{
			URL: s("https://example.com/asset-" + string(rune('a'+i))), TotalBytes: f64(float64(1000 * (i + 1))),
		})
	}
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"total-byte-weight": {ID: "total-byte-weight", Details: &contract.RawAuditDetails{Items: items}},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	got := out.Audits[0].Items
	if len(got) != contract.TopNItems {
		t.Fatalf("kept %d items, want %d", len(got), contract.TopNItems)
	}
	for i, item := range got {
		want := int64(1000 * (12 - i))
		if item.TotalBytes == nil || *item.TotalBytes != want {
			t.Fatalf("item[%d].totalBytes = %v, want %d (largest ten by size)", i, item.TotalBytes, want)
		}
	}
}

// TestTopNStableTieBreak pins the URL then selector tie-break for equal
// effective bytes.
func TestTopNStableTieBreak(t *testing.T) {
	items := []contract.RawAuditItem{
		{URL: s("https://b.example/x.css"), NodeSelector: s("div#b"), TotalBytes: f64(100)},
		{URL: s("https://a.example/x.css"), NodeSelector: s("div#z"), TotalBytes: f64(100)},
		{URL: s("https://a.example/x.css"), NodeSelector: s("div#a"), TotalBytes: f64(100)},
	}
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"total-byte-weight": {ID: "total-byte-weight", Details: &contract.RawAuditDetails{Items: items}},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	got := out.Audits[0].Items
	if deref(got[0].URL) != "https://a.example/x.css" || deref(got[0].NodeSelector) != "div#a" {
		t.Fatalf("item[0] = %q/%q, want a.example/div#a", deref(got[0].URL), deref(got[0].NodeSelector))
	}
	if deref(got[1].URL) != "https://a.example/x.css" || deref(got[1].NodeSelector) != "div#z" {
		t.Fatalf("item[1] = %q/%q, want a.example/div#z", deref(got[1].URL), deref(got[1].NodeSelector))
	}
	if deref(got[2].URL) != "https://b.example/x.css" {
		t.Fatalf("item[2].url = %q, want b.example", deref(got[2].URL))
	}
}

func TestMetricSavingsFromOverallSavings(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"render-blocking-resources": {
				ID:      "render-blocking-resources",
				Details: &contract.RawAuditDetails{OverallSavingsMs: 320},
			},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	savings := out.Audits[0].MetricSavings
	if savings == nil || savings.LCP == nil || *savings.LCP != 320 {
		t.Fatalf("expected LCP savings 320, got %+v", savings)
	}
	if savings.FCP == nil || *savings.FCP != 320 {
		t.Fatalf("expected FCP savings 320, got %+v", savings)
	}
}

func TestNilPSI(t *testing.T) {
	if _, err := Normalize(Input{}); err == nil {
		t.Fatal("expected error for nil PSI")
	}
}

func TestAuditItemConversion(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"uses-rel-preload": {
				ID: "uses-rel-preload",
				Details: &contract.RawAuditDetails{Items: []contract.RawAuditItem{
					{
						URL: s("https://example.com/a.js"), Entity: s("example.com"),
						IsThirdParty: b(false), TotalBytes: f64(24500.5),
						WastedBytes: f64(14500.75), WastedMs: f64(320.5),
						NodeSelector: s("link[rel=preload]"),
					},
				}},
			},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	item := out.Audits[0].Items[0]
	if item.TotalBytes == nil || *item.TotalBytes != 24501 {
		t.Errorf("totalBytes = %v, want 24501 (rounded)", item.TotalBytes)
	}
	if item.WastedBytes == nil || *item.WastedBytes != 14501 {
		t.Errorf("wastedBytes = %v, want 14501 (rounded)", item.WastedBytes)
	}
	if item.WastedMs == nil || *item.WastedMs != 320.5 {
		t.Errorf("wastedMs = %v, want 320.5", item.WastedMs)
	}
	if item.IsThirdParty == nil || *item.IsThirdParty {
		t.Errorf("isThirdParty = %v, want false", item.IsThirdParty)
	}
	if deref(item.Entity) != "example.com" || deref(item.NodeSelector) != "link[rel=preload]" {
		t.Errorf("unexpected item: %+v", item)
	}
}

// TestIsThirdPartyPreservedAsNil proves the normalizer copies the tri-state
// pointer instead of fabricating a non-nil false when PSI omitted the field.
func TestIsThirdPartyPreservedAsNil(t *testing.T) {
	out, err := Normalize(Input{PSI: &contract.RawPSIResponse{
		LighthouseResult: contract.RawLighthouseResult{Audits: map[string]contract.RawAudit{
			"total-byte-weight": {
				ID: "total-byte-weight",
				Details: &contract.RawAuditDetails{Items: []contract.RawAuditItem{
					{URL: s("https://www.googletagmanager.com/gtm.js"), TotalBytes: f64(200000)},
				}},
			},
		}},
	}})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if item := out.Audits[0].Items[0]; item.IsThirdParty != nil {
		t.Fatalf("normalised IsThirdParty = %v, want nil (unknown preserved)", *item.IsThirdParty)
	}
}
