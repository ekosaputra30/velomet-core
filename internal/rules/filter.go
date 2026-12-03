package rules

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

const (
	headerCFCacheStatus = "cf-cache-status"
	headerLiteSpeed     = "x-litespeed-cache"
)

// edgeConflictRuleIDs lists the preset rules carrying edgeConflictSuppress: true.
// The frozen Recommendation contract has no field for that flag and filter.go
// must not import internal/packs, so the guard keeps this registry here.
// TestEdgeConflictRegistryMatchesPresets proves it never drifts from the presets.
var edgeConflictRuleIDs = map[string]bool{
	"wp-page-cache-plugin": true,
}

// filterThirdParty suppresses framework-specific advice when most wasted bytes
// come from third-party domains, replacing it with a recommendation aimed at
// that overhead. Unknown entities are treated as first-party.
func filterThirdParty(recs []contract.Recommendation, entities []contract.RawEntity) ([]contract.Recommendation, []string) {
	if len(recs) == 0 {
		return recs, nil
	}
	out := make([]contract.Recommendation, 0, len(recs))
	warnings := []string{}
	for _, rec := range recs {
		share := thirdPartyByteShare(rec.OffendingItems, entities)
		if !isFrameworkSource(rec.Source) || share <= contract.ThirdPartyMajority {
			out = append(out, rec)
			continue
		}
		replacement := thirdPartyReplacement(rec, entities, share)
		out = append(out, replacement)
		warnings = append(warnings, fmt.Sprintf(
			"third-party filter: %.0f%% of wasted bytes are third-party; suppressed %q in favour of %q",
			share*100, rec.ID, replacement.ID))
	}
	return out, warnings
}

// edgeConflictGuard suppresses double-caching advice when the prober observed an
// edge cache header. It reports every detected signal in a single warning.
func edgeConflictGuard(recs []contract.Recommendation, probe *contract.ProbeData) ([]contract.Recommendation, []string) {
	if probe == nil || len(recs) == 0 {
		return recs, nil
	}
	signals := edgeSignals(probe.Headers)
	if len(signals) == 0 {
		return recs, nil
	}
	out := make([]contract.Recommendation, 0, len(recs))
	suppressed := []string{}
	for _, rec := range recs {
		if edgeConflictRuleIDs[rec.ID] {
			suppressed = append(suppressed, rec.ID)
			continue
		}
		out = append(out, rec)
	}
	if len(suppressed) == 0 {
		return recs, nil
	}
	sort.Strings(suppressed)
	warning := fmt.Sprintf(
		"edge conflict guard: %s header present; suppressed %d double-caching recommendation(s): %s",
		strings.Join(signals, " and "), len(suppressed), strings.Join(suppressed, ", "))
	return out, []string{warning}
}

func isFrameworkSource(source string) bool {
	return source == sourceCustomPreset || source == sourceStackPack
}

func thirdPartyByteShare(items []contract.AuditItem, entities []contract.RawEntity) float64 {
	var total, third int64
	for _, item := range items {
		if item.WastedBytes == nil {
			continue
		}
		total += *item.WastedBytes
		if isThirdPartyItem(item, entities) {
			third += *item.WastedBytes
		}
	}
	if total <= 0 {
		return 0
	}
	return float64(third) / float64(total)
}

func thirdPartyTimeShare(items []contract.AuditItem, entities []contract.RawEntity) float64 {
	var total, third float64
	for _, item := range items {
		if item.WastedMs == nil || *item.WastedMs <= 0 {
			continue
		}
		total += *item.WastedMs
		if isThirdPartyItem(item, entities) {
			third += *item.WastedMs
		}
	}
	if total <= 0 {
		return 0
	}
	return clamp01(third / total)
}

func isThirdPartyItem(item contract.AuditItem, entities []contract.RawEntity) bool {
	if host := urlHost(item.URL); host != "" {
		if third, ok := entityThirdParty(host, entities); ok {
			return third
		}
	}
	if item.IsThirdParty != nil {
		return *item.IsThirdParty
	}
	return false
}

func urlHost(raw *string) string {
	if raw == nil || *raw == "" {
		return ""
	}
	parsed, err := url.Parse(*raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

func entityThirdParty(host string, entities []contract.RawEntity) (bool, bool) {
	for _, entity := range entities {
		if entityMatchesHost(entity, host) {
			return !entity.IsFirstParty, true
		}
	}
	return false, false
}

func entityMatchesHost(entity contract.RawEntity, host string) bool {
	for _, domain := range entity.Domains {
		normalized := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "*."))
		if normalized == "" {
			continue
		}
		if host == normalized || strings.HasSuffix(host, "."+normalized) {
			return true
		}
	}
	return false
}

func thirdPartyReplacement(rec contract.Recommendation, entities []contract.RawEntity, byteShare float64) contract.Recommendation {
	items := make([]contract.AuditItem, 0, len(rec.OffendingItems))
	for _, item := range rec.OffendingItems {
		if isThirdPartyItem(item, entities) {
			items = append(items, item)
		}
	}
	timeShare := thirdPartyTimeShare(rec.OffendingItems, entities)
	impact := contract.ComputeImpactScore(byteShare, timeShare, 1.0)
	return contract.Recommendation{
		ID:             fmt.Sprintf("third-party-%s-%s", rec.StackID, rec.AuditID),
		StackID:        rec.StackID,
		AuditID:        rec.AuditID,
		Priority:       contract.PriorityForImpact(impact),
		ImpactScore:    impact,
		Title:          "Reduce third-party overhead for " + rec.AuditID,
		Summary:        fmt.Sprintf("Third-party domains account for %.0f%% of wasted bytes in this audit; fix them before refactoring the framework.", byteShare*100),
		RecipeSteps:    thirdPartySteps(),
		OffendingItems: items,
		Source:         sourceFallback,
	}
}

func thirdPartySteps() []string {
	return []string{
		"Identify the third-party scripts listed in the offending items.",
		"Defer or remove third-party scripts that the initial view does not need.",
		"Verify the audit score improves after the change.",
	}
}

func edgeSignals(headers map[string]string) []string {
	found := map[string]bool{}
	for key := range headers {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case headerCFCacheStatus:
			found[headerCFCacheStatus] = true
		case headerLiteSpeed:
			found[headerLiteSpeed] = true
		}
	}
	signals := make([]string, 0, len(found))
	for signal := range found {
		signals = append(signals, signal)
	}
	sort.Strings(signals)
	return signals
}
