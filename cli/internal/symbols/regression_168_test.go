package symbols

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fakeAstGrep(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	path := filepath.Join(t.TempDir(), "ast-grep")
	script := "#!/bin/sh\nif [ \"$FAKE_AST_GREP_STATUS\" != 0 ]; then printf '%s' \"$FAKE_AST_GREP_STDERR\" >&2; exit \"$FAKE_AST_GREP_STATUS\"; fi\nprintf '%s' \"$FAKE_AST_GREP_STDOUT\"\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AST_GREP_BIN", path)
	t.Setenv("FAKE_AST_GREP_STATUS", "0")
	t.Setenv("FAKE_AST_GREP_STDERR", "")
}

func TestAstGrepProtocolFailuresAreNotRun(t *testing.T) {
	for _, output := range []string{"", "null", "[{}]", "[", `{"ruleId":"fn"}`} {
		t.Run(fmt.Sprintf("output_%q", output), func(t *testing.T) {
			fakeAstGrep(t)
			t.Setenv("FAKE_AST_GREP_STDOUT", output)
			decls, err := ListDecls("x.rs", "fn check() {}")
			var notRun *NotRunError
			if decls != nil || !errors.As(err, &notRun) {
				t.Fatalf("ListDecls = (%v, %v), want nil NotRunError", decls, err)
			}
			if notRun.Lang != "Rust" || notRun.Tool != "ast-grep" || !strings.HasPrefix(notRun.Error(), "NOT_RUN:") {
				t.Fatalf("NotRunError = %+v (%q)", notRun, notRun.Error())
			}
		})
	}
}

func TestAstGrepExecutionFailureIsNotRun(t *testing.T) {
	fakeAstGrep(t)
	t.Setenv("FAKE_AST_GREP_STATUS", "7")
	t.Setenv("FAKE_AST_GREP_STDERR", "broken parser")
	_, err := ListDecls("x.py", "def check(): pass")
	var notRun *NotRunError
	if !errors.As(err, &notRun) || notRun.Lang != "Python" || !strings.Contains(notRun.Reason, "broken parser") {
		t.Fatalf("ListDecls error = %#v, want Python NotRunError with stderr", err)
	}
}

func TestAstGrepEmptyArrayIsValid(t *testing.T) {
	fakeAstGrep(t)
	t.Setenv("FAKE_AST_GREP_STDOUT", "[]")
	decls, err := ListDecls("x.rs", "fn check() {}")
	if err != nil || len(decls) != 0 {
		t.Fatalf("ListDecls = (%v, %v), want empty success", decls, err)
	}
}

func TestRustQualifiedSymbolMustMatchModulePath(t *testing.T) {
	source := "mod actual { mod tests { fn check() {} } }"
	decls, err := ListDecls("x.rs", source)
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []string{"actual::tests::check", "crate::actual::tests::check", "check"} {
		if !hasDeclSymbol(decls, symbol) {
			t.Errorf("Rust symbol %q not found", symbol)
		}
	}
	for _, symbol := range []string{"wrong::tests::check", "tests::check", "crate::wrong::tests::check"} {
		if hasDeclSymbol(decls, symbol) {
			t.Errorf("Rust symbol %q unexpectedly found", symbol)
		}
	}
}

func TestFindAstGrepVerifiesPathCandidates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	for _, tc := range []struct {
		name    string
		version string
		status  string
		want    bool
	}{
		{"util-linux-sg", "sg from util-linux", "0", false},
		{"ast-grep-aliased-sg", "ast-grep 0.44.1", "0", true},
		{"version-check-fails", "", "1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "sg")
			script := "#!/bin/sh\nif [ \"$1\" = --version ]; then printf '%s\\n' \"$FAKE_SG_VERSION\"; exit \"$FAKE_SG_STATUS\"; fi\nexit 1\n"
			if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			t.Setenv("FAKE_SG_VERSION", tc.version)
			t.Setenv("FAKE_SG_STATUS", tc.status)
			got, err := FindAstGrep()
			if tc.want && (err != nil || got != path) {
				t.Fatalf("FindAstGrep = (%q, %v), want %q", got, err, path)
			}
			var notRun *NotRunError
			if !tc.want && (err == nil || !errors.As(err, &notRun)) {
				t.Fatalf("FindAstGrep = (%q, %v), want absent NotRunError", got, err)
			}
		})
	}
}

func TestFindAstGrepNoTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := FindAstGrep()
	var notRun *NotRunError
	if !errors.As(err, &notRun) {
		t.Fatalf("FindAstGrep error = %v, want NotRunError", err)
	}
}
