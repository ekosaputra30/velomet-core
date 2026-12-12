package contract

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

type fixedClock struct {
	t time.Time
}

func (f fixedClock) Now() time.Time {
	return f.t
}

func TestRawPSIResponseUnmarshal(t *testing.T) {
	payload := `{
		"lighthouseResult": {
			"categories": {
				"performance": {"score": 0.85}
			},
			"audits": {
				"render-blocking-resources": {
					"id": "render-blocking-resources",
					"title": "Eliminate render-blocking resources",
					"score": 0.5,
					"scoreDisplayMode": "metricSavings",
					"displayValue": "Potential savings of 320 ms",
					"numericValue": 320.5,
					"numericUnit": "millisecond",
					"metricSavings": {
						"LCP": 300.0,
						"FCP": 150.0
					},
					"details": {
						"type": "opportunity",
						"overallSavingsMs": 320.5,
						"overallSavingsBytes": 14500.75,
						"items": [
							{
								"url": "https://example.com/app.css",
								"entity": "Example CDN",
								"isThirdParty": false,
								"totalBytes": 24500.5,
								"wastedBytes": 14500.75,
								"wastedMs": 320.5,
								"nodeSelector": "link.main-css"
							}
						]
					}
				}
			},
			"entities": [
				{
					"name": "Example CDN",
					"isFirstParty": true,
					"domains": ["example.com", "cdn.example.com"]
				}
			],
			"stackPacks": [
				{
					"id": "wordpress",
					"title": "WordPress",
					"iconDataURL": "data:image/svg+xml;base64,PHN2Zz4=",
					"descriptions": {
						"render-blocking-resources": "Use a plugin to defer CSS."
					}
				}
			]
		},
		"loadingExperience": {
			"overall_category": "FAST",
			"metrics": {
				"LARGEST_CONTENTFUL_PAINT_MS": {
					"percentile": 1800,
					"category": "FAST",
					"distributions": [
						{"min": 0, "max": 2500, "proportion": 0.85},
						{"min": 2500, "max": 4000, "proportion": 0.10},
						{"min": 4000, "proportion": 0.05}
					]
				}
			}
		},
		"originLoadingExperience": {
			"overall_category": "AVERAGE",
			"metrics": {}
		}
	}`

	var raw RawPSIResponse
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		t.Fatalf("failed to unmarshal RawPSIResponse: %v", err)
	}

	perfCat, ok := raw.LighthouseResult.Categories["performance"]
	if !ok || perfCat.Score == nil || *perfCat.Score != 0.85 {
		t.Fatalf("unexpected performance category score: %+v", perfCat)
	}

	audit, ok := raw.LighthouseResult.Audits["render-blocking-resources"]
	if !ok {
		t.Fatal("expected render-blocking-resources audit")
	}
	if audit.ID != "render-blocking-resources" || audit.Score == nil || *audit.Score != 0.5 {
		t.Fatalf("unexpected audit metadata: %+v", audit)
	}
	if audit.MetricSavings == nil || audit.MetricSavings.LCP == nil || *audit.MetricSavings.LCP != 300.0 {
		t.Fatalf("unexpected audit metricSavings: %+v", audit.MetricSavings)
	}
	if audit.Details == nil || len(audit.Details.Items) != 1 {
		t.Fatalf("unexpected audit details: %+v", audit.Details)
	}
	item := audit.Details.Items[0]
	if item.TotalBytes == nil || *item.TotalBytes != 24500.5 || item.WastedBytes == nil || *item.WastedBytes != 14500.75 || item.WastedMs == nil || *item.WastedMs != 320.5 {
		t.Fatalf("unexpected audit item floats: %+v", item)
	}

	if len(raw.LighthouseResult.Entities) != 1 || !raw.LighthouseResult.Entities[0].IsFirstParty {
		t.Fatalf("unexpected entities: %+v", raw.LighthouseResult.Entities)
	}
	if len(raw.LighthouseResult.StackPacks) != 1 || raw.LighthouseResult.StackPacks[0].ID != "wordpress" {
		t.Fatalf("unexpected stackPacks: %+v", raw.LighthouseResult.StackPacks)
	}
	if raw.LoadingExperience == nil || raw.LoadingExperience.OverallCategory != "FAST" {
		t.Fatalf("unexpected loadingExperience: %+v", raw.LoadingExperience)
	}
	lcpMetric, ok := raw.LoadingExperience.Metrics["LARGEST_CONTENTFUL_PAINT_MS"]
	if !ok || lcpMetric.Percentile != 1800 || len(lcpMetric.Distributions) != 3 {
		t.Fatalf("unexpected LCP metric: %+v", lcpMetric)
	}
	if lcpMetric.Distributions[0].Max == nil || *lcpMetric.Distributions[0].Max != 2500 || lcpMetric.Distributions[2].Max != nil {
		t.Fatalf("unexpected distribution bounds: %+v", lcpMetric.Distributions)
	}
	if raw.OriginLoadingExperience == nil || raw.OriginLoadingExperience.OverallCategory != "AVERAGE" {
		t.Fatalf("unexpected originLoadingExperience: %+v", raw.OriginLoadingExperience)
	}
}

// TestIsThirdPartyOmittedDecodesNil proves tri-state decoding: when PSI omits
// isThirdParty the pointer stays nil instead of fabricating "first party".
func TestIsThirdPartyOmittedDecodesNil(t *testing.T) {
	payload := `{"lighthouseResult":{"audits":{"total-byte-weight":{"id":"total-byte-weight","details":{"items":[{"url":"https://www.googletagmanager.com/gtm.js","totalBytes":200000}]}}}}}`
	var raw RawPSIResponse
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		t.Fatalf("failed to unmarshal RawPSIResponse: %v", err)
	}
	item := raw.LighthouseResult.Audits["total-byte-weight"].Details.Items[0]
	if item.IsThirdParty != nil {
		t.Fatalf("omitted isThirdParty decoded as %v, want nil", *item.IsThirdParty)
	}
}

func TestRawAuditItemsToleratesObjectShape(t *testing.T) {
	cases := []struct {
		name    string
		details string
		want    int
		wantURL string
	}{
		{
			name:    "checklist object",
			details: `{"type":"checklist","items":{"avoid-redirects":{"label":"Avoid multiple page redirects","value":"0"}}}`,
			want:    0,
		},
		{
			name:    "array preserved",
			details: `{"type":"opportunity","items":[{"url":"https://example.com/app.css"}]}`,
			want:    1,
			wantURL: "https://example.com/app.css",
		},
		{
			name:    "null items",
			details: `{"type":"checklist","items":null}`,
			want:    0,
		},
		{
			name:    "absent items",
			details: `{"type":"checklist"}`,
			want:    0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := `{"lighthouseResult":{"audits":{"document-latency-insight":{"id":"document-latency-insight","details":` + tc.details + `}}}}`
			var raw RawPSIResponse
			if err := json.Unmarshal([]byte(payload), &raw); err != nil {
				t.Fatalf("failed to unmarshal RawPSIResponse: %v", err)
			}
			details := raw.LighthouseResult.Audits["document-latency-insight"].Details
			if details == nil {
				t.Fatal("expected details to be decoded")
			}
			if got := len(details.Items); got != tc.want {
				t.Fatalf("expected %d items, got %d", tc.want, got)
			}
			if tc.wantURL != "" && (details.Items[0].URL == nil || *details.Items[0].URL != tc.wantURL) {
				t.Fatalf("expected item url %q, got %+v", tc.wantURL, details.Items[0])
			}
		})
	}
}

func TestProbeDataAndSignals(t *testing.T) {
	pd := ProbeData{
		HTTPStatus:   200,
		Server:       "nginx",
		CDN:          "cloudflare",
		Headers:      map[string]string{"cf-cache-status": "HIT"},
		CookieNames:  []string{"__cf_bm"},
		HTMLSnippet:  "<!doctype html><html></html>",
		AssetURLs:    []string{"https://example.com/wp-content/themes/main.css"},
		TTFBms:       85,
		Redirects:    1,
		TotalBytes:   4096,
		RequestCount: 2,
		Degraded:     false,
		DegradedWhy:  "",
	}

	if pd.HTTPStatus != 200 || pd.Server != "nginx" || pd.CDN != "cloudflare" || pd.TTFBms != 85 || pd.Redirects != 1 || pd.TotalBytes != 4096 || pd.RequestCount != 2 || pd.Degraded || pd.DegradedWhy != "" {
		t.Fatalf("unexpected ProbeData scalar fields: %+v", pd)
	}
	if pd.Headers["cf-cache-status"] != "HIT" || len(pd.CookieNames) != 1 || pd.HTMLSnippet == "" || len(pd.AssetURLs) != 1 {
		t.Fatalf("unexpected ProbeData collection fields: %+v", pd)
	}

	if _, exists := reflect.TypeOf(ProbeData{}).FieldByName("ErrCode"); exists {
		t.Fatal("ProbeData must NOT contain ErrCode field (B2/D5 invariant)")
	}

	ps := ProbeSignals{
		ServerHeader:   "nginx",
		PoweredBy:      "PHP/8.3",
		EdgeCacheState: "HIT",
		GeneratorMeta:  "WordPress 6.7",
		AssetPaths:     []string{"/wp-content/themes/main.css"},
		CookieNames:    []string{"wordpress_logged_in"},
		DomMarkers:     []string{"wp-block"},
	}

	if ps.ServerHeader != "nginx" || ps.PoweredBy != "PHP/8.3" || ps.EdgeCacheState != "HIT" || ps.GeneratorMeta != "WordPress 6.7" {
		t.Fatalf("unexpected ProbeSignals scalar fields: %+v", ps)
	}
	if len(ps.AssetPaths) != 1 || len(ps.CookieNames) != 1 || len(ps.DomMarkers) != 1 {
		t.Fatalf("unexpected ProbeSignals slice fields: %+v", ps)
	}
}

func TestClockInterface(t *testing.T) {
	expected := time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC)
	var clk Clock = fixedClock{t: expected}
	if got := clk.Now(); !got.Equal(expected) {
		t.Fatalf("expected %v, got %v", expected, got)
	}
}

func TestCLSHundredthsScaleIsOneHundredth(t *testing.T) {
	if CLSHundredthsScale != 0.01 {
		t.Fatalf("CLSHundredthsScale = %v, want 0.01", CLSHundredthsScale)
	}
	if got := 50 * CLSHundredthsScale; got != 0.5 {
		t.Fatalf("50 * CLSHundredthsScale = %v, want 0.5", got)
	}
}

func TestRawLighthouseDecodesProvenance(t *testing.T) {
	payload := `{"lighthouseResult":{
		"fetchTime":"2026-12-05T04:00:00.123Z",
		"lighthouseVersion":"9.9.9",
		"finalUrl":"https://example.com/home",
		"requestedUrl":"https://example.com/",
		"configSettings":{"locale":"de-DE"}}}`
	var raw RawPSIResponse
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		t.Fatalf("failed to unmarshal RawPSIResponse: %v", err)
	}
	lh := raw.LighthouseResult
	if lh.FetchTime != "2026-12-05T04:00:00.123Z" {
		t.Errorf("fetchTime = %q", lh.FetchTime)
	}
	if lh.LighthouseVersion != "9.9.9" {
		t.Errorf("lighthouseVersion = %q", lh.LighthouseVersion)
	}
	if lh.FinalURL != "https://example.com/home" {
		t.Errorf("finalUrl = %q", lh.FinalURL)
	}
	if lh.RequestedURL != "https://example.com/" {
		t.Errorf("requestedUrl = %q", lh.RequestedURL)
	}
	if lh.ConfigSettings == nil || lh.ConfigSettings.Locale != "de-DE" {
		t.Errorf("configSettings.locale = %+v, want de-DE", lh.ConfigSettings)
	}
}

// TestComputeImpactScoreWeightsUnchanged pins the frozen 40/40/20 weights so
// phase 05 cannot silently re-weight the score.
func TestComputeImpactScoreWeightsUnchanged(t *testing.T) {
	if impactPageWeightFloorBytes != 1 {
		t.Fatalf("impactPageWeightFloorBytes = %d, want 1 (division guard)", impactPageWeightFloorBytes)
	}
	if got := ComputeImpactScore(0.5, 0.5, 0.5); got != 50.0 {
		t.Fatalf("ComputeImpactScore(0.5, 0.5, 0.5) = %v, want exactly 50.0 (weights 40/40/20)", got)
	}
	if got := ComputeImpactScore(1, 0, 0); got != 40 {
		t.Fatalf("byte-only score = %v, want 40", got)
	}
	if got := ComputeImpactScore(0, 1, 0); got != 40 {
		t.Fatalf("time-only score = %v, want 40", got)
	}
	if got := ComputeImpactScore(0, 0, 1); got != 20 {
		t.Fatalf("deficit-only score = %v, want 20", got)
	}
}

func TestConstantsAndHelpersCoverage(t *testing.T) {
	if got := PriorityForImpact(80); got != PriorityCritical {
		t.Fatalf("expected critical for 80, got %s", got)
	}
	if got := PriorityForImpact(60); got != PriorityHigh {
		t.Fatalf("expected high for 60, got %s", got)
	}
	if got := PriorityForImpact(35); got != PriorityMedium {
		t.Fatalf("expected medium for 35, got %s", got)
	}
	if got := PriorityForImpact(34); got != PriorityLow {
		t.Fatalf("expected low for 34, got %s", got)
	}

	if got := ComputeImpactScore(0.5, 0.5, 0.5); got != 50 {
		t.Fatalf("expected impact score 50, got %v", got)
	}
	if got := ComputeImpactScore(-20, 1.0, 1.0); got != 0 {
		t.Fatalf("expected negative score to clamp to 0, got %v", got)
	}
	if got := ComputeImpactScore(2.0, 1.0, 1.0); got != 100 {
		t.Fatalf("expected >100 score to clamp to 100, got %v", got)
	}

	frozen := FrozenConfidenceValues()
	if len(frozen) != 6 {
		t.Fatalf("expected 6 frozen confidence values, got %d", len(frozen))
	}
	for _, c := range frozen {
		if !ValidConfidence(c) {
			t.Fatalf("expected confidence %v to be valid", c)
		}
	}
	for _, invalidC := range []float64{0.0, 0.72, 1.5, -0.5} {
		if ValidConfidence(invalidC) {
			t.Fatalf("expected confidence %v to be invalid", invalidC)
		}
	}

	validModes := []string{
		DisplayModeNumeric,
		DisplayModeBinary,
		DisplayModeMetricSavings,
		DisplayModeInformative,
		DisplayModeNotApplicable,
		DisplayModeManual,
		DisplayModeError,
	}
	for _, m := range validModes {
		if !ValidDisplayMode(m) {
			t.Fatalf("expected display mode %q to be valid", m)
		}
	}
	if ValidDisplayMode("bogus") {
		t.Fatal("expected bogus display mode to be invalid")
	}

	if got := ExitCodeForError(""); got != 0 {
		t.Fatalf("expected exit code 0 for empty code, got %d", got)
	}
	if got := ExitCodeForError(CodeProberDegraded); got != 0 {
		t.Fatalf("expected exit code 0 for CodeProberDegraded, got %d", got)
	}
	if got := ExitCodeForError("UNKNOWN_CODE"); got != 2 {
		t.Fatalf("expected exit code 2 for unknown code, got %d", got)
	}
}
