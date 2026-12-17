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

func TestAstGrepRulesUseRuleFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "ast-grep")
	argsFile := filepath.Join(dir, "args.txt")
	rulesFile := filepath.Join(dir, "rules.yml")
	rulePathFile := filepath.Join(dir, "rule-path.txt")
	script := `#!/bin/sh
: > "$FAKE_AST_GREP_ARGS"
rule=""
while [ "$#" -gt 0 ]; do
  printf '%s\n' "$1" >> "$FAKE_AST_GREP_ARGS"
  if [ "$1" = "--rule" ]; then
    rule="$2"
  fi
  shift
done
if [ -z "$rule" ]; then
  echo "missing --rule" >&2
  exit 2
fi
cp "$rule" "$FAKE_AST_GREP_RULES"
printf '%s\n' "$rule" > "$FAKE_AST_GREP_RULE_PATH"
printf '[]\n'
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AST_GREP_BIN", bin)
	t.Setenv("FAKE_AST_GREP_ARGS", argsFile)
	t.Setenv("FAKE_AST_GREP_RULES", rulesFile)
	t.Setenv("FAKE_AST_GREP_RULE_PATH", rulePathFile)
	decls, err := ListDecls("a.py", "def f(): pass")
	if err != nil || len(decls) != 0 {
		t.Fatalf("ListDecls = (%v, %v), want empty success", decls, err)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(args), "\n"), "\n")
	if len(lines) != 5 || lines[0] != "scan" || lines[1] != "--stdin" || lines[2] != "--json=compact" || lines[3] != "--rule" {
		t.Fatalf("ast-grep args = %q, want rule file invocation", args)
	}
	if strings.Contains(string(args), "--inline-rules") || strings.Contains(string(args), "\nid: ") {
		t.Fatalf("ast-grep args must not embed inline rules: %q", args)
	}
	rules, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rules), "id: class") || !strings.Contains(string(rules), "language: Python") {
		t.Fatalf("rule file content = %q, want Python rules", rules)
	}
	rulePathRaw, err := os.ReadFile(rulePathFile)
	if err != nil {
		t.Fatal(err)
	}
	rulePath := strings.TrimSpace(string(rulePathRaw))
	if rulePath != lines[4] {
		t.Fatalf("rule path arg = %q, want %q", lines[4], rulePath)
	}
	if _, err := os.Stat(rulePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rule file was not cleaned up: %v", err)
	}
}

func TestResolveWindowsAstGrepShim(t *testing.T) {
	dir := t.TempDir()
	nativeDir := filepath.Join(dir, "node_modules", "@ast-grep", "cli")
	if err := os.MkdirAll(nativeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	native := filepath.Join(nativeDir, "ast-grep.exe")
	if err := os.WriteFile(native, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(dir, "ast-grep.cmd")
	if got := resolveWindowsAstGrepShim(shim); got != native {
		t.Fatalf("resolveWindowsAstGrepShim(%q) = %q, want %q", shim, got, native)
	}
	if got := resolveWindowsAstGrepShim(native); got != native {
		t.Fatalf("resolveWindowsAstGrepShim(native) = %q, want %q", got, native)
	}
	if got := resolveWindowsAstGrepShim(filepath.Join(t.TempDir(), "ast-grep.cmd")); got != "" {
		t.Fatalf("resolveWindowsAstGrepShim(missing) = %q, want empty", got)
	}
}
