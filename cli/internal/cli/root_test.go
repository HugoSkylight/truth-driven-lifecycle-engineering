package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
)

func TestVersionTextAndJSON(t *testing.T) {
	orig := Version
	Version = "1.2.3"
	t.Cleanup(func() { Version = orig })

	var out, errBuf bytes.Buffer
	code := Execute([]string{"version"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("exit=%d, stderr=%q", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "1.2.3" {
		t.Fatalf("stdout=%q, want 1.2.3", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"version", "--json"}, &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("exit=%d, stderr=%q", code, errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if rep.Schema != report.Schema || rep.Command != "version" || !rep.OK || rep.Version != "1.2.3" {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestUnknownFlagExitsTwoAndEmitsSingleJSONReport(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := Execute([]string{"version", "--bogus", "--json"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("exit=%d, want %d", code, ExitError)
	}
	if errBuf.Len() != 0 {
		t.Fatalf("expected empty stderr in --json mode, got %q", errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if rep.Schema != report.Schema || rep.OK || rep.Error == "" {
		t.Fatalf("unexpected error report: %+v", rep)
	}
}

func TestCommandGroupsRejectMissingAndUnknownSubcommands(t *testing.T) {
	for _, group := range []string{"verify", "plan", "setup", "scan"} {
		t.Run(group+"/unknown", func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := Execute([]string{group, "typo"}, &out, &errBuf); code != ExitError {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
			}
			if !strings.Contains(errBuf.String(), "unknown command") {
				t.Fatalf("stderr=%q", errBuf.String())
			}
		})
		t.Run(group+"/missing", func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := Execute([]string{group}, &out, &errBuf); code != ExitError {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
			}
			if !strings.Contains(errBuf.String(), "requires a subcommand") || !strings.Contains(errBuf.String(), "available:") {
				t.Fatalf("stderr=%q", errBuf.String())
			}
		})
		t.Run(group+"/json", func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := Execute([]string{group, "typo", "--json"}, &out, &errBuf); code != ExitError {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
			}
			if errBuf.Len() != 0 {
				t.Fatalf("stderr=%q", errBuf.String())
			}
			var rep report.Report
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatalf("stdout=%q: %v", out.String(), err)
			}
			if rep.Schema != report.Schema || rep.Command != group || rep.OK || rep.Error == "" {
				t.Fatalf("report=%+v", rep)
			}
		})
		t.Run(group+"/help", func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := Execute([]string{group, "--help"}, &out, &errBuf); code != ExitOK {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
			}
		})
	}
}

func TestJSONModeUsesLastBooleanAssignment(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := Execute([]string{"verify", "contract", "--all", "x", "--json=1"}, &out, &errBuf)
	if code != ExitError {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if errBuf.Len() != 0 {
		t.Fatalf("stderr=%q", errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout=%q: %v", out.String(), err)
	}
	if rep.Schema != report.Schema || rep.OK || !strings.Contains(rep.Error, "--all cannot be combined") {
		t.Fatalf("report=%+v", rep)
	}

	out.Reset()
	errBuf.Reset()
	code = Execute([]string{"version", "extra", "--json", "--json=false"}, &out, &errBuf)
	if code != ExitError || out.Len() != 0 || !strings.Contains(errBuf.String(), "unknown command") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

type prefixFailWriter struct {
	buf       bytes.Buffer
	remaining int
	writes    int
}

func (w *prefixFailWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.remaining == 0 {
		return 0, errors.New("injected write failure")
	}
	if len(p) > w.remaining {
		n, _ := w.buf.Write(p[:w.remaining])
		w.remaining = 0
		return n, errors.New("injected write failure")
	}
	n, _ := w.buf.Write(p)
	w.remaining -= n
	return n, nil
}

func TestReportWriteFailureDoesNotRenderAgain(t *testing.T) {
	out := &prefixFailWriter{remaining: 16}
	var errBuf bytes.Buffer
	if code := Execute([]string{"version", "--json"}, out, &errBuf); code != ExitError {
		t.Fatalf("exit=%d stderr=%q", code, errBuf.String())
	}
	if out.writes != 1 {
		t.Fatalf("stdout writes=%d, want 1; partial output=%q", out.writes, out.buf.String())
	}
}
