// Package rules turns normalized audits plus the embedded preset catalogue into
// framework-specific recommendations. It applies the frozen 3-tier resolution
// order, then the anti-hallucination filters, then impact ranking.
package rules

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/packs"
)

const (
	sourceCustomPreset = "custom_preset"
	sourceStackPack    = "psi_stack_pack"
	sourceFallback     = "lh_pack_fallback"

	genericStackID = "generic"
	presetAuto     = "auto"

	// impactTimeCapMs is the wasted-time budget that saturates the time share.
	impactTimeCapMs = 3000.0
)

// Input is the frozen evaluation input (phase-04b §4).
type Input struct {
	Stacks []contract.DetectedStack
	Audits []contract.Audit
	Probe  *contract.ProbeData
	// Entities is the authoritative third-party table from PSI
	// (LighthouseResult.entities); it drives the third-party filter.
	Entities []contract.RawEntity
	PresetID string
	// PageURL is the audited page URL, used to classify unknown hosts. Empty
	// keeps the legacy behaviour (unknown hosts are treated as first-party).
	PageURL string
}

// Evaluate resolves recommendations tier by tier, applies the anti-hallucination
// filters, and returns them sorted by impactScore desc with id asc tie-break.
// It is deterministic and never mutates its input.
func Evaluate(in Input) ([]contract.Recommendation, []string) {
	warnings := []string{}
	recs, versionWarnings := resolveTiers(in)
	warnings = append(warnings, versionWarnings...)

	// Third-party status precedence: the authoritative entity table first, then
	// the normalizer's per-item IsThirdParty flag; unknown hosts compare against
	// the audited page host (or stay first-party when no page URL is supplied).
	recs, thirdPartyWarnings := filterThirdParty(recs, in.Entities, pageHostOf(in.PageURL))
	warnings = append(warnings, thirdPartyWarnings...)

	recs, edgeWarnings := edgeConflictGuard(recs, in.Probe)
	warnings = append(warnings, edgeWarnings...)

	sortRecommendations(recs)
	if recs == nil {
		recs = []contract.Recommendation{}
	}
	return recs, warnings
}

func resolveTiers(in Input) ([]contract.Recommendation, []string) {
	stacks := in.Stacks
	if len(stacks) == 0 {
		stacks = []contract.DetectedStack{{ID: genericStackID}}
	}
	recs := []contract.Recommendation{}
	warnings := []string{}
	seenID := map[string]bool{}
	covered := map[string]bool{}
	weight := pageWeight(in.Audits)
	for _, detected := range stacks {
		preset, presetOK := presetForStack(in, detected.ID)
		verdict := preset.VersionVerdict(versionLabel(detected.Version))
		if presetOK && verdict != packs.VersionSatisfied {
			warnings = append(warnings, versionWarning(detected, preset, verdict))
		}
		recs = append(recs, resolveStack(in.Audits, detected, preset, verdict, weight, seenID, covered)...)
	}
	return recs, append(warnings, noRuleWarnings(in.Audits, covered)...)
}

// resolveStack resolves every actionable audit for one detected stack. seenID
// keeps recommendation IDs unique across stacks; covered records which audits
// produced at least one recommendation so no-rule warnings never double up.
func resolveStack(audits []contract.Audit, detected contract.DetectedStack,
	preset *packs.Preset, verdict packs.VersionState, weight int64,
	seenID, covered map[string]bool) []contract.Recommendation {
	recs := []contract.Recommendation{}
	for _, audit := range audits {
		if !isOffending(audit) {
			continue
		}
		rec, ok := resolveOne(detected, audit, preset, verdict, weight)
		if !ok {
			continue
		}
		covered[audit.ID] = true
		if seenID[rec.ID] {
			continue
		}
		seenID[rec.ID] = true
		recs = append(recs, rec)
	}
	return recs
}

// noRuleWarnings records each actionable audit that no stack could resolve,
// exactly one warning per audit, so the coverage ceiling stays measurable.
func noRuleWarnings(audits []contract.Audit, covered map[string]bool) []string {
	warnings := []string{}
	warned := map[string]bool{}
	for _, audit := range audits {
		if !isOffending(audit) || covered[audit.ID] || warned[audit.ID] {
			continue
		}
		warned[audit.ID] = true
		warnings = append(warnings, noRuleWarning(audit))
	}
	return warnings
}

// noRuleWarning formats the single no-rule notice for an actionable audit.
func noRuleWarning(audit contract.Audit) string {
	score := 0.0
	if audit.Score != nil {
		score = *audit.Score
	}
	return fmt.Sprintf("rules: no rule for audit %q (score %.2f); add coverage or accept the gap", audit.ID, score)
}

func resolveOne(detected contract.DetectedStack, audit contract.Audit,
	preset *packs.Preset, verdict packs.VersionState, weight int64) (contract.Recommendation, bool) {
	if detected.ID != genericStackID {
		if verdict != packs.VersionRejected {
			if rec, ok := fromPreset(detected, audit, preset, weight); ok {
				return rec, true
			}
		}
		if rec, ok := fromStackPack(detected, audit, weight); ok {
			return rec, true
		}
	}
	if rec, ok := fromFallback(audit, weight); ok {
		return rec, true
	}
	return fromMetric(audit, weight)
}

func fromPreset(detected contract.DetectedStack, audit contract.Audit,
	preset *packs.Preset, weight int64) (contract.Recommendation, bool) {
	if preset == nil {
		return contract.Recommendation{}, false
	}
	for _, rule := range preset.Rules {
		if rule.AuditID != audit.ID {
			continue
		}
		items, ok := matchItems(audit.Items, rule.Match)
		if !ok {
			continue
		}
		return buildRecommendation(recSpec{
			id: rule.ID, stackID: detected.ID, audit: audit,
			title: rule.Title, summary: rule.Summary, steps: rule.RecipeSteps,
			docsURL: rule.DocsURL, items: items, source: sourceCustomPreset, weight: weight,
		}), true
	}
	return contract.Recommendation{}, false
}

func fromStackPack(detected contract.DetectedStack, audit contract.Audit,
	weight int64) (contract.Recommendation, bool) {
	audits, ok := packs.StackPack(detected.ID)
	if !ok {
		return contract.Recommendation{}, false
	}
	entry, ok := audits[audit.ID]
	if !ok {
		return contract.Recommendation{}, false
	}
	return buildRecommendation(recSpec{
		id: "psi-" + detected.ID + "-" + audit.ID, stackID: detected.ID, audit: audit,
		title: entry.Title, summary: entry.Description, steps: entry.Steps,
		docsURL: entry.URL, items: audit.Items, source: sourceStackPack, weight: weight,
	}), true
}

func fromFallback(audit contract.Audit, weight int64) (contract.Recommendation, bool) {
	title, steps, ok := packs.Fallback(audit.ID)
	if !ok {
		return contract.Recommendation{}, false
	}
	return buildRecommendation(recSpec{
		id: genericStackID + "-" + audit.ID, stackID: genericStackID, audit: audit,
		title: title, summary: fmt.Sprintf("Generic Lighthouse guidance for %s.", audit.ID),
		steps: steps, items: audit.Items, source: sourceFallback, weight: weight,
	}), true
}

// fromMetric synthesizes a recommendation for an actionable audit that has no
// preset, stack-pack, or fallback entry. One mechanism covers every metric audit
// (LCP, TBT, FCP, speed-index, interactive, CLS) without new catalogue keys.
func fromMetric(audit contract.Audit, weight int64) (contract.Recommendation, bool) {
	if audit.Title == "" || audit.NumericValue == nil {
		return contract.Recommendation{}, false
	}
	return buildRecommendation(recSpec{
		id: genericStackID + "-" + audit.ID, stackID: genericStackID, audit: audit,
		title:   "Improve " + audit.Title,
		summary: metricSummary(audit),
		steps:   metricSteps(derefUnit(audit.NumericUnit)), items: audit.Items,
		source: sourceFallback, weight: weight,
	}), true
}

// metricSteps returns guidance shaped by the metric's unit. Three branches keep
// a unitless metric (CLS) from borrowing blocking-work advice.
func metricSteps(unit string) []string {
	switch unit {
	case "millisecond":
		return []string{"Identify the slow render or blocking task named in the audit.", "Reduce blocking work on the critical path for this metric.", "Re-run velomet analyze and confirm the metric improves."}
	case "unitless":
		return []string{"Identify the element that shifts layout in the audit.", "Reserve space for media and late-loading content.", "Verify layout stability after the change."}
	default:
		return []string{"Identify the source of the metric deficit in the audit.", "Apply the documented remediation for this metric.", "Verify the metric improves after the change."}
	}
}

// metricSummary renders the measured value and score deficit, preferring the
// audit's own DisplayValue and falling back to NumericValue + NumericUnit.
func metricSummary(audit contract.Audit) string {
	value := metricValue(audit)
	score := 0.0
	if audit.Score != nil {
		score = *audit.Score
	}
	return fmt.Sprintf("%s is %s (score %.2f); reduce it to improve the LCP-driven experience.",
		audit.Title, value, score)
}

func metricValue(audit contract.Audit) string {
	if audit.DisplayValue != nil && *audit.DisplayValue != "" {
		return *audit.DisplayValue
	}
	if audit.NumericValue == nil {
		return "unknown"
	}
	unit := derefUnit(audit.NumericUnit)
	if unit == "" || unit == "unitless" {
		return fmt.Sprintf("%g", *audit.NumericValue)
	}
	return fmt.Sprintf("%g %s", *audit.NumericValue, unit)
}

type recSpec struct {
	id      string
	stackID string
	audit   contract.Audit
	title   string
	summary string
	steps   []string
	docsURL *string
	items   []contract.AuditItem
	source  string
	weight  int64
}

func buildRecommendation(spec recSpec) contract.Recommendation {
	items := topItems(spec.items)
	impact := impactFor(spec.audit, items, spec.weight)
	return contract.Recommendation{
		ID:             spec.id,
		StackID:        spec.stackID,
		AuditID:        spec.audit.ID,
		Priority:       contract.PriorityForImpact(impact),
		ImpactScore:    impact,
		Title:          spec.title,
		Summary:        spec.summary,
		RecipeSteps:    ensureSteps(spec.steps),
		OffendingItems: items,
		Source:         spec.source,
		DocsURL:        spec.docsURL,
	}
}

// isOffending gates actionable audits by display mode. informative, manual,
// notApplicable and error audits are excluded by construction, so they never
// produce a recommendation or a no-rule warning.
func isOffending(audit contract.Audit) bool {
	if audit.Score == nil || *audit.Score >= 1.0 {
		return false
	}
	switch audit.ScoreDisplayMode {
	case contract.DisplayModeNumeric, contract.DisplayModeMetricSavings, contract.DisplayModeBinary:
		return true
	default:
		return false
	}
}

func presetForStack(in Input, stackID string) (*packs.Preset, bool) {
	if in.PresetID != "" && in.PresetID != presetAuto && in.PresetID != stackID {
		return nil, false
	}
	preset, err := packs.LoadPreset(stackID)
	return preset, err == nil
}

func versionWarning(detected contract.DetectedStack, preset *packs.Preset, verdict packs.VersionState) string {
	if verdict == packs.VersionUnknown {
		return fmt.Sprintf(
			"version matrix: %s version unknown; preset applied as best-effort (range %q)",
			detected.ID, preset.AppliesTo)
	}
	return fmt.Sprintf(
		"version matrix: %s version %s does not satisfy preset range %q; using stack pack fallback",
		detected.ID, versionLabel(detected.Version), preset.AppliesTo)
}

func versionLabel(version *string) string {
	if version == nil || *version == "" {
		return "unknown"
	}
	return *version
}

func topItems(items []contract.AuditItem) []contract.AuditItem {
	if items == nil {
		return []contract.AuditItem{}
	}
	return items[:min(len(items), contract.TopNItems)]
}

func ensureSteps(steps []string) []string {
	if len(steps) == 0 {
		return []string{"Identify the offending resource in the audit items."}
	}
	return steps
}

// matchItems narrows offending items to a rule's URL/asset prefixes. A rule
// without a match, or a match with no prefixes, keeps the full item list. A
// match that declares prefixes but selects nothing returns ok=false so the
// caller can fall through instead of emitting advice with wrong evidence.
func matchItems(items []contract.AuditItem, match *packs.RuleMatch) ([]contract.AuditItem, bool) {
	if match == nil {
		return items, true
	}
	prefixes := append(append([]string{}, match.URLPrefixes...), match.AssetPrefixes...)
	if len(prefixes) == 0 {
		return items, true
	}
	matched := make([]contract.AuditItem, 0, len(items))
	for _, item := range items {
		for _, prefix := range prefixes {
			if prefix != "" && item.URL != nil && strings.Contains(*item.URL, prefix) {
				matched = append(matched, item)
				break
			}
		}
	}
	if len(matched) == 0 {
		return items, false
	}
	return matched, true
}

// pageWeight returns the audited page's total transfer bytes, or 0 when unknown.
// It reads the total-byte-weight audit the normalizer already uses for
// PageSummary.TotalBytes.
func pageWeight(audits []contract.Audit) int64 {
	for _, audit := range audits {
		if audit.ID == "total-byte-weight" && audit.NumericValue != nil {
			return int64(math.Round(*audit.NumericValue))
		}
	}
	return 0
}

func impactFor(audit contract.Audit, items []contract.AuditItem, weight int64) float64 {
	deficit := 1.0
	if audit.Score != nil {
		deficit = clamp01(1.0 - *audit.Score)
	}
	return contract.ComputeImpactScore(byteShare(items, weight), timeImpact(audit, items), deficit)
}

// byteShare divides the items' effective bytes by the page weight so shares are
// comparable across audits. When the page weight is unknown it degrades to the
// audit-local denominator, keeping direct Evaluate calls meaningful.
func byteShare(items []contract.AuditItem, weight int64) float64 {
	var effective, total int64
	for _, item := range items {
		effective += itemEffectiveBytes(item)
		if item.TotalBytes != nil {
			total += *item.TotalBytes
		}
	}
	if weight <= 0 {
		weight = total
	}
	if weight <= 0 || effective <= 0 {
		return 0
	}
	return clamp01(float64(effective) / float64(weight))
}

// itemEffectiveBytes is the recoverable-or-present bytes: wastedBytes when
// known, else totalBytes (the shape total-byte-weight items emit).
func itemEffectiveBytes(item contract.AuditItem) int64 {
	if item.WastedBytes != nil && *item.WastedBytes > 0 {
		return *item.WastedBytes
	}
	if item.TotalBytes != nil && *item.TotalBytes > 0 {
		return *item.TotalBytes
	}
	return 0
}

// timeImpact measures the milliseconds at stake. Metric savings take precedence
// over summed item wastedMs (max, so they never double-count); for a metric
// audit with no savings, a millisecond-valued NumericValue stands in as a
// documented time proxy. A unitless metric never contributes a time term.
func timeImpact(audit contract.Audit, items []contract.AuditItem) float64 {
	ms := sumWastedMs(items)
	if audit.MetricSavings != nil {
		ms = math.Max(ms, maxSavingsMs(audit.MetricSavings))
	}
	if ms == 0 && audit.NumericValue != nil && derefUnit(audit.NumericUnit) == "millisecond" {
		ms = *audit.NumericValue
	}
	return clamp01(ms / impactTimeCapMs)
}

func sumWastedMs(items []contract.AuditItem) float64 {
	var wastedMs float64
	for _, item := range items {
		if item.WastedMs != nil && *item.WastedMs > 0 {
			wastedMs += *item.WastedMs
		}
	}
	return wastedMs
}

func maxSavingsMs(savings *contract.MetricSavings) float64 {
	values := []*float64{savings.LCP, savings.TBT, savings.FCP, savings.INP}
	var max float64
	for _, value := range values {
		if value != nil && *value > max {
			max = *value
		}
	}
	return max
}

func derefUnit(unit *string) string {
	if unit == nil {
		return ""
	}
	return *unit
}

func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func sortRecommendations(recs []contract.Recommendation) {
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].ImpactScore != recs[j].ImpactScore {
			return recs[i].ImpactScore > recs[j].ImpactScore
		}
		return recs[i].ID < recs[j].ID
	})
}
