package main

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/ekosaputra30/velomet-core/internal/contract"
	"github.com/ekosaputra30/velomet-core/internal/engine"
	"github.com/ekosaputra30/velomet-core/internal/formatter"
	"github.com/ekosaputra30/velomet-core/internal/prober"
	"github.com/ekosaputra30/velomet-core/internal/psi"
)

// Deps holds the injectable seams for run. Clock is the single time mechanism
// (G8); HTTPClient is shared by the PSI client and the prober.
type Deps struct {
	HTTPClient *http.Client
	Clock      contract.Clock
}

// run executes `velomet analyze`. It returns only contract.ExitOK (0) or
// contract.ExitFatal (2); exit 1 is reserved and unreachable (D4). The report
// is the only thing written to stdout; logs and warnings go to stderr.
func run(args []string, stdout, stderr io.Writer, deps Deps) int {
	cfg, err := parseAnalyze(args, stderr)
	if err != nil {
		return fail(stderr, "", err)
	}
	if cfg.APIKey != "" {
		fmt.Fprintln(stderr, "velomet: warning: --api-key is visible in ps and shell history. Prefer --api-key-file or PSI_API_KEY.")
	}

	report, err := analyze(cfg, stderr, deps)
	if err != nil {
		return fail(stderr, engine.CodeOf(err), err)
	}
	for _, warning := range report.Warnings {
		fmt.Fprintf(stderr, "velomet: warning: %s\n", warning)
	}
	if err := formatter.Write(stdout, formatter.Format(cfg.Format), report); err != nil {
		return fail(stderr, "", err)
	}
	fmt.Fprintf(stderr, "velomet: analysis complete (recommendations=%d, warnings=%d)\n",
		len(report.Recommendations), len(report.Warnings))
	return contract.ExitOK
}

// analyze wires the injected dependencies into the engine. Formatting happens
// only after this returns (D10: the engine never writes). Progress is written
// to stderr before the analysis starts.
func analyze(cfg analyzeConfig, stderr io.Writer, deps Deps) (contract.EngineReport, error) {
	fmt.Fprintf(stderr, "velomet: analyzing (strategy=%s)\n", cfg.Strategy)
	client := psi.New(psi.Options{
		APIKey:   cfg.APIKey,
		FileKey:  cfg.FileKey,
		Strategy: cfg.Strategy,
		Timeout:  cfg.Timeout,
		HTTP:     deps.HTTPClient,
		Clock:    deps.Clock,
		Observe:  observer(stderr),
	})
	probe := engine.ProbeFunc(func(ctx context.Context, rawURL string, _ prober.Options) (*contract.ProbeData, error) {
		return prober.Probe(ctx, rawURL, prober.Options{HTTP: deps.HTTPClient, Clock: deps.Clock})
	})
	opts := engine.Options{
		Strategy: cfg.Strategy,
		PresetID: cfg.Preset,
		Clock:    deps.Clock,
		PSI:      client,
		Prober:   probe,
		Timeout:  cfg.Timeout,
	}
	return engine.AnalyzeURL(context.Background(), cfg.URL, opts)
}

// observer formats allowlisted PSI diagnostics to w. The event type carries no
// URL, key, header, or body, so every field below is safe to print.
func observer(w io.Writer) psi.Observer {
	return func(ev psi.Event) {
		if ev.Stage == psi.StageAttemptStart {
			fmt.Fprintf(w, "velomet: psi attempt %d/%d start\n", ev.Attempt, ev.MaxAttempts)
			return
		}
		fmt.Fprintf(w, "velomet: psi attempt %d/%d status=%d type=%s length=%s bytes=%d elapsed=%s outcome=%s\n",
			ev.Attempt, ev.MaxAttempts, ev.HTTPStatus, mediaType(ev.MediaType),
			declaredLength(ev), ev.BytesRead, ev.Elapsed, ev.Outcome)
	}
}

// mediaType reports the normalized media type, or "unknown" when absent.
func mediaType(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}

// declaredLength renders the declared body length, or "unknown" when absent.
func declaredLength(ev psi.Event) string {
	if !ev.HasLength {
		return "unknown"
	}
	return fmt.Sprintf("%d", ev.DeclaredLength)
}

// fail prints one structured line to stderr and returns the fatal exit code.
func fail(stderr io.Writer, code string, err error) int {
	if code == "" {
		fmt.Fprintf(stderr, "velomet: error: %s\n", err.Error())
	} else {
		fmt.Fprintf(stderr, "velomet: error: %s: %s\n", code, err.Error())
	}
	return contract.ExitFatal
}
