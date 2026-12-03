package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

func TestBannerIsASCIIOnly(t *testing.T) {
	for i := 0; i < len(bannerArt); i++ {
		if bannerArt[i] >= 0x80 {
			t.Fatalf("bannerArt byte %d is 0x%02X, want 7-bit ASCII (<0x80)", i, bannerArt[i])
		}
	}

	for _, r := range bannerArt {
		if r >= 0x2500 && r <= 0x257F {
			t.Fatalf("bannerArt contains box-drawing rune %q (U+%04X)", r, r)
		}
	}

	lines := strings.Split(strings.TrimRight(bannerArt, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("bannerArt has %d lines, want 4:\n%s", len(lines), bannerArt)
	}
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			t.Fatalf("bannerArt line %d is blank", i+1)
		}
	}
}

func TestVersionMetadataComplete(t *testing.T) {
	lines := versionLines()
	if len(lines) != 5 {
		t.Fatalf("versionLines() returned %d lines, want 5: %q", len(lines), lines)
	}

	prefixes := []string{"version", "commit", "build", "go", "schema"}
	for i, prefix := range prefixes {
		if lines[i] == "" {
			t.Fatalf("versionLines()[%d] is empty", i)
		}
		if !strings.HasPrefix(lines[i], prefix) {
			t.Errorf("versionLines()[%d] = %q, want prefix %q", i, lines[i], prefix)
		}
	}

	schemaLine := lines[4]
	if !strings.Contains(schemaLine, contract.SchemaVersion) {
		t.Errorf("schema line %q does not contain contract.SchemaVersion %q", schemaLine, contract.SchemaVersion)
	}
}

func TestSchemaSubcommandEmitsEmbeddedBytes(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := dispatch([]string{"schema"}, &stdout, &stderr)
	if code != contract.ExitOK {
		t.Errorf("dispatch(schema) = %d, want %d", code, contract.ExitOK)
	}
	if stderr.Len() != 0 {
		t.Errorf("dispatch(schema) wrote stderr: %q", stderr.String())
	}

	want := contract.SchemaJSON()
	got := stdout.Bytes()
	if !bytes.Equal(got, want) {
		t.Fatalf("schema stdout is not byte-identical to contract.SchemaJSON(): got %d bytes, want %d bytes", len(got), len(want))
	}
}

func TestUnknownCommandExitTwo(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := dispatch([]string{"bogus"}, &stdout, &stderr)
	if code != contract.ExitFatal {
		t.Errorf("dispatch(bogus) = %d, want %d", code, contract.ExitFatal)
	}
	if stdout.Len() != 0 {
		t.Errorf("dispatch(bogus) wrote stdout: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), `unknown command "bogus"`) {
		t.Errorf("stderr = %q, want it to contain %q", stderr.String(), `unknown command "bogus"`)
	}
}

// TestAnalyzeDispatchWired replaces the Phase 01b stub test: Phase 06a wires
// `analyze` to run(), so the stub message must be gone. No URL is passed, so
// the call fails during flag validation and never touches the network.
func TestAnalyzeDispatchWired(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := dispatch([]string{"analyze"}, &stdout, &stderr)
	if code != contract.ExitFatal {
		t.Errorf("dispatch(analyze) = %d, want %d", code, contract.ExitFatal)
	}
	if stdout.Len() != 0 {
		t.Errorf("dispatch(analyze) wrote stdout: %q", stdout.String())
	}
	if strings.Contains(stderr.String(), "not implemented") {
		t.Errorf("stderr = %q, stub message must be removed", stderr.String())
	}
}

func TestVersionSubcommandEmitsBanner(t *testing.T) {
	firstBannerLine := strings.SplitN(bannerArt, "\n", 2)[0]

	cases := []struct {
		name string
		args []string
	}{
		{name: "no args", args: nil},
		{name: "version subcommand", args: []string{"version"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := dispatch(tc.args, &stdout, &stderr)
			if code != contract.ExitOK {
				t.Fatalf("dispatch(%v) = %d, want %d", tc.args, code, contract.ExitOK)
			}

			out := stdout.String()
			if !strings.HasPrefix(out, firstBannerLine) {
				t.Errorf("stdout does not start with first banner line %q; got:\n%s", firstBannerLine, out)
			}

			for i, line := range versionLines() {
				if !strings.Contains(out, line) {
					t.Errorf("stdout is missing metadata line %d (%q); got:\n%s", i, line, out)
				}
			}
		})
	}
}
