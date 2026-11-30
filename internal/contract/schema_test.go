package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// canonicalSchemaPath is the repo-root source of truth. schema.go embeds a
// mirror inside this package because //go:embed rejects ".." patterns.
const canonicalSchemaPath = "../../schemas/engine-report.v1.schema.json"

func TestSchemaMirrorMatchesCanonical(t *testing.T) {
	canonical, err := os.ReadFile(canonicalSchemaPath)
	if err != nil {
		t.Fatalf("read canonical schema %s: %v", canonicalSchemaPath, err)
	}

	mirror := SchemaJSON()
	if mirror == nil {
		t.Fatal("SchemaJSON() returned nil; embedded mirror is missing")
	}
	if len(mirror) == 0 {
		t.Fatal("SchemaJSON() returned an empty slice")
	}

	if !bytes.Equal(mirror, canonical) {
		t.Fatalf("embedded schema drift: internal/contract/engine-report.v1.schema.json is not byte-identical to schemas/engine-report.v1.schema.json\n" +
			"fix: cp schemas/engine-report.v1.schema.json internal/contract/")
	}
}

func TestSchemaIsValidJSON(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(SchemaJSON(), &root); err != nil {
		t.Fatalf("SchemaJSON() is not valid JSON: %v", err)
	}
	if len(root) == 0 {
		t.Fatal("SchemaJSON() decoded to an empty JSON object")
	}
}

func TestSchemaRootRequiresTenKeys(t *testing.T) {
	var root struct {
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(SchemaJSON(), &root); err != nil {
		t.Fatalf("unmarshal schema root: %v", err)
	}

	want := []string{
		"schemaVersion",
		"meta",
		"scores",
		"metrics",
		"pageSummary",
		"detectedStacks",
		"audits",
		"recommendations",
		"warnings",
		"errors",
	}

	if len(root.Required) != len(want) {
		t.Fatalf("root required has %d keys, want %d: %v", len(root.Required), len(want), root.Required)
	}

	have := make(map[string]bool, len(root.Required))
	for _, key := range root.Required {
		have[key] = true
	}
	for _, key := range want {
		if !have[key] {
			t.Errorf("root required is missing %q; got %v", key, root.Required)
		}
	}
}
