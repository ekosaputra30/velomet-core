package detector

import (
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// sigKind identifies how a signature is matched against probe signals.
type sigKind int

const (
	sigHeader sigKind = iota
	sigCookie
	sigMeta
	sigAsset
	sigDOM
	sigAssetCookie
)

// signature is one row of the detector signal table (phase-03 §2).
// Confidence is per-signal and MUST stay inside the frozen set in constants.go.
type signature struct {
	StackID    string
	Name       string
	Category   string
	Source     string
	Confidence float64
	Kind       sigKind
	Key        string // header name or cookie name
	Pattern    string // lower-cased substring to match
	NeedCookie string // only for sigAssetCookie
}

// signatures is the ordered signal table. Order is deterministic and is used
// as the evidence tie-breaker when two signals share the same confidence.
var signatures = []signature{
	{StackID: "php", Name: "PHP", Category: "backend", Source: "http_header", Confidence: contract.ConfidenceExplicitStrong, Kind: sigHeader, Key: "x-powered-by", Pattern: "php/"},
	{StackID: "express", Name: "Express", Category: "backend", Source: "http_header", Confidence: contract.ConfidenceStrongSecondary, Kind: sigHeader, Key: "x-powered-by", Pattern: "express"},
	{StackID: "wordpress", Name: "WordPress", Category: "cms", Source: "html_meta", Confidence: contract.ConfidenceExplicitStrong, Kind: sigMeta, Pattern: "wordpress"},
	{StackID: "wordpress", Name: "WordPress", Category: "cms", Source: "asset_url", Confidence: contract.ConfidenceStrongMarker, Kind: sigAsset, Pattern: "/wp-content/"},
	{StackID: "wordpress", Name: "WordPress", Category: "cms", Source: "asset_url", Confidence: contract.ConfidenceStrongMarker, Kind: sigAsset, Pattern: "/wp-includes/"},
	{StackID: "woocommerce", Name: "WooCommerce", Category: "other", Source: "asset_url", Confidence: contract.ConfidenceStrongMarker, Kind: sigAsset, Pattern: "/wp-content/plugins/woocommerce"},
	{StackID: "php", Name: "PHP", Category: "backend", Source: "http_cookie", Confidence: contract.ConfidenceGenericAsset, Kind: sigCookie, Key: "phpsessid"},
	{StackID: "codeigniter", Name: "CodeIgniter", Category: "backend", Source: "http_cookie", Confidence: contract.ConfidenceGenericAsset, Kind: sigCookie, Key: "ci_session"},
	{StackID: "laravel", Name: "Laravel", Category: "backend", Source: "http_cookie", Confidence: contract.ConfidenceGenericAsset, Kind: sigCookie, Key: "laravel_session"},
	{StackID: "nextjs", Name: "Next.js", Category: "frontend", Source: "asset_url", Confidence: contract.ConfidenceExplicitStrong, Kind: sigAsset, Pattern: "/_next/static/"},
	{StackID: "vue", Name: "Vue.js", Category: "frontend", Source: "asset_url", Confidence: contract.ConfidenceStrongMarker, Kind: sigDOM, Pattern: "data-v-"},
	{StackID: "astro", Name: "Astro", Category: "frontend", Source: "asset_url", Confidence: contract.ConfidenceStrongMarker, Kind: sigAsset, Pattern: "/_astro/"},
	{StackID: "laravel", Name: "Laravel", Category: "backend", Source: "asset_url", Confidence: contract.ConfidenceStrongSecondary, Kind: sigAssetCookie, Pattern: "/build/assets/", NeedCookie: "laravel_session"},
	{StackID: "cloudflare", Name: "Cloudflare", Category: "edge", Source: "http_header", Confidence: contract.ConfidenceExplicitStrong, Kind: sigHeader, Key: "server", Pattern: "cloudflare"},
	{StackID: "cloudflare", Name: "Cloudflare", Category: "edge", Source: "http_header", Confidence: contract.ConfidenceExplicitStrong, Kind: sigHeader, Key: "cf-ray"},
	{StackID: "vercel", Name: "Vercel", Category: "edge", Source: "http_header", Confidence: contract.ConfidenceExplicitStrong, Kind: sigHeader, Key: "x-vercel-id"},
	{StackID: "litespeed", Name: "LiteSpeed", Category: "edge", Source: "http_header", Confidence: contract.ConfidenceStrongSecondary, Kind: sigHeader, Key: "x-litespeed-cache"},
}

// matches reports whether the probe carries the signal described by s.
func (s signature) matches(probe *contract.ProbeData) bool {
	switch s.Kind {
	case sigHeader:
		return matchHeader(probe.Headers, s.Key, s.Pattern)
	case sigCookie:
		return containsFold(probe.CookieNames, s.Key)
	case sigMeta:
		html := strings.ToLower(probe.HTMLSnippet)
		return strings.Contains(html, `name="generator"`) && strings.Contains(html, s.Pattern)
	case sigAsset:
		return anyContainsFold(probe.AssetURLs, s.Pattern)
	case sigDOM:
		return strings.Contains(strings.ToLower(probe.HTMLSnippet), s.Pattern)
	case sigAssetCookie:
		return anyContainsFold(probe.AssetURLs, s.Pattern) && containsFold(probe.CookieNames, s.NeedCookie)
	default:
		return false
	}
}

// evidenceFor renders the human-readable proof string for a matched signal.
func (s signature) evidenceFor(probe *contract.ProbeData) string {
	switch s.Kind {
	case sigHeader:
		if value, ok := headerValue(probe.Headers, s.Key); ok {
			if value == "" {
				return s.Key
			}
			return s.Key + ": " + value
		}
		return s.Key
	case sigCookie:
		return "cookie: " + s.Key
	case sigMeta:
		return "meta generator: WordPress"
	case sigAsset:
		return "asset: " + matchedAsset(probe.AssetURLs, s.Pattern)
	case sigDOM:
		return "dom: " + s.Pattern
	case sigAssetCookie:
		return "asset: " + matchedAsset(probe.AssetURLs, s.Pattern) + ", cookie: " + s.NeedCookie
	default:
		return s.Pattern
	}
}

func matchHeader(headers map[string]string, name, pattern string) bool {
	value, ok := headerValue(headers, name)
	if !ok {
		return false
	}
	return pattern == "" || strings.Contains(strings.ToLower(value), pattern)
}

func headerValue(headers map[string]string, name string) (string, bool) {
	for key, value := range headers {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return "", false
}

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

func anyContainsFold(values []string, pattern string) bool {
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), pattern) {
			return true
		}
	}
	return false
}

func matchedAsset(values []string, pattern string) string {
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), pattern) {
			return value
		}
	}
	return pattern
}

// extractVersion reads a version from the signal that produced the match.
// Only signals that expose a real version carry one; everything else is nil.
func extractVersion(sig signature, probe *contract.ProbeData) *string {
	if probe == nil {
		return nil
	}
	switch {
	case sig.Kind == sigMeta && sig.StackID == "wordpress":
		return tokenVersion(probe.HTMLSnippet, "wordpress")
	case sig.Kind == sigHeader && sig.StackID == "php" && sig.Key == "x-powered-by":
		value, ok := headerValue(probe.Headers, sig.Key)
		if !ok {
			return nil
		}
		return tokenVersion(value, "php/")
	}
	return nil
}

// tokenVersion returns the dotted numeric version that follows token, or nil.
func tokenVersion(text, token string) *string {
	index := strings.Index(strings.ToLower(text), token)
	if index < 0 {
		return nil
	}
	return leadingVersion(text[index+len(token):])
}

// leadingVersion parses a dotted numeric version at the start of s, skipping
// leading whitespace and slash separators. It never guesses a missing version.
func leadingVersion(s string) *string {
	s = strings.TrimLeft(s, " \t/")
	end := 0
	for end < len(s) && ((s[end] >= '0' && s[end] <= '9') || s[end] == '.') {
		end++
	}
	candidate := strings.TrimRight(s[:end], ".")
	if candidate == "" || candidate[0] < '0' || candidate[0] > '9' {
		return nil
	}
	for _, part := range strings.Split(candidate, ".") {
		if part == "" {
			return nil
		}
	}
	return &candidate
}
