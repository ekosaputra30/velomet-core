package contract

type EngineReport struct {
	SchemaVersion   string           `json:"schemaVersion"`
	Meta            Meta             `json:"meta"`
	Scores          Scores           `json:"scores"`
	Metrics         Metrics          `json:"metrics"`
	PageSummary     PageSummary      `json:"pageSummary"`
	DetectedStacks  []DetectedStack  `json:"detectedStacks"`
	Audits          []Audit          `json:"audits"`
	Recommendations []Recommendation `json:"recommendations"`
	Warnings        []string         `json:"warnings"`
	Errors          []ReportError    `json:"errors"`
}

func NewEmptyReport() EngineReport {
	return EngineReport{
		SchemaVersion:   SchemaVersion,
		DetectedStacks:  []DetectedStack{},
		Audits:          []Audit{},
		Recommendations: []Recommendation{},
		Warnings:        []string{},
		Errors:          []ReportError{},
	}
}

type Meta struct {
	RequestedURL       string `json:"requestedUrl"`
	FinalURL           string `json:"finalUrl"`
	Strategy           string `json:"strategy"`
	FetchedAt          string `json:"fetchedAt"`
	AnalysisDurationMs int64  `json:"analysisDurationMs"`
	PSIVersion         string `json:"psiVersion"`
	LighthouseVersion  string `json:"lighthouseVersion"`
	Locale             string `json:"locale"`
	PresetMode         string `json:"presetMode"`
}

type Scores struct {
	Performance   CategoryScore  `json:"performance"`
	Accessibility *CategoryScore `json:"accessibility,omitempty"`
	BestPractices *CategoryScore `json:"bestPractices,omitempty"`
	SEO           *CategoryScore `json:"seo,omitempty"`
}

type CategoryScore struct {
	Score *int   `json:"score"`
	Grade string `json:"grade"`
}

type Metrics struct {
	Lab   LabMetrics   `json:"lab"`
	Field FieldMetrics `json:"field"`
}

type LabMetrics struct {
	FCPMs  *float64 `json:"fcpMs"`
	LCPMs  *float64 `json:"lcpMs"`
	TBTMs  *float64 `json:"tbtMs"`
	CLS    *float64 `json:"cls"`
	SIMs   *float64 `json:"siMs"`
	TTIMs  *float64 `json:"ttiMs"`
	TTFBMs *float64 `json:"ttfbMs"`
}

type FieldMetrics struct {
	Available       bool         `json:"available"`
	OriginFallback  bool         `json:"originFallback"`
	OverallCategory string       `json:"overallCategory"`
	LCP             *FieldMetric `json:"lcp,omitempty"`
	INP             *FieldMetric `json:"inp,omitempty"`
	CLS             *FieldMetric `json:"cls,omitempty"`
	FCP             *FieldMetric `json:"fcp,omitempty"`
	TTFB            *FieldMetric `json:"ttfb,omitempty"`
}

type FieldMetric struct {
	P75           float64             `json:"p75"`
	Category      string              `json:"category"`
	Distributions []FieldDistribution `json:"distributions"`
}

type FieldDistribution struct {
	Min        float64  `json:"min"`
	Max        *float64 `json:"max,omitempty"`
	Proportion float64  `json:"proportion"`
}

type PageSummary struct {
	TotalBytes    int64   `json:"totalBytes"`
	RequestCount  int64   `json:"requestCount"`
	RedirectCount int64   `json:"redirectCount"`
	HTTPStatus    int64   `json:"httpStatus"`
	Server        *string `json:"server,omitempty"`
	CDN           *string `json:"cdn,omitempty"`
}

type DetectedStack struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Category   string   `json:"category"`
	Confidence float64  `json:"confidence"`
	Source     string   `json:"source"`
	Version    *string  `json:"version,omitempty"`
	Evidence   []string `json:"evidence"`
}

type Audit struct {
	ID               string         `json:"id"`
	Title            string         `json:"title"`
	Score            *float64       `json:"score"`
	ScoreDisplayMode string         `json:"scoreDisplayMode"`
	DisplayValue     *string        `json:"displayValue,omitempty"`
	NumericValue     *float64       `json:"numericValue,omitempty"`
	NumericUnit      *string        `json:"numericUnit,omitempty"`
	MetricSavings    *MetricSavings `json:"metricSavings,omitempty"`
	Items            []AuditItem    `json:"items"`
}

type MetricSavings struct {
	LCP *float64 `json:"LCP,omitempty"`
	FCP *float64 `json:"FCP,omitempty"`
	CLS *float64 `json:"CLS,omitempty"`
	TBT *float64 `json:"TBT,omitempty"`
	INP *float64 `json:"INP,omitempty"`
}

type AuditItem struct {
	URL          *string  `json:"url,omitempty"`
	Entity       *string  `json:"entity,omitempty"`
	IsThirdParty *bool    `json:"isThirdParty,omitempty"`
	TotalBytes   *int64   `json:"totalBytes,omitempty"`
	WastedBytes  *int64   `json:"wastedBytes,omitempty"`
	WastedMs     *float64 `json:"wastedMs,omitempty"`
	NodeSelector *string  `json:"nodeSelector,omitempty"`
}

type Recommendation struct {
	ID             string      `json:"id"`
	StackID        string      `json:"stackId"`
	AuditID        string      `json:"auditId"`
	Priority       string      `json:"priority"`
	ImpactScore    float64     `json:"impactScore"`
	Title          string      `json:"title"`
	Summary        string      `json:"summary"`
	RecipeSteps    []string    `json:"recipeSteps"`
	CodeSnippet    *string     `json:"codeSnippet,omitempty"`
	OffendingItems []AuditItem `json:"offendingItems"`
	Source         string      `json:"source"`
	DocsURL        *string     `json:"docsUrl,omitempty"`
}
