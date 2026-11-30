package main

import (
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// Build metadata injected via -ldflags at release time.
var (
	version   = "0.1.0-dev"
	commit    = "unknown"
	buildDate = "unknown"
)

// bannerArt is a 4-line 7-bit ASCII brand banner (no box-drawing runes).
const bannerArt = ` __   __ ___  _     ___   __  __ ___  _____
 \ \ / /| __| | |   / _ \ |  \/  || __||_   _|
  \ V / | _|  | |_ | (_) || |\/| || _|   | |
   \_/  |___| |___| \___/ |_|  |_||___|  |_|
`

// versionLines returns the 5 metadata lines: version, commit, build, go, schema.
func versionLines() []string {
	return []string{
		fmt.Sprintf("version     %s", version),
		fmt.Sprintf("commit      %s", commit),
		fmt.Sprintf("build       %s (%s/%s)", buildDate, runtime.GOOS, runtime.GOARCH),
		fmt.Sprintf("go          %s", runtime.Version()),
		fmt.Sprintf("schema      %s   engine-report.v1", contract.SchemaVersion),
	}
}

// runVersion writes the banner, a blank line, then metadata lines to stdout.
func runVersion(stdout io.Writer) int {
	var b strings.Builder
	b.WriteString(bannerArt)
	b.WriteString("\n")
	for _, line := range versionLines() {
		b.WriteString(line)
		b.WriteString("\n")
	}
	_, _ = io.WriteString(stdout, b.String())
	return contract.ExitOK
}
