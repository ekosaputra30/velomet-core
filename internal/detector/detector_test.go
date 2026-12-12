package detector

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

//go:embed cases/*.json
var caseFS embed.FS

type caseWant struct {
	ID            string  `json:"id"`
	Category      string  `json:"category"`
	MinConfidence float64 `json:"minConfidence"`
	Source        string  `json:"source"`
}

type caseFile struct {
	Probe *contract.ProbeData      `json:"probe"`
	PSI   *contract.RawPSIResponse `json:"psi"`
	Want  []caseWant               `json:"want"`
}

func loadCase(t *testing.T, name string) caseFile {
	t.Helper()
	payload, err := caseFS.ReadFile("cases/" + name + ".json")
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var fixture caseFile
	if err := json.Unmarshal(payload, &fixture); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return fixture
}

// assertWant checks every expected stack is present with its declared attributes.
func assertWant(t *testing.T, got []contract.DetectedStack, want []caseWant) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("detected %d stacks, want %d: %+v", len(got), len(want), got)
	}
	for _, expected := range want {
		stack, ok := findStack(got, expected.ID)
		if !ok {
			t.Fatalf("missing expected stack %q in %+v", expected.ID, got)
		}
		if stack.Category != expected.Category {
			t.Errorf("stack %q category = %q, want %q", expected.ID, stack.Category, expected.Category)
		}
		if stack.Confidence < expected.MinConfidence {
			t.Errorf("stack %q confidence = %v, want >= %v", expected.ID, stack.Confidence, expected.MinConfidence)
		}
		if stack.Source != expected.Source {
			t.Errorf("stack %q source = %q, want %q", expected.ID, stack.Source, expected.Source)
		}
		if len(stack.Evidence) == 0 {
			t.Errorf("stack %q has empty evidence", expected.ID)
		}
	}
}

func findStack(stacks []contract.DetectedStack, id string) (contract.DetectedStack, bool) {
	for _, stack := range stacks {
		if stack.ID == id {
			return stack, true
		}
	}
	return contract.DetectedStack{}, false
}

func TestDetectWordPress(t *testing.T) {
	fixture := loadCase(t, "wordpress")
	got := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
	assertWant(t, got, fixture.Want)

	wordpress, ok := findStack(got, "wordpress")
	if !ok {
		t.Fatal("wordpress not detected")
	}
	if wordpress.Category != "cms" {
		t.Fatalf("wordpress.category = %q, want cms (NOT backend)", wordpress.Category)
	}
	if wordpress.Confidence != contract.ConfidenceExplicitStrong {
		t.Errorf("wordpress confidence = %v, want %v (meta generator wins)", wordpress.Confidence, contract.ConfidenceExplicitStrong)
	}
	if len(wordpress.Evidence) < 2 {
		t.Errorf("wordpress should accumulate multiple evidence entries, got %v", wordpress.Evidence)
	}
}

func TestDetectNextJSVercel(t *testing.T) {
	fixture := loadCase(t, "nextjs")
	got := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
	assertWant(t, got, fixture.Want)
}

func TestDetectVueVite(t *testing.T) {
	fixture := loadCase(t, "vue")
	got := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
	assertWant(t, got, fixture.Want)
}

func TestDetectLaravel(t *testing.T) {
	fixture := loadCase(t, "laravel")
	got := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
	assertWant(t, got, fixture.Want)

	laravel, ok := findStack(got, "laravel")
	if !ok {
		t.Fatal("laravel not detected")
	}
	if laravel.Confidence != contract.ConfidenceStrongSecondary {
		t.Errorf("laravel confidence = %v, want %v (asset+cookie rule)", laravel.Confidence, contract.ConfidenceStrongSecondary)
	}
}

func TestDetectCloudflareOnly(t *testing.T) {
	fixture := loadCase(t, "cloudflare-only")
	got := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
	assertWant(t, got, fixture.Want)
}

func TestUnknownSite(t *testing.T) {
	fixture := loadCase(t, "unknown")
	got := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
	if got == nil {
		t.Fatal("Detect returned nil, want non-nil empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("unknown site detected %d stacks, want 0: %+v", len(got), got)
	}
}

func TestDetectNilInputs(t *testing.T) {
	got := Detect(Input{})
	if got == nil {
		t.Fatal("Detect(Input{}) returned nil")
	}
	if len(got) != 0 {
		t.Fatalf("Detect(Input{}) = %+v, want empty", got)
	}
}

func TestDetectorPopulatesVersion(t *testing.T) {
	cases := []struct {
		name  string
		probe *contract.ProbeData
		stack string
		want  *string
	}{
		{
			name:  "wordpress generator meta",
			probe: &contract.ProbeData{HTMLSnippet: `<meta name="generator" content="WordPress 6.7">`},
			stack: "wordpress",
			want:  strPtr("6.7"),
		},
		{
			name:  "php powered-by header",
			probe: &contract.ProbeData{Headers: map[string]string{"x-powered-by": "PHP/8.2.18"}},
			stack: "php",
			want:  strPtr("8.2.18"),
		},
		{
			name:  "nextjs build hash is not a version",
			probe: &contract.ProbeData{AssetURLs: []string{"https://example.com/_next/static/chunks/main-app-8f2c1d.js"}},
			stack: "nextjs",
			want:  nil,
		},
		{
			name: "laravel signals carry no version",
			probe: &contract.ProbeData{
				Headers:     map[string]string{"x-powered-by": "PHP/8.3.6"},
				CookieNames: []string{"laravel_session"},
				AssetURLs:   []string{"https://example.com/build/assets/app-9f3c1a.js"},
			},
			stack: "laravel",
			want:  nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stack, ok := findStack(Detect(Input{Probe: tc.probe}), tc.stack)
			if !ok {
				t.Fatalf("stack %q not detected", tc.stack)
			}
			if tc.want == nil {
				if stack.Version != nil {
					t.Fatalf("stack %q version = %q, want nil", tc.stack, *stack.Version)
				}
				return
			}
			if stack.Version == nil {
				t.Fatalf("stack %q version = nil, want %q", tc.stack, *tc.want)
			}
			if *stack.Version != *tc.want {
				t.Fatalf("stack %q version = %q, want %q", tc.stack, *stack.Version, *tc.want)
			}
		})
	}
}

func strPtr(value string) *string { return &value }

// TestDetectorReadsProbeCDN pins the last-resort edge signal: a CDN the prober
// classified only from cf-cache-status still surfaces as a detected stack.
func TestDetectorReadsProbeCDN(t *testing.T) {
	probe := &contract.ProbeData{
		CDN:         "cloudflare",
		Headers:     map[string]string{"cf-cache-status": "HIT"},
		HTMLSnippet: "",
	}
	stack, ok := findStack(Detect(Input{Probe: probe}), "cloudflare")
	if !ok {
		t.Fatal("cloudflare not detected from probe.CDN")
	}
	if stack.Confidence != contract.ConfidenceStrongSecondary {
		t.Errorf("cloudflare confidence = %v, want %v", stack.Confidence, contract.ConfidenceStrongSecondary)
	}
	if stack.Source != "http_header" {
		t.Errorf("cloudflare source = %q, want http_header", stack.Source)
	}
	if len(stack.Evidence) == 0 {
		t.Error("cloudflare evidence is empty")
	}
}

// TestDetectorCDNDoesNotOverrideHeader proves the header-derived 0.95 tier wins
// and only one cloudflare entry exists when both the header and probe.CDN fire.
func TestDetectorCDNDoesNotOverrideHeader(t *testing.T) {
	probe := &contract.ProbeData{
		CDN:     "cloudflare",
		Headers: map[string]string{"cf-ray": "8f1a2b3c4d5e-SIN"},
	}
	got := Detect(Input{Probe: probe})
	count := 0
	for _, stack := range got {
		if stack.ID == "cloudflare" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("detected %d cloudflare entries, want 1: %+v", count, got)
	}
	stack, _ := findStack(got, "cloudflare")
	if stack.Confidence != contract.ConfidenceExplicitStrong {
		t.Errorf("cloudflare confidence = %v, want %v", stack.Confidence, contract.ConfidenceExplicitStrong)
	}
	if stack.Source != "http_header" {
		t.Errorf("cloudflare source = %q, want http_header", stack.Source)
	}
}

// TestManualPresetKeepsNilVersion pins defect A's detector half: a manual
// --preset override fabricates no version. A nil version is legal and must not
// disqualify the stack from tier-1 preset rules.
func TestManualPresetKeepsNilVersion(t *testing.T) {
	got := Detect(Input{Probe: &contract.ProbeData{}, PresetID: "wordpress"})
	if len(got) != 1 {
		t.Fatalf("detected %d stacks, want 1: %+v", len(got), got)
	}
	wordpress := got[0]
	if wordpress.ID != "wordpress" {
		t.Fatalf("stack ID = %q, want wordpress", wordpress.ID)
	}
	if wordpress.Version != nil {
		t.Fatalf("manual preset fabricated version %q, want nil", *wordpress.Version)
	}
	if wordpress.Confidence != contract.ConfidencePresetOverride {
		t.Errorf("confidence = %v, want %v", wordpress.Confidence, contract.ConfidencePresetOverride)
	}
}

// TestPresetOverridePreservesDetectedVersion pins the merge half: applying
// --preset to an already-detected stack upgrades confidence but never clears or
// rewrites the real version the probe revealed.
func TestPresetOverridePreservesDetectedVersion(t *testing.T) {
	probe := &contract.ProbeData{HTMLSnippet: `<meta name="generator" content="WordPress 6.7">`}
	got := Detect(Input{Probe: probe, PresetID: "wordpress"})
	wordpress, ok := findStack(got, "wordpress")
	if !ok {
		t.Fatal("wordpress not detected")
	}
	if wordpress.Version == nil {
		t.Fatal("version = nil, want 6.7 preserved through the preset merge")
	}
	if *wordpress.Version != "6.7" {
		t.Fatalf("version = %q, want 6.7", *wordpress.Version)
	}
}

func TestPresetOverride(t *testing.T) {
	fixture := loadCase(t, "wordpress")
	got := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI, PresetID: "nextjs"})

	nextjs, ok := findStack(got, "nextjs")
	if !ok {
		t.Fatal("preset override did not add nextjs")
	}
	if nextjs.Confidence != contract.ConfidencePresetOverride {
		t.Errorf("preset confidence = %v, want exactly 1.0", nextjs.Confidence)
	}
	if nextjs.Source != "manual_override" {
		t.Errorf("preset source = %q, want manual_override", nextjs.Source)
	}
	if _, ok := findStack(got, "wordpress"); !ok {
		t.Error("preset override must NOT remove other detections")
	}
	if got[0].ID != "nextjs" {
		t.Errorf("preset override must sort first, got head %q", got[0].ID)
	}
}

func TestPresetOverrideUpgradesExisting(t *testing.T) {
	probe := &contract.ProbeData{Headers: map[string]string{"x-powered-by": "PHP/8.2"}}
	got := Detect(Input{Probe: probe, PresetID: "php"})
	php, ok := findStack(got, "php")
	if !ok {
		t.Fatal("php not detected")
	}
	if php.Confidence != contract.ConfidencePresetOverride || php.Source != "manual_override" {
		t.Errorf("existing stack not upgraded: %+v", php)
	}
}

func TestConfidenceFloor(t *testing.T) {
	cands := []candidate{
		{ID: "dropped", Name: "Dropped", Category: "other", Source: "asset_url", Confidence: 0.49, Evidence: []string{"x"}},
		{ID: "kept", Name: "Kept", Category: "other", Source: "asset_url", Confidence: 0.50, Evidence: []string{"y"}},
	}
	got := assemble(cands)
	if _, ok := findStack(got, "dropped"); ok {
		t.Error("confidence 0.49 must be dropped")
	}
	if _, ok := findStack(got, "kept"); !ok {
		t.Error("confidence 0.50 must be kept")
	}
}

func TestDeterministicOrder(t *testing.T) {
	fixture := loadCase(t, "wordpress")
	first := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
	baseline := fingerprint(first)
	for i := 0; i < 50; i++ {
		next := Detect(Input{Probe: fixture.Probe, PSI: fixture.PSI})
		if fingerprint(next) != baseline {
			t.Fatalf("run %d diverged:\n%s\n%s", i, baseline, fingerprint(next))
		}
	}
	for i := 1; i < len(first); i++ {
		if first[i-1].Confidence < first[i].Confidence {
			t.Errorf("order not confidence-desc at %d: %+v", i, first)
		}
		if first[i-1].Confidence == first[i].Confidence && first[i-1].ID > first[i].ID {
			t.Errorf("order not id-asc tie-break at %d: %+v", i, first)
		}
	}
}

// fingerprint renders stacks by value, dereferencing Version so pointer identity
// never makes two identical runs look different.
func fingerprint(stacks []contract.DetectedStack) string {
	var b strings.Builder
	for _, stack := range stacks {
		version := "nil"
		if stack.Version != nil {
			version = *stack.Version
		}
		fmt.Fprintf(&b, "%s|%s|%s|%.2f|%s|%s|%v\n",
			stack.ID, stack.Name, stack.Category, stack.Confidence, stack.Source, version, stack.Evidence)
	}
	return b.String()
}

// TestExtractVersionEdgeCases covers the nil and fallback branches of the
// version extractor. These are the paths that silently return nil in production,
// so pinning them keeps the "never invent a version" rule honest.
func TestExtractVersionEdgeCases(t *testing.T) {
	wpMeta := signature{Kind: sigMeta, StackID: "wordpress"}
	phpHeader := signature{Kind: sigHeader, StackID: "php", Key: "x-powered-by"}

	cases := []struct {
		name  string
		sig   signature
		probe *contract.ProbeData
		want  *string
	}{
		{"nil probe", wpMeta, nil, nil},
		{"meta without version", wpMeta,
			&contract.ProbeData{HTMLSnippet: `<meta name="generator" content="WordPress">`}, nil},
		{"meta with non-numeric suffix", wpMeta,
			&contract.ProbeData{HTMLSnippet: `<meta name="generator" content="WordPress Beta">`}, nil},
		{"php header missing", phpHeader,
			&contract.ProbeData{Headers: map[string]string{}}, nil},
		{"php header without version", phpHeader,
			&contract.ProbeData{Headers: map[string]string{"x-powered-by": "PHP"}}, nil},
		{"unrelated signature", signature{Kind: sigHeader, StackID: "cloudflare", Key: "server"},
			&contract.ProbeData{HTMLSnippet: "WordPress 6.7"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractVersion(tc.sig, tc.probe); got != nil {
				t.Fatalf("extractVersion() = %q, want nil", *got)
			}
		})
	}
}

// TestAppendUniqueCollapsesDuplicates pins the evidence de-duplication helper,
// including its empty-string skip and the already-present branch.
func TestAppendUniqueCollapsesDuplicates(t *testing.T) {
	got := appendUnique([]string{"a"}, "a", "b", "", "b", "c")
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("appendUnique() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("appendUnique() = %v, want %v", got, want)
		}
	}
	if extra := appendUnique(nil, "x"); len(extra) != 1 || extra[0] != "x" {
		t.Fatalf("appendUnique(nil, %q) = %v", "x", extra)
	}
}
