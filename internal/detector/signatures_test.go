package detector

import (
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// TestSignatureTableWellFormed guards every row against enum and confidence drift.
func TestSignatureTableWellFormed(t *testing.T) {
	validCategories := map[string]bool{"backend": true, "frontend": true, "cms": true, "edge": true, "other": true}
	validSources := map[string]bool{
		"manual_override": true, "psi_stack_pack": true, "http_header": true,
		"http_cookie": true, "html_meta": true, "dom_marker": true, "asset_url": true,
	}
	for _, sig := range signatures {
		if sig.StackID == "" || sig.Name == "" {
			t.Fatalf("signature with empty identity: %+v", sig)
		}
		if !validCategories[sig.Category] {
			t.Errorf("signature %s has invalid category %q", sig.StackID, sig.Category)
		}
		if !validSources[sig.Source] {
			t.Errorf("signature %s has invalid source %q", sig.StackID, sig.Source)
		}
	}
}

// TestConfidenceValuesInFrozenSet is the anti-drift gate from G4/D14.
func TestConfidenceValuesInFrozenSet(t *testing.T) {
	for _, sig := range signatures {
		if !contract.ValidConfidence(sig.Confidence) {
			t.Errorf("signature %s (kind=%d pattern=%q) uses confidence %v outside the frozen set %v",
				sig.StackID, sig.Kind, sig.Pattern, sig.Confidence, contract.FrozenConfidenceValues())
		}
	}
}

// TestNoDuplicateSignalRule rejects two different stacks claiming the exact same rule.
func TestNoDuplicateSignalRule(t *testing.T) {
	type identity struct {
		kind    sigKind
		key     string
		pattern string
	}
	seen := map[identity]string{}
	for _, sig := range signatures {
		id := identity{kind: sig.Kind, key: sig.Key, pattern: sig.Pattern}
		if owner, ok := seen[id]; ok && owner != sig.StackID {
			t.Errorf("signal %+v maps to both %q and %q", id, owner, sig.StackID)
		}
		seen[id] = sig.StackID
	}
}

// TestSingleSignalMatchesDeclaredStack proves each signature fires its own stack.
// A second stack is tolerated only when its pattern is a strict substring of the
// triggering pattern (a documented hierarchy such as WooCommerce => WordPress).
func TestSingleSignalMatchesDeclaredStack(t *testing.T) {
	for _, sig := range signatures {
		t.Run(sig.StackID+"/"+sig.Pattern+sig.Key, func(t *testing.T) {
			probe := probeFor(sig)
			got := Detect(Input{Probe: probe})
			if !hasStack(got, sig.StackID) {
				t.Fatalf("signature %+v did not detect stack %q; got %+v", sig, sig.StackID, got)
			}
			for _, extra := range got {
				if extra.ID == sig.StackID {
					continue
				}
				if !hierarchical(sig, extra.ID) {
					t.Errorf("signal %+v also detected unrelated stack %q", sig, extra.ID)
				}
			}
		})
	}
}

func probeFor(sig signature) *contract.ProbeData {
	probe := &contract.ProbeData{Headers: map[string]string{}, HTMLSnippet: "<html></html>"}
	switch sig.Kind {
	case sigHeader:
		probe.Headers[sig.Key] = headerSample(sig)
	case sigCookie:
		probe.CookieNames = []string{sig.Key}
	case sigMeta:
		probe.HTMLSnippet = `<meta name="generator" content="WordPress 6.7">`
	case sigAsset:
		probe.AssetURLs = []string{"https://example.com" + sig.Pattern}
	case sigDOM:
		probe.HTMLSnippet = `<div data-v-7ba5bd90></div>`
	case sigAssetCookie:
		probe.AssetURLs = []string{"https://example.com" + sig.Pattern}
		probe.CookieNames = []string{sig.NeedCookie}
	}
	return probe
}

func headerSample(sig signature) string {
	switch sig.Pattern {
	case "php/":
		return "PHP/8.2.18"
	case "express":
		return "Express"
	case "cloudflare":
		return "cloudflare"
	default:
		return "present"
	}
}

func hierarchical(trigger signature, otherID string) bool {
	for _, sig := range signatures {
		if sig.StackID != otherID || sig.Pattern == "" || trigger.Pattern == "" {
			continue
		}
		if strings.Contains(trigger.Pattern, sig.Pattern) && trigger.Pattern != sig.Pattern {
			return true
		}
	}
	return false
}

func hasStack(stacks []contract.DetectedStack, id string) bool {
	for _, stack := range stacks {
		if stack.ID == id {
			return true
		}
	}
	return false
}

var wpAssetSig = signature{Kind: sigAsset, StackID: "wordpress"}

func assertVersion(t *testing.T, got *string, want string) {
	t.Helper()
	if got == nil {
		t.Fatalf("extractVersion() = nil, want %q", want)
	}
	if *got != want {
		t.Fatalf("extractVersion() = %q, want %q", *got, want)
	}
}

func TestExtractVersionFromMetaGenerator(t *testing.T) {
	probe := &contract.ProbeData{HTMLSnippet: `<meta name="generator" content="WordPress 6.7">`}
	assertVersion(t, extractVersion(signature{Kind: sigMeta, StackID: "wordpress"}, probe), "6.7")
}

func TestExtractVersionFromGeneratorHeader(t *testing.T) {
	probe := &contract.ProbeData{
		Headers:     map[string]string{"meta-generator": "WordPress 6.7"},
		HTMLSnippet: "<html><head><title>generator is past the snippet</title></head></html>",
		AssetURLs:   []string{"https://example.com/wp-content/themes/storefront/style.css"},
	}
	assertVersion(t, extractVersion(signature{Kind: sigMeta, StackID: "wordpress"}, probe), "6.7")

	stack, ok := findStack(Detect(Input{Probe: probe}), "wordpress")
	if !ok {
		t.Fatal("wordpress not detected")
	}
	assertVersion(t, stack.Version, "6.7")
	if !contains(stack.Evidence, "meta-generator: WordPress 6.7") {
		t.Errorf("evidence = %v, want the meta-generator header source", stack.Evidence)
	}
	for _, evidence := range stack.Evidence {
		if strings.Contains(evidence, "?ver=") {
			t.Errorf("evidence = %v, want header source, not an asset", stack.Evidence)
		}
	}
}

func TestExtractVersionFromCoreAssetVer(t *testing.T) {
	probe := &contract.ProbeData{AssetURLs: []string{
		"https://example.com/wp-includes/css/dashicons.min.css?ver=6.7",
	}}
	assertVersion(t, extractVersion(wpAssetSig, probe), "6.7")
}

func TestExtractVersionFromThemeAssetVer(t *testing.T) {
	probe := &contract.ProbeData{AssetURLs: []string{
		"https://example.com/wp-content/themes/storefront/style.css?ver=6.7",
	}}
	assertVersion(t, extractVersion(wpAssetSig, probe), "6.7")
}

func TestExtractVersionIgnoresPluginVer(t *testing.T) {
	probe := &contract.ProbeData{AssetURLs: []string{
		"https://example.com/wp-content/plugins/woocommerce/a.css?ver=8.4.0",
	}}
	if got := extractVersion(wpAssetSig, probe); got != nil {
		t.Fatalf("extractVersion() = %q, want nil for a plugin asset", *got)
	}
}

func TestExtractVersionRejectsImplausibleCoreVer(t *testing.T) {
	probe := &contract.ProbeData{AssetURLs: []string{
		"https://example.com/wp-includes/js/hoverIntent.min.js?ver=1.12.4",
	}}
	if got := extractVersion(wpAssetSig, probe); got != nil {
		t.Fatalf("extractVersion() = %q, want nil for an implausible core version", *got)
	}
}

func TestExtractVersionPrefersHighestCoreVer(t *testing.T) {
	probe := &contract.ProbeData{AssetURLs: []string{
		"https://example.com/wp-includes/css/a.css?ver=6.6",
		"https://example.com/wp-includes/css/b.css?ver=6.7",
	}}
	assertVersion(t, extractVersion(wpAssetSig, probe), "6.7")
}
