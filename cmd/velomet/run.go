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

	report, err := analyze(cfg, deps)
	if err != nil {
		return fail(stderr, engine.CodeOf(err), err)
	}
	for _, warning := range report.Warnings {
		fmt.Fprintf(stderr, "velomet: warning: %s\n", warning)
	}
	if err := formatter.Write(stdout, formatter.Format(cfg.Format), report); err != nil {
		return fail(stderr, "", err)
	}
	return contract.ExitOK
}

// analyze wires the injected dependencies into the engine. Formatting happens
// only after this returns (D10: the engine never writes).
func analyze(cfg analyzeConfig, deps Deps) (contract.EngineReport, error) {
	client := psi.New(psi.Options{
		APIKey:   cfg.APIKey,
		FileKey:  cfg.FileKey,
		Strategy: cfg.Strategy,
		Timeout:  cfg.Timeout,
		HTTP:     deps.HTTPClient,
		Clock:    deps.Clock,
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

// fail prints one structured line to stderr and returns the fatal exit code.
func fail(stderr io.Writer, code string, err error) int {
	if code == "" {
		fmt.Fprintf(stderr, "velomet: error: %s\n", err.Error())
	} else {
		fmt.Fprintf(stderr, "velomet: error: %s: %s\n", code, err.Error())
	}
	return contract.ExitFatal
}
