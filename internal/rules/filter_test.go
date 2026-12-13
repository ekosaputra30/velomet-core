package rules

import (
	"math"
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/packs"
)

func int64Ptr(v int64) *int64 { return &v }
func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func auditItem(rawURL string, wastedBytes int64, third *bool) contract.AuditItem {
	return contract.AuditItem{
		URL:          strPtr(rawURL),
		WastedBytes:  int64Ptr(wastedBytes),
		IsThirdParty: third,
	}
}

// totalItem builds a totalBytes-only item, the shape total-byte-weight emits.
func totalItem(rawURL string, totalBytes int64, third *bool) contract.AuditItem {
	return contract.AuditItem{
		URL:          strPtr(rawURL),
		TotalBytes:   int64Ptr(totalBytes),
		IsThirdParty: third,
	}
}

func frameworkRec(id, stackID, auditID, source string, items ...contract.AuditItem) contract.Recommendation {
	return contract.Recommendation{
		ID:             id,
		StackID:        stackID,
		AuditID:        auditID,
		Priority:       contract.PriorityHigh,
		ImpactScore:    70,
		Title:          "framework advice",
		Summary:        "framework summary",
		RecipeSteps:    []string{"Identify the offending resource."},
		OffendingItems: items,
		Source:         source,
	}
}

func hasRecID(recs []contract.Recommendation, id string) bool {
	for _, rec := range recs {
		if rec.ID == id {
			return true
		}
	}
	return false
}

func TestThirdParty80Pct(t *testing.T) {
	entities := []contract.RawEntity{
		{Name: "Google Tag Manager", IsFirstParty: false, Domains: []string{"googletagmanager.com"}},
	}
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		auditItem("https://example.com/_next/static/chunks/app.js", 2000, nil),
		auditItem("https://www.googletagmanager.com/gtag/js", 8000, nil),
	)

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities, "")
	if len(got) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(got))
	}
	if got[0].ID == rec.ID {
		t.Errorf("framework recommendation %q was not suppressed", rec.ID)
	}
	if got[0].Source != sourceFallback {
		t.Errorf("replacement source = %q, want %q", got[0].Source, sourceFallback)
	}
	if got[0].AuditID != rec.AuditID {
		t.Errorf("replacement auditId = %q, want %q", got[0].AuditID, rec.AuditID)
	}
	if len(got[0].OffendingItems) != 1 {
		t.Fatalf("replacement keeps %d items, want only the third-party item", len(got[0].OffendingItems))
	}
	if url := got[0].OffendingItems[0].URL; url == nil || !strings.Contains(*url, "googletagmanager.com") {
		t.Errorf("replacement offending item = %v, want the GTM script", url)
	}
	if len(warnings) == 0 {
		t.Fatal("expected a third-party suppression warning")
	}
	if !strings.Contains(warnings[0], "third-party") {
		t.Errorf("warning %q does not explain third-party suppression", warnings[0])
	}
}

func TestFirstParty90Pct(t *testing.T) {
	entities := []contract.RawEntity{
		{Name: "Example", IsFirstParty: true, Domains: []string{"example.com"}},
		{Name: "Google Tag Manager", IsFirstParty: false, Domains: []string{"googletagmanager.com"}},
	}
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		auditItem("https://example.com/_next/static/chunks/app.js", 9000, nil),
		auditItem("https://www.googletagmanager.com/gtag/js", 1000, nil),
	)

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities, "")
	if len(got) != 1 || got[0].ID != rec.ID {
		t.Fatalf("first-party majority must retain the framework recommendation, got %+v", got)
	}
	if got[0].Source != sourceCustomPreset {
		t.Errorf("source = %q, want %q", got[0].Source, sourceCustomPreset)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

func TestExactFiftyFifty(t *testing.T) {
	entities := []contract.RawEntity{
		{Name: "Example", IsFirstParty: true, Domains: []string{"example.com"}},
		{Name: "Google Tag Manager", IsFirstParty: false, Domains: []string{"googletagmanager.com"}},
	}
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		auditItem("https://example.com/app.js", 5000, nil),
		auditItem("https://www.googletagmanager.com/gtag/js", 5000, nil),
	)

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities, "")
	if len(got) != 1 || got[0].ID != rec.ID {
		t.Fatalf("exactly 50/50 must be retained (threshold is strictly > 0.50), got %+v", got)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

func TestFiftyOneSuppressed(t *testing.T) {
	rec := frameworkRec("vue-unused-javascript", "vue", "unused-javascript", sourceStackPack,
		auditItem("https://example.com/assets/app.js", 4900, boolPtr(false)),
		auditItem("https://cdn.thirdparty.test/tracker.js", 5100, boolPtr(true)),
	)

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, nil, "")
	if len(got) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(got))
	}
	if got[0].ID == rec.ID {
		t.Error("51% third-party share must suppress framework advice")
	}
	if got[0].Source != sourceFallback {
		t.Errorf("replacement source = %q, want %q", got[0].Source, sourceFallback)
	}
	if len(warnings) == 0 {
		t.Error("expected a suppression warning")
	}
}

func TestUnknownEntity(t *testing.T) {
	entities := []contract.RawEntity{
		{Name: "Google Tag Manager", IsFirstParty: false, Domains: []string{"googletagmanager.com"}},
	}
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		auditItem("https://unknown.example/app.js", 9000, nil),
		auditItem("https://www.googletagmanager.com/gtag/js", 1000, nil),
	)

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities, "")
	if len(got) != 1 || got[0].ID != rec.ID {
		t.Fatalf("unknown entity must count as first-party and retain advice, got %+v", got)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

func TestEdgeConflict(t *testing.T) {
	recs := func() []contract.Recommendation {
		return []contract.Recommendation{
			frameworkRec("wp-page-cache-plugin", "wordpress", "uses-long-cache-ttl", sourceCustomPreset),
			frameworkRec("wp-modern-image-formats", "wordpress", "modern-image-formats", sourceCustomPreset),
		}
	}

	tests := []struct {
		name           string
		headers        map[string]string
		wantSuppressed bool
	}{
		{"cloudflare_hit", map[string]string{"CF-Cache-Status": "HIT"}, true},
		{"cloudflare_miss", map[string]string{"cf-cache-status": "MISS"}, true},
		{"cloudflare_dynamic", map[string]string{"Cf-Cache-Status": "DYNAMIC"}, true},
		{"litespeed", map[string]string{"X-LiteSpeed-Cache": "hit"}, true},
		{"both", map[string]string{"CF-Cache-Status": "HIT", "X-LiteSpeed-Cache": "hit"}, true},
		{"none", map[string]string{"Server": "nginx"}, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, warnings := edgeConflictGuard(recs(), &contract.ProbeData{Headers: tc.headers})
			suppressed := !hasRecID(got, "wp-page-cache-plugin")
			if suppressed != tc.wantSuppressed {
				t.Errorf("wp-page-cache-plugin suppressed = %v, want %v", suppressed, tc.wantSuppressed)
			}
			if !hasRecID(got, "wp-modern-image-formats") {
				t.Error("unrelated recommendation must never be suppressed")
			}
			if tc.wantSuppressed && len(warnings) == 0 {
				t.Error("expected an edge conflict warning")
			}
			if !tc.wantSuppressed && len(warnings) != 0 {
				t.Errorf("unexpected warnings: %v", warnings)
			}
		})
	}
}

func TestEdgeGuardAddsWarning(t *testing.T) {
	recs := []contract.Recommendation{
		frameworkRec("wp-page-cache-plugin", "wordpress", "uses-long-cache-ttl", sourceCustomPreset),
	}
	got, warnings := edgeConflictGuard(recs, &contract.ProbeData{
		Headers: map[string]string{"CF-Cache-Status": "HIT"},
	})
	if len(got) != 0 {
		t.Fatalf("got %d recommendations, want all suppressed", len(got))
	}
	if len(warnings) != 1 {
		t.Fatalf("got %d warnings, want 1: %v", len(warnings), warnings)
	}
	if !strings.Contains(warnings[0], "cf-cache-status") || !strings.Contains(warnings[0], "suppressed") {
		t.Errorf("warning %q does not explain the edge conflict", warnings[0])
	}
}

func TestEdgeGuardNilProbe(t *testing.T) {
	recs := []contract.Recommendation{
		frameworkRec("wp-page-cache-plugin", "wordpress", "uses-long-cache-ttl", sourceCustomPreset),
	}
	got, warnings := edgeConflictGuard(recs, nil)
	if len(got) != 1 || got[0].ID != "wp-page-cache-plugin" {
		t.Fatalf("nil probe must not suppress anything, got %+v", got)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

// TestEdgeConflictRegistryMatchesPresets keeps the frozen-signature guard in
// sync with the embedded presets: every rule flagged edgeConflictSuppress must
// be recognised by edgeConflictGuard, and no stale ID may linger.
func TestEdgeConflictRegistryMatchesPresets(t *testing.T) {
	declared := map[string]bool{}
	for _, id := range []string{"wordpress", "nextjs", "vue", "laravel"} {
		preset, err := packs.LoadPreset(id)
		if err != nil {
			t.Fatalf("LoadPreset(%q): %v", id, err)
		}
		for _, rule := range preset.Rules {
			if !rule.EdgeConflictSuppress {
				continue
			}
			declared[rule.ID] = true
			if !edgeConflictRuleIDs[rule.ID] {
				t.Errorf("rule %q declares edgeConflictSuppress but the guard does not know it", rule.ID)
			}
		}
	}
	for id := range edgeConflictRuleIDs {
		if !declared[id] {
			t.Errorf("guard lists %q but no preset rule declares edgeConflictSuppress", id)
		}
	}
}

// TestFallbackNeverFiltered is obsolete: decision 1 removed the source
// exemption. TestFilterAppliesToFallbackSource and TestFallbackRecIsFiltered
// guard the new contract.

func TestNoWastedBytesRetained(t *testing.T) {
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		auditItem("https://example.com/app.js", 0, nil),
		auditItem("https://cdn.thirdparty.test/tracker.js", 0, boolPtr(true)),
	)
	got, _ := filterThirdParty([]contract.Recommendation{rec}, nil, "")
	if len(got) != 1 || got[0].ID != rec.ID {
		t.Fatalf("zero wasted bytes must not trigger the filter, got %+v", got)
	}
}

func TestEntityDomainMatching(t *testing.T) {
	entities := []contract.RawEntity{
		{Name: "Wildcard", IsFirstParty: false, Domains: []string{"*.thirdparty.test"}},
	}
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		auditItem("https://deep.cdn.thirdparty.test/tracker.js", 9000, nil),
		auditItem("https://example.com/app.js", 1000, nil),
	)
	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities, "")
	if len(got) != 1 || got[0].ID == rec.ID {
		t.Fatalf("wildcard entity domain must classify the host as third-party, got %+v", got)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "90%") {
		t.Errorf("warnings = %v, want a 90%% third-party warning", warnings)
	}
}

func TestUnparseableURLFallsBackToFlag(t *testing.T) {
	rec := frameworkRec("vue-unused-javascript", "vue", "unused-javascript", sourceCustomPreset,
		auditItem("://not-a-url", 1000, nil),
		auditItem("https://cdn.thirdparty.test/tracker.js", 9000, boolPtr(true)),
	)
	got, _ := filterThirdParty([]contract.Recommendation{rec}, nil, "")
	if len(got) != 1 || got[0].ID == rec.ID {
		t.Fatalf("unparseable URL must defer to IsThirdParty, got %+v", got)
	}
}

func TestReplacementTimeShare(t *testing.T) {
	thirdParty := auditItem("https://cdn.thirdparty.test/tracker.js", 9000, boolPtr(true))
	thirdParty.WastedMs = f64Ptr(1500)
	firstParty := auditItem("https://example.com/app.js", 1000, boolPtr(false))
	firstParty.WastedMs = f64Ptr(500)
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		firstParty, thirdParty)
	got, _ := filterThirdParty([]contract.Recommendation{rec}, nil, "")
	if len(got) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(got))
	}
	// 40*0.9 + 40*0.75 + 20*1.0 = 36 + 30 + 20 = 86.
	if math.Abs(got[0].ImpactScore-86) > 1e-9 {
		t.Errorf("replacement impactScore = %v, want 86", got[0].ImpactScore)
	}
	if got[0].Priority != contract.PriorityCritical {
		t.Errorf("priority = %q, want %q", got[0].Priority, contract.PriorityCritical)
	}
}

// TestFallbackRecIsFiltered proves decision 1: the lh_pack_fallback source is no
// longer exempt, so a majority third-party audit is replaced with neutral advice.
func TestFallbackRecIsFiltered(t *testing.T) {
	rec := frameworkRec("generic-total-byte-weight", genericStackID, "total-byte-weight", sourceFallback,
		totalItem("https://www.googletagmanager.com/gtm.js", 200000, boolPtr(true)),
		totalItem("https://example.com/app.css", 79000, boolPtr(false)),
	)
	got, warnings := filterThirdParty([]contract.Recommendation{rec}, nil, "https://example.com")
	if len(got) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(got))
	}
	if got[0].ID != "third-party-generic-total-byte-weight" {
		t.Fatalf("replacement id = %q, want third-party-generic-total-byte-weight", got[0].ID)
	}
	if got[0].Source != sourceFallback {
		t.Errorf("replacement source = %q, want %q", got[0].Source, sourceFallback)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "third-party filter") {
		t.Errorf("warnings = %v, want one third-party filter warning", warnings)
	}
}

// TestFilterAppliesToFallbackSource proves the removed exemption does not
// over-fire: a fallback recommendation with no third-party items is kept as-is.
func TestFilterAppliesToFallbackSource(t *testing.T) {
	rec := frameworkRec("generic-unused-css-rules", genericStackID, "unused-css-rules", sourceFallback,
		totalItem("https://example.com/app.css", 79000, boolPtr(false)),
	)
	got, warnings := filterThirdParty([]contract.Recommendation{rec}, nil, "https://example.com")
	if len(got) != 1 || got[0].ID != rec.ID {
		t.Fatalf("fallback with zero third-party share must be kept, got %+v", got)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

// TestTotalBytesOnlyAuditComputesShare proves decision 2: the share denominator
// falls back to totalBytes when wastedBytes is absent.
func TestTotalBytesOnlyAuditComputesShare(t *testing.T) {
	rec := frameworkRec("nextjs-total", "nextjs", "total-byte-weight", sourceCustomPreset,
		totalItem("https://www.googletagmanager.com/gtm.js", 200000, boolPtr(true)),
		totalItem("https://example.com/app.css", 79000, boolPtr(false)),
	)
	share := thirdPartyByteShare(rec.OffendingItems, nil, "https://example.com")
	if math.Abs(share-0.7168458781362007) > 1e-9 {
		t.Fatalf("thirdPartyByteShare = %v, want ~0.717", share)
	}
	if got := itemWeight(contract.AuditItem{}); got != 0 {
		t.Errorf("itemWeight(zero item) = %d, want 0", got)
	}
}

// TestUnknownHostComparedToPageHost proves decision 3: no entity verdict and no
// per-item flag classifies an unknown host against the audited page host.
func TestUnknownHostComparedToPageHost(t *testing.T) {
	item := totalItem("https://www.googletagmanager.com/gtm.js", 200000, nil)
	if !isThirdPartyItem(item, nil, "onelifeadventures.com") {
		t.Fatal("unknown host www.googletagmanager.com must be third-party against onelifeadventures.com")
	}
}

func TestSameHostStaysFirstParty(t *testing.T) {
	item := totalItem("https://www.onelifeadventures.com/app.js", 200000, nil)
	if isThirdPartyItem(item, nil, "onelifeadventures.com") {
		t.Fatal("subdomain of the page host must stay first-party")
	}
}

func TestEmptyPageURLKeepsLegacyBehaviour(t *testing.T) {
	item := totalItem("https://www.googletagmanager.com/gtm.js", 200000, nil)
	if isThirdPartyItem(item, nil, "") {
		t.Fatal("empty page host must reproduce the legacy unknown => first-party behaviour")
	}
}

func TestSameSiteSuffixMatches(t *testing.T) {
	cases := []struct {
		name     string
		host     string
		pageHost string
		want     bool
	}{
		{"exact", "example.com", "example.com", true},
		{"child", "www.example.com", "example.com", true},
		{"parent", "example.com", "www.example.com", true},
		{"sibling", "cdn.example.com", "www.example.com", false},
		{"different_registrable", "evil.co.uk", "example.co.uk", false},
		{"empty_host", "", "example.com", false},
		{"empty_page", "example.com", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameSite(tc.host, tc.pageHost); got != tc.want {
				t.Errorf("sameSite(%q, %q) = %v, want %v", tc.host, tc.pageHost, got, tc.want)
			}
		})
	}
}

// TestEdgeGuardSuppressesByAuditID proves decision 5: every cache advice is
// suppressed by audit ID regardless of tier, with one sorted warning.
func TestEdgeGuardSuppressesByAuditID(t *testing.T) {
	recs := []contract.Recommendation{
		frameworkRec("generic-uses-long-cache-ttl", genericStackID, "uses-long-cache-ttl", sourceFallback),
		frameworkRec("psi-wordpress-uses-long-cache-ttl", "wordpress", "uses-long-cache-ttl", sourceStackPack),
		frameworkRec("wp-page-cache-plugin", "wordpress", "uses-long-cache-ttl", sourceCustomPreset),
	}
	got, warnings := edgeConflictGuard(recs, &contract.ProbeData{
		Headers: map[string]string{"CF-Cache-Status": "HIT"},
	})
	if len(got) != 0 {
		t.Fatalf("got %d recommendations, want all cache advice suppressed: %+v", len(got), got)
	}
	if len(warnings) != 1 {
		t.Fatalf("got %d warnings, want exactly 1: %v", len(warnings), warnings)
	}
	want := []string{"generic-uses-long-cache-ttl", "psi-wordpress-uses-long-cache-ttl", "wp-page-cache-plugin"}
	last := -1
	for _, id := range want {
		idx := strings.Index(warnings[0], id)
		if idx < 0 {
			t.Fatalf("warning %q does not list %q", warnings[0], id)
		}
		if idx < last {
			t.Fatalf("warning IDs are not sorted: %q", warnings[0])
		}
		last = idx
	}
}

func TestEdgeGuardKeepsUnrelatedRecs(t *testing.T) {
	recs := []contract.Recommendation{
		frameworkRec("generic-uses-long-cache-ttl", genericStackID, "uses-long-cache-ttl", sourceFallback),
		frameworkRec("generic-unused-css-rules", genericStackID, "unused-css-rules", sourceFallback),
	}
	got, warnings := edgeConflictGuard(recs, &contract.ProbeData{
		Headers: map[string]string{"cf-cache-status": "HIT"},
	})
	if len(got) != 1 || got[0].AuditID != "unused-css-rules" {
		t.Fatalf("unrelated recommendation must survive, got %+v", got)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "generic-uses-long-cache-ttl") {
		t.Fatalf("warnings = %v, want one warning listing the cache recommendation", warnings)
	}
}

// TestThirdPartyGuardNeverSuppressesBelowThreshold pins the strict > 0.50 rule.
func TestThirdPartyGuardNeverSuppressesBelowThreshold(t *testing.T) {
	rec := frameworkRec("generic-total-byte-weight", genericStackID, "total-byte-weight", sourceFallback,
		totalItem("https://cdn.thirdparty.test/a.js", 5000, boolPtr(true)),
		totalItem("https://example.com/a.css", 5000, boolPtr(false)),
	)
	got, warnings := filterThirdParty([]contract.Recommendation{rec}, nil, "https://example.com")
	if len(got) != 1 || got[0].ID != rec.ID {
		t.Fatalf("share == 0.50 must keep the original recommendation, got %+v", got)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

// TestPresetRecHasNoThirdPartyItems proves a custom_preset recommendation never
// carries a third-party item once the guard replaces it.
func TestPresetRecHasNoThirdPartyItems(t *testing.T) {
	entities := []contract.RawEntity{
		{Name: "Google Tag Manager", IsFirstParty: false, Domains: []string{"googletagmanager.com"}},
	}
	rec := frameworkRec("wp-split-plugin-css", "wordpress", "unused-css-rules", sourceCustomPreset,
		auditItem("https://example.com/wp-content/plugins/woo/style.css", 1000, boolPtr(false)),
		auditItem("https://www.googletagmanager.com/gtm.js", 9000, boolPtr(true)),
	)
	got, _ := filterThirdParty([]contract.Recommendation{rec}, entities, "https://example.com")
	if len(got) != 1 {
		t.Fatalf("got %d recommendations, want 1", len(got))
	}
	if got[0].Source == sourceCustomPreset {
		t.Fatalf("source = %q, want the third-party replacement", got[0].Source)
	}
	for _, out := range got {
		if out.Source != sourceCustomPreset {
			continue
		}
		for _, item := range out.OffendingItems {
			if urlHost(item.URL) == "www.googletagmanager.com" {
				t.Errorf("custom_preset recommendation %q still contains a third-party item", out.ID)
			}
		}
	}
}
