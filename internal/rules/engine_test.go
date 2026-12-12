package rules

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

func f64Ptr(v float64) *float64 { return &v }

func auditWith(id string, score float64, items ...contract.AuditItem) contract.Audit {
	return contract.Audit{
		ID: id, Title: id, Score: f64Ptr(score),
		ScoreDisplayMode: contract.DisplayModeNumeric, Items: items,
	}
}

// metricAudit builds a Lighthouse metric audit: numeric value, no items.
func metricAudit(id, title string, score, numeric float64, unit string) contract.Audit {
	return contract.Audit{
		ID: id, Title: title, Score: f64Ptr(score),
		ScoreDisplayMode: contract.DisplayModeNumeric,
		NumericValue:     f64Ptr(numeric), NumericUnit: strPtr(unit),
	}
}

func byteItem(rawURL string, total, wasted int64, wastedMs float64) contract.AuditItem {
	item := auditItem(rawURL, wasted, nil)
	item.TotalBytes = int64Ptr(total)
	item.WastedMs = f64Ptr(wastedMs)
	return item
}

func stack(id, version string) contract.DetectedStack {
	return contract.DetectedStack{ID: id, Name: id, Category: "test", Confidence: 1, Source: "test", Version: strPtr(version)}
}

func findRec(recs []contract.Recommendation, id string) *contract.Recommendation {
	for i := range recs {
		if recs[i].ID == id {
			return &recs[i]
		}
	}
	return nil
}

func hasWarning(warnings []string, substr string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, substr) {
			return true
		}
	}
	return false
}

func metricSavings(lcp, tbt float64) *contract.MetricSavings {
	return &contract.MetricSavings{LCP: f64Ptr(lcp), TBT: f64Ptr(tbt)}
}

// TestImpactMonotonicInBytes closes defect E: at a fixed page weight a 200 KB
// item must outrank a 79 KB item instead of scoring by an audit-local ratio.
func TestImpactMonotonicInBytes(t *testing.T) {
	const pageBytes = 932382.0
	recs, _ := Evaluate(Input{
		Audits: []contract.Audit{
			metricAudit("total-byte-weight", "Total size", 1.0, pageBytes, "byte"),
			auditWith("unused-javascript", 0.5, byteItem("https://example.com/gtm.js", 200000, 200000, 0)),
			auditWith("unused-css-rules", 0.5, byteItem("https://example.com/style.css", 79000, 79000, 0)),
		},
	})
	js := findRec(recs, "generic-unused-javascript")
	css := findRec(recs, "generic-unused-css-rules")
	if js == nil || css == nil {
		t.Fatalf("reference recommendations missing: %+v", recs)
	}
	if js.ImpactScore <= css.ImpactScore {
		t.Fatalf("200000B impact = %v, 79000B impact = %v; want larger bytes to rank higher",
			js.ImpactScore, css.ImpactScore)
	}
}

// TestMetricAuditProducesRecommendation closes defect F: metric audits carry a
// numeric value and no items, and must still yield a recommendation.
func TestMetricAuditProducesRecommendation(t *testing.T) {
	t.Run("lcp_7.2s", func(t *testing.T) {
		recs, _ := Evaluate(Input{Audits: []contract.Audit{
			metricAudit("largest-contentful-paint", "Largest Contentful Paint", 0.0, 7200, "millisecond"),
		}})
		rec := findRec(recs, "generic-largest-contentful-paint")
		if rec == nil {
			t.Fatalf("recommendations = %+v, want a largest-contentful-paint entry", recs)
		}
		if rec.Title != "Improve Largest Contentful Paint" || rec.Source != sourceFallback {
			t.Fatalf("rec = %+v, want title %q source %q",
				rec, "Improve Largest Contentful Paint", sourceFallback)
		}
	})

	t.Run("tbt_671ms", func(t *testing.T) {
		recs, _ := Evaluate(Input{Audits: []contract.Audit{
			metricAudit("total-blocking-time", "Total Blocking Time", 0.0, 671, "millisecond"),
		}})
		rec := findRec(recs, "generic-total-blocking-time")
		if rec == nil {
			t.Fatalf("recommendations = %+v, want a synthesized total-blocking-time entry (no catalogue key exists)", recs)
		}
		if rec.Title != "Improve Total Blocking Time" || rec.Source != sourceFallback {
			t.Fatalf("rec = %+v, want title %q source %q",
				rec, "Improve Total Blocking Time", sourceFallback)
		}
	})
}

// TestNoSilentAuditDrop asserts the coverage KPI: every actionable audit yields
// exactly one recommendation or exactly one "no rule" warning.
func TestNoSilentAuditDrop(t *testing.T) {
	audits := []contract.Audit{
		auditWith("unused-javascript", 0.5, byteItem("https://example.com/a.js", 1000, 500, 0)),
		auditWith("render-blocking-resources", 0.5, byteItem("https://example.com/a.css", 1000, 500, 0)),
		auditWith("modern-image-formats", 0.5, byteItem("https://example.com/a.jpg", 1000, 500, 0)),
		auditWith("total-byte-weight", 0.5, byteItem("https://example.com/a.png", 1000, 500, 0)),
		auditWith("uses-long-cache-ttl", 0.5, byteItem("https://example.com/a.woff2", 1000, 500, 0)),
		metricAudit("server-response-time", "Server Response Time", 0.5, 500, "millisecond"),
		metricAudit("speed-index", "Speed Index", 0.5, 3000, "millisecond"),
		metricAudit("interactive", "Time to Interactive", 0.5, 3000, "millisecond"),
		metricAudit("largest-contentful-paint", "Largest Contentful Paint", 0.5, 3000, "millisecond"),
		metricAudit("total-blocking-time", "Total Blocking Time", 0.5, 500, "millisecond"),
		metricAudit("first-contentful-paint", "First Contentful Paint", 0.5, 2000, "millisecond"),
	}
	recs, warnings := Evaluate(Input{Audits: audits})
	noRule := 0
	for _, warning := range warnings {
		if strings.Contains(warning, "no rule for audit") {
			noRule++
		}
	}
	if got := len(recs) + noRule; got != len(audits) {
		t.Fatalf("%d actionable audits => %d recs + %d no-rule warnings = %d, want %d; recs=%+v warnings=%v",
			len(audits), len(recs), noRule, got, len(audits), recs, warnings)
	}
}

// impactOf exercises the production scoring through Evaluate. The page weight
// audit is a passing (score 1.0) metric audit so it never becomes a rec itself.
func impactOf(t *testing.T, pageBytes float64, audit contract.Audit) float64 {
	t.Helper()
	audits := []contract.Audit{audit}
	if pageBytes > 0 {
		audits = append(audits, metricAudit("total-byte-weight", "Total size", 1.0, pageBytes, "byte"))
	}
	recs, _ := Evaluate(Input{Audits: audits})
	rec := findRec(recs, "generic-"+audit.ID)
	if rec == nil {
		t.Fatalf("no recommendation for %q: %+v", audit.ID, recs)
	}
	return rec.ImpactScore
}

func TestImpactUsesPageWeight(t *testing.T) {
	audit := auditWith("unused-css-rules", 0.5, byteItem("https://example.com/x.css", 79000, 79000, 0))
	got := impactOf(t, 932382, audit)
	// 40*(79000/932382) + 20*0.5 = 3.389 + 10 = 13.389
	const want = 13.3893
	if math.Abs(got-want) > 0.01 {
		t.Fatalf("impact = %v, want ~%v (byte share ~0.085, not the audit-local 0.55)", got, want)
	}
}

func TestImpactFallsBackToAuditLocal(t *testing.T) {
	audit := auditWith("unused-css-rules", 0.5, byteItem("https://example.com/x.css", 79000, 79000, 0))
	if got := impactOf(t, 0, audit); math.Abs(got-50) > 1e-9 {
		t.Fatalf("audit-local fallback impact = %v, want 50 (full 79000/79000 share + 10)", got)
	}
}

func TestMetricSavingsInfluenceImpact(t *testing.T) {
	audit := metricAudit("unused-javascript", "Reduce unused JavaScript", 0.0, 2400, "millisecond")
	audit.MetricSavings = metricSavings(2400, 0)
	got := impactOf(t, 0, audit)
	// 40*(2400/3000) + 20*1.0 = 32 + 20 = 52
	if math.Abs(got-52) > 1e-9 {
		t.Fatalf("impact = %v, want 52 (timeShare 0.8 from MetricSavings.LCP)", got)
	}
}

func TestMetricSavingsDoesNotDoubleCount(t *testing.T) {
	item := auditItem("https://example.com/a.js", 0, nil)
	item.WastedMs = f64Ptr(1000)
	audit := metricAudit("unused-javascript", "Reduce unused JavaScript", 0.0, 2400, "millisecond")
	audit.Items = []contract.AuditItem{item}
	audit.MetricSavings = metricSavings(2400, 0)
	got := impactOf(t, 0, audit)
	// 40*(2400/3000) + 20*1.0 = 52; summing 1000+2400 would give 65.33.
	if math.Abs(got-52) > 1e-9 {
		t.Fatalf("impact = %v, want 52 (max savings, not wastedMs+savings)", got)
	}
}

func TestMetricValueUsedAsTimeProxy(t *testing.T) {
	audit := metricAudit("largest-contentful-paint", "Largest Contentful Paint", 0.0, 7200, "millisecond")
	got := impactOf(t, 0, audit)
	// timeShare saturates at 1.0; score deficit 1.0 => 60.
	if math.Abs(got-60) > 1e-9 {
		t.Fatalf("impact = %v, want 60 (7200 ms proxy saturates timeShare to 1.0)", got)
	}
}

func TestUnitlessMetricGetsNoTimeProxy(t *testing.T) {
	audit := metricAudit("cumulative-layout-shift", "Cumulative Layout Shift", 0.0, 0.5, "unitless")
	got := impactOf(t, 0, audit)
	// timeShare 0; score deficit 1.0 => 20.
	if math.Abs(got-20) > 1e-9 {
		t.Fatalf("impact = %v, want 20 (unitless metric contributes no time proxy)", got)
	}
}

func TestUnresolvedAuditWarns(t *testing.T) {
	audit := contract.Audit{ID: "mystery-audit", Score: f64Ptr(0.5), ScoreDisplayMode: contract.DisplayModeNumeric}
	recs, warnings := Evaluate(Input{Audits: []contract.Audit{audit}})
	if len(recs) != 0 {
		t.Fatalf("recs = %+v, want none for an unresolvable audit", recs)
	}
	if !hasWarning(warnings, `rules: no rule for audit "mystery-audit"`) {
		t.Fatalf("warnings = %v, want a no-rule warning", warnings)
	}
}

func TestInformativeAuditsExcluded(t *testing.T) {
	audits := []contract.Audit{
		{ID: "network-requests", Title: "Network Requests", Score: f64Ptr(0.5), ScoreDisplayMode: contract.DisplayModeInformative},
		{ID: "some-na", Title: "Not Applicable", Score: f64Ptr(0.5), ScoreDisplayMode: contract.DisplayModeNotApplicable},
		{ID: "some-err", Title: "Errored", Score: f64Ptr(0.5), ScoreDisplayMode: contract.DisplayModeError},
	}
	recs, warnings := Evaluate(Input{Audits: audits})
	if len(recs) != 0 {
		t.Fatalf("recs = %+v, want none for non-actionable display modes", recs)
	}
	for _, warning := range warnings {
		if strings.Contains(warning, "no rule for audit") {
			t.Fatalf("warnings = %v, want no no-rule warning for non-actionable audits", warnings)
		}
	}
}

func TestTierResolution(t *testing.T) {
	t.Run("custom_preset_wins", func(t *testing.T) {
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0")},
			Audits: []contract.Audit{auditWith("render-blocking-resources", 0.5,
				auditItem("https://example.com/wp-content/themes/storefront/style.css", 4200, nil))},
		})
		if len(recs) != 1 {
			t.Fatalf("got %d recommendations, want 1: %+v", len(recs), recs)
		}
		rec := recs[0]
		if rec.Source != sourceCustomPreset {
			t.Errorf("source = %q, want %q", rec.Source, sourceCustomPreset)
		}
		if rec.ID != "wp-defer-render-blocking-css" {
			t.Errorf("id = %q, want the tier-1 preset rule id", rec.ID)
		}
		if rec.StackID != "wordpress" || rec.AuditID != "render-blocking-resources" {
			t.Errorf("stackId/auditId = %q/%q, want wordpress/render-blocking-resources", rec.StackID, rec.AuditID)
		}
	})

	t.Run("psi_stack_pack_fallback", func(t *testing.T) {
		recs, warnings := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("wordpress", "4.9.0")},
			Audits: []contract.Audit{auditWith("unused-javascript", 0.4,
				auditItem("https://example.com/wp-content/plugins/woo/app.js", 6000, nil))},
		})
		if len(recs) != 1 {
			t.Fatalf("got %d recommendations, want 1: %+v", len(recs), recs)
		}
		rec := recs[0]
		if rec.Source != sourceStackPack {
			t.Errorf("source = %q, want %q", rec.Source, sourceStackPack)
		}
		if rec.StackID != "wordpress" {
			t.Errorf("stackId = %q, want wordpress", rec.StackID)
		}
		if len(warnings) == 0 || !strings.Contains(warnings[0], "version") {
			t.Errorf("warnings = %v, want a version matrix warning", warnings)
		}
	})

	t.Run("lh_pack_fallback", func(t *testing.T) {
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("cloudflare", "2024.1.0")},
			Audits: []contract.Audit{auditWith("unused-javascript", 0.3,
				auditItem("https://example.com/app.js", 3000, nil))},
		})
		if len(recs) != 1 {
			t.Fatalf("got %d recommendations, want 1: %+v", len(recs), recs)
		}
		rec := recs[0]
		if rec.Source != sourceFallback {
			t.Errorf("source = %q, want %q", rec.Source, sourceFallback)
		}
		if rec.StackID != genericStackID {
			t.Errorf("stackId = %q, want %q", rec.StackID, genericStackID)
		}
	})

	t.Run("no_duplicate_per_stack_audit", func(t *testing.T) {
		dupe := auditWith("render-blocking-resources", 0.5,
			auditItem("https://example.com/wp-content/themes/storefront/style.css", 4200, nil))
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0"), stack("wordpress", "6.4.0")},
			Audits: []contract.Audit{dupe, dupe},
		})
		if len(recs) != 1 {
			t.Fatalf("got %d recommendations, want exactly 1 for (wordpress, render-blocking-resources)", len(recs))
		}
	})
}

func TestVersionMatrixFallback(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "4.9.0")},
		Audits: []contract.Audit{auditWith("uses-long-cache-ttl", 0.5,
			auditItem("https://example.com/wp-content/themes/storefront/style.css", 8000, nil))},
	})
	if len(recs) != 1 {
		t.Fatalf("got %d recommendations, want 1: %+v", len(recs), recs)
	}
	if recs[0].Source == sourceCustomPreset {
		t.Error("out-of-range version must skip tier-1 custom preset rules")
	}
	if recs[0].Source != sourceStackPack {
		t.Errorf("source = %q, want %q", recs[0].Source, sourceStackPack)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "version") {
		t.Fatalf("warnings = %v, want one version matrix warning", warnings)
	}
}

func TestImpactRanking(t *testing.T) {
	t.Run("monotonic_desc", func(t *testing.T) {
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("wordpress", "4.9.0")},
			Audits: []contract.Audit{
				auditWith("unused-javascript", 0.5, byteItem("https://example.com/a.js", 1000, 900, 3000)),
				auditWith("unused-css-rules", 0.5, byteItem("https://example.com/a.css", 1000, 100, 0)),
			},
		})
		if len(recs) != 2 {
			t.Fatalf("got %d recommendations, want 2", len(recs))
		}
		if recs[0].ImpactScore < recs[1].ImpactScore {
			t.Errorf("recommendations not sorted by impactScore desc: %v", []float64{recs[0].ImpactScore, recs[1].ImpactScore})
		}
		if recs[0].AuditID != "unused-javascript" {
			t.Errorf("top recommendation = %q, want unused-javascript", recs[0].AuditID)
		}
	})

	t.Run("clamped_bounds", func(t *testing.T) {
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("cloudflare", "1.0.0")},
			Audits: []contract.Audit{
				auditWith("unused-javascript", 0.0, byteItem("https://example.com/a.js", 100, 500, 9000)),
				auditWith("unused-css-rules", 0.999, byteItem("https://example.com/a.css", 100, 0, 0)),
			},
		})
		for _, rec := range recs {
			if rec.ImpactScore < 0 || rec.ImpactScore > 100 {
				t.Errorf("%s impactScore = %v, want within [0,100]", rec.ID, rec.ImpactScore)
			}
		}
		if top := findRec(recs, "generic-unused-javascript"); top == nil || top.ImpactScore != 100 {
			t.Errorf("oversized savings must clamp to 100, got %+v", top)
		}
	})

	t.Run("tie_break_id_asc", func(t *testing.T) {
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("cloudflare", "1.0.0")},
			Audits: []contract.Audit{
				auditWith("unused-javascript", 0.5, byteItem("https://example.com/a.js", 1000, 500, 1500)),
				auditWith("unused-css-rules", 0.5, byteItem("https://example.com/a.css", 1000, 500, 1500)),
			},
		})
		if len(recs) != 2 {
			t.Fatalf("got %d recommendations, want 2", len(recs))
		}
		if recs[0].ImpactScore != recs[1].ImpactScore {
			t.Fatalf("fixture must tie, got %v vs %v", recs[0].ImpactScore, recs[1].ImpactScore)
		}
		if recs[0].ID >= recs[1].ID {
			t.Errorf("tie-break not ascending: %q then %q", recs[0].ID, recs[1].ID)
		}
	})
}

func TestPriorityThresholds(t *testing.T) {
	t.Run("below_eighty_is_high", func(t *testing.T) {
		// 40*0.775 + 40*0.75 + 20*0.9 = 31 + 30 + 18 = 79.
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("cloudflare", "1.0.0")},
			Audits: []contract.Audit{auditWith("unused-javascript", 0.1,
				byteItem("https://example.com/a.js", 1000, 775, 2250))},
		})
		if len(recs) != 1 {
			t.Fatalf("got %d recommendations, want 1", len(recs))
		}
		rec := recs[0]
		if math.Abs(rec.ImpactScore-79) > 1e-9 {
			t.Fatalf("impactScore = %v, want 79", rec.ImpactScore)
		}
		if rec.Priority != contract.PriorityHigh {
			t.Errorf("priority = %q, want %q", rec.Priority, contract.PriorityHigh)
		}
	})

	t.Run("eighty_is_critical", func(t *testing.T) {
		// 40*0.875 + 40*0.875 + 20*0.5 = 35 + 35 + 10 = 80.
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("cloudflare", "1.0.0")},
			Audits: []contract.Audit{auditWith("unused-javascript", 0.5,
				byteItem("https://example.com/a.js", 1000, 875, 2625))},
		})
		if len(recs) != 1 {
			t.Fatalf("got %d recommendations, want 1", len(recs))
		}
		rec := recs[0]
		if math.Abs(rec.ImpactScore-80) > 1e-9 {
			t.Fatalf("impactScore = %v, want 80", rec.ImpactScore)
		}
		if rec.Priority != contract.PriorityCritical {
			t.Errorf("priority = %q, want %q", rec.Priority, contract.PriorityCritical)
		}
	})
}

// TestNoDuplicateRecommendationIDs guards the multi-stack fallback collapse: an
// audit covered by no preset or stack pack resolves to the same generic ID for
// every stack, so the report must dedupe by recommendation ID, not just by
// (stackID, auditID).
func TestNoDuplicateRecommendationIDs(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{
			stack("wordpress", "6.4.0"),
			stack("cloudflare", "2024.1.0"),
			stack("php", "8.3.0"),
		},
		Audits: []contract.Audit{auditWith("server-response-time", 0.4,
			auditItem("https://example.com/hero.jpg", 9000, nil))},
	})
	if len(recs) == 0 {
		t.Fatal("expected at least one recommendation")
	}
	seen := map[string]bool{}
	for _, rec := range recs {
		if seen[rec.ID] {
			t.Errorf("duplicate recommendation ID %q in %+v", rec.ID, recs)
		}
		seen[rec.ID] = true
	}
	if len(recs) != 1 || recs[0].ID != "generic-server-response-time" {
		t.Fatalf("got %d recommendations %+v, want the single generic-server-response-time", len(recs), recs)
	}
}

func TestEmptyStacks(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Audits: []contract.Audit{auditWith("unused-javascript", 0.4,
			auditItem("https://example.com/app.js", 3000, nil))},
	})
	if len(recs) != 1 {
		t.Fatalf("got %d recommendations, want 1: %+v", len(recs), recs)
	}
	rec := recs[0]
	if rec.StackID != genericStackID {
		t.Errorf("stackId = %q, want %q", rec.StackID, genericStackID)
	}
	if rec.Source != sourceFallback {
		t.Errorf("source = %q, want %q", rec.Source, sourceFallback)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

func TestRecipeStepsImperative(t *testing.T) {
	allowed := map[string]bool{
		"Add": true, "Avoid": true, "Bypass": true, "Cache": true, "Configure": true,
		"Convert": true, "Defer": true, "Eliminate": true, "Enable": true, "Ensure": true,
		"Extract": true, "Identify": true, "Inline": true, "Load": true, "Move": true,
		"Preload": true, "Purge": true, "Reduce": true, "Regenerate": true, "Remove": true,
		"Replace": true, "Re-run": true, "Scope": true, "Serve": true, "Split": true,
		"Switch": true, "Use": true, "Verify": true,
	}
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0")},
		Audits: []contract.Audit{
			auditWith("render-blocking-resources", 0.4,
				auditItem("https://example.com/wp-content/themes/storefront/style.css", 4200, nil)),
			auditWith("unused-javascript", 0.4,
				auditItem("https://example.com/wp-content/plugins/woo/app.js", 6000, nil)),
			auditWith("total-byte-weight", 0.6,
				auditItem("https://example.com/wp-content/uploads/hero.jpg", 9000, nil)),
		},
	})
	if len(recs) == 0 {
		t.Fatal("expected recommendations")
	}
	for _, rec := range recs {
		if len(rec.RecipeSteps) == 0 {
			t.Errorf("%s has no recipe steps", rec.ID)
			continue
		}
		for _, step := range rec.RecipeSteps {
			fields := strings.Fields(step)
			if len(fields) == 0 {
				t.Errorf("%s has an empty recipe step", rec.ID)
				continue
			}
			verb := strings.Trim(fields[0], `.,:;!?()`)
			if !allowed[verb] {
				t.Errorf("%s step %q does not start with an imperative verb", rec.ID, step)
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	input := Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0"), stack("cloudflare", "1.0.0")},
		Audits: []contract.Audit{
			auditWith("render-blocking-resources", 0.4,
				auditItem("https://example.com/wp-content/themes/storefront/style.css", 4200, nil)),
			auditWith("unused-javascript", 0.4,
				auditItem("https://example.com/wp-content/plugins/woo/app.js", 6000, nil)),
			auditWith("total-byte-weight", 0.6,
				auditItem("https://example.com/wp-content/uploads/hero.jpg", 9000, nil)),
		},
		Probe: &contract.ProbeData{Headers: map[string]string{"CF-Cache-Status": "HIT"}},
	}
	wantRecs, wantWarnings := Evaluate(input)
	snapshot := append([]contract.Audit(nil), input.Audits...)
	for i := 0; i < 50; i++ {
		gotRecs, gotWarnings := Evaluate(input)
		if !reflect.DeepEqual(gotRecs, wantRecs) {
			t.Fatalf("run %d recommendations differ:\nwant %+v\ngot  %+v", i, wantRecs, gotRecs)
		}
		if !reflect.DeepEqual(gotWarnings, wantWarnings) {
			t.Fatalf("run %d warnings differ: want %v got %v", i, wantWarnings, gotWarnings)
		}
	}
	if !reflect.DeepEqual(input.Audits, snapshot) {
		t.Error("Evaluate mutated the caller's audits")
	}
}

func TestEvaluateEdgeGuardSuppressesDoubleCaching(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0")},
		Audits: []contract.Audit{auditWith("uses-long-cache-ttl", 0.5,
			auditItem("https://example.com/wp-content/themes/storefront/style.css", 8000, nil))},
		Probe: &contract.ProbeData{Headers: map[string]string{"CF-Cache-Status": "HIT"}},
	})
	if findRec(recs, "wp-page-cache-plugin") != nil {
		t.Error("wp-page-cache-plugin must be suppressed behind Cloudflare")
	}
	if len(warnings) == 0 || !strings.Contains(warnings[0], "edge conflict") {
		t.Errorf("warnings = %v, want an edge conflict warning", warnings)
	}
}

func TestPresetIDGatesTierOne(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks:   []contract.DetectedStack{stack("wordpress", "6.4.0")},
		Audits:   []contract.Audit{auditWith("render-blocking-resources", 0.5, auditItem("https://example.com/style.css", 1000, nil))},
		PresetID: "nextjs",
	})
	if len(recs) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(recs))
	}
	if recs[0].Source == sourceCustomPreset {
		t.Error("PresetID nextjs must not apply the wordpress custom preset")
	}
}

// TestNonOffendingAuditsSkipped pins the display-mode gate: a nil score or a
// passing score (>= 1.0) is not actionable even with items, while a scored
// numeric audit is actionable regardless of whether it carries items.
func TestNonOffendingAuditsSkipped(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0")},
		Audits: []contract.Audit{
			{ID: "render-blocking-resources", Score: nil, ScoreDisplayMode: contract.DisplayModeNumeric},
			auditWith("unused-javascript", 1.0, auditItem("https://example.com/app.js", 1000, nil)),
			auditWith("unused-css-rules", 0.5),
			auditWith("modern-image-formats", 0.5, auditItem("https://example.com/hero.jpg", 1000, nil)),
		},
	})
	if len(recs) != 2 {
		t.Fatalf("got %d recommendations, want 2 (unused-css-rules and modern-image-formats): %+v", len(recs), recs)
	}
	if findRec(recs, "generic-unused-css-rules") == nil || findRec(recs, "psi-wordpress-modern-image-formats") == nil {
		t.Fatalf("actionable scored audits must both resolve, got %+v", recs)
	}
	for _, rec := range recs {
		if rec.AuditID == "render-blocking-resources" || rec.AuditID == "unused-javascript" {
			t.Errorf("non-actionable audit %q produced a recommendation", rec.AuditID)
		}
	}
}

func TestUnknownStackUsesFallback(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("cloudflare", "2024.1.0")},
		Audits: []contract.Audit{auditWith("not-a-real-audit", 0.4,
			auditItem("https://example.com/app.js", 1000, nil))},
	})
	if len(recs) != 0 {
		t.Fatalf("an audit with no fallback guidance must emit nothing, got %+v", recs)
	}
}

func TestGenericStackDetectedUsesFallback(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack(genericStackID, "")},
		Audits: []contract.Audit{auditWith("unused-javascript", 0.4,
			auditItem("https://example.com/app.js", 1000, nil))},
	})
	if len(recs) != 1 || recs[0].Source != sourceFallback || recs[0].StackID != genericStackID {
		t.Fatalf("detected generic stack must resolve to lh_pack_fallback, got %+v", recs)
	}
}

func TestUnknownVersionStillUsesPreset(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{{
			ID: "wordpress", Name: "WordPress", Category: "cms",
			Confidence: 1, Source: "test", Version: nil,
		}},
		Audits: []contract.Audit{auditWith("unused-css-rules", 0.5,
			auditItem("https://example.com/wp-content/plugins/woo/style.css", 4200, nil))},
	})
	if len(recs) != 1 {
		t.Fatalf("got %d recommendations, want 1: %+v", len(recs), recs)
	}
	rec := recs[0]
	if rec.Source != sourceCustomPreset {
		t.Errorf("source = %q, want %q for an unknown version", rec.Source, sourceCustomPreset)
	}
	if rec.ID != "wp-split-plugin-css" {
		t.Errorf("id = %q, want wp-split-plugin-css", rec.ID)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "version unknown; preset applied as best-effort") {
		t.Errorf("warnings = %v, want one best-effort version warning", warnings)
	}
}

func TestEmptyVersionUsesPreset(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "")},
		Audits: []contract.Audit{auditWith("render-blocking-resources", 0.5,
			auditItem("https://example.com/wp-content/themes/x/style.css", 1000, nil))},
	})
	if len(recs) != 1 || recs[0].Source != sourceCustomPreset {
		t.Fatalf("empty version must still use tier 1, got %+v", recs)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "version unknown") {
		t.Errorf("warnings = %v, want one unknown-version warning", warnings)
	}
}

func TestOutOfRangeSkipsPreset(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "7.1")},
		Audits: []contract.Audit{auditWith("unused-javascript", 0.4,
			auditItem("https://example.com/wp-content/plugins/woo/app.js", 6000, nil))},
	})
	if len(recs) != 1 {
		t.Fatalf("got %d recommendations, want 1: %+v", len(recs), recs)
	}
	if recs[0].Source == sourceCustomPreset {
		t.Fatal("out-of-range version must skip tier 1")
	}
	if recs[0].Source != sourceStackPack {
		t.Errorf("source = %q, want %q", recs[0].Source, sourceStackPack)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "does not satisfy preset range") {
		t.Errorf("warnings = %v, want one legacy rejection warning", warnings)
	}
}

func TestSatisfiedVersionNoWarning(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "6.7")},
		Audits: []contract.Audit{auditWith("render-blocking-resources", 0.5,
			auditItem("https://example.com/wp-content/themes/storefront/style.css", 4200, nil))},
	})
	if len(recs) != 1 || recs[0].Source != sourceCustomPreset {
		t.Fatalf("satisfied version must use tier 1, got %+v", recs)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none for a satisfied version", warnings)
	}
}

func TestTopNItemsAndEmptyItems(t *testing.T) {
	items := make([]contract.AuditItem, 0, contract.TopNItems+2)
	for i := 0; i < contract.TopNItems+2; i++ {
		items = append(items, auditItem("https://example.com/asset.js", int64(100+i), nil))
	}
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("cloudflare", "1.0.0")},
		Audits: []contract.Audit{auditWith("unused-javascript", 0.5, items...)},
	})
	if len(recs) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(recs))
	}
	if len(recs[0].OffendingItems) != contract.TopNItems {
		t.Errorf("offending items = %d, want top-N cap %d", len(recs[0].OffendingItems), contract.TopNItems)
	}
}

// TestEvaluateUsesEntityTable proves the authoritative PSI entity table reaches
// the third-party filter through Evaluate: the per-item IsThirdParty flag is
// unset, so only the entity domains can classify these items as third-party.
func TestEvaluateUsesEntityTable(t *testing.T) {
	// wordpress 4.9.0 is outside the preset version range, so resolution lands
	// on the psi_stack_pack tier (a framework source the filter may suppress).
	audits := []contract.Audit{auditWith("unused-javascript", 0.4,
		auditItem("https://example.com/wp-content/plugins/woo/app.js", 1000, nil),
		auditItem("https://www.googletagmanager.com/gtag/js", 9000, nil),
	)}
	entities := []contract.RawEntity{
		{Name: "Google Tag Manager", IsFirstParty: false, Domains: []string{"googletagmanager.com"}},
	}
	const frameworkID = "psi-wordpress-unused-javascript"

	t.Run("entity_table_suppresses", func(t *testing.T) {
		recs, warnings := Evaluate(Input{
			Stacks:   []contract.DetectedStack{stack("wordpress", "4.9.0")},
			Audits:   audits,
			Entities: entities,
		})
		if findRec(recs, frameworkID) != nil {
			t.Fatalf("entity table (90%% third-party) must suppress %q, got %+v", frameworkID, recs)
		}
		if !hasWarning(warnings, "third-party filter") {
			t.Errorf("warnings = %v, want a third-party suppression warning", warnings)
		}
	})

	t.Run("nil_entities_falls_back_to_flag", func(t *testing.T) {
		recs, _ := Evaluate(Input{
			Stacks: []contract.DetectedStack{stack("wordpress", "4.9.0")},
			Audits: audits,
		})
		if findRec(recs, frameworkID) == nil {
			t.Fatalf("without an entity table and with IsThirdParty unset, %q must be retained, got %+v", frameworkID, recs)
		}
	})
}

func TestPresetRuleMatchNarrowsItems(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0")},
		Audits: []contract.Audit{auditWith("render-blocking-resources", 0.5,
			auditItem("https://example.com/wp-content/themes/storefront/style.css", 4200, nil),
			auditItem("https://cdn.thirdparty.test/vendor.css", 100, nil))},
	})
	if len(recs) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(recs))
	}
	if len(recs[0].OffendingItems) != 1 {
		t.Fatalf("matched items = %d, want the theme stylesheet only", len(recs[0].OffendingItems))
	}
	if url := recs[0].OffendingItems[0].URL; url == nil || !strings.Contains(*url, "wp-content/themes") {
		t.Errorf("matched item = %v, want the theme stylesheet", url)
	}
}

// TestPresetRuleWithNoMatchingItemsFallsThrough proves matchItems no longer
// returns the full list when a declared match selects nothing: the preset rule
// yields and resolution falls through to the stack pack tier.
func TestPresetRuleWithNoMatchingItemsFallsThrough(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "6.4.0")},
		Audits: []contract.Audit{auditWith("unused-css-rules", 0.5,
			auditItem("https://www.googletagmanager.com/gtm.js", 9000, nil))},
	})
	if findRec(recs, "wp-split-plugin-css") != nil {
		t.Fatalf("preset rule with no matching items must fall through, got %+v", recs)
	}
	if len(recs) != 1 || recs[0].Source != sourceFallback || recs[0].ID != "generic-unused-css-rules" {
		t.Fatalf("expected the generic fallback recommendation, got %+v", recs)
	}
}

// TestStackPackRecIsFilterable proves the stack pack tier is now subject to the
// third-party guard (decision 1 + decision 4).
func TestStackPackRecIsFilterable(t *testing.T) {
	entities := []contract.RawEntity{
		{Name: "Google Tag Manager", IsFirstParty: false, Domains: []string{"googletagmanager.com"}},
	}
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("wordpress", "4.9.0")},
		Audits: []contract.Audit{auditWith("unused-javascript", 0.4,
			auditItem("https://example.com/wp-content/plugins/woo/app.js", 1000, nil),
			auditItem("https://www.googletagmanager.com/gtag/js", 9000, nil),
		)},
		Entities: entities,
		PageURL:  "https://example.com",
	})
	if findRec(recs, "psi-wordpress-unused-javascript") != nil {
		t.Fatalf("stack pack recommendation with 90%% third-party items must be suppressed, got %+v", recs)
	}
	if findRec(recs, "third-party-wordpress-unused-javascript") == nil {
		t.Fatalf("expected third-party-wordpress-unused-javascript, got %+v", recs)
	}
	if !hasWarning(warnings, "third-party filter") {
		t.Errorf("warnings = %v, want a third-party suppression warning", warnings)
	}
}

// TestInputPageURLClassifiesUnknownHost proves Input.PageURL reaches the guard:
// with no entity table and no per-item flag, an external host is third-party.
func TestInputPageURLClassifiesUnknownHost(t *testing.T) {
	recs, warnings := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("cloudflare", "2024.1.0")},
		Audits: []contract.Audit{auditWith("total-byte-weight", 0.5,
			totalItem("https://www.googletagmanager.com/gtm.js", 200000, nil),
			totalItem("https://example.com/app.css", 79000, nil),
		)},
		PageURL: "https://example.com",
	})
	if findRec(recs, "generic-total-byte-weight") != nil {
		t.Fatalf("unknown external host must be classified third-party, got %+v", recs)
	}
	if findRec(recs, "third-party-generic-total-byte-weight") == nil {
		t.Fatalf("expected third-party-generic-total-byte-weight, got %+v", recs)
	}
	if !hasWarning(warnings, "third-party filter") {
		t.Errorf("warnings = %v, want a third-party suppression warning", warnings)
	}
}

// TestInputEmptyPageURLKeepsLegacyBehaviour proves an empty PageURL leaves the
// legacy behaviour intact for direct rules.Evaluate callers.
func TestInputEmptyPageURLKeepsLegacyBehaviour(t *testing.T) {
	recs, _ := Evaluate(Input{
		Stacks: []contract.DetectedStack{stack("cloudflare", "2024.1.0")},
		Audits: []contract.Audit{auditWith("total-byte-weight", 0.5,
			totalItem("https://www.googletagmanager.com/gtm.js", 200000, nil),
			totalItem("https://example.com/app.css", 79000, nil),
		)},
	})
	if findRec(recs, "generic-total-byte-weight") == nil {
		t.Fatalf("empty PageURL must keep the legacy recommendation, got %+v", recs)
	}
}
