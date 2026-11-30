package contract

// ReportError represents a structured error or warning code and message in a report.
type ReportError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

const (
	CodeURLInvalid     = "E_URL_INVALID"
	CodeURLNotPublic   = "E_URL_NOT_PUBLIC"
	CodeSSRFBlocked    = "E_SSRF_BLOCKED"
	CodePSIRateLimit   = "E_PSI_RATE_LIMIT"
	CodePSIUpstream    = "E_PSI_UPSTREAM"
	CodePSITimeout     = "E_PSI_TIMEOUT"
	CodePSIMalformed   = "E_PSI_MALFORMED"
	CodeProberDegraded = "W_PROBER_DEGRADED"
	CodeNotImplemented = "E_NOT_IMPLEMENTED"

	ExitOK    = 0
	ExitFatal = 2
)

// ExitCodeForError maps an error/warning code to the CLI process exit code (D4).
// Empty code or CodeProberDegraded returns ExitOK (0); all other codes return ExitFatal (2).
func ExitCodeForError(code string) int {
	if code == "" || code == CodeProberDegraded {
		return ExitOK
	}
	return ExitFatal
}

// AllErrorCodes returns the slice of all 8 fatal E_* error codes.
func AllErrorCodes() []string {
	return []string{
		CodeURLInvalid,
		CodeURLNotPublic,
		CodeSSRFBlocked,
		CodePSIRateLimit,
		CodePSIUpstream,
		CodePSITimeout,
		CodePSIMalformed,
		CodeNotImplemented,
	}
}
