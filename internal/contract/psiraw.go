package contract

type RawPSIResponse struct {
	LighthouseResult        RawLighthouseResult   `json:"lighthouseResult"`
	LoadingExperience       *RawLoadingExperience `json:"loadingExperience"`
	OriginLoadingExperience *RawLoadingExperience `json:"originLoadingExperience"`
}

type RawLighthouseResult struct {
	Categories map[string]RawCategory `json:"categories"`
	Audits     map[string]RawAudit    `json:"audits"`
	Entities   []RawEntity            `json:"entities"`
	StackPacks []RawStackPack         `json:"stackPacks"`
}

type RawCategory struct {
	Score *float64 `json:"score"`
}

type RawStackPack struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	IconDataURL  string            `json:"iconDataURL"`
	Descriptions map[string]string `json:"descriptions"`
}

type RawAudit struct {
	ID               string           `json:"id"`
	Title            string           `json:"title"`
	Score            *float64         `json:"score"`
	ScoreDisplayMode *string          `json:"scoreDisplayMode"`
	DisplayValue     *string          `json:"displayValue"`
	NumericValue     *float64         `json:"numericValue"`
	NumericUnit      *string          `json:"numericUnit"`
	Details          *RawAuditDetails `json:"details"`
	MetricSavings    *MetricSavings   `json:"metricSavings"`
}

type RawAuditDetails struct {
	Type                string         `json:"type"`
	Items               []RawAuditItem `json:"items"`
	OverallSavingsMs    float64        `json:"overallSavingsMs"`
	OverallSavingsBytes float64        `json:"overallSavingsBytes"`
}

type RawAuditItem struct {
	URL          *string  `json:"url"`
	Entity       *string  `json:"entity"`
	IsThirdParty bool     `json:"isThirdParty"`
	TotalBytes   *float64 `json:"totalBytes"`
	WastedBytes  *float64 `json:"wastedBytes"`
	WastedMs     *float64 `json:"wastedMs"`
	NodeSelector *string  `json:"nodeSelector"`
}

type RawEntity struct {
	Name         string   `json:"name"`
	IsFirstParty bool     `json:"isFirstParty"`
	Domains      []string `json:"domains"`
}

type RawLoadingExperience struct {
	Metrics         map[string]RawMetric `json:"metrics"`
	OverallCategory string               `json:"overall_category"`
}

type RawMetric struct {
	Percentile    float64           `json:"percentile"`
	Category      string            `json:"category"`
	Distributions []RawDistribution `json:"distributions"`
}

type RawDistribution struct {
	Min        float64  `json:"min"`
	Max        *float64 `json:"max"`
	Proportion float64  `json:"proportion"`
}
