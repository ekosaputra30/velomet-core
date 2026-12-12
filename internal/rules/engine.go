// Package rules turns normalized audits plus the embedded preset catalogue into
// framework-specific recommendations. It applies the frozen 3-tier resolution
// order, then the anti-hallucination filters, then impact ranking.
package rules

import (
	"fmt"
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
	seen := map[string]bool{}
	seenID := map[string]bool{}
	for _, detected := range stacks {
		preset, presetOK := presetForStack(in, detected.ID)
		verdict := preset.VersionVerdict(versionLabel(detected.Version))
		if presetOK && verdict != packs.VersionSatisfied {
			warnings = append(warnings, versionWarning(detected, preset, verdict))
		}
		for _, audit := range in.Audits {
			key := detected.ID + "\x00" + audit.ID
			if !isOffending(audit) || seen[key] {
				continue
			}
			rec, ok := resolveOne(detected, audit, preset, verdict)
			if !ok {
				continue
			}
			seen[key] = true
			// Fallback recommendations carry the generic stack ID for every
			// stack, so (stackID, auditID) is not unique across stacks. A
			// report must never contain two recommendations with the same ID.
			if seenID[rec.ID] {
				continue
			}
			seenID[rec.ID] = true
			recs = append(recs, rec)
		}
	}
	return recs, warnings
}

func resolveOne(detected contract.DetectedStack, audit contract.Audit,
	preset *packs.Preset, verdict packs.VersionState) (contract.Recommendation, bool) {
	if detected.ID == genericStackID {
		return fromFallback(audit)
	}
	if verdict != packs.VersionRejected {
		if rec, ok := fromPreset(detected, audit, preset); ok {
			return rec, true
		}
	}
	if rec, ok := fromStackPack(detected, audit); ok {
		return rec, true
	}
	return fromFallback(audit)
}

func fromPreset(detected contract.DetectedStack, audit contract.Audit,
	preset *packs.Preset) (contract.Recommendation, bool) {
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
			docsURL: rule.DocsURL, items: items, source: sourceCustomPreset,
		}), true
	}
	return contract.Recommendation{}, false
}

func fromStackPack(detected contract.DetectedStack, audit contract.Audit) (contract.Recommendation, bool) {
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
		docsURL: entry.URL, items: audit.Items, source: sourceStackPack,
	}), true
}

func fromFallback(audit contract.Audit) (contract.Recommendation, bool) {
	title, steps, ok := packs.Fallback(audit.ID)
	if !ok {
		return contract.Recommendation{}, false
	}
	return buildRecommendation(recSpec{
		id: genericStackID + "-" + audit.ID, stackID: genericStackID, audit: audit,
		title: title, summary: fmt.Sprintf("Generic Lighthouse guidance for %s.", audit.ID),
		steps: steps, items: audit.Items, source: sourceFallback,
	}), true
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
}

func buildRecommendation(spec recSpec) contract.Recommendation {
	items := topItems(spec.items)
	impact := impactFor(spec.audit, items)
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

func isOffending(audit contract.Audit) bool {
	return audit.Score != nil && *audit.Score < 1.0 && len(audit.Items) > 0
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

func impactFor(audit contract.Audit, items []contract.AuditItem) float64 {
	deficit := 1.0
	if audit.Score != nil {
		deficit = clamp01(1.0 - *audit.Score)
	}
	return contract.ComputeImpactScore(byteShare(items), timeShare(items), deficit)
}

func byteShare(items []contract.AuditItem) float64 {
	var wasted, total int64
	for _, item := range items {
		if item.WastedBytes == nil {
			continue
		}
		wasted += *item.WastedBytes
		if item.TotalBytes != nil {
			total += *item.TotalBytes
		}
	}
	if total <= 0 || wasted <= 0 {
		return 0
	}
	return clamp01(float64(wasted) / float64(total))
}

func timeShare(items []contract.AuditItem) float64 {
	var wastedMs float64
	for _, item := range items {
		if item.WastedMs != nil && *item.WastedMs > 0 {
			wastedMs += *item.WastedMs
		}
	}
	if wastedMs <= 0 {
		return 0
	}
	return clamp01(wastedMs / impactTimeCapMs)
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
