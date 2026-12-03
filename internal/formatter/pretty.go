package formatter

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

const (
	prettyWidth   = 76
	columnGap     = "  "
	sectionRule   = "============================================================================"
	labelWidth    = 11
	scoreNameWide = 14
)

// WritePretty renders report as an ASCII terminal report. It emits no SGR
// escapes, no box-drawing characters and no bytes above U+007F, so alignment
// never shifts under NO_COLOR, TERM=dumb, CLICOLOR=0 or a non-TTY.
func WritePretty(w io.Writer, report contract.EngineReport) error {
	p := &prettyWriter{w: w}
	p.line("VELOMET REPORT")
	p.line(sectionRule)
	writeHeader(p, report)
	p.blank()
	writeStacks(p, report)
	p.blank()
	writeScores(p, report)
	p.blank()
	writeVitals(p, report)
	if report.Metrics.Field.Available {
		p.blank()
		writeFieldData(p, report)
	}
	p.blank()
	writeRecommendations(p, report)
	if len(report.Warnings) > 0 {
		p.blank()
		p.line("WARNINGS")
		for _, warning := range report.Warnings {
			p.line("  - " + warning)
		}
	}
	p.blank()
	p.line(resultLine(report))
	p.line(sectionRule)
	return p.err
}

type prettyWriter struct {
	w   io.Writer
	err error
}

func (p *prettyWriter) raw(s string) {
	if p.err != nil {
		return
	}
	_, p.err = io.WriteString(p.w, sanitizeASCII(s)+"\n")
}

func (p *prettyWriter) line(s string) {
	s = sanitizeASCII(s)
	for len(s) > prettyWidth {
		cut := strings.LastIndexByte(s[:prettyWidth], ' ')
		if cut <= 0 {
			cut = prettyWidth
		}
		p.raw(s[:cut])
		s = "  " + strings.TrimLeft(s[cut:], " ")
	}
	p.raw(s)
}

func (p *prettyWriter) blank() { p.raw("") }

func writeHeader(p *prettyWriter, r contract.EngineReport) {
	p.line(pad("url", labelWidth) + r.Meta.RequestedURL)
	final := pad("final", labelWidth) + r.Meta.FinalURL
	final += "   http " + strconv.FormatInt(r.PageSummary.HTTPStatus, 10)
	if r.PageSummary.RedirectCount > 0 {
		final += "   " + strconv.FormatInt(r.PageSummary.RedirectCount, 10) + " redirects"
	}
	p.line(final)
	p.line(pad("strategy", labelWidth) + r.Meta.Strategy + "   " + presetLabel(r))
	p.line(pad("fetched", labelWidth) + r.Meta.FetchedAt + "   duration " + formatDuration(r.Meta.AnalysisDurationMs))
	p.line("psi " + r.Meta.PSIVersion + "   lighthouse " + r.Meta.LighthouseVersion + "   schema " + r.SchemaVersion)
}

func presetLabel(r contract.EngineReport) string {
	presetID := ""
	for _, stack := range r.DetectedStacks {
		if stack.Source == "manual_override" {
			presetID = stack.ID
			break
		}
	}
	if r.Meta.PresetMode != "manual" {
		return "preset auto"
	}
	if presetID == "" {
		presetID = "auto"
	}
	return "preset " + presetID + " (manual)"
}

func writeStacks(p *prettyWriter, r contract.EngineReport) {
	p.line("DETECTED STACKS")
	rows := [][]string{{"stack", "category", "confidence", "source", "evidence"}}
	for _, stack := range r.DetectedStacks {
		rows = append(rows, []string{stack.ID, stack.Category, fmt.Sprintf("%.2f", stack.Confidence),
			stack.Source, strings.Join(stack.Evidence, ", ")})
	}
	writeTable(p, rows)
}

func writeScores(p *prettyWriter, r contract.EngineReport) {
	p.line("SCORE")
	categories := []struct {
		name  string
		score *contract.CategoryScore
	}{
		{"performance", &r.Scores.Performance},
		{"accessibility", r.Scores.Accessibility},
		{"best-practices", r.Scores.BestPractices},
		{"seo", r.Scores.SEO},
	}
	for _, category := range categories {
		if category.score == nil {
			continue
		}
		value := "n/a"
		if category.score.Score != nil {
			value = strconv.Itoa(*category.score.Score)
		}
		p.line("  " + pad(category.name, scoreNameWide) + columnGap + pad(value, 4) + "   " + category.score.Grade)
	}
}

type metricRow struct {
	label  string
	value  string
	rating string
}

type vital struct {
	label     string
	value     *float64
	unitless  bool
	good      float64
	needsWork float64
}

func labVitals(r contract.EngineReport) []vital {
	lab := r.Metrics.Lab
	return []vital{
		{"FCP", lab.FCPMs, false, 1800, 3000},
		{"LCP", lab.LCPMs, false, 2500, 4000},
		{"TBT", lab.TBTMs, false, 200, 600},
		{"CLS", lab.CLS, true, 0.1, 0.25},
		{"SI", lab.SIMs, false, 3400, 5800},
		{"TTI", lab.TTIMs, false, 3800, 7300},
		{"TTFB", lab.TTFBMs, false, 800, 1800},
	}
}

func (v vital) row() metricRow {
	if v.value == nil {
		return metricRow{label: v.label, value: "n/a", rating: "n/a"}
	}
	value := formatMillis(*v.value)
	if v.unitless {
		value = formatCLS(*v.value)
	}
	return metricRow{label: v.label, value: value, rating: rate(*v.value, v.good, v.needsWork)}
}

func writeVitals(p *prettyWriter, r contract.EngineReport) {
	p.line("CORE WEB VITALS  (lab, " + r.Meta.Strategy + ")")
	table := [][]string{{"metric", "value", "rating"}}
	for _, v := range labVitals(r) {
		row := v.row()
		table = append(table, []string{row.label, row.value, row.rating})
	}
	writeTable(p, table)
}

func writeFieldData(p *prettyWriter, r contract.EngineReport) {
	scope := "page"
	if r.Metrics.Field.OriginFallback {
		scope = "origin"
	}
	p.line("FIELD DATA  (p75, " + scope + ")")
	field := r.Metrics.Field
	table := [][]string{{"metric", "value", "category"}}
	appendField := func(label string, metric *contract.FieldMetric, unitless bool) {
		if metric == nil {
			return
		}
		value := formatMillis(metric.P75)
		if unitless {
			value = formatCLS(metric.P75)
		}
		table = append(table, []string{label, value, metric.Category})
	}
	appendField("LCP", field.LCP, false)
	appendField("INP", field.INP, false)
	appendField("CLS", field.CLS, true)
	appendField("FCP", field.FCP, false)
	appendField("TTFB", field.TTFB, false)
	writeTable(p, table)
}

func writeRecommendations(p *prettyWriter, r contract.EngineReport) {
	p.line("RECOMMENDATIONS  (ranked by impactScore)")
	for i, rec := range r.Recommendations {
		if i > 0 {
			p.blank()
		}
		p.line("  " + strconv.Itoa(i+1) + "  " + pad(rec.Priority, 8) + "   impact " +
			formatFloatTrim(rec.ImpactScore) + "   " + rec.Source)
		p.line("     " + rec.Title)
		if sample := sampleLine(rec); sample != "" {
			p.line("     sample   " + sample)
		}
		if len(rec.RecipeSteps) > 0 {
			p.line("     fix      " + strconv.Itoa(len(rec.RecipeSteps)) + " " +
				pluralSteps(len(rec.RecipeSteps)) + "   (full recipe: --format md)")
		}
	}
}

func sampleLine(rec contract.Recommendation) string {
	if len(rec.OffendingItems) == 0 || rec.OffendingItems[0].URL == nil {
		return ""
	}
	item := rec.OffendingItems[0]
	parts := []string{*item.URL}
	if item.WastedMs != nil {
		parts = append(parts, formatInt(*item.WastedMs)+" ms")
	}
	if item.TotalBytes != nil {
		parts = append(parts, formatBytes(*item.TotalBytes))
	}
	return strings.Join(parts, "   ")
}

func resultLine(r contract.EngineReport) string {
	for _, reportErr := range r.Errors {
		if contract.ExitCodeForError(reportErr.Code) != contract.ExitOK {
			return "RESULT  audit failed, report contains " + strconv.Itoa(len(r.Errors)) + " error(s) (exit 2)"
		}
	}
	return "RESULT  audit completed, score gate not set (exit 0)"
}

func writeTable(p *prettyWriter, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	columns := len(rows[0])
	widths := make([]int, columns)
	for _, row := range rows {
		for i := 0; i < columns-1 && i < len(row); i++ {
			if len(row[i]) > widths[i] {
				widths[i] = len(row[i])
			}
		}
	}
	prefixWidth := 2
	for i := 0; i < columns-1; i++ {
		prefixWidth += widths[i] + len(columnGap)
	}
	lastWidth := prettyWidth - prefixWidth
	if lastWidth < 8 {
		lastWidth = 8
	}
	for _, row := range rows {
		cells := make([]string, 0, columns-1)
		for i := 0; i < columns-1; i++ {
			cells = append(cells, pad(row[i], widths[i]))
		}
		chunks := wrapText(row[columns-1], lastWidth)
		p.line("  " + strings.Join(cells, columnGap) + columnGap + chunks[0])
		for _, chunk := range chunks[1:] {
			p.line(strings.Repeat(" ", prefixWidth) + chunk)
		}
	}
}

// wrapText greedily wraps s to width at word boundaries, hard-cutting any word
// that cannot fit on a line by itself. It never returns an empty slice.
func wrapText(s string, width int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	lines := make([]string, 0, 2)
	current := ""
	for _, word := range words {
		if len(word) > width {
			if current != "" {
				lines = append(lines, current)
				current = ""
			}
			for len(word) > width {
				lines = append(lines, word[:width])
				word = word[width:]
			}
		}
		switch {
		case current == "":
			current = word
		case len(current)+1+len(word) <= width:
			current += " " + word
		default:
			lines = append(lines, current)
			current = word
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func pad(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

func pluralSteps(n int) string {
	if n == 1 {
		return "step"
	}
	return "steps"
}

func formatDuration(ms int64) string {
	if ms < 1000 {
		return strconv.FormatInt(ms, 10) + "ms"
	}
	return fmt.Sprintf("%.1fs", float64(ms)/1000)
}

func formatMillis(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.1f s", v/1000)
	}
	return fmt.Sprintf("%.0f ms", v)
}

func formatCLS(v float64) string { return fmt.Sprintf("%.2f", v) }

func formatBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return strconv.FormatInt(b, 10) + " B"
	}
}

func formatInt(v float64) string {
	digits := strconv.FormatInt(int64(v), 10)
	negative := strings.HasPrefix(digits, "-")
	if negative {
		digits = digits[1:]
	}
	var out strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(d)
	}
	if negative {
		return "-" + out.String()
	}
	return out.String()
}

func formatFloatTrim(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func sanitizeASCII(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	for _, r := range s {
		if r < 0x80 {
			out.WriteRune(r)
		} else {
			out.WriteByte('?')
		}
	}
	return out.String()
}

func rate(v, good, needsWork float64) string {
	switch {
	case v <= good:
		return "good"
	case v <= needsWork:
		return "needs work"
	default:
		return "poor"
	}
}
