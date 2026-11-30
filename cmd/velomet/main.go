package main

import (
	"fmt"
	"io"
	"os"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// main delegates to dispatch and exits with its code.
func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}

// dispatch routes explicit subcommands: "" and "version" print version info,
// "schema" emits the embedded schema verbatim, everything else exits fatal.
func dispatch(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return runVersion(stdout)
	}
	switch args[0] {
	case "version":
		return runVersion(stdout)
	case "schema":
		_, _ = stdout.Write(contract.SchemaJSON())
		return contract.ExitOK
	case "analyze":
		fmt.Fprintf(stderr, "velomet: error: analyze is not implemented yet (phase 06).\n")
		return contract.ExitFatal
	default:
		fmt.Fprintf(stderr, "velomet: error: unknown command %q. Available: analyze, version, schema.\n", args[0])
		return contract.ExitFatal
	}
}
