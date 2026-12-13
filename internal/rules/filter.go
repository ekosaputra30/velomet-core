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

// edgeConflictAuditIDs lists the audits whose advice conflicts with an edge
// cache, so every tier producing that advice (generic, stack pack, preset) is
// suppressed. The rule-ID set stays as the secondary condition.
var edgeConflictAuditIDs = map[string]bool{
	"uses-long-cache-ttl": true,
}

// filterThirdParty suppresses advice when most wasted bytes or time come from
// third-party domains, replacing it with a recommendation aimed at that
// overhead. It applies to every source, including lh_pack_fallback.
func filterThirdParty(recs []contract.Recommendation, entities []contract.RawEntity,
	pageHost string) ([]contract.Recommendation, []string) {
	if len(recs) == 0 {
		return recs, nil
	}
	out := make([]contract.Recommendation, 0, len(recs))
	warnings := []string{}
	for _, rec := range recs {
		share := thirdPartyByteShare(rec.OffendingItems, entities, pageHost)
		if share <= contract.ThirdPartyMajority {
			out = append(out, rec)
			continue
		}
		replacement := thirdPartyReplacement(rec, entities, pageHost, share)
		out = append(out, replacement)
		warnings = append(warnings, fmt.Sprintf(
			"third-party filter: %.0f%% of wasted bytes are third-party; suppressed %q in favour of %q",
			share*100, rec.ID, replacement.ID))
	}
	return out, warnings
}

// edgeConflictGuard suppresses double-caching advice when the prober observed an
// edge cache header. It reports every suppressed ID in one sorted warning.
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
		if edgeConflictRuleIDs[rec.ID] || edgeConflictAuditIDs[rec.AuditID] {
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

// itemWeight is the share denominator: wasted bytes when known, else total
// bytes. Never both, which would double-count and can exceed 1.0.
func itemWeight(item contract.AuditItem) int64 {
	if item.WastedBytes != nil && *item.WastedBytes > 0 {
		return *item.WastedBytes
	}
	if item.TotalBytes != nil && *item.TotalBytes > 0 {
		return *item.TotalBytes
	}
	return 0
}

func thirdPartyByteShare(items []contract.AuditItem, entities []contract.RawEntity, pageHost string) float64 {
	var total, third int64
	for _, item := range items {
		weight := itemWeight(item)
		if weight <= 0 {
			continue
		}
		total += weight
		if isThirdPartyItem(item, entities, pageHost) {
			third += weight
		}
	}
	if total <= 0 {
		return 0
	}
	return float64(third) / float64(total)
}

func thirdPartyTimeShare(items []contract.AuditItem, entities []contract.RawEntity, pageHost string) float64 {
	var total, third float64
	for _, item := range items {
		if item.WastedMs == nil || *item.WastedMs <= 0 {
			continue
		}
		total += *item.WastedMs
		if isThirdPartyItem(item, entities, pageHost) {
			third += *item.WastedMs
		}
	}
	if total <= 0 {
		return 0
	}
	return clamp01(third / total)
}

// isThirdPartyItem resolves the tri-state flag: the entity table first, then
// PSI's per-item flag, then the page-host comparison. An empty pageHost keeps
// the legacy behaviour (unknown hosts are first-party).
func isThirdPartyItem(item contract.AuditItem, entities []contract.RawEntity, pageHost string) bool {
	host := urlHost(item.URL)
	if host != "" {
		if third, ok := entityThirdParty(host, entities); ok {
			return third
		}
	}
	if item.IsThirdParty != nil {
		return *item.IsThirdParty
	}
	return host != "" && pageHost != "" && !sameSite(host, pageHost)
}

// sameSite reports whether two hosts belong to the same site by suffix. This is
// deliberately not a public-suffix implementation; the guard only suppresses
// above 50% and always warns, so a misclassification stays visible.
func sameSite(host, pageHost string) bool {
	if host == "" || pageHost == "" {
		return false
	}
	return host == pageHost ||
		strings.HasSuffix(host, "."+pageHost) ||
		strings.HasSuffix(pageHost, "."+host)
}

// pageHostOf extracts the lower-cased host from a page URL, empty when unknown.
func pageHostOf(pageURL string) string {
	return urlHost(&pageURL)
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

func thirdPartyReplacement(rec contract.Recommendation, entities []contract.RawEntity,
	pageHost string, byteShare float64) contract.Recommendation {
	items := make([]contract.AuditItem, 0, len(rec.OffendingItems))
	for _, item := range rec.OffendingItems {
		if isThirdPartyItem(item, entities, pageHost) {
			items = append(items, item)
		}
	}
	timeShare := thirdPartyTimeShare(rec.OffendingItems, entities, pageHost)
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
