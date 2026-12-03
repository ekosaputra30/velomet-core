package formatter

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// WriteMarkdown renders report as a GFM document. Every recommendation keeps
// its complete recipe as a numbered list; nothing is truncated.
func WriteMarkdown(w io.Writer, report contract.EngineReport) error {
	m := &mdWriter{w: w}
	m.heading(1, "Velomet Report — "+report.Meta.RequestedURL)
	m.blank()
	writeMDSummary(m, report)
	m.blank()
	writeMDStacks(m, report)
	m.blank()
	writeMDScores(m, report)
	m.blank()
	writeMDVitals(m, report)
	if report.Metrics.Field.Available {
		m.blank()
		writeMDFieldData(m, report)
	}
	m.blank()
	writeMDRecommendations(m, report)
	if len(report.Warnings) > 0 {
		m.blank()
		m.heading(2, "Warnings")
		m.blank()
		for _, warning := range report.Warnings {
			m.line("- " + warning)
		}
	}
	m.blank()
	m.heading(2, "Result")
	m.blank()
	m.line(strings.TrimPrefix(resultLine(report), "RESULT  "))
	return m.err
}

type mdWriter struct {
	w   io.Writer
	err error
}

func (m *mdWriter) line(s string) {
	if m.err != nil {
		return
	}
	_, m.err = io.WriteString(m.w, s+"\n")
}

func (m *mdWriter) blank() { m.line("") }

func (m *mdWriter) heading(level int, text string) {
	m.line(strings.Repeat("#", level) + " " + text)
}

func (m *mdWriter) table(header []string, rows [][]string) {
	m.line("| " + strings.Join(header, " | ") + " |")
	separator := make([]string, len(header))
	for i := range separator {
		separator[i] = "---"
	}
	m.line("|" + strings.Join(separator, "|") + "|")
	for _, row := range rows {
		m.line("| " + strings.Join(row, " | ") + " |")
	}
}

func writeMDSummary(m *mdWriter, r contract.EngineReport) {
	rows := [][]string{
		{"Strategy", r.Meta.Strategy},
		{"Preset", presetLabel(r)[len("preset "):]},
		{"Schema", r.SchemaVersion},
		{"Final URL", r.Meta.FinalURL},
		{"HTTP Status", strconv.FormatInt(r.PageSummary.HTTPStatus, 10)},
		{"Fetched At", r.Meta.FetchedAt},
		{"Duration", formatDuration(r.Meta.AnalysisDurationMs)},
		{"PSI", r.Meta.PSIVersion},
		{"Lighthouse", r.Meta.LighthouseVersion},
		{"Locale", r.Meta.Locale},
	}
	m.table([]string{"Field", "Value"}, rows)
}

func writeMDStacks(m *mdWriter, r contract.EngineReport) {
	m.heading(2, "Detected Stacks")
	m.blank()
	rows := make([][]string, 0, len(r.DetectedStacks))
	for _, stack := range r.DetectedStacks {
		rows = append(rows, []string{
			stack.ID,
			stack.Category,
			fmt.Sprintf("%.2f", stack.Confidence),
			stack.Source,
		})
	}
	m.table([]string{"Stack", "Category", "Confidence", "Source"}, rows)
}

func writeMDScores(m *mdWriter, r contract.EngineReport) {
	m.heading(2, "Score")
	m.blank()
	categories := []struct {
		name  string
		score *contract.CategoryScore
	}{
		{"performance", &r.Scores.Performance},
		{"accessibility", r.Scores.Accessibility},
		{"best-practices", r.Scores.BestPractices},
		{"seo", r.Scores.SEO},
	}
	rows := make([][]string, 0, len(categories))
	for _, category := range categories {
		if category.score == nil {
			continue
		}
		value := "n/a"
		if category.score.Score != nil {
			value = strconv.Itoa(*category.score.Score)
		}
		rows = append(rows, []string{category.name, value, category.score.Grade})
	}
	m.table([]string{"Category", "Score", "Grade"}, rows)
}

func writeMDVitals(m *mdWriter, r contract.EngineReport) {
	m.heading(2, "Core Web Vitals")
	m.blank()
	rows := make([][]string, 0, 7)
	for _, vital := range labVitals(r) {
		row := vital.row()
		rows = append(rows, []string{row.label, row.value, row.rating})
	}
	m.table([]string{"Metric", "Value", "Rating"}, rows)
}

func writeMDFieldData(m *mdWriter, r contract.EngineReport) {
	m.heading(2, "Field Data")
	m.blank()
	field := r.Metrics.Field
	rows := make([][]string, 0, 5)
	appendField := func(label string, metric *contract.FieldMetric, unitless bool) {
		if metric == nil {
			return
		}
		value := formatMillis(metric.P75)
		if unitless {
			value = formatCLS(metric.P75)
		}
		rows = append(rows, []string{label, value, metric.Category})
	}
	appendField("LCP", field.LCP, false)
	appendField("INP", field.INP, false)
	appendField("CLS", field.CLS, true)
	appendField("FCP", field.FCP, false)
	appendField("TTFB", field.TTFB, false)
	m.table([]string{"Metric", "P75", "Category"}, rows)
}

func sampleSuffix(rec contract.Recommendation) string {
	if len(rec.OffendingItems) == 0 || rec.OffendingItems[0].URL == nil {
		return ""
	}
	item := rec.OffendingItems[0]
	parts := make([]string, 0, 2)
	if item.WastedMs != nil {
		parts = append(parts, formatInt(*item.WastedMs)+" ms")
	}
	if item.TotalBytes != nil {
		parts = append(parts, formatBytes(*item.TotalBytes))
	}
	if len(parts) == 0 {
		return ""
	}
	return " — " + strings.Join(parts, ", ")
}

func writeMDRecommendations(m *mdWriter, r contract.EngineReport) {
	m.heading(2, "Recommendations")
	for i, rec := range r.Recommendations {
		m.blank()
		m.heading(3, strconv.Itoa(i+1)+". "+rec.Title)
		m.blank()
		m.line("- Priority: " + rec.Priority + " · Impact: " +
			formatFloatTrim(rec.ImpactScore) + " · Source: " + rec.Source)
		if len(rec.OffendingItems) > 0 && rec.OffendingItems[0].URL != nil {
			m.line("- Sample: `" + *rec.OffendingItems[0].URL + "`" + sampleSuffix(rec))
		}
		m.blank()
		m.line(rec.Summary)
		m.blank()
		for stepIndex, step := range rec.RecipeSteps {
			m.line(strconv.Itoa(stepIndex+1) + ". " + step)
		}
		if rec.CodeSnippet != nil && *rec.CodeSnippet != "" {
			m.blank()
			m.line("```html")
			m.line(*rec.CodeSnippet)
			m.line("```")
		}
		if rec.DocsURL != nil && *rec.DocsURL != "" {
			m.blank()
			m.line("Docs: " + *rec.DocsURL)
		}
	}
}
