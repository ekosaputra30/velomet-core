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
		// A break at or inside the two-space continuation indent would emit
		// only the indent and rebuild s unchanged. Hard-cut instead so every
		// iteration consumes at least prettyWidth-2 bytes.
		if cut <= 2 {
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

func writeStacks(p *prettyWriter, r contract.EngineReport) {
	p.line("DETECTED STACKS")
	rows := [][]string{{"stack", "version", "category", "confidence", "source", "evidence"}}
	for _, stack := range r.DetectedStacks {
		rows = append(rows, []string{stack.ID, asciiVersion(stack.Version), stack.Category,
			fmt.Sprintf("%.2f", stack.Confidence), stack.Source, strings.Join(stack.Evidence, ", ")})
	}
	writeTable(p, rows)
}

// asciiVersion renders a detected version as an ASCII-safe marker, "-" when none.
func asciiVersion(version *string) string {
	if version == nil {
		return "-"
	}
	return *version
}

func writeScores(p *prettyWriter, r contract.EngineReport) {
	p.line("SCORE")
	for _, row := range categoryRows(r) {
		p.line("  " + pad(row.name, scoreNameWide) + columnGap + pad(row.value, 4) + "   " + row.grade)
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
	table := [][]string{{"metric", "value", "category"}}
	for _, row := range fieldRows(r) {
		table = append(table, []string{row.label, row.value, row.category})
	}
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
