package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/report"
)

func writeScanFixture(t *testing.T, root, rel, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanWeakTestsOutputAndExitCode(t *testing.T) {
	root := t.TempDir()
	writeScanFixture(t, root, "pkg/a/a_test.go", "package a\n\n"+
		"// @covers(sample/FT-01)\n"+
		"func TestCovered(t *testing.T) {}\n"+
		"func TestWeak(t *testing.T) {}\n"+
		"func TestStrong(t *testing.T) { t.Fatal(\"boom\") }\n"+
		"func TestMain(m *testing.M) {}\n")
	writeScanFixture(t, root, "node_modules/ignored_test.go", "package ignored\nfunc TestIgnored(t *testing.T) {}\n")
	writeScanFixture(t, root, ".hidden/ignored_test.go", "package ignored\nfunc TestIgnored(t *testing.T) {}\n")

	for run := range 2 {
		var stdout, stderr bytes.Buffer
		code := Execute([]string{"scan", "weak-tests", "--repo", root}, &stdout, &stderr)
		if code != ExitViolations {
			t.Fatalf("run %d: exit=%d stdout=%q stderr=%q", run, code, stdout.String(), stderr.String())
		}
		wantOut := "state\tpath\tsymbol\nstub\tpkg/a/a_test.go\tTestWeak\n"
		if stdout.String() != wantOut {
			t.Fatalf("run %d: stdout=%q, want %q", run, stdout.String(), wantOut)
		}
		wantErr := "scanned 3 tests {'.go': 3}; weak 1; @covers non-ok 1\n" +
			"@covers non-ok: stub\tpkg/a/a_test.go\tTestCovered\n"
		if stderr.String() != wantErr {
			t.Fatalf("run %d: stderr=%q, want %q", run, stderr.String(), wantErr)
		}
	}
}

func TestScanWeakTestsMissingAstGrepIsNotRun(t *testing.T) {
	t.Setenv("AST_GREP_BIN", "__MISSING__")
	root := t.TempDir()
	writeScanFixture(t, root, "tests/test_sample.py", "def test_sample():\n    assert actual == 1\n")

	var stdout, stderr bytes.Buffer
	code := Execute([]string{"scan", "weak-tests", "--repo", root}, &stdout, &stderr)
	if code != ExitError {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if !strings.HasPrefix(stderr.String(), "NOT_RUN: ast-grep unavailable for .py:") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestWeakTestFilesSkipsDirectorySymlinks(t *testing.T) {
	root := t.TempDir()
	external := t.TempDir()
	writeScanFixture(t, root, "pkg/local/local_test.go", "package local\nfunc TestLocal(t *testing.T) {}\n")
	writeScanFixture(t, external, "external_test.go", "package external\nfunc TestExternal(t *testing.T) {}\n")
	if err := os.Symlink(external, filepath.Join(root, "pkg", "linked")); err != nil {
		t.Fatal(err)
	}
	files, err := weakTestFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "local_test.go" {
		t.Fatalf("files=%v", files)
	}
}

func TestScanWeakTestsRejectsJSONBeforeScanning(t *testing.T) {
	t.Setenv("AST_GREP_BIN", "__MISSING__")
	var out, errBuf bytes.Buffer
	code := Execute([]string{"scan", "weak-tests", "--json"}, &out, &errBuf)
	if code != ExitError || errBuf.Len() != 0 {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout=%q: %v", out.String(), err)
	}
	if rep.Schema != report.Schema || rep.Command != "scan weak-tests" || rep.OK || len(rep.NotRun) != 0 || !strings.Contains(rep.Error, "prints TSV and does not support --json") {
		t.Fatalf("report=%+v", rep)
	}
}

func TestScanWeakTestsInputErrorsExitTwo(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"scan", "weak-tests", "--repo", filepath.Join(root, "missing")},
		{"scan", "weak-tests", "--repo", root, "extra"},
	} {
		var out, errBuf bytes.Buffer
		if code := Execute(args, &out, &errBuf); code != ExitError {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, code, out.String(), errBuf.String())
		}
	}
}
