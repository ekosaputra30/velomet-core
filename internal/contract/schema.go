package contract

import _ "embed"

// The mirror copy lives inside this package because //go:embed rejects patterns
// containing "..". schema_test.go guards byte-fidelity against the canonical
// source at schemas/engine-report.v1.schema.json.
//
//go:embed engine-report.v1.schema.json
var schemaJSON []byte

// SchemaJSON returns the embedded engine-report schema.
// Callers must not mutate the returned slice.
func SchemaJSON() []byte { return schemaJSON }
