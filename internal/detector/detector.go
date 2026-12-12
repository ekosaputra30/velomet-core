package detector

import (
	"sort"
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// Input carries the raw probe signals and the optional raw PSI response.
type Input struct {
	Probe    *contract.ProbeData
	PSI      *contract.RawPSIResponse
	PresetID string
}

// candidate is an in-flight stack detection before filtering and sorting.
type candidate struct {
	ID         string
	Name       string
	Category   string
	Source     string
	Confidence float64
	Version    *string
	Evidence   []string
}

// Detect returns a deterministic, non-nil list of detected stacks.
// It performs no network, file, or clock I/O.
func Detect(in Input) []contract.DetectedStack {
	acc := map[string]*candidate{}
	if in.Probe != nil {
		for _, sig := range signatures {
			if !sig.matches(in.Probe) {
				continue
			}
			accrue(acc, sig, in.Probe)
		}
	}
	if preset := strings.ToLower(strings.TrimSpace(in.PresetID)); preset != "" {
		applyPreset(acc, preset)
	}
	cands := make([]candidate, 0, len(acc))
	for _, entry := range acc {
		cands = append(cands, *entry)
	}
	return assemble(cands)
}

// accrue records one matched signal, keeping the maximum confidence and source.
func accrue(acc map[string]*candidate, sig signature, probe *contract.ProbeData) {
	entry, ok := acc[sig.StackID]
	if !ok {
		entry = &candidate{ID: sig.StackID, Name: sig.Name, Category: sig.Category}
		acc[sig.StackID] = entry
	}
	if sig.Confidence > entry.Confidence {
		entry.Confidence = sig.Confidence
		entry.Source = sig.Source
	}
	entry.Evidence = appendUnique(entry.Evidence, sig.evidenceFor(probe))
	if entry.Version == nil {
		entry.Version = extractVersion(sig, probe)
	}
}

// presetCatalog maps the four MVP preset IDs to their canonical stack metadata.
var presetCatalog = map[string]struct{ Name, Category string }{
	"wordpress": {Name: "WordPress", Category: "cms"},
	"nextjs":    {Name: "Next.js", Category: "frontend"},
	"vue":       {Name: "Vue.js", Category: "frontend"},
	"laravel":   {Name: "Laravel", Category: "backend"},
}

// applyPreset adds or upgrades a manual override entry at confidence 1.00.
// Other detections are retained (phase-03 §2). It never fabricates a version:
// an existing candidate keeps its probe-derived version, a new manual candidate
// keeps Version == nil, which is legal (absent version is not disqualifying).
func applyPreset(acc map[string]*candidate, id string) {
	evidence := "--preset " + id
	if entry, ok := acc[id]; ok {
		entry.Confidence = contract.ConfidencePresetOverride
		entry.Source = "manual_override"
		entry.Evidence = appendUnique([]string{evidence}, entry.Evidence...)
		return
	}
	name, category := id, "other"
	if def, ok := presetCatalog[id]; ok {
		name, category = def.Name, def.Category
	}
	acc[id] = &candidate{
		ID:         id,
		Name:       name,
		Category:   category,
		Source:     "manual_override",
		Confidence: contract.ConfidencePresetOverride,
		Version:    nil, // absence is deliberate; never invent a version from the preset ID
		Evidence:   []string{evidence},
	}
}

// assemble drops sub-threshold candidates and sorts by confidence desc, id asc.
func assemble(cands []candidate) []contract.DetectedStack {
	out := make([]contract.DetectedStack, 0, len(cands))
	for _, cand := range cands {
		if cand.Confidence < contract.ConfidenceWeakSignal {
			continue
		}
		evidence := append([]string{}, cand.Evidence...)
		out = append(out, contract.DetectedStack{
			ID:         cand.ID,
			Name:       cand.Name,
			Category:   cand.Category,
			Confidence: cand.Confidence,
			Source:     cand.Source,
			Version:    cand.Version,
			Evidence:   evidence,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Confidence != out[j].Confidence {
			return out[i].Confidence > out[j].Confidence
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func appendUnique(values []string, extra ...string) []string {
	for _, item := range extra {
		if item == "" {
			continue
		}
		if contains(values, item) {
			continue
		}
		values = append(values, item)
	}
	return values
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
