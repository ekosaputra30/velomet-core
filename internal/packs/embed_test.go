package packs

import (
	"encoding/json"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

var mvpPresetIDs = []string{"wordpress", "nextjs", "vue", "laravel"}

func TestFourPresetsParse(t *testing.T) {
	for _, id := range mvpPresetIDs {
		t.Run(id, func(t *testing.T) {
			preset, err := LoadPreset(id)
			if err != nil {
				t.Fatalf("LoadPreset(%q) returned error: %v", id, err)
			}
			if preset == nil {
				t.Fatalf("LoadPreset(%q) returned a nil preset", id)
			}
			if preset.ID != id {
				t.Errorf("preset ID = %q, want %q", preset.ID, id)
			}
			if preset.Name == "" {
				t.Errorf("preset %q has an empty name", id)
			}
			if preset.AppliesTo == "" {
				t.Errorf("preset %q has an empty appliesTo range", id)
			}
			if len(preset.Rules) < 3 || len(preset.Rules) > 6 {
				t.Errorf("preset %q has %d rules, want 3..6", id, len(preset.Rules))
			}
		})
	}
}

func TestPresetMetadata(t *testing.T) {
	wantCategory := map[string]string{
		"wordpress": "cms",
		"nextjs":    "frontend",
		"vue":       "frontend",
		"laravel":   "backend",
	}
	for _, id := range mvpPresetIDs {
		t.Run(id, func(t *testing.T) {
			preset, err := LoadPreset(id)
			if err != nil {
				t.Fatalf("LoadPreset(%q): %v", id, err)
			}
			if preset.Category != wantCategory[id] {
				t.Errorf("category = %q, want %q", preset.Category, wantCategory[id])
			}
			seen := map[string]bool{}
			for _, rule := range preset.Rules {
				if rule.ID == "" || rule.AuditID == "" || rule.Title == "" {
					t.Errorf("rule has empty id/auditId/title: %+v", rule)
				}
				if seen[rule.ID] {
					t.Errorf("duplicate rule id %q", rule.ID)
				}
				seen[rule.ID] = true
				if len(rule.RecipeSteps) < 1 {
					t.Errorf("rule %q has no recipe steps", rule.ID)
				}
				if rule.Summary == "" {
					t.Errorf("rule %q has an empty summary", rule.ID)
				}
			}
		})
	}
	wp, err := LoadPreset("wordpress")
	if err != nil {
		t.Fatalf("LoadPreset(wordpress): %v", err)
	}
	if wp.Category != "cms" {
		t.Fatalf("wordpress category = %q, want cms", wp.Category)
	}
}

func TestSemVerRangeMatches(t *testing.T) {
	tests := []struct {
		name      string
		appliesTo string
		version   string
		want      bool
	}{
		{"inside lower bound", ">=5.0.0 <7.0.0", "5.0.0", true},
		{"inside middle", ">=5.0.0 <7.0.0", "6.7.1", true},
		{"below range", ">=5.0.0 <7.0.0", "4.9.9", false},
		{"at upper bound", ">=5.0.0 <7.0.0", "7.0.0", false},
		{"empty range matches", "", "1.2.3", true},
		{"empty range and version", "", "", true},
		{"malformed version", ">=5.0.0 <7.0.0", "not-a-version", false},
		{"malformed component", ">=5.0.0 <7.0.0", "6.x.1", false},
		{"exact operator", "=3.2.1", "3.2.1", true},
		{"greater than", ">3.2.1", "3.2.2", true},
		{"less or equal", "<=3.2.1", "3.2.1", true},
		{"unsupported token", "~>1.0.0", "1.2.0", false},
		{"v prefix", ">=5.0.0", "v6.0.0", true},
		{"two components", ">=5.0", "5.3", true},
		{"too many components", ">=1.0.0", "1.0.0.1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			preset := &Preset{AppliesTo: tt.appliesTo}
			if got := preset.AppliesToVersion(tt.version); got != tt.want {
				t.Errorf("AppliesToVersion(%q) with range %q = %v, want %v",
					tt.version, tt.appliesTo, got, tt.want)
			}
		})
	}
	if (*Preset)(nil).AppliesToVersion("1.0.0") {
		t.Error("nil preset must not match any version")
	}
}

func TestVersionVerdictTriState(t *testing.T) {
	const wpRange = ">=5.0.0 <7.0.0"
	tests := []struct {
		name      string
		appliesTo string
		version   string
		want      VersionState
	}{
		{"satisfied 6.7", wpRange, "6.7", VersionSatisfied},
		{"unknown empty", wpRange, "", VersionUnknown},
		{"unknown garbage", wpRange, "unknown", VersionUnknown},
		{"rejected 7.1", wpRange, "7.1", VersionRejected},
		{"empty range satisfies unknown", "", "", VersionSatisfied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			preset := &Preset{AppliesTo: tt.appliesTo}
			if got := preset.VersionVerdict(tt.version); got != tt.want {
				t.Errorf("VersionVerdict(%q) with range %q = %v, want %v",
					tt.version, tt.appliesTo, got, tt.want)
			}
		})
	}
	t.Run("nil preset", func(t *testing.T) {
		if got := (*Preset)(nil).VersionVerdict("6.7"); got != VersionRejected {
			t.Errorf("nil preset verdict = %v, want VersionRejected", got)
		}
	})
}

func TestAppliesToVersionUnchanged(t *testing.T) {
	const wpRange = ">=5.0.0 <7.0.0"
	for _, version := range []string{"", "unknown", "6.7", "7.1", "v6.7", "6.7.0-beta"} {
		preset := &Preset{AppliesTo: wpRange}
		want := preset.VersionVerdict(version) == VersionSatisfied
		if got := preset.AppliesToVersion(version); got != want {
			t.Errorf("AppliesToVersion(%q) = %v, want %v (must equal verdict==VersionSatisfied)",
				version, got, want)
		}
	}
}

func TestUnknownPresetErrors(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("LoadPreset panicked instead of returning an error: %v", recovered)
		}
	}()
	for _, id := range []string{"astro", "", "WordPress", "unknown-preset"} {
		preset, err := LoadPreset(id)
		if err == nil {
			t.Errorf("LoadPreset(%q) returned nil error", id)
		}
		if preset != nil {
			t.Errorf("LoadPreset(%q) returned a preset on error", id)
		}
	}
}

func TestStackPackProvenance(t *testing.T) {
	var meta struct {
		SourceRepo   string `json:"sourceRepo"`
		CommitSha    string `json:"commitSha"`
		SnapshotDate string `json:"snapshotDate"`
		Note         string `json:"note"`
	}
	if err := json.Unmarshal(stackPacksMetaJSON, &meta); err != nil {
		t.Fatalf("stack-packs.meta.json is not valid JSON: %v", err)
	}
	if meta.SourceRepo != "https://github.com/GoogleChrome/lighthouse-stack-packs" {
		t.Errorf("sourceRepo = %q", meta.SourceRepo)
	}
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(meta.CommitSha) {
		t.Errorf("commitSha = %q, want a 40-char lowercase hex sha", meta.CommitSha)
	}
	if meta.SnapshotDate == "" {
		t.Error("snapshotDate is empty")
	}
	if !strings.Contains(strings.ToLower(meta.Note), "manual") {
		t.Errorf("note must document manual refresh: %q", meta.Note)
	}
}

func TestStackPackLookup(t *testing.T) {
	for _, id := range append(append([]string{}, mvpPresetIDs...), "generic") {
		audits, ok := StackPack(id)
		if !ok {
			t.Errorf("StackPack(%q) not found", id)
			continue
		}
		if len(audits) == 0 {
			t.Errorf("StackPack(%q) has no audits", id)
		}
	}
	if audits, ok := StackPack("does-not-exist"); ok || audits != nil {
		t.Errorf("StackPack(unknown) = (%v, %v), want (nil, false)", audits, ok)
	}
	if _, ok := StackPack("generic"); !ok {
		t.Error("generic fallback stack pack is missing")
	}
}

func TestFallback(t *testing.T) {
	title, steps, ok := Fallback("unused-javascript")
	if !ok {
		t.Fatal("Fallback(unused-javascript) not found")
	}
	if title == "" {
		t.Error("fallback title is empty")
	}
	if len(steps) == 0 {
		t.Error("fallback steps are empty")
	}
	if _, _, ok := Fallback("not-a-real-audit"); ok {
		t.Error("Fallback(not-a-real-audit) unexpectedly found")
	}
	if _, _, ok := Fallback(""); ok {
		t.Error("Fallback(\"\") unexpectedly found")
	}
}

var imperativeVerbs = map[string]bool{
	"Add": true, "Avoid": true, "Configure": true, "Defer": true,
	"Eliminate": true, "Enable": true, "Ensure": true, "Identify": true,
	"Inline": true, "Move": true, "Preload": true, "Reduce": true,
	"Regenerate": true, "Remove": true, "Replace": true, "Re-run": true,
	"Serve": true, "Split": true, "Switch": true, "Use": true, "Verify": true,
}

func TestRecipeStepsImperative(t *testing.T) {
	for _, id := range mvpPresetIDs {
		preset, err := LoadPreset(id)
		if err != nil {
			t.Fatalf("LoadPreset(%q): %v", id, err)
		}
		for _, rule := range preset.Rules {
			for _, step := range rule.RecipeSteps {
				fields := strings.Fields(step)
				if len(fields) == 0 {
					t.Errorf("%s/%s has an empty recipe step", id, rule.ID)
					continue
				}
				verb := strings.Trim(fields[0], `.,:;!?()`)
				if !imperativeVerbs[verb] {
					t.Errorf("%s/%s step %q does not start with an allowed imperative verb",
						id, rule.ID, step)
				}
			}
		}
	}
}

func TestEmbedOnly(t *testing.T) {
	expected := []string{
		"presets/wordpress.yaml",
		"presets/nextjs.yaml",
		"presets/vue.yaml",
		"presets/laravel.yaml",
		"stack-packs.json",
		"stack-packs.meta.json",
	}
	for _, path := range expected {
		if _, err := fs.Stat(assets, path); err != nil {
			t.Errorf("embedded asset %q missing: %v", path, err)
		}
	}
	presets, err := fs.Glob(assets, "presets/*.yaml")
	if err != nil {
		t.Fatalf("glob embedded presets: %v", err)
	}
	if len(presets) != len(mvpPresetIDs) {
		t.Errorf("embedded presets = %v, want %d files", presets, len(mvpPresetIDs))
	}

	source, err := os.ReadFile("embed.go")
	if err != nil {
		t.Fatalf("read embed.go: %v", err)
	}
	text := string(source)
	if !strings.Contains(text, "//go:embed") {
		t.Error("embed.go has no //go:embed directive")
	}
	for _, forbidden := range []string{"os.Open", "os.ReadFile", "os.Stat", "net.Dial", "http.Get"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("embed.go performs non-embedded I/O via %q", forbidden)
		}
	}
}
