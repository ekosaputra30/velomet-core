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

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities)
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

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities)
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

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities)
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

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, nil)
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

	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities)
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

func TestFallbackNeverFiltered(t *testing.T) {
	rec := frameworkRec("generic-unused-javascript", genericStackID, "unused-javascript", sourceFallback,
		auditItem("https://example.com/app.js", 1000, nil),
		auditItem("https://cdn.thirdparty.test/tracker.js", 9000, boolPtr(true)),
	)
	got, warnings := filterThirdParty([]contract.Recommendation{rec}, nil)
	if len(got) != 1 || got[0].ID != rec.ID {
		t.Fatalf("lh_pack_fallback advice must never be suppressed, got %+v", got)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
}

func TestNoWastedBytesRetained(t *testing.T) {
	rec := frameworkRec("nextjs-unused-javascript", "nextjs", "unused-javascript", sourceCustomPreset,
		auditItem("https://example.com/app.js", 0, nil),
		auditItem("https://cdn.thirdparty.test/tracker.js", 0, boolPtr(true)),
	)
	got, _ := filterThirdParty([]contract.Recommendation{rec}, nil)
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
	got, warnings := filterThirdParty([]contract.Recommendation{rec}, entities)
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
	got, _ := filterThirdParty([]contract.Recommendation{rec}, nil)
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
	got, _ := filterThirdParty([]contract.Recommendation{rec}, nil)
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
