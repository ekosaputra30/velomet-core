// Package packs provides the embed-only preset catalogue and the vendored
// Lighthouse stack-pack snapshot. It performs no network or filesystem I/O:
// every asset is compiled into the binary with //go:embed (OPSEC §10).
package packs

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Preset is one framework preset (phase-04a §4). Frozen: consumed as-is by Phase 04b.
type Preset struct {
	ID        string     `yaml:"id"`
	Name      string     `yaml:"name"`
	Category  string     `yaml:"category"`
	AppliesTo string     `yaml:"appliesTo"`
	Rules     []RuleSpec `yaml:"rules"`
}

// RuleSpec is one actionable rule inside a preset.
type RuleSpec struct {
	ID                   string     `yaml:"id"`
	AuditID              string     `yaml:"auditId"`
	Title                string     `yaml:"title"`
	Summary              string     `yaml:"summary"`
	RecipeSteps          []string   `yaml:"recipeSteps"`
	DocsURL              *string    `yaml:"docsUrl"`
	EdgeConflictSuppress bool       `yaml:"edgeConflictSuppress"`
	Match                *RuleMatch `yaml:"match"`
}

// RuleMatch narrows a rule to specific URL, asset or cookie signals.
type RuleMatch struct {
	URLPrefixes   []string `yaml:"urlPrefixes"`
	AssetPrefixes []string `yaml:"assetPrefixes"`
	Cookies       []string `yaml:"cookies"`
}

// StackPackAudit is one audit entry from the vendored stack-pack snapshot.
type StackPackAudit struct {
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	URL         *string  `yaml:"url"`
	Steps       []string `yaml:"steps"`
}

// assets holds every pack asset. //go:embed rejects "..", so all data lives here.
//
//go:embed presets/*.yaml stack-packs.json stack-packs.meta.json
var assets embed.FS

//go:embed stack-packs.meta.json
var stackPacksMetaJSON []byte

var (
	stackPacksOnce sync.Once
	stackPacks     map[string]map[string]StackPackAudit
	stackPacksErr  error
)

// LoadPreset loads a preset by ID from the embedded filesystem.
// Unknown or malformed IDs return an error and never panic. Each call decodes
// a fresh value, so callers cannot mutate shared package state.
func LoadPreset(id string) (*Preset, error) {
	if !validPresetID(id) {
		return nil, fmt.Errorf("packs: unknown preset %q", id)
	}

	raw, err := fs.ReadFile(assets, "presets/"+id+".yaml")
	if err != nil {
		return nil, fmt.Errorf("packs: read preset %q: %w", id, err)
	}
	var preset Preset
	if err := yaml.Unmarshal(raw, &preset); err != nil {
		return nil, fmt.Errorf("packs: parse preset %q: %w", id, err)
	}
	if preset.ID != id {
		return nil, fmt.Errorf("packs: preset %q declares id %q", id, preset.ID)
	}
	return &preset, nil
}

// validPresetID restricts IDs to the embedded naming scheme, which also blocks
// path traversal before any embed lookup happens.
func validPresetID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// StackPack returns the vendored stack-pack audits for a stack ID.
// The returned map is a copy so callers cannot add entries to the snapshot.
func StackPack(id string) (map[string]StackPackAudit, bool) {
	packs, err := loadStackPacks()
	if err != nil {
		return nil, false
	}
	audits, ok := packs[id]
	if !ok {
		return nil, false
	}
	copied := make(map[string]StackPackAudit, len(audits))
	for auditID, audit := range audits {
		copied[auditID] = audit
	}
	return copied, true
}

// Fallback returns the generic Lighthouse guidance for an audit ID.
func Fallback(auditID string) (string, []string, bool) {
	generic, ok := StackPack("generic")
	if !ok {
		return "", nil, false
	}
	audit, ok := generic[auditID]
	if !ok {
		return "", nil, false
	}
	return audit.Title, audit.Steps, true
}

func loadStackPacks() (map[string]map[string]StackPackAudit, error) {
	stackPacksOnce.Do(func() {
		raw, err := fs.ReadFile(assets, "stack-packs.json")
		if err != nil {
			stackPacksErr = fmt.Errorf("packs: read stack-packs snapshot: %w", err)
			return
		}
		if err := json.Unmarshal(raw, &stackPacks); err != nil {
			stackPacksErr = fmt.Errorf("packs: parse stack-packs snapshot: %w", err)
		}
	})
	return stackPacks, stackPacksErr
}

// semver is a parsed MAJOR.MINOR.PATCH version with zero-padded missing parts.
type semver [3]int

// VersionState is the tri-state outcome of checking a detected version against
// a preset's appliesTo range. VersionRejected is the zero value deliberately:
// a nil or accidentally-zero Preset must never silently unlock tier 1.
type VersionState int

const (
	VersionRejected  VersionState = iota // parsed and outside the range
	VersionSatisfied                     // parsed and inside the range
	VersionUnknown                       // absent, empty, or unparseable
)

// VersionVerdict classifies version against the preset's appliesTo range.
// The supported subset is what the presets actually use: space-separated
// conjunctions of >=, <=, >, < and = (e.g. ">=5.0.0 <7.0.0"). An empty range
// satisfies every version, including an unknown one.
func (p *Preset) VersionVerdict(version string) VersionState {
	if p == nil {
		return VersionRejected
	}
	rangeSpec := strings.TrimSpace(p.AppliesTo)
	if rangeSpec == "" {
		return VersionSatisfied
	}
	target, ok := parseSemVer(version)
	if !ok {
		return VersionUnknown
	}
	for _, token := range strings.Fields(rangeSpec) {
		if !tokenMatches(token, target) {
			return VersionRejected
		}
	}
	return VersionSatisfied
}

// AppliesToVersion reports whether version satisfies the preset's SemVer range.
// It is VersionVerdict(version) == VersionSatisfied.
func (p *Preset) AppliesToVersion(version string) bool {
	return p.VersionVerdict(version) == VersionSatisfied
}

func tokenMatches(token string, target semver) bool {
	operator, raw := splitOperator(token)
	bound, ok := parseSemVer(raw)
	if !ok {
		return false
	}
	comparison := compareSemVer(target, bound)
	switch operator {
	case ">=":
		return comparison >= 0
	case "<=":
		return comparison <= 0
	case ">":
		return comparison > 0
	case "<":
		return comparison < 0
	case "=":
		return comparison == 0
	default:
		return false
	}
}

func splitOperator(token string) (string, string) {
	for _, operator := range []string{">=", "<=", ">", "<", "="} {
		if strings.HasPrefix(token, operator) {
			return operator, strings.TrimSpace(token[len(operator):])
		}
	}
	return "=", strings.TrimSpace(token)
}

func parseSemVer(version string) (semver, bool) {
	var parsed semver
	trimmed := strings.TrimSpace(version)
	if len(trimmed) > 0 && (trimmed[0] == 'v' || trimmed[0] == 'V') {
		trimmed = trimmed[1:]
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return parsed, false
	}
	for index, part := range parts {
		value, ok := parseDigits(part)
		if !ok {
			return parsed, false
		}
		parsed[index] = value
	}
	return parsed, true
}

func parseDigits(part string) (int, bool) {
	if part == "" {
		return 0, false
	}
	value := 0
	for _, r := range part {
		if r < '0' || r > '9' {
			return 0, false
		}
		value = value*10 + int(r-'0')
	}
	return value, true
}

func compareSemVer(a, b semver) int {
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}
