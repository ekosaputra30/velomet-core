package contract

import "time"

const (
	SchemaVersion      = "1.0.0"
	TopNItems          = 10
	ThirdPartyMajority = 0.50

	// CLSHundredthsScale converts CrUX CLS (reported in hundredths) to the
	// unitless score Lighthouse reports for the same metric.
	CLSHundredthsScale = 0.01

	GradeA  = "A"
	GradeB  = "B"
	GradeC  = "C"
	GradeD  = "D"
	GradeF  = "F"
	GradeNA = "N/A"

	GradeThresholdA = 90
	GradeThresholdB = 75
	GradeThresholdC = 50
	GradeThresholdD = 25
	GradeThresholdF = 0

	PriorityCritical = "critical"
	PriorityHigh     = "high"
	PriorityMedium   = "medium"
	PriorityLow      = "low"

	PriorityThresholdCritical = 80.0
	PriorityThresholdHigh     = 60.0
	PriorityThresholdMedium   = 35.0

	ConfidencePresetOverride  = 1.00
	ConfidenceExplicitStrong  = 0.95
	ConfidenceStrongSecondary = 0.90
	ConfidenceStrongMarker    = 0.85
	ConfidenceGenericAsset    = 0.70
	ConfidenceWeakSignal      = 0.50

	ProberMaxHTMLBytes = 131072
	ProberTimeout      = 5 * time.Second
	PSIMaxAttempts     = 3
	PSIBaseBackoff     = 300 * time.Millisecond
	PSIMaxBackoff      = 8 * time.Second

	DisplayModeNumeric       = "numeric"
	DisplayModeBinary        = "binary"
	DisplayModeMetricSavings = "metricSavings"
	DisplayModeManual        = "manual"
	DisplayModeInformative   = "informative"
	DisplayModeNotApplicable = "notApplicable"
	DisplayModeError         = "error"

	// impactPageWeightFloorBytes guards the page-weight division when an audit
	// item and the page weight are both non-positive.
	impactPageWeightFloorBytes = 1
)

// GradeForScore maps a nullable 0..100 score to its deterministic letter grade.
func GradeForScore(score *int) string {
	if score == nil {
		return GradeNA
	}
	s := *score
	switch {
	case s >= GradeThresholdA:
		return GradeA
	case s >= GradeThresholdB:
		return GradeB
	case s >= GradeThresholdC:
		return GradeC
	case s >= GradeThresholdD:
		return GradeD
	default:
		return GradeF
	}
}

// PriorityForImpact maps an impact score (0..100) to its priority bucket.
func PriorityForImpact(impactScore float64) string {
	switch {
	case impactScore >= PriorityThresholdCritical:
		return PriorityCritical
	case impactScore >= PriorityThresholdHigh:
		return PriorityHigh
	case impactScore >= PriorityThresholdMedium:
		return PriorityMedium
	default:
		return PriorityLow
	}
}

// ComputeImpactScore calculates the weighted impact score clamped to [0, 100].
func ComputeImpactScore(byteShare, timeShare, auditScoreDeficit float64) float64 {
	raw := 40.0*byteShare + 40.0*timeShare + 20.0*auditScoreDeficit
	if raw < 0.0 {
		return 0.0
	}
	if raw > 100.0 {
		return 100.0
	}
	return raw
}

// FrozenConfidenceValues returns the 6 frozen detector confidence tiers (D14 / G4).
func FrozenConfidenceValues() []float64 {
	return []float64{
		ConfidencePresetOverride,
		ConfidenceExplicitStrong,
		ConfidenceStrongSecondary,
		ConfidenceStrongMarker,
		ConfidenceGenericAsset,
		ConfidenceWeakSignal,
	}
}

// ValidConfidence returns true iff v is one of the 6 frozen confidence values.
func ValidConfidence(v float64) bool {
	switch v {
	case ConfidencePresetOverride,
		ConfidenceExplicitStrong,
		ConfidenceStrongSecondary,
		ConfidenceStrongMarker,
		ConfidenceGenericAsset,
		ConfidenceWeakSignal:
		return true
	default:
		return false
	}
}

// ValidDisplayMode returns true iff mode is one of the 7 frozen DisplayMode values (T4).
func ValidDisplayMode(mode string) bool {
	switch mode {
	case DisplayModeNumeric,
		DisplayModeBinary,
		DisplayModeMetricSavings,
		DisplayModeManual,
		DisplayModeInformative,
		DisplayModeNotApplicable,
		DisplayModeError:
		return true
	default:
		return false
	}
}
