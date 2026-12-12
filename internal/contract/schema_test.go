package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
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

// TestReferenceReportMatchesSchema validates the frozen reference golden against
// the unchanged canonical schema (1.0.0), proving no shape drift crept in.
func TestReferenceReportMatchesSchema(t *testing.T) {
	report, err := os.ReadFile("../../internal/formatter/testdata/report_reference.golden.json")
	if err != nil {
		t.Fatalf("read reference report: %v", err)
	}

	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(SchemaJSON()))
	if err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("schema.json", doc); err != nil {
		t.Fatalf("add schema resource: %v", err)
	}
	schema, err := compiler.Compile("schema.json")
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(report))
	if err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if err := schema.Validate(instance); err != nil {
		t.Fatalf("reference report violates engine-report.v1 schema: %v\n%s", err, report)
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
