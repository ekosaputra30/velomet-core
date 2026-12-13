package formatter

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// Format selects an output renderer for Write.
type Format string

const (
	FormatPretty   Format = "pretty"
	FormatJSON     Format = "json"
	FormatMarkdown Format = "md"
)

// Write dispatches to the renderer named by f. An unknown format returns an
// error before anything is written; renderer failures are writer failures.
func Write(w io.Writer, f Format, report contract.EngineReport) error {
	switch f {
	case FormatJSON:
		return WriteJSON(w, report)
	case FormatPretty:
		return WritePretty(w, report)
	case FormatMarkdown:
		return WriteMarkdown(w, report)
	default:
		return fmt.Errorf("formatter: unknown format %q", string(f))
	}
}

// presetLabel derives the preset display label. D3: the preset name is not in
// the JSON; it is recovered from the detectedStacks entry whose source is
// manual_override.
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

// resultLine always states the verdict in words (D4: exit 1 is unreachable).
func resultLine(r contract.EngineReport) string {
	for _, reportErr := range r.Errors {
		if contract.ExitCodeForError(reportErr.Code) != contract.ExitOK {
			return "RESULT  audit failed, report contains " + strconv.Itoa(len(r.Errors)) + " error(s) (exit 2)"
		}
	}
	return "RESULT  audit completed, score gate not set (exit 0)"
}

type categoryRow struct {
	name  string
	value string
	grade string
}

func categoryRows(r contract.EngineReport) []categoryRow {
	categories := []struct {
		name  string
		score *contract.CategoryScore
	}{
		{"performance", &r.Scores.Performance},
		{"accessibility", r.Scores.Accessibility},
		{"best-practices", r.Scores.BestPractices},
		{"seo", r.Scores.SEO},
	}
	rows := make([]categoryRow, 0, len(categories))
	for _, category := range categories {
		if category.score == nil {
			continue
		}
		value := "n/a"
		if category.score.Score != nil {
			value = strconv.Itoa(*category.score.Score)
		}
		rows = append(rows, categoryRow{category.name, value, category.score.Grade})
	}
	return rows
}

type fieldRow struct {
	label    string
	value    string
	category string
}

func fieldRows(r contract.EngineReport) []fieldRow {
	field := r.Metrics.Field
	rows := make([]fieldRow, 0, 5)
	appendField := func(label string, metric *contract.FieldMetric, unitless bool) {
		if metric == nil {
			return
		}
		value := formatMillis(metric.P75)
		if unitless {
			value = formatCLS(metric.P75)
		}
		rows = append(rows, fieldRow{label, value, metric.Category})
	}
	appendField("LCP", field.LCP, false)
	appendField("INP", field.INP, false)
	appendField("CLS", field.CLS, true)
	appendField("FCP", field.FCP, false)
	appendField("TTFB", field.TTFB, false)
	return rows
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

// formatInt renders a float as a comma-grouped integer (1240 -> "1,240").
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

// formatFloatTrim rounds to at most one decimal place and drops the trailing
// ".0" so impact scores render as "42", "40.4" or "10".
func formatFloatTrim(v float64) string {
	rounded := math.Round(v*10) / 10
	if rounded == math.Trunc(rounded) {
		return strconv.FormatFloat(rounded, 'f', 0, 64)
	}
	return strconv.FormatFloat(rounded, 'f', 1, 64)
}

// sanitizeASCII replaces every non-ASCII rune with '?' so pretty output never
// shifts alignment under different terminal encodings.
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
