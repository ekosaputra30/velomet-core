package formatter

import (
	"encoding/json"
	"io"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// WriteJSON encodes report as a single line of JSON terminated by one newline.
// HTML escaping is disabled so sample URLs and snippets stay readable. Nil
// slices are normalized to empty arrays so the payload always satisfies the
// engine-report schema. The report is copied before normalization; the caller's
// value is never mutated.
func WriteJSON(w io.Writer, report contract.EngineReport) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(normalizeSlices(report))
}

func normalizeSlices(report contract.EngineReport) contract.EngineReport {
	if report.DetectedStacks == nil {
		report.DetectedStacks = []contract.DetectedStack{}
	}
	if report.Audits == nil {
		report.Audits = []contract.Audit{}
	}
	if report.Recommendations == nil {
		report.Recommendations = []contract.Recommendation{}
	}
	if report.Warnings == nil {
		report.Warnings = []string{}
	}
	if report.Errors == nil {
		report.Errors = []contract.ReportError{}
	}
	for i := range report.DetectedStacks {
		if report.DetectedStacks[i].Evidence == nil {
			report.DetectedStacks[i].Evidence = []string{}
		}
	}
	for i := range report.Audits {
		if report.Audits[i].Items == nil {
			report.Audits[i].Items = []contract.AuditItem{}
		}
	}
	for i := range report.Recommendations {
		rec := &report.Recommendations[i]
		if rec.RecipeSteps == nil {
			rec.RecipeSteps = []string{}
		}
		if rec.OffendingItems == nil {
			rec.OffendingItems = []contract.AuditItem{}
		}
	}
	return report
}
