package normalizer

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// Input wraps the raw PSI response to normalize.
type Input struct {
	PSI *contract.RawPSIResponse
}

// Output is the normalized projection consumed by the rule engine and formatters.
type Output struct {
	Scores      contract.Scores
	Metrics     contract.Metrics
	PageSummary contract.PageSummary
	Audits      []contract.Audit
	Warnings    []string
}

// Normalize converts a raw PSI v5 response into the frozen report model.
// It performs no network, file, or clock I/O.
func Normalize(in Input) (Output, error) {
	if in.PSI == nil {
		return Output{}, fmt.Errorf("normalize: nil PSI response")
	}
	warnings := []string{}
	audits := in.PSI.LighthouseResult.Audits
	metrics := normalizeMetrics(in.PSI)
	if !metrics.Field.Available {
		warnings = append(warnings, "field data unavailable for this origin. Field metrics omitted.")
	}
	return Output{
		Scores:      normalizeScores(in.PSI.LighthouseResult.Categories),
		Metrics:     metrics,
		PageSummary: normalizePageSummary(audits, &warnings),
		Audits:      normalizeAudits(audits),
		Warnings:    warnings,
	}, nil
}

func normalizeScores(categories map[string]contract.RawCategory) contract.Scores {
	scores := contract.Scores{Performance: categoryScore(categories, "performance")}
	if cs, ok := categoryScoreIfPresent(categories, "accessibility"); ok {
		scores.Accessibility = cs
	}
	if cs, ok := categoryScoreIfPresent(categories, "best-practices"); ok {
		scores.BestPractices = cs
	}
	if cs, ok := categoryScoreIfPresent(categories, "seo"); ok {
		scores.SEO = cs
	}
	return scores
}

func categoryScore(categories map[string]contract.RawCategory, key string) contract.CategoryScore {
	if cs, ok := categoryScoreIfPresent(categories, key); ok {
		return *cs
	}
	return contract.CategoryScore{Score: nil, Grade: contract.GradeNA}
}

func categoryScoreIfPresent(categories map[string]contract.RawCategory, key string) (*contract.CategoryScore, bool) {
	raw, ok := categories[key]
	if !ok || raw.Score == nil {
		return nil, false
	}
	score := clampScore(int(math.Round(*raw.Score * 100)))
	return &contract.CategoryScore{Score: &score, Grade: contract.GradeForScore(&score)}, true
}

func clampScore(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func normalizeMetrics(psi *contract.RawPSIResponse) contract.Metrics {
	audits := psi.LighthouseResult.Audits
	return contract.Metrics{
		Lab: contract.LabMetrics{
			FCPMs:  numericValue(audits, "first-contentful-paint"),
			LCPMs:  numericValue(audits, "largest-contentful-paint"),
			TBTMs:  numericValue(audits, "total-blocking-time"),
			CLS:    numericValue(audits, "cumulative-layout-shift"),
			SIMs:   numericValue(audits, "speed-index"),
			TTIMs:  numericValue(audits, "interactive"),
			TTFBMs: numericValue(audits, "server-response-time"),
		},
		Field: normalizeField(psi),
	}
}

func numericValue(audits map[string]contract.RawAudit, id string) *float64 {
	audit, ok := audits[id]
	if !ok || audit.NumericValue == nil {
		return nil
	}
	value := *audit.NumericValue
	return &value
}

func normalizeField(psi *contract.RawPSIResponse) contract.FieldMetrics {
	field := contract.FieldMetrics{OverallCategory: "NONE"}
	if psi.LoadingExperience != nil && len(psi.LoadingExperience.Metrics) > 0 {
		field.Available = true
		field.OverallCategory = overallCategory(psi.LoadingExperience.OverallCategory)
		applyFieldMetrics(&field, psi.LoadingExperience.Metrics)
		return field
	}
	if psi.OriginLoadingExperience != nil && len(psi.OriginLoadingExperience.Metrics) > 0 {
		field.Available = true
		field.OriginFallback = true
		field.OverallCategory = overallCategory(psi.OriginLoadingExperience.OverallCategory)
		applyFieldMetrics(&field, psi.OriginLoadingExperience.Metrics)
	}
	return field
}

func overallCategory(raw string) string {
	switch raw {
	case "FAST", "AVERAGE", "SLOW":
		return raw
	default:
		return "NONE"
	}
}

func applyFieldMetrics(field *contract.FieldMetrics, metrics map[string]contract.RawMetric) {
	field.LCP = fieldMetricFor(metrics, "LARGEST_CONTENTFUL_PAINT_MS", 1.0)
	field.INP = fieldMetricFor(metrics, "INTERACTION_TO_NEXT_PAINT", 1.0)
	field.CLS = fieldMetricFor(metrics, "CUMULATIVE_LAYOUT_SHIFT_SCORE", contract.CLSHundredthsScale)
	field.FCP = fieldMetricFor(metrics, "FIRST_CONTENTFUL_PAINT_MS", 1.0)
	field.TTFB = fieldMetricFor(metrics, "EXPERIMENTAL_TIME_TO_FIRST_BYTE", 1.0)
}

func fieldMetricFor(metrics map[string]contract.RawMetric, key string, scale float64) *contract.FieldMetric {
	raw, ok := metrics[key]
	if !ok {
		return nil
	}
	distributions := make([]contract.FieldDistribution, 0, len(raw.Distributions))
	for _, dist := range raw.Distributions {
		distributions = append(distributions, contract.FieldDistribution{
			Min: dist.Min * scale, Max: scalePtr(dist.Max, scale), Proportion: dist.Proportion,
		})
	}
	return &contract.FieldMetric{P75: raw.Percentile * scale, Category: raw.Category,
		Distributions: distributions}
}

func scalePtr(value *float64, scale float64) *float64 {
	if value == nil {
		return nil
	}
	scaled := *value * scale
	return &scaled
}

func normalizeAudits(audits map[string]contract.RawAudit) []contract.Audit {
	out := make([]contract.Audit, 0, len(audits))
	for _, raw := range audits {
		out = append(out, normalizeAudit(raw))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func normalizeAudit(raw contract.RawAudit) contract.Audit {
	mode := contract.DisplayModeInformative
	if raw.ScoreDisplayMode != nil {
		mode = *raw.ScoreDisplayMode
	}
	return contract.Audit{
		ID:               raw.ID,
		Title:            raw.Title,
		Score:            raw.Score,
		ScoreDisplayMode: mode,
		DisplayValue:     raw.DisplayValue,
		NumericValue:     raw.NumericValue,
		NumericUnit:      raw.NumericUnit,
		MetricSavings:    savingsFor(raw),
		Items:            normalizeItems(raw.Details),
	}
}

func normalizeItems(details *contract.RawAuditDetails) []contract.AuditItem {
	if details == nil {
		return []contract.AuditItem{}
	}
	items := make([]contract.AuditItem, 0, len(details.Items))
	for _, raw := range details.Items {
		items = append(items, contract.AuditItem{
			URL:          raw.URL,
			Entity:       raw.Entity,
			IsThirdParty: raw.IsThirdParty,
			TotalBytes:   roundBytes(raw.TotalBytes),
			WastedBytes:  roundBytes(raw.WastedBytes),
			WastedMs:     raw.WastedMs,
			NodeSelector: raw.NodeSelector,
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return itemLess(items[i], items[j]) })
	if len(items) > contract.TopNItems {
		items = items[:contract.TopNItems]
	}
	return items
}

// itemLess orders by effective bytes desc (wastedBytes else totalBytes), then
// URL then selector, so total-byte-weight items survive truncation on size.
func itemLess(a, b contract.AuditItem) bool {
	if effectiveBytes(a) != effectiveBytes(b) {
		return effectiveBytes(a) > effectiveBytes(b)
	}
	if deref(a.URL) != deref(b.URL) {
		return deref(a.URL) < deref(b.URL)
	}
	return deref(a.NodeSelector) < deref(b.NodeSelector)
}

// effectiveBytes is the recoverable-or-present size: wastedBytes when known,
// else totalBytes.
func effectiveBytes(item contract.AuditItem) int64 {
	if item.WastedBytes != nil && *item.WastedBytes > 0 {
		return *item.WastedBytes
	}
	if item.TotalBytes != nil && *item.TotalBytes > 0 {
		return *item.TotalBytes
	}
	return 0
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func roundBytes(value *float64) *int64 {
	if value == nil {
		return nil
	}
	rounded := int64(math.Round(*value))
	return &rounded
}

func normalizePageSummary(audits map[string]contract.RawAudit, warnings *[]string) contract.PageSummary {
	var summary contract.PageSummary
	if audit, ok := audits["total-byte-weight"]; ok && audit.NumericValue != nil {
		summary.TotalBytes = int64(math.Round(*audit.NumericValue))
	} else {
		*warnings = append(*warnings, "normalizer: audit total-byte-weight missing; pageSummary.totalBytes defaulted to 0")
	}
	if audit, ok := audits["network-requests"]; ok && audit.Details != nil {
		summary.RequestCount = int64(len(audit.Details.Items))
	} else {
		*warnings = append(*warnings, "normalizer: audit network-requests missing; pageSummary.requestCount defaulted to 0")
	}
	return summary
}

// savingsFCPIDs are the opportunity audits whose overallSavingsMs also moves FCP.
// Every other audit maps overallSavingsMs to LCP only (phase-03 §2).
var savingsFCPIDs = []string{
	"render-blocking-resources", "unused-css-rules", "unused-javascript",
	"server-response-time", "redirects", "uses-text-compression",
	"critical-request-chains",
}

func savingsFor(raw contract.RawAudit) *contract.MetricSavings {
	if raw.MetricSavings != nil {
		return raw.MetricSavings
	}
	if raw.Details == nil || raw.Details.OverallSavingsMs == 0 {
		return nil
	}
	ms := raw.Details.OverallSavingsMs
	savings := &contract.MetricSavings{LCP: &ms}
	if slices.Contains(savingsFCPIDs, raw.ID) {
		savings.FCP = &ms
	}
	return savings
}
